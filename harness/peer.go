package harness

import (
	"encoding/json"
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
// as tesseract names it, or "" when tesseract names none or c3po has no
// open harnessed peer of that id. A peer has at most one open Session: an
// earlier one whose broker no longer answers is closed as abandoned, and
// one whose broker answers refuses the launch.
func (b *Broker) launchPeer(pane string, stderr io.Writer) (string, error) {
	if pane == "" {
		return "", nil
	}
	peer, err := b.desk().PaneOwner(pane)
	if err != nil || peer == "" {
		return "", nil
	}
	if n, err := countWhere("harness_peer", "id = "+q(peer)+" AND kind = 'harnessed' AND closed_at IS NULL"); err != nil || n == 0 {
		fmt.Fprintf(stderr, "c3po: pane %s is peer %s, which c3po has no open harnessed record of; the Session has no peer\n", pane, peer)
		return "", err
	}
	var rows []struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
	}
	if err := sqlxdb.Query("SELECT id, task_id FROM harness_session WHERE peer_id = "+q(peer)+" AND ended_at IS NULL", &rows); err != nil {
		return "", err
	}
	for _, r := range rows {
		if answers(filepath.Join(b.Sockets, r.ID, "broker.sock")) {
			return "", fmt.Errorf("peer %s already runs session %s; a peer has one open Session", peer, r.ID)
		}
		t := now()
		if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_session SET ended_at = %d WHERE id = %s;\n"+
			"UPDATE harness_lease SET released_at = %d WHERE session_id = %s AND released_at IS NULL;\n"+
			"UPDATE harness_task SET ended_at = %d, status = 'abandoned' WHERE id = %s AND ended_at IS NULL",
			t, q(r.ID), t, q(r.ID), t, q(r.TaskID))); err != nil {
			return "", err
		}
		fmt.Fprintf(stderr, "c3po: session %s of peer %s had no broker; it is closed as abandoned\n", r.ID, peer)
	}
	return peer, nil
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
