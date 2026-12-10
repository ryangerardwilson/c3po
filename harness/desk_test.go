package harness

import (
	"os"
	"path/filepath"
	"testing"
)

// The OCR program is named tesseract and often sits ahead of this harness
// on PATH. Startup must bind the pane's peer through the harness binary.
func TestTesseractBinarySkipsTheOCRProgram(t *testing.T) {
	ocr := t.TempDir()
	app := t.TempDir()
	if err := os.WriteFile(filepath.Join(ocr, "tesseract"), []byte("#!/bin/sh\necho usage >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "tesseract"), []byte("#!/bin/sh\nif [ \"$1\" = version ]; then echo 1.2.3; exit 0; fi\necho wrong >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := tesseractBinary(ocr + string(os.PathListSeparator) + app)
	if err != nil || got != filepath.Join(app, "tesseract") {
		t.Fatalf("resolved %s %v", got, err)
	}
	if _, err := tesseractBinary(ocr); err == nil {
		t.Fatal("resolved the OCR program")
	}
}
