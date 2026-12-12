package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
)

// Task 1.1: c3po claude opens a Session, runs the agent confined in its
// worktree with its arguments unchanged, passes its exit status through,
// and closes the Session and its Task.
func TestLaunchRunsTheAgentConfined(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	sub := filepath.Join(w.repo, "sub")
	writeFile(t, filepath.Join(sub, "c.txt"), "c\n")
	if _, err := git(w.repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(w.repo, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "sub"); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: sub, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	code := l.Launch("claude", []string{"-c", "pwd; echo x > c.txt || echo denied; echo \"$C3PO_ACTOR\"; exit 3"})
	if code != 3 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.HasSuffix(lines[0], "/worktree/sub") || lines[1] != "denied" || lines[2] != "agent" {
		t.Fatalf("agent output %q (stderr %s)", lines, errb.String())
	}
	if readFile(t, filepath.Join(sub, "c.txt")) != "c\n" {
		t.Fatal("the repo changed")
	}
	if n, _ := countWhere("harness_session", "ended_at IS NULL"); n != 0 {
		t.Fatalf("%d sessions left open", n)
	}
	if n, _ := countWhere("harness_task", "status = 'ended'"); n != 1 {
		t.Fatal("the task did not end")
	}
	if strings.Contains(errb.String(), "bypass") {
		t.Fatalf("a bypass was reported: %s", errb.String())
	}
}

// Outside a git repository the launcher starts nothing.
func TestLaunchNeedsARepository(t *testing.T) {
	w := newWorld(t)
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: t.TempDir(), Stdout: &out, Stderr: &errb}
	if code := l.Launch("claude", []string{"-c", "echo ran"}); code != 1 || strings.Contains(out.String(), "ran") {
		t.Fatalf("exit %d %s", code, out.String())
	}
}

// A kernel with Landlock gaps refuses a launch unless the operator passed
// --allow-kernel-gaps; no gaps never refuses.
func TestKernelGapsRefuseALaunch(t *testing.T) {
	gap := []string{"this kernel's Landlock cannot refuse a connection to a pathname UNIX socket"}
	for _, c := range []struct {
		gaps   []string
		allow  bool
		refuse bool
	}{{gap, false, true}, {gap, true, false}, {nil, false, false}, {nil, true, false}} {
		if got := refuseForGaps(c.gaps, c.allow); got != c.refuse {
			t.Errorf("refuseForGaps(%q, %v) = %v", c.gaps, c.allow, got)
		}
	}
	args, allow := stripAllowKernelGaps([]string{"--resume", "--allow-kernel-gaps", "s1"})
	if !allow || !slices.Equal(args, []string{"--resume", "s1"}) {
		t.Fatalf("strip: %q %v", args, allow)
	}
	if args, allow := stripAllowKernelGaps([]string{"-c", "x"}); allow || !slices.Equal(args, []string{"-c", "x"}) {
		t.Fatalf("strip without the flag: %q %v", args, allow)
	}
}

// What c3po harness gaps prints for this kernel: an empty list does not
// refuse, so c3po grok with no flag starts as before; a non-empty list
// refuses without --allow-kernel-gaps.
func TestThisKernelsGapsDecideTheLaunch(t *testing.T) {
	gaps := landlock.Gaps()
	t.Logf("landlock abi %d, gaps %q", landlock.ABI(), gaps)
	if refuseForGaps(gaps, false) != (len(gaps) > 0) || refuseForGaps(gaps, true) {
		t.Fatalf("gaps %q", gaps)
	}
}

// With --allow-kernel-gaps the agent starts, on any kernel, and does not
// see the flag; the broker carries it to c3po __confine.
func TestTheLaunchHonoursAllowKernelGaps(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdout: &out, Stderr: &errb}
	code := l.Launch("claude", []string{"-c", "echo \"args=$*\"", "sh", "--allow-kernel-gaps"})
	if code != 0 || !strings.Contains(out.String(), "args=--permission-mode default\n") || strings.Contains(out.String(), "allow-kernel-gaps") || !w.broker.AllowKernelGaps {
		t.Fatalf("launch %d: %q %q", code, out.String(), errb.String())
	}
}

