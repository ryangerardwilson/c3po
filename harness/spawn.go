package harness

import (
	"fmt"
	"io"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// spawnRequest is a child a Session asks for: c3po harness spawn <agent>
// [--writable <path>]... [--lease <kind>:<name>]... [-- args...]. Inside a
// sandbox the shims send c3po claude, codex, and grok here with no extras.
type spawnRequest struct {
	agent    string
	writable []string
	leases   []leaseName
	args     []string
}

type leaseName struct{ kind, name string }

func parseSpawn(args []string) (spawnRequest, error) {
	var r spawnRequest
	if len(args) == 0 {
		return r, fmt.Errorf("usage: c3po harness spawn <agent> [--writable <path>]... [--lease <kind>:<name>]... [-- args...]")
	}
	r.agent = args[0]
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			r.args = args[i+1:]
			return r, nil
		case (a == "--writable" || a == "--lease") && i+1 < len(args):
			i++
			if a == "--writable" {
				r.writable = append(r.writable, args[i])
				continue
			}
			kind, name, ok := strings.Cut(args[i], ":")
			if !ok {
				return r, fmt.Errorf("--lease takes <kind>:<name>, not %q", args[i])
			}
			r.leases = append(r.leases, leaseName{kind, name})
		default:
			return r, fmt.Errorf("unexpected argument %q; agent arguments follow --", a)
		}
	}
	return r, nil
}

// spawn creates a child Session for parent, runs the child's agent in its own
// sandbox with its output sent back to the parent, closes it, and gives the
// parent the child's reconcile and checks. The spawn is a Step on the
// parent; a refusal is a refused Step with one refused Check.
func (b *Broker) spawn(parent *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	r, err := parseSpawn(req.Args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	p, ok := b.Config.Profile(r.agent, b.Host.Home)
	if !ok {
		fmt.Fprintf(stderr, "c3po: unknown agent %q\n", r.agent)
		return 2
	}
	if guard, why := b.spawnRefusal(parent, p, r); guard != "" {
		if err := refuseStep(parent.ID, "spawn", r.agent, guard, why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		fmt.Fprintf(stderr, "c3po: spawn refused: %s\n", why)
		return 1
	}
	child, err := b.open(openSpec{Profile: p, Parent: parent, Extra: r.writable, Pane: parent.Pane})
	if err == nil {
		err = b.grantChildLeases(child, parent, r.leases)
	}
	if err == nil {
		err = b.listen(child)
	}
	if err == nil {
		err = recordStep(parent.ID, "spawn", "executed", child.ID,
			[]Check{{Name: "spawn_limit", Result: "allowed"}, {Name: "spawn_scope", Result: "allowed"}})
	}
	if err != nil {
		fmt.Fprintf(stderr, "c3po: spawn: %s\n", err)
		return 1
	}
	if p.Name == "grok" {
		if err := trustGrokFolder(b.Host.Home, child.Worktree); err != nil {
			fmt.Fprintf(stderr, "c3po: folder trust: %s\n", err)
			if _, cerr := b.close(child); cerr != nil {
				fmt.Fprintf(stderr, "c3po: close %s: %s\n", child.ID, cerr)
			}
			return 1
		}
	}
	fmt.Fprintf(stderr, "c3po: child session %s in %s\n", child.ID, child.Worktree)
	code := b.runAgent(child, child.Worktree, r.args, nil, stdout, stderr)
	closed, err := b.close(child)
	if err != nil {
		fmt.Fprintf(stderr, "c3po: close %s: %s\n", child.ID, err)
	}
	report(stderr, child, closed)
	return code
}

// spawnRefusal names the guard that refuses the child and why, or "" when
// the child may start. The limits are checked first, then that nothing the
// parent grants, its writable paths and leases, is wider than its own. The
// child's agent state is not a grant: it is the child's, as for any Session
// of that agent, so the parent's set is not asked about it. A grant may not
// reach another agent's state, which stays hidden from the child.
func (b *Broker) spawnRefusal(parent *Session, p Profile, r spawnRequest) (string, string) {
	if why := b.overLimit(parent); why != "" {
		return "spawn_limit", why
	}
	others := b.Config.othersState(p.Name, b.Host.Home)
	for _, path := range r.writable {
		if !insideAny(parent.writable(), path) {
			return "spawn_scope", fmt.Sprintf("%s is not writable by the parent session %s", path, parent.ID)
		}
		if overlaps(others, path) {
			return "spawn_scope", fmt.Sprintf("%s is another agent's state, hidden from a %s child", path, p.Name)
		}
	}
	for _, l := range r.leases {
		if _, err := parentLease(parent, l); err != nil {
			return "spawn_scope", err.Error()
		}
	}
	return "", ""
}

// overLimit says which spawn limit a new child or task of parent would
// pass, or "". Fan-out counts parent's children and the tasks it asked for
// that have not ended; the budget counts the child Sessions and delegated
// tasks of parent's Task that have not ended. Both are live: an ended
// Session or task frees its place.
func (b *Broker) overLimit(parent *Session) string {
	l := b.Config.Spawn
	if !l.set() {
		return "the spawn limits are not set: depth, fanout, and budget under [spawn] in " + ConfigPath(b.Host.Home)
	}
	if parent.Depth+1 > l.Depth {
		return fmt.Sprintf("a child or task of session %s would be at depth %d, past the limit %d", parent.ID, parent.Depth+1, l.Depth)
	}
	children, err := countWhere("harness_session", "parent_id = "+q(parent.ID)+" AND ended_at IS NULL")
	if err != nil {
		return err.Error()
	}
	tasks, err := countWhere("harness_task", "requested_by = "+q(parent.ID)+" AND ended_at IS NULL")
	if err != nil {
		return err.Error()
	}
	if children+tasks >= l.FanOut {
		return fmt.Sprintf("session %s already has %d live children and tasks, the fan-out limit", parent.ID, children+tasks)
	}
	inTask, err := countWhere("harness_session", "parent_id IS NOT NULL AND task_id = "+q(parent.TaskID)+" AND ended_at IS NULL")
	if err != nil {
		return err.Error()
	}
	delegated, err := countWhere("harness_task", "requested_by IN (SELECT id FROM harness_session WHERE task_id = "+q(parent.TaskID)+") AND ended_at IS NULL")
	if err != nil {
		return err.Error()
	}
	if inTask+delegated >= l.Budget {
		return fmt.Sprintf("task %s already has %d live child and delegated sessions, the budget", parent.TaskID, inTask+delegated)
	}
	return ""
}

func insideAny(roots []string, path string) bool {
	for _, root := range roots {
		if within(root, path) {
			return true
		}
	}
	return false
}
