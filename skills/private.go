package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A private skill is a set of objects in nebula s3, never in git or sql:
// s3://skills/private/<name>/<path in the skill directory>.
const (
	privateBucket = "skills"
	privatePrefix = "private/"
)

// keyPart is one segment of an object key that nebula s3 accepts.
var keyPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// savePrivate puts every file under r.Path at s3://skills/private/<name>/
// with the existing nebula s3 commands, making the bucket first when nebula
// s3 list does not name it, and then deletes the skill's objects the
// directory no longer has. It reads and writes no checkout, so --repo is not
// used. Result.Objects holds the lines nebula printed.
func savePrivate(r Request) (Result, error) {
	files, err := skillFiles(r.Path)
	if err != nil {
		return Result{}, err
	}
	bin, err := s3Bin()
	if err != nil {
		return Result{}, err
	}
	if err := ensureBucket(bin); err != nil {
		return Result{}, err
	}
	base := privatePrefix + r.Name + "/"
	var res Result
	kept := map[string]bool{}
	for _, rel := range files {
		out, err := nebula(bin, "s3", "put", filepath.Join(r.Path, filepath.FromSlash(rel)), objectURI(base+rel))
		if err != nil {
			return res, err
		}
		res.Objects = append(res.Objects, out)
		kept[base+rel] = true
	}
	stale, err := privateKeys(bin, base)
	if err != nil {
		return res, err
	}
	for _, key := range stale {
		if kept[key] {
			continue
		}
		out, err := nebula(bin, "s3", "delete", objectURI(key))
		if err != nil {
			return res, err
		}
		res.Objects = append(res.Objects, out)
	}
	return res, nil
}

func objectURI(key string) string {
	return "s3://" + privateBucket + "/" + key
}

// skillFiles lists the regular files under dir as slash paths, skipping
// .git, and refuses a path nebula s3 would not take before anything is put.
func skillFiles(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("--path %s is not a directory", dir)
	}
	var files []string
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		for _, part := range strings.Split(rel, "/") {
			if !keyPart.MatchString(part) {
				return fmt.Errorf("%s cannot be an object key: letters, digits, dots, hyphens, and underscores", rel)
			}
		}
		files = append(files, rel)
		return nil
	})
	if err == nil && len(files) == 0 {
		err = fmt.Errorf("--path %s holds no file", dir)
	}
	return files, err
}

// s3Bin is NEBULA_BIN or nebula on PATH. A test binary is refused unless
// S3_ROOT points nebula s3 at a local directory, so a test never reaches
// the live host.
func s3Bin() (string, error) {
	if testing.Testing() && os.Getenv("S3_ROOT") == "" {
		return "", errors.New("a test saves a private skill only with S3_ROOT set; nothing was written")
	}
	if bin := os.Getenv("NEBULA_BIN"); bin != "" {
		return bin, nil
	}
	bin, err := exec.LookPath("nebula")
	if err != nil {
		return "", errors.New("nebula is not on PATH; nothing was written")
	}
	return bin, nil
}

// ensureBucket runs nebula s3 make bucket skills when nebula s3 list does
// not name the bucket.
func ensureBucket(bin string) error {
	out, err := nebula(bin, "s3", "list")
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(out) {
		if name == privateBucket {
			return nil
		}
	}
	_, err = nebula(bin, "s3", "make", "bucket", privateBucket)
	return err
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
