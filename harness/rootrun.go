package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
	"github.com/ryangerardwilson/c3po/internal/version"
)

// A root run is not a Session. The harness records around it and
// guarantees nothing about what a jfdi run did.

// RepoState is one watched repository around a root run.
type RepoState struct {
	Path       string `json:"path"`
	HeadBefore string `json:"head_before"`
	HeadAfter  string `json:"head_after"`
	NewCommits bool   `json:"new_commits"`
	Dirty      bool   `json:"dirty"`
}

// watch is what a root run is compared against: each watched repository's
// HEAD, and each open Session's files that already differ from the
// broker's record, with their hashes.
type watch struct {
	repos    map[string]string
	sessions map[string]map[string]string
}

// installedVersion is what c3po version on the operator's PATH prints, the
// harness after a run.
var installedVersion = func(env []string) string {
	bin, err := exec.LookPath("c3po")
	if p := envValue(env, "PATH"); p != "" {
		bin, err = agentBinary("c3po", p)
	}
	if err != nil {
		return "unknown"
	}
	out, err := exec.Command(bin, "version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "c3po ")
}

// rootStart is c3po harness root start [<agent>]: the operator, in a root
// pane, starts a jfdi-mode run with no request.
func (b *Broker) rootStart(agent string, stdin io.Reader, stdout, stderr io.Writer) int {
	peer, err := b.desk().PaneOwner(os.Getenv("TMUX_PANE"))
	if err == nil {
		var n int
		n, err = countWhere("harness_peer", "id = "+q(peer)+" AND kind = 'root' AND closed_at IS NULL")
		if err == nil && n == 0 {
			err = fmt.Errorf("pane %s is not a root pane", os.Getenv("TMUX_PANE"))
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: root start: run it in a pane of the root session:", err)
		return 1
	}
	agent = or(agent, or(b.Config.Root.Agent, "claude"))
	if _, ok := b.Config.Profile(agent, b.Host.Home); !ok {
		fmt.Fprintf(stderr, "c3po: unknown agent %q\n", agent)
		return 2
	}
	err = sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_root_run(peer_id, agent, mode, version_before, started_at) VALUES (%s, %s, 'jfdi', %s, %d)",
		q(peer), q(agent), q(version.String()), now()))
	var rows []struct {
		ID int `json:"id"`
	}
	if err == nil {
		err = sqlxdb.Query("SELECT MAX(id) AS id FROM harness_root_run WHERE peer_id = "+q(peer), &rows)
	}
	if err != nil || len(rows) == 0 {
		fmt.Fprintln(stderr, "c3po: root start:", err)
		return 1
	}
	return b.rootRun(rows[0].ID, stdin, stdout, stderr)
}

// rootRun runs one root run, once, in its root pane: the agent, then the
// record of versions, repositories, and Session files the run changed, the
// request's end, and a notice with the summary to the requesting pane.
func (b *Broker) rootRun(id int, stdin io.Reader, stdout, stderr io.Writer) int {
	runs, err := rootRuns("r.id = " + itoa(id))
	if err == nil && len(runs) == 0 {
		err = fmt.Errorf("no root run %d", id)
	}
	if err == nil && runs[0].EndedAt != 0 {
		err = fmt.Errorf("root run %d already ended", id)
	}
	dir := filepath.Join(b.Root, "root-runs", itoa(id))
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil {
		err = claimRun(filepath.Join(dir, "started"))
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: root run:", err)
		return 1
	}
	run := runs[0]
	p, ok := b.Config.Profile(run.Agent, b.Host.Home)
	if !ok {
		fmt.Fprintf(stderr, "c3po: root run: unknown agent %q\n", run.Agent)
		return 1
	}
	summary := filepath.Join(dir, "summary")
	before := b.watchNow()
	argv := withPrompt(p.RootArgs, rootPrompt(run, b.senderAddress(run.Session)))
	fmt.Fprintf(stderr, "c3po: root run %d (%s, %s)\n", id, run.Mode, run.Agent)
	code := b.runRoot(run, p, argv, rootEnv(os.Environ(), id, summary), stdin, stdout, stderr)
	repos, writes := b.compare(before)
	b.endRootRun(run, repos, writes, stderr)
	line := firstLine(summary)
	if run.Session != "" {
		if peer, _ := sessionPeer(run.Session); peer != "" {
			_ = b.desk().Notice(peer, fmt.Sprintf("%s run %d for request %d ended (exit %d): %s", run.Mode, id, run.Request, code, line))
		}
	}
	_ = b.desk().EndRoot(run.Peer)
	fmt.Fprintf(stderr, "c3po: root run %d ended, exit %d: %s\n", id, code, line)
	return code
}

