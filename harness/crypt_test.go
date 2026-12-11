package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// standIn is what the fake nebula prints for a secret. No test reads a real
// one.
const standIn = "stand-in-genie-qa-token"

// fakeCryptNebula is the nebula on the broker's PATH. It records each run in the
// file it is given, prints the stand-in secret for a lookup and export
// lines for load, one of them the token, and says whether it sees the
// Session.
const fakeCryptNebula = `#!/bin/sh
echo "$*" >> "$NEBULA_RUNS"
echo "broker=${C3PO_BROKER:-none}" >&2
case "$1 $2" in
"crypt load")
	echo "export GENIE_QA_ADMIN_API_TOKEN='` + standIn + `'"
	echo "export OP_SERVICE_ACCOUNT_TOKEN='stand-in-op-token'"
	;;
"crypt "*) echo "` + standIn + `" ;;
*) echo "fake nebula $*" ;;
esac
`

// cryptWorld is a world whose broker PATH has the fake nebula; runs is the
// file it records each run in.
func cryptWorld(t *testing.T) (*world, string) {
	t.Helper()
	w := newWorld(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "nebula"), []byte(fakeCryptNebula), 0o755); err != nil {
		t.Fatal(err)
	}
	runs := filepath.Join(t.TempDir(), "runs")
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	w.broker.Env = append(w.broker.Env, "NEBULA_RUNS="+runs)
	return w, runs
}

func noSecretRecorded(t *testing.T, sessionID string) {
	t.Helper()
	for _, table := range []string{"harness_step", "harness_check"} {
		n, err := countWhere(table, "session_id = "+q(sessionID)+" AND detail LIKE '%stand-in%'")
		if err != nil || n != 0 {
			t.Fatalf("%s holds the secret: %d %v", table, n, err)
		}
	}
}

