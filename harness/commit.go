package harness

import (
	"fmt"
	"io"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/version"
)

const commitUsage = "usage: c3po harness commit [-m <message>] [--session <id>]"

// commitRequest is one parsed c3po harness commit. msg is "" when -m is not
// given, and session is "" when --session is not.
type commitRequest struct {
	msg, session string
}

// parseCommit reads c3po harness commit [-m <message>] [--session <id>]. It
// takes no path, repo, or branch: the worktree and branch are the target
// Session's.
func parseCommit(args []string) (commitRequest, error) {
	var r commitRequest
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-m" && i+1 < len(args) && strings.TrimSpace(args[i+1]) != "":
			i++
			r.msg = args[i]
		case args[i] == "--session" && i+1 < len(args) && r.session == "" && args[i+1] != "":
			i++
			r.session = args[i]
		default:
			return r, fmt.Errorf("unexpected argument %q; %s", args[i], commitUsage)
		}
	}
	return r, nil
}

// commit is c3po harness commit from inside s. The broker holds its write
// lock for the git it runs.
func (b *Broker) commit(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return runCommit(s, req.Args, stdout, stderr)
}

// commitCommand is c3po harness commit run outside a Session, where
// --session is required.
func commitCommand(args []string, stdout, stderr io.Writer) int {
	r, err := parseCommit(args)
	if err == nil && r.session == "" {
		err = fmt.Errorf("outside a harness Session, --session <id> is required; %s", commitUsage)
	}
	if err != nil {
		fmt.Fprintf(stderr, "c3po harness commit: %s\n", err)
		return 2
	}
	return runCommit(nil, args, stdout, stderr)
}

// runCommit stages the target Session's worktree and commits it on that
// Session's branch, unsigned and with hooks off, as commitChild does for a
// merge. The target is the caller (nil outside a Session), or with
// --session the caller or a writable task it requested, ended or open, as
// publishTargetFor says. It runs git only in that worktree, from outside
// the sandbox, since the index lock lives in the repo's shared git
// directory. It does not merge, rebase, fetch, or push; the branch stays
// for the operator to merge. A clean worktree is nothing to commit. A
// worktree that has internal/version/version.go and changes other files
// without moving that constant is refused, as version.Check says; a repo
// without the file commits as before. The commit is a Step on the target,
// and on a different caller with the target's id, whose lever is
// reversible: nothing else checked its content, and it sits on the
// target's branch.
func runCommit(caller *Session, args []string, stdout, stderr io.Writer) int {
	r, err := parseCommit(args)
	id := r.session
	if id == "" && caller != nil {
		id = caller.ID
	}
	steps := publishSteps{op: "commit", caller: caller, target: sessionExists(id)}
	if err != nil {
		steps.refuse(stderr, strings.Join(args, " "), "usage", err.Error())
		return 2
	}
	t, why := publishTargetFor(caller, id)
	if why != "" {
		steps.refuse(stderr, strings.Join(args, " "), "commit", why)
		return 1
	}
	msg := r.msg
	if msg == "" {
		msg = "Session " + t.ID
	}
	checks := []Check{{Name: "worktree", Result: "allowed", Detail: t.Branch}, lever(leverReversible)}
	status, err := git(t.Worktree, "status", "--porcelain")
	if err == nil && status == "" {
		steps.executedWith(stderr, "nothing to commit", checks)
		fmt.Fprintf(stdout, "nothing to commit in %s on branch %s\n", t.Worktree, t.Branch)
		return 0
	}
	if err == nil {
		if verr := version.Check(t.Worktree, true); verr != nil {
			steps.refuse(stderr, msg, "version", verr.Error())
			return 1
		}
		_, err = git(t.Worktree, "add", "-A")
	}
	if err == nil {
		_, err = git(t.Worktree, identity(t.Worktree, "commit", "--quiet", "-m", msg)...)
	}
	if err != nil {
		steps.refuse(stderr, msg, "commit", err.Error())
		return 1
	}
	head, _ := git(t.Worktree, "rev-parse", "HEAD")
	steps.executedWith(stderr, head, checks)
	fmt.Fprintf(stdout, "committed %s on branch %s; it stays there for the operator to merge\n", head, t.Branch)
	return 0
}
