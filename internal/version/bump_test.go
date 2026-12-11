package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mainSrc = "package version\n\nvar (\n\tVersion    = \"%s\"\n\tCommit     = \"unknown\"\n)\n"
	astSrc  = "package version\n\n// Version is the semantic version.\nvar Version = \"%s\"\n"
)

// repo is a temp git repo with both version files at v and one commit.
func repo(t *testing.T, v string) string {
	t.Helper()
	for _, kv := range [][2]string{{"GIT_AUTHOR_NAME", "t"}, {"GIT_AUTHOR_EMAIL", "t@t"}, {"GIT_COMMITTER_NAME", "t"}, {"GIT_COMMITTER_EMAIL", "t@t"}, {"GIT_CONFIG_GLOBAL", os.DevNull}} {
		t.Setenv(kv[0], kv[1])
	}
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	write(t, dir, MainFile, strings.Replace(mainSrc, "%s", v, 1))
	write(t, dir, ASTFile, strings.Replace(astSrc, "%s", v, 1))
	write(t, dir, "a.txt", "one\n")
	commit(t, dir, "init")
	return dir
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func commit(t *testing.T, dir, msg string) {
	t.Helper()
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", msg)
}

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBumpRefusesAMissingOrUnknownLevel(t *testing.T) {
	dir := repo(t, "0.5.0")
	before := read(t, dir, MainFile) + read(t, dir, ASTFile)
	for _, level := range []string{"", "huge", "Minor"} {
		if _, err := Bump(dir, level); err == nil || !strings.Contains(err.Error(), "patch, minor, or major") {
			t.Fatalf("%q: %v", level, err)
		}
	}
	if read(t, dir, MainFile)+read(t, dir, ASTFile) != before {
		t.Fatal("a refused bump wrote")
	}
}

func TestBumpMovesBothLiterals(t *testing.T) {
	dir := repo(t, "0.5.0")
	for _, c := range []struct{ level, want string }{{"minor", "0.6.0"}, {"patch", "0.6.1"}, {"major", "1.0.0"}} {
		got, err := Bump(dir, c.level)
		if err != nil || got != c.want {
			t.Fatalf("%s: %q %v", c.level, got, err)
		}
		if m := read(t, dir, MainFile); m != strings.Replace(mainSrc, "%s", c.want, 1) {
			t.Fatalf("%s main:\n%s", c.level, m)
		}
		if a := read(t, dir, ASTFile); a != strings.Replace(astSrc, "%s", c.want, 1) {
			t.Fatalf("%s ast:\n%s", c.level, a)
		}
	}
}

func TestBumpRefusesMismatchedOrUnplainLiterals(t *testing.T) {
	dir := repo(t, "0.5.0")
	write(t, dir, ASTFile, strings.Replace(astSrc, "%s", "0.4.0", 1))
	if _, err := Bump(dir, "minor"); err == nil || !strings.Contains(err.Error(), "agree") {
		t.Fatalf("mismatch: %v", err)
	}
	if !strings.Contains(read(t, dir, MainFile), `"0.5.0"`) {
		t.Fatal("a refused bump wrote")
	}
	dir = repo(t, "0.5.0-dev")
	if _, err := Bump(dir, "minor"); err == nil || !strings.Contains(err.Error(), "X.Y.Z") {
		t.Fatalf("unplain: %v", err)
	}
}

func TestBumpRefusesAnExistingTag(t *testing.T) {
	dir := repo(t, "0.5.0")
	run(t, dir, "tag", "v0.6.0")
	if _, err := Bump(dir, "minor"); err == nil || !strings.Contains(err.Error(), "v0.6.0 already exists") {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(read(t, dir, ASTFile), `"0.5.0"`) {
		t.Fatal("a refused bump wrote")
	}
}

func TestCheckRefusesACleanCommitThatDidNotBump(t *testing.T) {
	dir := repo(t, "0.5.0")
	write(t, dir, "a.txt", "two\n")
	commit(t, dir, "fix")
	if err := Check(dir, false); err == nil || !strings.Contains(err.Error(), "c3po version bump") {
		t.Fatalf("%v", err)
	}
}

// upstream gives dir a bare origin and pushes main to it as its upstream.
func upstream(t *testing.T, dir string) {
	t.Helper()
	bare := t.TempDir()
	run(t, bare, "init", "-q", "--bare", "-b", "main")
	run(t, dir, "remote", "add", "origin", bare)
	run(t, dir, "push", "-q", "-u", "origin", "main")
}

// bumped is a repo whose HEAD moved the version from 0.5.0 to 0.6.0.
func bumped(t *testing.T) string {
	t.Helper()
	dir := repo(t, "0.5.0")
	write(t, dir, "a.txt", "two\n")
	if _, err := Bump(dir, "minor"); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "feature")
	return dir
}

// unreleasedErr is a refusal that says to commit and push and does not
// send the agent to c3po version bump.
func unreleasedErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "commit and push") {
		t.Fatalf("want %q: %v", want, err)
	}
	if strings.Contains(err.Error(), "version bump") {
		t.Fatalf("an unreleased tree names the bump: %v", err)
	}
}

func TestCheckRefusesADirtyTreeOnInstall(t *testing.T) {
	dir := bumped(t)
	upstream(t, dir)
	write(t, dir, "a.txt", "three\n")
	unreleasedErr(t, Check(dir, false), "uncommitted changes")
	write(t, dir, "a.txt", "two\n")
	write(t, dir, "b.txt", "new\n")
	unreleasedErr(t, Check(dir, false), "uncommitted changes")
}

