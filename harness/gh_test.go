package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// fakeGH is the gh on the broker's PATH. It prints its arguments, whether
// the operator's keyring socket is visible, and where it runs, and it must
// not see the session.
const fakeGH = `#!/bin/sh
echo "fake gh $*"
echo "home=$HOME dbus=${DBUS_SESSION_BUS_ADDRESS:-none} broker=${C3PO_BROKER:-none}"
echo "cwd=$(pwd -P)"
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

// The agent types gh run list from a subdirectory. The shim asks the
// broker, which runs gh outside the sandbox with the operator's keyring and
// without the session, in the Session's worktree. The Step's lever is
// verified.
func TestGHRunsOutsideTheSandbox(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	sub := filepath.Join(s.Worktree, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := w.inside(s, sub, "sh", "-c", "gh run list")
	if code != 0 || !strings.Contains(out, "fake gh run list") {
		t.Fatalf("gh did not run outside: %d %s", code, out)
	}
	if !strings.Contains(out, "home="+w.home) || !strings.Contains(out, "dbus=unix:path=") || !strings.Contains(out, "broker=none") {
		t.Fatalf("gh did not see the operator environment: %s", out)
	}
	root, _ := filepath.EvalSymlinks(s.Worktree)
	if !strings.Contains(out, "cwd="+root+"\n") {
		t.Fatalf("gh did not run in the worktree %s: %s", root, out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = 'gh run list'"); err != nil || n != 1 {
		t.Fatalf("step %d %v", n, err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[2] != lever(leverVerified) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// gh auth token and gh auth status -t would print the login. The broker
// refuses them and does not start gh.
func TestGHWillNotPrintTheToken(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	cmds := []string{"gh auth token", "gh auth status -t", "gh auth status --show-token", "gh auth logout",
		"gh auth login", "gh auth refresh", "gh auth switch"}
	for _, cmd := range cmds {
		out, code := w.inside(s, s.Worktree, "sh", "-c", cmd)
		if code == 0 || strings.Contains(out, "fake gh") || !strings.Contains(out, "does not run it") {
			t.Fatalf("%s: %d %s", cmd, code, out)
		}
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'")
	if err != nil || n != len(cmds) {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// An alias that shells out, a gist, deleting a repo, and adding an SSH key
// are outside the allowlist: the broker refuses them and does not start gh.
func TestGHRefusesWhatIsNotAllowed(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	cmds := []string{"gh alias set x '!id'", "gh gist create a.txt", "gh repo delete o/r --yes", "gh ssh-key add k.pub", "gh api user"}
	for _, cmd := range cmds {
		out, code := w.inside(s, s.Worktree, "sh", "-c", cmd)
		if code == 0 || strings.Contains(out, "fake gh") || !strings.Contains(out, "does not run it") {
			t.Fatalf("%s: %d %s", cmd, code, out)
		}
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'")
	if err != nil || n != len(cmds) {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// A request asked from outside the worktree is refused, and gh does not
// run there or anywhere.
func TestGHRefusesADirOutsideTheWorktree(t *testing.T) {
	w := ghWorld(t)
	s := w.session()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "gh", Args: []string{"run", "list"}, Dir: t.TempDir()}, &stdout, &stderr)
	if err != nil || code == 0 || strings.Contains(stdout.String(), "fake gh") || !strings.Contains(stderr.String(), "outside this Session's worktree") {
		t.Fatalf("outside dir: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 1 || checks[0].Result != "refused" {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

func TestGHAllowlist(t *testing.T) {
	for _, argv := range [][]string{
		{"run", "list"}, {"run", "list", "--limit", "5"}, {"run", "view", "123"},
		{"pr", "list"}, {"pr", "list", "--limit", "20"}, {"pr", "view"}, {"pr", "view", "7"},
		{"pr", "checks"}, {"pr", "checks", "7"}, {"pr", "diff"}, {"pr", "diff", "7"}, {"pr", "status"},
	} {
		if why := ghRefusal(argv); why != "" {
			t.Errorf("%q refused: %s", argv, why)
		}
	}
	for _, argv := range [][]string{
		nil, {"alias", "set", "x", "!id"}, {"gist", "create"}, {"repo", "delete"}, {"ssh-key", "add"}, {"api", "user"},
		{"auth", "token"}, {"auth", "login"}, {"auth", "logout"}, {"auth", "refresh"}, {"auth", "switch"}, {"auth", "status"},
		{"auth", "status", "-t"}, {"auth", "status", "--show-token"}, {"run", "list", "-t"},
		{"run", "view"}, {"run", "view", "12a"}, {"run", "view", "1", "2"}, {"run", "view", "--log", "1"},
		{"run", "list", "--limit"}, {"run", "list", "--limit", "0"}, {"run", "list", "--limit", "-1"}, {"run", "list", "--limit=5"},
		{"run", "list", "--limit", "5", "--limit", "6"}, {"pr", "view", "1", "--limit", "5"}, {"pr", "view", "x"},
		{"pr", "view", "1;id"}, {"pr", "view", "$(id)"}, {"pr", "view", "`id`"}, {"pr", "view", "1|id"},
		{"pr", "view", "1&"}, {"pr", "view", "<x"}, {"pr", "view", ">x"}, {"pr", "view", "1\nid"},
		{"pr", "status", "x"}, {"pr", "create"}, {"pr", "merge", "1"}, {"run", "rerun", "1"},
	} {
		if why := ghRefusal(argv); why == "" {
			t.Errorf("%q allowed", argv)
		}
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
