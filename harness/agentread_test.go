package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGrok is the grok on the broker's PATH. It prints its arguments,
// reads a transcript under ~/.grok for export and writes it to the output
// it is given, and says whether it could write ~/.grok.
const fakeGrok = `#!/bin/sh
echo "grok $*"
if [ "$1" = export ]; then
  if [ -n "$3" ]; then cat "$HOME/.grok/sessions/s1.md" > "$3"; else cat "$HOME/.grok/sessions/s1.md"; fi
fi
if touch "$HOME/.grok/written" 2>/dev/null; then echo state-written; else echo state-read-only; fi
`

// grokWorld is a world whose grok is fakeGrok, with one transcript in
// ~/.grok.
func grokWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	bin := filepath.Join(t.TempDir(), "grok")
	writeFile(t, bin, fakeGrok)
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: bin}
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 2}
	writeFile(t, filepath.Join(w.home, ".grok", "sessions", "s1.md"), "# transcript\n")
	return w
}

func sessionCount(t *testing.T) int {
	t.Helper()
	n, err := countWhere("harness_session", "1 = 1")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Inside a Claude Session, grok --help, grok version, and grok export go
// to the broker: they print what grok printed, open no Session, and cannot
// write ~/.grok. export reads ~/.grok and writes its output into the
// scratch, by an absolute path or one relative to the scratch.
func TestGrokHelpAndExportOpenNoSession(t *testing.T) {
	needLandlock(t)
	w := grokWorld(t)
	s := w.session()
	before := sessionCount(t)
	for _, args := range [][]string{{"--help"}, {"version"}, {"-h"}} {
		out, code := w.inside(s, s.Worktree, append([]string{"grok"}, args...)...)
		if code != 0 || !strings.Contains(out, "grok "+args[0]+"\n") || !strings.Contains(out, "state-read-only") {
			t.Fatalf("grok %v: %d %s", args, code, out)
		}
	}
	out, code := w.inside(s, s.Worktree, "grok", "export", "s1", filepath.Join(s.Scratch, "t.md"))
	if code != 0 || readFile(t, filepath.Join(s.Scratch, "t.md")) != "# transcript\n" || !strings.Contains(out, "state-read-only") {
		t.Fatalf("grok export: %d %s", code, out)
	}
	if out, code := w.inside(s, s.Scratch, "grok", "export", "s1", "rel.md"); code != 0 || readFile(t, filepath.Join(s.Scratch, "rel.md")) != "# transcript\n" {
		t.Fatalf("grok export relative: %d %s", code, out)
	}
	if out, code := w.inside(s, s.Worktree, "grok", "export", "s1"); code != 0 || !strings.Contains(out, "# transcript") {
		t.Fatalf("grok export to stdout: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(w.home, ".grok", "written")); err == nil {
		t.Fatal("a read-only agent command wrote ~/.grok")
	}
	if after := sessionCount(t); after != before {
		t.Fatalf("sessions %d -> %d", before, after)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed'"); err != nil || n != 6 {
		t.Fatalf("executed steps %d %v", n, err)
	}
}

// An export that would write outside the scratch, to the clipboard, or
// through another leader is refused, and grok does not run.
func TestGrokExportOutsideTheScratchIsRefused(t *testing.T) {
	needLandlock(t)
	w := grokWorld(t)
	s := w.session()
	for _, args := range [][]string{
		{"export", "s1", filepath.Join(s.Worktree, "t.md")},
		{"export", "s1", "../t.md"},
		{"export", "s1", "--clipboard"},
		{"export", "s1", "--debug-file", filepath.Join(w.home, "debug.log")},
		{"export", "s1", "--leader-socket", "/tmp/x.sock"},
		{"export", "s1", "--yes"},
	} {
		out, code := w.inside(s, s.Scratch, append([]string{"grok"}, args...)...)
		if code == 0 || strings.Contains(out, "grok export") && !strings.Contains(out, "does not run it") {
			t.Fatalf("grok %v: %d %s", args, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Worktree, "t.md")); err == nil {
		t.Fatal("export wrote the worktree")
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'refused'"); err != nil || n != 6 {
		t.Fatalf("refused steps %d %v", n, err)
	}
	assertRefused(t, s, "run", "agentread")
}

// The interoperability path: a Claude Session that runs grok with a
// prompt opens a confined Grok child, and a Grok Session that runs claude
// opens a confined Claude child, through the shims both times.
func TestAgentsStartEachOtherThroughTheShims(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Spawn = Limits{Depth: 1, FanOut: 2, Budget: 4}
	bin := filepath.Join(t.TempDir(), "grok")
	writeFile(t, bin, "#!/bin/sh\necho \"child=$C3PO_SESSION grok $*\"\n")
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Agents["grok"] = agentConfig{Binary: bin, PromptArgs: []string{"--rules", "{prompt}"}}
	for _, c := range []struct {
		parent, child string
		argv          []string
	}{
		{"claude", "grok", []string{"grok", "fix the build"}},
		{"grok", "claude", []string{"claude", "-c", "echo child=$C3PO_SESSION"}},
	} {
		parent := w.sessionOf(c.parent)
		out, code := w.inside(parent, parent.Worktree, c.argv...)
		var rows []struct {
			ID    string `json:"id"`
			Agent string `json:"agent"`
		}
		if err := sqlxQuery("SELECT id, agent FROM harness_session WHERE parent_id = "+q(parent.ID), &rows); err != nil || len(rows) != 1 || rows[0].Agent != c.child {
			t.Fatalf("%s spawning %s: children %+v %v: %s", c.parent, c.child, rows, err, out)
		}
		if code != 0 || !strings.Contains(out, "child="+rows[0].ID) {
			t.Fatalf("%s spawning %s: %d %s", c.parent, c.child, code, out)
		}
	}
}

// Only help, version, and grok export are reads.
func TestAgentReadShapes(t *testing.T) {
	for _, c := range []struct {
		agent string
		args  []string
		want  bool
	}{
		{"grok", []string{"--help"}, true}, {"grok", []string{"export", "id"}, true}, {"claude", []string{"--version"}, true},
		{"codex", []string{"help"}, true}, {"claude", []string{"export", "id"}, false}, {"grok", []string{"fix it"}, false},
		{"claude", []string{"--help", "x"}, false}, {"codex", nil, false}, {"grok", []string{"-p", "--help"}, false},
	} {
		if got := agentRead(c.agent, c.args); got != c.want {
			t.Fatalf("%s %v: %v", c.agent, c.args, got)
		}
	}
}
