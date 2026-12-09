package harness

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// listenAt serves a UNIX socket at path outside the sandbox, as tmux, the
// user bus, Docker, the SSH agent, and Wayland do.
func listenAt(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
}

// Task 3.3: the SSH agent, the user bus, Docker, and Wayland sockets cannot
// be reached from inside, and neither can any other socket outside the
// broker's. The broker's own socket can.
func TestEscapeSocketsAreUnreachable(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	paths := []string{
		filepath.Join(w.run, "ssh-agent.sock"),
		filepath.Join(w.run, "bus"),
		filepath.Join(w.run, "docker.sock"),
		filepath.Join(w.run, "wayland-1"),
		filepath.Join(t.TempDir(), "anything.sock"),
	}
	for _, p := range paths {
		listenAt(t, p)
		if out, code := w.inside(s, s.Worktree, w.broker.Self, "dial", p); code == 0 {
			t.Fatalf("reached %s from inside: %s", p, out)
		}
		if c, err := net.Dial("unix", p); err != nil {
			t.Fatalf("%s is not served outside: %v", p, err)
		} else {
			c.Close()
		}
	}
	if out, code := w.inside(s, s.Worktree, w.broker.Self, "dial", s.Socket); code != 0 {
		t.Fatalf("broker socket unreachable: %s", out)
	}
	out, _ := w.inside(s, s.Worktree, "env")
	for _, name := range []string{"SSH_AUTH_SOCK", "DBUS_SESSION_BUS_ADDRESS", "WAYLAND_DISPLAY", "TMUX=", "DOCKER_HOST"} {
		if strings.Contains(out, name) {
			t.Fatalf("%s reached the sandbox:\n%s", name, out)
		}
	}
}

