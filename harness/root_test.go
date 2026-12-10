package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// operator runs c3po harness root as the operator would, with this
// world's broker.
func (w *world) operator(args ...string) (string, string, int) {
	w.t.Helper()
	var out, errb bytes.Buffer
	code := w.broker.root(args, strings.NewReader(""), &out, &errb)
	return out.String(), errb.String(), code
}

func requestStatus(t *testing.T, id string) string {
	t.Helper()
	n, _ := strconv.Atoi(id)
	r, err := rootRequest(n)
	if err != nil {
		t.Fatal(err)
	}
	return r.Status
}

// fixInstalledVersion makes the version after a run fixed.
func fixInstalledVersion(t *testing.T, v string) {
	t.Helper()
	old := installedVersion
	installedVersion = func([]string) string { return v }
	t.Cleanup(func() { installedVersion = old })
}

// An agent's jfdi files a request and starts nothing; from inside the
// sandbox it cannot release, decline, or run root.
func TestNoAgentStartsJfdiWithoutTheKey(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	out, code := w.inside(abc, abc.Worktree, w.broker.Self, "harness", "jfdi", "rotate", "the", "deploy", "key", "--context", "the old one leaked")
	if code != 0 || !strings.Contains(out, "filed jfdi request 1") {
		t.Fatalf("jfdi: %d %s", code, out)
	}
	r, _ := rootRequest(1)
	if r.Status != "requested" || r.Want != "rotate the deploy key\n\nthe old one leaked" || r.Peer != a || r.Kind != "jfdi" {
		t.Fatalf("request %+v", r)
	}
	if w.desk.marks[a] != "jfdi 1 pending" {
		t.Fatalf("mark %q", w.desk.marks[a])
	}
	for _, args := range [][]string{{"root", "release", "1"}, {"root", "decline", "1"}, {"root", "run", "1"}, {"root", "start"}} {
		if out, code := w.inside(abc, abc.Worktree, append([]string{w.broker.Self, "harness"}, args...)...); code == 0 {
			t.Fatalf("%v inside a Session: %s", args, out)
		}
	}
	if requestStatus(t, "1") != "requested" || len(w.desk.started) != 0 {
		t.Fatal("an agent moved its request or started root")
	}
	if n, _ := countWhere("harness_root_run", "1"); n != 0 {
		t.Fatal("a root run exists")
	}
	t.Setenv("C3PO_SESSION", abc.ID)
	if _, errs, code := w.operator("release", "1"); code == 0 || !strings.Contains(errs, "only the operator") {
		t.Fatalf("release with a Session in the environment: %s", errs)
	}
}

// The agent that filed jfdi stays on it until the root run ends or the
// operator declines it, then prints that outcome.
func TestWatchJFDIReportsTheOutcome(t *testing.T) {
	w := newWorld(t)
	abc, _ := w.peerSession("abc 3")
	out, _, code := w.ask(abc, "", "jfdi", "add", "two", "numbers")
	if code != 0 || !strings.Contains(out, "watch jfdi 1") {
		t.Fatalf("jfdi: %d %s", code, out)
	}
	fastWatch(t, 2*time.Second)
	type result struct {
		out, errs string
		code      int
	}
	ch := make(chan result, 1)
	go func() {
		out, errs, code := w.ask(abc, "", "watch", "jfdi", "1")
		ch <- result{out, errs, code}
	}()
	time.Sleep(40 * time.Millisecond)
	if _, errs, code := w.operator("decline", "1"); code != 0 {
		t.Fatalf("decline: %d %s", code, errs)
	}
	got := <-ch
	if got.code != 0 || !strings.Contains(got.out, "jfdi 1 declined") {
		t.Fatalf("watch jfdi %d %q %s", got.code, got.out, got.errs)
	}
}

// fastWatch makes watch look often and give up after limit.
func fastWatch(t *testing.T, limit time.Duration) {
	t.Helper()
	prevEvery, prevLimit := watchEvery, watchLimit
	watchEvery = 15 * time.Millisecond
	watchLimit = limit
	t.Cleanup(func() { watchEvery, watchLimit = prevEvery, prevLimit })
}

