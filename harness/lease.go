package harness

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// leaseKinds are the resources a Session can lease.
var leaseKinds = map[string]bool{"port_range": true, "database": true, "tunnel": true, "job": true}

var leaseNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

type heldLease struct {
	ID      int    `json:"id"`
	Session string `json:"session_id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
}

// lease grants the Session a Lease: c3po harness lease <kind> <name> [--port
// <port>]. A name held under an unreleased Lease of the same kind is refused
// before nebula is called. A database name is created with nebula sql and a
// tunnel name published with nebula tunnel; if that fails the Lease is
// released.
func (b *Broker) lease(s *Session, args []string, stdout, stderr io.Writer) int {
	kind, name, port, err := parseLease(args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if holder, err := leaseHolder(kind, name); err != nil || holder != "" {
		if err == nil {
			err = fmt.Errorf("%s %s is held by session %s until it is released", kind, name, holder)
		}
		fmt.Fprintln(stderr, "c3po: lease refused:", err)
		return 1
	}
	if err := sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_lease(session_id, kind, name, granted_at) VALUES (%s, %s, %s, %d)",
		q(s.ID), q(kind), q(name), now())); err != nil {
		fmt.Fprintln(stderr, "c3po: lease refused:", err)
		return 1
	}
	if err := b.serveName(kind, name, port); err != nil {
		_ = releaseLease(s.ID, kind, name)
		fmt.Fprintln(stderr, "c3po: lease:", err)
		return 1
	}
	fmt.Fprintf(stdout, "leased %s %s to session %s\n", kind, name, s.ID)
	return 0
}

func parseLease(args []string) (kind, name, port string, err error) {
	if len(args) == 4 && args[2] == "--port" {
		port = args[3]
		args = args[:2]
	}
	if len(args) != 2 {
		return "", "", "", fmt.Errorf("usage: c3po harness lease <port_range|database|tunnel|job> <name> [--port <port>]")
	}
	kind, name = args[0], args[1]
	if !leaseKinds[kind] {
		return "", "", "", fmt.Errorf("unknown lease kind %q", kind)
	}
	if !leaseNameRE.MatchString(name) {
		return "", "", "", fmt.Errorf("lease name %q is not a plain name", name)
	}
	if kind == "port_range" {
		if _, _, ok := portRange(name); !ok {
			return "", "", "", fmt.Errorf("a port range is <low>-<high> between 1024 and 65535, not %q", name)
		}
	}
	if kind == "tunnel" && port == "" {
		return "", "", "", fmt.Errorf("a tunnel lease needs --port <port>")
	}
	return kind, name, port, nil
}

// serveName asks nebula for the name a Lease holds.
func (b *Broker) serveName(kind, name, port string) error {
	var args []string
	switch kind {
	case "database":
		args = []string{"sql", "create", "database", name}
	case "tunnel":
		args = []string{"tunnel", "add", name, "on", port}
	default:
		return nil
	}
	bin := or(b.Config.Nebula, "nebula")
	cmd := exec.Command(bin, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %s", bin, strings.Join(args, " "), strings.TrimSpace(out.String()))
	}
	return nil
}

// release ends the Session's Lease: c3po harness release <kind> <name>.
func (b *Broker) release(s *Session, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "c3po: usage: c3po harness release <kind> <name>")
		return 2
	}
	held, err := countWhere("harness_lease", "released_at IS NULL AND session_id = "+q(s.ID)+" AND kind = "+q(args[0])+" AND name = "+q(args[1]))
	if err == nil && held == 0 {
		err = fmt.Errorf("session %s holds no %s %s", s.ID, args[0], args[1])
	}
	if err == nil {
		err = releaseLease(s.ID, args[0], args[1])
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: release:", err)
		return 1
	}
	fmt.Fprintf(stdout, "released %s %s\n", args[0], args[1])
	return 0
}

func releaseLease(session, kind, name string) error {
	return sqlxdb.Exec(fmt.Sprintf("UPDATE harness_lease SET released_at = %d WHERE session_id = %s AND kind = %s AND name = %s AND released_at IS NULL",
		now(), q(session), q(kind), q(name)))
}

// leaseHolder is the Session holding an unreleased top-level Lease on name,
// or "".
func leaseHolder(kind, name string) (string, error) {
	var rows []heldLease
	err := sqlxdb.Query("SELECT id, session_id, kind, name FROM harness_lease WHERE released_at IS NULL AND parent_lease_id IS NULL AND kind = "+
		q(kind)+" AND name = "+q(name), &rows)
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0].Session, nil
}

// parentLease is the parent's unreleased Lease that holds l: the same name,
// or for a port range, a range that contains it.
func parentLease(parent *Session, l leaseName) (heldLease, error) {
	var rows []heldLease
	err := sqlxdb.Query("SELECT id, session_id, kind, name FROM harness_lease WHERE released_at IS NULL AND session_id = "+
		q(parent.ID)+" AND kind = "+q(l.kind), &rows)
	if err != nil {
		return heldLease{}, err
	}
	for _, r := range rows {
		if r.Name == l.name || (l.kind == "port_range" && rangeInside(l.name, r.Name)) {
			return r, nil
		}
	}
	return heldLease{}, fmt.Errorf("%s %s is not inside a lease of the parent session %s", l.kind, l.name, parent.ID)
}

// grantChildLeases records each Lease the child asked for under the
// parent's Lease that holds it.
func (b *Broker) grantChildLeases(child, parent *Session, leases []leaseName) error {
	for _, l := range leases {
		held, err := parentLease(parent, l)
		if err != nil {
			return err
		}
		if err := sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_lease(session_id, kind, name, parent_lease_id, granted_at) VALUES (%s, %s, %s, %d, %d)",
			q(child.ID), q(l.kind), q(l.name), held.ID, now())); err != nil {
			return err
		}
	}
	return nil
}

func portRange(name string) (int, int, bool) {
	lo, hi, ok := strings.Cut(name, "-")
	a, errA := strconv.Atoi(lo)
	z, errZ := strconv.Atoi(hi)
	if !ok || errA != nil || errZ != nil || a < 1024 || z > 65535 || a > z {
		return 0, 0, false
	}
	return a, z, true
}

func rangeInside(inner, outer string) bool {
	a, z, ok := portRange(inner)
	oa, oz, ook := portRange(outer)
	return ok && ook && a >= oa && z <= oz
}
