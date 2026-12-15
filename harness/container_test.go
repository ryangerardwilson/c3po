package harness

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// fakeContainer is docker, podman, and supabase on the broker's PATH. It
// says who it runs as, its groups, its home, whether it sees the Session,
// and where it runs.
const fakeContainer = `#!/bin/sh
echo "uid=$(id -u) groups=$(id -G) home=$HOME broker=${C3PO_BROKER:-none} cwd=$(pwd -P)"
echo "fake $(basename "$0") $*"
`

// containerWorld is a world whose broker PATH has the fake docker,
// podman, and supabase.
func containerWorld(t *testing.T) (*world, string) {
	t.Helper()
	w := newWorld(t)
	bin := t.TempDir()
	for _, name := range containerCLIs {
		writeFile(t, filepath.Join(bin, name), fakeContainer)
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	setBrokerPath(w, bin+":"+envValue(w.broker.Env, "PATH"))
	return w, bin
}

// Inside a Session, docker, podman, and supabase reach the broker through
// their shims. The broker runs the operator's program as the operator,
// with the operator's uid and groups, not the namespace's uid 0, in the
// scratch the request came from, and each is an executed run Step with a
// reversible lever.
func TestContainerCLIsRunAsTheOperator(t *testing.T) {
	needLandlock(t)
	w, _ := containerWorld(t)
	s := w.session()
	groups, err := exec.Command("id", "-G").Output()
	if err != nil {
		t.Fatal(err)
	}
	cwd, _ := filepath.EvalSymlinks(s.Scratch)
	lines := []string{"docker ps -a", "podman run --rm alpine true", "supabase status"}
	for _, line := range lines {
		out, code := w.inside(s, s.Scratch, append([]string{"env", "DOCKER_HOST=unix:///session.sock"}, strings.Fields(line)...)...)
		want := []string{"uid=" + strconv.Itoa(os.Getuid()) + " groups=" + strings.TrimSpace(string(groups)) + " home=" + w.home + " broker=none cwd=" + cwd, "fake " + line}
		for _, part := range want {
			if code != 0 || !strings.Contains(out, part) {
				t.Fatalf("%s: %d, no %q in %s", line, code, part, out)
			}
		}
		if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = "+q(line)); err != nil || n != 1 {
			t.Fatalf("%s: step %d %v", line, n, err)
		}
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3*len(lines) || checks[0].Name != "container" || checks[2] != lever(leverReversible) {
		t.Fatalf("checks %+v %v", checks, err)
	}
}

// A request from outside the Session's own directories runs in the
// worktree, and a missing program is exit 127 and a refused Step.
func TestContainerDirAndMissingProgram(t *testing.T) {
	w, bin := containerWorld(t)
	s := w.session()
	var out, errb bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "container", Args: []string{"docker", "info"}, Dir: w.home}, &out, &errb)
	root, _ := filepath.EvalSymlinks(s.Worktree)
	if err != nil || code != 0 || !strings.Contains(out.String(), "cwd="+root+"\n") {
		t.Fatalf("outside dir: %d %v %q %q", code, err, out.String(), errb.String())
	}
	if err := os.Remove(filepath.Join(bin, "podman")); err != nil {
		t.Fatal(err)
	}
	setBrokerPath(w, bin)
	out.Reset()
	errb.Reset()
	code, err = brokerwire.Call(s.Socket, brokerwire.Request{Op: "container", Args: []string{"podman", "ps"}, Dir: s.Worktree}, &out, &errb)
	if err != nil || code != 127 {
		t.Fatalf("missing podman: %d %v %q", code, err, errb.String())
	}
	assertRefused(t, s, "run", "container")
	out.Reset()
	if code, _ := brokerwire.Call(s.Socket, brokerwire.Request{Op: "container", Args: []string{"sh", "-c", "id"}}, &out, &errb); code != 2 || strings.Contains(out.String(), "uid=") {
		t.Fatalf("a program that is not a container CLI ran: %d %q", code, out.String())
	}
}

// The docker socket stays hidden: the Session cannot connect to it, though
// the broker's docker reaches the daemon as the operator.
func TestTheDockerSocketStaysHiddenFromTheSession(t *testing.T) {
	needLandlock(t)
	w, _ := containerWorld(t)
	s := w.session()
	sock := filepath.Join(w.run, "docker.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !slices.Contains(w.broker.Host.Hidden(), "/run/docker.sock") || !slices.Contains(w.broker.Host.Hidden(), sock) {
		t.Fatalf("hidden %v", w.broker.Host.Hidden())
	}
	if out, code := w.inside(s, s.Worktree, w.broker.Self, "dial", sock); code == 0 {
		t.Fatalf("the Session dialed the docker socket: %s", out)
	}
	if out, code := w.inside(s, s.Worktree, "docker", "ps"); code != 0 || !strings.Contains(out, "fake docker ps") {
		t.Fatalf("docker through the broker: %d %s", code, out)
	}
}
