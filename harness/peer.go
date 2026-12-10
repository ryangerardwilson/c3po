package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
	"github.com/ryangerardwilson/c3po/internal/version"
)

// A peer is a pane of a tesseract-managed session. Its id carries no
// meaning; tesseract stamps it on the pane and resolves an address such as
// "abc 3" to it at send time. c3po owns the peer row.

const peerUsage = "usage: c3po harness peer open [--root] | peer close <id> | peer list | peer status [--json]"

// outsideSessions refuses an operator command inside a Session, where an
// agent would be acting as the operator.
func outsideSessions(command string, stderr io.Writer) bool {
	if brokerwire.Socket() != "" || os.Getenv(brokerwire.SessionEnv) != "" {
		fmt.Fprintf(stderr, "c3po harness %s: only the operator runs this, outside every Session\n", command)
		return false
	}
	return true
}

// peerCommand is c3po harness peer, which tesseract and the operator run.
func peerCommand(args []string, stdout, stderr io.Writer) int {
	if !outsideSessions("peer", stderr) {
		return 1
	}
	switch {
	case len(args) >= 1 && args[0] == "open" && (len(args) == 1 || len(args) == 2 && args[1] == "--root"):
		kind := "harnessed"
		if len(args) == 2 {
			kind = "root"
		}
		id, err := openPeer(kind)
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		fmt.Fprintln(stdout, id)
		return 0
	case len(args) == 2 && args[0] == "close":
		if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_peer SET closed_at = %d WHERE id = %s AND closed_at IS NULL", now(), q(args[1]))); err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		return 0
	case len(args) >= 1 && args[0] == "status" && (len(args) == 1 || len(args) == 2 && args[1] == "--json"):
		return peerStatusCommand(len(args) == 2, stdout, stderr)
	case len(args) == 1 && args[0] == "list":
		var rows []struct {
			ID      string `json:"id"`
			Kind    string `json:"kind"`
			Opened  int64  `json:"opened_at"`
			Closed  int64  `json:"closed_at"`
			Session string `json:"session"`
		}
		err := sqlxdb.Query("SELECT p.id, p.kind, p.opened_at, COALESCE(p.closed_at, 0) AS closed_at, "+
			"COALESCE((SELECT s.id FROM harness_session s WHERE s.peer_id = p.id AND s.ended_at IS NULL), '') AS session "+
			"FROM harness_peer p ORDER BY p.opened_at, p.id", &rows)
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		for _, r := range rows {
			state := "open"
			if r.Closed != 0 {
				state = "closed"
			}
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", r.ID, r.Kind, state, or(r.Session, "-"))
		}
		return 0
	}
	fmt.Fprintln(stderr, peerUsage)
	return 2
}

func openPeer(kind string) (string, error) {
	id := newID()
	return id, sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_peer(id, kind, opened_at) VALUES (%s, %s, %d)", q(id), q(kind), now()))
}

// launchPeer is the peer of the tmux pane a top-level Session launches in,
// as tesseract names it, or "" and why it has none. A peer has at most one
// open Session: an earlier one whose broker no longer answers is closed as
// abandoned, and one whose broker answers refuses the launch. self is the
// Session asking, when it already exists; it is never another Session.
func (b *Broker) launchPeer(pane, self string, stderr io.Writer) (string, string, error) {
	if pane == "" {
		return "", "it started outside tmux, so it has no pane; the operator starts the agent again in a pane of a managed session", nil
	}
	peer, err := b.desk().PaneOwner(pane)
	if err != nil {
		return "", fmt.Sprintf("pane %s: %s; the operator checks that the tesseract on PATH is this harness, not another program of the same name", pane, err), nil
	}
	if peer == "" {
		return "", fmt.Sprintf("pane %s is not in a managed session; the operator runs tesseract manage session <name> for the tmux session that holds it", pane), nil
	}
	if n, err := countWhere("harness_peer", "id = "+q(peer)+" AND kind = 'harnessed' AND closed_at IS NULL"); err != nil {
		return "", "", err
	} else if n == 0 {
		return "", fmt.Sprintf("pane %s is peer %s, which c3po has no open harnessed record of; the operator checks c3po harness peer list", pane, peer), nil
	}
	var rows []struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
	}
	if err := sqlxdb.Query("SELECT id, task_id FROM harness_session WHERE peer_id = "+q(peer)+" AND ended_at IS NULL AND id <> "+q(self), &rows); err != nil {
		return "", "", err
	}
	for _, r := range rows {
		if answers(filepath.Join(b.Sockets, r.ID, "broker.sock")) {
			return "", "", busyPeer{peer: peer, session: r.ID}
		}
		t := now()
		if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_session SET ended_at = %d WHERE id = %s;\n"+
			"UPDATE harness_lease SET released_at = %d WHERE session_id = %s AND released_at IS NULL;\n"+
			"UPDATE harness_task SET ended_at = %d, status = 'abandoned' WHERE id = %s AND ended_at IS NULL",
			t, q(r.ID), t, q(r.ID), t, q(r.TaskID))); err != nil {
			return "", "", err
		}
		fmt.Fprintf(stderr, "c3po: session %s of peer %s had no broker; it is closed as abandoned\n", r.ID, peer)
	}
	return peer, "", nil
}

