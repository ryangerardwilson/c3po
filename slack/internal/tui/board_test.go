package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTesseract puts a tesseract on PATH that logs its argv and prints an
// empty desk, and returns the log path.
func fakeTesseract(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "argv.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logPath + "\n" +
		"case \"$2\" in show|read) echo '{\"workspaces\":[]}';; esac\n"
	if err := os.WriteFile(filepath.Join(dir, "tesseract"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return logPath
}

// The desk is tesseract slack: every call passes slack before its own argv.
func TestDeskRunsTesseractSlack(t *testing.T) {
	logPath := fakeTesseract(t)
	if _, err := runShow(); err != nil {
		t.Fatalf("show: %v", err)
	}
	if _, err := runRead("1", "D1:1.2"); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := runDesk(openWait, "open", "1", "D1:1.2"); err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := runSync(); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "slack show\nslack read 1 D1:1.2\nslack open 1 D1:1.2\nslack refresh\n"
	if string(log) != want {
		t.Fatalf("argv = %q, want %q", log, want)
	}
}

func TestDeskWithoutTesseractIsUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := runShow(); err == nil || !strings.Contains(err.Error(), "desk unavailable") {
		t.Fatalf("show err = %v", err)
	}
	if _, err := deskOutput(readWait, "read", "1", "D1:1.2"); err == nil || err.Error() != "desk unavailable" {
		t.Fatalf("read err = %v", err)
	}
	if err := runSync(); err == nil || err.Error() != "desk unavailable" {
		t.Fatalf("refresh err = %v", err)
	}
}
