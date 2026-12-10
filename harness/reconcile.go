package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"sort"
	"strings"
)

// reconcile lists each worktree file whose hash differs from the last hash
// the broker recorded for it and from every hash a root run wrote there: a
// bypass. A file the broker never wrote is
// expected to match the index the worktree was checked out from, so a file
// that appeared, changed, or went without the broker is a bypass too.
// Ignored files are not excluded: nothing but the broker writes the
// worktree.
func reconcile(s *Session) ([]string, error) {
	recorded, err := recordedFiles(s.ID)
	if err != nil {
		return nil, err
	}
	byRoot, err := rootWritten(s.ID)
	if err != nil {
		return nil, err
	}
	out, err := gitRaw(s.Worktree, "ls-files", "-z", "--modified", "--deleted", "--others")
	if err != nil {
		return nil, err
	}
	candidates := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			candidates[p] = true
		}
	}
	for p := range recorded {
		candidates[p] = true
	}
	var bypass []string
	for p := range candidates {
		want, ok := recorded[p]
		if !ok {
			want = indexHash(s.Worktree, p)
		}
		if got := fileHash(filepath.Join(s.Worktree, p)); got != want && !byRoot[p][got] {
			bypass = append(bypass, p)
		}
	}
	sort.Strings(bypass)
	return bypass, nil
}

// indexHash is the SHA-256 of path as the worktree's index holds it, or ""
// when the index does not hold it.
func indexHash(worktree, path string) string {
	body, err := gitRaw(worktree, "cat-file", "blob", ":"+path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}
