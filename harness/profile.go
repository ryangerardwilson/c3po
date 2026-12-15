package harness

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Profile is what the launcher knows about one agent. Paths starting with ~/
// are under the login home.
type Profile struct {
	Name string
	// Binary is the agent's program. A bare name is looked up on PATH,
	// skipping the c3po shims.
	Binary string
	// State is the agent's own state: writable inside the sandbox.
	State []string
	// Locked are settings files, skills, and the always-loaded
	// instruction files inside State that stay read-only inside the
	// sandbox, so a session cannot rewrite what the next one loads.
	// A name containing a dot is a file; any other name is a directory.
	// A missing one is created empty when the session starts, then sealed.
	Locked []string
	// Credentials are the environment variables the launcher fills from
	// the agent's vault through nebula crypt load. No other variable from
	// the vault reaches the agent.
	Credentials []string
	// Endpoints are the model endpoints the agent calls.
	Endpoints []string
	// Resume is the command that resumes one of the agent's sessions.
	Resume string
	// Hooks are the agent's native hooks. They only fail early and name
	// the c3po command; the sandbox is the enforcement. Codex and Grok
	// Build list none: whether they take a pre-tool hook is not verified.
	Hooks []string
	// Vault is the 1Password vault holding the agent's logins. Empty
	// means the agent starts with no credentials.
	Vault string
	// TaskArgs run the agent headless on one prompt, for a task child;
	// "{prompt}" is replaced by the task, as one argument.
	TaskArgs []string
	// RootArgs start the agent in a root pane on a root request, by default
	// interactive with the request as its first prompt.
	RootArgs []string
	// PromptArgs give the agent the harness prompt at every start, ahead
	// of its other arguments; "{prompt}" is replaced by the prompt, and
	// "{prompt_toml}" by the prompt as a TOML string.
	PromptArgs []string
}

// Profiles are Claude Code, Codex, and Grok Build. The settings files are
// the ones tesseract tool writes from outside the sandbox.
func Profiles() map[string]Profile {
	return map[string]Profile{
		"claude": {
			Name: "claude", Binary: "claude",
			State:       []string{"~/.claude", "~/.claude.json"},
			Locked:      []string{"~/.claude/settings.json", "~/.claude/keybindings.json", "~/.claude/skills", "~/.claude/plugins", "~/.claude/CLAUDE.md", "~/.claude/rules"},
			Credentials: []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"},
			Endpoints:   []string{"https://api.anthropic.com"},
			Resume:      "claude --resume <session-id>",
			Hooks:       []string{"PreToolUse: c3po ast hook"},
			TaskArgs:    []string{"-p", "{prompt}"},
			PromptArgs:  []string{"--append-system-prompt", "{prompt}"},
		},
		"codex": {
			Name: "codex", Binary: "codex",
			State:       []string{"~/.codex"},
			Locked:      []string{"~/.codex/config.toml", "~/.codex/skills", "~/.codex/plugins", "~/.codex/AGENTS.md"},
			Credentials: []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
			Endpoints:   []string{"https://api.openai.com"},
			Resume:      "codex resume <thread_id>",
			TaskArgs:    []string{"exec", "{prompt}"},
			PromptArgs:  []string{"-c", "developer_instructions={prompt_toml}"},
		},
		"grok": {
			Name: "grok", Binary: "grok",
			State:       []string{"~/.grok"},
			Locked:      []string{"~/.grok/config.toml", "~/.grok/pager.toml", "~/.grok/skills", "~/.grok/installed-plugins"},
			Credentials: []string{"XAI_API_KEY", "GROK_API_KEY"},
			Endpoints:   []string{"https://api.x.ai"},
			Resume:      "grok --resume <session-id>",
			TaskArgs:    []string{"-p", "{prompt}"},
			PromptArgs:  []string{"--rules", "{prompt}"},
		},
	}
}

// Limits bound child Sessions and the Sessions a Session asks for on other
// repos. Depth is how many generations below the top-level Session, FanOut
// how many children and tasks one Session may have, and Budget how many
// child and delegated Sessions one Task may have. The operator writes the
// numbers under [spawn] (depth 2, fanout 8, budget 16); none is built in, so
// a missing [spawn] or a limit that is zero refuses every spawn and task.
type Limits struct {
	Depth  int `toml:"depth"`
	FanOut int `toml:"fanout"`
	Budget int `toml:"budget"`
}

func (l Limits) set() bool {
	return l.Depth > 0 && l.FanOut > 0 && l.Budget > 0
}

// Config is ~/.config/c3po/harness/config.toml. Every field may be absent.
type Config struct {
	// Crypt is the nebula binary that runs crypt load. Default nebula.
	Crypt string `toml:"crypt"`
	// Nebula is the nebula binary for sql and tunnel names. Default nebula.
	Nebula string `toml:"nebula"`
	// Checks run, confined, in a Session's worktree when it closes and on
	// a merged result.
	Checks []string               `toml:"checks"`
	Spawn  Limits                 `toml:"spawn"`
	Agents map[string]agentConfig `toml:"agents"`
	// Tasks are the repos a Session may ask the broker to open a Session
	// on, and the agents it may run there.
	Tasks []taskConfig `toml:"task"`
	// Launcher is the one live file c3po harness launcher stages.
	Launcher launcherConfig `toml:"launcher"`
	// Tesseract splits the tesseract desktop commands a Session may ask
	// for into those the broker runs at once and those it stages.
	Tesseract tesseractConfig `toml:"tesseract"`
	// Root is the [root] table for root runs.
	Root rootConfig `toml:"root"`
}

