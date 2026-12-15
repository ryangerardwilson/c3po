package pass

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The map prints each credential's name, orgs, and repos, and nothing
// else.
func TestMapPrintsNamesOrgsAndRepos(t *testing.T) {
	isolate(t)
	t.Setenv("C3PO_BROKER", "")
	home := os.Getenv("HOME")
	path := MapPath(home)
	if path != filepath.Join(home, ".config", "c3po", "github.toml") {
		t.Fatalf("path %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "[[credential]]\nname = \"GH_PERSONAL_PAT\"\norgs = [\"wiom-labs\"]\nrepos = [\"wiom-labs/monorepo\"]\n\n" +
		"[[credential]]\nname = \"GH_WIOM_PAT\"\norgs = [\"wiom-tech\"]\nrepos = [\"wiom-tech/genie-belief\"]\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if rc := Run([]string{"map"}, &out, &errb); rc != 0 {
		t.Fatalf("rc %d %s", rc, errb.String())
	}
	want := "GH_PERSONAL_PAT\torgs: wiom-labs\trepos: wiom-labs/monorepo\nGH_WIOM_PAT\torgs: wiom-tech\trepos: wiom-tech/genie-belief\n"
	if out.String() != want {
		t.Fatalf("map %q", out.String())
	}
}

// No map exits 0 with one line naming the path; a map that does not parse,
// one with a token key, and one with a nameless credential exit 1.
func TestMapMissingAndMalformed(t *testing.T) {
	isolate(t)
	t.Setenv("C3PO_BROKER", "")
	path := filepath.Join(t.TempDir(), "github.toml")
	var out, errb bytes.Buffer
	if rc := PrintMap(path, &out, &errb); rc != 0 || strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "no credential map has been written") || !strings.Contains(out.String(), path) {
		t.Fatalf("missing: %d %q", rc, out.String())
	}
	for _, body := range []string{"[[credential]\n", "[[credential]]\nname = \"GH\"\ntoken = \"x\"\n", "[[credential]]\norgs = [\"o\"]\n"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errb.Reset()
		if rc := PrintMap(path, &out, &errb); rc != 1 || out.Len() != 0 {
			t.Fatalf("%q: %d %q %q", body, rc, out.String(), errb.String())
		}
	}
}
