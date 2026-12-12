package harness

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// Start is what c3po claude, codex, and grok run, and so what the bare
// names run through the account dispatchers. It selects the agent's
// account when its variable is unset, then asks tesseract, which reads
// tmux, where this pane is. In the root session it runs the agent
// unconfined and recorded. Inside a Session it asks the broker for a
// child. In a session that is not managed it has tesseract manage it
// first. Then the agent starts confined, as Launch starts it. Outside tmux,
// a terminal or a pipe, it starts confined in this process with no peer
// and makes no tmux session, so the agent ends with its terminal.
func (l Launcher) Start(agent string, args []string) int {
	b := l.Broker
	b.Env = withAccount(agent, b.Env)
	pane := tmuxPane()
	place, where := Place{}, errors.New("it is not in tmux")
	if pane != "" {
		place, where = b.desk().PaneSession(pane)
	}
	if where == nil && place.Session == rootSessionName {
		if !descends(place.PID) {
			fmt.Fprintf(l.Stderr, "c3po: tmux says pane %s is in the root session, but this process does not run in that pane; not starting %s\n", pane, agent)
			return 1
		}
		return l.launchRoot(agent, args, pane)
	}
	if brokerwire.Socket() != "" && os.Getenv(brokerwire.SessionEnv) != "" {
		return l.Launch(agent, args)
	}
	switch {
	case pane == "":
		// Outside tmux this process runs the agent, with no peer.
	case where != nil:
		fmt.Fprintf(l.Stderr, "c3po: pane %s: %s; %s starts confined without knowing its managed session\n", pane, where, agent)
	case place.Kind == "":
		if err := b.desk().Manage(place.Session); err != nil {
			fmt.Fprintf(l.Stderr, "c3po: tmux session %s cannot be a managed session, so %s does not start in it: %s\n", place.Session, agent, err)
			return 1
		}
		fmt.Fprintf(l.Stderr, "c3po: tmux session %s is now a managed session\n", place.Session)
	}
	return l.Launch(agent, args)
}

// tmuxPane is this process's tmux pane, or "" outside tmux. tmux sets both
// variables; which session the pane is in is asked of tmux, never read
// from the environment.
func tmuxPane() string {
	if os.Getenv("TMUX") == "" {
		return ""
	}
	return os.Getenv("TMUX_PANE")
}

// descends reports whether this process is pid or runs under it.
func descends(pid int) bool {
	for p, hops := os.Getpid(), 0; p > 1 && hops < 4096; hops++ {
		if p == pid {
			return true
		}
		next, err := parentPID(p)
		if err != nil {
			return false
		}
		p = next
	}
	return false
}

// parentPID reads a process's parent from /proc/<pid>/stat.
func parentPID(pid int) (int, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, err
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0, fmt.Errorf("/proc/%d/stat: no command", pid)
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 2 {
		return 0, fmt.Errorf("/proc/%d/stat: no parent", pid)
	}
	return strconv.Atoi(f[1])
}
