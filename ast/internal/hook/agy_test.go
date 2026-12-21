package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/ast/internal/config"
)

func TestAgyPreToolUseDeniesEditAndShellWriteInEnforcedRepo(t *testing.T) {
	repo := makeEnforcedRepo(t)
	cfg := config.Default()
	cfg.ThresholdLOC = 1

	// 1. edit_file on existing tracked file -> Agy deny JSON with patch command
	in := bytes.NewBufferString(`{"hookEventName":"PreToolUse","cwd":` + jsonQuote(repo) + `,"toolCall":{"id":"t1","name":"edit_file","args":{"Path":"` + filepath.Join(repo, "a.go") + `","Target":"x","Replacement":"y"}}}`)
	var out bytes.Buffer
	if err := Run(in, &out, cfg, repo, ""); err != nil {
		t.Fatalf("Run edit_file: %v", err)
	}
	var dec struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	if dec.Decision != "deny" || !strings.Contains(dec.Reason, "c3po ast patch") {
		t.Fatalf("edit_file decision = %+v", dec)
	}

	// 2. run_command shell redirect -> deny
	out.Reset()
	in = bytes.NewBufferString(`{"hookEventName":"PreToolUse","cwd":` + jsonQuote(repo) + `,"toolCall":{"id":"t2","name":"run_command","args":{"CommandLine":"echo hi > a.go"}}}`)
	if err := Run(in, &out, cfg, repo, ""); err != nil {
		t.Fatalf("Run run_command: %v", err)
	}
	dec.Decision, dec.Reason = "", ""
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	if dec.Decision != "deny" {
		t.Fatalf("run_command redirect decision = %+v", dec)
	}

	// 3. write_file of new file -> allow
	out.Reset()
	in = bytes.NewBufferString(`{"hookEventName":"PreToolUse","cwd":` + jsonQuote(repo) + `,"toolCall":{"id":"t3","name":"write_file","args":{"Path":"` + filepath.Join(repo, "fresh.go") + `","Content":"package p\nfunc ok() {}\n"}}}`)
	if err := Run(in, &out, cfg, repo, ""); err != nil {
		t.Fatalf("Run write_file: %v", err)
	}
	dec.Decision, dec.Reason = "", ""
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	if dec.Decision != "allow" {
		t.Fatalf("write_file new file decision = %+v", dec)
	}

	// 4. read_file bounded with StartLine/EndLine <= max_read_lines -> allow
	big := filepath.Join(repo, "big.go")
	if err := os.WriteFile(big, []byte("package p\n"+strings.Repeat("// line\n", 250)), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	in = bytes.NewBufferString(`{"hookEventName":"PreToolUse","cwd":` + jsonQuote(repo) + `,"toolCall":{"id":"t4","name":"read_file","args":{"Path":"` + big + `","StartLine":1,"EndLine":50}}}`)
	if err := Run(in, &out, cfg, repo, ""); err != nil {
		t.Fatalf("Run read_file bounded: %v", err)
	}
	dec.Decision, dec.Reason = "", ""
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	if dec.Decision != "allow" {
		t.Fatalf("bounded read_file decision = %+v", dec)
	}

	// 5. read_file unbounded on >200 line file -> deny
	out.Reset()
	in = bytes.NewBufferString(`{"hookEventName":"PreToolUse","cwd":` + jsonQuote(repo) + `,"toolCall":{"id":"t5","name":"read_file","args":{"Path":"` + big + `"}}}`)
	if err := Run(in, &out, cfg, repo, ""); err != nil {
		t.Fatalf("Run read_file unbounded: %v", err)
	}
	dec.Decision, dec.Reason = "", ""
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	if dec.Decision != "deny" || !strings.Contains(dec.Reason, "c3po ast read") {
		t.Fatalf("unbounded read_file decision = %+v", dec)
	}
}

func makeEnforcedRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package p\nfunc x() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