// rootConfig is the [root] table. Agent is the agent a root run starts;
// empty is the requesting Session's agent. Repos are the harness
// repositories: a root run watches them, and an interventionist may write
// them. Checks are the commands that must pass on the reviewed commit
// before an intervention resolves.
type rootConfig struct {
	Agent  string   `toml:"agent"`
	Repos  []string `toml:"repos"`
	Checks []string `toml:"checks"`
}

// defaultRootRepos are the harness repositories when [root] repos is empty.
var defaultRootRepos = []string{"~/OpenSource/c3po", "~/OpenSource/tesseract", "~/OpenSource/nebula"}

// rootRepos are the harness repositories under home.
func (c Config) rootRepos(home string) []string {
	return expandAll(orList(c.Root.Repos, defaultRootRepos), home)
}

// launcherConfig is the [launcher] table. Path is relative both to a
// Session's worktree, the source, and to the operator's home, the live
// file. Default launcherScript. The agent never names it.
type launcherConfig struct {
	Path string `toml:"path"`
}

// tesseractConfig is the [tesseract] table. Each entry is the leading words
// of a desktop command. Run may hold only list desktop, the one command
// that only prints; Stage may not hold it. Defaults tesseractRun and
// tesseractStage.
type tesseractConfig struct {
	Run   []string `toml:"run"`
	Stage []string `toml:"stage"`
}

// The desktop commands as they are when the config names none.
var (
	tesseractRun   = []string{"list desktop"}
	tesseractStage = []string{"set", "register", "unregister", "apply desktop", "apply theme", "snapshot desktop", "restore desktop"}
)

var desktopWordRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// check refuses a [launcher] path that leaves the home or the worktree, a
// [tesseract] split that would run anything but list desktop at once,
// and a [[task.promote]] rule checkPromote refuses. An [aws] table from
// c3po 5 is not decoded, so a config that still holds one loads.
func (c Config) check() error {
	if _, err := c.launcherPath(); err != nil {
		return err
	}
	for _, e := range c.Tesseract.Run {
		if e != "list desktop" {
			return fmt.Errorf("[tesseract] run %q: only \"list desktop\" runs at once", e)
		}
	}
	for _, e := range c.Tesseract.Stage {
		words := strings.Fields(e)
		if len(words) == 0 || len(words) > 2 || strings.Join(words, " ") != e {
			return fmt.Errorf("[tesseract] stage %q is not one or two words", e)
		}
		for _, w := range words {
			if !desktopWordRE.MatchString(w) {
				return fmt.Errorf("[tesseract] stage %q is not one or two words", e)
			}
		}
		if words[0] == "list" {
			return fmt.Errorf("[tesseract] stage %q: list only prints and runs at once", e)
		}
	}
	for _, t := range c.Tasks {
		if err := t.checkPromote(); err != nil {
			return err
		}
	}
	return nil
}

// launcherPath is the launcher script's path relative to the worktree and
// the home. It must be a local path: not absolute, no "..".
func (c Config) launcherPath() (string, error) {
	p := or(c.Launcher.Path, launcherScript)
	if !filepath.IsLocal(p) || filepath.Clean(p) != p {
		return "", fmt.Errorf("[launcher] path %q is not a clean path inside the home", p)
	}
	return p, nil
}

// runsAtOnce reports whether the broker runs argv at once: list desktop,
// when [tesseract] run keeps it.
func (c Config) runsAtOnce(argv []string) bool {
	for _, e := range orList(c.Tesseract.Run, tesseractRun) {
		if e == "list desktop" && desktopMatch(e, argv) {
			return true
		}
	}
	return false
}

// stages reports whether the broker stages argv for the operator. A list
// command is never staged.
func (c Config) stages(argv []string) bool {
	if len(argv) > 0 && argv[0] == "list" {
		return false
	}
	for _, e := range orList(c.Tesseract.Stage, tesseractStage) {
		if desktopMatch(e, argv) {
			return true
		}
	}
	return false
}

// desktopCommand reports whether argv, the arguments after tesseract, is a
// desktop command that needs the desktop record or the live Hypr files.
// Inside a Session only these go to the broker, which runs one or stages
// it.
func (c Config) desktopCommand(argv []string) bool {
	return c.runsAtOnce(argv) || c.stages(argv)
}

// desktopMatch reports whether argv has at least two words and begins
// with the words of entry.
func desktopMatch(entry string, argv []string) bool {
	words := strings.Fields(entry)
	if len(words) == 0 || len(argv) < 2 || len(argv) < len(words) {
		return false
	}
	for i, w := range words {
		if argv[i] != w {
			return false
		}
	}
	return true
}

