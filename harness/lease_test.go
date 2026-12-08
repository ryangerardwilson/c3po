package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

func sqlxQuery(sql string, dest any) error { return sqlxdb.Query(sql, dest) }

func fakeNebula(t *testing.T, w *world) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "nebula.log")
	bin := filepath.Join(t.TempDir(), "nebula")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" >> "+log+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Nebula = bin
	return log
}

// Tasks 6.1 and 6.2: a second claim of an unreleased name is refused
// before nebula runs; a released name can be claimed again; database and
// tunnel names are served by nebula sql and nebula tunnel.
func TestLeasesAreTheBrokers(t *testing.T) {
	w := newWorld(t)
	log := fakeNebula(t, w)
	a, b := w.session(), w.session()
	lease := func(s *Session, args ...string) (int, string) {
		var out, errb bytes.Buffer
		code := w.broker.lease(s, args, &out, &errb)
		return code, out.String() + errb.String()
	}
	if code, out := lease(a, "database", "app_test"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := lease(b, "database", "app_test"); code != 1 || !strings.Contains(out, "held by session "+a.ID) {
		t.Fatalf("second claim %d %s", code, out)
	}
	if got := readFile(t, log); got != "sql create database app_test\n" {
		t.Fatalf("nebula ran %q", got)
	}
	var out, errb bytes.Buffer
	if code := w.broker.release(a, []string{"database", "app_test"}, &out, &errb); code != 0 {
		t.Fatalf("release %d %s", code, errb.String())
	}
	if code, out := lease(b, "database", "app_test"); code != 0 {
		t.Fatalf("claim after release %d %s", code, out)
	}
	if code, _ := lease(a, "tunnel", "web"); code != 2 {
		t.Fatal("a tunnel without a port was granted")
	}
	if code, out := lease(a, "tunnel", "web", "--port", "8080"); code != 0 {
		t.Fatalf("tunnel %d %s", code, out)
	}
	if !strings.HasSuffix(readFile(t, log), "tunnel add web on 8080\n") {
		t.Fatalf("nebula ran %q", readFile(t, log))
	}
	if code, _ := lease(a, "port_range", "80-90"); code != 2 {
		t.Fatal("a privileged port range was granted")
	}
	if code, out := lease(a, "port_range", "8100-8109"); code != 0 {
		t.Fatalf("ports %d %s", code, out)
	}
	if code, _ := lease(b, "port_range", "8100-8109"); code != 1 {
		t.Fatal("the same port range was granted twice")
	}
	if code, _ := lease(a, "job", "nightly"); code != 0 {
		t.Fatal("job lease")
	}
	if _, err := w.broker.close(a); err != nil {
		t.Fatal(err)
	}
	if n, _ := countWhere("harness_lease", "session_id = "+q(a.ID)+" AND released_at IS NULL"); n != 0 {
		t.Fatalf("%d leases outlived their session", n)
	}
}

// A child's Lease must sit inside an unreleased Lease of its parent.
func TestAChildsLeaseIsInsideItsParents(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	fakeNebula(t, w)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 3, Budget: 3}
	parent := w.session()
	var out, errb bytes.Buffer
	if code := w.broker.lease(parent, []string{"port_range", "8100-8109"}, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	if code := w.broker.spawn(parent, spawnReq("claude", "--lease", "port_range:8100-8104", "--", "-c", "true"), &out, &errb); code != 0 {
		t.Fatalf("inside %d %s", code, errb.String())
	}
	errb.Reset()
	if code := w.broker.spawn(parent, spawnReq("claude", "--lease", "port_range:9000-9001", "--", "-c", "true"), &out, &errb); code != 1 {
		t.Fatalf("outside %d %s", code, errb.String())
	}
	if n, _ := countWhere("harness_lease", "parent_lease_id IS NOT NULL AND name = '8100-8104'"); n != 1 {
		t.Fatalf("child leases %d", n)
	}
}

// Lease requests from inside a sandbox reach the broker over its socket.
func TestALeaseFromInsideTheSandbox(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	log := fakeNebula(t, w)
	s := w.session()
	out, code := w.inside(s, s.Worktree, w.broker.Self, "harness", "lease", "database", "inside_db")
	if code != 0 || !strings.Contains(out, "leased database inside_db") {
		t.Fatalf("%d %s", code, out)
	}
	if readFile(t, log) != "sql create database inside_db\n" {
		t.Fatal("nebula did not run outside")
	}
}
