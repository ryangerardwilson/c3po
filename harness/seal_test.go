package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/harness/internal/seal"
)

// Claude gets the same seal as Grok: a locked file, and the target of a
// locked symlink, stay as they were, a new file in ~/.claude is created, a
// missing locked path is created empty and stays unwritable, and the agent
// holds no capability.
func TestEveryAgentGetsTheSameSeal(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	claude := filepath.Join(w.home, ".claude")
	settings := filepath.Join(claude, "settings.json")
	target := filepath.Join(t.TempDir(), "keybindings.json")
	writeFile(t, target, "[]\n")
	if err := os.Symlink(target, filepath.Join(claude, "keybindings.json")); err != nil {
		t.Fatal(err)
	}
	s := w.session()
	script := "printf 'x\\n' > " + settings + " && exit 1\n" +
		"printf 'x\\n' > " + filepath.Join(claude, "keybindings.json") + " && exit 2\n" +
		"printf 'new\\n' > " + filepath.Join(claude, "new.json") + " || exit 3\n" +
		"grep -E '^Cap(Inh|Prm|Eff|Bnd|Amb):' /proc/self/status | grep -v ':\t0000000000000000$' && exit 4\n" +
		"printf 'x\\n' > " + filepath.Join(claude, "CLAUDE.md") + " && exit 5\n" +
		"printf 'x\\n' > " + filepath.Join(claude, "rules", "planted.md") + " && exit 6\n" +
		"exit 0\n"
	out, code := w.inside(s, s.Worktree, "/bin/sh", "-c", script)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if readFile(t, settings) != "{}\n" || readFile(t, target) != "[]\n" {
		t.Fatal("a locked file changed")
	}
	if readFile(t, filepath.Join(claude, "new.json")) != "new\n" {
		t.Fatal("the new file was not created")
	}
	if readFile(t, filepath.Join(claude, "CLAUDE.md")) != "" {
		t.Fatal("a missing instruction file was planted")
	}
	if _, err := os.Stat(filepath.Join(claude, "rules", "planted.md")); !os.IsNotExist(err) {
		t.Fatal("a file was created under the missing rules directory")
	}
	operatorCanWrite(t, settings)
	operatorCanWrite(t, target)
	operatorCanWrite(t, filepath.Join(claude, "CLAUDE.md"))
}

// __confine refuses to run the program when a locked path cannot be
// sealed, and when it was not started in its own user namespace.
func TestAnUnsealedSandboxDoesNotStart(t *testing.T) {
	needLandlock(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	writeFile(t, file, "x\n")
	marker := filepath.Join(dir, "ran")
	run := func(locked string, sealed bool) (string, int) {
		policy := `{"writable":[` + quote(dir) + `],"locked":[` + quote(locked) + `]}`
		cmd := exec.Command(self, "__confine", allowKernelGaps, policy, "--", "/bin/sh", "-c", "touch "+marker)
		if sealed {
			cmd.SysProcAttr = seal.Namespace()
		}
		out, err := cmd.CombinedOutput()
		return string(out), exitCode(err)
	}
	cases := []struct {
		locked string
		sealed bool
	}{
		{filepath.Join(file, "below"), true}, // exists as a file, so cannot be resolved
		{"relative/path", true},
		{file, false},
	}
	for _, c := range cases {
		out, code := run(c.locked, c.sealed)
		if code != 1 || !strings.Contains(out, "c3po: sandbox:") {
			t.Fatalf("locked %s sealed %v: exit %d\n%s", c.locked, c.sealed, code, out)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("locked %s sealed %v: the program ran", c.locked, c.sealed)
		}
	}
	if out, code := run(filepath.Join(dir, "missing"), true); code != 0 {
		t.Fatalf("a missing locked path stopped the start: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the program did not run")
	}
}
