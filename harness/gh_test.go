package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH is the gh on the broker's PATH. It prints its arguments and whether
// the operator's keyring socket is visible, and it must not see the session.
const fakeGH = `#!/bin/sh
echo "fake gh $*"
echo "home=$HOME dbus=${DBUS_SESSION_BUS_ADDRESS:-none} broker=${C3PO_BROKER:-none}"
`

func ghWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGH), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	return w
}

// The agent types gh run list. The shim asks the broker, which runs gh
// outside the sandbox with the operator's keyring and without the session.
func TestGHRunsOutsideTheSandbox(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "gh run list")
	if code != 0 || !strings.Contains(out, "fake gh run list") {
		t.Fatalf("gh did not run outside: %d %s", code, out)
	}
	if !strings.Contains(out, "home="+w.home) || !strings.Contains(out, "dbus=unix:path=") || !strings.Contains(out, "broker=none") {
		t.Fatalf("gh did not see the operator environment: %s", out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = 'gh run list'"); err != nil || n != 1 {
		t.Fatalf("step %d %v", n, err)
	}
}

// gh auth token and gh auth status -t would print the login. The broker
// refuses them and does not start gh.
func TestGHWillNotPrintTheToken(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	for _, cmd := range []string{"gh auth token", "gh auth status -t", "gh auth status --show-token", "gh auth logout"} {
		out, code := w.inside(s, s.Worktree, "sh", "-c", cmd)
		if code == 0 || strings.Contains(out, "fake gh") || !strings.Contains(out, "does not run it") {
			t.Fatalf("%s: %d %s", cmd, code, out)
		}
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'")
	if err != nil || n != 4 {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// The rejected hosts.yml stays outside the sandbox.
func TestGHConfigIsHidden(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	path := filepath.Join(w.home, ".config", "gh", "hosts.yml")
	writeFile(t, path, "oauth_token: rejected\n")
	s := w.session()
	if out, code := w.inside(s, s.Worktree, "cat", path); code == 0 || strings.Contains(out, "rejected") {
		t.Fatalf("read hosts.yml inside: %d %s", code, out)
	}
}
