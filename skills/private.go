package skills

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// A private skill is one object in nebula s3, never in git or sql:
// s3://skills/private/<name>/SKILL.md. It has no other file.
const (
	privateBucket = "skills"
	privatePrefix = "private/"
	skillFile     = "SKILL.md"
)

// savePrivate puts the one SKILL.md in r.Path at
// s3://skills/private/<name>/SKILL.md with the existing nebula s3 commands,
// making the bucket first when nebula s3 list does not name it, and then
// deletes any other object under the skill's prefix. A directory holding
// any other file is refused before anything is put. It reads and writes no
// checkout, so --repo is not used. Result.Objects holds the lines nebula
// printed.
func savePrivate(r Request) (Result, error) {
	file, err := privateFile(r.Path)
	if err != nil {
		return Result{}, err
	}
	if err := checkSkillFile(file); err != nil {
		return Result{}, err
	}
	bin, err := s3Bin()
	if err != nil {
		return Result{}, err
	}
	if err := ensureBucket(bin); err != nil {
		return Result{}, err
	}
	var res Result
	out, err := nebula(bin, "s3", "put", file, objectURI(privateKey(r.Name)))
	if err != nil {
		return res, err
	}
	res.Objects = append(res.Objects, out)
	stale, err := privateKeys(bin, privatePrefix+r.Name+"/")
	if err != nil {
		return res, err
	}
	for _, key := range stale {
		if key == privateKey(r.Name) {
			continue
		}
		out, err := nebula(bin, "s3", "delete", objectURI(key))
		if err != nil {
			return res, err
		}
		res.Objects = append(res.Objects, out)
	}
	return withPublish(res, nil, func() error { return publishPrivate(r.Name, file) })
}

// removePrivate deletes s3://skills/private/<name>/SKILL.md.
func removePrivate(r Request) (Result, error) {
	bin, err := s3Bin()
	if err != nil {
		return Result{}, err
	}
	names, err := privateNames(bin)
	if err != nil {
		return Result{}, err
	}
	if !has(names, r.Name) {
		return Result{}, fmt.Errorf("there is no private skill %s", r.Name)
	}
	out, err := nebula(bin, "s3", "delete", objectURI(privateKey(r.Name)))
	if err != nil {
		return Result{}, err
	}
	return withPublish(Result{Objects: []string{out}}, nil, func() error { return unpublish(r.Name) })
}

// renamePrivate copies the private skill r.Name to r.To and then deletes
// the old object. A name already taken is refused.
func renamePrivate(r Request) (Result, error) {
	bin, err := s3Bin()
	if err != nil {
		return Result{}, err
	}
	names, err := privateNames(bin)
	if err != nil {
		return Result{}, err
	}
	if has(names, r.To) {
		return Result{}, fmt.Errorf("%s already exists", r.To)
	}
	if !has(names, r.Name) {
		return Result{}, fmt.Errorf("there is no private skill %s", r.Name)
	}
	var res Result
	out, err := nebula(bin, "s3", "copy", objectURI(privateKey(r.Name)), objectURI(privateKey(r.To)))
	if err != nil {
		return res, err
	}
	res.Objects = append(res.Objects, out)
	out, err = nebula(bin, "s3", "delete", objectURI(privateKey(r.Name)))
	if err != nil {
		return res, err
	}
	res.Objects = append(res.Objects, out)
	return withPublish(res, nil, func() error {
		if err := unpublish(r.Name); err != nil {
			return err
		}
		return publishStoredPrivate(r.To)
	})
}

// List returns the names of the private skills, sorted: each name that has
// s3://skills/private/<name>/SKILL.md. A missing bucket lists none.
func List(r Request) ([]string, error) {
	if err := checkRead(r); err != nil {
		return nil, err
	}
	bin, err := s3Bin()
	if err != nil {
		return nil, err
	}
	return privateNames(bin)
}

