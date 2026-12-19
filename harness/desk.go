package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// Desk is every question c3po asks tesseract, which owns the layout. c3po
// never runs tmux and never reads tesseract's sqlite; tesseract never reads
// c3po's. The broker asks from outside every sandbox.
type Desk interface {
	// PaneOwner is the peer id tesseract stamped on a tmux pane of a
	// managed session, or an error.
	PaneOwner(pane string) (string, error)
	// Resolve is the peer id at position, 1 being the leftmost, in the
	// managed session, read from tmux's live order now.
	Resolve(session string, position int) (string, error)
	// Locate is the peer's live address, "abc 3".
	Locate(peer string) (string, error)
	// Panes is how many panes the live managed session has; 0 when it is
	// not a live managed session.
	Panes(session string) (int, error)
	// Notice shows line on the peer's pane once its agent is idle. It
	// never types into the pane.
	Notice(peer, line string) error
	// Ask puts line into the peer's own conversation, typed into its pane
	// as the agent's next prompt once the agent is idle. Only an ask uses
	// it, and line never holds a message body.
	Ask(peer, line string) error
	// MarkRequest marks the peer's pane with a pending root request; an
	// empty line clears the mark.
	MarkRequest(peer, line string) error
	// FreeRootPane is a root peer whose pane is idle, after adding a pane
	// to the root session when none is.
	FreeRootPane() (string, error)
	// StartRoot runs argv in the root peer's pane, which looks like mode.
	StartRoot(peer, mode string, argv []string) error
	// EndRoot gives the root peer's pane back its free look.
	EndRoot(peer string) error
	// PaneSession is where a pane sits, read from tmux now.
	PaneSession(pane string) (Place, error)
	// Manage makes the live tmux session a managed work session.
	Manage(session string) error
	// StampPane is the pane's peer id, stamping it when its managed
	// session's row has none for it.
	StampPane(pane string) (string, error)
	// StartSession makes a detached managed work session for dir and runs
	// argv in its pane with env added, and returns its name. With attach,
	// this process becomes the session's tmux client instead and does not
	// return unless that fails.
	StartSession(dir string, env, argv []string, attach bool) (string, error)
}

// Place is the tmux session a pane sits in: its name, its managed kind
// (work, root, or "" when unmanaged), and the pid of the pane's first
// process.
type Place struct {
	Session string
	Kind    string
	PID     int
}

// rootSessionName is the permanent root session tesseract keeps.
const rootSessionName = "root"

// tesseractDesk runs the tesseract on the operator's PATH, skipping the
// Session shims, with the operator's environment.
type tesseractDesk struct {
	env []string
}

func (d tesseractDesk) run(args ...string) (string, error) {
	bin, err := tesseractBinary(envValue(d.env, "PATH"))
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = d.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("tesseract %s: %s", strings.Join(args, " "), msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// tesseractVersion is the first line of `tesseract version` from this
// repository's binary. The OCR program of the same name exits with usage.
var tesseractVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][^\s]*)?$`)

// tesseractBinary is this repository's tesseract, not the OCR program that
// shares the name and often sits earlier on PATH. A candidate qualifies
// when `tesseract version` prints a plain version. Shims and account
// wrappers are skipped, as they are for the agents.
func tesseractBinary(path string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		candidate := filepath.Join(dir, "tesseract")
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 || isDispatcher(candidate) || isShim(candidate) || isAccountWrapper(candidate) || isMise(candidate) {
			continue
		}
		if tesseractApp(candidate) {
			return candidate, nil
		}
	}
	return "", errors.New("tesseract is not on PATH outside the c3po shims")
}

func tesseractApp(path string) bool {
	cmd := exec.Command(path, "version")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return tesseractVersion.MatchString(strings.TrimSpace(string(out)))
}

func (d tesseractDesk) PaneOwner(pane string) (string, error) {
	return d.run("resolve", "pane", pane)
}

func (d tesseractDesk) Resolve(session string, position int) (string, error) {
	return d.run("resolve", "peer", session, strconv.Itoa(position))
}

func (d tesseractDesk) Locate(peer string) (string, error) {
	return d.run("locate", "peer", peer)
}

func (d tesseractDesk) Panes(session string) (int, error) {
	out, err := d.run("list", "peers", "--json")
	if err != nil {
		return 0, err
	}
	var views []struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal([]byte(out), &views); err != nil {
		return 0, fmt.Errorf("tesseract list peers: %w", err)
	}
	n := 0
	for _, v := range views {
		if name, _, ok := strings.Cut(v.Address, " "); ok && name == session {
			n++
		}
	}
	return n, nil
}

func (d tesseractDesk) Notice(peer, line string) error {
	_, err := d.run("notice", "peer", peer, line)
	return err
}

func (d tesseractDesk) Ask(peer, line string) error {
	_, err := d.run("ask", "peer", peer, line)
	return err
}

func (d tesseractDesk) MarkRequest(peer, line string) error {
	_, err := d.run("mark", "request", peer, line)
	return err
}

func (d tesseractDesk) FreeRootPane() (string, error) {
	return d.run("free", "root", "pane")
}

func (d tesseractDesk) StartRoot(peer, mode string, argv []string) error {
	_, err := d.run(append([]string{"start", "root", peer, mode, "--"}, argv...)...)
	return err
}

func (d tesseractDesk) EndRoot(peer string) error {
	_, err := d.run("end", "root", peer)
	return err
}

func (d tesseractDesk) PaneSession(pane string) (Place, error) {
	out, err := d.run("resolve", "session", pane)
	if err != nil {
		return Place{}, err
	}
	f := strings.Split(out, "\t")
	if len(f) != 3 || f[0] == "" {
		return Place{}, fmt.Errorf("tesseract resolve session %s printed %q", pane, out)
	}
	pid, err := strconv.Atoi(f[2])
	if err != nil {
		return Place{}, fmt.Errorf("tesseract resolve session %s printed %q", pane, out)
	}
	if f[1] == "-" {
		f[1] = ""
	}
	return Place{Session: f[0], Kind: f[1], PID: pid}, nil
}

func (d tesseractDesk) Manage(session string) error {
	_, err := d.run("manage", "session", session)
	return err
}

func (d tesseractDesk) StampPane(pane string) (string, error) {
	return d.run("stamp", "pane", pane)
}

func (d tesseractDesk) StartSession(dir string, env, argv []string, attach bool) (string, error) {
	args := []string{"start", "session", dir}
	if attach {
		args = append(args, "--attach")
	}
	for _, kv := range env {
		args = append(args, "--env", kv)
	}
	args = append(append(args, "--"), argv...)
	if attach {
		bin, err := tesseractBinary(envValue(d.env, "PATH"))
		if err != nil {
			return "", err
		}
		err = syscall.Exec(bin, append([]string{"tesseract"}, args...), d.env)
		return "", fmt.Errorf("exec tesseract: %w", err)
	}
	out, err := d.run(args...)
	if err != nil {
		return "", err
	}
	name, _, _ := strings.Cut(out, "\t")
	return name, nil
}

// desk is the broker's Desk: Broker.Desk when a test set one, else
// tesseract with the operator's environment.
func (b *Broker) desk() Desk {
	if b.Desk != nil {
		return b.Desk
	}
	return tesseractDesk{env: operatorEnv(b.Env)}
}
