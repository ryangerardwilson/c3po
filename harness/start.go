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
// child. Outside tmux it makes a detached managed work session and runs
// the agent there. In a session that is not managed it has tesseract
// manage it first. Then the agent starts confined, as Launch starts it.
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
		return l.startSession(agent, args)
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

// startSession runs the agent outside tmux: tesseract makes a detached
// managed work session named from the repository and runs c3po <agent>
// there, which then starts it confined. When the operator typed it at a
// terminal, this process becomes that session's tmux client.
func (l Launcher) startSession(agent string, args []string) int {
	b := l.Broker
	repo, err := repoRoot(l.Dir)
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po:", err)
		return 1
	}
	env := []string{"PATH=" + envValue(b.Env, "PATH")}
	for _, name := range []string{accountVars[agent], accountPin(agent)} {
		if v, ok := lookupEnv(b.Env, name); ok {
			env = append(env, name+"="+v)
		}
	}
	argv := append([]string{b.Self, agent}, args...)
	name, err := b.desk().StartSession(repo, env, argv, l.Attach)
	if err != nil {
		fmt.Fprintf(l.Stderr, "c3po: %s is not in tmux, and no managed session could be made for it: %s\n", agent, err)
		return 1
	}
	fmt.Fprintf(l.Stderr, "c3po: %s runs in the detached managed session %s; tesseract attach session %s\n", agent, name, name)
	return 0
}

func lookupEnv(env []string, name string) (string, bool) {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == name {
			return v, true
		}
	}
	return "", false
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
