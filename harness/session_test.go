package harness

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// Task 2.1: two Sessions on one repo get their own worktree, scratch, and
// build directories, and an edit in one does not appear in the other.
func TestTwoSessionsDoNotShareATree(t *testing.T) {
	w := newWorld(t)
	a, b := w.session(), w.session()
	if a.Worktree == b.Worktree || a.Scratch == b.Scratch || a.Build == b.Build {
		t.Fatalf("shared directories:\n%+v\n%+v", a, b)
	}
	file := filepath.Join(a.Worktree, "a.txt")
	var out, errb bytes.Buffer
	req := brokerwire.Request{Op: "patch", Dir: a.Worktree, Args: []string{"patch", "a.txt", "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE"}}
	if code := w.broker.write(a, req, &out, &errb); code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	if readFile(t, filepath.Join(b.Worktree, "a.txt")) != "one\n" || readFile(t, filepath.Join(w.repo, "a.txt")) != "one\n" {
		t.Fatal("the edit reached another tree")
	}
	other := filepath.Join(b.Worktree, "a.txt")
	errb.Reset()
	req = brokerwire.Request{Op: "patch", Dir: a.Worktree, Args: []string{"patch", other, "--expect-hash", fileHash(other), "--old", "one", "--new", "X"}}
	if code := w.broker.write(a, req, &out, &errb); code != 1 || readFile(t, other) != "one\n" {
		t.Fatalf("a's broker wrote b's worktree: %d %s", code, errb.String())
	}
}

// Task 2.2: on close, a file the broker did not write is a bypass; files it
// wrote and files nobody touched are not.
func TestCloseReportsABypass(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	file := filepath.Join(s.Worktree, "a.txt")
	var out, errb bytes.Buffer
	req := brokerwire.Request{Op: "patch", Dir: s.Worktree, Args: []string{"patch", "a.txt", "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE"}}
	if code := w.broker.write(s, req, &out, &errb); code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	clean, err := w.broker.close(s)
	if err != nil || len(clean.Bypass) != 0 {
		t.Fatalf("clean close %+v %v", clean, err)
	}
	s2 := w.session()
	writeFile(t, filepath.Join(s2.Worktree, "b.txt"), "changed\n")
	writeFile(t, filepath.Join(s2.Worktree, "new.txt"), "new\n")
	closed, err := w.broker.close(s2)
	if err != nil || strings.Join(closed.Bypass, ",") != "b.txt,new.txt" {
		t.Fatalf("bypass %v %v", closed.Bypass, err)
	}
	var report bytes.Buffer
	reportClose(&report, s2, closed)
	if !strings.Contains(report.String(), "bypass: b.txt") {
		t.Fatalf("report %s", report.String())
	}
}

func reportClose(w *bytes.Buffer, s *Session, c Closed) { report(w, s, c) }

// Task 3.1: credentials come from crypt load on the broker side, only the
// profile's variables reach the agent, and the token never does. Nothing
// holding a credential is written to disk.
func TestCredentialsComeFromCryptLoad(t *testing.T) {
	w := newWorld(t)
	log := filepath.Join(t.TempDir(), "crypt.log")
	crypt := filepath.Join(t.TempDir(), "nebula")
	script := "#!/bin/sh\necho \"$@\" > " + log + "\n[ -t 1 ] && exit 9\n" +
		"echo \"export ANTHROPIC_API_KEY='sk-ant-a'\\\\''b'\"\n" +
		"echo \"export OP_SERVICE_ACCOUNT_TOKEN='ops_from_vault'\"\n" +
		"echo \"export OPENAI_API_KEY='sk-openai'\"\n"
	if err := os.WriteFile(crypt, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Crypt = crypt
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", Vault: "agents"}}
	w.broker.Env = append(w.broker.Env, "OPENAI_API_KEY=from-shell", "ANTHROPIC_API_KEY=from-shell")
	s := w.session()
	env, err := w.broker.sessionEnv(s)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "ANTHROPIC_API_KEY=sk-ant-a'b") || strings.Count(joined, "ANTHROPIC_API_KEY=") != 1 {
		t.Fatalf("claude's key missing or doubled:\n%s", joined)
	}
	for _, leak := range []string{"OPENAI_API_KEY", "OP_SERVICE_ACCOUNT_TOKEN", "ops_", "from-shell"} {
		if strings.Contains(joined, leak) {
			t.Fatalf("%s reached the agent:\n%s", leak, joined)
		}
	}
	if got := strings.TrimSpace(readFile(t, log)); got != "crypt load agents" {
		t.Fatalf("crypt ran as %q", got)
	}
	for _, root := range []string{w.broker.Root, w.home} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.Contains(readFileQuiet(path), "sk-ant-a") {
				t.Fatalf("a credential was written to %s", path)
			}
			return nil
		})
	}
}

