package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// trustGrokFolder records folder in Grok's folder-trust store. The launcher
// writes it before Grok starts. Once the sandbox is on, ~/.grok cannot gain
// a file, because the locked settings sit in that directory, and Grok saves
// trust by creating one.
func trustGrokFolder(home, folder string) error {
	if !filepath.IsAbs(folder) {
		return fmt.Errorf("%s is not an absolute path", folder)
	}
	dir := filepath.Join(home, ".grok")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "trusted_folders.toml")
	body, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	header := "[folders." + tomlBasic(folder) + "]"
	if strings.Contains(string(body), header) {
		return nil
	}
	var b strings.Builder
	if len(body) > 0 && !strings.HasSuffix(string(body), "\n") {
		b.WriteByte('\n')
	}
	if len(body) > 0 {
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "%s\ntrusted = true\ndecided_at = %d\n", header, time.Now().Unix())
	next := append(append([]byte{}, body...), b.String()...)
	return writeTrust(path, next)
}

func writeTrust(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".trusted_folders.*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// tomlBasic quotes s as a TOML basic string.
func tomlBasic(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