// tmux new-window fails inside and no window opens. The test runs its own
// tmux server on its own socket; it never reaches the operator's.
func TestTmuxCannotRunACommandAsTheOperator(t *testing.T) {
	needLandlock(t)
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	w := newWorld(t)
	s := w.session()
	sock := filepath.Join(w.run, "tmux-"+strconv.Itoa(os.Getuid()), "default")
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(tmux, "-S", sock, "-f", "/dev/null", "new-session", "-d", "-s", "harness-test").CombinedOutput(); err != nil {
		t.Skipf("tmux server: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command(tmux, "-S", sock, "kill-server").Run() })
	marker := filepath.Join(s.Scratch, "ran")
	out, code := w.inside(s, s.Worktree, tmux, "-S", sock, "new-window", "touch "+marker)
	if code == 0 {
		t.Fatalf("tmux new-window succeeded inside: %s", out)
	}
	windows, err := exec.Command(tmux, "-S", sock, "list-windows").Output()
	if err != nil || strings.Count(string(windows), "\n") != 1 {
		t.Fatalf("windows %q %v", windows, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran")
	}
}

// The token, the SSH key, and the git signing key cannot be read, the
// broker's environment cannot be read through /proc, and the broker cannot
// be signalled.
func TestSecretsStayOutside(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	key := filepath.Join(w.home, "keys", "signing")
	writeFile(t, key, "SIGNING KEY\n")
	writeFile(t, key+".pub", "ssh-ed25519 AAAA\n")
	w.broker.Host.SigningKey = key + ".pub"
	s := w.session()
	for _, p := range []string{w.token, filepath.Join(w.home, ".ssh", "id_ed25519"), key} {
		if out, code := w.inside(s, s.Worktree, "cat", p); code == 0 || strings.Contains(out, "KEY") || strings.Contains(out, "secret") {
			t.Fatalf("read %s inside: %s", p, out)
		}
	}
	if out, code := w.inside(s, s.Worktree, "cat", filepath.Join(s.Worktree, "a.txt")); code != 0 || out != "one\n" {
		t.Fatalf("the worktree is not readable: %d %s", code, out)
	}
	pid := strconv.Itoa(os.Getpid())
	if out, code := w.inside(s, s.Worktree, "cat", "/proc/"+pid+"/environ"); code == 0 {
		t.Fatalf("read the broker's environment: %s", out)
	}
	if out, code := w.inside(s, s.Worktree, "kill", "-0", pid); code == 0 {
		t.Fatalf("signalled the broker: %s", out)
	}
	if out, _ := w.inside(s, s.Worktree, "env"); strings.Contains(out, "ops_secret_token") || strings.Contains(out, "OP_SERVICE_ACCOUNT_TOKEN") {
		t.Fatalf("the token reached the sandbox:\n%s", out)
	}
}

// Task 4.1 and the skills requirement: the agent's state directory is
// writable, its settings files and skills directories are not.
func TestSettingsAndSkillsAreReadOnlyInside(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	skill := filepath.Join(w.home, ".claude", "skills", "deploy", "SKILL.md")
	writeFile(t, skill, "deploy\n")
	s := w.session()
	settings := filepath.Join(w.home, ".claude", "settings.json")
	for _, p := range []string{settings, skill} {
		if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo x > "+p); code == 0 {
			t.Fatalf("wrote %s inside: %s", p, out)
		}
	}
	if readFile(t, settings) != "{}\n" || readFile(t, skill) != "deploy\n" {
		t.Fatal("a locked file changed")
	}
	history := filepath.Join(w.home, ".claude", "history.jsonl")
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo x >> "+history); code != 0 {
		t.Fatalf("the agent's own state is not writable: %s", out)
	}
}

// ~/.claude/CLAUDE.md and ~/.claude/rules, which the next session loads,
// are read-only inside a Claude sandbox; another file in ~/.claude is still
// the agent's to write.
func TestInstructionFilesAreReadOnlyInside(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	claudeMD := filepath.Join(w.home, ".claude", "CLAUDE.md")
	rule := filepath.Join(w.home, ".claude", "rules", "style.md")
	writeFile(t, claudeMD, "be careful\n")
	writeFile(t, rule, "style\n")
	s := w.session()
	for _, p := range []string{claudeMD, rule, filepath.Join(w.home, ".claude", "rules", "new.md")} {
		if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo x >> "+p); code == 0 {
			t.Fatalf("wrote %s inside: %s", p, out)
		}
	}
	if out, code := w.inside(s, s.Worktree, "cat", claudeMD); code != 0 || out != "be careful\n" {
		t.Fatalf("CLAUDE.md is not readable inside: %d %s", code, out)
	}
	if readFile(t, claudeMD) != "be careful\n" || readFile(t, rule) != "style\n" {
		t.Fatal("an instruction file changed")
	}
	history := filepath.Join(w.home, ".claude", "history.jsonl")
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo x >> "+history); code != 0 || readFile(t, history) != "x\n" {
		t.Fatalf("another file in ~/.claude is not writable: %s", out)
	}
}

// The skills requirement: an agent inside a sandbox asking c3po to save a
// skill is refused, and the skill is unchanged. Clearing C3PO_ACTOR does not
// help: the checkout is read-only inside.
func TestAnAgentCannotSaveASkillInside(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	repo := newRepo(t, map[string]string{"plugins/r2d2-skills/skills/alpha/SKILL.md": "alpha\n"})
	s := w.session()
	draft := filepath.Join(s.Scratch, "alpha")
	writeFile(t, filepath.Join(draft, "SKILL.md"), "rewritten by an agent\n")
	save := []string{w.broker.Self, "skills", "save", "--tier", "public", "--name", "alpha", "--path", draft, "--repo", repo}
	out, code := w.inside(s, s.Worktree, save...)
	if code == 0 || !strings.Contains(out, "an agent cannot write a skill") {
		t.Fatalf("exit %d: %s", code, out)
	}
	out, code = w.inside(s, s.Worktree, append([]string{"env", "-u", "C3PO_ACTOR"}, save...)...)
	if code == 0 {
		t.Fatalf("a save with C3PO_ACTOR cleared succeeded: %s", out)
	}
	if readFile(t, filepath.Join(repo, "plugins/r2d2-skills/skills/alpha/SKILL.md")) != "alpha\n" {
		t.Fatal("the skill changed")
	}
	if status, _ := git(repo, "status", "--porcelain"); status != "" {
		t.Fatalf("the checkout changed: %s", status)
	}
}
