package scout

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/version"
)

var portedScouts = []string{"clippy", "deport", "dirt", "gcal", "gmail", "idealake", "looptab", "mess", "notify", "pass", "slack", "tunnel"}

var retiredScouts = []string{"complexity", "hide", "visualize", "vibetree", "iha", "cx", "sluser", "gates", "gdrive", "harness", "claude", "codex", "grok", "fork"}

func TestScoutListsTools(t *testing.T) {
	out, code := call("c3po")
	names := []string{"\n  ast"}
	for _, name := range portedScouts {
		names = append(names, "\n  "+name+" ")
	}
	for _, name := range names {
		if code != 0 || !bytes.Contains(out, []byte(name)) {
			t.Fatalf("code %d missing %q\n%s", code, name, out)
		}
	}
	for _, name := range retiredScouts {
		if gone := "\n  " + name + " "; bytes.Contains(out, []byte(gone)) {
			t.Fatalf("old name still listed %q\n%s", gone, out)
		}
	}
	for _, name := range retiredScouts {
		if bytes.Contains(out, []byte("c3po "+name)) {
			t.Fatalf("old command still in help %q\n%s", name, out)
		}
	}
	for _, gone := range []string{"\n  cyclotree", "\n  l ", "\n  o ", "\n  xl ", "\n  nlp ", "\n  tui "} {
		if bytes.Contains(out, []byte(gone)) {
			t.Fatalf("screen still listed as an app %q\n%s", gone, out)
		}
	}
}

func TestRetiredScoutsAreRejected(t *testing.T) {
	for _, name := range retiredScouts {
		out, code := call("c3po", name)
		if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
			t.Fatalf("%s code %d\n%s", name, code, out)
		}
	}
	out, code := call("c3po", "scout")
	if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
		t.Fatalf("scout code %d\n%s", code, out)
	}
}

func TestScoutAstHelp(t *testing.T) {
	out, code := call("c3po", "ast", "help")
	if code != 0 || !bytes.Contains(out, []byte("patch")) {
		t.Fatalf("code %d\n%s", code, out)
	}
}

func TestNamesSelectTheScout(t *testing.T) {
	astOut, astCode := call("rgw-ast", "help")
	if astCode != 0 || !bytes.Contains(astOut, []byte("patch")) {
		t.Fatalf("ast %d\n%s", astCode, astOut)
	}
	for _, name := range portedScouts {
		out, code := call(name, "list")
		if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
			t.Fatalf("argv0 %s selected a scout: %d\n%s", name, code, out)
		}
	}
}

func TestPortedScoutHelpMatchesHelpFlag(t *testing.T) {
	for _, name := range portedScouts {
		scoutOut, scoutCode := call("c3po", name, "help")
		helpOut, helpCode := call("c3po", "help", "-f", name)
		if scoutCode != 0 || helpCode != 0 {
			t.Fatalf("%s codes scout=%d help=%d\n%s\n%s", name, scoutCode, helpCode, scoutOut, helpOut)
		}
		if !bytes.Equal(scoutOut, helpOut) {
			t.Fatalf("%s help differs\n%s\n---\n%s", name, scoutOut, helpOut)
		}
		needle := "c3po " + name
		if name == "tunnel" {
			needle = "nebula tunnel"
		}
		if name == "pass" {
			needle = "nebula crypt"
		}
		if !bytes.Contains(scoutOut, []byte(needle)) {
			t.Fatalf("%s help does not name its command\n%s", name, scoutOut)
		}
		out, code := call("c3po", "help", "-f", name, "extra")
		if code != 2 || !bytes.Contains(out, []byte("unknown feature")) {
			t.Fatalf("%s extra %d\n%s", name, code, out)
		}
	}
}

func TestHelpListsPortedScouts(t *testing.T) {
	out, code := call("c3po", "help")
	for _, name := range portedScouts {
		if code != 0 || !bytes.Contains(out, []byte("c3po "+name)) {
			t.Fatalf("help %d missing %s\n%s", code, name, out)
		}
	}
	if bytes.Contains(out, []byte("c3po tui")) || bytes.Contains(out, []byte("\n  tui")) {
		t.Fatalf("tui still listed\n%s", out)
	}
}

