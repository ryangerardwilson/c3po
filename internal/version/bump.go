package version

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// MainFile and ASTFile hold the c3po Version literal, relative to the repo
// root. A repo of this shape has MainFile; c3po has both.
const (
	MainFile = "internal/version/version.go"
	ASTFile  = "ast/internal/version/version.go"
)

// versionFiles are the places a repo keeps its release version. A file that
// is absent, or that has no Version literal, is not one of them. c3po has
// the first two, r2d2 and tesseract the first, and nebula the last three.
var versionFiles = []string{
	MainFile,
	ASTFile,
	"internal/suite/suite.go",
	"internal/cli/cli.go",
	"s3/cli.go",
}

var (
	literalRe = regexp.MustCompile(`(?m)^\s*(?:var\s+|const\s+)?Version\s*=\s*"([^"]*)"`)
	plainRe   = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

// Bump moves the Version literal by level, which is patch, minor, or major,
// and returns the new version. A repo with only MainFile, such as r2d2, is
// bumped there. c3po has both files; they must already agree. It writes
// nothing when the level is not one of those, when no version file exists,
// when the literals differ or are not plain X.Y.Z, or when the tag v<new>
// already exists.
func Bump(root, level string) (string, error) {
	top := toplevel(root)
	var paths []string
	var srcs [][]byte
	var lits []string
	for _, rel := range versionFiles {
		p := filepath.Join(top, rel)
		src, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		lit, ok := literal(src)
		if !ok {
			continue
		}
		paths, srcs, lits = append(paths, p), append(srcs, src), append(lits, lit)
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("this repo has no version constant")
	}
	for _, lit := range lits[1:] {
		if lit != lits[0] {
			return "", fmt.Errorf("version literals disagree: %s and %s; make them agree first", lits[0], lit)
		}
	}
	v, ok := parse(lits[0])
	if !ok {
		return "", fmt.Errorf("version %q is not plain X.Y.Z", lits[0])
	}
	switch level {
	case "patch":
		v[2]++
	case "minor":
		v[1], v[2] = v[1]+1, 0
	case "major":
		v[0], v[1], v[2] = v[0]+1, 0, 0
	default:
		return "", fmt.Errorf("level %q is not patch, minor, or major", level)
	}
	next := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	if _, err := gitOut(top, "rev-parse", "-q", "--verify", "refs/tags/v"+next); err == nil {
		return "", fmt.Errorf("tag v%s already exists", next)
	}
	for i, p := range paths {
		if err := os.WriteFile(p, rewrite(srcs[i], next), 0o644); err != nil {
			return "", err
		}
	}
	return next, nil
}

// Check refuses a version that did not move. It is c3po version check,
// install.sh's gate, and the harness commit gate. A repo without a version
// file passes. When several exist they must agree and be plain X.Y.Z.
//
// With pending false (an install), the install is a release of the commit
// that is checked out. The worktree must be clean, untracked files
// included. The version must be greater than the highest vX.Y.Z tag unless
// that tag points at HEAD, which is the release itself. Otherwise HEAD's
// constant must differ from HEAD^'s. Last, HEAD must be on the branch's
// upstream; no upstream is not pushed.
//
// With pending true (a commit about to be made from the worktree), the
// worktree constant must differ from HEAD's whenever anything besides the
// version files changed.
func Check(root string, pending bool) error {
	top := toplevel(root)
	rels, lits, err := foundVersions(top)
	if err != nil || len(rels) == 0 {
		return err
	}
	cur := lits[0]
	for _, lit := range lits[1:] {
		if lit != cur {
			return refuse("version literals disagree: %s and %s; make them agree first", cur, lit)
		}
	}
	if _, ok := parse(cur); !ok {
		return refuse("version %q is not plain X.Y.Z", cur)
	}
	if !isRepo(top) {
		return nil
	}
	if pending {
		if !changedBesides(top, rels) {
			return nil
		}
		if head, ok := literalAt(top, "HEAD", rels[0]); ok && head == cur {
			return refuse("the commit changes files and %s stays %s", rels[0], cur)
		}
		return nil
	}
	status, err := gitOut(top, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return fmt.Errorf("git status: %w", err)
	}
	if status != "" {
		return unreleased("the worktree has uncommitted changes")
	}
	if err := moved(top, rels[0], cur); err != nil {
		return err
	}
	return pushed(top)
}

// moved refuses a clean HEAD whose version cur is not above the highest
// tag, unless that tag is HEAD, or that keeps HEAD^'s version.
func moved(top, rel, cur string) error {
	v, _ := parse(cur)
	if tag, tv, ok := highestTag(top); ok && !less(tv, v) {
		at, _ := gitOut(top, "rev-list", "-n", "1", tag)
		head, _ := gitOut(top, "rev-parse", "HEAD")
		if at != head {
			return refuse("version %s is not greater than tag %s", cur, tag)
		}
		return nil
	}
	head, okHead := literalAt(top, "HEAD", rel)
	parent, okParent := literalAt(top, "HEAD^", rel)
	if okHead && okParent && head == parent {
		return refuse("HEAD keeps version %s from HEAD^", head)
	}
	return nil
}

// pushed refuses HEAD unless the branch has an upstream that contains it.
func pushed(top string) error {
	up, err := gitOut(top, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil || up == "" {
		return unreleased("the branch has no upstream")
	}
	if _, err := gitOut(top, "merge-base", "--is-ancestor", "HEAD", "@{u}"); err != nil {
		return unreleased("HEAD is not on %s", up)
	}
	return nil
}

func refuse(format string, args ...any) error {
	return fmt.Errorf(format+"; run c3po version bump patch|minor|major", args...)
}

// unreleased is an install refusal that a bump does not fix.
func unreleased(format string, args ...any) error {
	return fmt.Errorf(format+"; an install is a release of a pushed commit, so commit and push first", args...)
}

func literal(src []byte) (string, bool) {
	m := literalRe.FindSubmatch(src)
	if m == nil {
		return "", false
	}
	return string(m[1]), true
}

func rewrite(src []byte, next string) []byte {
	loc := literalRe.FindSubmatchIndex(src)
	var out bytes.Buffer
	out.Write(src[:loc[2]])
	out.WriteString(next)
	out.Write(src[loc[3]:])
	return out.Bytes()
}

func parse(s string) ([3]int, bool) {
	var v [3]int
	m := plainRe.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func less(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// highestTag is the greatest vX.Y.Z tag.
func highestTag(top string) (string, [3]int, bool) {
	out, err := gitOut(top, "tag", "-l", "v*")
	if err != nil {
		return "", [3]int{}, false
	}
	var best string
	var bv [3]int
	for _, tag := range strings.Fields(out) {
		v, ok := parse(strings.TrimPrefix(tag, "v"))
		if ok && (best == "" || less(bv, v)) {
			best, bv = tag, v
		}
	}
	return best, bv, best != ""
}

// foundVersions reads every version file that exists and has a Version literal.
func foundVersions(top string) (rels, lits []string, err error) {
	for _, rel := range versionFiles {
		src, readErr := os.ReadFile(filepath.Join(top, rel))
		if errors.Is(readErr, os.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return nil, nil, readErr
		}
		lit, ok := literal(src)
		if !ok {
			continue
		}
		rels = append(rels, rel)
		lits = append(lits, lit)
	}
	return rels, lits, nil
}

// literalAt is rel's Version literal at rev.
func literalAt(top, rev, rel string) (string, bool) {
	out, err := gitOut(top, "show", rev+":"+rel)
	if err != nil {
		return "", false
	}
	return literal([]byte(out))
}

// changedBesides reports whether the worktree changes any path other than
// the version files.
func changedBesides(top string, versionRels []string) bool {
	out, err := gitOut(top, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return true
	}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		if f[0] == 'R' || f[0] == 'C' {
			i++
		}
		p := f[3:]
		skip := false
		for _, rel := range versionRels {
			if p == rel {
				skip = true
			}
		}
		if !skip {
			return true
		}
	}
	return false
}

func isRepo(dir string) bool {
	_, err := gitOut(dir, "rev-parse", "--git-dir")
	return err == nil
}

func toplevel(dir string) string {
	if top, err := gitOut(dir, "rev-parse", "--show-toplevel"); err == nil && top != "" {
		return top
	}
	return dir
}

// gitOut runs git in dir. A GIT_DIR or similar from a hook would point git
// at another repo, so those are dropped.
func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(gitScoped, name) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.Output()
	return strings.TrimRight(string(out), "\n"), err
}

var gitScoped = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY",
	"GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_ALTERNATE_OBJECT_DIRECTORIES"}
