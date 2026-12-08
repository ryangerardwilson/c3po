package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/ast/internal/files"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// forward sends a write command (patch, create, append, delete, move, or
// apply) to the Session's broker as the operation cmd. Inside a harness
// sandbox the worktree is read-only, so the broker checks the hashes and the
// cc gate and writes the files. The broker's output and exit status are this
// command's. When the broker cannot be reached the command fails and nothing
// is written.
func (r Runner) forward(cmd string, args []string) int {
	dir := r.Cwd
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return r.exit(err)
		}
	}
	req := brokerwire.Request{Op: cmd, Args: absoluteFileFlags(args, dir), Dir: dir}
	if hasArg(args, "--stdin") {
		in := r.In
		if in == nil {
			in = os.Stdin
		}
		body, err := files.ReadStdin(in)
		if err != nil {
			return r.exit(err)
		}
		req.Stdin = body
	}
	code, err := brokerwire.Call(r.Broker, req, r.Out, r.Err)
	if err != nil {
		_, _ = fmt.Fprintln(r.Err, "Error:", err.Error())
		return ExitFail
	}
	return code
}

// fileFlags name files a write command reads its text or manifest from. The
// broker runs in another directory, so their relative paths are made
// absolute here.
var fileFlags = []string{"--old-file", "--new-file", "--ops-file", "--from-file"}

func absoluteFileFlags(args []string, dir string) []string {
	out := append([]string(nil), args...)
	for i := 0; i < len(out); i++ {
		for _, flag := range fileFlags {
			switch {
			case out[i] == flag && i+1 < len(out):
				out[i+1] = absoluteFrom(dir, out[i+1])
				i++
			case strings.HasPrefix(out[i], flag+"="):
				out[i] = flag + "=" + absoluteFrom(dir, strings.TrimPrefix(out[i], flag+"="))
			}
		}
	}
	return out
}

func absoluteFrom(dir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
