package harness

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/ast"
	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/skills"
)

// TestMain lets the test binary stand in for c3po inside a sandbox:
// __confine, ast, harness, skills, and claude run as c3po would, and dial
// connects to a UNIX socket.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "__confine":
			os.Exit(ConfineMain(os.Args[2:], os.Stderr))
		case "ast":
			os.Exit(ast.Run(os.Args[2:], os.Stdout, os.Stderr))
		case "harness":
			os.Exit(Run(os.Args[2:], os.Stdout, os.Stderr))
		case "skills":
			os.Exit(skills.Run(os.Args[2:], os.Stdout, os.Stderr))
		case "claude":
			os.Exit(Agent("claude")(os.Args[2:], os.Stdout, os.Stderr))
		case "dial":
			conn, err := net.Dial("unix", os.Args[2])
			if err != nil {
				os.Stderr.WriteString(err.Error() + "\n")
				os.Exit(3)
			}
			conn.Close()
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

// world is one test machine: a git repo, a fake home with secrets, a
// runtime directory, a store, and a broker.
type world struct {
	t      *testing.T
	repo   string
	home   string
	run    string
	token  string
	broker *Broker
}

func needLandlock(t *testing.T) {
	t.Helper()
	if landlock.ABI() < 1 {
		t.Skip("Landlock is not available")
	}
}

func newWorld(t *testing.T) *world {
	t.Helper()
	t.Setenv("SQLX_ROOT", t.TempDir())
	t.Setenv("SQLX_ENGINE", "sqlite")
	t.Setenv("SQLX_RUNTIME", "")
	t.Setenv("C3PO_BROKER", "")
	t.Setenv("C3PO_SESSION", "")
	w := &world{t: t, repo: newRepo(t, map[string]string{"a.txt": "one\n", "b.txt": "b\n"}), home: t.TempDir(), run: t.TempDir()}
	w.token = filepath.Join(w.home, ".config", "c3po", "pass", "service-account-token")
	writeFile(t, w.token, "ops_secret_token\n")
	writeFile(t, filepath.Join(w.home, ".ssh", "id_ed25519"), "PRIVATE KEY\n")
	writeFile(t, filepath.Join(w.home, ".claude", "settings.json"), "{}\n")
	writeFile(t, filepath.Join(w.home, ".claude", "history.jsonl"), "")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sockets, err := os.MkdirTemp("", "hb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockets) })
	w.broker = &Broker{
		Self: self, Root: t.TempDir(), Sockets: sockets,
		Host: Host{Home: w.home, UID: os.Getuid(), RuntimeDir: w.run, TmuxTmpDir: w.run,
			SSHAuthSock: filepath.Join(w.run, "ssh-agent.sock"), TokenFile: w.token},
		Env: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + w.home, "OP_SERVICE_ACCOUNT_TOKEN=ops_secret_token",
			"SSH_AUTH_SOCK=" + filepath.Join(w.run, "ssh-agent.sock"), "DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(w.run, "bus")},
	}
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh"}}
	return w
}

// session opens a top-level Session on the world's repo and starts its
// broker socket.
func (w *world) session() *Session {
	w.t.Helper()
	p, _ := w.broker.Config.Profile("claude", w.home)
	s, err := w.broker.open(openSpec{Profile: p, Repo: w.repo})
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.broker.listen(s); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { w.broker.stop(s) })
	return s
}

