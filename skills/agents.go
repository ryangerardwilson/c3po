package skills

import (
	"fmt"
	"os"
	"path/filepath"
)

// agentsMarker names a discovery copy c3po published. Sync removes only a
// directory that holds this marker, so an unmarked skill already in
// ~/.agents/skills is left alone.
const agentsMarker = ".c3po-agents"

// agentsRoot is ~/.agents/skills, the folder agents scan from the home
// directory. The stores stay the source of truth; this copy is derived.
func agentsRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agents", "skills"), nil
}

// agentsDir is the discovery copy of one skill.
func agentsDir(name string) (string, error) {
	root, err := agentsRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, name), nil
}

// publishPublic copies the public skill directory into the discovery folder.
func publishPublic(repo, name string) error {
	return publishCopy(name, filepath.Join(repo, skillPath(name)))
}

// publishPrivate writes the private skill's one SKILL.md into the discovery
// folder.
func publishPrivate(name, file string) error {
	body, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	dir, err := readyAgentsDir(name)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, skillFile), body, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, agentsMarker), nil, 0o644)
}

// publishCopy replaces the discovery copy with the files in src and marks it.
func publishCopy(name, src string) error {
	dir, err := readyAgentsDir(name)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := copyDir(src, dir); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, agentsMarker), nil, 0o644)
}

// readyAgentsDir refuses an existing discovery directory that c3po did not
// publish. A missing directory is fine.
func readyAgentsDir(name string) (string, error) {
	dir, err := agentsDir(name)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory; nothing under ~/.agents/skills was changed", dir)
	}
	if _, err := os.Lstat(filepath.Join(dir, agentsMarker)); err != nil {
		return "", fmt.Errorf("%s is not a skill c3po published; nothing under ~/.agents/skills was changed", dir)
	}
	return dir, nil
}

// unpublish removes the discovery copy when c3po published it. A missing
// copy is already gone. An unmarked directory is left alone.
func unpublish(name string) error {
	dir, err := agentsDir(name)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(dir, agentsMarker)); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.RemoveAll(dir)
}

// withPublish runs publish after a store write that got as far as a commit
// or a private put. A publish failure is returned when the store write
// itself succeeded. The store write is not rolled back.
func withPublish(res Result, err error, publish func() error) (Result, error) {
	if err != nil && res.Message == "" && len(res.Objects) == 0 {
		return res, err
	}
	if pubErr := publish(); pubErr != nil && err == nil {
		return res, pubErr
	}
	return res, err
}

// Sync rebuilds every discovery copy from the public checkout and the
// private store, then removes a marked copy whose skill is in neither.
func Sync(r Request) error {
	if os.Getenv("C3PO_ACTOR") == "agent" {
		return ErrAgent
	}
	if r.Repo == "" {
		return fmt.Errorf("--repo names the skills repository checkout")
	}
	public, err := publicNames(r.Repo)
	if err != nil {
		return err
	}
	private, err := List(Request{Tier: "private"})
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, name := range public {
		if err := publishPublic(r.Repo, name); err != nil {
			return err
		}
		keep[name] = true
	}
	for _, name := range private {
		if keep[name] {
			return fmt.Errorf("%s is both public and private", name)
		}
		if err := publishStoredPrivate(name); err != nil {
			return err
		}
		keep[name] = true
	}
	return dropStale(keep)
}

// publishStoredPrivate fetches one private skill and publishes it.
func publishStoredPrivate(name string) error {
	dir, err := os.MkdirTemp("", "c3po-skill-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, skillFile)
	if _, err := Get(Request{Tier: "private", Name: name, Path: path}); err != nil {
		return err
	}
	return publishPrivate(name, path)
}

// publicNames lists checkout directories that hold a SKILL.md.
func publicNames(repo string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(repo, skillRoot))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() || !namePat.MatchString(entry.Name()) {
			continue
		}
		skill := filepath.Join(repo, skillRoot, entry.Name(), skillFile)
		if _, err := os.Stat(skill); err == nil {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// dropStale removes marked discovery copies whose names are not in keep.
func dropStale(keep map[string]bool) error {
	root, err := agentsRoot()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || keep[entry.Name()] {
			continue
		}
		if err := unpublish(entry.Name()); err != nil {
			return err
		}
	}
	return nil
}
