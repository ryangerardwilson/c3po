package harness

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// merge brings a closed child's work into its parent's worktree: c3po
// harness merge <child>. The broker commits the child's worktree on its
// branch, merges that branch into the parent's worktree, and runs the
// checks on the merged result. A failed check reverses the merge. The merge
// is a Step on the parent: its lever is verified when the checks passed on
// the merged result and reversible when one failed and the merge was
// reversed. The parent is given the child's reconcile and closing checks
// with the result.
func (b *Broker) merge(parent *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	child, why := b.mergeable(parent, req.Args)
	if why == "" {
		why = commitChild(child)
	}
	if why == "" {
		why = mergeBranch(parent.Worktree, child.Branch)
	}
	if why != "" {
		if err := refuseStep(parent.ID, "merge", strings.Join(req.Args, " "), "merge", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		fmt.Fprintln(stderr, "c3po: merge refused:", why)
		return 1
	}
	checks, code := b.verifyMerge(parent)
	if code == 0 {
		checks = append(checks, lever(leverVerified))
	} else {
		checks = append(checks, lever(leverReversible))
	}
	if err := recordStep(parent.ID, "merge", "executed", child.ID, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	closing, _ := stepChecks(child.ID, "run")
	for _, c := range closing {
		fmt.Fprintf(stdout, "child %s closing check %s: %s\n", child.ID, c.Name, c.Result)
	}
	for _, c := range checks {
		fmt.Fprintf(stdout, "merge check %s: %s\n", c.Name, c.Result)
	}
	return code
}

// mergeable is the parent's closed child named by args, or why it is not.
// A child whose worktree holds a bypass is not merged.
func (b *Broker) mergeable(parent *Session, args []string) (*Session, string) {
	if len(args) != 1 {
		return nil, "usage: c3po harness merge <child-session>"
	}
	child, err := loadSession(args[0])
	switch {
	case err != nil:
		return nil, err.Error()
	case child.ParentID != parent.ID:
		return nil, fmt.Sprintf("session %s is not a child of session %s", args[0], parent.ID)
	case !child.ended:
		return nil, fmt.Sprintf("session %s is still running", args[0])
	}
	bypass, err := reconcile(child)
	if err != nil {
		return nil, err.Error()
	}
	if len(bypass) > 0 {
		return nil, fmt.Sprintf("session %s has files changed outside the broker: %s", child.ID, strings.Join(bypass, ", "))
	}
	return child, ""
}

// commitChild commits the child's worktree on its branch, unsigned until
// the signing slice, with hooks off.
func commitChild(child *Session) string {
	status, err := git(child.Worktree, "status", "--porcelain")
	if err != nil {
		return err.Error()
	}
	if status == "" {
		return ""
	}
	if _, err := git(child.Worktree, "add", "-A"); err != nil {
		return err.Error()
	}
	if _, err := git(child.Worktree, identity(child.Worktree, "commit", "--quiet", "-m", "Session "+child.ID)...); err != nil {
		return err.Error()
	}
	return ""
}

// identity runs a git command unsigned and with hooks off, as the broker
// when the repository names no committer. With hooks off a hook in the
// repository runs nothing outside the sandbox on a commit or a merge.
func identity(dir string, args ...string) []string {
	flags := []string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
	if email, _ := git(dir, "config", "user.email"); email == "" {
		flags = append(flags, "-c", "user.name=c3po broker", "-c", "user.email=c3po@localhost")
	}
	return append(flags, args...)
}

func mergeBranch(worktree, branch string) string {
	if _, err := git(worktree, identity(worktree, "merge", "--no-ff", "--no-edit", branch)...); err != nil {
		_, _ = git(worktree, "merge", "--abort")
		return err.Error()
	}
	return ""
}

// verifyMerge records the merged files as the broker's, runs the checks on
// the merged result, and reverses the merge when one fails.
func (b *Broker) verifyMerge(parent *Session) ([]Check, int) {
	merged, _ := git(parent.Worktree, "rev-parse", "HEAD")
	changed := b.rehash(parent, "HEAD^1", "HEAD")
	checks := []Check{{Name: "merge", Result: "passed", Detail: merged}}
	ran := b.runChecks(parent, parent.Worktree)
	failed := false
	for _, c := range ran {
		failed = failed || c.Result == "failed"
	}
	if !failed {
		return append(checks, ran...), 0
	}
	if _, err := git(parent.Worktree, "reset", "--merge", "HEAD^1"); err == nil {
		for i := range ran {
			if ran[i].Result == "failed" {
				ran[i].Reversal = merged
			}
		}
	}
	b.recordHashes(parent, changed)
	return append(checks, ran...), 1
}

// rehash records the current hash of each file that differs between two
// commits, and returns those paths.
func (b *Broker) rehash(s *Session, from, to string) []string {
	out, err := gitRaw(s.Worktree, "diff", "--name-only", "-z", from, to)
	if err != nil {
		return nil
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	b.recordHashes(s, paths)
	return paths
}

func (b *Broker) recordHashes(s *Session, paths []string) {
	hashes := map[string]string{}
	for _, p := range paths {
		hashes[p] = fileHash(filepath.Join(s.Worktree, p))
	}
	_ = recordFiles(s.ID, hashes)
}

// loadSession reads a Session row.
func loadSession(id string) (*Session, error) {
	var rows []struct {
		ID       string `json:"id"`
		TaskID   string `json:"task_id"`
		ParentID string `json:"parent_id"`
		Agent    string `json:"agent"`
		Repo     string `json:"repo"`
		Worktree string `json:"worktree"`
		Branch   string `json:"branch"`
		Ended    int64  `json:"ended_at"`
	}
	err := sqlxdb.Query("SELECT id, task_id, COALESCE(parent_id, '') AS parent_id, agent, repo, worktree, branch, "+
		"COALESCE(ended_at, 0) AS ended_at FROM harness_session WHERE id = "+q(id), &rows)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("no session %s", id)
	}
	r := rows[0]
	return &Session{ID: r.ID, TaskID: r.TaskID, ParentID: r.ParentID, Agent: r.Agent, Repo: r.Repo,
		Worktree: r.Worktree, Branch: r.Branch, ended: r.Ended != 0}, nil
}
