package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The home directory is searchable in a Session though it cannot be
// listed: a 0700 home the operator owns, with Hidden paths in it, lets a
// process whose cwd is beneath it call getcwd, as bun does. A Hidden path
// is still EACCES, the home itself cannot be listed, and the worktree and
// scratch are readable.
func TestTheHomeIsSearchableAndHiddenPathsStayHidden(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	s := w.session()
	deep := filepath.Join(w.home, "work", "clone")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(w.home, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.Scratch, "note.txt"), "scratch\n")
	want, _ := filepath.EvalSymlinks(deep)
	if out, code := w.inside(s, deep, "/bin/pwd", "-P"); code != 0 || strings.TrimSpace(out) != want {
		t.Fatalf("getcwd under a 0700 home: %d %q", code, out)
	}
	if out, code := w.inside(s, deep, "sh", "-c", "cd "+w.home+" && cd work/clone && /bin/pwd"); code != 0 || strings.TrimSpace(out) != deep {
		t.Fatalf("the 0700 home is not searchable: %d %q", code, out)
	}
	for _, path := range []string{filepath.Join(w.home, ".ssh", "id_ed25519"), w.token} {
		if out, code := w.inside(s, deep, "cat", path); code == 0 || !strings.Contains(out, "Permission denied") {
			t.Fatalf("%s is readable or not EACCES: %d %q", path, code, out)
		}
	}
	if out, code := w.inside(s, deep, "ls", w.home); code == 0 {
		t.Fatalf("a home holding Hidden paths was listed: %q", out)
	}
	for _, argv := range [][]string{{"cat", filepath.Join(s.Worktree, "a.txt")}, {"cat", filepath.Join(s.Scratch, "note.txt")}, {"ls", s.Worktree}, {"ls", s.Scratch}} {
		if out, code := w.inside(s, deep, argv...); code != 0 {
			t.Fatalf("%v: %d %q", argv, code, out)
		}
	}
}

// A Grok Session reads ~/.grok's logs, which are its own state, while its
// locked files stay read-only.
func TestAGrokSessionReadsItsLogs(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	writeFile(t, filepath.Join(w.home, ".grok", "logs", "grok.log"), "log line\n")
	writeFile(t, filepath.Join(w.home, ".grok", "config.toml"), "model = \"x\"\n")
	s := w.sessionOf("grok")
	if out, code := w.inside(s, s.Worktree, "cat", filepath.Join(w.home, ".grok", "logs", "grok.log")); code != 0 || out != "log line\n" {
		t.Fatalf("grok logs: %d %q", code, out)
	}
	if out, code := w.inside(s, s.Worktree, "ls", filepath.Join(w.home, ".grok", "logs")); code != 0 || !strings.Contains(out, "grok.log") {
		t.Fatalf("grok logs dir: %d %q", code, out)
	}
	if out, code := w.inside(s, s.Worktree, "sh", "-c", "echo y >> "+filepath.Join(w.home, ".grok", "config.toml")); code == 0 {
		t.Fatalf("a locked file was written: %q", out)
	}
}

// The agent environment names the Session's directories and moves mise's
// state and bun's cache into the build directory, leaving HOME and
// XDG_STATE_HOME the operator's.
func TestTheAgentEnvironmentNamesItsDirectories(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	env := s.agentEnv(append(w.broker.Env, "XDG_STATE_HOME=/state", "C3PO_SCRATCH=/stale"), nil, nil)
	for name, want := range map[string]string{
		"C3PO_SCRATCH": s.Scratch, "C3PO_WORKTREE": s.Worktree, "HOME": w.home, "XDG_STATE_HOME": "/state",
		"MISE_STATE_DIR":        filepath.Join(s.Build, "mise-state"),
		"BUN_INSTALL_CACHE_DIR": filepath.Join(s.Build, "bun-cache"),
	} {
		if got := envValue(env, name); got != want || !filepath.IsAbs(got) {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "C3PO_SCRATCH=") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("C3PO_SCRATCH set %d times", n)
	}
}
