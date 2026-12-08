package harness

import (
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
// Inside a Session only these go to the broker.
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

// tesseractCommand is c3po harness tesseract, which the tesseract shim in a
// Session runs. A desktop command is a request to the broker and is refused
// when there is none. Any other command runs the tesseract on PATH in its
// place, inside the sandbox.
func tesseractCommand(args []string, stdout, stderr io.Writer) int {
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

// tesseract runs one tesseract desktop command for the Session outside the
// sandbox, with the operator's environment (HOME, XDG_RUNTIME_DIR, and the
// SSH agent), in the directory it was asked from, and returns its output and
// exit status. It writes the live Hypr files and the desktop record, not
// the Session's worktree. Any other tesseract command is refused. The
// request is recorded as a run Step.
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
		return refuse(detail+" is not a desktop command; the broker runs only tesseract set, register, unregister, and list, apply, snapshot, or restore desktop", 2)
	}
	env := operatorEnv(b.Env)
	bin, err := agentBinary("tesseract", envValue(env, "PATH"))
	if err != nil {
		return refuse(err.Error(), 127)
	}
	cmd := exec.Command(bin, req.Args...)
	cmd.Dir = b.Host.Home
	if info, err := os.Stat(req.Dir); err == nil && info.IsDir() && filepath.IsAbs(req.Dir) {
		cmd.Dir = req.Dir
	}
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	exit := Check{Name: "exit", Result: "passed", Detail: "exit 0"}
	if code != 0 {
		exit = Check{Name: "exit", Result: "failed", Detail: fmt.Sprintf("exit %d", code)}
	}
	if err := recordStep(s.ID, "run", "executed", detail, []Check{{Name: "tesseract", Result: "allowed"}, exit}); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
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
