package clippy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

type fakeBoard struct {
	text   string
	err    error
	called bool
}

func (f *fakeBoard) Copy(text string, stderr io.Writer) error {
	f.called = true
	f.text = text
	return f.err
}

func TestStdinIsCopiedAndNotPrinted(t *testing.T) {
	board := &fakeBoard{}
	var out, errb bytes.Buffer
	text := "line one\nline two\n"
	code := run(nil, &out, &errb, strings.NewReader(text), board)
	if code != 0 || out.String() != "copied\n" || errb.Len() != 0 {
		t.Fatalf("code %d out %q err %q", code, out.String(), errb.String())
	}
	if !board.called || board.text != text {
		t.Fatalf("clipboard %q called %v", board.text, board.called)
	}
	if strings.Contains(out.String()+errb.String(), "line one") {
		t.Fatal("printed the text")
	}
}

func TestArgumentsAreOneString(t *testing.T) {
	board := &fakeBoard{}
	var out, errb bytes.Buffer
	code := run([]string{"hello", "world"}, &out, &errb, strings.NewReader("ignored\n"), board)
	if code != 0 || board.text != "hello world" {
		t.Fatalf("code %d clipboard %q", code, board.text)
	}
}

func TestNewlineInsideAnArgumentIsKept(t *testing.T) {
	board := &fakeBoard{}
	var out, errb bytes.Buffer
	code := run([]string{"hello\nworld"}, &out, &errb, strings.NewReader(""), board)
	if code != 0 || board.text != "hello\nworld" {
		t.Fatalf("code %d clipboard %q", code, board.text)
	}
}

func TestEmptyTextIsRefused(t *testing.T) {
	board := &fakeBoard{}
	var out, errb bytes.Buffer
	code := run(nil, &out, &errb, strings.NewReader(""), board)
	if code != 2 || board.called || out.Len() != 0 {
		t.Fatalf("code %d called %v out %q", code, board.called, out.String())
	}
	if !strings.Contains(errb.String(), "usage: c3po clippy") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestMissingWLCopyDoesNotPrintTheText(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out, errb bytes.Buffer
	code := run(nil, &out, &errb, strings.NewReader("secret line\n"), WLCopy{})
	if code != 1 || errb.String() != "wl-copy is required.\n" || out.Len() != 0 {
		t.Fatalf("code %d out %q err %q", code, out.String(), errb.String())
	}
	if strings.Contains(errb.String(), "secret") {
		t.Fatal("printed the text")
	}
}

func TestCopyFailureDoesNotPrintTheText(t *testing.T) {
	board := &fakeBoard{err: errors.New("Unable to copy to the clipboard.")}
	var out, errb bytes.Buffer
	code := run([]string{"secret line"}, &out, &errb, strings.NewReader(""), board)
	if code != 1 || errb.String() != "Unable to copy to the clipboard.\n" || out.Len() != 0 {
		t.Fatalf("code %d out %q err %q", code, out.String(), errb.String())
	}
	if strings.Contains(errb.String(), "secret") {
		t.Fatal("printed the text")
	}
}

func TestReadErrorDoesNotPrintTheText(t *testing.T) {
	board := &fakeBoard{}
	var out, errb bytes.Buffer
	code := run(nil, &out, &errb, failReader{}, board)
	if code != 1 || board.called || out.Len() != 0 {
		t.Fatalf("code %d called %v out %q err %q", code, board.called, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "clippy: broken pipe") || strings.Contains(errb.String(), "secret") {
		t.Fatalf("stderr %q", errb.String())
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) {
	return 0, errors.New("broken pipe")
}

func TestTerminalWithNoTextPrintsHelp(t *testing.T) {
	board := &fakeBoard{}
	file, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	var out, errb bytes.Buffer
	code := run(nil, &out, &errb, file, board)
	if code != 0 || board.called || !strings.Contains(out.String(), "c3po clippy") {
		t.Fatalf("code %d called %v out %q", code, board.called, out.String())
	}
}

func TestHelpAndVersionDoNotCopy(t *testing.T) {
	board := &fakeBoard{}
	var out, errb bytes.Buffer
	code := run([]string{"help"}, &out, &errb, strings.NewReader("secret"), board)
	if code != 0 || board.called || !strings.Contains(out.String(), "c3po clippy") {
		t.Fatalf("help code %d called %v out %q", code, board.called, out.String())
	}
	out.Reset()
	code = run([]string{"version"}, &out, &errb, strings.NewReader("secret"), board)
	if code != 0 || board.called || !strings.HasPrefix(out.String(), "c3po ") {
		t.Fatalf("version code %d called %v out %q", code, board.called, out.String())
	}
}

func TestBrokerForwardsCopyAndKeepsLocalChecks(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "broker.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })

	var gotReq brokerwire.Request
	called := false
	go func() {
		_ = brokerwire.Serve(l, func(req brokerwire.Request, stdout, stderr io.Writer) int {
			called = true
			gotReq = req
			fmt.Fprintln(stdout, "copied")
			return 0
		})
	}()

	board := &fakeBoard{}
	var out, errb bytes.Buffer
	code := runWithBroker(nil, &out, &errb, strings.NewReader("line one\nline two\n"), board, sock)
	if code != 0 || out.String() != "copied\n" || errb.Len() != 0 {
		t.Fatalf("code %d out %q err %q", code, out.String(), errb.String())
	}
	if board.called || !called {
		t.Fatalf("board.called=%v broker called=%v", board.called, called)
	}
	if gotReq.Op != CopyOp || len(gotReq.Args) != 0 || string(gotReq.Stdin) != "line one\nline two\n" {
		t.Fatalf("req = %#v", gotReq)
	}

	// Empty text and help still resolve locally without dialing the broker.
	called = false
	out.Reset()
	errb.Reset()
	if code := runWithBroker(nil, &out, &errb, strings.NewReader(""), board, sock); code != 2 || called {
		t.Fatalf("empty code %d called %v", code, called)
	}
	if code := runWithBroker([]string{"help"}, &out, &errb, strings.NewReader(""), board, sock); code != 0 || called {
		t.Fatalf("help code %d called %v", code, called)
	}

	// Unreachable broker exits 1 and never prints the secret text.
	out.Reset()
	errb.Reset()
	badSock := filepath.Join(t.TempDir(), "missing.sock")
	if code := runWithBroker([]string{"secret payload"}, &out, &errb, strings.NewReader(""), board, badSock); code != 1 || out.Len() != 0 {
		t.Fatalf("unreachable code %d out %q err %q", code, out.String(), errb.String())
	}
	if strings.Contains(errb.String(), "secret") {
		t.Fatalf("stderr leaked text: %q", errb.String())
	}
}
