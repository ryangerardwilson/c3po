package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// taskRequest is a Session on another repo that a Session asks for: c3po
// harness task --repo <path> [--base <rev>] [--read-only] <agent> [--
// args...]. It takes no --writable or --lease: the new Session gets nothing
// from its requester.
type taskRequest struct {
	repo     string
	base     string
	readOnly bool
	agent    string
	args     []string
}

const taskUsage = "usage: c3po harness task --repo <path> [--base <rev>] [--read-only] <agent> [-- args...]"

func parseTask(args []string) (taskRequest, error) {
	var r taskRequest
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			r.args = args[i+1:]
			i = len(args)
		case a == "--writable" || a == "--lease":
			return r, fmt.Errorf("c3po harness task takes no %s: a task Session gets nothing from its requester; %s", a, taskUsage)
		case (a == "--repo" || a == "--base") && i+1 < len(args):
			i++
			if a == "--repo" {
				r.repo = args[i]
			} else {
				r.base = args[i]
			}
		case a == "--read-only":
			r.readOnly = true
		case r.agent == "" && a != "" && a[0] != '-':
			r.agent = a
		default:
			return r, fmt.Errorf("unexpected argument %q; %s", a, taskUsage)
		}
	}
	if r.repo == "" || r.agent == "" {
		return r, fmt.Errorf("%s", taskUsage)
	}
	return r, nil
}

// task opens a top-level Session on another repo for requester, runs its
// agent in its own sandbox with the output sent back, closes it, and gives
// requester the reconcile and checks, as spawn does for a child. The new
// Session has its own Task, requested_by the requester, and a depth one
// below it; it is not a child and inherits nothing. The repo and agent must
// be listed under [[task]]. A writable task holds the repo's writer Lease
// until it closes; a read-only one takes none and the broker refuses its
// writes. The request is a Step on requester.
func (b *Broker) task(requester *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	r, err := parseTask(req.Args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	p, ok := b.Config.Profile(r.agent, b.Host.Home)
	if !ok {
		fmt.Fprintf(stderr, "c3po: unknown agent %q\n", r.agent)
		return 2
	}
	if !filepath.IsAbs(r.repo) {
		r.repo = filepath.Join(req.Dir, r.repo)
	}
	refuse := func(guard, why string) int {
		if err := refuseStep(requester.ID, "spawn", r.agent+" on "+r.repo, guard, why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		fmt.Fprintf(stderr, "c3po: task refused: %s\n", why)
		return 1
	}
	if why := b.overLimit(requester); why != "" {
		return refuse("spawn_limit", why)
	}
	repo, why := b.taskScope(r.repo, r.agent)
	if why != "" {
		return refuse("task_scope", why)
	}
	s, why, err := b.openTask(requester, p, repo, r)
	if why != "" {
		return refuse("writer", why)
	}
	if err != nil {
		fmt.Fprintf(stderr, "c3po: task: %s\n", err)
		return 1
	}
	writer := Check{Name: "writer", Result: "allowed", Detail: "read-only"}
	if !s.ReadOnly {
		writer.Detail = "job " + writerLease(repo)
	}
	err = b.listen(s)
	if err == nil {
		err = recordStep(requester.ID, "spawn", "executed", s.ID,
			[]Check{{Name: "spawn_limit", Result: "allowed"}, {Name: "task_scope", Result: "allowed", Detail: repo}, writer})
	}
	if err == nil && p.Name == "grok" {
		if err = trustGrokFolder(b.Host.Home, s.Worktree); err != nil {
			err = fmt.Errorf("folder trust: %w", err)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "c3po: task: %s\n", err)
		if _, cerr := b.close(s); cerr != nil {
			fmt.Fprintf(stderr, "c3po: close %s: %s\n", s.ID, cerr)
		}
		return 1
	}
	fmt.Fprintf(stderr, "c3po: task session %s in %s on branch %s\n", s.ID, s.Worktree, s.Branch)
	code := b.runAgent(s, s.Worktree, r.args, nil, stdout, stderr)
	closed, err := b.close(s)
	if err != nil {
		fmt.Fprintf(stderr, "c3po: close %s: %s\n", s.ID, err)
	}
	report(stderr, s, closed)
	return code
}

// openTask opens the task Session and, for a writable task, claims the
// repo's writer Lease for it. A Lease that is held refuses the task before
// any Session is opened; why says so.
func (b *Broker) openTask(requester *Session, p Profile, repo string, r taskRequest) (*Session, string, error) {
	name := writerLease(repo)
	b.mu.Lock()
	defer b.mu.Unlock()
	if !r.readOnly {
		holder, err := leaseHolder("job", name)
		if err != nil {
			return nil, "", err
		}
		if holder != "" {
			return nil, fmt.Sprintf("%s already has a writer: session %s holds job %s until it closes; ask with --read-only to study it", repo, holder, name), nil
		}
	}
	s, err := b.open(openSpec{Profile: p, Repo: repo, Base: r.base, Requester: requester, ReadOnly: r.readOnly, Pane: requester.Pane})
	if err != nil || r.readOnly {
		return s, "", err
	}
	if err := sqlxdb.Exec(fmt.Sprintf("INSERT INTO harness_lease(session_id, kind, name, granted_at) VALUES (%s, 'job', %s, %d)",
		q(s.ID), q(name), now())); err != nil {
		_ = endSession(s)
		return nil, fmt.Sprintf("%s already has a writer: job %s: %s", repo, name, err), nil
	}
	return s, "", nil
}

// taskScope is the git root of path, with symlinks resolved, when it and
// agent are listed under [[task]], or why the task is refused.
func (b *Broker) taskScope(path, agent string) (string, string) {
	repo := resolvedRoot(path)
	if repo == "" {
		return "", fmt.Sprintf("%s is not inside a git repository", path)
	}
	for _, t := range b.Config.Tasks {
		if resolvedRoot(expand(t.Repo, b.Host.Home)) != repo {
			continue
		}
		if slices.Contains(t.Agents, agent) {
			return repo, ""
		}
		return "", fmt.Sprintf("%s is not listed for %s under [[task]] in %s", agent, repo, ConfigPath(b.Host.Home))
	}
	return "", fmt.Sprintf("%s is not listed under [[task]] in %s", repo, ConfigPath(b.Host.Home))
}

// resolvedRoot is the git root holding path with symlinks resolved, or "".
func resolvedRoot(path string) string {
	if path == "" {
		return ""
	}
	root, err := repoRoot(path)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return filepath.Clean(root)
}

// writerLease is the job Lease a writable task holds on repo: write- and
// the first 16 hex digits of the SHA-256 of the cleaned absolute root.
func writerLease(repo string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(repo)))
	return "write-" + hex.EncodeToString(sum[:])[:16]
}
