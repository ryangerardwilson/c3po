package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Session's worktree carries the ast hook for Claude, Grok, and Codex, and
// git does not see those files.
func TestSessionHookStaysOutOfGit(t *testing.T) {
	w := newWorld(t)
	s := w.session()
	for _, rel := range sessionHookFiles {
		body, err := os.ReadFile(filepath.Join(s.Worktree, filepath.FromSlash(rel)))
		if err != nil || !strings.Contains(string(body), "c3po ast hook") {
			t.Fatalf("%s: %v %s", rel, err, body)
		}
	}
	status, err := git(s.Worktree, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(status, "settings.local") || strings.Contains(status, "c3po-ast") || strings.Contains(status, ".codex") {
		t.Fatalf("hook files are visible to git:\n%s", status)
	}
}