// taskConfig is one [[task]] entry. Promote are the rules by which the
// broker merges a pull request on that repo's origin. Agents still parses,
// so an older config loads, and grants and refuses nothing: every agent
// may open a task on a listed repo.
type taskConfig struct {
	Repo    string        `toml:"repo"`
	Agents  []string      `toml:"agents"`
	Promote []promoteRule `toml:"promote"`
}

// promoteRule is one [[task.promote]] entry: a pull request into Base,
// from Head when Head is set, merges with Method, squash, merge, or rebase.
type promoteRule struct {
	Base   string `toml:"base"`
	Head   string `toml:"head"`
	Method string `toml:"method"`
}

// checkPromote refuses a rule with no base, a branch that is not one plain
// name, a method other than squash, merge, or rebase, and a second rule for
// the same base and head.
func (t taskConfig) checkPromote() error {
	seen := map[[2]string]bool{}
	for _, r := range t.Promote {
		where := fmt.Sprintf("[[task]] %s promote base %q head %q", t.Repo, r.Base, r.Head)
		if r.Base == "" {
			return fmt.Errorf("[[task]] %s promote: base is required", t.Repo)
		}
		if err := refName("base", r.Base); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		if r.Head != "" {
			if err := refName("head", r.Head); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
		}
		switch r.Method {
		case "squash", "merge", "rebase":
		default:
			return fmt.Errorf("%s: method %q is not squash, merge, or rebase", where, r.Method)
		}
		key := [2]string{r.Base, r.Head}
		if seen[key] {
			return fmt.Errorf("%s is given twice", where)
		}
		seen[key] = true
	}
	return nil
}

// promoteMethod is the method of the rule for a pull request from head into
// base: a rule naming head wins over one that names only base. "" is no
// rule.
func (t taskConfig) promoteMethod(base, head string) string {
	method := ""
	for _, r := range t.Promote {
		if r.Base != base {
			continue
		}
		if r.Head == head {
			return r.Method
		}
		if r.Head == "" {
			method = r.Method
		}
	}
	return method
}

type agentConfig struct {
	Binary      string   `toml:"binary"`
	Vault       string   `toml:"vault"`
	State       []string `toml:"state"`
	Locked      []string `toml:"locked"`
	Credentials []string `toml:"credentials"`
	TaskArgs    []string `toml:"task_args"`
	RootArgs    []string `toml:"root_args"`
	PromptArgs  []string `toml:"prompt_args"`
}

// ConfigPath is the harness config file.
func ConfigPath(home string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "c3po", "harness", "config.toml")
}

// LoadConfig reads path. A missing file is the empty Config.
func LoadConfig(path string) (Config, error) {
	var cfg Config
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err == nil {
		err = cfg.check()
	}
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Profile is the named agent's profile with the config applied and ~/
// expanded under home.
func (c Config) Profile(name, home string) (Profile, bool) {
	p, ok := Profiles()[name]
	if !ok {
		return Profile{}, false
	}
	if a, ok := c.Agents[name]; ok {
		p.Binary = or(a.Binary, p.Binary)
		p.Vault = a.Vault
		p.State = orList(a.State, p.State)
		p.Locked = orList(a.Locked, p.Locked)
		p.Credentials = orList(a.Credentials, p.Credentials)
		p.TaskArgs = orList(a.TaskArgs, p.TaskArgs)
		p.RootArgs = a.RootArgs
		switch {
		case len(a.PromptArgs) > 0:
			p.PromptArgs = a.PromptArgs
		case filepath.Base(p.Binary) != name:
			// The default flags are the agent's own program's; another
			// binary gets the prompt only through prompt_args.
			p.PromptArgs = nil
		}
	}
	p.RootArgs = orList(p.RootArgs, []string{"{prompt}"})
	p.State = expandAll(p.State, home)
	p.Locked = expandAll(p.Locked, home)
	return p, true
}

func or(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

func orList(v, fallback []string) []string {
	if len(v) > 0 {
		return v
	}
	return fallback
}

func expandAll(paths []string, home string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = expand(p, home)
	}
	return out
}

func expand(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// othersState is the state of every agent but agent, hidden from its
// Sessions so another agent's login is out of reach. A path that is, holds,
// or sits inside agent's own state stays visible.
func (c Config) othersState(agent, home string) []string {
	own, _ := c.Profile(agent, home)
	var out []string
	for name := range Profiles() {
		if name == agent {
			continue
		}
		p, _ := c.Profile(name, home)
		for _, path := range p.State {
			if !overlaps(own.State, path) {
				out = append(out, path)
			}
		}
	}
	return out
}

func overlaps(roots []string, path string) bool {
	for _, root := range roots {
		if within(root, path) || within(path, root) {
			return true
		}
	}
	return false
}

// allCredentials is every credential variable of every profile, so no
// agent inherits another agent's login from the launcher's environment.
func (c Config) allCredentials(home string) []string {
	var out []string
	for name := range Profiles() {
		p, _ := c.Profile(name, home)
		out = append(out, p.Credentials...)
	}
	return out
}