// busyPeer is a peer whose open Session's broker still answers.
type busyPeer struct{ peer, session string }

func (e busyPeer) Error() string {
	return fmt.Sprintf("peer %s already runs session %s; a peer has one open Session", e.peer, e.session)
}

// bind gives a peerless top-level Session the peer tesseract names for its
// pane now, so a session the operator made managed after the agent started
// sends and reads its inbox without a restart. A Session the store already
// names a peer for adopts it without asking again. It returns why the
// Session still has no peer, naming who fixes it, or "".
func (b *Broker) bind(s *Session, stderr io.Writer) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	stored, err := ownPeer(s.ID)
	if err != nil {
		return err.Error()
	}
	if stored != "" {
		s.PeerID = stored
		return ""
	}
	if s.ParentID != "" || s.RequestedBy != "" {
		return "it is a child or task Session and acts for the peer of the Session that opened it, which has none either; c3po harness whoami there says why"
	}
	peer, why, err := b.launchPeer(s.Pane, s.ID, stderr)
	var busy busyPeer
	switch {
	case errors.As(err, &busy):
		return fmt.Sprintf("%s; the operator ends the agent of session %s, and this Session binds on its next send", err, busy.session)
	case err != nil:
		return err.Error()
	case peer == "":
		return why
	}
	if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_session SET peer_id = %s WHERE id = %s AND peer_id IS NULL", q(peer), q(s.ID))); err != nil {
		return err.Error()
	}
	s.PeerID = peer
	fmt.Fprintf(stderr, "c3po: session %s now runs as peer %s\n", s.ID, peer)
	return ""
}

// ownPeer is the peer the store records for the Session itself, or "". The
// store is the one source of a Session's peer; the broker's copy follows it.
func ownPeer(id string) (string, error) {
	var rows []struct {
		Peer string `json:"peer_id"`
	}
	if err := sqlxdb.Query("SELECT COALESCE(peer_id, '') AS peer_id FROM harness_session WHERE id = "+q(id), &rows); err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0].Peer, nil
}

// identity is the one line that says who a Session is: its id, the peer it
// acts for and that peer's live address, or why it has no peer.
func (b *Broker) identity(s *Session, why string) string {
	peer, err := sessionPeer(s.ID)
	own, oerr := ownPeer(s.ID)
	if err == nil {
		err = oerr
	}
	if err != nil {
		return fmt.Sprintf("session %s, peer unknown: %s", s.ID, err)
	}
	if peer == "" {
		return fmt.Sprintf("session %s, no peer: %s", s.ID, why)
	}
	where, err := b.desk().Locate(peer)
	if err != nil || where == "" {
		where = "no live address"
	}
	if peer != own {
		return fmt.Sprintf("session %s, acting for peer %s at %s", s.ID, peer, where)
	}
	return fmt.Sprintf("session %s, peer %s at %s", s.ID, peer, where)
}

