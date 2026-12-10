// Package brokerwire is what a process inside a harness sandbox sends to its
// Session's broker, and how the broker answers. A connection carries one
// request as a JSON line, then frames of output until a frame is done.
// The broker listens on one socket per Session, so the socket a request
// arrives on names the Session; the request does not.
package brokerwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
)

const (
	// SocketEnv names the broker socket inside a sandbox.
	SocketEnv = "C3PO_BROKER"
	// SessionEnv names the Session inside a sandbox.
	SessionEnv = "C3PO_SESSION"
	// RootSocketEnv names the broker of an unconfined root-session agent.
	// It answers that agent's peer commands, whoami among them; c3po ast
	// never sends a write there, since a root agent writes for itself.
	RootSocketEnv = "C3PO_ROOT_BROKER"
)

// Request is one thing a sandboxed process asks its broker to do.
type Request struct {
	Op    string   `json:"op"`
	Args  []string `json:"args,omitempty"`
	Dir   string   `json:"dir,omitempty"`
	Stdin []byte   `json:"stdin,omitempty"`
}

// Frame is output from the broker. The last frame is Done and carries the
// exit status.
type Frame struct {
	Stdout []byte `json:"stdout,omitempty"`
	Stderr []byte `json:"stderr,omitempty"`
	Done   bool   `json:"done,omitempty"`
	Code   int    `json:"code,omitempty"`
}

// Handler answers one request. It writes output to stdout and stderr and
// returns the exit status.
type Handler func(req Request, stdout, stderr io.Writer) int

// Socket is the broker socket this process was given, or "" outside a
// sandbox.
func Socket() string {
	return os.Getenv(SocketEnv)
}

// PeerSocket is the broker that answers this process's peer commands: the
// sandbox's broker, or a root-session agent's, or "".
func PeerSocket() string {
	if sock := Socket(); sock != "" {
		return sock
	}
	return os.Getenv(RootSocketEnv)
}

// Call sends req to the broker at socket and copies the broker's output to
// stdout and stderr. It returns the exit status the broker reports. An error
// means the broker gave no status: it could not be reached or it closed
// early.
func Call(socket string, req Request, stdout, stderr io.Writer) (int, error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return 1, fmt.Errorf("the broker at %s cannot be reached: %w", socket, err)
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return 1, fmt.Errorf("the broker at %s: %w", socket, err)
	}
	dec := json.NewDecoder(conn)
	for {
		var f Frame
		if err := dec.Decode(&f); err != nil {
			return 1, fmt.Errorf("the broker at %s closed before it answered: %w", socket, err)
		}
		_, _ = stdout.Write(f.Stdout)
		_, _ = stderr.Write(f.Stderr)
		if f.Done {
			return f.Code, nil
		}
	}
}

// Serve answers every connection on l with handle until l is closed.
func Serve(l net.Listener, handle Handler) error {
	for {
		conn, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}
		go serveConn(conn, handle)
	}
}

func serveConn(conn net.Conn, handle Handler) {
	defer conn.Close()
	var req Request
	if err := json.NewDecoder(conn).Decode(&req); err != nil {
		return
	}
	w := &frames{enc: json.NewEncoder(conn)}
	code := handle(req, stream{w, false}, stream{w, true})
	w.send(Frame{Done: true, Code: code})
}

// frames writes one frame at a time, so stdout and stderr from two
// goroutines do not interleave inside a frame.
type frames struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func (w *frames) send(f Frame) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.enc.Encode(f)
}

type stream struct {
	w      *frames
	stderr bool
}

func (s stream) Write(p []byte) (int, error) {
	data := append([]byte(nil), p...)
	if s.stderr {
		s.w.send(Frame{Stderr: data})
	} else {
		s.w.send(Frame{Stdout: data})
	}
	return len(p), nil
}