// runRoot starts the root agent. A jfdi run is unconfined; an
// interventionist run is confined in the wide sandbox.
func (b *Broker) runRoot(run RootRun, p Profile, argv, env []string, stdin io.Reader, stdout, stderr io.Writer) int {
	bin, err := agentBinary(p.Binary, envValue(env, "PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	var cmd *exec.Cmd
	switch run.Mode {
	case "jfdi":
		cmd = exec.Command(bin, argv...)
	default:
		if cmd, env, err = b.interventionist(run, p, bin, argv, env); err != nil {
			fmt.Fprintln(stderr, "c3po: root run:", err)
			return 1
		}
	}
	cmd.Env = env
	cmd.Dir = b.Host.Home
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	return exitCode(cmd.Run())
}

// rootFacts is what every root agent is told about root.
const rootFacts = "Root is the operator's own agent: it runs in a pane of the permanent root session, outside the harness sandbox, " +
	"and only the operator starts it: by typing claude, codex, or grok in a root pane, with c3po harness root start, or by releasing a jfdi or intervention request. " +
	"Other root peers may be running in the other panes of the root session. " +
	"Nothing reaches you with c3po harness send: no link has a root peer on either end, and a harnessed agent reaches root only " +
	"by filing c3po harness jfdi or intervene for the operator to release."

// rootPrompt is the first prompt of a run from a request.
func rootPrompt(run RootRun, from string) string {
	if run.Request == 0 {
		return "You are a root agent the operator started in the root pane. " + rootFacts
	}
	return fmt.Sprintf("You are a root agent in %s mode for %s request %d from %s. %s Write a one-line summary of what you did to the file "+
		"named by $C3PO_ROOT_SUMMARY before you finish.\n\n%s", run.Mode, run.Kind, run.Request, from, rootFacts, run.Want)
}

// rootEnv is the operator's environment without a Session's variables,
// with the run and its summary file named.
func rootEnv(base []string, id int, summary string) []string {
	return append(operatorEnv(base), "C3PO_ROOT_RUN="+itoa(id), "C3PO_ROOT_SUMMARY="+summary)
}

func firstLine(path string) string {
	return or(summaryLine(path), "no summary")
}

// summaryLine is the first line of a run's summary file, or "" when the
// file is missing or that line is blank.
func summaryLine(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(line)
}

// watchedRepos are the harness repositories, the task repositories, and
// each open Session's worktree.
func (b *Broker) watchedRepos() []string {
	seen := map[string]bool{}
	var out []string
	add := func(path string) {
		if root := resolvedRoot(path); root != "" && !seen[root] {
			seen[root] = true
			out = append(out, root)
		}
	}
	for _, r := range b.Config.rootRepos(b.Host.Home) {
		add(r)
	}
	for _, t := range b.Config.Tasks {
		add(expand(t.Repo, b.Host.Home))
	}
	for _, s := range b.openSessions() {
		add(s.Worktree)
	}
	return out
}

func (b *Broker) openSessions() []*Session {
	var rows []struct {
		ID string `json:"id"`
	}
	if err := sqlxdb.Query("SELECT id FROM harness_session WHERE ended_at IS NULL ORDER BY id", &rows); err != nil {
		return nil
	}
	var out []*Session
	for _, r := range rows {
		if s, err := b.fullSession(r.ID); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func (b *Broker) watchNow() watch {
	w := watch{repos: map[string]string{}, sessions: map[string]map[string]string{}}
	for _, repo := range b.watchedRepos() {
		w.repos[repo], _ = git(repo, "rev-parse", "HEAD")
	}
	for _, s := range b.openSessions() {
		w.sessions[s.ID] = differing(s)
	}
	return w
}

// differing is each file of s that differs from the broker's record, with
// its hash now.
func differing(s *Session) map[string]string {
	out := map[string]string{}
	paths, err := reconcile(s)
	if err != nil {
		return out
	}
	for _, p := range paths {
		out[p] = fileHash(filepath.Join(s.Worktree, p))
	}
	return out
}

// rootWriteRow is one file a root run changed in a Session's worktree.
type rootWriteRow struct {
	session, path, hash string
}

// compare is each watched repository's state after the run, and each file
// the run changed in a Session that was open before it.
func (b *Broker) compare(before watch) ([]RepoState, []rootWriteRow) {
	var repos []RepoState
	for _, repo := range b.watchedRepos() {
		head, _ := git(repo, "rev-parse", "HEAD")
		status, _ := git(repo, "status", "--porcelain")
		was, ok := before.repos[repo]
		if !ok {
			was = head
		}
		repos = append(repos, RepoState{Path: repo, HeadBefore: was, HeadAfter: head, NewCommits: was != head, Dirty: status != ""})
	}
	var writes []rootWriteRow
	for id, was := range before.sessions {
		s, err := b.fullSession(id)
		if err != nil {
			continue
		}
		for p, hash := range differing(s) {
			if prior, ok := was[p]; !ok || prior != hash {
				writes = append(writes, rootWriteRow{session: id, path: p, hash: hash})
			}
		}
	}
	return repos, writes
}

// endRootRun records the run's end: the version after, the repositories,
// the Session files it wrote, and a jfdi request resolved.
func (b *Broker) endRootRun(run RootRun, repos []RepoState, writes []rootWriteRow, stderr io.Writer) {
	if repos == nil {
		repos = []RepoState{}
	}
	js, _ := json.Marshal(repos)
	sql := fmt.Sprintf("UPDATE harness_root_run SET ended_at = %d, version_after = %s, repos = %s WHERE id = %d",
		now(), q(installedVersion(b.Env)), q(string(js)), run.ID)
	for _, w := range writes {
		sql += fmt.Sprintf(";\nINSERT OR REPLACE INTO harness_root_write(root_run_id, session_id, path, hash) VALUES (%d, %s, %s, %s)",
			run.ID, q(w.session), q(w.path), q(w.hash))
	}
	if run.Kind == "jfdi" {
		sql += fmt.Sprintf(";\nUPDATE harness_root_request SET status = 'resolved', resolved_at = %d WHERE id = %d AND status = 'released'", now(), run.Request)
	}
	if err := sqlxdb.Exec(sql); err != nil {
		fmt.Fprintf(stderr, "c3po: root run %d: record: %s\n", run.ID, err)
	}
	for _, r := range repos {
		if r.NewCommits || r.Dirty {
			fmt.Fprintf(stderr, "c3po: root run %d: %s: new commits %v, uncommitted changes %v\n", run.ID, r.Path, r.NewCommits, r.Dirty)
		}
	}
	for _, w := range writes {
		fmt.Fprintf(stderr, "c3po: root run %d wrote %s in session %s\n", run.ID, w.path, w.session)
	}
}

// rootWritten is, for each path of the Session, the hashes root runs
// recorded writing there.
func rootWritten(session string) (map[string]map[string]bool, error) {
	var rows []struct {
		Path string `json:"path"`
		Hash string `json:"hash"`
	}
	if err := sqlxdb.Query("SELECT path, hash FROM harness_root_write WHERE session_id = "+q(session), &rows); err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, r := range rows {
		if out[r.Path] == nil {
			out[r.Path] = map[string]bool{}
		}
		out[r.Path][r.Hash] = true
	}
	return out, nil
}

// requestCommand is c3po harness jfdi (and intervene) inside a Session.
func requestCommand(op string, args []string, stdout, stderr io.Writer) int {
	if brokerwire.Socket() == "" {
		fmt.Fprintf(stderr, "c3po harness %s: an agent files a request from inside its Session; the operator works in a root pane\n", op)
		return 1
	}
	return toBroker(op, args, stdout, stderr)
}
