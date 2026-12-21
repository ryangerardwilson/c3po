package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAPrivateSavePublishesTheDiscoveryCopy(t *testing.T) {
	store(t)
	dir := draft(t, "notes", "Keep notes.\n")
	if code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", dir); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	body, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".agents", "skills", "notes", "SKILL.md"))
	if err != nil || string(body) != skillBody("notes", "Keep notes.\n") {
		t.Fatalf("discovery copy %q %v", body, err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".agents", "skills", "notes", agentsMarker)); err != nil {
		t.Fatal(err)
	}
}

func TestAnUnmarkedDiscoveryDirectoryIsNotOverwritten(t *testing.T) {
	store(t)
	dir := filepath.Join(os.Getenv("HOME"), ".agents", "skills", "notes")
	write(t, filepath.Join(dir, "SKILL.md"), "leave me\n")
	code, out := c3po("save", "--tier", "private", "--name", "notes", "--path", draft(t, "notes", "new\n"))
	if code != 1 || out == "" {
		t.Fatalf("%d %s", code, out)
	}
	body, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil || string(body) != "leave me\n" {
		t.Fatalf("unmarked copy %q %v", body, err)
	}
}

func TestSyncPublishesStoresAndDropsAStaleCopy(t *testing.T) {
	repo, _ := checkout(t)
	store(t)
	if code, out := c3po("save", "--tier", "private", "--name", "root", "--path", draft(t, "root", "home\n")); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	stale := filepath.Join(os.Getenv("HOME"), ".agents", "skills", "old")
	write(t, filepath.Join(stale, "SKILL.md"), "old\n")
	write(t, filepath.Join(stale, agentsMarker), "")
	keep := filepath.Join(os.Getenv("HOME"), ".agents", "skills", "omarchy")
	write(t, filepath.Join(keep, "SKILL.md"), "omarchy\n")
	if code, out := c3po("sync", "--repo", repo); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	for _, name := range []string{"alpha", "root"} {
		if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".agents", "skills", name, "SKILL.md")); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale copy stayed")
	}
	body, err := os.ReadFile(filepath.Join(keep, "SKILL.md"))
	if err != nil || string(body) != "omarchy\n" {
		t.Fatalf("unmarked skill %q %v", body, err)
	}
}

func TestAnAgentCannotSyncSkills(t *testing.T) {
	repo, _ := checkout(t)
	store(t)
	t.Setenv("C3PO_ACTOR", "agent")
	if code, out := c3po("sync", "--repo", repo); code != 1 || out == "" {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".agents", "skills", "alpha")); !os.IsNotExist(err) {
		t.Fatal("agent sync published a skill")
	}
}
