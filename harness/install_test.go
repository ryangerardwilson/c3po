package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// installWorld is a requester and a writable task on a [[task]] repo that
// has origin/main and an install.sh. The task's branch holds one commit
// past the checkout until the test lands and pushes it.
type installWorld struct {
	landWorld
	name string
}

func newInstallWorld(t *testing.T) installWorld {
	t.Helper()
	l := newLandWorld(t)
	name := filepath.Base(l.checkout)
	script := "#!/bin/bash\nset -euo pipefail\n" +
		"mkdir -p \"$HOME/.local/bin\"\n" +
		"printf '#!/bin/sh\\necho installed-app 9.9.9\\n' > \"$HOME/.local/bin/" + name + "\"\n" +
		"chmod 755 \"$HOME/.local/bin/" + name + "\"\n" +
		"printf 'systemd=%s login=%s\\n' \"${TM_INSTALL_ACTIVATE_SYSTEMD-}\" \"${TESSERACT_INSTALL_LOGIN_THEME-}\" > \"$HOME/install.env\"\n" +
		"printf 'ran install.sh from %s\\n' \"$2\"\n"
	writeFile(t, filepath.Join(l.task.Worktree, "install.sh"), script)
	if err := os.Chmod(filepath.Join(l.task.Worktree, "install.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := l.broker.commit(l.requester, brokerwire.Request{Op: "commit", Args: []string{"--session", l.task.ID, "-m", "installer"}}, &out, &errb); code != 0 {
		t.Fatalf("commit %d: %s %s", code, out.String(), errb.String())
	}
	remote := t.TempDir()
	if _, err := git(remote, "init", "-q", "--bare"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(l.checkout, "remote", "add", "origin", remote); err != nil {
		t.Fatal(err)
	}
	if _, err := git(l.checkout, "push", "-q", "-u", "origin", "main"); err != nil {
		t.Fatal(err)
	}
	tip, _ := git(l.checkout, "rev-parse", l.task.Branch)
	l.tip = tip
	return installWorld{landWorld: l, name: name}
}

func (i installWorld) install(caller *Session, args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	code := i.broker.install(caller, brokerwire.Request{Op: "install", Args: args}, &out, &errb)
	return out.String(), errb.String(), code
}

func (i installWorld) publishMain(t *testing.T) {
	t.Helper()
	if _, err := git(i.checkout, "push", "-q", "origin", "main"); err != nil {
		t.Fatal(err)
	}
}

// A requester installs a landed, pushed task: the broker runs the
// checkout's install.sh outside the sandbox, skips systemd and the login
// theme, prints the installed version, and records a run Step.
func TestARequesterInstallsALandedPushedCheckout(t *testing.T) {
	i := newInstallWorld(t)
	if out, errb, code := i.land(i.requester, "--session", i.task.ID); code != 0 {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	i.publishMain(t)
	out, errb, code := i.install(i.requester, "--session", i.task.ID)
	if code != 0 || !strings.Contains(out, "ran install.sh from "+i.checkout) || !strings.Contains(out, "installed-app 9.9.9") {
		t.Fatalf("install %d: %s %s", code, out, errb)
	}
	if got := readFile(t, filepath.Join(i.home, "install.env")); got != "systemd=0 login=0\n" {
		t.Fatalf("install env %q", got)
	}
	if stepCount(t, i.task, "run", "executed") != 1 || stepCount(t, i.requester, "run", "executed") != 1 {
		t.Fatal("the install is not a run Step on both Sessions")
	}
}

// Install refuses a checkout that has not been landed, a dirty checkout, a
// checkout whose HEAD is not origin/main, a stranger, and a bad shape.
func TestAnInstallIsRefusedUntilTheCheckoutIsCleanAndPushed(t *testing.T) {
	i := newInstallWorld(t)
	out, errb, code := i.install(i.requester, "--session", i.task.ID)
	if code != 1 || !strings.Contains(errb, "has no install.sh") {
		t.Fatalf("install before land %d: %s %s", code, out, errb)
	}
	if out, errb, code := i.land(i.requester, "--session", i.task.ID); code != 0 {
		t.Fatalf("land %d: %s %s", code, out, errb)
	}
	out, errb, code = i.install(i.requester, "--session", i.task.ID)
	if code != 1 || !strings.Contains(errb, "is not origin/main") {
		t.Fatalf("install before push %d: %s %s", code, out, errb)
	}
	i.publishMain(t)
	writeFile(t, filepath.Join(i.checkout, "dirty.txt"), "dirty\n")
	out, errb, code = i.install(i.requester, "--session", i.task.ID)
	if code != 1 || !strings.Contains(errb, "has uncommitted changes") {
		t.Fatalf("dirty install %d: %s %s", code, out, errb)
	}
	if err := os.Remove(filepath.Join(i.checkout, "dirty.txt")); err != nil {
		t.Fatal(err)
	}
	stranger := i.session()
	out, errb, code = i.install(stranger, "--session", i.task.ID)
	if code != 1 || !strings.Contains(errb, "nor a task it requested") {
		t.Fatalf("stranger install %d: %s %s", code, out, errb)
	}
	out, errb, code = i.install(i.requester, "--session", i.task.ID, i.checkout)
	if code != 2 || !strings.Contains(errb, installUsage) {
		t.Fatalf("shaped install %d: %s %s", code, out, errb)
	}
	if _, err := os.Stat(filepath.Join(i.home, "install.env")); err == nil {
		t.Fatal("a refused install ran install.sh")
	}
}

// A mise shim and a mise wrapper are not the agent. The real binary after
// them on PATH is.
func TestAgentBinarySkipsMise(t *testing.T) {
	shimDir := t.TempDir()
	if err := os.Symlink("/usr/bin/mise", filepath.Join(shimDir, "claude")); err != nil {
		t.Fatal(err)
	}
	wrapDir := t.TempDir()
	writeFile(t, filepath.Join(wrapDir, "claude"), "#!/bin/bash\nmise use -g --quiet claude\nexec mise x claude -- claude \"$@\"\n")
	if err := os.Chmod(filepath.Join(wrapDir, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	real := t.TempDir()
	writeFile(t, filepath.Join(real, "claude"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(real, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin, err := agentBinary("claude", shimDir+":"+wrapDir+":"+real)
	if err != nil || bin != filepath.Join(real, "claude") {
		t.Fatalf("agentBinary %q %v", bin, err)
	}
}
