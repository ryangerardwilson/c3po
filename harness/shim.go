package harness

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// shimNames are the agent names the shims take over.
var shimNames = []string{"claude", "codex", "grok"}

// WriteShims writes one shim per agent into dir. A shim runs c3po <agent>
// with its arguments unchanged, so `codex resume <thread_id>`, `codex
// --profile <profile> resume <thread_id>`, and `grok --resume <session-id>`
// reach the launcher as they are. c3po is the absolute c3po binary.
func WriteShims(dir, c3po string) error {
	if !filepath.IsAbs(c3po) {
		return fmt.Errorf("the shims need an absolute c3po path, not %q", c3po)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range shimNames {
		if err := writeShim(dir, name, c3po, name); err != nil {
			return err
		}
	}
	return nil
}

// writeShim writes dir/name, which runs c3po command with its arguments.
func writeShim(dir, name, c3po, command string) error {
	body := fmt.Sprintf("#!/bin/sh\n%s: %s runs c3po %s\nexec %s %s \"$@\"\n", shimMarker, name, command, shellQuote(c3po), command)
	path := filepath.Join(dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// pathFile is the file in a Session's bin that BASH_ENV and ENV name.
const pathFile = "path.sh"

// writePathFile writes dir/path.sh, which puts dir first on PATH when it
// is not already. A shell that sources it after a bashrc or mise put
// ~/.local/bin first runs the shims again. It is not executable, so a PATH
// lookup never runs it.
func writePathFile(dir string) error {
	q := shellQuote(dir)
	body := fmt.Sprintf("%s: BASH_ENV and ENV source this to put the Session's shims first on PATH\n"+
		"case \"$PATH\" in\n%s | %s:*) ;;\n*) PATH=%s:\"$PATH\"; export PATH ;;\nesac\n", shimMarker, q, q, q)
	path := filepath.Join(dir, pathFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shimsCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: c3po harness shims <dir>")
		return 2
	}
	self, err := os.Executable()
	if err == nil {
		err = WriteShims(args[0], self)
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po harness shims:", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote claude, codex, and grok shims to %s; put it first on PATH\n", args[0])
	return 0
}
