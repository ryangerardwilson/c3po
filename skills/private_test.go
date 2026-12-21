package skills

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeNebulaEnv names the call log of the fake nebula. When it is set the
// test binary is nebula s3 over S3_ROOT, as the real one is with S3_ROOT,
// and never opens SSH.
const fakeNebulaEnv = "SKILLS_FAKE_NEBULA_LOG"

func TestMain(m *testing.M) {
	if log := os.Getenv(fakeNebulaEnv); log != "" {
		os.Exit(fakeNebula(log, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeNebula logs its arguments and serves s3 list, make bucket, put, get,
// copy, and delete from S3_ROOT. A put into a missing bucket fails, as
// nebula's does. FAIL_PUT makes every put fail.
func fakeNebula(log string, args []string) int {
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintln(f, strings.Join(args, " "))
		f.Close()
	}
	root := os.Getenv("S3_ROOT")
	if root == "" || len(args) < 2 || args[0] != "s3" {
		fmt.Fprintln(os.Stderr, "fake nebula: no S3_ROOT or not s3")
		return 2
	}
	key := func(uri string) string { return strings.TrimPrefix(uri, "s3://") }
	switch args[1] {
	case "list":
		return fakeList(root, args[2:])
	case "make":
		return report(os.MkdirAll(filepath.Join(root, args[3]), 0o700), "bucket "+args[3])
	case "put":
		bucket, _, _ := strings.Cut(key(args[3]), "/")
		if os.Getenv("FAIL_PUT") != "" {
			return report(fmt.Errorf("put refused"), "")
		}
		if _, err := os.Stat(filepath.Join(root, bucket)); err != nil {
			return report(fmt.Errorf("bucket %s: not found", bucket), "")
		}
		body, err := os.ReadFile(args[2])
		dst := filepath.Join(root, key(args[3]))
		if err == nil {
			err = os.MkdirAll(filepath.Dir(dst), 0o700)
		}
		if err == nil {
			err = os.WriteFile(dst, body, 0o600)
		}
		return report(err, "put "+args[3])
	case "get":
		body, err := os.ReadFile(filepath.Join(root, key(args[2])))
		if err == nil {
			err = os.WriteFile(args[3], body, 0o600)
		}
		return report(err, "get "+args[2])
	case "copy":
		body, err := os.ReadFile(filepath.Join(root, key(args[2])))
		dst := filepath.Join(root, key(args[3]))
		if err == nil {
			err = os.MkdirAll(filepath.Dir(dst), 0o700)
		}
		if err == nil {
			err = os.WriteFile(dst, body, 0o600)
		}
		return report(err, "copy "+args[2]+" "+args[3])
	case "delete":
		return report(os.Remove(filepath.Join(root, key(args[2]))), "delete "+args[2])
	}
	return report(fmt.Errorf("fake nebula: %v", args), "")
}

func fakeList(root string, args []string) int {
	if len(args) == 0 {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			fmt.Println(e.Name())
		}
		return 0
	}
	bucket, prefix, _ := strings.Cut(strings.TrimPrefix(args[0], "s3://"), "/")
	prefix = strings.Trim(prefix, "/")
	dir := filepath.Join(root, bucket)
	return report(filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		info, _ := d.Info()
		if strings.HasPrefix(filepath.ToSlash(rel), prefix) {
			fmt.Printf("%d %s\n", info.Size(), filepath.ToSlash(rel))
		}
		return nil
	}), "")
}

func report(err error, line string) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if line != "" {
		fmt.Println(line)
	}
	return 0
}

// store points nebula at the fake over an empty S3_ROOT and returns the
// root and the call log.
func store(t *testing.T) (root, log string) {
	t.Helper()
	t.Setenv("C3PO_ACTOR", "")
	t.Setenv("HOME", t.TempDir())
	root, log = t.TempDir(), filepath.Join(t.TempDir(), "calls")
	t.Setenv("S3_ROOT", root)
	t.Setenv("NEBULA_BIN", os.Args[0])
	t.Setenv(fakeNebulaEnv, log)
	return root, log
}

func calls(t *testing.T, log string) []string {
	t.Helper()
	body, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(body)), "\n")
}

// objects lists the keys under root/bucket with their bodies.
func objects(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	dir := filepath.Join(root, privateBucket)
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			body, _ := os.ReadFile(path)
			got[filepath.ToSlash(rel)] = string(body)
		}
		return err
	})
	return got
}

