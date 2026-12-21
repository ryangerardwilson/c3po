package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/ast/internal/ccgate"
	"github.com/ryangerardwilson/c3po/ast/internal/config"
	"github.com/ryangerardwilson/c3po/ast/internal/enforce"
	"github.com/ryangerardwilson/c3po/ast/internal/measure"
	"github.com/ryangerardwilson/c3po/mess"
)

const shellDenyDefault = "use c3po ast patch/create/move/delete, or c3po ast exec -- <generator>"

// Request is a host pre-tool-use event (Claude/Codex/Grok or Antigravity toolCall).
type Request struct {
	ToolName  string         `json:"tool_name"`
	ToolInput map[string]any `json:"tool_input"`
	ToolCall  *agyToolCall   `json:"toolCall,omitempty"`
	Command   string         `json:"command"`
	Name      string         `json:"name"`
	// Cwd is the host session directory (Claude Code and Antigravity send it on every event).
	Cwd string `json:"cwd"`
}

type agyToolCall struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type agyDecision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

// Decision is returned to the host.
type Decision struct {
	PermissionDecision       string        `json:"permissionDecision"`
	PermissionDecisionReason string        `json:"permissionDecisionReason,omitempty"`
	HookSpecificOutput       *hookSpecific `json:"hookSpecificOutput,omitempty"`
}

type hookSpecific struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
}

var denyTools = map[string]bool{
	"write": true, "edit": true, "create": true, "delete": true,
	"apply_patch": true, "applypatch": true, "str_replace": true,
	"search_replace": true, "searchreplace": true,
	"notebookedit": true, "notebook_edit": true,
	"createorupdatefile": true, "delete_file": true, "deletefile": true,
	"edit_file": true, "editfile": true, "write_file": true, "writefile": true,
	"writetofile": true, "replacefilecontent": true, "multireplacefilecontent": true,
	"filepatch": true, "filewrite": true, "multiedit": true, "multi_edit": true,
}

// Evaluate decides allow/deny for a tool call by the enforcement of what it
// would write.
func Evaluate(req Request, cfg config.Config, cwd, rootOverride string) (Decision, error) {
	if rootOverride == "" && strings.TrimSpace(req.Cwd) != "" {
		cwd = req.Cwd
	}
	name := toolName(req)
	tool := normalizeTool(name)
	if tool == "rgwast" {
		return allow(), nil
	}
	j := &judge{cfg: cfg, override: rootOverride, measured: map[string]bool{}}

	input := toolInput(req)
	if readTools[tool] {
		return j.read(input, cwd)
	}

	if denyTools[tool] {
		target := targetPath(input, cwd)
		if target == "" {
			target = absPath(".", cwd) // no path given: judge the session directory
		}
		if createTools[tool] {
			if _, err := os.Lstat(target); os.IsNotExist(err) {
				dec, err, stop := j.gateNewFile(target, input)
				if err != nil || stop {
					return dec, err
				}
				return allow(), nil // a create under max_cc is not measured
			}
		}
		repo, enforced, err := j.enforced(target)
		if err != nil || !enforced {
			return allow(), err
		}
		return deny(j.fileDenyReason(repo, target, name, cwd)), nil
	}

	if isShellish(name) {
		cmd := strings.TrimSpace(req.Command)
		if cmd == "" && input != nil {
			cmd = firstString(input, "command", "CommandLine", "cmd", "script", "code")
		}
		an := analyzeShell(cmd, cwd, &j.cfg)
		if dec, ok := worktreeDeny(an); ok {
			return dec, nil
		}
		for _, g := range an.generators {
			repo, enforced, err := j.enforced(g.cwd)
			if err != nil {
				return Decision{}, err
			}
			if enforced {
				return deny("enforced workspace " + repo + ": generators run through c3po ast exec so their writes are recorded. Run: c3po ast exec -- " + g.cmd), nil
			}
		}
		for _, t := range an.targets {
			repo, enforced, err := j.enforced(t.path)
			if err != nil {
				return Decision{}, err
			}
			if enforced {
				hint := t.hint
				if hint == "" {
					hint = shellDenyDefault
				}
				return deny("enforced workspace " + repo + ": shell write to " + t.path + " denied; " + hint), nil
			}
		}
	}
	return allow(), nil
}

// cleanWorktrees lists the clean marked worktrees of a repository.
var cleanWorktrees = mess.Clean

// worktreeDeny refuses git worktree add inside a repository, and c3po mess
// tidy add while a clean marked worktree exists. Enforcement does not matter.
func worktreeDeny(an *writeAnalysis) (Decision, bool) {
	for _, dir := range an.worktreeAdds {
		repo, ok := repoFor(dir)
		if !ok {
			continue
		}
		reason := "git worktree add in " + repo + " is blocked: use c3po mess tidy add"
		if clean := cleanWorktrees(repo); len(clean) > 0 {
			reason += "; " + mess.TidyFirst(clean)
		}
		return deny(reason), true
	}
	for _, dir := range an.messAdds {
		repo, ok := repoFor(dir)
		if !ok {
			continue
		}
		if clean := cleanWorktrees(repo); len(clean) > 0 {
			return deny("c3po mess tidy add in " + repo + " is blocked: " + mess.TidyFirst(clean)), true
		}
	}
	return Decision{}, false
}

// Run reads JSON request from in and writes decision JSON to out.
func Run(in io.Reader, out io.Writer, cfg config.Config, cwd, rootOverride string) error {
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	var req Request
	if len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &req); err != nil {
			return fmt.Errorf("invalid hook json: %w", err)
		}
	}
	dec, err := Evaluate(req, cfg, cwd, rootOverride)
	if err != nil {
		dec = deny(fmt.Sprintf("c3po ast hook error: %v", err))
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if req.ToolCall != nil {
		return enc.Encode(agyDecision{
			Decision: dec.PermissionDecision,
			Reason:   dec.PermissionDecisionReason,
		})
	}
	return enc.Encode(dec)
}