func TestUnknownScout(t *testing.T) {
	out, code := call("c3po", "nope")
	if code != 2 || !bytes.Contains(out, []byte("unknown command")) || !bytes.Contains(out, []byte("\n  tunnel")) {
		t.Fatalf("code %d\n%s", code, out)
	}
	if bytes.Contains(out, []byte("\n  tui")) {
		t.Fatalf("tui still listed\n%s", out)
	}
}

func TestHelpFlagSelectsAFeature(t *testing.T) {
	out, code := call("c3po", "help")
	for _, want := range []string{"c3po help -f", "\n  ast", "\n  tunnel"} {
		if code != 0 || !bytes.Contains(out, []byte(want)) {
			t.Fatalf("index %d missing %q\n%s", code, want, out)
		}
	}
	if bytes.Contains(out, []byte("\n  vibetree")) || bytes.Contains(out, []byte("\n  tui")) {
		t.Fatalf("retired name still listed\n%s", out)
	}
	out, code = call("c3po", "help", "-f", "tui", "cyclotree")
	if code != 2 || !bytes.Contains(out, []byte("unknown category")) {
		t.Fatalf("cyclotree %d\n%s", code, out)
	}
	for _, name := range retiredScouts {
		out, code = call("c3po", "help", "-f", name)
		if code != 2 || !bytes.Contains(out, []byte("unknown category")) {
			t.Fatalf("%s %d\n%s", name, code, out)
		}
	}
	out, code = call("c3po", "help", "-f", "ast", "patch")
	if code != 0 || !bytes.Contains(out, []byte("expect-hash")) {
		t.Fatalf("patch %d\n%s", code, out)
	}
	out, code = call("c3po", "help", "-f", "ast", "search")
	if code != 0 || !bytes.Contains(out, []byte("--regex")) {
		t.Fatalf("search %d\n%s", code, out)
	}
	out, code = call("c3po", "help", "-f", "nope")
	if code != 2 || !bytes.Contains(out, []byte("unknown category")) {
		t.Fatalf("category %d\n%s", code, out)
	}
	out, code = call("c3po", "help", "-f", "ast", "nope")
	if code != 2 || !bytes.Contains(out, []byte("unknown feature")) {
		t.Fatalf("feature %d\n%s", code, out)
	}
	out, code = call("c3po", "help", "-f", "tui", "nope")
	if code != 2 || !bytes.Contains(out, []byte("unknown category")) {
		t.Fatalf("extra %d\n%s", code, out)
	}
	out, code = call("c3po", "help", "-f")
	if code != 2 || !bytes.Contains(out, []byte("c3po help -f")) {
		t.Fatalf("bare %d\n%s", code, out)
	}
}

func TestVersion(t *testing.T) {
	out, code := call("c3po", "version")
	if code != 0 || !bytes.Contains(out, []byte("c3po "+version.Version)) {
		t.Fatalf("code %d\n%s", code, out)
	}
}

// c3po version bump and check work on the checkout they are pointed at.
// A bare bump is a usage error and writes nothing; a word after version
// that is not bump or check is too.
func TestVersionBumpAndCheck(t *testing.T) {
	for _, kv := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(kv, "t")
	}
	dir := t.TempDir()
	files := map[string]string{
		"internal/version/version.go":     "package version\n\nvar (\n\tVersion = \"0.5.0\"\n)\n",
		"ast/internal/version/version.go": "package version\n\nvar Version = \"0.5.0\"\n",
		"a.txt":                           "one\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitIn("init", "-q")
	gitIn("add", "-A")
	gitIn("commit", "-qm", "init")
	gitIn("commit", "-q", "--allow-empty", "-m", "again")
	if out, code := call("c3po", "version", "check", "--root", dir); code != 1 || !bytes.Contains(out, []byte("c3po version bump")) {
		t.Fatalf("check without a bump %d\n%s", code, out)
	}
	t.Chdir(dir)
	for _, args := range [][]string{{"bump"}, {"bump", "huge"}, {"nope"}, {"check", "--root"}} {
		out, code := call(append([]string{"c3po", "version"}, args...)...)
		if code == 0 || bytes.Contains(out, []byte("0.6.0")) {
			t.Fatalf("%v %d\n%s", args, code, out)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "ast/internal/version/version.go")); !bytes.Contains(b, []byte(`"0.5.0"`)) {
		t.Fatalf("a refused bump wrote:\n%s", b)
	}
	if out, code := call("c3po", "version", "bump", "minor"); code != 0 || string(out) != "0.6.0\n" {
		t.Fatalf("bump %d\n%s", code, out)
	}
	gitIn("commit", "-qam", "bump")
	if out, code := call("c3po", "version", "check"); code != 1 || !bytes.Contains(out, []byte("commit and push")) {
		t.Fatalf("check before a push %d\n%s", code, out)
	}
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v\n%s", err, out)
	}
	gitIn("remote", "add", "origin", bare)
	gitIn("push", "-q", "-u", "origin", "HEAD")
	if out, code := call("c3po", "version", "check"); code != 0 || len(out) != 0 {
		t.Fatalf("check after a bump %d\n%s", code, out)
	}
}

