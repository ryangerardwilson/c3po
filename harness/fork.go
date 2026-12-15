package harness

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// forkSessionFlag is what Claude Code and Grok take with --resume to go
// on with a conversation under a new id, leaving the original as it was.
const forkSessionFlag = "--fork-session"

const forkUsage = "usage: c3po fork <session> <position>"

// ForkHelp is the help for c3po fork.
const ForkHelp = `c3po fork <session> <position>
fork a peer's agent into this pane

  The address is the one tesseract resolve peer takes; root is not a fork
  target. c3po reads the agent and Session of that peer's open Session, as
  c3po harness peer status prints them, finds its conversation in the
  agent's own index, and starts the same agent here, in this process, as
  a normal harness start from the source repo: claude and grok with
  --resume <id> --fork-session, codex with fork <id>. The fork gets a new
  Session and worktree and leaves the source running in its own. It is
  confined unless this pane is in the root session. It refuses inside a
  Session, outside tmux, and for an address with no live claude, codex,
  or grok Session. tesseract fork <session> <position> runs this.
`

// Fork is c3po fork <session> <position>.
func Fork(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, ForkHelp)
		return 0
	}
	if os.Getenv(brokerwire.SessionEnv) != "" {
		fmt.Fprintln(stderr, "c3po fork: this shell is inside a harness Session; the operator runs c3po fork from a shell pane")
		return 1
	}
	b, err := NewBroker()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	l := Launcher{Broker: b, Stdin: os.Stdin, Stdout: stdout, Stderr: stderr}
	return l.Fork(args)
}

// Fork starts, in this process, the agent of the open Session at the
// address args names, going on with its conversation under a new id in a
// new Session: Start from the source repo, so the pane decides whether it
// is confined.
func (l Launcher) Fork(args []string) int {
	name, position, why := forkAddress(args)
	if why != "" {
		fmt.Fprintln(l.Stderr, "c3po fork:", why)
		return 2
	}
	if tmuxPane() == "" {
		fmt.Fprintln(l.Stderr, "c3po fork: this is not a tmux pane; run it in the pane the fork should open in")
		return 1
	}
	src, err := l.Broker.forkSource(name, position)
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po fork:", err)
		return 1
	}
	l.Dir = src.repo
	l.prepare = src.prepare
	return l.Start(src.agent, src.args)
}

// forkAddress reads <session> <position>, or says why not.
func forkAddress(args []string) (string, int, string) {
	if len(args) != 2 {
		return "", 0, forkUsage
	}
	position, err := strconv.Atoi(args[1])
	if err != nil || position < 1 {
		return "", 0, fmt.Sprintf("position %q is not a positive number; %s", args[1], forkUsage)
	}
	if args[0] == rootSessionName {
		return "", 0, "root is not a fork target"
	}
	return args[0], position, ""
}

// forkStart is what a fork starts: the agent, its arguments, the repo it
// starts from, and what runs once the new Session exists.
type forkStart struct {
	agent   string
	args    []string
	repo    string
	prepare func(dir string) error
}

// prepareIn runs the launcher's prepare for dir, when it has one.
func (l Launcher) prepareIn(dir string) error {
	if l.prepare == nil {
		return nil
	}
	return l.prepare(dir)
}

// forkSource resolves the address with tesseract resolve peer, reads that
// peer's agent and Session from the rows c3po harness peer status prints,
// and finds the conversation to fork in the agent's own index for the
// source worktree. A peer with no open Session, a Session whose broker
// does not answer, an agent that is not claude, codex, or grok, and a
// worktree with no conversation are refused.
func (b *Broker) forkSource(name string, position int) (forkStart, error) {
	peer, err := b.desk().Resolve(name, position)
	if err != nil {
		return forkStart{}, fmt.Errorf("%s %d: %w", name, position, err)
	}
	rows, err := peerStatuses()
	if err != nil {
		return forkStart{}, err
	}
	i := slices.IndexFunc(rows, func(r PeerStatus) bool { return r.Peer == peer })
	if i < 0 || rows[i].Session == "" {
		return forkStart{}, fmt.Errorf("%s %d has no open agent session", name, position)
	}
	row := rows[i]
	if _, ok := Profiles()[row.Agent]; !ok {
		return forkStart{}, fmt.Errorf("%s %d runs %q, not claude, codex, or grok", name, position, row.Agent)
	}
	if !answers(filepath.Join(b.Sockets, row.Session, "broker.sock")) {
		return forkStart{}, fmt.Errorf("%s %d: session %s has no live %s", name, position, row.Session, row.Agent)
	}
	var found []struct {
		Repo     string `json:"repo"`
		Worktree string `json:"worktree"`
	}
	if err := sqlxdb.Query("SELECT repo, worktree FROM harness_session WHERE id = "+q(row.Session), &found); err != nil {
		return forkStart{}, err
	}
	if len(found) == 0 || found[0].Worktree == "" {
		return forkStart{}, fmt.Errorf("%s %d: session %s has no worktree", name, position, row.Session)
	}
	return b.forkOf(row.Agent, found[0].Repo, found[0].Worktree)
}

