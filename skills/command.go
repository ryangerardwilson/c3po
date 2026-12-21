package skills

import (
	"errors"
	"fmt"
	"io"
)

const helpText = `c3po skills
write a skill; r2d2 skills is the screen

  c3po skills save --tier public --name <name> --path <dir> --repo <checkout>
    write dir as the skill, commit Add or Update <name>, and push main
  c3po skills save --tier private --name <name> --path <dir>
    put dir/SKILL.md at s3://skills/private/<name>/SKILL.md with nebula s3
  c3po skills remove --tier public --name <name> --repo <checkout>
    remove the skill, commit Remove <name>, and push main
  c3po skills remove --tier private --name <name>
    delete s3://skills/private/<name>/SKILL.md
  c3po skills rename --tier public --from <name> --to <new> --repo <checkout>
    rename the skill, commit Rename <name> to <new>, and push main
  c3po skills rename --tier private --from <name> --to <new>
    copy the private skill to <new> and delete <name>
  c3po skills list --tier private
    print the name of each private skill, one per line
  c3po skills get --tier private --name <name> --path <file>
    write the private skill's SKILL.md to file
  c3po skills promote --name <name> --repo <checkout> --path <dir> [--apply]
    print the diff publishing a private skill would make; write only with --apply
  c3po skills sync --repo <checkout>
    publish every public and private skill into ~/.agents/skills

A commit holds only that skill's paths, as Ryan Gerard Wilson, and only main
is pushed, never forced. A failed push keeps the commit.

A save, and an applied promote, refuse a SKILL.md that does not start
with YAML frontmatter whose name and description are non-empty.

A private skill is one file. save takes a directory whose only file is
SKILL.md; any other file is an error and nothing is put. save makes the
bucket when nebula s3 list does not name it and deletes any other object
under the skill's prefix. A private write never reads or writes the
checkout. list and get read only the private tier. promote reads the private
skill from --path, not the store. An agent caller (C3PO_ACTOR=agent) is
refused every subcommand and nothing is read or written.
`

// Run is c3po skills.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, helpText)
		return 0
	}
	r, err := parseFlags(args[1:])
	if err != nil {
		fmt.Fprintln(stderr, "c3po skills:", err)
		return 2
	}
	var res Result
	switch args[0] {
	case "list":
		return list(r, stdout, stderr)
	case "save":
		res, err = Save(r)
	case "remove":
		res, err = Remove(r)
	case "rename":
		res, err = Rename(r)
	case "get":
		res, err = Get(r)
	case "promote":
		res, err = Promote(r, stdout)
	case "sync":
		err = Sync(r)
		if err != nil {
			fmt.Fprintln(stderr, "c3po skills:", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintf(stderr, "c3po skills: unknown command %q\n", args[0])
		fmt.Fprint(stderr, helpText)
		return 2
	}
	return finish(res, err, args[0] == "promote" && !r.Apply, stdout, stderr)
}

// list prints each private skill's name on its own line.
func list(r Request, stdout, stderr io.Writer) int {
	names, err := List(r)
	if err != nil {
		return finish(Result{}, err, false, stdout, stderr)
	}
	for _, name := range names {
		fmt.Fprintln(stdout, name)
	}
	return 0
}

func finish(res Result, err error, preview bool, stdout, stderr io.Writer) int {
	for _, line := range res.Objects {
		fmt.Fprintln(stdout, line)
	}
	switch {
	case errors.Is(err, ErrPrivateStore), errors.Is(err, ErrPrivateOnly):
		fmt.Fprintln(stderr, "c3po skills:", err)
		return 2
	case err != nil:
		fmt.Fprintln(stderr, "c3po skills:", err)
		return 1
	case preview, len(res.Objects) > 0:
		return 0
	case res.Message == "":
		fmt.Fprintln(stdout, "nothing to commit; nothing pushed")
	default:
		fmt.Fprintf(stdout, "%s: committed and pushed main\n", res.Message)
	}
	return 0
}

func parseFlags(args []string) (Request, error) {
	var r Request
	fields := map[string]*string{"--tier": &r.Tier, "--name": &r.Name, "--from": &r.Name, "--to": &r.To, "--path": &r.Path, "--repo": &r.Repo}
	for i := 0; i < len(args); i++ {
		if args[i] == "--apply" {
			r.Apply = true
			continue
		}
		field, ok := fields[args[i]]
		if !ok || i+1 >= len(args) {
			return r, fmt.Errorf("unexpected argument %q; see c3po skills help", args[i])
		}
		*field = args[i+1]
		i++
	}
	return r, nil
}