// Inside a Session, c3po pass Wiom GENIE_QA_ADMIN_API_TOKEN reaches the
// broker through the nebula shim. nebula runs outside the sandbox, the
// agent gets the secret, the token file stays hidden, and the verified Step
// holds the command and not the secret.
func TestPassReadsAVaultItemThroughTheBroker(t *testing.T) {
	needLandlock(t)
	w, runs := cryptWorld(t)
	s := w.session()
	self, _ := os.Executable()
	out, code := w.inside(s, s.Worktree, self, "pass", "Wiom", "GENIE_QA_ADMIN_API_TOKEN")
	if code != 0 || !strings.Contains(out, standIn+"\n") || !strings.Contains(out, "broker=none") {
		t.Fatalf("c3po pass: %d %s", code, out)
	}
	if strings.Contains(out, "ops_secret_token") {
		t.Fatalf("the token reached the Session: %s", out)
	}
	if got := readFile(t, runs); got != "crypt Wiom GENIE_QA_ADMIN_API_TOKEN\n" {
		t.Fatalf("nebula ran %q", got)
	}
	if out, code := w.inside(s, s.Worktree, "cat", w.token); code == 0 || strings.Contains(out, "ops_secret_token") {
		t.Fatalf("the token file is visible: %d %s", code, out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = 'nebula crypt Wiom GENIE_QA_ADMIN_API_TOKEN'"); err != nil || n != 1 {
		t.Fatalf("step %d %v", n, err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[2] != lever(leverVerified) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	noSecretRecorded(t, s.ID)
}

// nebula crypt load Wiom in a Session prints the vault's export lines, but
// never one for the service account token.
func TestCryptLoadSkipsTheToken(t *testing.T) {
	needLandlock(t)
	w, _ := cryptWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "nebula crypt load Wiom")
	if code != 0 || !strings.Contains(out, "export GENIE_QA_ADMIN_API_TOKEN='"+standIn+"'\n") {
		t.Fatalf("load: %d %s", code, out)
	}
	if strings.Contains(out, "OP_SERVICE_ACCOUNT_TOKEN") || strings.Contains(out, "stand-in-op-token") {
		t.Fatalf("load passed the token on: %s", out)
	}
	noSecretRecorded(t, s.ID)
}

// A write stays the operator's: each is a refused Step and nebula never
// starts.
func TestCryptWritesAreRefused(t *testing.T) {
	needLandlock(t)
	w, runs := cryptWorld(t)
	s := w.session()
	self, _ := os.Executable()
	cmds := [][]string{
		{"sh", "-c", "nebula crypt Wiom --delete GENIE_QA_ADMIN_API_TOKEN"},
		{"sh", "-c", "nebula crypt delete Wiom GENIE_QA_ADMIN_API_TOKEN"},
		{"sh", "-c", "nebula crypt Wiom --create --title X"},
		{"sh", "-c", "nebula crypt Wiom --edit X"},
		{"sh", "-c", "nebula crypt put Wiom X template f.json"},
		{"sh", "-c", "nebula crypt create Wiom X"},
		{"sh", "-c", "nebula crypt copy Wiom abc"},
		{"sh", "-c", "nebula crypt get Wiom OP_SERVICE_ACCOUNT_TOKEN"},
		{self, "pass", "Wiom", "--delete", "GENIE_QA_ADMIN_API_TOKEN"},
		{self, "pass", "Wiom", "--create", "--template", "f.json"},
	}
	for _, argv := range cmds {
		out, code := w.inside(s, s.Worktree, argv...)
		if code == 0 || strings.Contains(out, standIn) || !strings.Contains(out, "does not run it") {
			t.Fatalf("%v: %d %s", argv, code, out)
		}
	}
	if _, err := os.Stat(runs); !os.IsNotExist(err) {
		t.Fatalf("nebula ran for a write: %q", readFile(t, runs))
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'refused'"); err != nil || n != len(cmds) {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// Every other nebula subcommand runs the real nebula in the sandbox, and
// nebula crypt outside a Session runs it as it is.
func TestNebulaShimPassesOtherCommandsThrough(t *testing.T) {
	needLandlock(t)
	w, _ := cryptWorld(t)
	s := w.session()
	out, code := w.inside(s, s.Worktree, "sh", "-c", "NEBULA_RUNS=/dev/null nebula keep status")
	if code != 0 || !strings.Contains(out, "fake nebula keep status") || !strings.Contains(out, "broker="+s.Socket) {
		t.Fatalf("keep: %d %s", code, out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND detail LIKE 'nebula%'"); err != nil || n != 0 {
		t.Fatalf("a passthrough went to the broker: %d %v", n, err)
	}
}

func TestNebulaCryptOutsideASessionRunsNebula(t *testing.T) {
	w, runs := cryptWorld(t)
	shims := t.TempDir()
	self, _ := os.Executable()
	if err := writeShim(shims, "nebula", self, "harness nebula"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+":"+envValue(w.broker.Env, "PATH"))
	t.Setenv("NEBULA_RUNS", runs)
	out, err := exec.Command(filepath.Join(shims, "nebula"), "crypt", "Wiom", "--delete", "X").CombinedOutput()
	if err != nil || !strings.Contains(string(out), standIn) {
		t.Fatalf("outside a Session: %v %s", err, out)
	}
	if got := readFile(t, runs); got != "crypt Wiom --delete X\n" {
		t.Fatalf("nebula ran %q", got)
	}
}

func TestCryptRefusal(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"version"}, {"vaults"}, {"items", "Wiom"}, {"list", "Wiom"},
		{"get", "Wiom", "A", "B"}, {"describe", "Wiom", "A"}, {"load", "Wiom"}, {"Wiom", "A"}, {"Wiom", "A*"},
		{"Wiom", "-l"}, {"Wiom", "--show", "A"}, {"Wiom", "--load"}} {
		if why := cryptRefusal(args); why != "" {
			t.Errorf("%v refused: %s", args, why)
		}
	}
	for _, args := range [][]string{{"create", "Wiom", "A"}, {"put", "Wiom", "A"}, {"delete", "Wiom", "item", "x"},
		{"copy", "Wiom", "x"}, {"Wiom", "--create"}, {"Wiom", "--edit", "A"}, {"Wiom", "--delete", "A"},
		{"get", "Wiom", "A", "--template"}, {"Wiom", "-x"}, {"-l"}, {"Wiom"}, {"Wiom", "op_service_account_token"}} {
		if cryptRefusal(args) == "" {
			t.Errorf("%v was not refused", args)
		}
	}
}

func TestPromptNamesPass(t *testing.T) {
	for _, fact := range []string{"`c3po pass <vault> <item>`", "`c3po pass load <vault>`", "the broker runs that", "service-account token file"} {
		if !strings.Contains(agentPrompt, fact) {
			t.Errorf("the prompt does not say %q", fact)
		}
	}
}
