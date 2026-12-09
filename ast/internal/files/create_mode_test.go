package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func perm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// A create whose parent directories are missing makes them, mode 0755, when
// the apply succeeds. A dry run, a change that fails validation, and a
// write that fails at commit all leave no new directory, and a path that
// escapes the root is still refused.
func TestApplyMakesMissingParentsOnlyOnSuccess(t *testing.T) {
	root, exe, _ := failingTxn(t)
	create := FileChange{Op: "create", Path: "a/b/c.txt", New: "c\n"}
	if _, err := DryRunOpts(root, []FileChange{create}, ApplyOpts{NoFormat: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Fatal("a dry run made a directory")
	}
	bad := FileChange{Path: "run.sh", ExpectHash: "stale", Old: "hi", New: "yo"}
	if _, err := ApplyAllOpts(root, []FileChange{create, bad}, ApplyOpts{NoFormat: true}); err == nil {
		t.Fatal("a stale hash applied")
	}
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Fatal("a refused apply made a directory")
	}
	he, _ := HashFile(exe)
	hb, _ := HashFile(filepath.Join(root, "ro", "b.txt"))
	_, err := ApplyAllOpts(root, []FileChange{create, {Op: "create", Path: "a/b/d/e.txt", New: "e\n"},
		{Path: "run.sh", Op: "delete", ExpectHash: he}, {Path: "ro/b.txt", ExpectHash: hb, Old: "old", New: "new"}}, ApplyOpts{NoFormat: true})
	if err == nil {
		t.Fatal("the edit in a read-only directory applied")
	}
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Fatal("a failed commit left a directory")
	}
	if _, err := ApplyAllOpts(root, []FileChange{{Op: "create", Path: "../out/x.txt", New: "x\n"}}, ApplyOpts{NoFormat: true}); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("an escaping create: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "out")); !os.IsNotExist(err) {
		t.Fatal("an escaping create made a directory")
	}
	if _, err := ApplyAllOpts(root, []FileChange{create, {Op: "create", Path: "a/b/d/e.txt", New: "e\n"}}, ApplyOpts{NoFormat: true}); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"a", "a/b", "a/b/d"} {
		if got := perm(t, filepath.Join(root, dir)); got != 0o755 {
			t.Fatalf("%s mode %v", dir, got)
		}
	}
	if got := perm(t, filepath.Join(root, "a/b/c.txt")); got != 0o644 {
		t.Fatalf("c.txt mode %v", got)
	}
}

// A symlinked directory that leads out of the root does not get new
// directories under it.
func TestApplyMakesNoParentThroughAnEscapingLink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyAllOpts(root, []FileChange{{Op: "create", Path: "link/new/x.txt", New: "x\n"}}, ApplyOpts{NoFormat: true}); err == nil {
		t.Fatal("a create through an escaping link applied")
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) {
		t.Fatal("a directory was made outside the root")
	}
}

const modeDiff = `diff --git a/run.sh b/run.sh
new file mode %s
index 0000000..1111111
--- /dev/null
+++ b/run.sh
@@ -0,0 +1,2 @@
+#!/bin/sh
+echo hi
diff --git a/bin/tool b/bin/tool
new file mode 100644
index 0000000..2222222
--- /dev/null
+++ b/bin/tool
@@ -0,0 +1 @@
+tool
`

// A diff create's new file mode sets the mode: 100755 writes 0755, 100644
// writes 0644, and any other mode refuses the apply and writes nothing. An
// edit keeps the file's mode.
func TestADiffCreateTakesItsMode(t *testing.T) {
	for _, c := range []struct {
		mode string
		want os.FileMode
	}{{"100755", 0o755}, {"100644", 0o644}, {"120000", 0}, {"100775", 0}} {
		root := t.TempDir()
		changes, err := ParseApplyBytes([]byte(strings.Replace(modeDiff, "%s", c.mode, 1)))
		if err != nil {
			t.Fatal(err)
		}
		_, err = ApplyAllOpts(root, changes, ApplyOpts{NoFormat: true})
		if c.want == 0 {
			if err == nil || !strings.Contains(err.Error(), "new file mode "+c.mode) {
				t.Fatalf("mode %s: %v", c.mode, err)
			}
			if entries, _ := os.ReadDir(root); len(entries) != 0 {
				t.Fatalf("mode %s wrote %v", c.mode, entries)
			}
			continue
		}
		if err != nil {
			t.Fatalf("mode %s: %v", c.mode, err)
		}
		if got := perm(t, filepath.Join(root, "run.sh")); got != c.want {
			t.Fatalf("mode %s: run.sh %v", c.mode, got)
		}
		if got := perm(t, filepath.Join(root, "bin/tool")); got != 0o644 {
			t.Fatalf("bin/tool %v", got)
		}
	}
	root := t.TempDir()
	exe := filepath.Join(root, "run.sh")
	if err := os.WriteFile(exe, []byte("one\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	h, _ := HashFile(exe)
	if _, err := ApplyAllOpts(root, []FileChange{{Path: "run.sh", ExpectHash: h, Old: "one", New: "two"}}, ApplyOpts{NoFormat: true}); err != nil {
		t.Fatal(err)
	}
	if got := perm(t, exe); got != 0o755 {
		t.Fatalf("an edit changed the mode to %v", got)
	}
}

// A bundle section takes its new file mode too.
func TestABundleCreateTakesItsMode(t *testing.T) {
	root := t.TempDir()
	bundle := "# path: run.sh\n# op: create\nnew file mode 100755\n--- /dev/null\n+++ b/run.sh\n@@ -0,0 +1 @@\n+hi\n"
	changes, err := ParseApplyBytes([]byte(bundle))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyAllOpts(root, changes, ApplyOpts{NoFormat: true}); err != nil {
		t.Fatal(err)
	}
	if got := perm(t, filepath.Join(root, "run.sh")); got != 0o755 {
		t.Fatalf("run.sh %v", got)
	}
}
