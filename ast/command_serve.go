package ast

import (
	"io"

	"github.com/ryangerardwilson/c3po/ast/internal/cli"
)

// ServePatch runs one c3po ast patch for the harness broker, outside the
// sandbox, with the same output and exit status the command gives anywhere
// else. args are the words after ast, dir is the caller's directory, and in
// is the caller's standard input. confine sees the file the patch names and
// the hash the caller expects before anything is written; an error from it
// refuses the patch with exit 1. Any command other than patch is refused.
func ServePatch(args []string, dir string, in io.Reader, confine func(path, expectHash string) error, stdout, stderr io.Writer) int {
	runner := cli.NewRunner(stdout, stderr)
	runner.Cwd = dir
	runner.In = in
	runner.Broker = ""
	runner.Confine = confine
	runner.Only = "patch"
	return runner.Run(args)
}
