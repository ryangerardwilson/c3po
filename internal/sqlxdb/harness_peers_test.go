package sqlxdb

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// migrateTo applies every migration up to and including version.
func migrateTo(t *testing.T, version int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "c3po.sqlite")
	if err := sqliteExec(path, migrationTable); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations() {
		if m.version > version {
			break
		}
		if err := sqliteExec(path, migrationScript(m)); err != nil {
			t.Fatalf("version %d: %v", m.version, err)
		}
	}
	return path
}

// rerun applies migration version's sql again, outside the ledger.
func rerun(t *testing.T, path string, version int) {
	t.Helper()
	m := migrations()[version-1]
	if err := sqliteExec(path, ".bail on\nBEGIN IMMEDIATE;\n"+m.sql+";\nCOMMIT;\n"); err != nil {
		t.Fatalf("version %d again: %v", m.version, err)
	}
}

func wantJSON(t *testing.T, path, sql, want string) {
	t.Helper()
	raw, err := sqliteRun(path, sql, true)
	if err != nil || compact(raw) != compact(want) {
		t.Fatalf("%s\n got %s\nwant %s %v", sql, compact(raw), want, err)
	}
}

func refused(t *testing.T, path, sql, why string) {
	t.Helper()
	if err := sqliteExec(path, sql); err == nil {
		t.Fatalf("%s: %s", why, sql)
	}
}

func noDanglingKeys(t *testing.T, path string) {
	t.Helper()
	if raw, err := sqliteRun(path, "PRAGMA foreign_key_check", true); err != nil || compact(raw) != "" {
		t.Fatalf("foreign keys %q %v", raw, err)
	}
}

// Version 16 adds peers. A store at version 15 keeps every Session, Step,
// and File; a Session names at most one harnessed peer, only at the top
// level, and a peer has at most one open Session.
func TestHarnessPeersKeepsSessions(t *testing.T) {
	path := migrateTo(t, 15)
	rows := "INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at) " +
		"VALUES ('s1', 't1', 'claude', NULL, '/r', '/w1', 'b', 'h', '/s', '/b', 1), ('s2', 't1', 'claude', 's1', '/r', '/w2', 'b', 'h', '/s', '/b', 2);\n" +
		"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome) VALUES (3, 's2', 'edit', 1, 'executed');\n" +
		"INSERT INTO harness_file(session_id, path, hash) VALUES ('s1', 'a', 'h')"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	if err := migrate(path); err != nil {
		t.Fatal(err)
	}
	if err := sqliteExec(path, "INSERT INTO harness_peer(id, kind, opened_at) VALUES ('p1', 'harnessed', 1), ('r1', 'root', 1);\n"+
		"UPDATE harness_session SET peer_id = 'p1' WHERE id = 's1'"); err != nil {
		t.Fatal(err)
	}
	rerun(t, path, 16)
	rerun(t, path, 16)
	wantJSON(t, path, "SELECT id, parent_id, peer_id FROM harness_session ORDER BY id",
		`[{"id":"s1","parent_id":null,"peer_id":"p1"},{"id":"s2","parent_id":"s1","peer_id":null}]`)
	wantJSON(t, path, "SELECT s.id, f.path FROM harness_step s JOIN harness_file f ON f.session_id = 's1' ORDER BY s.id", `[{"id":3,"path":"a"}]`)
	noDanglingKeys(t, path)
	session := func(id, parent, peer string) string {
		return "INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) " +
			"VALUES ('" + id + "', 't1', 'claude', " + parent + ", '/r', '/w" + id + "', 'b', 'h', '/s', '/b', 3, " + peer + ")"
	}
	refused(t, path, session("s3", "NULL", "'p1'"), "a peer opened a second session")
	refused(t, path, session("s4", "'s1'", "'p1'"), "a child named a peer")
	refused(t, path, session("s6", "NULL", "'nope'"), "a session named a peer that does not exist")
	refused(t, path, session("s7", "'s9'", "NULL"), "a child joined a task through a parent that does not exist")
	if err := sqliteExec(path, "UPDATE harness_session SET ended_at = 9 WHERE id = 's1';\n"+session("s8", "NULL", "'p1'")); err != nil {
		t.Fatalf("a peer whose session ended could not open another: %v", err)
	}
}

