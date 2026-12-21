package hook

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// createTools write a whole file. Aimed at a path that does not exist they
// are a create, which cannot clobber anything, so they are allowed.
var createTools = map[string]bool{
	"write": true, "writefile": true, "writetofile": true, "create": true, "createorupdatefile": true,
}

// readTools read one file and may bound it with offset/limit.
var readTools = map[string]bool{
	"read": true, "readfile": true, "view": true, "viewfile": true,
}

// read judges a host file read the way c3po ast read does: a text file longer
// than max_read_lines needs a limit of at most max_read_lines.
func (j *judge) read(input map[string]any, cwd string) (Decision, error) {
	target := targetPath(input, cwd)
	if target == "" || !j.cfg.Enforcement.DenyWholeFileRead {
		return allow(), nil
	}
	max := j.cfg.Enforcement.MaxReadLines
	if readBounded(input, max) {
		return allow(), nil
	}
	n, text := textLines(target)
	if !text || n <= max {
		return allow(), nil
	}
	repo, enforced, err := j.enforced(target)
	if err != nil || !enforced {
		return allow(), err
	}
	start := 1
	if off, ok := intField(input, "offset"); ok && off > 1 {
		start = off
	}
	end := start + max - 1
	if end > n {
		end = n
	}
	return deny(fmt.Sprintf("enforced workspace %s: %s has %d lines, over max_read_lines %d. Pass limit <= %d to Read, or run: c3po ast read %s --lines %d-%d",
		repo, filepath.Base(target), n, max, max, j.pathArg(repo, target, cwd), start, end)), nil
}

func readBounded(input map[string]any, max int) bool {
	if limit, ok := intField(input, "limit"); ok && limit > 0 && limit <= max {
		return true
	}
	if end, ok := intField(input, "EndLine"); ok && end > 0 {
		start := 1
		if s, ok := intField(input, "StartLine"); ok && s > 0 {
			start = s
		}
		if end >= start && end-start+1 <= max {
			return true
		}
	}
	return false
}

// patchSources names every way to hand c3po ast patch its text.
const patchSources = "The old text may come from --old-file <f> instead of --old; the new text from --new-file <f> or --stdin" +
	" (feed a quoted heredoc, <<'EOF', so the shell leaves its body alone) instead of --new; --all replaces every occurrence."

// fileDenyReason names the c3po ast command that makes the same change.
func (j *judge) fileDenyReason(repo, target, tool, cwd string) string {
	p := j.pathArg(repo, target, cwd)
	head := "enforced workspace " + repo + ": " + tool + " is denied here. "
	st, err := os.Stat(target)
	switch {
	case err != nil:
		return head + "To create the file run: c3po ast create " + p + " --expect-absent --parents --stdin"
	case !st.Mode().IsRegular():
		return head + "Use c3po ast patch/create/move/delete on the files inside it."
	}
	sum, err := hashFile(target)
	if err != nil {
		sum = "<sha from c3po ast hash " + p + ">"
	}
	switch normalizeTool(tool) {
	case "delete", "deletefile":
		return head + "Run: c3po ast delete " + p + " --expect-hash " + sum
	}
	return head + "Run: c3po ast patch " + p + " --expect-hash " + sum + " --old <text> --new <text>. " + patchSources +
		" Several files at once: c3po ast apply --from-file <manifest.json|git diff>."
}

// pathArg is how an c3po ast command started from cwd should name target:
// relative to the repository when cwd is in it, otherwise absolute.
func (j *judge) pathArg(repo, target, cwd string) string {
	if j.override == "" {
		if r, ok := repoFor(cwd); !ok || r != repo {
			return target
		}
	}
	rel, err := filepath.Rel(repo, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return target
	}
	// c3po ast refuses a relative path that names a file both at the root
	// and under cwd, so such a target is given absolute.
	if other := filepath.Join(cwd, rel); other != target {
		if _, err := os.Lstat(other); err == nil {
			return target
		}
	}
	return filepath.ToSlash(rel)
}

// textLines counts the lines of a regular text file. It reports false for a
// missing, non-regular, or binary file.
func textLines(path string) (int, bool) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return 0, false
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
		return 0, false
	}
	n := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n, true
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// intField reads a numeric tool input that may arrive as a JSON number or string.
func intField(m map[string]any, key string) (int, bool) {
	switch v := m[key].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	}
	return 0, false
}
