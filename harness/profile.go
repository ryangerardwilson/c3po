package harness

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Profile is what the launcher knows about one agent. Paths starting with ~/
// are under the login home.
type Profile struct {
	Name string
	// Binary is the agent's program. A bare name is looked up on PATH,
	// skipping the c3po shims.
	Binary string
	// State is the agent's own state: writable inside the sandbox.
	State []string
	// Locked are settings files and skills inside State that stay
	// read-only inside the sandbox.
	Locked []string
	// Credentials are the environment variables the launcher fills from
	// the agent's vault through nebula crypt load. No other variable from
	// the vault reaches the agent.
	Credentials []string
	// Endpoints are the model endpoints the agent calls.
	Endpoints []string
	// Resume is the command that resumes one of the agent's sessions.
	Resume string
	// Hooks are the agent's native hooks. They only fail early and name
	// the c3po command; the sandbox is the enforcement. Codex and Grok
	// Build list none: whether they take a pre-tool hook is not verified.
	Hooks []string
	// Vault is the 1Password vault holding the agent's logins. Empty
	// means the agent starts with no credentials.
	Vault string
}

// Profiles are Claude Code, Codex, and Grok Build. The settings files are
// the ones tesseract tool writes from outside the sandbox.
func Profiles() map[string]Profile {
	return map[string]Profile{
		"claude": {
			Name: "claude", Binary: "claude",
			State:       []string{"~/.claude", "~/.claude.json"},
			Locked:      []string{"~/.claude/settings.json", "~/.claude/keybindings.json", "~/.claude/skills", "~/.claude/plugins"},
			Credentials: []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"},
			Endpoints:   []string{"https://api.anthropic.com"},
			Resume:      "claude --resume <session-id>",
			Hooks:       []string{"PreToolUse: c3po ast hook"},
		},
		"codex": {
			Name: "codex", Binary: "codex",
			State:       []string{"~/.codex"},
			Locked:      []string{"~/.codex/config.toml", "~/.codex/skills", "~/.codex/plugins"},
			Credentials: []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
			Endpoints:   []string{"https://api.openai.com"},
			Resume:      "codex resume <thread_id>",
		},
		"grok": {
			Name: "grok", Binary: "grok",
			State:       []string{"~/.grok"},
			Locked:      []string{"~/.grok/config.toml", "~/.grok/pager.toml", "~/.grok/skills", "~/.grok/installed-plugins"},
			Credentials: []string{"XAI_API_KEY", "GROK_API_KEY"},
			Endpoints:   []string{"https://api.x.ai"},
			Resume:      "grok --resume <session-id>",
		},
	}
}

// Limits bound child Sessions and the Sessions a Session asks for on other
// repos. Depth is how many generations below the top-level Session, FanOut
// how many children and tasks one Session may have, and Budget how many
// child and delegated Sessions one Task may have. The operator writes the
// numbers under [spawn] (depth 2, fanout 8, budget 16); none is built in, so
// a missing [spawn] or a limit that is zero refuses every spawn and task.
type Limits struct {
	Depth  int `toml:"depth"`
	FanOut int `toml:"fanout"`
	Budget int `toml:"budget"`
}

func (l Limits) set() bool {
	return l.Depth > 0 && l.FanOut > 0 && l.Budget > 0
}

// Config is ~/.config/c3po/harness/config.toml. Every field may be absent.
type Config struct {
	// Crypt is the nebula binary that runs crypt load. Default nebula.
	Crypt string `toml:"crypt"`
	// Nebula is the nebula binary for sql and tunnel names. Default nebula.
	Nebula string `toml:"nebula"`
	// Checks run, confined, in a Session's worktree when it closes and on
	// a merged result.
	Checks []string               `toml:"checks"`
	Spawn  Limits                 `toml:"spawn"`
	Agents map[string]agentConfig `toml:"agents"`
	// Tasks are the repos a Session may ask the broker to open a Session
	// on, and the agents it may run there.
	Tasks []taskConfig `toml:"task"`
}

// taskConfig is one [[task]] entry.
type taskConfig struct {
	Repo   string   `toml:"repo"`
	Agents []string `toml:"agents"`
}

type agentConfig struct {
	Binary      string   `toml:"binary"`
	Vault       string   `toml:"vault"`
	State       []string `toml:"state"`
	Locked      []string `toml:"locked"`
	Credentials []string `toml:"credentials"`
}

// ConfigPath is the harness config file.
func ConfigPath(home string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "c3po", "harness", "config.toml")
}

// LoadConfig reads path. A missing file is the empty Config.
func LoadConfig(path string) (Config, error) {
	var cfg Config
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Profile is the named agent's profile with the config applied and ~/
// expanded under home.
func (c Config) Profile(name, home string) (Profile, bool) {
	p, ok := Profiles()[name]
	if !ok {
		return Profile{}, false
	}
	if a, ok := c.Agents[name]; ok {
		p.Binary = or(a.Binary, p.Binary)
		p.Vault = a.Vault
		p.State = orList(a.State, p.State)
		p.Locked = orList(a.Locked, p.Locked)
		p.Credentials = orList(a.Credentials, p.Credentials)
	}
	p.State = expandAll(p.State, home)
	p.Locked = expandAll(p.Locked, home)
	return p, true
}

func or(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

func orList(v, fallback []string) []string {
	if len(v) > 0 {
		return v
	}
	return fallback
}

func expandAll(paths []string, home string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = expand(p, home)
	}
	return out
}

func expand(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// othersState is the state of every agent but agent, hidden from its
// Sessions so another agent's login is out of reach. A path that is, holds,
// or sits inside agent's own state stays visible.
func (c Config) othersState(agent, home string) []string {
	own, _ := c.Profile(agent, home)
	var out []string
	for name := range Profiles() {
		if name == agent {
			continue
		}
		p, _ := c.Profile(name, home)
		for _, path := range p.State {
			if !overlaps(own.State, path) {
				out = append(out, path)
			}
		}
	}
	return out
}

func overlaps(roots []string, path string) bool {
	for _, root := range roots {
		if within(root, path) || within(path, root) {
			return true
		}
	}
	return false
}

// allCredentials is every credential variable of every profile, so no
// agent inherits another agent's login from the launcher's environment.
func (c Config) allCredentials(home string) []string {
	var out []string
	for name := range Profiles() {
		p, _ := c.Profile(name, home)
		out = append(out, p.Credentials...)
	}
	return out
}