// Version 23 lets a top-level Session name a root peer, the operator's
// agent in the root session. Before it a root peer is refused; after it a
// top-level Session names one, a child still names none, a peer that does
// not exist or is neither harnessed nor root is still refused, and a
// root peer still has one open Session. It is safe to apply twice.
func TestHarnessSessionRootPeer(t *testing.T) {
	path := migrateTo(t, 22)
	session := func(id, parent, peer string) string {
		return "INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) " +
			"VALUES ('" + id + "', 't1', 'claude', " + parent + ", '/r', '/w" + id + "', '', '', '/s', '/b', 3, " + peer + ")"
	}
	if err := sqliteExec(path, "INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running');\n"+
		"INSERT INTO harness_peer(id, kind, opened_at) VALUES ('p1', 'harnessed', 1), ('r1', 'root', 1)"); err != nil {
		t.Fatal(err)
	}
	refused(t, path, session("s0", "NULL", "'r1'"), "a session named a root peer before version 23")
	if err := migrate(path); err != nil {
		t.Fatal(err)
	}
	rerun(t, path, 23)
	rerun(t, path, 23)
	if err := sqliteExec(path, session("s1", "NULL", "'r1'")+";\n"+session("s2", "NULL", "'p1'")+";\n"+session("s3", "'s1'", "NULL")); err != nil {
		t.Fatalf("a top-level session could not name its root peer: %v", err)
	}
	refused(t, path, session("s4", "'s1'", "'r1'"), "a child named a root peer")
	refused(t, path, session("s5", "NULL", "'r1'"), "a root peer opened a second session")
	refused(t, path, session("s6", "NULL", "'nope'"), "a session named a peer that does not exist")
	refused(t, path, "UPDATE harness_session SET peer_id = 'r1' WHERE id = 's3'", "a child took a root peer")
	wantJSON(t, path, "SELECT id, parent_id, peer_id FROM harness_session ORDER BY id",
		`[{"id":"s1","parent_id":null,"peer_id":"r1"},{"id":"s2","parent_id":null,"peer_id":"p1"},{"id":"s3","parent_id":"s1","peer_id":null}]`)
	noDanglingKeys(t, path)
}

// Version 17 adds links, messages, and receipts. A link joins two
// harnessed peers, stands until revoked once, and is unique while it
// stands; a message is an executed message Step to a harnessed peer and
// never changes.
func TestHarnessLinksAndMessagesHoldTheirRules(t *testing.T) {
	path := migrateTo(t, 17)
	rerun(t, path, 17)
	rows := "INSERT INTO harness_peer(id, kind, opened_at) VALUES ('a', 'harnessed', 1), ('b', 'harnessed', 1), ('r', 'root', 1);\n" +
		"INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) " +
		"VALUES ('s1', 't1', 'claude', '/r', '/w1', 'b', 'h', '/s', '/b', 1, 'a');\n" +
		"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome) VALUES (1, 's1', 'message', 1, 'executed'), (2, 's1', 'message', 1, 'refused'), (3, 's1', 'edit', 1, 'executed'), (4, 's1', 'message', 1, 'executed');\n" +
		"INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'report', 1)"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'report', 2)", "a second standing link")
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'r', 'report', 2)", "a link to a root peer")
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('r', 'a', 'task', 2)", "a link from a root peer")
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'a', 'task', 2)", "a link to itself")
	refused(t, path, "UPDATE harness_link SET allows = 'task'", "a link changed what it allows")
	if err := sqliteExec(path, "UPDATE harness_link SET revoked_at = 5"); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "UPDATE harness_link SET revoked_at = 6", "a revoked link was revoked again")
	if err := sqliteExec(path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'report', 7)"); err != nil {
		t.Fatalf("a link could not be granted again after a revoke: %v", err)
	}
	msg := func(step int, to, body string) string {
		return "INSERT INTO harness_message(from_session_id, to_peer_id, kind, body, body_sha256, address_as_typed, step_id, sent_at) " +
			"VALUES ('s1', '" + to + "', 'report', '" + body + "', '" + strings.Repeat("0", 64) + "', 'xyz 1', " + strconv.Itoa(step) + ", 1)"
	}
	refused(t, path, msg(2, "b", "hi"), "a refused step carried a message")
	refused(t, path, msg(3, "b", "hi"), "an edit step carried a message")
	refused(t, path, msg(1, "r", "hi"), "a message went to a root peer")
	refused(t, path, msg(1, "b", ""), "an empty message")
	if err := sqliteExec(path, msg(1, "b", "hi")); err != nil {
		t.Fatal(err)
	}
	refused(t, path, msg(1, "b", "again"), "two messages on one step")
	refused(t, path, "UPDATE harness_message SET body = 'changed'", "a message changed")
	refused(t, path, "DELETE FROM harness_message", "a message was deleted")
	big := strings.Repeat("x", 32769)
	refused(t, path, msg(4, "b", big), "a body over 32768 bytes")
	if err := sqliteExec(path, msg(4, "b", big[:32768])); err != nil {
		t.Fatalf("a 32768-byte body: %v", err)
	}
	noDanglingKeys(t, path)
}