// A root agent stays in its pane after it writes its summary, so the
// watch returns on the summary and leaves the run's end to the process.
// A released run with no summary is watched until the deadline.
func TestWatchJFDIReturnsOnTheSummary(t *testing.T) {
	w := newWorld(t)
	abc, _ := w.peerSession("abc 3")
	w.desk.rootPeer = openTestPeer(t, "--root")
	w.desk.place("root 1", w.desk.rootPeer)
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", RootArgs: []string{"-c",
		"echo 'added them' > \"$C3PO_ROOT_SUMMARY\"", "{prompt}"}}}
	if _, errs, code := w.ask(abc, "", "jfdi", "add", "two", "numbers"); code != 0 {
		t.Fatal(errs)
	}
	if _, errs, code := w.operator("release", "1"); code != 0 {
		t.Fatalf("release: %s", errs)
	}
	limit := 150 * time.Millisecond
	fastWatch(t, limit)
	summary := filepath.Join(w.broker.Root, "root-runs", "1", "summary")
	for _, body := range []string{"", " \n\n"} {
		if body != "" {
			writeFile(t, summary, body)
		}
		start := time.Now()
		out, errs, code := w.ask(abc, "", "watch", "jfdi", "1")
		if code != 1 || time.Since(start) < limit || !strings.Contains(errs, "still released") || strings.Contains(out, "summary") {
			t.Fatalf("watch with summary file %q: %d %q %s", body, code, out, errs)
		}
	}
	writeFile(t, summary, "adding them\nsecond line\n")
	out, errs, code := w.ask(abc, "", "watch", "jfdi", "1")
	if code != 0 || out != "jfdi 1 released, root run 1\nsummary: adding them\n" {
		t.Fatalf("watch with a summary: %d %q %s", code, out, errs)
	}
	if runs, _ := rootRuns("r.id = 1"); requestStatus(t, "1") != "released" || runs[0].EndedAt != 0 {
		t.Fatal("the watch ended the run or resolved the request")
	}
	if _, errs, code := w.operator("run", "1"); code != 0 {
		t.Fatalf("run: %s", errs)
	}
	out, errs, code = w.ask(abc, "", "watch", "jfdi", "1")
	if code != 0 || !strings.HasPrefix(out, "jfdi 1 ended, root run 1\nsummary: added them\n") {
		t.Fatalf("watch an ended run: %d %q %s", code, out, errs)
	}
}

// The operator's release starts an unconfined jfdi run in a root pane;
// the run is recorded around and its Session writes are not bypasses.
func TestAReleasedJfdiRunsAndIsRecorded(t *testing.T) {
	w := newWorld(t)
	fixInstalledVersion(t, "9.9.9+after")
	abc, a := w.peerSession("abc 3")
	w.desk.rootPeer = openTestPeer(t, "--root")
	w.desk.place("root 1", w.desk.rootPeer)
	if _, errs, code := w.ask(abc, "", "jfdi", "fix", "the", "file"); code != 0 {
		t.Fatal(errs)
	}
	target := filepath.Join(abc.Worktree, "a.txt")
	w.broker.Config.Root.Repos = []string{w.repo}
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", RootArgs: []string{"-c",
		"printf 'root\\n' > " + target + " && git -C " + w.repo + " -c user.name=r -c user.email=r@x -c commit.gpgsign=false commit -q --allow-empty -m root" +
			" && echo 'fixed a.txt by hand' > \"$C3PO_ROOT_SUMMARY\"", "{prompt}"}}}
	out, errs, code := w.operator("release", "1")
	if code != 0 || !strings.Contains(out, "jfdi run 1 at root 1") {
		t.Fatalf("release: %s %s", out, errs)
	}
	if len(w.desk.started) != 1 || strings.Join(w.desk.started[0], " ") != w.desk.rootPeer+" jfdi "+w.broker.Self+" harness root run 1" {
		t.Fatalf("started %q", w.desk.started)
	}
	if requestStatus(t, "1") != "released" || w.desk.marks[a] != "" {
		t.Fatal("the request was not released or the mark stayed")
	}
	if _, _, code := w.operator("release", "1"); code == 0 {
		t.Fatal("a request was released twice")
	}
	// The pane runs the run, as tesseract started it.
	if _, errs, code := w.operator("run", "1"); code != 0 {
		t.Fatalf("run: %s", errs)
	}
	if readFile(t, target) != "root\n" {
		t.Fatal("the jfdi run was confined")
	}
	runs, _ := rootRuns("r.id = 1")
	r := runs[0]
	if r.EndedAt == 0 || r.VersionAfter != "9.9.9+after" || r.VersionBefore == "" || r.Mode != "jfdi" || r.Peer != w.desk.rootPeer {
		t.Fatalf("run %+v", r)
	}
	if !strings.Contains(r.Repos, `"path":"`+resolvedRoot(w.repo)+`"`) || !strings.Contains(r.Repos, `"new_commits":true`) {
		t.Fatalf("repos %s", r.Repos)
	}
	if n, _ := countWhere("harness_root_write", "root_run_id = 1 AND session_id = "+q(abc.ID)+" AND path = 'a.txt' AND hash = "+q(fileHash(target))); n != 1 {
		t.Fatal("the run's write was not recorded")
	}
	if bypass, _ := reconcile(abc); len(bypass) != 0 {
		t.Fatalf("a root write was called a bypass: %v", bypass)
	}
	if requestStatus(t, "1") != "resolved" {
		t.Fatal("the jfdi request was not resolved")
	}
	if n := w.desk.noticesFor(a); len(n) == 0 || !strings.Contains(n[len(n)-1], "fixed a.txt by hand") {
		t.Fatalf("the requester was not told the summary: %q", n)
	}
	if len(w.desk.ended) != 1 {
		t.Fatal("the root pane was not given back")
	}
	if _, _, code := w.operator("run", "1"); code == 0 {
		t.Fatal("a run ran twice")
	}
	// Unexplained until the operator notes the harness change.
	if out, _, _ := w.operator("unexplained"); !strings.HasPrefix(out, "1\tjfdi\tclaude\tended\tunexplained\tfix the file") {
		t.Fatalf("unexplained %q", out)
	}
	if _, errs, code := w.operator("explain", "1", "a", "broker", "op", "to", "restore", "a", "file"); code != 0 {
		t.Fatal(errs)
	}
	if out, _, _ := w.operator("unexplained"); out != "" {
		t.Fatalf("still unexplained: %q", out)
	}
	if _, _, code := w.operator("explain", "1", "again"); code == 0 {
		t.Fatal("a run was explained twice")
	}
}

