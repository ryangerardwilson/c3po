package harness

import (
	"bytes"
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
