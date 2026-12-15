package pass

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// MapOp is the broker operation c3po pass map asks for inside a Session.
const MapOp = "passmap"

// Credential is one [[credential]] in the credential map: a credential
// name in the vault, and the GitHub orgs and repos it reaches. The map
// holds names only, never a secret.
type Credential struct {
	Name  string   `toml:"name"`
	Orgs  []string `toml:"orgs"`
	Repos []string `toml:"repos"`
}

// MapPath is the credential map, github.toml beside the pass directory:
// $XDG_CONFIG_HOME/c3po/github.toml when that is absolute, otherwise under
// home's .config.
func MapPath(home string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "c3po", "github.toml")
}

// LoadMap reads the credential map at path. ok is false when there is no
// file. A file that does not parse, a credential with no name, and a key
// other than name, orgs, and repos are errors, so a secret written into
// the map is refused rather than carried.
func LoadMap(path string) ([]Credential, bool, error) {
	var m struct {
		Credential []Credential `toml:"credential"`
	}
	meta, err := toml.DecodeFile(path, &m)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	if extra := meta.Undecoded(); len(extra) > 0 {
		return nil, true, fmt.Errorf("%s: %s is not name, orgs, or repos", path, extra[0])
	}
	for i, c := range m.Credential {
		if strings.TrimSpace(c.Name) == "" {
			return nil, true, fmt.Errorf("%s: credential %d has no name", path, i+1)
		}
	}
	return m.Credential, true, nil
}

// PrintMap prints the credential map at path, one line per credential:
// the name, the orgs, and the repos, tab-separated, "-" for none. A
// missing map prints one line naming the path and exits 0; a malformed
// one exits 1. It reads no secret.
func PrintMap(path string, stdout, stderr io.Writer) int {
	creds, ok, err := LoadMap(path)
	if err != nil {
		fmt.Fprintln(stderr, "c3po pass map:", err)
		return 1
	}
	if !ok {
		fmt.Fprintf(stdout, "no credential map has been written; write %s\n", path)
		return 0
	}
	for _, c := range creds {
		fmt.Fprintf(stdout, "%s\torgs: %s\trepos: %s\n", c.Name, list(c.Orgs), list(c.Repos))
	}
	return 0
}

func list(items []string) string {
	if len(items) == 0 {
		return "-"
	}
	return strings.Join(items, ", ")
}

// mapCommand is c3po pass map. Inside a Session the broker reads the
// operator's map, so the Session needs no file open; outside it reads the
// operator's own.
func mapCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: c3po pass map")
		return 2
	}
	if sock := brokerwire.Socket(); sock != "" {
		code, err := brokerwire.Call(sock, brokerwire.Request{Op: MapOp}, stdout, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
		}
		return code
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(stderr, "c3po pass map:", err)
		return 1
	}
	return PrintMap(MapPath(home), stdout, stderr)
}