// A private save makes the missing bucket, puts SKILL.md at
// private/<name>/SKILL.md, and leaves the checkout alone.
func TestAPrivateSavePutsSKILLmdInNebulaS3(t *testing.T) {
	repo, remote := checkout(t)
	root, log := store(t)
	head := run(t, repo, "git", "rev-parse", "HEAD")
	dir := draft(t, "notes", "---\nname: notes\ndescription: d\n---\nKeep notes.\n")
	code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", dir, "--repo", repo)
	if code != 0 || !strings.Contains(out, "put s3://skills/private/notes/SKILL.md") {
		t.Fatalf("%d %s", code, out)
	}
	want := map[string]string{"private/notes/SKILL.md": "---\nname: notes\ndescription: d\n---\nKeep notes.\n"}
	if got := objects(t, root); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("objects %v", got)
	}
	got := calls(t, log)
	if len(got) < 2 || got[0] != "s3 list" || got[1] != "s3 make bucket skills" {
		t.Fatalf("calls %q", got)
	}
	if run(t, repo, "git", "status", "--porcelain") != "" || run(t, repo, "git", "rev-parse", "HEAD") != head ||
		run(t, "", "git", "--git-dir", remote, "rev-parse", "main") != head {
		t.Fatal("the checkout changed")
	}
}

// A second save needs no --repo, does not make the bucket again, replaces
// the bytes, and deletes any other object under the skill's prefix, as a
// skill saved before it was one file has. Another skill's objects, even one
// whose name starts the same, stay.
func TestASecondPrivateSaveReplacesTheSkill(t *testing.T) {
	root, log := store(t)
	write(t, filepath.Join(root, privateBucket, "private", "notes-old", "SKILL.md"), "other\n")
	write(t, filepath.Join(root, privateBucket, "private", "notes", "runbooks", "gone.md"), "gone\n")
	dir := draft(t, "notes", skillBody("notes", "v1\n"))
	if code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", dir); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	write(t, filepath.Join(dir, "SKILL.md"), skillBody("notes", "v2\n"))
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", dir)
	if code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	want := map[string]string{"private/notes/SKILL.md": skillBody("notes", "v2\n"), "private/notes-old/SKILL.md": "other\n"}
	if got := objects(t, root); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("objects %v", got)
	}
	for _, call := range calls(t, log) {
		if strings.HasPrefix(call, "s3 make") {
			t.Fatalf("made the bucket again: %q", calls(t, log))
		}
	}
}

// A private skill is one file: a directory holding anything beside
// SKILL.md, or no SKILL.md, is refused before nebula runs.
func TestAPrivateSaveRefusesASecondFile(t *testing.T) {
	root, log := store(t)
	extra := draft(t, "notes", "n\n")
	write(t, filepath.Join(extra, "other.md"), "o\n")
	nested := draft(t, "notes", "n\n")
	write(t, filepath.Join(nested, "runbooks", "a.md"), "a\n")
	empty := t.TempDir()
	for dir, want := range map[string]string{
		extra:  "also holds other.md",
		nested: "also holds runbooks",
		empty:  "holds no SKILL.md",
	} {
		code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", dir)
		if code != 1 || !strings.Contains(out, want) || calls(t, log) != nil {
			t.Fatalf("%s: %d %s %q", dir, code, out, calls(t, log))
		}
	}
	if got := objects(t, root); len(got) != 0 {
		t.Fatalf("objects %v", got)
	}
}

// A failed put is reported with nebula's words.
func TestAPrivateSaveThatCannotPutFails(t *testing.T) {
	root, _ := store(t)
	t.Setenv("FAIL_PUT", "1")
	code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", draft(t, "notes", "n\n"))
	if code != 1 || !strings.Contains(out, "nebula s3 put") || !strings.Contains(out, "put refused") {
		t.Fatalf("%d %s", code, out)
	}
	if got := objects(t, root); len(got) != 0 {
		t.Fatalf("objects %v", got)
	}
}