// Version 18 adds assignments: only a task has one, at most one, and its
// child sits under the recipient's open Session with no pane or peer.
func TestHarnessAssignmentsHoldTheirRules(t *testing.T) {
	path := migrateTo(t, 18)
	rerun(t, path, 18)
	sum := strings.Repeat("0", 64)
	rows := "INSERT INTO harness_peer(id, kind, opened_at) VALUES ('a', 'harnessed', 1), ('b', 'harnessed', 1);\n" +
		"INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running'), ('t2', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id, tmux_pane) VALUES " +
		"('sa', 't1', 'claude', NULL, '/r', '/wa', 'b', 'h', '/s', '/b', 1, 'a', '%1'), ('sb', 't2', 'claude', NULL, '/r', '/wb', 'b', 'h', '/s', '/b', 1, 'b', '%2'), " +
		"('child', 't2', 'claude', 'sb', '/r', '/wc', 'b', 'h', '/s', '/b', 1, NULL, ''), ('wrong', 't1', 'claude', 'sa', '/r', '/ww', 'b', 'h', '/s', '/b', 1, NULL, ''), " +
		"('paned', 't2', 'claude', 'sb', '/r', '/wp', 'b', 'h', '/s', '/b', 1, NULL, '%2');\n" +
		"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome) VALUES (1, 'sa', 'message', 1, 'executed'), (2, 'sa', 'message', 1, 'executed');\n" +
		"INSERT INTO harness_message(id, from_session_id, to_peer_id, kind, body, body_sha256, address_as_typed, step_id, sent_at) VALUES " +
		"(1, 'sa', 'b', 'task', 'do it', '" + sum + "', 'xyz 1', 1, 1), (2, 'sa', 'b', 'report', 'fyi', '" + sum + "', 'xyz 1', 2, 1)"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES (2, 'child', 1)", "a report got an assignment")
	refused(t, path, "INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES (1, 'wrong', 1)", "a child under another peer")
	refused(t, path, "INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES (1, 'paned', 1)", "a task child with a pane")
	if err := sqliteExec(path, "INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES (1, 'child', 1)"); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES (1, 'child', 2)", "a second assignment")
	refused(t, path, "UPDATE harness_assignment SET started_at = 3", "an assignment changed")
	noDanglingKeys(t, path)
}

