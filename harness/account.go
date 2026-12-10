package harness

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Omarchy runs each agent as the subscription account the operator
// selected: a dispatcher in accountDispatchers, first on PATH, sets the
// agent's account variable from omarchy-agent-account-home. c3po writes
// those dispatchers so the bare names select the account and then run c3po
// claude, codex, or grok, and selects the account itself when it starts
// with the variable unset.

// accountVars is the variable that names each agent's account home.
var accountVars = map[string]string{"claude": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME", "grok": "GROK_HOME"}

// accountDispatchers is where Omarchy keeps the account dispatchers,
// under the home.
const accountDispatchers = ".local/state/omarchy/agent-accounts/bin"

// accountPin is the variable that pins an agent's account for its children,
// set even when the account is the primary one and the home is "".
func accountPin(agent string) string {
	return "OMARCHY_AGENT_" + strings.ToUpper(agent) + "_HOME"
}

// accountHome is what omarchy-agent-account-home prints for agent with env,
// and false when Omarchy's helper is not on env's PATH or fails.
var accountHome = func(agent string, env []string) (string, bool) {
	bin, err := lookPathIn("omarchy-agent-account-home", envValue(env, "PATH"))
	if err != nil {
		return "", false
	}
	cmd := exec.Command(bin, agent)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// withAccount is env with agent's account selected the way Omarchy's
// dispatcher selects it: when the account variable is unset, the pin is
// set to omarchy-agent-account-home's answer and the variable to it when
// it is not empty. A set variable, an agent with no account, or a machine
// without Omarchy leaves env as it is.
func withAccount(agent string, env []string) []string {
	name, ok := accountVars[agent]
	if !ok || envValue(env, name) != "" {
		return env
	}
	home, ok := accountHome(agent, env)
	if !ok {
		return env
	}
	env = setEnv(env, accountPin(agent), home)
	if home != "" {
		env = setEnv(env, name, home)
	}
	return env
}

// accountProfile is p with the account home env names, when there is one,
// as part of the agent's own state: writable, with the settings files the
// default state locks locked there too.
func accountProfile(p Profile, env []string) Profile {
	dir := filepath.Clean(envValue(env, accountVars[p.Name]))
	if !filepath.IsAbs(dir) || len(p.State) == 0 || overlaps(p.State, dir) {
		return p
	}
	state := p.State[0]
	locked := append([]string{}, p.Locked...)
	for _, l := range p.Locked {
		if rel, err := filepath.Rel(state, l); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			locked = append(locked, filepath.Join(dir, rel))
		}
	}
	p.State = append(append([]string{}, p.State...), dir)
	p.Locked = locked
	return p
}

// setEnv is env with name set to value, replacing every earlier entry.
func setEnv(env []string, name, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k != name {
			out = append(out, kv)
		}
	}
	return append(out, name+"="+value)
}

// lookPathIn is the first executable file name on path.
func lookPathIn(name, path string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s is not on PATH", name)
}

// isDispatcher reports whether path sits in Omarchy's dispatcher directory,
// matched as Omarchy matches it. Resolving an agent to it would start c3po
// again.
func isDispatcher(path string) bool {
	return strings.Contains(filepath.ToSlash(path), "/omarchy/agent-accounts/bin/")
}

// WriteDispatchers writes the account dispatcher for each agent whose real
// program is on path into dir. A dispatcher selects the account as
// Omarchy's does and then runs c3po <agent> with its arguments, so the bare
// name reaches the launcher as the selected account. An agent that is not
// installed gets none, as Omarchy leaves none. It returns the agents
// written.
func WriteDispatchers(dir, c3po, path string) ([]string, error) {
	if !filepath.IsAbs(c3po) {
		return nil, fmt.Errorf("the dispatchers need an absolute c3po path, not %q", c3po)
	}
	var wrote []string
	for _, name := range shimNames {
		if _, err := agentBinary(name, path); err != nil {
			continue
		}
		if err := writeExecutable(filepath.Join(dir, name), []byte(dispatcherScript(name, c3po))); err != nil {
			return wrote, err
		}
		wrote = append(wrote, name)
	}
	return wrote, nil
}

// dispatcherScript is the dispatcher for agent. It carries the shim
// marker, so the launcher never takes it for the agent's program.
func dispatcherScript(agent, c3po string) string {
	v, pin := accountVars[agent], accountPin(agent)
	return fmt.Sprintf(`#!/bin/bash
%s: %s selects its Omarchy account, then runs c3po %s
if [[ -z ${%s:-} ]] && command -v omarchy-agent-account-home >/dev/null 2>&1; then
  account_home=$(omarchy-agent-account-home %s)
  export %s="$account_home"
  if [[ -n $account_home ]]; then
    export %s="$account_home"
  fi
fi
exec %s %s "$@"
`, shimMarker, agent, agent, v, agent, pin, v, shellQuote(c3po), agent)
}

// dispatchersCommand is c3po harness dispatchers [<dir>], which install.sh
// runs. The default dir is Omarchy's.
func dispatchersCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: c3po harness dispatchers [<dir>]")
		return 2
	}
	if !outsideSessions("dispatchers", stderr) {
		return 1
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, accountDispatchers)
	if len(args) == 1 {
		dir = args[0]
	}
	self, err := os.Executable()
	var wrote []string
	if err == nil {
		wrote, err = WriteDispatchers(dir, self, os.Getenv("PATH"))
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po harness dispatchers:", err)
		return 1
	}
	if len(wrote) == 0 {
		fmt.Fprintf(stdout, "no claude, codex, or grok is installed; wrote no dispatcher to %s\n", dir)
		return 0
	}
	fmt.Fprintf(stdout, "wrote the %s dispatchers to %s; each selects its account and runs c3po\n", strings.Join(wrote, ", "), dir)
	return 0
}
