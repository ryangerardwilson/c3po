package harness

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/ast"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// taskApplyOp is the broker operation c3po harness apply sends. apply is
// already c3po ast apply in the Session's own worktree.
const taskApplyOp = "taskapply"

const taskApplyUsage = "usage: c3po harness apply --session <id> <diff>"

// parseTaskApply reads c3po harness apply --session <id> <diff>.
func parseTaskApply(args []string) (string, string, error) {
	if len(args) != 3 || args[0] != "--session" || args[1] == "" || args[1][0] == '-' || args[2] == "" || args[2][0] == '-' {
		return "", "", errors.New(taskApplyUsage)
	}
	return args[1], args[2], nil
}

// taskApply is c3po harness apply from inside s: the broker runs c3po ast
// apply on a diff in the scratch of a task s requested, in that task's
// worktree and nowhere else, from outside the sandbox, which still cannot
// write that worktree. It is for a task whose agent wrote its patch and is
// gone. It refuses, writing nothing, a task s did not request, a read-only
// task, a repo whose writer Lease a Session holds, a diff that is not a
// regular file in the task's scratch or the requester's scratch, and a
// diff naming a path outside the task's worktree or in its .git. It holds
// the writer Lease only for the
// apply, and does not commit, push, land, or open a Session. The apply is
// an edit Step on the task and on s, whose lever is reversible: the broker
// wrote the task's worktree and did not judge the content.
func (b *Broker) taskApply(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, diff, err := parseTaskApply(req.Args)
	steps := publishSteps{op: "edit", name: "apply", caller: s, target: sessionExists(id)}
	if err != nil {
		steps.refuse(stderr, strings.Join(req.Args, " "), "usage", err.Error())
		return 2
	}
	t, why := publishTargetFor(s, id)
	if why == "" && t.RequestedBy != s.ID {
		why = fmt.Sprintf("session %s did not request session %s with c3po harness task; only a task's requester applies its diff", s.ID, id)
	}
	if why != "" {
		steps.refuse(stderr, id+" "+diff, "apply", why)
		return 1
	}
	task, err := applyTarget(id)
	if err != nil {
		steps.refuse(stderr, id+" "+diff, "apply", err.Error())
		return 1
	}
	diff, why = taskDiff(req.Dir, diff, task.Scratch, s.Scratch)
	if why != "" {
		steps.refuse(stderr, diff, "scratch", why)
		return 1
	}
	name := writerLease(task.Repo)
	if why := releaseDeadWriter(b, id, name, stderr); why != "" {
		steps.refuse(stderr, diff, "writer", why)
		return 1
	}
	release, why := takeWriter(s, task.Repo, name)
	if why != "" {
		steps.refuse(stderr, diff, "writer", why)
		return 1
	}
	defer release(stderr)
	targets, refusal, code := applyInWorktree(task.Worktree, diff, stdout, stderr)
	if code != 0 {
		steps.refuse(stderr, diff, or(refusal, "apply"), fmt.Sprintf("c3po ast apply in %s exited %d", task.Worktree, code))
		return code
	}
	hashes := map[string]string{}
	for _, target := range targets {
		if rel, err := filepath.Rel(task.Worktree, target); err == nil {
			hashes[rel] = fileHash(target)
		}
	}
	if err := recordFiles(id, hashes); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	steps.executedWith(stderr, diff, []Check{{Name: "worktree", Result: "allowed", Detail: task.Worktree},
		{Name: "scratch", Result: "allowed", Detail: task.Scratch}, {Name: "writer", Result: "allowed", Detail: "job " + name}, lever(leverReversible)})
	fmt.Fprintf(stdout, "applied %s in %s on branch %s; nothing was committed\n", diff, task.Worktree, t.Branch)
	return 0
}

// applyTask is the part of a task's Session row an apply needs.
type applyTask struct {
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"`
	Scratch  string `json:"scratch_dir"`
}

func applyTarget(id string) (applyTask, error) {
	var rows []applyTask
	if err := sqlxdb.Query("SELECT repo, worktree, scratch_dir FROM harness_session WHERE id = "+q(id), &rows); err != nil {
		return applyTask{}, err
	}
	if len(rows) == 0 {
		return applyTask{}, fmt.Errorf("there is no session %s", id)
	}
	return rows[0], nil
}

