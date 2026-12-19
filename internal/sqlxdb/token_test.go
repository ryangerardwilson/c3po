package sqlxdb

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAMissingDatabaseTokenAdoptsTheJSONFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SQLX_ROOT", t.TempDir())
	t.Setenv("C3PO_SQLX", "")
	dir := filepath.Join(home, ".local", "share", "c3po", "gmail", "tokens")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a@b.c.json")
	if err := os.WriteFile(path, []byte(`{"refresh_token":"r"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := ReadToken("gmail", path)
	if err != nil || string(raw) != `{"refresh_token":"r"}` {
		t.Fatalf("%s %v", raw, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	raw, err = ReadToken("gmail", path)
	if err != nil || string(raw) != `{"refresh_token":"r"}` {
		t.Fatalf("adopted %s %v", raw, err)
	}
}
