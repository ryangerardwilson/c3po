package skills

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// checkout is a clone of a temporary bare remote, on main, holding the
// public skill alpha.
func checkout(t *testing.T) (repo, remote string) {
	t.Helper()
	t.Setenv("C3PO_ACTOR", "")
	t.Setenv("HOME", t.TempDir())
	remote = filepath.Join(t.TempDir(), "skills.git")
	repo = filepath.Join(t.TempDir(), "skills")
	run(t, "", "git", "init", "-q", "--bare", "-b", "main", remote)
	run(t, "", "git", "clone", "-q", remote, repo)
	write(t, filepath.Join(repo, skillRoot, "alpha", "SKILL.md"), skillBody("alpha", "alpha\n"))
	run(t, repo, "git", "checkout", "-q", "-b", "main")
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
	run(t, repo, "git", "push", "-q", "origin", "main")
	return repo, remote
}

func run(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v %s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func skillBody(name, body string) string {
	if strings.HasPrefix(body, "---\n") {
		return body
	}
	return "---\nname: " + name + "\ndescription: d\n---\n" + body
}

func draft(t *testing.T, name, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	write(t, filepath.Join(dir, "SKILL.md"), skillBody(name, body))
	return dir
}

func c3po(args ...string) (int, string) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String() + errb.String()
}

// A public save commits only that skill, as the owner, and pushes main.
func TestSaveCommitsOnlyTheSkillAndPushesMain(t *testing.T) {
	repo, remote := checkout(t)
	write(t, filepath.Join(repo, "README.md"), "staged elsewhere\n")
	run(t, repo, "git", "add", "README.md")
	code, out := c3po("save", "--tier", "public", "--name", "deploy", "--path", draft(t, "deploy", "deploy\n"), "--repo", repo)
	if code != 0 || !strings.Contains(out, "Add deploy") {
		t.Fatalf("%d %s", code, out)
	}
	files := run(t, repo, "git", "show", "--name-only", "--format=", "HEAD")
	if files != skillRoot+"/deploy/SKILL.md" {
		t.Fatalf("commit holds %q", files)
	}
	if who := run(t, repo, "git", "log", "-1", "--format=%an <%ae>|%cn <%ce>"); who != authorName+" <"+authorMail+">|"+authorName+" <"+authorMail+">" {
		t.Fatalf("author %s", who)
	}
	if run(t, "", "git", "--git-dir", remote, "log", "-1", "--format=%s", "main") != "Add deploy" {
		t.Fatal("main was not pushed")
	}
	if !strings.Contains(run(t, repo, "git", "status", "--porcelain"), "A  README.md") {
		t.Fatal("the other staged change was swept in or lost")
	}
	code, out = c3po("save", "--tier", "public", "--name", "deploy", "--path", draft(t, "deploy", "deploy v2\n"), "--repo", repo)
	if code != 0 || !strings.Contains(out, "Update deploy") {
		t.Fatalf("update %d %s", code, out)
	}
}

// A save that changes nothing commits and pushes nothing.
func TestAnUnchangedSavePushesNothing(t *testing.T) {
	repo, remote := checkout(t)
	before := run(t, "", "git", "--git-dir", remote, "rev-parse", "main")
	code, out := c3po("save", "--tier", "public", "--name", "alpha", "--path", draft(t, "alpha", "alpha\n"), "--repo", repo)
	if code != 0 || !strings.Contains(out, "nothing to commit") {
		t.Fatalf("%d %s", code, out)
	}
	if run(t, "", "git", "--git-dir", remote, "rev-parse", "main") != before || run(t, repo, "git", "rev-parse", "HEAD") != before {
		t.Fatal("something was committed or pushed")
	}
}