func TestDeclineAndPending(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	w.ask(abc, "", "jfdi", "one")
	w.ask(abc, "", "jfdi", "two")
	out, _, _ := w.operator("pending", "--peer", a, "--json")
	if !strings.Contains(out, `"want":"one"`) || !strings.Contains(out, `"want":"two"`) {
		t.Fatalf("pending %s", out)
	}
	if _, errs, code := w.operator("decline", "1"); code != 0 {
		t.Fatal(errs)
	}
	if requestStatus(t, "1") != "declined" || w.desk.marks[a] != "" {
		t.Fatal("decline")
	}
	if out, _, _ := w.operator("pending"); strings.Contains(out, "one") || !strings.Contains(out, "two") {
		t.Fatalf("pending after decline %q", out)
	}
	if _, _, code := w.operator("release", "2"); code == 0 {
		t.Fatal("a release with no root pane")
	}
	if requestStatus(t, "2") != "requested" {
		t.Fatal("a failed release moved the request")
	}
}

// The operator starts a run in a root pane with no request; anywhere else
// it is refused.
func TestRootStartInARootPane(t *testing.T) {
	w := newWorld(t)
	fixInstalledVersion(t, "x")
	root := openTestPeer(t, "--root")
	work := openTestPeer(t)
	w.desk.panes = map[string]string{"%1": root, "%2": work}
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", RootArgs: []string{"-c", "exit 0"}}}
	t.Setenv("TMUX_PANE", "%2")
	if _, _, code := w.operator("start"); code == 0 {
		t.Fatal("root start in a work pane")
	}
	t.Setenv("TMUX_PANE", "%1")
	if _, errs, code := w.operator("start"); code != 0 {
		t.Fatal(errs)
	}
	runs, _ := rootRuns("1")
	if len(runs) != 1 || runs[0].Request != 0 || runs[0].Mode != "jfdi" || runs[0].EndedAt == 0 {
		t.Fatalf("runs %+v", runs)
	}
	os.Unsetenv("TMUX_PANE")
}

// An intervention cites a refused Step of the requesting Session, the
// latest by default, and nothing is filed without one.
func TestAnInterventionCitesARefusal(t *testing.T) {
	w := newWorld(t)
	abc, a := w.peerSession("abc 3")
	other, _ := w.peerSession("abc 4")
	if _, errs, code := w.ask(abc, "", "intervene", "let", "it", "push"); code != 1 || !strings.Contains(errs, "no refused Step") {
		t.Fatalf("an intervention with nothing to cite: %s", errs)
	}
	if err := refuseStep(abc.ID, "push", "origin tags", "git", "tags are not pushed"); err != nil {
		t.Fatal(err)
	}
	if err := refuseStep(other.ID, "edit", "x", "worktree", "no"); err != nil {
		t.Fatal(err)
	}
	var steps []struct {
		ID int `json:"id"`
	}
	sqlxdbQuery(t, "SELECT id FROM harness_step WHERE session_id = "+q(other.ID), &steps)
	if _, _, code := w.ask(abc, "", "intervene", "--step", strconv.Itoa(steps[0].ID), "x"); code != 1 {
		t.Fatal("an intervention cited another Session's Step")
	}
	out, errs, code := w.ask(abc, "", "intervene", "let", "the", "broker", "push", "tags", "--context", "release needs a tag")
	if code != 0 || !strings.Contains(out, "filed intervention request") {
		t.Fatalf("intervene: %s", errs)
	}
	rows, _ := rootRequests("r.kind = 'intervention'")
	if len(rows) != 1 || rows[0].Guard != "git" || rows[0].RefusedAction != "push" || rows[0].Want != "let the broker push tags\n\nrelease needs a tag" {
		t.Fatalf("request %+v", rows)
	}
	if w.desk.marks[a] == "" {
		t.Fatal("the pane was not marked")
	}
	if out, _, _ := w.operator("pending"); !strings.Contains(out, "refused push by git: origin tags") {
		t.Fatalf("pending %q", out)
	}
	// A release records an interventionist run.
	w.desk.rootPeer = openTestPeer(t, "--root")
	if _, errs, code := w.operator("release", strconv.Itoa(rows[0].ID)); code != 0 {
		t.Fatal(errs)
	}
	if runs, _ := rootRuns("1"); len(runs) != 1 || runs[0].Mode != "interventionist" {
		t.Fatalf("runs %+v", runs)
	}
}

func sqlxdbQuery(t *testing.T, sql string, dest any) {
	t.Helper()
	if err := sqlxdb.Query(sql, dest); err != nil {
		t.Fatal(err)
	}
}
