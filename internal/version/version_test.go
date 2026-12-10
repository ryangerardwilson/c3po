package version

import "testing"

func TestStringLeavesTheCommitOut(t *testing.T) {
	oldV, oldC := Version, Commit
	t.Cleanup(func() { Version, Commit = oldV, oldC })
	Version = "2.0.0"
	for _, c := range []string{"", "unknown", "e443c93", "e443c93-dirty"} {
		Commit = c
		if got := String(); got != "2.0.0" {
			t.Fatalf("commit %q: %s", c, got)
		}
	}
}