// list prints one name per line, get writes the one SKILL.md, rename
// copies the object and deletes the old one, and remove deletes it. None
// of them touches the checkout.
func TestPrivateListGetRenameRemove(t *testing.T) {
	repo, _ := checkout(t)
	root, _ := store(t)
	head := run(t, repo, "git", "rev-parse", "HEAD")
	if code, out := c3po("list", "--tier", "private"); code != 0 || out != "" {
		t.Fatalf("list with no bucket %d %q", code, out)
	}
	for _, name := range []string{"beta", "alpha"} {
		if code, out := c3po("save", "--tier", "private", "--name", name, "--path", draft(t, name, name+" body\n")); code != 0 {
			t.Fatalf("%d %s", code, out)
		}
	}
	write(t, filepath.Join(root, privateBucket, "private", "loose", "notes.md"), "no SKILL.md\n")
	if code, out := c3po("list", "--tier", "private"); code != 0 || out != "alpha\nbeta\n" {
		t.Fatalf("list %d %q", code, out)
	}
	file := filepath.Join(t.TempDir(), "SKILL.md")
	if code, out := c3po("get", "--tier", "private", "--name", "alpha", "--path", file); code != 0 {
		t.Fatalf("get %d %s", code, out)
	}
	if body, _ := os.ReadFile(file); string(body) != skillBody("alpha", "alpha body\n") {
		t.Fatalf("get wrote %q", body)
	}
	if code, out := c3po("rename", "--tier", "private", "--from", "alpha", "--to", "beta", "--repo", repo); code != 1 || !strings.Contains(out, "beta already exists") {
		t.Fatalf("rename onto a taken name %d %s", code, out)
	}
	if code, out := c3po("rename", "--tier", "private", "--from", "alpha", "--to", "gamma", "--repo", repo); code != 0 {
		t.Fatalf("rename %d %s", code, out)
	}
	if code, out := c3po("remove", "--tier", "private", "--name", "beta", "--repo", repo); code != 0 {
		t.Fatalf("remove %d %s", code, out)
	}
	want := map[string]string{"private/gamma/SKILL.md": skillBody("alpha", "alpha body\n"), "private/loose/notes.md": "no SKILL.md\n"}
	if got := objects(t, root); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("objects %v", got)
	}
	for _, args := range [][]string{
		{"get", "--tier", "private", "--name", "beta", "--path", file},
		{"remove", "--tier", "private", "--name", "beta"},
		{"rename", "--tier", "private", "--from", "beta", "--to", "delta"},
	} {
		if code, out := c3po(args...); code != 1 || !strings.Contains(out, "there is no private skill beta") {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	if run(t, repo, "git", "status", "--porcelain") != "" || run(t, repo, "git", "rev-parse", "HEAD") != head {
		t.Fatal("the checkout changed")
	}
}

// list and get read only the private tier and exit 2 for public.
func TestListAndGetAreOnlyPrivate(t *testing.T) {
	_, log := store(t)
	for _, args := range [][]string{
		{"list", "--tier", "public"},
		{"get", "--tier", "public", "--name", "alpha", "--path", filepath.Join(t.TempDir(), "SKILL.md")},
	} {
		if code, out := c3po(args...); code != 2 || !strings.Contains(out, "read only --tier private") || calls(t, log) != nil {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
}

// A test binary without S3_ROOT never runs nebula, so no test reaches the
// live host.
func TestAPrivateSkillInATestNeedsS3Root(t *testing.T) {
	_, log := store(t)
	t.Setenv("S3_ROOT", "")
	for _, args := range [][]string{
		{"save", "--tier", "private", "--name", "notes", "--path", draft(t, "notes", "n\n")},
		{"list", "--tier", "private"},
		{"get", "--tier", "private", "--name", "notes", "--path", filepath.Join(t.TempDir(), "SKILL.md")},
		{"remove", "--tier", "private", "--name", "notes"},
		{"rename", "--tier", "private", "--from", "notes", "--to", "other"},
	} {
		code, out := c3po(args...)
		if code != 1 || !strings.Contains(out, "only with S3_ROOT set") || calls(t, log) != nil {
			t.Fatalf("%v: %d %s %q", args, code, out, calls(t, log))
		}
	}
}

// An agent is refused every private subcommand before nebula runs.
func TestAnAgentCannotReachAPrivateSkill(t *testing.T) {
	root, log := store(t)
	t.Setenv("C3PO_ACTOR", "agent")
	for _, args := range [][]string{
		{"save", "--tier", "private", "--name", "notes", "--path", draft(t, "notes", "n\n")},
		{"list", "--tier", "private"},
		{"get", "--tier", "private", "--name", "notes", "--path", filepath.Join(t.TempDir(), "SKILL.md")},
		{"remove", "--tier", "private", "--name", "notes"},
		{"rename", "--tier", "private", "--from", "notes", "--to", "other"},
	} {
		code, out := c3po(args...)
		if code == 0 || !strings.Contains(out, "an agent cannot write a skill") || calls(t, log) != nil {
			t.Fatalf("%v: %d %s %q", args, code, out, calls(t, log))
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("the store holds %v", entries)
	}
}
