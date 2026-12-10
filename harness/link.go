package harness

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

const linkUsage = "usage: c3po harness link grant <from-peer> <to-peer> report|task|ask | link revoke <id> | link list"

// linkCommand is c3po harness link: the operator's grants. Only the
// operator, outside every Session, writes a link.
func linkCommand(args []string, stdout, stderr io.Writer) int {
	if !outsideSessions("link", stderr) {
		return 1
	}
	switch {
	case len(args) == 4 && args[0] == "grant" && (args[3] == "report" || args[3] == "task" || args[3] == "ask"):
		id, err := grantLink(args[1], args[2], args[3])
		if err != nil {
			fmt.Fprintln(stderr, "c3po: link grant:", err)
			return 1
		}
		fmt.Fprintln(stdout, id)
		return 0
	case len(args) == 2 && args[0] == "revoke":
		id, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintln(stderr, linkUsage)
			return 2
		}
		n, err := countWhere("harness_link", "id = "+itoa(id)+" AND revoked_at IS NULL")
		if err == nil && n == 0 {
			err = fmt.Errorf("no standing link %d", id)
		}
		if err == nil {
			err = sqlxdb.Exec(fmt.Sprintf("UPDATE harness_link SET revoked_at = %d WHERE id = %d AND revoked_at IS NULL", now(), id))
		}
		if err != nil {
			fmt.Fprintln(stderr, "c3po: link revoke:", err)
			return 1
		}
		return 0
	case len(args) == 1 && args[0] == "list":
		var rows []struct {
			ID      int    `json:"id"`
			From    string `json:"from_peer_id"`
			To      string `json:"to_peer_id"`
			Allows  string `json:"allows"`
			Revoked int64  `json:"revoked_at"`
		}
		if err := sqlxdb.Query("SELECT id, from_peer_id, to_peer_id, allows, COALESCE(revoked_at, 0) AS revoked_at FROM harness_link ORDER BY id", &rows); err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		for _, r := range rows {
			state := "standing"
			if r.Revoked != 0 {
				state = "revoked"
			}
			fmt.Fprintf(stdout, "%d\t%s\t%s\t%s\t%s\n", r.ID, r.From, r.To, r.Allows, state)
		}
		return 0
	}
	fmt.Fprintln(stderr, linkUsage)
	return 2
}

// grantLink records a link, or returns the one already standing.
func grantLink(from, to, allows string) (int, error) {
	for _, p := range []string{from, to} {
		if n, err := countWhere("harness_peer", "id = "+q(p)+" AND kind = 'harnessed' AND closed_at IS NULL"); err != nil {
			return 0, err
		} else if n == 0 {
			return 0, fmt.Errorf("%s is not an open harnessed peer; a link never has a root peer on either end", p)
		}
	}
	if id, ok, err := standingLink(from, to, allows); err != nil || ok {
		return id, err
	}
	if err := sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_link(from_peer_id, to_peer_id, allows, granted_at) VALUES (%s, %s, %s, %d)",
		q(from), q(to), q(allows), now())); err != nil {
		return 0, err
	}
	id, _, err := standingLink(from, to, allows)
	return id, err
}

// standingLink is the unrevoked link from, to, allows.
func standingLink(from, to, allows string) (int, bool, error) {
	var rows []struct {
		ID int `json:"id"`
	}
	err := sqlxdb.Query("SELECT id FROM harness_link WHERE revoked_at IS NULL AND from_peer_id = "+q(from)+
		" AND to_peer_id = "+q(to)+" AND allows = "+q(allows), &rows)
	if err != nil || len(rows) == 0 {
		return 0, false, err
	}
	return rows[0].ID, true, nil
}

// links is c3po harness links inside a Session: each live address this
// Session's peer holds a standing link to, and whether it allows reports,
// tasks, asks, or several. It lists only what a send from here would get
// through now, so it shows nothing sending could not: no peer or link id,
// no link to this peer, no recipient without an open Session, and no task
// or ask link in a task's Session.
func (b *Broker) links(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	if len(req.Args) != 0 {
		fmt.Fprintln(stderr, "usage: c3po harness links")
		return 2
	}
	why := b.bind(s, stderr)
	from, err := sessionPeer(s.ID)
	if err == nil && from == "" {
		err = fmt.Errorf("session %s has no peer, so it holds no link: %s", s.ID, why)
	}
	var rows []struct {
		To     string `json:"to_peer_id"`
		Allows string `json:"allows"`
	}
	if err == nil {
		err = sqlxdb.Query("SELECT to_peer_id, allows FROM harness_link WHERE revoked_at IS NULL AND from_peer_id = "+q(from)+
			" ORDER BY CASE allows WHEN 'report' THEN 1 WHEN 'task' THEN 2 ELSE 3 END", &rows)
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	child, _ := inTaskChild(s.ID)
	allows := map[string][]string{}
	var order []linkAddress
	for _, r := range rows {
		addr, err := b.desk().Locate(r.To)
		if err != nil || addr == "" || child && r.Allows != "report" || recipientRefusal(r.To, addr, r.Allows) != "" {
			continue
		}
		if allows[addr] == nil {
			order = append(order, parseLinkAddress(addr))
		}
		allows[addr] = append(allows[addr], r.Allows)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].session != order[j].session {
			return order[i].session < order[j].session
		}
		return order[i].position < order[j].position
	})
	for _, a := range order {
		fmt.Fprintf(stdout, "%s\t%s\n", a.text, strings.Join(allows[a.text], ", "))
	}
	return 0
}

// linkAddress is a live address split for sorting: "r2d2 10" after
// "r2d2 2".
type linkAddress struct {
	text     string
	session  string
	position int
}

func parseLinkAddress(addr string) linkAddress {
	name, pos, _ := strings.Cut(addr, " ")
	n, _ := strconv.Atoi(pos)
	return linkAddress{text: addr, session: name, position: n}
}
