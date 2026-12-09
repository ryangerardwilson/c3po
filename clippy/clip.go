package clippy

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
)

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
	cmd.Env = w.Env
	cmd.Stdin = strings.NewReader(text)
	if file, ok := stderr.(*os.File); ok {
		cmd.Stderr = file
	}
	if err := cmd.Run(); err != nil {
		return errors.New("Unable to copy to the clipboard.")
	}
	return nil
}
