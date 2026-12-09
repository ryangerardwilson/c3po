package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// desktopCommand reports whether argv, the arguments after tesseract, is a
// desktop command that needs the desktop record or the live Hypr files:
// set, register, unregister, and list, apply, snapshot, or restore desktop.
// Inside a Session only these go to the broker, which runs list desktop and
// stages the rest for the operator.
func desktopCommand(argv []string) bool {
	if len(argv) < 2 {
		return false
	}
	switch argv[0] {
	case "set", "register", "unregister":
		return true
	case "list", "apply", "snapshot", "restore":
		return argv[1] == "desktop"
	}
	return false
}

// tesseractPending is the one desktop command a Session staged, as a JSON
// argv, and tesseractHyprBackup the copy of the live Hypr directory kept
// before the first apply. Both are in the Session's deploy directory.
const (
	tesseractPending    = "tesseract.argv"
	tesseractHyprBackup = "hypr.backup"
)

// listDesktop reports whether argv is tesseract list desktop, which only
// prints.
func listDesktop(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "list" && argv[1] == "desktop"
}

// tesseractCommand is c3po harness tesseract, which the tesseract shim in a
// Session runs. A desktop command is a request to the broker and is refused
// when there is none. apply --session <id> is the operator running what a
// Session staged. Any other command runs the tesseract on PATH in its
// place, inside the sandbox.
func tesseractCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 && args[0] == "apply" && args[1] == "--session" {
		return operatorApply("tesseract", args, stderr, func(b *Broker, id string) int {
			return b.tesseractApply(id, stdout, stderr)
		})
	}
	if desktopCommand(args) {
		if brokerwire.Socket() == "" {
			fmt.Fprintf(stderr, "c3po: tesseract %s needs the harness broker, and there is none; run it outside the sandbox\n", strings.Join(args, " "))
			return 1
		}
		return toBroker("tesseract", args, stdout, stderr)
	}
	bin, err := agentBinary("tesseract", os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{"tesseract"}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// tesseract takes one tesseract desktop command from the Session. list
// desktop only prints, so the broker runs it now, outside the sandbox, with
// the operator's environment, in the operator's home. Every other desktop
// command can write the live Hypr files or the desktop record, so the
// broker does not run it: it stages the argv in the Session's deploy
// directory, replacing any earlier stage, for c3po harness tesseract apply
// --session <id>. Any other tesseract command is refused. The request is
// recorded as a run Step.
func (b *Broker) tesseract(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"tesseract"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "tesseract", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	if !desktopCommand(req.Args) {
		return refuse(detail+" is not a desktop command; the broker takes only tesseract set, register, unregister, and list, apply, snapshot, or restore desktop", 2)
	}
	if listDesktop(req.Args) {
		code, err := b.runTesseract(req.Args, stdout, stderr)
		if err != nil {
			return refuse(err.Error(), 127)
		}
		checks := []Check{{Name: "tesseract", Result: "allowed"}, exitCheck(code), lever(leverVerified)}
		if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	dir, err := makeDeployDir(s.Worktree)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	argv, err := json.Marshal(req.Args)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	pending := filepath.Join(dir, tesseractPending)
	if err := writePrivate(pending, argv); err != nil {
		return refuse(err.Error(), 1)
	}
	checks := []Check{{Name: "tesseract", Result: "allowed"}, {Name: "stage", Result: "passed", Detail: pending}, lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", "stage "+detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	fmt.Fprintf(stdout, "staged %s; operator applies with: c3po harness tesseract apply --session %s\n", detail, s.ID)
	return 0
}

// tesseractApply is the operator's c3po harness tesseract apply --session
// <id>. It reads the one desktop command that Session staged, keeps a copy
// of ~/.config/hypr in the deploy directory unless one is already kept,
// runs the command with the operator's environment in the operator's home,
// and returns its exit status. A successful run consumes the stage. It is a
// run Step on the Session whose lever is reversible.
func (b *Broker) tesseractApply(id string, stdout, stderr io.Writer) int {
	s, err := stagedSession(id)
	if err != nil {
		fmt.Fprintln(stderr, "c3po harness tesseract apply:", err)
		return 1
	}
	detail := "apply tesseract"
	refuse := func(why string, code int) int {
		fmt.Fprintln(stderr, "c3po harness tesseract apply:", why)
		if err := refuseStep(s.ID, "run", detail, "tesseract", why); err != nil {
			fmt.Fprintf(stderr, "c3po: record: %s\n", err)
		}
		return code
	}
	dir := deployDir(s.Worktree)
	pending := filepath.Join(dir, tesseractPending)
	body, err := readStaged(pending)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	var argv []string
	if err := json.Unmarshal(body, &argv); err != nil {
		return refuse(fmt.Sprintf("%s: %v", pending, err), 1)
	}
	detail = strings.Join(append([]string{"apply tesseract"}, argv...), " ")
	if !desktopCommand(argv) || listDesktop(argv) {
		return refuse(fmt.Sprintf("%s does not hold a staged desktop command", pending), 1)
	}
	if err := backupTree(filepath.Join(b.Host.Home, ".config", "hypr"), filepath.Join(dir, tesseractHyprBackup)); err != nil {
		return refuse("backup ~/.config/hypr: "+err.Error(), 1)
	}
	code, err := b.runTesseract(argv, stdout, stderr)
	if err != nil {
		return refuse(err.Error(), 127)
	}
	if code == 0 {
		_ = os.Remove(pending)
	}
	checks := []Check{{Name: "tesseract", Result: "allowed"}, exitCheck(code), lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: record: %s\n", err)
	}
	return code
}

// runTesseract runs tesseract with argv outside the sandbox, with the
// operator's environment (HOME, XDG_RUNTIME_DIR, and the SSH agent), in the
// operator's home, never a directory a request names.
func (b *Broker) runTesseract(argv []string, stdout, stderr io.Writer) (int, error) {
	env := operatorEnv(b.Env)
	bin, err := agentBinary("tesseract", envValue(env, "PATH"))
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(bin, argv...)
	cmd.Dir = b.Host.Home
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return exitCode(cmd.Run()), nil
}

// exitCheck is the Check for a command's exit status.
func exitCheck(code int) Check {
	if code != 0 {
		return Check{Name: "exit", Result: "failed", Detail: fmt.Sprintf("exit %d", code)}
	}
	return Check{Name: "exit", Result: "passed", Detail: "exit 0"}
}

// operatorEnv is base without the variables that mark a process as inside
// a Session.
func operatorEnv(base []string) []string {
	var out []string
	for _, kv := range base {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case brokerwire.SocketEnv, brokerwire.SessionEnv, "C3PO_ACTOR":
		default:
			out = append(out, kv)
		}
	}
	return out
}

func envValue(env []string, name string) string {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == name {
			return v
		}
	}
	return ""
}