// Version 19 adds harness_version to Sessions and keeps the peer rules.
func TestHarnessSessionVersionKeepsRowsAndRules(t *testing.T) {
	path := migrateTo(t, 18)
	rows := "INSERT INTO harness_peer(id, kind, opened_at) VALUES ('p1', 'harnessed', 1);\n" +
		"INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) " +
		"VALUES ('s1', 't1', 'claude', '/r', '/w1', 'b', 'h', '/s', '/b', 1, 'p1')"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	if err := migrate(path); err != nil {
		t.Fatal(err)
	}
	if err := sqliteExec(path, "UPDATE harness_session SET harness_version = '1.1.0+abc'"); err != nil {
		t.Fatal(err)
	}
	rerun(t, path, 19)
	wantJSON(t, path, "SELECT id, peer_id, harness_version FROM harness_session", `[{"id":"s1","peer_id":"p1","harness_version":"1.1.0+abc"}]`)
	refused(t, path, "INSERT INTO harness_session(id, task_id, agent, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) "+
		"VALUES ('s2', 't1', 'claude', '/r', '/w2', 'b', 'h', '/s', '/b', 1, 'p1')", "the peer index was lost")
	refused(t, path, "INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) "+
		"VALUES ('s3', 't1', 'claude', 's1', '/r', '/w3', 'b', 'h', '/s', '/b', 1, NULL); "+
		"INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) "+
		"VALUES ('s4', 't1', 'claude', 's1', '/r', '/w4', 'b', 'h', '/s', '/b', 1, 'p1')", "the peer trigger was lost")
	noDanglingKeys(t, path)
}

// Version 20 adds root requests, runs, and writes with their rules.
func TestHarnessRootHoldsItsRules(t *testing.T) {
	path := migrateTo(t, 20)
	rerun(t, path, 20)
	rows := "INSERT INTO harness_peer(id, kind, opened_at) VALUES ('a', 'harnessed', 1), ('r', 'root', 1);\n" +
		"INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id) " +
		"VALUES ('s1', 't1', 'claude', '/r', '/w1', 'b', 'h', '/s', '/b', 1, 'a'), ('s2', 't1', 'claude', '/r', '/w2', 'b', 'h', '/s', '/b', 1, NULL);\n" +
		"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome) VALUES (1, 's1', 'edit', 1, 'refused'), (2, 's1', 'edit', 1, 'executed'), (3, 's2', 'edit', 1, 'refused')"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	req := func(kind, step string) string {
		return "INSERT INTO harness_root_request(kind, requested_by_session_id, refused_step_id, want, status, requested_at) VALUES ('" +
			kind + "', 's1', " + step + ", 'fix it', 'requested', 1)"
	}
	refused(t, path, req("intervention", "NULL"), "an intervention without a refused step")
	refused(t, path, req("intervention", "2"), "an intervention citing an executed step")
	refused(t, path, req("intervention", "3"), "an intervention citing another session's step")
	refused(t, path, "INSERT INTO harness_root_request(kind, requested_by_session_id, want, status, requested_at) VALUES ('jfdi', 's1', 'x', 'released', 1)", "a request born released")
	if err := sqliteExec(path, req("intervention", "1")+";\n"+req("jfdi", "NULL")); err != nil {
		t.Fatal(err)
	}
	run := func(mode, request string) string {
		return "INSERT INTO harness_root_run(peer_id, agent, mode, request_id, version_before, started_at) VALUES ('r', 'claude', '" + mode + "', " + request + ", '1.1.0', 1)"
	}
	refused(t, path, run("jfdi", "2"), "a run from a request that was not released")
	refused(t, path, "UPDATE harness_root_request SET status = 'resolved' WHERE id = 2", "requested jumped to resolved")
	if err := sqliteExec(path, "UPDATE harness_root_request SET status = 'released', released_at = 2"); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "UPDATE harness_root_request SET status = 'requested' WHERE id = 2", "a release was taken back")
	refused(t, path, run("interventionist", "2"), "an interventionist run from a jfdi request")
	refused(t, path, run("jfdi", "1"), "a jfdi run from an intervention")
	refused(t, path, run("interventionist", "NULL"), "an interventionist run without a request")
	refused(t, path, "INSERT INTO harness_root_run(peer_id, agent, mode, version_before, started_at) VALUES ('a', 'claude', 'jfdi', '1.1.0', 1)", "a root run in a harnessed peer")
	if err := sqliteExec(path, run("interventionist", "1")+";\n"+run("jfdi", "2")+";\n"+run("jfdi", "NULL")); err != nil {
		t.Fatal(err)
	}
	refused(t, path, run("jfdi", "2"), "a request ran twice")
	if err := sqliteExec(path, "UPDATE harness_root_run SET ended_at = 5, version_after = '1.1.0' WHERE id = 2;\n"+
		"UPDATE harness_root_run SET explained_by = 'a guard for deploy keys' WHERE id = 2;\n"+
		"INSERT INTO harness_root_write(root_run_id, session_id, path, hash) VALUES (2, 's1', 'a.txt', 'h')"); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "UPDATE harness_root_run SET ended_at = 6 WHERE id = 2", "a run ended twice")
	refused(t, path, "UPDATE harness_root_run SET explained_by = 'other' WHERE id = 2", "a run was explained twice")
	refused(t, path, "UPDATE harness_root_run SET mode = 'jfdi' WHERE id = 1", "a run changed mode")
	noDanglingKeys(t, path)
}

