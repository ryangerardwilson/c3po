package harness

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
	"github.com/ryangerardwilson/c3po/internal/version"
)

// The broker's rows live in c3po's sqlite (migration harness-records). Each
// write is one transaction, and sqlxdb tells nebula keep the file changed
// with nebula keep mark c3po <path> after it commits.

// Check is one guard's result on a Step.
type Check struct {
	Name     string `json:"name"`
	Result   string `json:"result"` // allowed, refused, passed, or failed
	Detail   string `json:"detail"`
	Reversal string `json:"reversal_ref"`
}

// Guard is a rule the broker applies. It is recorded only with the evidence
// that it is needed and the condition that would remove it.
type Guard struct {
	Name             string
	Kind             string // refuse, reverse, or verify
	FailureClass     string
	Evidence         string
	RemovalCondition string
	// RequestID is the intervention that added or changed the guard, or 0.
	RequestID int
}

var now = func() int64 { return time.Now().Unix() }

func q(s string) string { return sqlxdb.Quote(s) }

// qOrNull quotes s, or is NULL for "".
func qOrNull(s string) string {
	if s == "" {
		return "NULL"
	}
	return q(s)
}

// recordStep writes a Step and its Checks in one transaction. A refused Step
// has exactly one Check, refused; the schema refuses anything else.
func recordStep(session, action, outcome, detail string, checks []Check) error {
	return sqlxdb.Exec(strings.TrimSuffix(stepSQL(session, action, outcome, detail, checks), ";\n"))
}

// stepSQL is the statements that write a Step and its Checks, for a caller
// that writes more rows in the same transaction. The Step is the Session's
// latest.
func stepSQL(session, action, outcome, detail string, checks []Check) string {
	var b strings.Builder
	fmt.Fprintf(&b, "INSERT INTO harness_step(session_id, action, attempted_at, outcome, detail) VALUES (%s, %s, %d, %s, %s);\n",
		q(session), q(action), now(), q(outcome), q(detail))
	for _, c := range checks {
		ref := "NULL"
		if c.Reversal != "" {
			ref = q(c.Reversal)
		}
		fmt.Fprintf(&b, "INSERT INTO harness_check(session_id, step_id, name, result, detail, reversal_ref) "+
			"VALUES (%s, (SELECT MAX(id) FROM harness_step WHERE session_id = %s), %s, %s, %s, %s);\n",
			q(session), q(session), q(c.Name), q(c.Result), q(c.Detail), ref)
	}
	return b.String()
}

// refuseStep records a Step the broker refused, with its one refused Check.
func refuseStep(session, action, detail, guard, why string) error {
	return recordStep(session, action, "refused", detail, []Check{{Name: guard, Result: "refused", Detail: why}})
}

// RecordGuard records a Guard. A Guard without evidence or without a removal
// condition is refused.
func RecordGuard(g Guard) error {
	if strings.TrimSpace(g.Evidence) == "" || strings.TrimSpace(g.RemovalCondition) == "" {
		return fmt.Errorf("guard %q: a guard needs evidence and a removal condition", g.Name)
	}
	request := "NULL"
	if g.RequestID != 0 {
		request = itoa(g.RequestID)
	}
	return sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_guard(name, kind, failure_class, evidence, removal_condition, request_id) VALUES (%s, %s, %s, %s, %s, %s)",
		q(g.Name), q(g.Kind), q(g.FailureClass), q(g.Evidence), q(g.RemovalCondition), request))
}

// insertTask records a Task. requestedBy is the Session that asked for it
// with c3po harness task, or "", and baseBranch is the branch it was cut
// from, or "".
func insertTask(id, repo, requestedBy, baseBranch string) error {
	return sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_task(id, repo, requested_at, status, requested_by, base_branch) VALUES (%s, %s, %d, 'running', %s, %s)",
		q(id), q(repo), now(), qOrNull(requestedBy), qOrNull(baseBranch)))
}

