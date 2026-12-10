package harness

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// The sweep removes defunct directories under the broker's root: an ended
// Session's sessions/<id>, an ended root run's root-runs/<id>, and an ended
// task's assignments/<message>.log, once each has gone unusedDays unused.
// Unused is the later of the recorded end and the path's modification time.
// It runs when a top-level Session starts, touches nothing outside the
// root, and is safe to run twice: a path already gone is skipped.

// unusedDays is how long an ended harness directory is kept.
const unusedDays = 30

const unusedSeconds = unusedDays * 24 * 60 * 60

// sweptSession is what the sweep needs of a harness_session row.
type sweptSession struct {
	ID       string `json:"id"`
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"`
	Scratch  string `json:"scratch_dir"`
	Build    string `json:"build_dir"`
	Ended    int64  `json:"ended_at"`
}

// sweep removes what is defunct and prints one line when it removed
// anything or failed. A failure never stops the launch.
func (b *Broker) sweep(stderr io.Writer) {
	n, err := b.sweepDefunct(now() - unusedSeconds)
	if n > 0 {
		fmt.Fprintf(stderr, "c3po: removed %d ended harness paths unused for %d days\n", n, unusedDays)
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: cleanup:", err)
	}
}

// sweepDefunct removes what was last used before cutoff and reports how
// many paths it removed.
func (b *Broker) sweepDefunct(cutoff int64) (int, error) {
	if !filepath.IsAbs(b.Root) {
		return 0, fmt.Errorf("harness root %q is not absolute", b.Root)
	}
	removed := 0
	for _, sweep := range []func(int64) (int, error){b.sweepSessions, b.sweepRootRuns, b.sweepAssignments} {
		n, err := sweep(cutoff)
		removed += n
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// sweepSessions removes the scratch and build directories of each ended
// Session unused since before cutoff, then its worktree with git worktree
// remove, never forced, and its sessions/<id> only when that succeeded.
// A path that holds or sits in an open or recently used Session's
// worktree, scratch, or build is kept.
func (b *Broker) sweepSessions(cutoff int64) (int, error) {
	var rows []sweptSession
	if err := sqlxdb.Query("SELECT id, repo, worktree, scratch_dir, build_dir, COALESCE(ended_at, 0) AS ended_at FROM harness_session", &rows); err != nil {
		return 0, err
	}
	var live []string
	byDir := map[string]sweptSession{}
	for _, r := range rows {
		if r.Ended == 0 || r.Ended >= cutoff {
			live = append(live, r.Worktree, r.Scratch, r.Build)
		}
		byDir[filepath.Dir(r.Worktree)] = r
	}
	entries, err := readDir(filepath.Join(b.Root, "sessions"))
	removed := 0
	for _, e := range entries {
		dir := filepath.Join(b.Root, "sessions", e.Name())
		r, ok := byDir[dir]
		if !ok || !e.IsDir() || overlaps(live, dir) || lastUsed(dir, r.Ended) >= cutoff {
			continue
		}
		removed += b.retireSession(dir, r, live)
	}
	return removed, err
}

// retireSession removes an ended Session's directories and reports how
// many paths went.
func (b *Broker) retireSession(dir string, r sweptSession, live []string) int {
	removed := 0
	for _, path := range []string{r.Scratch, r.Build} {
		if within(b.Root, path) && !overlaps(live, path) && removeAll(path) {
			removed++
		}
	}
	if _, err := os.Lstat(r.Worktree); err != nil {
		return removed
	}
	if _, err := git(r.Repo, "worktree", "remove", r.Worktree); err != nil {
		return removed
	}
	if removeAll(dir) {
		removed++
	}
	return removed
}

// sweepRootRuns removes root-runs/<id> of each ended root run unused since
// before cutoff.
func (b *Broker) sweepRootRuns(cutoff int64) (int, error) {
	return b.sweepEnded(filepath.Join(b.Root, "root-runs"), "",
		"SELECT id, COALESCE(ended_at, 0) AS ended_at FROM harness_root_run", cutoff)
}

// sweepAssignments removes assignments/<message>.log of each task whose
// child Session ended and that went unused since before cutoff.
func (b *Broker) sweepAssignments(cutoff int64) (int, error) {
	return b.sweepEnded(filepath.Join(b.Root, "assignments"), ".log",
		"SELECT a.message_id AS id, COALESCE(s.ended_at, 0) AS ended_at FROM harness_assignment a "+
			"JOIN harness_session s ON s.id = a.child_session_id", cutoff)
}

// sweepEnded removes each <id><suffix> in dir whose id the query, of id
// and ended_at, says ended and that was last used before cutoff. A
// directory for no suffix, a regular file for a suffix.
func (b *Broker) sweepEnded(dir, suffix, query string, cutoff int64) (int, error) {
	var rows []struct {
		ID    int   `json:"id"`
		Ended int64 `json:"ended_at"`
	}
	if err := sqlxdb.Query(query, &rows); err != nil {
		return 0, err
	}
	ended := map[string]int64{}
	for _, r := range rows {
		if r.Ended != 0 {
			ended[strconv.Itoa(r.ID)+suffix] = r.Ended
		}
	}
	entries, err := readDir(dir)
	removed := 0
	for _, e := range entries {
		end, ok := ended[e.Name()]
		if !ok || e.IsDir() != (suffix == "") || !(e.IsDir() || e.Type().IsRegular()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if lastUsed(path, end) < cutoff && removeAll(path) {
			removed++
		}
	}
	return removed, err
}

// readDir lists dir; a missing dir is empty.
func readDir(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return entries, err
}

// lastUsed is the later of ended and path's modification time.
func lastUsed(path string, ended int64) int64 {
	info, err := os.Lstat(path)
	if err != nil {
		return ended
	}
	return max(ended, info.ModTime().Unix())
}

// removeAll removes path and reports whether it was there.
func removeAll(path string) bool {
	if _, err := os.Lstat(path); err != nil {
		return false
	}
	return os.RemoveAll(path) == nil
}
