package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListIDsAndTrash(t *testing.T) {
	var trashed string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth %s", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/messages":
			w.Write([]byte(`{"messages":[{"id":"a"},{"id":"b"}],"nextPageToken":""}`))
		case "/messages/batchModify":
			trashed = r.URL.Path
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Base: srv.URL, Access: func() (string, error) { return "tok", nil }}
	ids, err := c.ListIDs("from:clickup.com")
	if err != nil || len(ids) != 2 || ids[0] != "a" {
		t.Fatalf("%v %v", ids, err)
	}
	n, err := c.TrashIDs(ids)
	if err != nil || n != 2 || trashed == "" {
		t.Fatalf("trash %d %v %s", n, err, trashed)
	}
}

func TestCreateDraftPostsDrafts(t *testing.T) {
	var method, path string
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/messages/send" {
			t.Error("draft posted to send")
		}
		if r.URL.Path != "/drafts" {
			http.NotFound(w, r)
			return
		}
		method, path = r.Method, r.URL.Path
		body, _ = io.ReadAll(r.Body)
		w.Write([]byte(`{"id":"d1","message":{"id":"m1","threadId":"t1"}}`))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Base: srv.URL, Access: func() (string, error) { return "tok", nil }}
	id, msg, thread, err := c.CreateDraft([]byte("hello"))
	if err != nil || id != "d1" || msg != "m1" || thread != "t1" {
		t.Fatalf("draft %s %s %s %v", id, msg, thread, err)
	}
	if method != http.MethodPost || path != "/drafts" || !bytes.Contains(body, []byte(`"raw"`)) {
		t.Fatalf("request %s %s %s", method, path, body)
	}
}
