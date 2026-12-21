// Package skills is c3po skills, the one write path for skills. r2d2 skills
// is the operator's screen and calls it; r2d2 runs no git for a write. A
// public skill lives in the skills repository checkout the caller names
// with --repo, under plugins/r2d2-skills/skills/<name>. Each write commits
// only that skill's paths as the owner and pushes main. A private skill is
// one file, the object s3://skills/private/<name>/SKILL.md in nebula s3,
// saved, listed, read, removed, and renamed with the existing nebula s3
// commands; a private write never reads or writes the checkout. An agent
// caller (C3PO_ACTOR=agent, which every harness sandbox sets) is refused
// every subcommand.
package skills

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	skillRoot  = "plugins/r2d2-skills/skills"
	branch     = "main"
	authorName = "Ryan Gerard Wilson"
	authorMail = "98247320+ryangerardwilson@users.noreply.github.com"
)

var namePat = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

var (
	// ErrAgent refuses an agent caller.
	ErrAgent = errors.New("an agent cannot write a skill; skills are changed by the operator through r2d2 skills")
	// ErrPrivateStore refuses a promote without --path: promote does not
	// read the private skill store.
	ErrPrivateStore = errors.New("promote does not read the private skill store")
	// ErrPrivateOnly refuses list or get of a public skill, which is a
	// directory in the checkout.
	ErrPrivateOnly = errors.New("list and get read only --tier private; a public skill is a directory in the checkout")
)

// Request is one skill operation.
type Request struct {
	Tier string // public or private
	Name string
	To   string // the new name, for rename
	Path string // the skill's directory, for save and promote; the file get writes
	Repo string // the skills repository checkout
	// Apply makes promote write; without it promote prints the diff only.
	Apply bool
}

// Result is what a write did.
type Result struct {
	Message string // the commit subject, or "" when there was nothing to commit
	Pushed  bool
	// Objects holds what nebula s3 printed for a private write or get, one
	// line per object.
	Objects []string
}

// Save writes the directory at r.Path as the public skill r.Name, commits it
// as Add or Update <name>, and pushes main. A save that changes nothing
// commits and pushes nothing. A private save puts the directory's one
// SKILL.md in nebula s3 instead; see savePrivate.
func Save(r Request) (Result, error) {
	if err := check(r, r.Name); err != nil {
		return Result{}, err
	}
	if r.Tier == "private" {
		return savePrivate(r)
	}
	if err := checkSkillFile(filepath.Join(r.Path, "SKILL.md")); err != nil {
		return Result{}, err
	}
	rel := skillPath(r.Name)
	message := "Update " + r.Name
	if !inHead(r.Repo, rel) {
		message = "Add " + r.Name
	}
	if err := replaceDir(r.Path, filepath.Join(r.Repo, rel)); err != nil {
		return Result{}, err
	}
	res, err := commitAndPush(r.Repo, message, rel)
	return withPublish(res, err, func() error { return publishPublic(r.Repo, r.Name) })
}

// Remove deletes the public skill r.Name, commits Remove <name>, and pushes.
// A private remove deletes s3://skills/private/<name>/SKILL.md.
func Remove(r Request) (Result, error) {
	if err := check(r, r.Name); err != nil {
		return Result{}, err
	}
	if r.Tier == "private" {
		return removePrivate(r)
	}
	rel := skillPath(r.Name)
	if _, err := os.Lstat(filepath.Join(r.Repo, rel)); err != nil {
		return Result{}, fmt.Errorf("there is no skill %s", r.Name)
	}
	if err := os.RemoveAll(filepath.Join(r.Repo, rel)); err != nil {
		return Result{}, err
	}
	res, err := commitAndPush(r.Repo, "Remove "+r.Name, rel)
	return withPublish(res, err, func() error { return unpublish(r.Name) })
}

// Rename moves the public skill r.Name to r.To, commits Rename <from> to
// <to> with both paths, and pushes. A name already taken is refused. A
// private rename copies the object to the new name and deletes the old one.
func Rename(r Request) (Result, error) {
	if err := check(r, r.Name); err != nil {
		return Result{}, err
	}
	if !namePat.MatchString(r.To) {
		return Result{}, fmt.Errorf("%q is not a skill name", r.To)
	}
	if r.Tier == "private" {
		return renamePrivate(r)
	}
	from, to := skillPath(r.Name), skillPath(r.To)
	if _, err := os.Lstat(filepath.Join(r.Repo, to)); err == nil {
		return Result{}, fmt.Errorf("%s already exists", r.To)
	}
	if _, err := os.Lstat(filepath.Join(r.Repo, from)); err != nil {
		return Result{}, fmt.Errorf("there is no skill %s", r.Name)
	}
	if err := os.Rename(filepath.Join(r.Repo, from), filepath.Join(r.Repo, to)); err != nil {
		return Result{}, err
	}
	res, err := commitAndPush(r.Repo, "Rename "+r.Name+" to "+r.To, from, to)
	return withPublish(res, err, func() error {
		if err := unpublish(r.Name); err != nil {
			return err
		}
		return publishPublic(r.Repo, r.To)
	})
}

