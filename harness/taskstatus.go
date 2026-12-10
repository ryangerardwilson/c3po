package harness

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// taskLogTail is how many bytes of a running task's log c3po harness tasks
// <id> prints.
const taskLogTail = 2000

// sentTask is one task a peer sent, as c3po harness tasks shows it. Every
// field is read from the store or the runner's log, never stored.
type sentTask struct {
	ID       int    `json:"id"`
	From     string `json:"from_session_id"`
	Address  string `json:"address_as_typed"`
	SentAt   int64  `json:"sent_at"`
	Child    string `json:"child_session_id"`
	Branch   string `json:"branch"`
	Scratch  string `json:"scratch_dir"`
	Ended    int64  `json:"ended_at"`
	Reply    int    `json:"reply_id"`
	ReplyTop string `json:"reply_top"`
}

// state is where the task is now: waiting for its runner, running, or the
// first line of the report its child sent, finished or failed.
func (t sentTask) state() string {
	switch {
	case t.Reply != 0:
		first, _, _ := strings.Cut(t.ReplyTop, "\n")
		return strings.TrimPrefix(first, "task "+itoa(t.ID)+" ")
	case t.Child == "":
		return "no child"
	case t.Ended != 0:
		return "ended with no report"
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(t.Scratch), "assignment.started")); err == nil {
		return "running"
	}
	return "waiting for its runner"
}

// sentTasks is every task the peer sent, from any Session acting for it.
func sentTasks(peer, where string) ([]sentTask, error) {
	var rows []sentTask
	err := sqlxdb.Query("SELECT m.id, m.from_session_id, m.address_as_typed, m.sent_at, COALESCE(a.child_session_id, '') AS child_session_id, "+
		"COALESCE(c.branch, '') AS branch, COALESCE(c.scratch_dir, '') AS scratch_dir, COALESCE(c.ended_at, 0) AS ended_at, "+
		"COALESCE((SELECT MIN(r.id) FROM harness_message r WHERE r.reply_to_id = m.id AND r.from_session_id = a.child_session_id), 0) AS reply_id, "+
		"COALESCE((SELECT substr(r.body, 1, 400) FROM harness_message r WHERE r.reply_to_id = m.id AND r.from_session_id = a.child_session_id ORDER BY r.id LIMIT 1), '') AS reply_top "+
		"FROM harness_message m LEFT JOIN harness_assignment a ON a.message_id = m.id LEFT JOIN harness_session c ON c.id = a.child_session_id "+
		"WHERE m.kind = 'task'"+where+" ORDER BY m.id", &rows)
	if err != nil {
		return nil, err
	}
	peers := map[string]string{}
	var out []sentTask
	for _, r := range rows {
		p, ok := peers[r.From]
		if !ok {
			if p, err = sessionPeer(r.From); err != nil {
				return nil, err
			}
			peers[r.From] = p
		}
		if p == peer {
			out = append(out, r)
		}
	}
	return out, nil
}

// tasks is c3po harness tasks [<message-id>] inside a Session: how each
// task this Session's peer sent is doing, or one task with its runner's
// output so far.
func (b *Broker) tasks(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	id := 0
	if len(req.Args) == 1 {
		id, _ = strconv.Atoi(req.Args[0])
	}
	if len(req.Args) > 1 || len(req.Args) == 1 && id < 1 {
		fmt.Fprintln(stderr, "usage: c3po harness tasks [<task-id>]")
		return 2
	}
	why := b.bind(s, stderr)
	peer, err := sessionPeer(s.ID)
	if err == nil && peer == "" {
		err = fmt.Errorf("session %s has no peer, so it sent no task: %s", s.ID, why)
	}
	where := ""
	if id != 0 {
		where = " AND m.id = " + itoa(id)
	}
	var rows []sentTask
	if err == nil {
		rows, err = sentTasks(peer, where)
	}
	if err == nil && id != 0 && len(rows) == 0 {
		err = fmt.Errorf("message %d is not a task this peer sent; c3po harness tasks lists them", id)
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if id == 0 {
		for _, r := range rows {
			fmt.Fprintf(stdout, "%d\tto %s\t%s\tchild %s\n", r.ID, r.Address, r.state(), or(r.Child, "-"))
		}
		return 0
	}
	r := rows[0]
	fmt.Fprintf(stdout, "task %d to %s, sent %s\n", r.ID, r.Address, time.Unix(r.SentAt, 0).Format(time.RFC3339))
	if r.Child != "" {
		fmt.Fprintf(stdout, "child session %s on branch %s\n", r.Child, r.Branch)
	}
	fmt.Fprintf(stdout, "state: %s\n", r.state())
	if r.Reply != 0 {
		fmt.Fprintf(stdout, "report: c3po harness read %d\n", r.Reply)
	}
	if log, err := os.ReadFile(b.assignmentLog(r.ID)); err == nil && strings.TrimSpace(string(log)) != "" {
		fmt.Fprintf(stdout, "\noutput so far:\n%s\n", strings.TrimSpace(tail(string(log), taskLogTail)))
	}
	return 0
}