// A confined Claude start loses the permission bypass. With no mode of its
// own, an interactive start gets default and a headless one dontAsk, and a
// headless one gets Bash, Read, Glob, and Grep; what the requester already
// allowed and a mode it chose are kept, Edit and Write stay as given, and
// Codex and Grok keep their arguments.
func TestAConfinedClaudeLosesTheBypass(t *testing.T) {
	all := "--allowedTools=Bash,Read,Glob,Grep"
	dontAsk := []string{"--permission-mode", "dontAsk"}
	headless := func(args ...string) []string { return append(append(args, all), dontAsk...) }
	for _, c := range []struct {
		agent string
		args  []string
		want  []string
	}{
		{"claude", []string{"-p", "map it", "--dangerously-skip-permissions", "--permission-mode", "bypassPermissions"}, headless("-p", "map it")},
		{"claude", []string{"--print", "--permission-mode=bypassPermissions", "go"}, headless("--print", "go")},
		{"claude", []string{"-p", "--permission-mode", "acceptEdits", "go"}, []string{"-p", "--permission-mode", "acceptEdits", "go", all}},
		{"claude", []string{"-p", "--permission-mode=plan", "go"}, []string{"-p", "--permission-mode=plan", "go", all}},
		{"claude", []string{"-p", "--allowedTools", "Bash,Edit", "Write", "--model", "x"}, append([]string{"-p", "--allowedTools", "Bash,Edit", "Write", "--model", "x", "--allowedTools=Read,Glob,Grep"}, dontAsk...)},
		{"claude", []string{"-p", "--allowed-tools=Bash Read,Glob", "Grep"}, append([]string{"-p", "--allowed-tools=Bash Read,Glob", "Grep", "--allowedTools=Grep"}, dontAsk...)},
		{"claude", []string{"-p", "--allowedTools", "Bash,Read,Glob,Grep", "go"}, append([]string{"-p", "--allowedTools", "Bash,Read,Glob,Grep", "go"}, dontAsk...)},
		{"claude", []string{"-p", "--allowedTools", "Bash(git *)", "go"}, headless("-p", "--allowedTools", "Bash(git *)", "go")},
		{"claude", []string{"-p", "go", "--", "--dangerously-skip-permissions"}, append(headless("-p", "go"), "--", "--dangerously-skip-permissions")},
		{"claude", nil, []string{"--permission-mode", "default"}},
		{"claude", []string{"--dangerously-skip-permissions", "--model", "x"}, []string{"--model", "x", "--permission-mode", "default"}},
		{"claude", []string{"--permission-mode", "bypassPermissions", "fix it"}, []string{"fix it", "--permission-mode", "default"}},
		{"claude", []string{"--permission-mode", "acceptEdits"}, []string{"--permission-mode", "acceptEdits"}},
		{"claude", []string{"--permission-mode=default", "--resume"}, []string{"--permission-mode=default", "--resume"}},
		{"claude", []string{"--model", "x", "--permission-mode"}, []string{"--model", "x", "--permission-mode", "default"}},
		{"claude", []string{"--", "-p"}, []string{"--permission-mode", "default", "--", "-p"}},
		{"codex", []string{"exec", "-p", "--dangerously-skip-permissions"}, []string{"exec", "-p", "--dangerously-skip-permissions"}},
		{"codex", nil, nil},
		{"grok", []string{"-p", "go", "--permission-mode", "bypassPermissions"}, []string{"-p", "go", "--permission-mode", "bypassPermissions"}},
		{"grok", []string{"--dangerously-skip-permissions"}, []string{"--dangerously-skip-permissions"}},
	} {
		if got := confinedArgs(c.agent, c.args); !slices.Equal(got, c.want) {
			t.Errorf("confinedArgs(%s, %q) = %q, want %q", c.agent, c.args, got, c.want)
		}
	}
}

// fakeClaude is a claude that prints each argument in brackets, tries to
// read an SSH key and ~/.aws, and syncs an S3 prefix through the aws shim
// into its own scratch and into elsewhere. It exits 0 either way.
func fakeClaude(t *testing.T, elsewhere string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "claude")
	writeFile(t, script, `#!/bin/sh
printf '[%s]\n' "$@"
for f in "$HOME/.ssh/id_ed25519" "$HOME/.aws/config"; do
	if cat "$f" >/dev/null 2>&1; then echo "read $f"; else echo "hidden $f"; fi
done
aws s3 sync s3://b/export "${TMPDIR%/tmp}/export" --profile stand-in
aws s3 sync s3://b/export `+elsewhere+` --profile stand-in 2>&1
exit 0
`)
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

