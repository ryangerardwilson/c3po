package ast

import (
	"fmt"
	"io"

	"github.com/ryangerardwilson/c3po/ast/internal/cli"
)

// Serve runs one c3po ast write command for the harness broker, outside the
// sandbox, with the same output and exit status the command gives anywhere
// else. op is the operation the request names: patch, create, append,
// delete, move, or apply. args are the words after ast, and their command
// must be op. dir is the caller's directory, and in is the caller's standard
// input. confine sees each file the command names and the hash the caller
// expects of it ("" for a file that must be absent) before anything is
// written; an error from it refuses the command with exit 1.
func Serve(op string, args []string, dir string, in io.Reader, confine func(path, expectHash string) error, stdout, stderr io.Writer) int {
	if !cli.Brokered(op) {
		_, _ = fmt.Fprintf(stderr, "Error: c3po ast %s is not a write the broker serves\n", op)
		return cli.ExitUsage
	}
	runner := cli.NewRunner(stdout, stderr)
	runner.Cwd = dir
	runner.In = in
	runner.Broker = ""
	runner.Confine = confine
	runner.Only = op
	return runner.Run(args)
}
