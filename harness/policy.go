package harness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// Host is what the launcher reads about the machine, outside the sandbox.
type Host struct {
	Home        string
	UID         int
	RuntimeDir  string // XDG_RUNTIME_DIR
	TmuxTmpDir  string // TMUX_TMPDIR, or /tmp
	SSHAuthSock string
	TokenFile   string // OP_SERVICE_ACCOUNT_TOKEN_FILE
	SigningKey  string // git config user.signingkey, when it is a file
}

// HostFromEnv reads the Host from this process and the global git config.
func HostFromEnv() Host {
	home, _ := os.UserHomeDir()
	h := Host{
		Home:        home,
		UID:         os.Getuid(),
		RuntimeDir:  os.Getenv("XDG_RUNTIME_DIR"),
		TmuxTmpDir:  or(os.Getenv("TMUX_TMPDIR"), "/tmp"),
		SSHAuthSock: os.Getenv("SSH_AUTH_SOCK"),
		TokenFile:   os.Getenv("OP_SERVICE_ACCOUNT_TOKEN_FILE"),
	}
	if out, err := exec.Command("git", "config", "--global", "--get", "user.signingkey").Output(); err == nil {
		h.SigningKey = expand(strings.TrimSpace(string(out)), home)
	}
	return h
}

// Hidden is every path a sandbox may not read or connect to: the 1Password
// token and the 1Password CLI's state, the gh login, SSH and GnuPG keys and the git
// signing key, AWS credentials, ~/.netrc, the Chromium, Chrome, and Firefox
// profiles, c3po's sqlite file, and the tmux, systemd user bus, D-Bus,
// Docker, SSH agent, and Wayland sockets. Only the sandbox loses them; the
// broker's git and gh run with the operator's environment.
func (h Host) Hidden() []string {
	paths := []string{
		filepath.Join(h.Home, ".ssh"),
		filepath.Join(h.Home, ".gnupg"),
		filepath.Join(h.Home, ".config", "op"),
		filepath.Join(h.Home, ".config", "gh"),
		filepath.Join(h.Home, ".config", "c3po", "pass"),
		filepath.Join(h.Home, ".aws"),
		filepath.Join(h.Home, ".netrc"),
		filepath.Join(h.Home, ".config", "chromium"),
		filepath.Join(h.Home, ".config", "google-chrome"),
		filepath.Join(h.Home, ".mozilla"),
		filepath.Join(h.TmuxTmpDir, fmt.Sprintf("tmux-%d", h.UID)),
		"/run/docker.sock",
		"/run/dbus/system_bus_socket",
	}
	for _, p := range []string{h.SSHAuthSock, h.TokenFile} {
		if p != "" {
			paths = append(paths, p)
		}
	}
	if h.SigningKey != "" && filepath.IsAbs(h.SigningKey) {
		paths = append(paths, h.SigningKey, strings.TrimSuffix(h.SigningKey, ".pub"))
	}
	if h.RuntimeDir != "" {
		for _, name := range []string{"bus", "docker.sock", "gnupg", "keyring", "gcr", "ssh-agent", "systemd", "tmux-" + fmt.Sprint(h.UID)} {
			paths = append(paths, filepath.Join(h.RuntimeDir, name))
		}
		db := filepath.Join(h.RuntimeDir, "c3po", "c3po.sqlite")
		paths = append(paths, db, db+"-wal", db+"-shm")
		wayland, _ := filepath.Glob(filepath.Join(h.RuntimeDir, "wayland-*"))
		paths = append(paths, wayland...)
	}
	return paths
}

// devices are the device files a sandbox may write.
var devices = []string{"/dev/null", "/dev/zero", "/dev/full", "/dev/random", "/dev/urandom", "/dev/tty", "/dev/ptmx", "/dev/pts"}

// writable is every path the Session's agent may write: its scratch and
// build directories, the agent's own state, and what its parent granted.
func (s *Session) writable() []string {
	out := []string{s.Scratch, s.Build}
	out = append(out, s.profile.State...)
	return append(out, s.Extra...)
}

// policy is the Session's sandbox. The worktree, other repos, and other
// Sessions are read-only because nothing grants a write there. Besides the
// Host's secrets, others hides the other agents' state.
func (s *Session) policy(h Host, others []string) landlock.Policy {
	return landlock.Policy{
		Writable: s.writable(),
		Locked:   s.profile.Locked,
		Hidden:   append(h.Hidden(), others...),
		Sockets:  []string{filepath.Dir(s.Socket)},
		Devices:  devices,
	}
}

// scratchEnv and worktreeEnv name a Session's scratch directory and
// worktree, as absolute paths, in its agent's environment.
const (
	scratchEnv  = "C3PO_SCRATCH"
	worktreeEnv = "C3PO_WORKTREE"
)

// strippedEnv never reaches a sandbox: escape sockets and the 1Password
// token.
var strippedEnv = []string{
	"SSH_AUTH_SOCK", "SSH_AGENT_PID", "DBUS_SESSION_BUS_ADDRESS", "DBUS_SYSTEM_BUS_ADDRESS",
	"WAYLAND_DISPLAY", "DISPLAY", "TMUX", "DOCKER_HOST", "GPG_AGENT_INFO",
}

// agentEnv is base without escape sockets, the token, an AWS credential,
// or any agent's credentials, plus the Session's variables and this agent's credentials.
// Temporary files and caches go to the scratch and build directories, and
// the Session's shims come first on PATH. C3PO_SCRATCH and C3PO_WORKTREE
// name the Session's directories. mise's state and bun's package cache go
// to the build directory, since ~/.local/state and ~/.bun are not writable;
// HOME and XDG_STATE_HOME stay the operator's. BASH_ENV and ENV name the bin's
// path file, so a script whose shell put ~/.local/bin first still runs the
// shims.
func (s *Session) agentEnv(base, strip, creds []string) []string {
	drop := map[string]bool{}
	for _, list := range [][]string{strippedEnv, tokenVars, awsCredentialEnv, strip} {
		for _, name := range list {
			drop[name] = true
		}
	}
	for _, name := range []string{brokerwire.SessionEnv, brokerwire.SocketEnv, "C3PO_ACTOR", "TMPDIR", "XDG_CACHE_HOME", "GOCACHE", "PATH", "BASH_ENV", "ENV",
		scratchEnv, worktreeEnv, "MISE_STATE_DIR", "BUN_INSTALL_CACHE_DIR"} {
		drop[name] = true
	}
	path := s.bin()
	var out []string
	for _, kv := range base {
		name, value, _ := strings.Cut(kv, "=")
		if name == "PATH" && value != "" {
			path += ":" + value
		}
		if !drop[name] {
			out = append(out, kv)
		}
	}
	out = append(out,
		brokerwire.SessionEnv+"="+s.ID,
		brokerwire.SocketEnv+"="+s.Socket,
		"C3PO_ACTOR=agent",
		"PATH="+path,
		"BASH_ENV="+filepath.Join(s.bin(), pathFile),
		"ENV="+filepath.Join(s.bin(), pathFile),
		"TMPDIR="+filepath.Join(s.Scratch, "tmp"),
		"XDG_CACHE_HOME="+filepath.Join(s.Build, "cache"),
		"GOCACHE="+filepath.Join(s.Build, "go-build"),
		scratchEnv+"="+s.Scratch,
		worktreeEnv+"="+s.Worktree,
		"MISE_STATE_DIR="+filepath.Join(s.Build, "mise-state"),
		"BUN_INSTALL_CACHE_DIR="+filepath.Join(s.Build, "bun-cache"),
	)
	return append(out, creds...)
}
