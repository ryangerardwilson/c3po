package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// c3po ast create --mode 0755 and 0644 set the mode, the default is 0644,
// and any other value is a usage error that writes nothing.
func TestCreateMode(t *testing.T) {
	w := newCCWS(t)
	src := fromFile(t, "#!/bin/sh\necho hi\n")
	for _, c := range []struct {
		rel  string
		args []string
		want os.FileMode
	}{{"run.sh", []string{"--mode", "0755"}, 0o755}, {"plain.sh", []string{"--mode=0644"}, 0o644}, {"bin/default.sh", []string{"--parents"}, 0o644}} {
		args := append([]string{"create", c.rel, "--expect-absent", "--from-file", src}, c.args...)
		if code, out, errS := w.run(args...); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out, errS)
		}
		info, err := os.Stat(filepath.Join(w.ws, c.rel))
		if err != nil || info.Mode().Perm() != c.want {
			t.Fatalf("%s mode %v %v", c.rel, info, err)
		}
	}
	for _, mode := range []string{"0700", "755", "0777", "4755", ""} {
		if code, out, errS := w.run("create", "bad.sh", "--expect-absent", "--from-file", src, "--mode", mode); code != ExitUsage {
			t.Fatalf("--mode %q: %d %s %s", mode, code, out, errS)
		}
	}
	if code, _, _ := w.run("create", "bad.sh", "--expect-absent", "--from-file", src, "--mode"); code != ExitUsage {
		t.Fatal("--mode without a value")
	}
	if _, err := os.Stat(filepath.Join(w.ws, "bad.sh")); !os.IsNotExist(err) {
		t.Fatal("a bad --mode wrote the file")
	}
}

// c3po ast apply of a diff create with new file mode 100755 writes 0755.
func TestApplyDiffCreateMode(t *testing.T) {
	w := newCCWS(t)
	diff := filepath.Join(t.TempDir(), "d.diff")
	mustWrite(t, diff, "diff --git a/tools/run.sh b/tools/run.sh\nnew file mode 100755\n--- /dev/null\n+++ b/tools/run.sh\n@@ -0,0 +1 @@\n+echo hi\n")
	if code, out, errS := w.run("apply", "--from-file", diff); code != 0 {
		t.Fatalf("apply %d %s %s", code, out, errS)
	}
	if info, err := os.Stat(filepath.Join(w.ws, "tools", "run.sh")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v %v", info, err)
	}
}
