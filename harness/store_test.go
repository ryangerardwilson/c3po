package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// Task 2.4: a refused Step has exactly one Check, refused; no Error points
// at it; and a Guard needs evidence and a removal condition.
func TestRefusedStepAndGuardInvariants(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	if err := refuseStep(s.ID, "edit", "a.txt", "hash", "stale"); err != nil {
		t.Fatal(err)
	}
	checks, err := stepChecks(s.ID, "edit")
	if err != nil || len(checks) != 1 || checks[0].Result != "refused" {
		t.Fatalf("checks %+v %v", checks, err)
	}
	step := "(SELECT MAX(id) FROM harness_step WHERE session_id = " + q(s.ID) + ")"
	for _, bad := range []string{
		"INSERT INTO harness_check(session_id, step_id, name, result) VALUES (" + q(s.ID) + ", " + step + ", 'second', 'refused')",
		"INSERT INTO harness_error(session_id, step_id, failure_class, status) VALUES (" + q(s.ID) + ", " + step + ", 'stale state', 'caught')",
		"DELETE FROM harness_check WHERE step_id = " + step,
		"UPDATE harness_step SET outcome = 'executed' WHERE id = " + step,
		"INSERT INTO harness_guard(name, kind, failure_class, evidence, removal_condition) VALUES ('g', 'refuse', 'stale state', 'seen twice', '')",
	} {
		if err := sqlxdb.Exec(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if err := recordStep(s.ID, "edit", "refused", "x", []Check{{Name: "hash", Result: "passed"}}); err == nil {
		t.Fatal("a refused step took a passed check")
	}
	if err := RecordGuard(Guard{Name: "g", Kind: "refuse", FailureClass: "stale state", Evidence: "seen twice"}); err == nil {
		t.Fatal("a guard without a removal condition was recorded")
	}
	if err := RecordGuard(Guard{Name: "g", Kind: "refuse", FailureClass: "stale state", Evidence: "seen twice", RemovalCondition: "models stop it"}); err != nil {
		t.Fatal(err)
	}
	if err := recordStep(s.ID, "edit", "executed", "a.txt", []Check{{Name: "hash", Result: "passed"}}); err != nil {
		t.Fatal(err)
	}
	if err := sqlxdb.Exec("INSERT INTO harness_error(session_id, step_id, failure_class, status) VALUES (" + q(s.ID) + ", " + step + ", 'stale state', 'survived')"); err != nil {
		t.Fatalf("an error on an executed step: %v", err)
	}
}

// Task 2.3: the rows are tagged by Session, under names that do not
// collide with tui_session, and nothing stores probability or trust.
func TestStoreHoldsNoTrustAndNoTuiCollision(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	var tables []struct {
		Name string `json:"name"`
	}
	if err := sqlxdb.Query("SELECT name FROM sqlite_master WHERE type = 'table'", &tables); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tb := range tables {
		have[tb.Name] = true
		var cols []struct {
			Name string `json:"name"`
		}
		if err := sqlxdb.Query("SELECT name FROM pragma_table_info("+q(tb.Name)+")", &cols); err != nil {
			t.Fatal(err)
		}
		for _, c := range cols {
			if n := strings.ToLower(c.Name); strings.Contains(n, "probab") || strings.Contains(n, "trust") {
				t.Fatalf("%s.%s stores a derived value", tb.Name, c.Name)
			}
		}
	}
	for _, name := range []string{"harness_session", "harness_step", "harness_check", "harness_lease", "tui_session"} {
		if !have[name] {
			t.Fatalf("no table %s", name)
		}
	}
	for _, table := range []string{"harness_step", "harness_check", "harness_lease", "harness_file"} {
		if n, err := countWhere(table, "session_id IS NULL"); err != nil || n != 0 {
			t.Fatalf("%s untagged rows %d %v", table, n, err)
		}
	}
	var rows []struct {
		TaskID   string  `json:"task_id"`
		Parent   *string `json:"parent_id"`
		Worktree string  `json:"worktree"`
		Scratch  string  `json:"scratch_dir"`
		Pane     string  `json:"tmux_pane"`
		Started  int64   `json:"started_at"`
	}
	if err := sqlxdb.Query("SELECT task_id, parent_id, worktree, scratch_dir, tmux_pane, started_at FROM harness_session WHERE id = "+q(s.ID), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("session row %v %v", rows, err)
	}
	if r := rows[0]; r.TaskID != s.TaskID || r.Parent != nil || r.Worktree != s.Worktree || r.Scratch != s.Scratch || r.Started == 0 {
		t.Fatalf("session row %+v", r)
	}
}

// A child Session has its parent's Task; the schema refuses another.
func TestAChildHasItsParentsTask(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	if err := insertTask("other", w.repo, "", ""); err != nil {
		t.Fatal(err)
	}
	child := &Session{ID: "c1", TaskID: "other", ParentID: s.ID, Agent: "claude", Repo: w.repo, Worktree: "/nowhere/c1"}
	if err := insertSession(child); err == nil {
		t.Fatal("a child with another task was recorded")
	}
}

// A broker write is a Step tagged with the Session, and the store is
// marked with nebula keep mark c3po <path>. nebula is a fake here.
func TestABrokerWriteIsMarkedForKeep(t *testing.T) {
	w := newWorld(t)
	runtime := t.TempDir()
	db := filepath.Join(runtime, "c3po.sqlite")
	writeFile(t, db, "")
	log := filepath.Join(t.TempDir(), "nebula.log")
	nebula := filepath.Join(t.TempDir(), "nebula")
	if err := os.WriteFile(nebula, []byte("#!/bin/sh\necho \"$@\" >> "+log+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_ENGINE", "")
	t.Setenv("SQLX_RUNTIME", runtime)
	t.Setenv("NEBULA_BIN", nebula)
	s := w.session()
	file := filepath.Join(s.Worktree, "a.txt")
	var out, errb bytes.Buffer
	req := brokerwire.Request{Op: "patch", Dir: s.Worktree, Args: []string{"patch", "a.txt", "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE"}}
	if code := w.broker.write(s, req, &out, &errb); code != 0 {
		t.Fatalf("exit %d %s %s", code, out.String(), errb.String())
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'executed'"); err != nil || n != 1 {
		t.Fatalf("steps %d %v", n, err)
	}
	if !strings.Contains(readFile(t, log), "keep mark c3po "+db) {
		t.Fatalf("no keep mark: %q", readFile(t, log))
	}
}