func insertSession(s *Session) error {
	return sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, "+
		"scratch_dir, build_dir, tmux_pane, started_at, peer_id, harness_version) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %d, %s, %s)",
		q(s.ID), q(s.TaskID), q(s.Agent), qOrNull(s.ParentID), q(s.Repo), q(s.Worktree), q(s.Branch), q(s.Base),
		q(s.Scratch), q(s.Build), q(s.Pane), now(), qOrNull(s.PeerID), q(version.String())))
}

// reopenSession continues the ended Session that already owns s.Worktree.
// The worktree column is unique, so a resume cannot insert a second row.
// It reports whether a row was there.
func reopenSession(s *Session) (bool, error) {
	var rows []struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
	}
	if err := sqlxdb.Query("SELECT id, task_id FROM harness_session WHERE worktree = "+q(s.Worktree), &rows); err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	s.ID, s.TaskID = rows[0].ID, rows[0].TaskID
	t := now()
	err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_session SET ended_at = NULL, started_at = %d, tmux_pane = %s, agent = %s, branch = %s, base = %s, peer_id = %s, harness_version = %s WHERE id = %s;\n"+
		"UPDATE harness_task SET ended_at = NULL, status = 'running' WHERE id = %s",
		t, q(s.Pane), q(s.Agent), q(s.Branch), q(s.Base), qOrNull(s.PeerID), q(version.String()), q(s.ID), q(s.TaskID)))
	return true, err
}

// endSession closes a Session, releases its Leases, and ends its Task when
// it is the top-level Session.
func endSession(s *Session) error {
	t := now()
	sql := fmt.Sprintf("UPDATE harness_session SET ended_at = %d WHERE id = %s;\n"+
		"UPDATE harness_lease SET released_at = %d WHERE session_id = %s AND released_at IS NULL", t, q(s.ID), t, q(s.ID))
	if s.ParentID == "" {
		sql += fmt.Sprintf(";\nUPDATE harness_task SET ended_at = %d, status = 'ended' WHERE id = %s", t, q(s.TaskID))
	}
	return sqlxdb.Exec(sql)
}

// recordFiles stores the hash the broker last wrote for each path, relative
// to the worktree. An empty hash means the broker left no file there.
func recordFiles(session string, hashes map[string]string) error {
	if len(hashes) == 0 {
		return nil
	}
	var b strings.Builder
	for path, hash := range hashes {
		fmt.Fprintf(&b, "INSERT INTO harness_file(session_id, path, hash) VALUES (%s, %s, %s) "+
			"ON CONFLICT(session_id, path) DO UPDATE SET hash = excluded.hash;\n", q(session), q(path), q(hash))
	}
	return sqlxdb.Exec(strings.TrimSuffix(b.String(), ";\n"))
}

func recordedFiles(session string) (map[string]string, error) {
	var rows []struct {
		Path string `json:"path"`
		Hash string `json:"hash"`
	}
	if err := sqlxdb.Query("SELECT path, hash FROM harness_file WHERE session_id = "+q(session), &rows); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Path] = r.Hash
	}
	return out, nil
}

func countWhere(table, where string) (int, error) {
	var rows []struct {
		N int `json:"n"`
	}
	if err := sqlxdb.Query("SELECT COUNT(*) AS n FROM "+table+" WHERE "+where, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].N, nil
}

// stepChecks lists the Checks of the Steps of one action in a Session, in
// order.
func stepChecks(session, action string) ([]Check, error) {
	var rows []Check
	err := sqlxdb.Query("SELECT c.name, c.result, c.detail, COALESCE(c.reversal_ref, '') AS reversal_ref FROM harness_check c "+
		"JOIN harness_step s ON s.id = c.step_id WHERE s.session_id = "+q(session)+" AND s.action = "+q(action)+" ORDER BY c.id", &rows)
	return rows, err
}

func itoa(n int) string { return strconv.Itoa(n) }
