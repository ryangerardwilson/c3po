package harness

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// Launcher starts one agent: c3po claude, c3po codex, or c3po grok.
type Launcher struct {
	Broker *Broker
	// Dir is where the operator ran the command.
	Dir    string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// prepare runs with the directory the agent will start in, once its
	// Session exists and before the agent starts: a fork copies the source
	// conversation where the agent looks for it.
	prepare func(dir string) error
}

// allowKernelGaps is the operator's flag to start agents on a kernel whose
// Landlock cannot enforce the whole policy. It is a launcher argument and a
// c3po __confine argument, never an environment variable, so an agent
// cannot set it for the launch that confines it.
const allowKernelGaps = "--allow-kernel-gaps"

// refuseForGaps reports whether a launch is refused: this kernel's Landlock
// has gaps and the operator did not pass --allow-kernel-gaps. No gaps never
// refuses.
func refuseForGaps(gaps []string, allow bool) bool {
	return len(gaps) > 0 && !allow
}

// stripAllowKernelGaps is args without --allow-kernel-gaps, and whether it
// was there. The agent never sees it.
func stripAllowKernelGaps(args []string) ([]string, bool) {
	out := make([]string, 0, len(args))
	allow := false
	for _, a := range args {
		if a == allowKernelGaps {
			allow = true
			continue
		}
		out = append(out, a)
	}
	return out, allow
}

// Launch starts agent with args unchanged but for --allow-kernel-gaps.
// Inside a Session it asks the broker for a child instead. Outside, it
// refuses a kernel with Landlock gaps unless the operator passed
// --allow-kernel-gaps, then opens a Session, sweeps defunct harness
// directories, starts the broker on its
// socket, runs the agent confined in the Session's worktree with its
// credentials, and on exit reconciles and closes the Session. The exit
// status is the agent's.
func (l Launcher) Launch(agent string, args []string) int {
	args, allow := stripAllowKernelGaps(args)
	if sock := brokerwire.Socket(); sock != "" && os.Getenv(brokerwire.SessionEnv) != "" {
		if agentRead(agent, args) {
			return agentReadCall(sock, agent, l.Dir, args, l.Stdout, l.Stderr)
		}
		if agent == "grok" {
			if _, resume, _ := grokResumeFlag(args); resume {
				return l.execAgent(agent, args)
			}
		}
		req := brokerwire.Request{Op: "spawn", Args: append([]string{agent, "--"}, args...), Dir: l.Dir}
		code, err := brokerwire.Call(sock, req, l.Stdout, l.Stderr)
		if err != nil {
			fmt.Fprintln(l.Stderr, "c3po:", err)
		}
		return code
	}
	if gaps := landlock.Gaps(); refuseForGaps(gaps, allow) {
		for _, gap := range gaps {
			fmt.Fprintln(l.Stderr, "c3po: sandbox:", gap)
		}
		fmt.Fprintf(l.Stderr, "c3po: this kernel cannot enforce the sandbox policy; not starting %s. Pass %s to start it anyway\n", agent, allowKernelGaps)
		return 1
	}
	b := l.Broker
	b.AllowKernelGaps = allow
	p, ok := b.Config.Profile(agent, b.Host.Home)
	if !ok {
		fmt.Fprintf(l.Stderr, "c3po: unknown agent %q\n", agent)
		return 2
	}
	repo, err := repoRoot(l.Dir)
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po:", err)
		return 1
	}
	adopt := ""
	if p.Name == "grok" && !slices.Contains(args, forkSessionFlag) {
		dir, resume, err := grokResumeWorktree(b.Host.Home, b.Root, repo, args)
		if err != nil {
			fmt.Fprintln(l.Stderr, "c3po:", err)
			return 1
		}
		if resume {
			adopt = dir
		}
	}
	peer, why, err := b.launchPeer(os.Getenv("TMUX_PANE"), "", l.Stderr)
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po: peer:", err)
		return 1
	}
	s, err := b.open(openSpec{Profile: p, Repo: repo, Pane: os.Getenv("TMUX_PANE"), Peer: peer, Adopt: adopt})
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po: session:", err)
		return 1
	}
	fmt.Fprintln(l.Stderr, b.identity(s, why))
	b.sweep(l.Stderr)
	if p.Name == "grok" {
		if err := trustGrokFolder(b.Host.Home, s.Worktree); err != nil {
			fmt.Fprintln(l.Stderr, "c3po: folder trust:", err)
			closed, cerr := b.close(s)
			if cerr != nil {
				fmt.Fprintln(l.Stderr, "c3po: close:", cerr)
			}
			report(l.Stderr, s, closed)
			return 1
		}
	}
	if err := l.prepareIn(s.Worktree); err != nil {
		fmt.Fprintln(l.Stderr, "c3po: fork:", err)
		closed, cerr := b.close(s)
		if cerr != nil {
			fmt.Fprintln(l.Stderr, "c3po: close:", cerr)
		}
		report(l.Stderr, s, closed)
		return 1
	}
	code := l.serve(s, repo, args)
	closed, err := b.close(s)
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po: close:", err)
	}
	report(l.Stderr, s, closed)
	return code
}