// With C3PO_ACTOR=agent every subcommand refuses and nothing is written.
func TestAnAgentIsRefusedEverySubcommand(t *testing.T) {
	repo, remote := checkout(t)
	before := run(t, "", "git", "--git-dir", remote, "rev-parse", "main")
	t.Setenv("C3PO_ACTOR", "agent")
	for _, args := range [][]string{
		{"save", "--tier", "public", "--name", "deploy", "--path", draft(t, "deploy", "d\n"), "--repo", repo},
		{"remove", "--tier", "public", "--name", "alpha", "--repo", repo},
		{"rename", "--tier", "public", "--from", "alpha", "--to", "beta", "--repo", repo},
		{"promote", "--name", "gamma", "--repo", repo, "--path", draft(t, "gamma", "g\n")},
		{"promote", "--name", "gamma", "--repo", repo, "--path", draft(t, "gamma", "g\n"), "--apply"},
	} {
		code, out := c3po(args...)
		if code == 0 || !strings.Contains(out, "an agent cannot write a skill") {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	if run(t, repo, "git", "status", "--porcelain") != "" || run(t, repo, "git", "rev-parse", "HEAD") != before ||
		run(t, "", "git", "--git-dir", remote, "rev-parse", "main") != before {
		t.Fatal("a skill changed")
	}
}

// promote prints the diff and writes nothing; --apply writes and pushes.
func TestPromoteShowsTheDiffFirst(t *testing.T) {
	repo, remote := checkout(t)
	head := run(t, repo, "git", "rev-parse", "HEAD")
	private := draft(t, "gamma", "gamma private\n")
	code, out := c3po("promote", "--name", "gamma", "--repo", repo, "--path", private)
	if code != 0 || !strings.Contains(out, "+gamma private") || !strings.Contains(out, skillRoot+"/gamma/SKILL.md") {
		t.Fatalf("%d %s", code, out)
	}
	if run(t, repo, "git", "status", "--porcelain") != "" || run(t, repo, "git", "rev-parse", "HEAD") != head {
		t.Fatal("the preview wrote")
	}
	code, out = c3po("promote", "--name", "gamma", "--repo", repo, "--path", private, "--apply")
	if code != 0 || run(t, "", "git", "--git-dir", remote, "log", "-1", "--format=%s", "main") != "Promote gamma" {
		t.Fatalf("apply %d %s", code, out)
	}
	if code, out := c3po("promote", "--name", "delta", "--repo", repo); code != 2 || !strings.Contains(out, "promote does not read the private skill store") {
		t.Fatalf("promote without --path %d %s", code, out)
	}
}

// rename and remove commit only their paths and push.
func TestRenameAndRemove(t *testing.T) {
	repo, remote := checkout(t)
	code, out := c3po("rename", "--tier", "public", "--from", "alpha", "--to", "beta", "--repo", repo)
	if code != 0 || run(t, "", "git", "--git-dir", remote, "log", "-1", "--format=%s", "main") != "Rename alpha to beta" {
		t.Fatalf("%d %s", code, out)
	}
	if code, _ := c3po("save", "--tier", "public", "--name", "zeta", "--path", draft(t, "zeta", "z\n"), "--repo", repo); code != 0 {
		t.Fatal("save zeta")
	}
	if code, out := c3po("rename", "--tier", "public", "--from", "beta", "--to", "zeta", "--repo", repo); code != 1 || !strings.Contains(out, "already exists") {
		t.Fatalf("rename onto a taken name %d %s", code, out)
	}
	code, out = c3po("remove", "--tier", "public", "--name", "beta", "--repo", repo)
	if code != 0 || run(t, "", "git", "--git-dir", remote, "log", "-1", "--format=%s", "main") != "Remove beta" {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(repo, skillRoot, "beta")); err == nil {
		t.Fatal("beta is still there")
	}
}

// A refused push keeps the commit.
func TestAFailedPushKeepsTheCommit(t *testing.T) {
	repo, _ := checkout(t)
	run(t, repo, "git", "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	code, out := c3po("save", "--tier", "public", "--name", "deploy", "--path", draft(t, "deploy", "d\n"), "--repo", repo)
	if code != 1 || !strings.Contains(out, "push failed") {
		t.Fatalf("%d %s", code, out)
	}
	if run(t, repo, "git", "log", "-1", "--format=%s") != "Add deploy" {
		t.Fatal("the commit was lost")
	}
}

// A save without YAML frontmatter writes nothing.
func TestSaveRefusesMissingFrontmatter(t *testing.T) {
	repo, remote := checkout(t)
	before := run(t, "", "git", "--git-dir", remote, "rev-parse", "main")
	dir := filepath.Join(t.TempDir(), "deploy")
	write(t, filepath.Join(dir, "SKILL.md"), "# Deploy\n")
	code, out := c3po("save", "--tier", "public", "--name", "deploy", "--path", dir, "--repo", repo)
	if code == 0 || !strings.Contains(out, "YAML frontmatter") {
		t.Fatalf("%d %s", code, out)
	}
	if run(t, "", "git", "--git-dir", remote, "rev-parse", "main") != before {
		t.Fatal("a skill without frontmatter was pushed")
	}
}
