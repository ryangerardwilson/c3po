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
		body := fmt.Sprintf("#!/bin/sh\n%s: %s runs c3po %s\nexec %s %s \"$@\"\n", shimMarker, name, name, shellQuote(c3po), name)
		path := filepath.Join(dir, name)
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, []byte(body), 0o755); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	}
	return nil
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