// whoami is c3po harness whoami: the Session's identity line.
func (b *Broker) whoami(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	if len(req.Args) != 0 {
		fmt.Fprintln(stderr, "usage: c3po harness whoami")
		return 2
	}
	fmt.Fprintln(stdout, b.identity(s, b.bind(s, stderr)))
	return 0
}

// answers reports whether a broker listens on sock.
func answers(sock string) bool {
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// PeerStatus is one open peer as tesseract's peer view shows it. Every
// field is derived.
type PeerStatus struct {
	Peer        string `json:"peer"`
	Kind        string `json:"kind"`
	Session     string `json:"session"`
	Agent       string `json:"agent"`
	Unread      int    `json:"unread"`
	Assignments int    `json:"assignments"`
	// Version is the harness the open Session started with; Stale is true
	// when that is not the running c3po's.
	Version string `json:"harness_version"`
	Stale   bool   `json:"stale"`
}

func peerStatuses() ([]PeerStatus, error) {
	var rows []PeerStatus
	err := sqlxdb.Query("SELECT p.id AS peer, p.kind, COALESCE(s.id, '') AS session, COALESCE(s.agent, '') AS agent, "+
		"COALESCE(s.harness_version, '') AS harness_version, "+
		"(SELECT COUNT(*) FROM harness_message m LEFT JOIN harness_receipt r ON r.message_id = m.id WHERE m.to_peer_id = p.id AND r.read_at IS NULL) AS unread, "+
		"(SELECT COUNT(*) FROM harness_assignment a JOIN harness_session c ON c.id = a.child_session_id "+
		"WHERE c.parent_id = s.id AND c.ended_at IS NULL) AS assignments "+
		"FROM harness_peer p LEFT JOIN harness_session s ON s.peer_id = p.id AND s.ended_at IS NULL "+
		"WHERE p.closed_at IS NULL ORDER BY p.opened_at, p.id", &rows)
	for i := range rows {
		rows[i].Stale = rows[i].Session != "" && rows[i].Version != version.String()
	}
	return rows, err
}

// StaleSession is an open Session that started with another harness than
// the running c3po.
type StaleSession struct {
	Session string `json:"session"`
	Peer    string `json:"peer"`
	Agent   string `json:"agent"`
	Version string `json:"harness_version"`
}

// staleSessions lists the open Sessions whose harness version is not the
// running c3po's. Derived, never stored.
func staleSessions() ([]StaleSession, error) {
	var rows []StaleSession
	err := sqlxdb.Query("SELECT id AS session, COALESCE(peer_id, '') AS peer, agent, harness_version FROM harness_session "+
		"WHERE ended_at IS NULL AND harness_version <> "+q(version.String())+" ORDER BY started_at, id", &rows)
	return rows, err
}

// staleCommand is c3po harness stale [--json].
func staleCommand(args []string, stdout, stderr io.Writer) int {
	if !outsideSessions("stale", stderr) {
		return 1
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "--json" {
		fmt.Fprintln(stderr, "usage: c3po harness stale [--json]")
		return 2
	}
	rows, err := staleSessions()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if len(args) == 1 {
		if rows == nil {
			rows = []StaleSession{}
		}
		return encodeJSON(stdout, stderr, rows)
	}
	for _, r := range rows {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s, running %s\n", r.Session, or(r.Peer, "-"), r.Agent, or(r.Version, "unknown"), version.String())
	}
	return 0
}

func encodeJSON(stdout, stderr io.Writer, v any) int {
	if err := json.NewEncoder(stdout).Encode(v); err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	return 0
}

func peerStatusCommand(asJSON bool, stdout, stderr io.Writer) int {
	rows, err := peerStatuses()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if asJSON {
		if rows == nil {
			rows = []PeerStatus{}
		}
		if err := json.NewEncoder(stdout).Encode(rows); err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		return 0
	}
	for _, r := range rows {
		stale := ""
		if r.Stale {
			stale = "\tstale"
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\tunread %d\tassignments %d%s\n", r.Peer, r.Kind, or(r.Session, "-"), or(r.Agent, "-"), r.Unread, r.Assignments, stale)
	}
	return 0
}