// forkOf is the start that forks agent's newest conversation in worktree.
func (b *Broker) forkOf(agent, repo, worktree string) (forkStart, error) {
	out := forkStart{agent: agent, repo: repo}
	env := withAccount(agent, b.Env)
	switch agent {
	case "claude":
		config := or(envValue(env, "CLAUDE_CONFIG_DIR"), filepath.Join(b.Host.Home, ".claude"))
		transcript, err := newestClaude(config, worktree)
		if err != nil {
			return out, err
		}
		id := strings.TrimSuffix(filepath.Base(transcript), ".jsonl")
		out.args = []string{"--resume", id, forkSessionFlag}
		out.prepare = func(dir string) error { return copyClaudeTranscript(config, transcript, dir) }
	case "codex":
		id, err := newestCodex(or(envValue(env, "CODEX_HOME"), filepath.Join(b.Host.Home, ".codex")), worktree)
		if err != nil {
			return out, err
		}
		out.args = []string{"fork", id}
	case "grok":
		id, err := newestGrok(b.Host.Home, worktree)
		if err != nil {
			return out, err
		}
		out.args = []string{"--resume", id, forkSessionFlag}
	default:
		return out, fmt.Errorf("%s has no fork", agent)
	}
	return out, nil
}

var claudeSlugRE = regexp.MustCompile(`[^a-zA-Z0-9]`)

// claudeProject is Claude Code's project directory for dir: every
// character that is not a letter or a digit becomes -.
func claudeProject(config, dir string) string {
	return filepath.Join(config, "projects", claudeSlugRE.ReplaceAllString(dir, "-"))
}

// newestClaude is the newest transcript Claude Code keeps for worktree or
// a directory beneath it.
func newestClaude(config, worktree string) (string, error) {
	root := claudeProject(config, worktree)
	dirs, _ := filepath.Glob(root + "-*")
	newest, at := "", time.Time{}
	for _, dir := range append([]string{root}, dirs...) {
		files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
		for _, f := range files {
			if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() && info.ModTime().After(at) {
				newest, at = f, info.ModTime()
			}
		}
	}
	if newest == "" {
		return "", fmt.Errorf("claude keeps no conversation for %s", worktree)
	}
	return newest, nil
}

// copyClaudeTranscript puts the source transcript in the fork's project
// directory, where Claude Code looks for the id --resume names. An
// existing file there is left as it is.
func copyClaudeTranscript(config, transcript, worktree string) error {
	dir := claudeProject(config, worktree)
	dst := filepath.Join(dir, filepath.Base(transcript))
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	body, err := os.ReadFile(transcript)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, body, 0o600)
}

// newestCodex is the id of the newest Codex rollout whose session_meta
// names a cwd in worktree.
func newestCodex(home, worktree string) (string, error) {
	newest, at := "", time.Time{}
	_ = filepath.WalkDir(filepath.Join(home, "sessions"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.ModTime().After(at) {
			return nil
		}
		if id, cwd := codexMeta(path); id != "" && within(worktree, cwd) {
			newest, at = id, info.ModTime()
		}
		return nil
	})
	if newest == "" {
		return "", fmt.Errorf("codex keeps no conversation for %s", worktree)
	}
	return newest, nil
}

// codexMeta is the id and cwd of a rollout's first line, its session_meta.
func codexMeta(path string) (string, string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	r := bufio.NewReader(f)
	line, err := r.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", ""
	}
	var meta struct {
		Type    string `json:"type"`
		Payload struct {
			ID  string `json:"id"`
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &meta) != nil || meta.Type != "session_meta" || meta.Payload.Cwd == "" {
		return "", ""
	}
	return meta.Payload.ID, meta.Payload.Cwd
}

// newestGrok is the id of the newest Grok conversation in worktree.
func newestGrok(home, worktree string) (string, error) {
	hits, err := grokHits(home)
	if err != nil {
		return "", err
	}
	newest := grokHit{}
	for _, hit := range hits {
		if within(worktree, hit.Path) && (newest.SessionID == "" || hit.Updated > newest.Updated) {
			newest = hit
		}
	}
	if newest.SessionID == "" {
		return "", fmt.Errorf("grok keeps no conversation for %s", worktree)
	}
	return newest.SessionID, nil
}
