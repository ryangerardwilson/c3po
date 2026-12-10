package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

const day = int64(24 * 60 * 60)

// endAt ends s as if at unix time t.
func endAt(t *testing.T, s *Session, at int64) {
	t.Helper()
	old := now
	now = func() int64 { return at }
	defer func() { now = old }()
	if err := endSession(s); err != nil {
		t.Fatal(err)
	}
}

// age sets path's modification time to unix time at.
func age(t *testing.T, path string, at int64) {
	t.Helper()
	if err := os.Chtimes(path, time.Unix(at, 0), time.Unix(at, 0)); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func sweepOnce(t *testing.T, b *Broker) string {
	t.Helper()
	var errb bytes.Buffer
	b.sweep(&errb)
	return errb.String()
}

// An ended Session unused for 30 days loses its worktree, through git
// worktree remove, and its directory. One whose worktree has work keeps
// the worktree and loses only scratch and build. Open, recently ended,
// recently touched, and unrecorded directories stay.
func TestTheSweepRemovesEndedSessionsUnusedFor30Days(t *testing.T) {
	w := newWorld(t)
	old, recent := now()-40*day, now()-5*day
	clean, dirty, ended, touched, open := w.session(), w.session(), w.session(), w.session(), w.session()
	writeFile(t, filepath.Join(dirty.Worktree, "wip.txt"), "unsaved\n")
	endAt(t, clean, old)
	endAt(t, dirty, old)
	endAt(t, ended, recent)
	endAt(t, touched, old)
	stray := filepath.Join(w.broker.Root, "sessions", "stray")
	writeFile(t, filepath.Join(stray, "note"), "x\n")
	for _, dir := range []string{filepath.Dir(clean.Worktree), filepath.Dir(dirty.Worktree), filepath.Dir(ended.Worktree), filepath.Dir(open.Worktree), stray} {
		age(t, dir, old)
	}
	out := sweepOnce(t, w.broker)
	if !strings.Contains(out, "removed 5 ended harness paths unused for 30 days") {
		t.Fatalf("sweep said %q", out)
	}
	if exists(filepath.Dir(clean.Worktree)) {
		t.Fatal("the clean ended Session's directory is still there")
	}
	if list, _ := git(w.repo, "worktree", "list", "--porcelain"); strings.Contains(list, clean.Worktree) {
		t.Fatalf("git still lists the removed worktree:\n%s", list)
	}
	if !exists(filepath.Join(dirty.Worktree, "wip.txt")) || exists(dirty.Scratch) || exists(dirty.Build) {
		t.Fatal("a worktree with work was removed, or its scratch and build were kept")
	}
	for _, s := range []*Session{ended, touched, open} {
		if !exists(s.Worktree) || !exists(s.Scratch) || !exists(s.Build) {
			t.Fatalf("session %s lost a directory", s.ID)
		}
	}
	if !exists(stray) {
		t.Fatal("a directory with no Session was removed")
	}
	if out := sweepOnce(t, w.broker); out != "" {
		t.Fatalf("a second sweep said %q", out)
	}
}

// An ended root run's directory goes after 30 days; a running one stays.
func TestTheSweepRemovesEndedRootRuns(t *testing.T) {
	w := newWorld(t)
	peer := openTestPeer(t, "--root")
	old := now() - 40*day
	if err := sqlxdb.Exec("INSERT INTO harness_root_run(id, peer_id, agent, mode, version_before, started_at, ended_at) VALUES " +
		"(1, " + q(peer) + ", 'claude', 'jfdi', '1.5.0', " + itoa(int(old)) + ", " + itoa(int(old)) + "), " +
		"(2, " + q(peer) + ", 'claude', 'jfdi', '1.5.0', " + itoa(int(old)) + ", NULL)"); err != nil {
		t.Fatal(err)
	}
	runs := filepath.Join(w.broker.Root, "root-runs")
	for _, id := range []string{"1", "2", "3"} {
		writeFile(t, filepath.Join(runs, id, "summary"), "done\n")
		age(t, filepath.Join(runs, id), old)
	}
	sweepOnce(t, w.broker)
	if exists(filepath.Join(runs, "1")) || !exists(filepath.Join(runs, "2")) || !exists(filepath.Join(runs, "3")) {
		t.Fatal("the sweep did not remove exactly the ended root run")
	}
}

// A task's log goes 30 days after its child ended, never while the child
// is open.
func TestTheSweepRemovesEndedAssignmentLogs(t *testing.T) {
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	w.broker.Config.Agents["claude"] = agentConfig{Binary: "/bin/sh", TaskArgs: []string{"-c", "true"}}
	old := startAssignment
	startAssignment = func(*Broker, int) error { return nil }
	t.Cleanup(func() { startAssignment = old })
	abc, a := w.peerSession("abc 3")
	_, x := w.peerSession("xyz 1")
	harness(t, "link", "grant", a, x, "task")
	if _, errs, code := w.ask(abc, "", "send", "xyz", "1", "task", "--body", "go"); code != 0 {
		t.Fatalf("send task: %s", errs)
	}
	var rows []struct {
		ID    int    `json:"message_id"`
		Child string `json:"child_session_id"`
	}
	sqlxdbQuery(t, "SELECT message_id, child_session_id FROM harness_assignment", &rows)
	if len(rows) != 1 {
		t.Fatalf("assignments %+v", rows)
	}
	log := w.broker.assignmentLog(rows[0].ID)
	writeFile(t, log, "ran\n")
	long := now() - 40*day
	age(t, log, long)
	sweepOnce(t, w.broker)
	if !exists(log) {
		t.Fatal("the log of an open task child was removed")
	}
	child, err := w.broker.fullSession(rows[0].Child)
	if err != nil {
		t.Fatal(err)
	}
	endAt(t, child, long)
	sweepOnce(t, w.broker)
	if exists(log) {
		t.Fatal("the log of a task ended 40 days ago is still there")
	}
}