// taskDiff is diff, resolved from dir when relative, when it is a regular
// file inside the task's scratch or the requester's scratch, or why it is
// refused.
func taskDiff(dir, diff, taskScratch, callerScratch string) (string, string) {
	if !filepath.IsAbs(diff) {
		diff = filepath.Join(dir, diff)
	}
	diff = filepath.Clean(diff)
	if !within(taskScratch, diff) && !within(callerScratch, diff) {
		return diff, fmt.Sprintf("%s is not inside the task's scratch %s or the requester's scratch %s; the broker applies only a diff left there", diff, taskScratch, callerScratch)
	}
	info, err := os.Lstat(diff)
	if err != nil {
		return diff, err.Error()
	}
	if !info.Mode().IsRegular() {
		return diff, fmt.Sprintf("%s is not a regular file in the task's scratch or the requester's scratch", diff)
	}
	return diff, ""
}

// releaseDeadWriter releases the writer Lease when the task being applied
// still holds it and its broker no longer answers. The agent is gone, so
// the lease would otherwise block the apply forever. A different Session
// that holds the lease is left alone.
func releaseDeadWriter(b *Broker, task, name string, stderr io.Writer) string {
	holder, err := leaseHolder("job", name)
	if err != nil {
		return err.Error()
	}
	if holder != task || answers(filepath.Join(b.Sockets, holder, "broker.sock")) {
		return ""
	}
	if err := releaseLease(holder, "job", name); err != nil {
		return err.Error()
	}
	fmt.Fprintf(stderr, "c3po: session %s holds job %s but its broker is gone; the lease is released\n", holder, name)
	return ""
}

// takeWriter gives s the writer Lease name on repo for one apply and
// returns what releases it, or why it is refused: a Session holds it.
func takeWriter(s *Session, repo, name string) (func(io.Writer), string) {
	holder, err := leaseHolder("job", name)
	if err != nil {
		return nil, err.Error()
	}
	if holder != "" {
		return nil, fmt.Sprintf("session %s holds job %s, the writer Lease on %s; the broker applies a diff there only while no Session holds it", holder, name, repo)
	}
	if err := sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_lease(session_id, kind, name, granted_at) VALUES (%s, 'job', %s, %d)",
		q(s.ID), q(name), now())); err != nil {
		return nil, fmt.Sprintf("job %s: %s", name, err)
	}
	return func(stderr io.Writer) {
		if err := releaseLease(s.ID, "job", name); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: release job %s: %s\n", name, err)
		}
	}, ""
}

// applyInWorktree runs c3po ast apply --from-file diff in worktree, with
// every path the diff names confined to worktree and kept out of its .git.
// It returns the paths the diff names, the guard that refused one, or "",
// and the exit status.
func applyInWorktree(worktree, diff string, stdout, stderr io.Writer) ([]string, string, int) {
	var targets []string
	refusal := ""
	confine := func(path, _ string) error {
		targets = append(targets, path)
		if !within(worktree, path) {
			refusal = "worktree"
			return fmt.Errorf("%s is outside the task's worktree %s; the broker applies a task's diff only there", path, worktree)
		}
		if gitPointer(worktree, path) {
			refusal = "git_pointer"
			return fmt.Errorf("%s is the task worktree's .git pointer; the broker does not write it", path)
		}
		return nil
	}
	code := ast.Serve("apply", []string{"apply", "--from-file", diff}, worktree, bytes.NewReader(nil), confine, stdout, stderr)
	return targets, refusal, code
}

// requestedTask is the task Session s requested whose worktree is root,
// or "".
func requestedTask(s *Session, root string) string {
	var rows []struct {
		ID       string `json:"id"`
		Worktree string `json:"worktree"`
	}
	if err := sqlxdb.Query("SELECT s.id, s.worktree FROM harness_session s JOIN harness_task t ON t.id = s.task_id WHERE t.requested_by = "+q(s.ID), &rows); err != nil {
		return ""
	}
	for _, r := range rows {
		if within(r.Worktree, root) && within(root, r.Worktree) {
			return r.ID
		}
	}
	return ""
}
