package clippy

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWLCopySendsTextOnStdin(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "clipboard")
	script := "#!/usr/bin/env bash\nset -euo pipefail\nprintf '%s' \"$#\" > \"$CLIP_ARGC\"\ncat > \"$CLIP_OUT\"\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("CLIP_OUT", out)
	t.Setenv("CLIP_ARGC", filepath.Join(dir, "argc"))
	if err := (WLCopy{}).Copy("line one\nline two\n", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	argc, _ := os.ReadFile(filepath.Join(dir, "argc"))
	if string(got) != "line one\nline two\n" || string(argc) != "0" {
		t.Fatalf("clipboard = %q argc = %q", got, argc)
	}
}

func TestWLCopyIsRequired(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := (WLCopy{}).Copy("secret line", &bytes.Buffer{})
	if err == nil || err.Error() != "wl-copy is required." {
		t.Fatalf("err = %v", err)
	}
}

func TestWLCopyFailureHidesTheText(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\ncat >/dev/null\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	var errb bytes.Buffer
	err := (WLCopy{}).Copy("secret line", &errb)
	if err == nil || err.Error() != "Unable to copy to the clipboard." {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(errb.String(), "secret") {
		t.Fatalf("stderr printed the text: %q", errb.String())
	}
}

func TestWLCopyReturnsWhileTheServerStaysOpen(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "clipboard")
	pidfile := filepath.Join(dir, "server")
	script := "#!/bin/sh\nset -eu\ncat > \"$CLIP_OUT\"\ntrap '' HUP\nsleep 30 &\necho $! > \"$CLIP_PID\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("CLIP_OUT", out)
	t.Setenv("CLIP_PID", pidfile)
	t.Cleanup(func() {
		raw, err := os.ReadFile(pidfile)
		if err != nil {
			return
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			return
		}
		proc, err := os.FindProcess(pid)
		if err != nil {
			return
		}
		_ = proc.Kill()
	})
	done := make(chan error, 1)
	go func() {
		done <- (WLCopy{}).Copy("line one\nline two\n", &bytes.Buffer{})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("copy stayed blocked while the clipboard server held stderr")
	}
	got, _ := os.ReadFile(out)
	if string(got) != "line one\nline two\n" {
		t.Fatalf("clipboard = %q", got)
	}
}

func listenWayland(t *testing.T, dir, name string) {
	t.Helper()
	l, err := net.Listen("unix", filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
}

func TestWLCopyDiscoversLiveWaylandSocketWhenUnsetOrStale(t *testing.T) {
	runDir := t.TempDir()
	// A lock file and a dead socket file must be skipped in favor of wayland-1.
	if err := os.WriteFile(filepath.Join(runDir, "wayland-0.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dead, err := net.Listen("unix", filepath.Join(runDir, "wayland-0"))
	if err != nil {
		t.Fatal(err)
	}
	_ = dead.Close()
	listenWayland(t, runDir, "wayland-1")

	binDir := t.TempDir()
	seenDisplay := filepath.Join(binDir, "display")
	script := "#!/bin/sh\nprintf '%s' \"${WAYLAND_DISPLAY:-}\" > \"$CLIP_DISPLAY\"\ncat >/dev/null\n"
	bin := filepath.Join(binDir, "wl-copy")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// Unset WAYLAND_DISPLAY discovers wayland-1.
	env := []string{"PATH=" + binDir + ":/usr/bin:/bin", "XDG_RUNTIME_DIR=" + runDir, "CLIP_DISPLAY=" + seenDisplay}
	if err := (WLCopy{Bin: bin, Env: env}).Copy("hello", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(seenDisplay); string(got) != "wayland-1" {
		t.Fatalf("unset WAYLAND_DISPLAY resolved to %q, want wayland-1", got)
	}

	// Stale WAYLAND_DISPLAY=wayland-0 is replaced with live wayland-1.
	staleEnv := append(env, "WAYLAND_DISPLAY=wayland-0")
	if err := (WLCopy{Bin: bin, Env: staleEnv}).Copy("hello", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(seenDisplay); string(got) != "wayland-1" {
		t.Fatalf("stale WAYLAND_DISPLAY resolved to %q, want wayland-1", got)
	}

	// Synthetic WAYLAND_DISPLAY with no live sockets in XDG_RUNTIME_DIR is kept intact.
	emptyRun := t.TempDir()
	synthEnv := []string{"PATH=" + binDir + ":/usr/bin:/bin", "XDG_RUNTIME_DIR=" + emptyRun, "WAYLAND_DISPLAY=wayland-test", "CLIP_DISPLAY=" + seenDisplay}
	if err := (WLCopy{Bin: bin, Env: synthEnv}).Copy("hello", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(seenDisplay); string(got) != "wayland-test" {
		t.Fatalf("synthetic WAYLAND_DISPLAY became %q, want wayland-test", got)
	}
}

func TestWLCopyServerSurvivesCallerProcessGroupKill(t *testing.T) {
	if os.Getenv("CLIPPY_SUBPROC_TEST") == "1" {
		if err := (WLCopy{Bin: os.Getenv("CLIP_BIN")}).Copy("hello", &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	pidfile := filepath.Join(dir, "server.pid")
	script := "#!/bin/sh\nset -eu\ncat >/dev/null\nsleep 30 </dev/null >/dev/null 2>&1 &\necho $! > \"$CLIP_PID\"\nexit 0\n"
	bin := filepath.Join(dir, "wl-copy")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestWLCopyServerSurvivesCallerProcessGroupKill$")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(os.Environ(), "CLIPPY_SUBPROC_TEST=1", "CLIP_BIN="+bin, "CLIP_PID="+pidfile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("subproc failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatalf("read server pid: %v", err)
	}
	serverPID, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("parse server pid %q: %v", raw, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(serverPID, syscall.SIGKILL) })

	// Simulate an agent CLI reaping the tool call's entire process group.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	time.Sleep(50 * time.Millisecond)

	if err := syscall.Kill(serverPID, 0); err != nil {
		t.Fatalf("wl-copy background server (pid %d) was killed by caller process-group reap: %v", serverPID, err)
	}
}