func TestScreensAreNotC3poCommands(t *testing.T) {
	for _, name := range []string{"cyclotree", "l", "o", "xl", "nlp", "tui"} {
		out, code := call("c3po", name, "help")
		if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
			t.Fatalf("%s code %d\n%s", name, code, out)
		}
		out, code = call("c3po", "help", "-f", name)
		if code != 2 || !bytes.Contains(out, []byte("unknown category")) {
			t.Fatalf("help %s code %d\n%s", name, code, out)
		}
	}
	out, code := call("c3po", "tunnel", "open")
	if code != 2 || bytes.Contains(out, []byte("c3po tunnel open")) || !bytes.Contains(out, []byte("nebula tunnel screen")) {
		t.Fatalf("tunnel open %d\n%s", code, out)
	}
	for _, args := range [][]string{
		{"c3po", "tui"},
		{"c3po", "tui", "nope"},
		{"c3po", "tui", "tunnel", "help"},
		{"c3po", "tui", "o", "--resume", "abc"},
		{"c3po", "tui", "nlp"},
		{"c3po", "tui", "idealake"},
		{"c3po", "tui", "dirt"},
	} {
		out, code = call(args...)
		if code != 2 || !bytes.Contains(out, []byte("unknown command")) || bytes.Contains(out, []byte("unknown tui")) {
			t.Fatalf("%v %d\n%s", args, code, out)
		}
	}
}

func TestGDriveBrowseIsNotACommand(t *testing.T) {
	out, code := call("c3po", "gdrive", "1", "browse")
	if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
		t.Fatalf("browse %d\n%s", code, out)
	}
}

func TestXLIsNotACommand(t *testing.T) {
	out, code := call("c3po", "xl")
	if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
		t.Fatalf("bare %d\n%s", code, out)
	}
	named, namedCode := call("xl", "help")
	if namedCode != 0 || bytes.Contains(named, []byte("A grid for a budget")) {
		t.Fatalf("name %d\n%s", namedCode, named)
	}
	out, code = call("xl", "version")
	if code != 0 || string(out) == "0.1.0\n" || !bytes.Contains(out, []byte("c3po "+version.Version)) {
		t.Fatalf("xl version %d\n%s", code, out)
	}
}

func TestLooptabCommandNamesTheScreen(t *testing.T) {
	out, code := call("c3po", "looptab", "help")
	if code != 0 || bytes.Contains(out, []byte("vim")) || !bytes.Contains(out, []byte("edited with r2d2 looptab")) {
		t.Fatalf("command %d\n%s", code, out)
	}
}

func TestNLPIsNotC3po(t *testing.T) {
	out, code := call("c3po", "tui", "nlp")
	if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
		t.Fatalf("screen %d\n%s", code, out)
	}
	out, code = call("c3po", "help", "-f", "tui", "nlp")
	if code != 2 || !bytes.Contains(out, []byte("unknown category")) {
		t.Fatalf("help %d\n%s", code, out)
	}
	out, code = call("c3po", "nlp")
	if code != 2 || !bytes.Contains(out, []byte("unknown command")) {
		t.Fatalf("bare %d\n%s", code, out)
	}
}

func TestSnapshotCommandLeavesAMissingDatabase(t *testing.T) {
	t.Setenv("SQLX_ROOT", "")
	dir := t.TempDir()
	t.Setenv("SQLX_RUNTIME", dir)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if code := Main([]string{"c3po", "__snapshot"}); code != 0 {
		t.Fatalf("code %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "c3po.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("created: %v", err)
	}
}

func call(args ...string) ([]byte, int) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	if errb.Len() > 0 {
		_, _ = out.Write(errb.Bytes())
	}
	return out.Bytes(), code
}