func allow() Decision {
	return Decision{PermissionDecision: "allow"}
}

func deny(reason string) Decision {
	return Decision{
		PermissionDecision:       "deny",
		PermissionDecisionReason: reason,
		HookSpecificOutput: &hookSpecific{
			HookEventName:            "PreToolUse",
			PermissionDecision:       "deny",
			PermissionDecisionReason: reason,
		},
	}
}

// normalizeTool lowers a host tool name and drops hyphens and underscores.
// An MCP name mcp__<server>__<tool> is judged as <tool>. The server prefix
// is removed before underscores are stripped, so the separator survives.
func normalizeTool(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if tool, ok := mcpTool(name); ok {
		name = tool
	}
	name = strings.ReplaceAll(name, "-", "")
	name = strings.ReplaceAll(name, "_", "")
	return name
}

// mcpTool returns the tool after a leading mcp__<server>__.
func mcpTool(name string) (string, bool) {
	const prefix = "mcp__"
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	rest := name[len(prefix):]
	i := strings.Index(rest, "__")
	if i < 0 || i+2 >= len(rest) {
		return "", false
	}
	return rest[i+2:], true
}

func isShellish(name string) bool {
	n := normalizeTool(name)
	switch n {
	case "bash", "shell", "terminal", "runterminalcommand", "run_terminal_command",
		"runcommand", "exec", "execute", "powershell", "cmd", "run":
		return true
	default:
		return strings.Contains(n, "shell") || strings.Contains(n, "bash") || strings.Contains(n, "terminal")
	}
}

func toolName(req Request) string {
	name := strings.ToLower(strings.TrimSpace(req.ToolName))
	if name == "" {
		name = strings.ToLower(strings.TrimSpace(req.Name))
	}
	if name == "" && req.ToolCall != nil {
		name = strings.ToLower(strings.TrimSpace(req.ToolCall.Name))
	}
	return name
}

func toolInput(req Request) map[string]any {
	if req.ToolInput != nil {
		return req.ToolInput
	}
	if req.ToolCall != nil {
		return req.ToolCall.Args
	}
	return nil
}

// targetPath returns the absolute file a file tool would change, or "" when
// the input names no path.
func targetPath(input map[string]any, cwd string) string {
	p := firstString(input, "file_path", "notebook_path", "path", "Path", "filePath", "target_file", "TargetFile", "AbsolutePath")
	if strings.TrimSpace(p) == "" {
		return ""
	}
	return absPath(p, cwd)
}

func absPath(p, cwd string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	return filepath.Clean(p)
}

// repoFor returns the git worktree that contains path, which may not exist yet.
func repoFor(path string) (string, bool) {
	dir := path
	for {
		if st, err := os.Stat(filepath.Join(dir, ".git")); err == nil && (st.IsDir() || st.Mode().IsRegular()) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// gitIgnored reports whether git ignores path inside repo. Tracked files are
// never reported ignored.
func gitIgnored(repo, path string) bool {
	rel, err := filepath.Rel(repo, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	return exec.Command("git", "-C", repo, "check-ignore", "-q", "--", rel).Run() == nil
}

// judge decides whether a write target is enforced. With a root override
// every target belongs to that root. Otherwise a target outside every git
// worktree, or ignored by its worktree, is free, and the containing worktree's
// measure decides. Each worktree is measured at most once per event.
type judge struct {
	cfg      config.Config
	override string
	measured map[string]bool
}

func (j *judge) enforced(target string) (string, bool, error) {
	repo := j.override
	if repo == "" {
		var ok bool
		if repo, ok = repoFor(target); !ok || gitIgnored(repo, target) {
			return "", false, nil
		}
	}
	if on, ok := j.measured[repo]; ok {
		return repo, on, nil
	}
	// The cache is keyed by a fingerprint of the tree's dirty files, HEAD, and
	// policy, so a tree that grew past the threshold misses it and is recounted.
	m, err := measure.CountCached(repo, j.cfg)
	if err != nil {
		return "", false, err
	}
	on := enforce.Decide(j.cfg, m.LOC).Enforced
	j.measured[repo] = on
	return repo, on, nil
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// gateNewFile scores a host Write of a file that does not exist yet.
// stop is true when the decision is final. A body under max_cc, or a file
// the gate does not score, returns stop false and is not measured.
func (j *judge) gateNewFile(target string, input map[string]any) (Decision, error, bool) {
	if !ccgate.Gated(target) {
		return Decision{}, nil, false
	}
	body, ok := writeBody(input)
	if !ok {
		return Decision{}, nil, false
	}
	max := j.cfg.MaxCC
	if max <= 0 {
		max = config.DefaultMaxCC
	}
	_, refused := ccgate.Lines(filepath.ToSlash(target), max, nil, []byte(body))
	if len(refused) == 0 {
		return Decision{}, nil, false
	}
	repo, on, err := j.enforced(target)
	if err != nil {
		return Decision{}, err, true
	}
	if !on {
		return Decision{}, nil, false
	}
	return deny("enforced workspace " + repo + ": " + strings.Join(refused, "\n")), nil, true
}

// writeBody is the whole file a host Write sent. Missing means the caller
// cannot score it. An empty string is a body.
func writeBody(input map[string]any) (string, bool) {
	if input == nil {
		return "", false
	}
	for _, key := range []string{"content", "Content", "CodeContent", "contents", "file_text", "text", "body"} {
		v, ok := input[key]
		if !ok {
			continue
		}
		s, ok := v.(string)
		if !ok {
			return "", false
		}
		return s, true
	}
	return "", false
}
