package clippy

import (
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// CopyOp is the broker operation c3po clippy asks for inside a Session.
const CopyOp = "clippy"

// Clipboard receives copied text. Tests replace it.
type Clipboard interface {
	Copy(text string, stderr io.Writer) error
}

// WLCopy pipes text to wl-copy. The text is never an argument. Bin, when
// set, is the wl-copy to run instead of the one on PATH, and Env, when set,
// is its whole environment, so a caller can pass another process's
// WAYLAND_DISPLAY.
type WLCopy struct {
	Bin string
	Env []string
}

// Copy sends text to wl-copy on stdin.
// wl-copy forks and the child serves the clipboard. A stderr Writer that is
// not an *os.File is fed by a pipe, and Wait stays blocked while that child
// holds the pipe.
func (w WLCopy) Copy(text string, stderr io.Writer) error {
	bin := w.Bin
	if bin == "" {
		found, err := exec.LookPath("wl-copy")
		if err != nil {
			return errors.New("wl-copy is required.")
		}
		bin = found
	}
	cmd := exec.Command(bin)
	cmd.Env = resolveEnv(w.Env)
	cmd.Stdin = strings.NewReader(text)
	// Start wl-copy in its own session and process group so its forked
	// clipboard-serving child survives when a caller (such as an agent
	// CLI's bash tool) kills the command's process group on exit.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if file, ok := stderr.(*os.File); ok {
		cmd.Stderr = file
	}
	if err := cmd.Run(); err != nil {
		return errors.New("Unable to copy to the clipboard.")
	}
	return nil
}

// ResolveWaylandDisplay finds a live Wayland socket name for env. When
// WAYLAND_DISPLAY is already live it returns that value. When it is unset
// or not accepting connections, it scans XDG_RUNTIME_DIR/wayland-* (skipping
// *.lock files) for a live Unix socket. If none is live, ok is false.
func ResolveWaylandDisplay(env []string) (string, bool) {
	wd := envLookup(env, "WAYLAND_DISPLAY")
	runtimeDir := envLookup(env, "XDG_RUNTIME_DIR")
	if wd != "" && isLiveWaylandSocket(waylandSocketPath(runtimeDir, wd)) {
		return wd, true
	}
	if runtimeDir == "" {
		return "", false
	}
	matches, _ := filepath.Glob(filepath.Join(runtimeDir, "wayland-*"))
	sort.Strings(matches)
	for _, p := range matches {
		if strings.HasSuffix(p, ".lock") {
			continue
		}
		if isLiveWaylandSocket(p) {
			return filepath.Base(p), true
		}
	}
	return "", false
}

func resolveEnv(env []string) []string {
	base := env
	if base == nil {
		base = os.Environ()
	}
	wd, ok := ResolveWaylandDisplay(base)
	if !ok || wd == envLookup(base, "WAYLAND_DISPLAY") {
		return env
	}
	return setEnvValue(base, "WAYLAND_DISPLAY", wd)
}

func waylandSocketPath(runtimeDir, display string) string {
	if filepath.IsAbs(display) || runtimeDir == "" {
		return display
	}
	return filepath.Join(runtimeDir, display)
}

func isLiveWaylandSocket(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return false
	}
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func envLookup(env []string, key string) string {
	prefix := key + "="
	val := ""
	for _, kv := range env {
		if after, ok := strings.CutPrefix(kv, prefix); ok {
			val = after
		}
	}
	return val
}

func setEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, prefix+value)
}