func TestCheckRefusesAnUncommittedBumpOnInstall(t *testing.T) {
	dir := repo(t, "0.5.0")
	upstream(t, dir)
	write(t, dir, "a.txt", "two\n")
	if _, err := Bump(dir, "minor"); err != nil {
		t.Fatal(err)
	}
	unreleasedErr(t, Check(dir, false), "uncommitted changes")
}

func TestCheckRefusesACleanCommitWithoutAnUpstream(t *testing.T) {
	unreleasedErr(t, Check(bumped(t), false), "no upstream")
}

func TestCheckRefusesACleanCommitNotOnTheUpstream(t *testing.T) {
	dir := repo(t, "0.5.0")
	upstream(t, dir)
	write(t, dir, "a.txt", "two\n")
	if _, err := Bump(dir, "minor"); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "feature")
	unreleasedErr(t, Check(dir, false), "HEAD is not on origin/main")
}

func TestCheckAllowsAPushedCommitThatBumped(t *testing.T) {
	dir := repo(t, "0.5.0")
	run(t, dir, "tag", "-a", "v0.5.0", "-m", "c3po 0.5.0")
	write(t, dir, "a.txt", "two\n")
	if _, err := Bump(dir, "minor"); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "feature")
	upstream(t, dir)
	if err := Check(dir, false); err != nil {
		t.Fatal(err)
	}
}

func TestCheckRefusesAVersionNotAboveTheHighestTag(t *testing.T) {
	dir := repo(t, "0.5.0")
	run(t, dir, "tag", "-a", "v0.5.0", "-m", "c3po 0.5.0")
	upstream(t, dir)
	if err := Check(dir, false); err != nil {
		t.Fatalf("the tag points at HEAD: %v", err)
	}
	write(t, dir, "a.txt", "two\n")
	commit(t, dir, "fix")
	run(t, dir, "push", "-q")
	if err := Check(dir, false); err == nil || !strings.Contains(err.Error(), "not greater than tag v0.5.0") {
		t.Fatalf("%v", err)
	}
}

func TestCheckRefusesMismatchedLiterals(t *testing.T) {
	dir := repo(t, "0.5.0")
	write(t, dir, ASTFile, strings.Replace(astSrc, "%s", "0.6.0", 1))
	for _, pending := range []bool{false, true} {
		if err := Check(dir, pending); err == nil || !strings.Contains(err.Error(), "c3po version bump") {
			t.Fatalf("pending %v: %v", pending, err)
		}
	}
}

func TestCheckPassesARepoWithoutAVersionFile(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	write(t, dir, "a.txt", "one\n")
	for _, pending := range []bool{false, true} {
		if err := Check(dir, pending); err != nil {
			t.Fatal(err)
		}
	}
	if err := Check(filepath.Join(dir, "missing"), false); err != nil {
		t.Fatal(err)
	}
}

func TestPendingCheckNeedsTheConstantToMove(t *testing.T) {
	dir := repo(t, "0.5.0")
	write(t, dir, "a.txt", "two\n")
	if err := Check(dir, true); err == nil || !strings.Contains(err.Error(), "stays 0.5.0") {
		t.Fatalf("no bump: %v", err)
	}
	if _, err := Bump(dir, "patch"); err != nil {
		t.Fatal(err)
	}
	if err := Check(dir, true); err != nil {
		t.Fatalf("bumped: %v", err)
	}
}

// A repo with only internal/version/version.go, such as r2d2, must move it.
func TestPendingCheckOnASingleVersionFile(t *testing.T) {
	dir := repo(t, "0.0.0")
	run(t, dir, "rm", "-q", ASTFile)
	commit(t, dir, "drop ast")
	write(t, dir, "a.txt", "two\n")
	if err := Check(dir, true); err == nil {
		t.Fatal("an unmoved single version file passed")
	}
	write(t, dir, MainFile, strings.Replace(mainSrc, "%s", "0.0.1", 1))
	if err := Check(dir, true); err != nil {
		t.Fatal(err)
	}
	next, err := Bump(dir, "patch")
	if err != nil || next != "0.0.2" {
		t.Fatalf("single file bump: %s %v", next, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ASTFile)); !os.IsNotExist(err) {
		t.Fatalf("bump created the ast file: %v", err)
	}
}

// A pushed tagged release may install even when its version equals its
// parent.
func TestCheckAllowsTheTaggedRelease(t *testing.T) {
	dir := repo(t, "0.5.0")
	run(t, dir, "tag", "-a", "v0.5.0", "-m", "c3po 0.5.0")
	unreleasedErr(t, Check(dir, false), "no upstream")
	upstream(t, dir)
	if err := Check(dir, false); err != nil {
		t.Fatalf("tagged release: %v", err)
	}
}

// The commit gate looks only at the worktree: neither a dirty tree nor a
// missing upstream refuses it, and a bump-only commit passes.
func TestPendingCheckIgnoresTheUpstream(t *testing.T) {
	dir := repo(t, "0.5.0")
	if _, err := Bump(dir, "patch"); err != nil {
		t.Fatal(err)
	}
	if err := Check(dir, true); err != nil {
		t.Fatalf("bump only: %v", err)
	}
	write(t, dir, "a.txt", "two\n")
	if err := Check(dir, true); err != nil {
		t.Fatalf("bumped dirty tree: %v", err)
	}
	commit(t, dir, "fix")
	write(t, dir, "a.txt", "three\n")
	if err := Check(dir, true); err == nil || !strings.Contains(err.Error(), "stays 0.5.1") {
		t.Fatalf("no bump: %v", err)
	}
}