func (l Launcher) serve(s *Session, repo string, args []string) int {
	if err := l.Broker.listen(s); err != nil {
		fmt.Fprintln(l.Stderr, "c3po: broker:", err)
		return 1
	}
	dir := s.Worktree
	if rel, err := filepath.Rel(repo, l.Dir); err == nil && !strings.HasPrefix(rel, "..") {
		dir = filepath.Join(s.Worktree, rel)
	}
	return l.Broker.runAgent(s, dir, args, l.Stdin, l.Stdout, l.Stderr)
}

// runAgent runs the Session's agent confined, in dir, and returns its exit
// status. The launcher outlives an interrupt so it can close the Session.
func (b *Broker) runAgent(s *Session, dir string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	bin, err := agentBinary(s.profile.Binary, os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	env, err := b.sessionEnv(s)
	if err != nil {
		fmt.Fprintln(stderr, "c3po: credentials:", err)
		return 1
	}
	argv := append(append([]string{bin}, withPrompt(s.profile.PromptArgs, agentPrompt)...), confinedArgs(s.profile.Name, args)...)
	cmd, err := b.confined(s, dir, env, argv)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	return runForeground(cmd, stderr)
}

// headlessTools are what a headless Claude may run with nobody to approve
// a prompt: Bash, so c3po ast, c3po harness, and aws reach the broker, and
// the read tools. The sandbox and the broker decide what each may do.
var headlessTools = []string{"Bash", "Read", "Glob", "Grep"}

// confinedArgs is args for agent as the broker starts it confined. A Claude
// start never runs in bypassPermissions: Claude refuses it as uid 0, and
// the harness is the gate. Before any "--", --dangerously-skip-permissions
// and --permission-mode bypassPermissions in either spelling are removed.
// When no other --permission-mode is left, one is added, so a defaultMode
// of bypassPermissions in the operator's settings does not apply: default
// for an interactive start, so the person at the keyboard gets Claude's
// prompts, and dontAsk when args include -p or --print, so a tool that is
// not allowed fails closed. A headless start also gets each of
// headlessTools the arguments do not already allow, as one
// --allowedTools=<tools>; the = form ends the list there, so it never takes
// the prompt. Every other argument stays, and Codex and Grok get args
// unchanged.
func confinedArgs(agent string, args []string) []string {
	if agent != "claude" {
		return args
	}
	end := slices.Index(args, "--")
	if end < 0 {
		end = len(args)
	}
	opts := args[:end]
	out, moded, allowed := withoutBypass(opts)
	mode := "default"
	if slices.Contains(opts, "-p") || slices.Contains(opts, "--print") {
		mode = "dontAsk"
		var missing []string
		for _, tool := range headlessTools {
			if !allowed[tool] {
				missing = append(missing, tool)
			}
		}
		if len(missing) > 0 {
			out = append(out, "--allowedTools="+strings.Join(missing, ","))
		}
	}
	if !moded {
		out = append(out, "--permission-mode", mode)
	}
	return append(out, args[end:]...)
}

// withoutBypass is opts without --dangerously-skip-permissions and
// --permission-mode bypassPermissions, whether another permission mode is
// left, and the tools --allowedTools or --allowed-tools allow whole. A
// --permission-mode with no value names no mode and is dropped.
func withoutBypass(opts []string) ([]string, bool, map[string]bool) {
	out := make([]string, 0, len(opts)+3)
	allowed := map[string]bool{}
	moded, listing := false, false
	for i := 0; i < len(opts); i++ {
		a := opts[i]
		if listing && !isFlag(a) {
			allowTools(allowed, a)
			out = append(out, a)
			continue
		}
		listing = false
		name, value, inline := strings.Cut(a, "=")
		switch {
		case a == "--dangerously-skip-permissions" || a == "--permission-mode=bypassPermissions":
			continue
		case a == "--permission-mode":
			if i+1 < len(opts) && opts[i+1] != "bypassPermissions" {
				out = append(out, a, opts[i+1])
				moded = true
			}
			i++
			continue
		case name == "--permission-mode":
			moded = true
		case name == "--allowedTools" || name == "--allowed-tools":
			if inline {
				allowTools(allowed, value)
			} else {
				listing = true
			}
		}
		out = append(out, a)
	}
	return out, moded, allowed
}

// isFlag is how Claude's option parser tells a flag from a value.
func isFlag(a string) bool {
	return len(a) > 1 && a[0] == '-'
}

// allowTools marks each tool a comma- or space-separated --allowedTools
// value names whole. Bash(git *) allows only that rule, not Bash.
func allowTools(allowed map[string]bool, value string) {
	for _, tool := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' }) {
		allowed[tool] = true
	}
}