// Version 21 lets a guard record the intervention that added or changed
// it; Checks keep pointing at their guard.
func TestHarnessGuardRequestKeepsGuards(t *testing.T) {
	path := migrateTo(t, 20)
	rows := "INSERT INTO harness_guard(id, name, kind, failure_class, evidence, removal_condition) VALUES (4, 'git', 'refuse', 'push', 'e', 'r');\n" +
		"INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, repo, worktree, branch, base, scratch_dir, build_dir, started_at) VALUES ('s1', 't1', 'claude', '/r', '/w1', 'b', 'h', '/s', '/b', 1);\n" +
		"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome) VALUES (1, 's1', 'push', 1, 'refused');\n" +
		"INSERT INTO harness_check(session_id, step_id, guard_id, name, result) VALUES ('s1', 1, 4, 'git', 'refused');\n" +
		"INSERT INTO harness_root_request(id, kind, requested_by_session_id, refused_step_id, want, status, requested_at) VALUES (7, 'intervention', 's1', 1, 'w', 'requested', 1), (8, 'jfdi', 's1', NULL, 'w', 'requested', 1)"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	if err := sqliteExec(path, migrationScript(migrations()[20])); err != nil {
		t.Fatal(err)
	}
	if err := sqliteExec(path, "UPDATE harness_guard SET request_id = 7"); err != nil {
		t.Fatal(err)
	}
	rerun(t, path, 21)
	wantJSON(t, path, "SELECT g.id, g.request_id, c.name FROM harness_guard g JOIN harness_check c ON c.guard_id = g.id", `[{"id":4,"request_id":7,"name":"git"}]`)
	refused(t, path, "UPDATE harness_guard SET request_id = 8", "a guard recorded a jfdi")
	noDanglingKeys(t, path)
}

// Version 26 drops the root request tables and the guard request column.
func TestHarnessRootTablesAreDropped(t *testing.T) {
	path := migrateTo(t, 25)
	if err := sqliteExec(path, "INSERT INTO harness_guard(id, name, kind, failure_class, evidence, removal_condition) VALUES (4, 'git', 'refuse', 'push', 'e', 'r')"); err != nil {
		t.Fatal(err)
	}
	if err := migrate(path); err != nil {
		t.Fatal(err)
	}
	rerun(t, path, 26)
	wantJSON(t, path, "SELECT id, name FROM harness_guard", `[{"id":4,"name":"git"}]`)
	refused(t, path, "SELECT request_id FROM harness_guard", "the guard request column stayed")
	refused(t, path, "SELECT id FROM harness_root_request", "the root request table stayed")
	noDanglingKeys(t, path)
}
