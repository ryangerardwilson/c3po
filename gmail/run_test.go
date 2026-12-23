package gmail

import (
	"bytes"
	"io"
	"net"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

func TestRunWithBrokerForwardsGmailCommands(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "broker.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	var got brokerwire.Request
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = brokerwire.Serve(l, func(req brokerwire.Request, stdout, _ io.Writer) int {
			got = req
			_, _ = io.WriteString(stdout, "sent message_id=m1 thread_id=t1\n")
			return 0
		})
	}()

	var out, errBuf bytes.Buffer
	args := []string{"1", "send", "to", "boss", "subject", "Hi", "body", "Hello"}
	code := runWithBroker(args, &out, &errBuf, sock)
	_ = l.Close()
	<-done

	if code != 0 || errBuf.Len() != 0 {
		t.Fatalf("code=%d err=%q out=%q", code, errBuf.String(), out.String())
	}
	if got.Op != BrokerOp || !reflect.DeepEqual(got.Args, args) || got.Dir == "" {
		t.Fatalf("got req = %+v", got)
	}
	if !strings.Contains(out.String(), "sent message_id=m1") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
}

func TestRunWithBrokerKeepsHelpAndVersionLocal(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"version"}} {
		var out, errBuf bytes.Buffer
		code := runWithBroker(args, &out, &errBuf, "/nonexistent/broker.sock")
		if code != 0 || errBuf.Len() != 0 || out.Len() == 0 {
			t.Fatalf("args=%v code=%d err=%q out=%q", args, code, errBuf.String(), out.String())
		}
	}
}
