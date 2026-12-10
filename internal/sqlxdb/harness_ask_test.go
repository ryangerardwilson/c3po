package sqlxdb

import (
	"strconv"
	"strings"
	"testing"
)

// Version 22 lets a link and a message be an ask. A store at version 21
// keeps every link, message, receipt, assignment, and reply with its id,
// twice over, and the link and message rules still hold.
func TestHarnessAskKeepsRowsAndRules(t *testing.T) {
	path := migrateTo(t, 21)
	sum := strings.Repeat("0", 64)
	rows := "INSERT INTO harness_peer(id, kind, opened_at) VALUES ('a', 'harnessed', 1), ('b', 'harnessed', 1), ('r', 'root', 1);\n" +
		"INSERT INTO harness_task(id, repo, requested_at, status) VALUES ('t1', '/r', 1, 'running'), ('t2', '/r', 1, 'running');\n" +
		"INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, started_at, peer_id, tmux_pane) VALUES " +
		"('sa', 't1', 'claude', NULL, '/r', '/wa', 'b', 'h', '/s', '/b', 1, 'a', '%1'), ('sb', 't2', 'claude', NULL, '/r', '/wb', 'b', 'h', '/s', '/b', 1, 'b', '%2'), " +
		"('child', 't2', 'claude', 'sb', '/r', '/wc', 'b', 'h', '/s', '/b', 1, NULL, '');\n" +
		"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome) VALUES (1, 'sa', 'message', 1, 'executed'), (2, 'child', 'message', 1, 'executed'), " +
		"(3, 'sa', 'message', 1, 'executed'), (4, 'sa', 'message', 1, 'executed'), (5, 'sa', 'edit', 1, 'executed');\n" +
		"INSERT INTO harness_link(id, from_peer_id, to_peer_id, allows, granted_at, revoked_at) VALUES (4, 'a', 'b', 'task', 1, NULL), (9, 'a', 'b', 'report', 1, 2);\n" +
		"INSERT INTO harness_message(id, from_session_id, to_peer_id, kind, body, body_sha256, reply_to_id, address_as_typed, step_id, sent_at) VALUES " +
		"(7, 'sa', 'b', 'task', 'do it', '" + sum + "', NULL, 'xyz 1', 1, 1), (8, 'child', 'a', 'report', 'done', '" + sum + "', 7, 'abc 3', 2, 2);\n" +
		"INSERT INTO harness_receipt(message_id, notified_at, read_at) VALUES (7, 1, NULL), (8, 2, 3);\n" +
		"INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES (7, 'child', 1)"
	if err := sqliteExec(path, rows); err != nil {
		t.Fatal(err)
	}
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'ask', 3)", "an ask link before version 22")
	for _, m := range migrations() {
		if m.version == 22 {
			if err := sqliteExec(path, migrationScript(m)); err != nil {
				t.Fatal(err)
			}
		}
	}
	rerun(t, path, 22)
	wantJSON(t, path, "SELECT id, allows, COALESCE(revoked_at, 0) AS revoked FROM harness_link ORDER BY id",
		`[{"id":4,"allows":"task","revoked":0},{"id":9,"allows":"report","revoked":2}]`)
	wantJSON(t, path, "SELECT m.id, m.kind, COALESCE(m.reply_to_id, 0) AS reply, r.notified_at, COALESCE(r.read_at, 0) AS read FROM harness_message m JOIN harness_receipt r ON r.message_id = m.id ORDER BY m.id",
		`[{"id":7,"kind":"task","reply":0,"notified_at":1,"read":0},{"id":8,"kind":"report","reply":7,"notified_at":2,"read":3}]`)
	noDanglingKeys(t, path)

	if err := sqliteExec(path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'ask', 3)"); err != nil {
		t.Fatalf("an ask link: %v", err)
	}
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'ask', 4)", "a second standing ask link")
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'r', 'ask', 4)", "an ask link to a root peer")
	refused(t, path, "INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES ('a', 'b', 'question', 4)", "a link of another kind")
	refused(t, path, "UPDATE harness_link SET allows = 'ask' WHERE id = 4", "a link changed what it allows")
	msg := func(step int, to, kind string) string {
		return "INSERT INTO harness_message(from_session_id, to_peer_id, kind, body, body_sha256, address_as_typed, step_id, sent_at) " +
			"VALUES ('sa', '" + to + "', '" + kind + "', 'why?', '" + sum + "', 'xyz 1', " + strconv.Itoa(step) + ", 3)"
	}
	refused(t, path, msg(3, "r", "ask"), "an ask to a root peer")
	refused(t, path, msg(5, "b", "ask"), "an ask on an edit step")
	refused(t, path, msg(3, "b", "question"), "a message of another kind")
	if err := sqliteExec(path, msg(3, "b", "ask")); err != nil {
		t.Fatalf("an ask: %v", err)
	}
	refused(t, path, "UPDATE harness_message SET body = 'changed' WHERE kind = 'ask'", "an ask changed")
	refused(t, path, "DELETE FROM harness_message", "a message was deleted")
	refused(t, path, "INSERT INTO harness_assignment(message_id, child_session_id, started_at) VALUES ((SELECT id FROM harness_message WHERE kind = 'ask'), 'child', 1)", "an ask got an assignment")
	noDanglingKeys(t, path)
}