// runForeground runs cmd and returns its exit status. An interrupt goes to
// cmd through the terminal, and the caller outlives it so it can close the
// Session; a terminate or hangup is passed on.
func runForeground(cmd *exec.Cmd, stderr io.Writer) int {
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			if sig != os.Interrupt {
				_ = cmd.Process.Signal(sig)
			}
		case err := <-done:
			return exitCode(err)
		}
	}
}

// shimMarker is in every shim c3po writes. The launcher never resolves an
// agent to a shim, or it would start itself.
const shimMarker = "# c3po shim"

// agentBinary is the agent's program: an absolute path as given, or the
// first match on path that is not a c3po shim, an account wrapper, a mise
// shim, a mise wrapper, or in Omarchy's account dispatcher directory.
func agentBinary(name, path string) (string, error) {
	if filepath.IsAbs(name) {
		return name, nil
	}
	for _, dir := range filepath.SplitList(path) {
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 || isDispatcher(candidate) || isShim(candidate) || isAccountWrapper(candidate) || isMise(candidate) {
			continue
		}
		return candidate, nil
	}
	return "", errors.New(name + " is not on PATH outside the c3po shims")
}

// isMise reports whether path is a mise shim or a wrapper that starts
// mise. mise writes ~/.config/mise, which a Session cannot write.
func isMise(path string) bool {
	if strings.Contains(filepath.ToSlash(path), "/mise/shims/") {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && filepath.Base(resolved) == "mise" {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	text := string(head[:n])
	return strings.Contains(text, "mise use") || strings.Contains(text, "mise x") || strings.Contains(text, "exec mise")
}

func isShim(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 256)
	n, _ := io.ReadFull(f, head)
	return bytes.Contains(head[:n], []byte(shimMarker))
}

// isAccountWrapper reports whether path is an Omarchy account dispatcher.
// It looks the name up on PATH again, so resolving the agent to it
// re-enters the session shim and nests a session on every start.
func isAccountWrapper(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	return bytes.Contains(head[:n], []byte("omarchy-agent-account-exec"))
}

// execAgent runs the real agent in this process's session. A Grok resume
// from inside a session is Grok restarting itself, not a child session.
func (l Launcher) execAgent(agent string, args []string) int {
	home := ""
	var cfg Config
	if l.Broker != nil {
		home = l.Broker.Host.Home
		cfg = l.Broker.Config
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	p, ok := cfg.Profile(agent, home)
	if !ok {
		fmt.Fprintf(l.Stderr, "c3po: unknown agent %q\n", agent)
		return 2
	}
	bin, err := agentBinary(p.Binary, os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(l.Stderr, "c3po:", err)
		return 127
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.Stdin, l.Stdout, l.Stderr
	return exitCode(cmd.Run())
}

// LauncherHelp is the help for c3po claude, codex, and grok.
const LauncherHelp = `c3po claude|codex|grok [args...]
start an agent inside the harness

  This is what the bare names claude, codex, and grok run: the account
  dispatchers c3po harness dispatchers writes select the Omarchy account
  and run it, and it selects the account itself (omarchy-agent-account-home)
  when CLAUDE_CONFIG_DIR, CODEX_HOME, or GROK_HOME is unset, before it looks
  for the agent's program. It asks tesseract, which reads tmux, which
  session this pane is in. In the root session the agent is the
  operator's own: c3po stamps the pane's root peer when it has none, opens
  a Session for it (a child of the root Session already running in that
  pane, if one is), keeps its broker listening for whoami, inbox, read,
  watch, links, tasks, send, and reply, and runs the agent unconfined, in
  this directory, with the operator's environment, and the harness
  guarantees nothing about what it does. It files no jfdi and waits for no
  release. Anywhere else the agent is confined: in a tmux session that is
  not managed, tesseract manage session makes it managed first, and a name
  it refuses stops the launch; outside tmux, from a terminal or a pipe,
  the agent runs confined in this process, in a Session with no peer, and
  no tmux session is made, so it ends when its terminal closes.

  The arguments go to the agent unchanged, but for a confined Claude, which
  never runs in bypassPermissions: it is uid 0, and the harness is the gate.
  The launcher drops --dangerously-skip-permissions and --permission-mode
  bypassPermissions, and when no other --permission-mode is left it adds
  --permission-mode default, so a bare claude starts in default mode
  whatever defaultMode the operator's settings give. When the arguments
  include -p or --print it adds --permission-mode dontAsk instead, so a
  tool that is not allowed fails closed, and allows Bash, Read, Glob, and
  Grep with --allowedTools, so c3po ast, c3po harness, and aws run with
  nobody to approve them. Each confined launch opens a Session with
  its own git worktree, scratch directory, and build directory, and starts
  the broker, the only writer of that worktree. The agent runs under
  Landlock: the worktree is read-only, secrets and escape sockets are
  hidden, and c3po ast patch, create, append, delete, move, and apply go
  through the broker. tesseract list desktop runs in the broker, and so
  does apply theme, with the worktree's theme/; set, register, unregister,
  and apply, snapshot, and restore desktop are staged for the operator's c3po harness tesseract apply --session <id>
  --expect-hash <sha256>, the hash the stage printed. gh run list, run
  view, and pr list, view, checks, diff, and status run in the broker with
  the operator's keyring, run list also on a [[task]] repo with -R, and so does pr create from the Session's own
  branch; other gh is refused. c3po harness launcher stages the worktree's
  .config/hypr/launch-chromium-devtools.sh for the operator's c3po harness
  launcher apply --session <id> --expect-hash <sha256>. Before Grok starts,
  the launcher records that worktree in ~/.grok/trusted_folders.toml.
  c3po grok --resume, -r, --continue, and -c reopen that Grok session's worktree.
  Credentials come from
  nebula crypt load <vault> ([agents.<name>] vault in the harness config).
  Inside, c3po pass and nebula crypt reads go to the broker, which runs
  nebula crypt outside the sandbox; the service account token stays hidden,
  and create, edit, delete, and template are refused.
  On exit the broker reports each file changed outside it as a bypass.
  The launcher prints the Session's identity line, the one c3po harness
  whoami prints, and gives the agent the harness prompt: its own messaging
  tool reaches only its subagents, peers are reached with c3po harness
  send, root cannot be messaged, and jfdi and intervene are how it asks
  the operator ([agents.<name>] prompt_args in the harness config).
  Inside a Session, the same command asks the broker for a child Session,
  whichever agent the Session runs. --help, -h, help, --version, and
  version alone, and grok export, open none: the broker runs the agent's
  program with only the Session's scratch writable and returns its output,
  and grok export writes only into the scratch. c3po grok --resume with
  --fork-session opens a new worktree.
  When c3po harness gaps names anything this kernel's Landlock cannot
  enforce, the launch is refused unless the operator passes
  --allow-kernel-gaps, which the agent never sees.
`