func readFileQuiet(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func TestParseExports(t *testing.T) {
	got := parseExports("export A='x'\nexport B='it'\\''s'\nexport bad-name='y'\nnoise\nexport C=plain\n")
	if got["A"] != "x" || got["B"] != "it's" || got["C"] != "plain" || len(got) != 3 {
		t.Fatalf("%v", got)
	}
}

// Task 3.2: the shims turn the bare names, and the commands tesseract
// restore emits, into c3po <agent> with the arguments unchanged. The
// launcher never resolves an agent to a shim.
func TestShimsRouteBareNamesToTheLauncher(t *testing.T) {
	dir := t.TempDir()
	c3po := filepath.Join(t.TempDir(), "c3po")
	if err := os.WriteFile(c3po, []byte("#!/bin/sh\necho c3po \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteShims(dir, c3po); err != nil {
		t.Fatal(err)
	}
	for cmd, want := range map[string]string{
		"codex resume T":               "c3po codex resume T",
		"codex --profile glm resume T": "c3po codex --profile glm resume T",
		"grok --resume G":              "c3po grok --resume G",
		"claude -p 'two words'":        "c3po claude -p two words",
	} {
		c := exec.Command("/bin/sh", "-c", cmd)
		c.Env = append(os.Environ(), "PATH="+dir+":/usr/bin:/bin")
		out, err := c.Output()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Fatalf("%s gave %q %v", cmd, out, err)
		}
	}
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin, err := agentBinary("claude", dir+":"+real)
	if err != nil || bin != filepath.Join(real, "claude") {
		t.Fatalf("resolved %s %v", bin, err)
	}
	if _, err := agentBinary("claude", dir); err == nil {
		t.Fatal("resolved the agent to its own shim")
	}
	wrap := t.TempDir()
	if err := os.WriteFile(filepath.Join(wrap, "claude"), []byte("#!/bin/bash\nexec omarchy-agent-account-exec claude \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin, err = agentBinary("claude", wrap+":"+real)
	if err != nil || bin != filepath.Join(real, "claude") {
		t.Fatalf("resolved the account wrapper %s %v", bin, err)
	}
}

// Task 4.1: each agent has a binary, state, locked settings, credential
// variables, model endpoints, and a resume command; the config overrides
// them.
func TestAgentProfiles(t *testing.T) {
	for name, p := range Profiles() {
		if p.Binary == "" || len(p.State) == 0 || len(p.Locked) == 0 || len(p.Credentials) == 0 || len(p.Endpoints) == 0 || p.Resume == "" {
			t.Fatalf("%s profile incomplete: %+v", name, p)
		}
	}
	for name, want := range map[string][]string{
		"claude": {"~/.claude/settings.json", "~/.claude/keybindings.json", "~/.claude/skills", "~/.claude/plugins", "~/.claude/CLAUDE.md", "~/.claude/rules"},
		"codex":  {"~/.codex/config.toml", "~/.codex/skills", "~/.codex/plugins", "~/.codex/AGENTS.md"},
		"grok":   {"~/.grok/config.toml", "~/.grok/pager.toml", "~/.grok/skills", "~/.grok/installed-plugins"},
	} {
		if got := Profiles()[name].Locked; strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("%s locked %q", name, got)
		}
	}
	if len(Profiles()["claude"].Hooks) == 0 {
		t.Fatal("claude names no native hook")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "crypt = \"/x/nebula\"\nchecks = [\"go test ./...\"]\n[spawn]\ndepth = 1\nfanout = 2\nbudget = 3\n[agents.codex]\nbinary = \"/opt/codex\"\nvault = \"codex-logins\"\n")
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := cfg.Profile("codex", "/home/u")
	if p.Binary != "/opt/codex" || p.Vault != "codex-logins" || p.State[0] != "/home/u/.codex" || p.Locked[0] != "/home/u/.codex/config.toml" {
		t.Fatalf("%+v", p)
	}
	if cfg.Spawn != (Limits{1, 2, 3}) || cfg.Crypt != "/x/nebula" || len(cfg.Checks) != 1 {
		t.Fatalf("%+v", cfg)
	}
	if empty, err := LoadConfig(filepath.Join(t.TempDir(), "none.toml")); err != nil || empty.Spawn.set() {
		t.Fatalf("a missing config %+v %v", empty, err)
	}
}

// The broker does not write the worktree's .git pointer or anything
// beneath it, and the pointer is unchanged; a normal edit still works.
func TestBrokerRefusesTheGitPointer(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	pointer := filepath.Join(s.Worktree, ".git")
	before := readFile(t, pointer)
	var out, errb bytes.Buffer
	for _, req := range []brokerwire.Request{
		{Op: "patch", Dir: s.Worktree, Args: []string{"patch", ".git", "--expect-hash", fileHash(pointer), "--old", "gitdir", "--new", "gitdir: /tmp/elsewhere\n#"}},
		{Op: "patch", Dir: s.Worktree, Args: []string{"patch", pointer, "--expect-hash", fileHash(pointer), "--old", "gitdir", "--new", "x"}},
		{Op: "create", Dir: s.Worktree, Args: []string{"create", ".git/hooks/pre-commit", "--expect-absent", "--stdin"}, Stdin: []byte("#!/bin/sh\n")},
	} {
		errb.Reset()
		if code := w.broker.write(s, req, &out, &errb); code == 0 || !strings.Contains(errb.String(), ".git pointer") {
			t.Fatalf("%v: %d %s", req.Args, code, errb.String())
		}
	}
	if got := readFile(t, pointer); got != before {
		t.Fatalf(".git changed: %q", got)
	}
	n, err := countWhere("harness_check", "session_id = "+q(s.ID)+" AND name = 'git_pointer' AND result = 'refused'")
	if err != nil || n != 3 {
		t.Fatalf("refusals %d %v", n, err)
	}
	file := filepath.Join(s.Worktree, "a.txt")
	req := brokerwire.Request{Op: "patch", Dir: s.Worktree, Args: []string{"patch", "a.txt", "--expect-hash", fileHash(file), "--old", "one", "--new", "ONE"}}
	if code := w.broker.write(s, req, &out, &errb); code != 0 || readFile(t, file) != "ONE\n" {
		t.Fatalf("a normal edit: %d %s", code, errb.String())
	}
}
