package harness

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// tokenVars are never placed in an agent's environment, whatever a vault
// holds: the 1Password service account token stays on the broker side.
var tokenVars = []string{"OP_SERVICE_ACCOUNT_TOKEN", "OP_SERVICE_ACCOUNT_TOKEN_FILE"}

const cryptWait = 60 * time.Second

// loadCredentials runs crypt load for the profile's vault, with stdout a pipe
// and not a terminal, and returns NAME=value for each of the profile's
// credential variables the vault holds. Nothing is written to disk. An empty
// vault means no credentials.
func loadCredentials(crypt string, p Profile) ([]string, error) {
	if p.Vault == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), cryptWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, crypt, "crypt", "load", p.Vault)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s crypt load %s: %s", crypt, p.Vault, msg)
	}
	vars := parseExports(stdout.String())
	var out []string
	for _, name := range p.Credentials {
		if value, ok := vars[name]; ok && !isTokenVar(name) {
			out = append(out, name+"="+value)
		}
	}
	return out, nil
}

func isTokenVar(name string) bool {
	for _, t := range tokenVars {
		if name == t {
			return true
		}
	}
	return false
}

// parseExports reads `export NAME='value'` lines as nebula crypt load prints
// them. A value is single-quoted shell, with '\” for a quote.
func parseExports(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		name, raw, ok := strings.Cut(line, "=")
		if !ok || !isIdent(name) {
			continue
		}
		if value, ok := unquote(raw); ok {
			out[name] = value
		}
	}
	return out
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		letter := r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// unquote reads shell words made of single-quoted runs, \' escapes, and
// bare characters.
func unquote(raw string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; c {
		case '\'':
			end := strings.IndexByte(raw[i+1:], '\'')
			if end < 0 {
				return "", false
			}
			b.WriteString(raw[i+1 : i+1+end])
			i += end + 1
		case '\\':
			if i+1 < len(raw) {
				b.WriteByte(raw[i+1])
				i++
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}
