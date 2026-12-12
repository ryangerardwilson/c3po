package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Grok refuses to start until the worktree is in its trust store, and the
// sandbox cannot create that file. The launcher records it first.
func TestLaunchTrustsTheGrokWorktree(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	w.broker.Config.Agents["grok"] = agentConfig{Binary: "/bin/true"}
	var out, errb bytes.Buffer
	l := Launcher{Broker: w.broker, Dir: w.repo, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb}
	if code := l.Launch("grok", nil); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
	path := filepath.Join(w.home, ".grok", "trusted_folders.toml")
	body := readFile(t, path)
	var folder string
	n := 0
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "[folders.") && strings.Contains(line, "/worktree") {
			n++
			folder = strings.TrimSuffix(strings.TrimPrefix(line, `[folders."`), `"]`)
		}
	}
	if n != 1 || !strings.HasPrefix(folder, w.broker.Root+"/") || !strings.Contains(body, "trusted = true") {
		t.Fatalf("trust file:\n%s", body)
	}
	if err := trustGrokFolder(w.home, folder); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != body {
		t.Fatal("recording the same folder rewrote the trust file")
	}
}

// A browser login creates auth.json.lock and auth.json, neither there at
// launch, and replaces auth.json with a rename. The locked settings and
// skills beside them stay as they were, the session cannot unshare or
// remount its way to them, and the operator's copy stays writable.
func TestGrokLoginCanSaveTheCredential(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	grok := filepath.Join(w.home, ".grok")
	config := filepath.Join(grok, "config.toml")
	skills := filepath.Join(grok, "skills")
	writeFile(t, config, "locked = true\n")
	writeFile(t, filepath.Join(skills, "keep.txt"), "keep\n")
	s := w.sessionOf("grok")
	auth := filepath.Join(grok, "auth.json")
	script := "set -u\n" +
		"printf 'lock\\n' > " + auth + ".lock || exit 1\n" +
		"printf 'first\\n' > " + auth + " || exit 2\n" +
		"printf 'saved\\n' > " + grok + "/.auth.tmp && mv " + grok + "/.auth.tmp " + auth + " || exit 3\n" +
		"printf 'x\\n' > " + config + " && exit 4\n" +
		"printf 'x\\n' > " + filepath.Join(skills, "new.txt") + " && exit 5\n" +
		"mv " + skills + " " + skills + ".old && exit 6\n" +
		"unshare --mount true && exit 7\n" +
		"mount -o remount,bind,rw " + config + " && exit 8\n" +
		"printf 'x\\n' > " + config + " && exit 9\n" +
		"exit 0\n"
	out, code := w.inside(s, s.Worktree, "/bin/sh", "-c", script)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if readFile(t, auth) != "saved\n" || readFile(t, auth+".lock") != "lock\n" {
		t.Fatalf("auth %q lock %q", readFile(t, auth), readFile(t, auth+".lock"))
	}
	if readFile(t, config) != "locked = true\n" || readFile(t, filepath.Join(skills, "keep.txt")) != "keep\n" {
		t.Fatal("a locked file changed")
	}
	if _, err := os.Stat(filepath.Join(skills, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("a file was created under the locked skills directory")
	}
	operatorCanWrite(t, config)
}

// operatorCanWrite checks, outside every sandbox, that path opens for
// writing and that no sandbox mount reached this mount namespace.
func operatorCanWrite(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatalf("the operator cannot write %s: %v", path, err)
	}
	f.Close()
	if strings.Contains(readFile(t, "/proc/self/mountinfo"), path) {
		t.Fatalf("a read-only mount of %s reached the operator", path)
	}
}