// Promote prints the diff that publishing the private skill r.Name would
// make, and writes nothing. With r.Apply it then saves it as public and
// commits Promote <name>. The private skill's files come from r.Path;
// promote does not read nebula s3.
func Promote(r Request, diff io.Writer) (Result, error) {
	r.Tier = "public"
	if err := check(r, r.Name); err != nil {
		return Result{}, err
	}
	if r.Path == "" {
		return Result{}, fmt.Errorf("%w; pass --path with the private skill's directory", ErrPrivateStore)
	}
	rel := skillPath(r.Name)
	if err := writeDiff(diff, filepath.Join(r.Repo, rel), r.Path, rel); err != nil {
		return Result{}, err
	}
	if !r.Apply {
		return Result{}, nil
	}
	if err := checkSkillFile(filepath.Join(r.Path, "SKILL.md")); err != nil {
		return Result{}, err
	}
	if err := replaceDir(r.Path, filepath.Join(r.Repo, rel)); err != nil {
		return Result{}, err
	}
	res, err := commitAndPush(r.Repo, "Promote "+r.Name, rel)
	return withPublish(res, err, func() error { return publishPublic(r.Repo, r.Name) })
}

// check refuses an agent, a bad tier or name, and, for the public tier, a
// checkout that is not on main. A private write never looks at --repo. It
// runs before anything is written.
func check(r Request, name string) error {
	if os.Getenv("C3PO_ACTOR") == "agent" {
		return ErrAgent
	}
	if r.Tier != "public" && r.Tier != "private" {
		return fmt.Errorf("--tier is public or private, not %q", r.Tier)
	}
	if !namePat.MatchString(name) {
		return fmt.Errorf("%q is not a skill name: lowercase letters, digits, and hyphens", name)
	}
	if r.Tier == "private" {
		return nil
	}
	if r.Repo == "" {
		return errors.New("--repo names the skills repository checkout")
	}
	head, err := git(r.Repo, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil || head != branch {
		return fmt.Errorf("%s is not on %s; nothing was written", r.Repo, branch)
	}
	return nil
}

func skillPath(name string) string {
	return skillRoot + "/" + name
}

func inHead(repo, rel string) bool {
	_, err := git(repo, "cat-file", "-e", "HEAD:"+rel)
	return err == nil
}

// commitAndPush commits only paths as the owner and pushes main to
// origin/main. Nothing to commit pushes nothing. A failed push keeps the
// commit.
func commitAndPush(repo, message string, paths ...string) (Result, error) {
	if _, err := git(repo, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return Result{}, err
	}
	if _, err := git(repo, append([]string{"diff", "--cached", "--quiet", "--"}, paths...)...); err == nil {
		return Result{}, nil
	}
	if _, err := git(repo, append([]string{"commit", "--quiet", "-m", message, "--"}, paths...)...); err != nil {
		return Result{}, err
	}
	if _, err := git(repo, "push", "--quiet", "origin", branch+":"+branch); err != nil {
		return Result{Message: message}, fmt.Errorf("%s was committed; the push failed: %w", message, err)
	}
	return Result{Message: message, Pushed: true}, nil
}

// replaceDir makes dst a copy of src. When src is dst nothing moves.
func replaceDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("--path %s is not a directory", src)
	}
	if a, b := realPath(src), realPath(dst); a == b {
		return nil
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return copyDir(src, dst)
}

func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir() && d.Name() == ".git":
			return filepath.SkipDir
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case !d.Type().IsRegular():
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, body, info.Mode().Perm())
	})
}

// writeDiff prints the diff from the public copy at old (absent for a new
// skill) to the directory at new, labelled with the path in the repository.
func writeDiff(w io.Writer, old, new, label string) error {
	tmp, err := os.MkdirTemp("", "c3po-skill-diff-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	a, b := filepath.Join(tmp, "a"), filepath.Join(tmp, "b")
	if err := os.MkdirAll(a, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(old); err == nil {
		if err := copyDir(old, a); err != nil {
			return err
		}
	}
	if err := copyDir(new, b); err != nil {
		return err
	}
	cmd := exec.Command("git", "diff", "--no-index", "--no-color", "--src-prefix=a/"+label+"/", "--dst-prefix=b/"+label+"/", "a", "b")
	cmd.Dir = tmp
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	text := strings.ReplaceAll(out.String(), "a/"+label+"/a/", "a/"+label+"/")
	text = strings.ReplaceAll(text, "b/"+label+"/b/", "b/"+label+"/")
	_, _ = io.WriteString(w, text)
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return err
	}
	return nil
}

// git runs git in dir as the owner, with prompts off, and returns trimmed
// output.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME="+authorName, "GIT_AUTHOR_EMAIL="+authorMail,
		"GIT_COMMITTER_NAME="+authorName, "GIT_COMMITTER_EMAIL="+authorMail)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("git %s: %s", args[0], text)
	}
	return text, nil
}
