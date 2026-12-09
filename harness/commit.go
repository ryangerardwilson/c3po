package harness

import (
	"fmt"
	"io"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

const commitUsage = "usage: c3po harness commit [-m <message>]"

// parseCommit is the message of c3po harness commit [-m <message>]. It
// takes no path, repo, or branch: the worktree and branch are the
// Session's.
func parseCommit(args []string, id string) (string, error) {
	msg := "Session " + id
	for i := 0; i < len(args); i++ {
		if args[i] != "-m" || i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
			return "", fmt.Errorf("unexpected argument %q; %s", args[i], commitUsage)
		}
		i++
		msg = args[i]
	}
	return msg, nil
}

// commit stages the Session's worktree and commits it on the Session's
// branch, unsigned and with hooks off, as commitChild does for a merge: c3po harness commit
// [-m <message>]. It runs git only in that worktree, from outside the
// sandbox, since the index lock lives in the repo's shared git directory.
// It does not merge, rebase, fetch, or push; the branch stays for the
// operator to merge. A clean worktree is nothing to commit. The commit is a
// Step on the Session whose lever is reversible: nothing checked its
// content, and it sits on the Session's branch.
func (b *Broker) commit(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	msg, err := parseCommit(req.Args, s.ID)
	if err != nil {
		if rerr := refuseStep(s.ID, "commit", strings.Join(req.Args, " "), "usage", err.Error()); rerr != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", rerr)
		}
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	status, err := git(s.Worktree, "status", "--porcelain")
	if err == nil && status == "" {
		if err := recordStep(s.ID, "commit", "executed", "nothing to commit", []Check{{Name: "worktree", Result: "allowed", Detail: s.Branch}, lever(leverReversible)}); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		fmt.Fprintf(stdout, "nothing to commit in %s on branch %s\n", s.Worktree, s.Branch)
		return 0
	}
	if err == nil {
		_, err = git(s.Worktree, "add", "-A")
	}
	if err == nil {
		_, err = git(s.Worktree, identity(s.Worktree, "commit", "--quiet", "-m", msg)...)
	}
	if err != nil {
		if rerr := refuseStep(s.ID, "commit", msg, "commit", err.Error()); rerr != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", rerr)
		}
		fmt.Fprintln(stderr, "c3po: commit refused:", err)
		return 1
	}
	head, _ := git(s.Worktree, "rev-parse", "HEAD")
	if err := recordStep(s.ID, "commit", "executed", head, []Check{{Name: "worktree", Result: "allowed", Detail: s.Branch}, lever(leverReversible)}); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	fmt.Fprintf(stdout, "committed %s on branch %s; it stays there for the operator to merge\n", head, s.Branch)
	return 0
}