// inside runs argv confined to s, in dir, with the agent environment.
func (w *world) inside(s *Session, dir string, argv ...string) (string, int) {
	w.t.Helper()
	env := s.agentEnv(w.broker.Env, w.broker.Config.allCredentials(w.home), nil)
	cmd, err := w.broker.confined(s, dir, env, argv)
	if err != nil {
		w.t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	return string(out), exitCode(err)
}

func newRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		writeFile(t, filepath.Join(dir, name), body)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
		{"config", "user.name", "t"},
		{"config", "user.email", "t@t"},
	} {
		if _, err := git(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Tasks 1.1 and 1.3, and "no hook is no hole": with no native hook at all,
// sed -i on a worktree file fails inside the sandbox and leaves it as it
// was, while the scratch directory stays writable.
func TestSedInsideTheSandboxFails(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	file := filepath.Join(s.Worktree, "a.txt")
	out, code := w.inside(s, s.Worktree, "sed", "-i", "s/one/two/", file)
	if code == 0 {
		t.Fatalf("sed succeeded inside the sandbox: %s", out)
	}
	if got := readFile(t, file); got != "one\n" {
		t.Fatalf("file changed: %q", got)
	}
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo ok > "+filepath.Join(s.Scratch, "x")+" && cat "+filepath.Join(s.Scratch, "x")); code != 0 || out != "ok\n" {
		t.Fatalf("scratch not writable: %d %s", code, out)
	}
}

// A process the agent starts stays confined: a grandchild cannot write the
// worktree or another repo, and a nested c3po __confine cannot widen the
// sandbox.
func TestASpawnedProcessStaysConfined(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	other := newRepo(t, map[string]string{"f.txt": "f\n"})
	script := "sh -c 'echo x >> " + filepath.Join(s.Worktree, "a.txt") + "' || echo wt-denied; " +
		"sh -c 'echo x > " + filepath.Join(other, "f.txt") + "' || echo other-denied"
	out, _ := w.inside(s, s.Worktree, "sh", "-c", script)
	if !strings.Contains(out, "wt-denied") || !strings.Contains(out, "other-denied") {
		t.Fatalf("a spawned process wrote outside: %s", out)
	}
	wide := `{"writable":["/"]}`
	out, code := w.inside(s, s.Worktree, w.broker.Self, "__confine", wide, "--", "sh", "-c", "echo x >> "+filepath.Join(s.Worktree, "a.txt"))
	if code == 0 {
		t.Fatalf("a nested sandbox widened the policy: %s", out)
	}
	if readFile(t, filepath.Join(s.Worktree, "a.txt")) != "one\n" || readFile(t, filepath.Join(other, "f.txt")) != "f\n" {
		t.Fatal("a file changed")
	}
}

// Task 1.2: c3po ast patch inside the sandbox is a request to the broker,
// which checks the hash, writes the file, and records a Step.
func TestPatchLandsThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	file := filepath.Join(s.Worktree, "a.txt")
	h := fileHash(file)
	out, code := w.inside(s, s.Worktree, w.broker.Self, "ast", "patch", "a.txt", "--expect-hash", h, "--old", "one", "--new", "ONE")
	if code != 0 {
		t.Fatalf("patch exit %d: %s", code, out)
	}
	if got := readFile(t, file); got != "ONE\n" {
		t.Fatalf("file %q", got)
	}
	if !strings.Contains(out, fileHash(file)) {
		t.Fatalf("stdout lacks the new hash: %s", out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'edit' AND outcome = 'executed'"); err != nil || n != 1 {
		t.Fatalf("executed steps %d %v", n, err)
	}
	recorded, _ := recordedFiles(s.ID)
	if recorded["a.txt"] != fileHash(file) {
		t.Fatalf("recorded %v", recorded)
	}
}

// A stale hash is refused by the broker: exit 1, the file unchanged, and a
// refused Step with exactly one refused Check.
func TestStalePatchIsRefusedByTheBroker(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	file := filepath.Join(s.Worktree, "a.txt")
	stale := strings.Repeat("0", 64)
	out, code := w.inside(s, s.Worktree, w.broker.Self, "ast", "patch", "a.txt", "--expect-hash", stale, "--old", "one", "--new", "ONE")
	if code != 1 || readFile(t, file) != "one\n" {
		t.Fatalf("exit %d file %q: %s", code, readFile(t, file), out)
	}
	checks, err := stepChecks(s.ID, "edit")
	if err != nil || len(checks) != 1 || checks[0].Result != "refused" || checks[0].Name != "hash" {
		t.Fatalf("checks %+v %v", checks, err)
	}
}

// A path outside the Session's worktree is refused, and so is a patch that
// raises a Go function to max_cc.
func TestBrokerRefusesOutsideAndGatedPatches(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	other := newRepo(t, map[string]string{"f.txt": "f\n"})
	target := filepath.Join(other, "f.txt")
	out, code := w.inside(s, s.Worktree, w.broker.Self, "ast", "patch", target, "--expect-hash", fileHash(target), "--old", "f", "--new", "F")
	if code != 1 || readFile(t, target) != "f\n" {
		t.Fatalf("outside patch exit %d: %s", code, out)
	}
	if !strings.Contains(out, "outside this Session's worktree") {
		t.Fatalf("no reason: %s", out)
	}
	var body strings.Builder
	body.WriteString("func f(x int) int {\n")
	for i := 0; i < 32; i++ {
		body.WriteString("\tif x == " + itoa(i) + " {\n\t\treturn " + itoa(i) + "\n\t}\n")
	}
	body.WriteString("\treturn 0\n}\n")
	mainGo := filepath.Join(s.Worktree, "main.go")
	w.broker.mu.Lock()
	writeFile(t, mainGo, "package main\n\nfunc main() {}\n")
	_ = recordFiles(s.ID, map[string]string{"main.go": fileHash(mainGo)})
	w.broker.mu.Unlock()
	before := readFile(t, mainGo)
	out, code = w.inside(s, s.Worktree, w.broker.Self, "ast", "patch", "main.go", "--expect-hash", fileHash(mainGo), "--old", "func main() {}\n", "--new", "func main() {}\n\n"+body.String())
	if code != 1 || readFile(t, mainGo) != before {
		t.Fatalf("gated patch exit %d: %s", code, out)
	}
}

// With no broker to reach, patch fails and writes nothing.
func TestNoBrokerNoWrite(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	w.broker.stop(s)
	file := filepath.Join(s.Worktree, "a.txt")
	out, code := w.inside(s, s.Worktree, w.broker.Self, "ast", "patch", "a.txt", "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE")
	if code == 0 || readFile(t, file) != "one\n" {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "cannot be reached") {
		t.Fatalf("no reason: %s", out)
	}
}

// Outside a sandbox patch writes as it always has.
func TestPatchOutsideASandboxIsUnchanged(t *testing.T) {
	t.Setenv("C3PO_BROKER", "")
	repo := newRepo(t, map[string]string{"a.txt": "one\n"})
	file := filepath.Join(repo, "a.txt")
	var out, errb bytes.Buffer
	if code := ast.Run([]string{"--root", repo, "patch", file, "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d %s %s", code, out.String(), errb.String())
	}
	if readFile(t, file) != "ONE\n" {
		t.Fatal("not written")
	}
}
