package harness

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

const installUsage = "usage: c3po harness install [--session <id>]"

// parseInstall reads c3po harness install [--session <id>]. It takes no
// path, repo, or installer argument: the checkout is the one listed under
// [[task]] for the target Session's repo.
func parseInstall(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if len(args) == 2 && args[0] == "--session" && args[1] != "" && args[1][0] != '-' {
		return args[1], nil
	}
	return "", fmt.Errorf("%s", installUsage)
}

// install is c3po harness install from inside s: the broker runs the
// [[task]] checkout's install.sh from outside the sandbox, as the
// operator, after that checkout is clean and HEAD is origin/main. The
// Session still cannot write the live install paths. The install is a run
// Step on the target and, when the caller is another Session, on the
// caller, whose lever is reversible: the broker ran the installer and did
// not judge the installed files.
func (b *Broker) install(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := parseInstall(req.Args)
	if id == "" && s != nil {
		id = s.ID
	}
	steps := publishSteps{op: "run", name: "install", caller: s, target: sessionExists(id)}
	if err != nil {
		steps.refuse(stderr, strings.Join(req.Args, " "), "usage", err.Error())
		return 2
	}
	if id == "" {
		steps.refuse(stderr, "", "usage", installUsage)
		return 2
	}
	t, why := publishTargetFor(s, id)
	checkout := ""
	if why == "" {
		checkout, why = b.taskCheckout(t)
	}
	if why == "" {
		why = installReady(checkout, t)
	}
	if why != "" {
		steps.refuse(stderr, id, "install", why)
		return 1
	}
	code, runErr := b.runInstall(checkout, stdout, stderr)
	if runErr != nil {
		steps.refuse(stderr, checkout, "install", runErr.Error())
		return 127
	}
	if code != 0 {
		steps.refuse(stderr, checkout, "install", fmt.Sprintf("install.sh exited %d", code))
		return code
	}
	b.printInstalledVersion(checkout, stdout)
	steps.executedWith(stderr, checkout, []Check{{Name: "checkout", Result: "allowed", Detail: checkout}, lever(leverReversible)})
	return 0
}

// installReady is why checkout cannot be installed, or "". The checkout
// must hold a regular install.sh, be clean, and have HEAD at origin/main.
// A task's branch must be that same commit, so install follows land and
// push.
func installReady(checkout string, t publishTarget) string {
	script := filepath.Join(checkout, "install.sh")
	info, err := os.Lstat(script)
	if err != nil || !info.Mode().IsRegular() {
		return checkout + " has no install.sh"
	}
	status, err := git(checkout, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err.Error()
	}
	if status != "" {
		return checkout + " has uncommitted changes: the operator has uncommitted work there; it is left as it is, and nothing was installed"
	}
	head, err := git(checkout, "rev-parse", "HEAD")
	if err != nil {
		return err.Error()
	}
	main, err := git(checkout, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/main")
	if err != nil || main == "" {
		return checkout + " has no origin/main"
	}
	if head != main {
		return fmt.Sprintf("%s at %s is not origin/main at %s", checkout, head, main)
	}
	if t.RequestedBy == "" {
		return ""
	}
	tip, err := git(checkout, "rev-parse", "--verify", "--quiet", "refs/heads/"+t.Branch+"^{commit}")
	if err != nil || tip != head {
		return fmt.Sprintf("branch %s is not the checkout HEAD; land and push before install", t.Branch)
	}
	return ""
}

// runInstall runs the checkout's install.sh from that checkout, outside
// the sandbox, with the operator's environment. Systemd activation and the
// login theme stay off, so a tesseract install does not restart the
// display watcher, tmux restore, or the Slack timer.
func (b *Broker) runInstall(checkout string, stdout, stderr io.Writer) (int, error) {
	env := append(operatorEnv(b.Env), "TM_INSTALL_ACTIVATE_SYSTEMD=0", "TESSERACT_INSTALL_LOGIN_THEME=0")
	cmd := exec.Command("bash", filepath.Join(checkout, "install.sh"), "from", checkout)
	cmd.Dir = checkout
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	if _, ok := err.(*exec.ExitError); ok {
		return exitCode(err), nil
	}
	return 0, err
}

// printInstalledVersion prints ~/.local/bin/<checkout name> version when
// that command succeeds.
func (b *Broker) printInstalledVersion(checkout string, stdout io.Writer) {
	bin := filepath.Join(b.Host.Home, ".local", "bin", filepath.Base(checkout))
	cmd := exec.Command(bin, "version")
	cmd.Env = operatorEnv(b.Env)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return
	}
	fmt.Fprint(stdout, string(out))
	if out[len(out)-1] != '\n' {
		fmt.Fprintln(stdout)
	}
}