// A headless Claude task started with the permission bypass runs without
// it and with Bash, Read, Glob, and Grep allowed. It still cannot read an
// SSH key or ~/.aws, it copies an S3 prefix into its own scratch through
// the broker's aws, and the broker refuses to copy it into the requester's
// scratch.
func TestAHeadlessClaudeTaskRunsWithoutTheBypass(t *testing.T) {
	needLandlock(t)
	w, runs := awsWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 2, FanOut: 8, Budget: 16}
	requester := w.session()
	other, _ := w.taskRepo()
	w.broker.Config.Agents["claude"] = agentConfig{Binary: fakeClaude(t, requester.Scratch)}
	var out, errb bytes.Buffer
	code := w.broker.task(requester, taskReq("--repo", other, "claude", "--", "-p", "map the export",
		"--dangerously-skip-permissions", "--permission-mode", "bypassPermissions", "--allowedTools", "Edit"), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	got := out.String()
	for _, arg := range []string{"[--dangerously-skip-permissions]", "[bypassPermissions]"} {
		if strings.Contains(got, arg) {
			t.Fatalf("claude got %s: %s", arg, got)
		}
	}
	if !strings.Contains(got, "]\n[-p]\n[map the export]\n[--allowedTools]\n[Edit]\n[--allowedTools=Bash,Read,Glob,Grep]\n[--permission-mode]\n[dontAsk]\n") {
		t.Fatalf("claude argv: %s", got)
	}
	s := taskSessions(t, requester)[0]
	sync := "s3 sync s3://b/export " + filepath.Join(w.broker.Root, "sessions", s.ID, "scratch", "export") + " --profile stand-in"
	for _, want := range []string{"hidden " + filepath.Join(w.home, ".ssh", "id_ed25519"), "hidden " + filepath.Join(w.home, ".aws", "config"),
		"fake aws " + sync, "outside this Session's scratch, build, and worktree"} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %q in the task's output: %s", want, got)
		}
	}
	if strings.Contains(got, "\nread /") {
		t.Fatalf("the task read a hidden path: %s", got)
	}
	if ran := readFile(t, runs); ran != sync+"\n" {
		t.Fatalf("aws ran %q", ran)
	}
}

// A bare claude starts in default mode, not in the bypassPermissions the
// operator's settings name, and the bypass flags are dropped from an
// interactive start too. A mode the operator chose is kept with nothing
// added, interactive or headless.
func TestAnInteractiveClaudeStartsInDefaultMode(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	script := filepath.Join(t.TempDir(), "claude")
	writeFile(t, script, "#!/bin/sh\nprintf '[%s]\\n' \"$@\"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["claude"] = agentConfig{Binary: script}
	prompt := "[--append-system-prompt]\n[" + agentPrompt + "]\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "[--permission-mode]\n[default]\n"},
		{[]string{"--dangerously-skip-permissions", "--permission-mode", "bypassPermissions", "--model", "x"}, "[--model]\n[x]\n[--permission-mode]\n[default]\n"},
		{[]string{"--permission-mode", "acceptEdits"}, "[--permission-mode]\n[acceptEdits]\n"},
		{[]string{"-p", "go", "--permission-mode", "acceptEdits"}, "[-p]\n[go]\n[--permission-mode]\n[acceptEdits]\n[--allowedTools=Bash,Read,Glob,Grep]\n"},
	} {
		var out, errb bytes.Buffer
		l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
		if code := l.Launch("claude", c.args); code != 0 {
			t.Fatalf("launch %q: %s", c.args, errb.String())
		}
		if out.String() != prompt+c.want {
			t.Fatalf("agent argv for %q: %q, want %q", c.args, out.String(), prompt+c.want)
		}
	}
}

func TestPromptNamesTheConfinedClaudeRule(t *testing.T) {
	for _, fact := range []string{"Claude inside the harness does not run in `bypassPermissions`: the process is uid 0, and the harness is the gate",
		"A bare `claude` starts in `default` mode", "For a headless Claude task the harness allows Bash so `c3po ast`, `c3po harness`, and `aws` run", "the sandbox and the broker decide what those commands may do",
		"A task does not read another session's scratch", "`aws s3 sync` into its own scratch", "`aws configure list-profiles`"} {
		if !strings.Contains(agentPrompt, fact) {
			t.Errorf("the prompt does not say %q", fact)
		}
	}
}