// Get writes the private skill r.Name, its one SKILL.md, to the file at
// r.Path.
func Get(r Request) (Result, error) {
	if err := checkRead(r); err != nil {
		return Result{}, err
	}
	if !namePat.MatchString(r.Name) {
		return Result{}, fmt.Errorf("%q is not a skill name: lowercase letters, digits, and hyphens", r.Name)
	}
	if r.Path == "" {
		return Result{}, errors.New("--path names the file to write")
	}
	bin, err := s3Bin()
	if err != nil {
		return Result{}, err
	}
	names, err := privateNames(bin)
	if err != nil {
		return Result{}, err
	}
	if !has(names, r.Name) {
		return Result{}, fmt.Errorf("there is no private skill %s", r.Name)
	}
	out, err := nebula(bin, "s3", "get", objectURI(privateKey(r.Name)), r.Path)
	if err != nil {
		return Result{}, err
	}
	return Result{Objects: []string{out}}, nil
}

// checkRead refuses an agent and any tier but private, for list and get.
func checkRead(r Request) error {
	if os.Getenv("C3PO_ACTOR") == "agent" {
		return ErrAgent
	}
	if r.Tier != "private" {
		return ErrPrivateOnly
	}
	return nil
}

func privateKey(name string) string {
	return privatePrefix + name + "/" + skillFile
}

func objectURI(key string) string {
	return "s3://" + privateBucket + "/" + key
}

func has(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// privateFile is dir/SKILL.md when that is the only entry in dir. Any other
// file or directory is refused before anything is put.
func privateFile(dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("--path %s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	found := false
	for _, entry := range entries {
		if entry.Name() != skillFile || !entry.Type().IsRegular() {
			return "", fmt.Errorf("a private skill is one file, SKILL.md; %s also holds %s, so nothing was put", dir, entry.Name())
		}
		found = true
	}
	if !found {
		return "", fmt.Errorf("--path %s holds no SKILL.md", dir)
	}
	return filepath.Join(dir, skillFile), nil
}

// s3Bin is NEBULA_BIN or nebula on PATH. A test binary is refused unless
// S3_ROOT points nebula s3 at a local directory, so a test never reaches
// the live host.
func s3Bin() (string, error) {
	if testing.Testing() && os.Getenv("S3_ROOT") == "" {
		return "", errors.New("a test reaches the private skill store only with S3_ROOT set; nothing was read or written")
	}
	if bin := os.Getenv("NEBULA_BIN"); bin != "" {
		return bin, nil
	}
	bin, err := exec.LookPath("nebula")
	if err != nil {
		return "", errors.New("nebula is not on PATH; nothing was read or written")
	}
	return bin, nil
}

// hasBucket is whether nebula s3 list names the bucket skills.
func hasBucket(bin string) (bool, error) {
	out, err := nebula(bin, "s3", "list")
	if err != nil {
		return false, err
	}
	for _, name := range strings.Fields(out) {
		if name == privateBucket {
			return true, nil
		}
	}
	return false, nil
}

// ensureBucket runs nebula s3 make bucket skills when nebula s3 list does
// not name the bucket.
func ensureBucket(bin string) error {
	ok, err := hasBucket(bin)
	if err != nil || ok {
		return err
	}
	_, err = nebula(bin, "s3", "make", "bucket", privateBucket)
	return err
}

// privateNames lists each name with a private/<name>/SKILL.md object,
// sorted. A missing bucket lists none.
func privateNames(bin string) ([]string, error) {
	ok, err := hasBucket(bin)
	if err != nil || !ok {
		return nil, err
	}
	keys, err := privateKeys(bin, privatePrefix)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, key := range keys {
		name, file, ok := strings.Cut(strings.TrimPrefix(key, privatePrefix), "/")
		if ok && file == skillFile {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// privateKeys lists the keys under base. nebula s3 list prints one
// "<size> <key>" line per object, matching the prefix as text.
func privateKeys(bin, base string) ([]string, error) {
	out, err := nebula(bin, "s3", "list", objectURI(base))
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, line := range strings.Split(out, "\n") {
		_, key, ok := strings.Cut(line, " ")
		if ok && strings.HasPrefix(key, base) {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

// nebula runs one nebula command and returns its trimmed stdout. A failure
// names the command and what nebula printed.
func nebula(bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(errb.String())
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("nebula %s: %s", strings.Join(args, " "), text)
	}
	return strings.TrimSpace(out.String()), nil
}
