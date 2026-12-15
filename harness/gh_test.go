package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// fakeGH is the gh on the broker's PATH. It prints its arguments, whether
// the operator's keyring socket is visible, and where it runs, and it must
// not see the session.
const fakeGH = `#!/bin/sh
echo "fake gh $*"
echo "home=$HOME dbus=${DBUS_SESSION_BUS_ADDRESS:-none} broker=${C3PO_BROKER:-none}"
echo "cwd=$(pwd -P)"
`

func ghWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGH), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	return w
}

// The agent types gh run list from a subdirectory. The shim asks the
// broker, which runs gh outside the sandbox with the operator's keyring and
// without the session, in the Session's worktree. The Step's lever is
// verified.
func TestGHRunsOutsideTheSandbox(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	sub := filepath.Join(s.Worktree, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := w.inside(s, sub, "sh", "-c", "gh run list")
	if code != 0 || !strings.Contains(out, "fake gh run list") {
		t.Fatalf("gh did not run outside: %d %s", code, out)
	}
	if !strings.Contains(out, "home="+w.home) || !strings.Contains(out, "dbus=unix:path=") || !strings.Contains(out, "broker=none") {
		t.Fatalf("gh did not see the operator environment: %s", out)
	}
	root, _ := filepath.EvalSymlinks(s.Worktree)
	if !strings.Contains(out, "cwd="+root+"\n") {
		t.Fatalf("gh did not run in the worktree %s: %s", root, out)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed' AND detail = 'gh run list'"); err != nil || n != 1 {
		t.Fatalf("step %d %v", n, err)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 3 || checks[2] != lever(leverVerified) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// gh auth token and gh auth status -t would print the login. The broker
// refuses them and does not start gh.
func TestGHWillNotPrintTheToken(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	cmds := []string{"gh auth token", "gh auth status -t", "gh auth status --show-token", "gh auth logout",
		"gh auth login", "gh auth refresh", "gh auth switch"}
	for _, cmd := range cmds {
		out, code := w.inside(s, s.Worktree, "sh", "-c", cmd)
		if code == 0 || strings.Contains(out, "fake gh") || !strings.Contains(out, "does not run it") {
			t.Fatalf("%s: %d %s", cmd, code, out)
		}
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'")
	if err != nil || n != len(cmds) {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// An alias that shells out, a gist, deleting a repo, and adding an SSH key
// are outside the allowlist: the broker refuses them and does not start gh.
func TestGHRefusesWhatIsNotAllowed(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	cmds := []string{"gh alias set x '!id'", "gh gist create a.txt", "gh repo delete o/r --yes", "gh ssh-key add k.pub", "gh api -X POST user"}
	for _, cmd := range cmds {
		out, code := w.inside(s, s.Worktree, "sh", "-c", cmd)
		if code == 0 || strings.Contains(out, "fake gh") || !strings.Contains(out, "does not run it") {
			t.Fatalf("%s: %d %s", cmd, code, out)
		}
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'")
	if err != nil || n != len(cmds) {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// A request asked from outside the worktree is refused, and gh does not
// run there or anywhere.
func TestGHRefusesADirOutsideTheWorktree(t *testing.T) {
	w := ghWorld(t)
	s := w.session()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "gh", Args: []string{"run", "list"}, Dir: t.TempDir()}, &stdout, &stderr)
	if err != nil || code == 0 || strings.Contains(stdout.String(), "fake gh") || !strings.Contains(stderr.String(), "outside this Session's worktree") {
		t.Fatalf("outside dir: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 1 || checks[0].Result != "refused" {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

func TestGHAllowlist(t *testing.T) {
	for _, argv := range [][]string{
		{"run", "list"}, {"run", "list", "--limit", "5"}, {"run", "view", "123"},
		{"pr", "list"}, {"pr", "list", "--limit", "20"}, {"pr", "view"}, {"pr", "view", "7"},
		{"pr", "checks"}, {"pr", "checks", "7"}, {"pr", "diff"}, {"pr", "diff", "7"}, {"pr", "status"},
		{"pr", "merge", "1"}, {"pr", "merge", "1", "-R", "o/r"}, {"pr", "merge", "1", "--repo", "Owner/Repo.x"},
		{"run", "watch", "9"}, {"run", "watch", "9", "-R", "o/r"}, {"run", "view", "9", "--repo", "o/r"},
		{"pr", "view", "7", "-R", "o/r"}, {"pr", "checks", "7", "-R", "o/r"}, {"pr", "diff", "-R", "o/r", "7"},
		{"pr", "list", "-R", "o/r"}, {"run", "list", "-R", "o/r"}, {"run", "list", "--repo", "o/r", "--limit", "3"},
		{"api", "user"}, {"api", "-X", "GET", "orgs/o/repos?sort=pushed&per_page=15"}, {"api", "--method", "GET", "user"},
		{"run", "list", "--workflow", "deploy.yml"}, {"run", "list", "--branch", "release/next"}, {"run", "list", "--commit", "abc1234"},
		{"run", "list", "--commit", strings.Repeat("A", 40)}, {"run", "list", "-R", "o/r", "--workflow", "Deploy_1-x", "--branch", "a.b/c_d-e", "--commit", "0123456789abcdef"},
	} {
		if why := ghRefusal(argv); why != "" {
			t.Errorf("%q refused: %s", argv, why)
		}
	}
	for _, argv := range [][]string{
		nil, {"alias", "set", "x", "!id"}, {"gist", "create"}, {"repo", "delete"}, {"ssh-key", "add"}, {"api", "-X", "POST", "user"}, {"api", "user", "-f", "a=b"},
		{"auth", "token"}, {"auth", "login"}, {"auth", "logout"}, {"auth", "refresh"}, {"auth", "switch"}, {"auth", "status"},
		{"auth", "status", "-t"}, {"auth", "status", "--show-token"}, {"run", "list", "-t"},
		{"run", "view"}, {"run", "view", "12a"}, {"run", "view", "1", "2"}, {"run", "view", "--log", "1"},
		{"run", "list", "--limit"}, {"run", "list", "--limit", "0"}, {"run", "list", "--limit", "-1"}, {"run", "list", "--limit=5"},
		{"run", "list", "--limit", "5", "--limit", "6"}, {"pr", "view", "1", "--limit", "5"}, {"pr", "view", "x"},
		{"pr", "view", "1;id"}, {"pr", "view", "$(id)"}, {"pr", "view", "`id`"}, {"pr", "view", "1|id"},
		{"pr", "view", "1&"}, {"pr", "view", "<x"}, {"pr", "view", ">x"}, {"pr", "view", "1\nid"},
		{"pr", "status", "x"}, {"pr", "create"}, {"run", "rerun", "1"},
		{"pr", "close", "1"}, {"pr", "comment", "1", "--body", "x"},
		{"pr", "merge"}, {"pr", "merge", "x"}, {"pr", "merge", "1", "2"}, {"pr", "merge", "1", "--squash"},
		{"pr", "merge", "1", "--merge"}, {"pr", "merge", "1", "--rebase"}, {"pr", "merge", "1", "--admin"},
		{"pr", "merge", "1", "--auto"}, {"pr", "merge", "1", "--delete-branch"}, {"pr", "merge", "1", "--body", "x"},
		{"pr", "merge", "1", "-d"}, {"pr", "merge", "1", "--match-head-commit", "abc"}, {"pr", "merge", "1", "--limit", "2"},
		{"pr", "merge", "1", "-R", "o/r", "-R", "o/r"}, {"pr", "merge", "1", "--repo=o/r"}, {"pr", "merge", "1", "-R"},
		{"pr", "merge", "1", "-R", "o"}, {"pr", "merge", "1", "-R", "-x/r"}, {"pr", "merge", "1", "-R", "h/o/r"},
		{"pr", "view", "1", "--json", "title"}, {"pr", "view", "--json", "title"}, {"pr", "view", "1", "--jq", ".x"},
		{"pr", "view", "1", "--template", "x"}, {"run", "view", "1", "--json", "status"}, {"pr", "view", "-R", "o/r"},
		{"pr", "checks", "-R", "o/r"}, {"pr", "status", "-R", "o/r"}, {"pr", "list", "-R", "o/r", "7"}, {"run", "list", "-R", "o/r", "9"},
		{"run", "watch"}, {"run", "watch", "9", "--exit-status"}, {"run", "watch", "x"},
		{"pr", "close", "1", "-R", "o/r"}, {"api", "repos/o/r", "-R", "o/r"}, {"auth", "token", "-R", "o/r"},
		{"run", "list", "--commit", "abc123"}, {"run", "list", "--commit", strings.Repeat("a", 41)}, {"run", "list", "--commit", "xyz1234"},
		{"run", "list", "--commit"}, {"run", "list", "--commit=abc1234"}, {"run", "list", "--branch", "-x"}, {"run", "list", "--branch", "a b"},
		{"run", "list", "--branch", "a:b"}, {"run", "list", "--workflow", "a/b"}, {"run", "list", "--workflow", "-x"}, {"run", "list", "--workflow", "Deploy prod"},
		{"run", "list", "--workflow", "a", "--workflow", "b"}, {"run", "list", "--branch", "a", "--branch", "b"},
		{"run", "list", "--status", "success"}, {"run", "list", "--event", "push"}, {"run", "list", "--user", "x"}, {"run", "list", "--all"},
		{"run", "list", "--json", "databaseId"}, {"run", "list", "--jq", ".[]"}, {"run", "list", "-w", "deploy.yml"}, {"run", "list", "-b", "next"},
		{"run", "view", "9", "--workflow", "deploy.yml"}, {"run", "watch", "9", "--branch", "next"}, {"run", "view", "9", "--commit", "abc1234"},
		{"pr", "list", "--branch", "next"}, {"pr", "list", "--commit", "abc1234"}, {"pr", "view", "7", "--workflow", "x"},
	} {
		if why := ghRefusal(argv); why == "" {
			t.Errorf("%q allowed", argv)
		}
	}
}

// The rejected hosts.yml stays outside the sandbox.
func TestGHConfigIsHidden(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	path := filepath.Join(w.home, ".config", "gh", "hosts.yml")
	writeFile(t, path, "oauth_token: rejected\n")
	s := w.session()
	if out, code := w.inside(s, s.Worktree, "cat", path); code == 0 || strings.Contains(out, "rejected") {
		t.Fatalf("read hosts.yml inside: %d %s", code, out)
	}
}

func TestGHPRCreateShape(t *testing.T) {
	for _, argv := range [][]string{
		{"pr", "create", "--title", "Fix it; then | & $HOME `x` <y> !", "--body", "Why: a & b"},
		{"pr", "create", "--body", "b", "--title", "t", "--draft", "--base", "main"},
		{"pr", "create", "--fill"}, {"pr", "create", "--fill", "--draft"}, {"pr", "create", "--base", "release/1.2", "--fill"},
		{"pr", "create", "--title", "--repo x", "--body", "-R y"},
	} {
		if why := ghRefusal(argv); why != "" {
			t.Errorf("%q refused: %s", argv, why)
		}
	}
	for _, argv := range [][]string{
		{"pr", "create", "--title", "t"}, {"pr", "create", "--body", "b"}, {"pr", "create", "--draft"},
		{"pr", "create", "--fill", "--title", "t", "--body", "b"}, {"pr", "create", "--title=t", "--body", "b"},
		{"pr", "create", "--title", "", "--body", "b"}, {"pr", "create", "--title", "t", "--body", "  "},
		{"pr", "create", "--title", "a\nb", "--body", "b"}, {"pr", "create", "--title", "t", "--body", "a\rb"},
		{"pr", "create", "--title"}, {"pr", "create", "--fill", "--repo", "o/r"}, {"pr", "create", "--fill", "-R", "o/r"},
		{"pr", "create", "--fill", "--head", "other"}, {"pr", "create", "--fill", "--body-file", "f"},
		{"pr", "create", "--fill", "--web"}, {"pr", "create", "--fill", "--fill"}, {"pr", "create", "--fill", "--draft", "--draft"},
		{"pr", "create", "--fill", "--base"}, {"pr", "create", "--fill", "--base", "-x"}, {"pr", "create", "--fill", "--base", "a..b"},
		{"pr", "create", "--fill", "--base", "a;b"}, {"pr", "create", "--fill", "--base", "main", "--base", "dev"},
		{"pr", "create", "--fill", "extra"}, {"pr", "create", "--fill", "--label", "x"}, {"pr", "create", "--fill", "--reviewer", "x"},
		{"pr", "create", "--fill", "--assignee", "@me"}, {"pr", "create", "--fill", "--title", "t"},
	} {
		if why := ghRefusal(argv); why == "" {
			t.Errorf("%q allowed", argv)
		}
	}
}

// gh pr create with a title and body runs the fake gh in the worktree
// when HEAD is the Session's branch, passes the punctuation through
// untouched, adds no --head, and records a reversible Step.
func TestGHPRCreateRunsOnTheSessionsBranch(t *testing.T) {
	w := ghWorld(t)
	s := w.session()
	args := []string{"pr", "create", "--title", "Fix; it | & $HOME", "--body", "why & how", "--draft"}
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "gh", Args: args, Dir: t.TempDir()}, &stdout, &stderr)
	if err == nil && code == 0 {
		t.Fatalf("a request from outside the worktree ran: %q", stdout.String())
	}
	stdout.Reset()
	code, err = brokerwire.Call(s.Socket, brokerwire.Request{Op: "gh", Args: args, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code != 0 || !strings.Contains(stdout.String(), "fake gh pr create --title Fix; it | & $HOME --body why & how --draft\n") {
		t.Fatalf("pr create: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "--head") {
		t.Fatalf("the broker passed --head: %q", stdout.String())
	}
	root, _ := filepath.EvalSymlinks(s.Worktree)
	if !strings.Contains(stdout.String(), "cwd="+root+"\n") {
		t.Fatalf("gh did not run in the worktree %s: %s", root, stdout.String())
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 4 || checks[3] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// --repo, --head, a title with a newline, a worktree on another branch, and
// a detached HEAD do not start gh.
func TestGHPRCreateIsRefusedOffTheSessionsBranch(t *testing.T) {
	w := ghWorld(t)
	s := w.session()
	call := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "gh", Args: args, Dir: s.Worktree}, &stdout, &stderr)
		if err != nil || code == 0 || strings.Contains(stdout.String(), "fake gh") || !strings.Contains(stderr.String(), "does not run it") {
			t.Fatalf("%q: %d %v %q %q", args, code, err, stdout.String(), stderr.String())
		}
		return stderr.String()
	}
	call("pr", "create", "--fill", "--repo", "o/r")
	call("pr", "create", "--fill", "--head", "other")
	call("pr", "create", "--title", "a\nb", "--body", "b")
	if _, err := git(s.Worktree, "checkout", "-q", "-b", "other"); err != nil {
		t.Fatal(err)
	}
	if why := call("pr", "create", "--fill"); !strings.Contains(why, "on other, not this Session's branch") {
		t.Fatalf("other branch: %s", why)
	}
	if _, err := git(s.Worktree, "checkout", "-q", "--detach"); err != nil {
		t.Fatal(err)
	}
	if why := call("pr", "create", "--fill"); !strings.Contains(why, "on HEAD, not this Session's branch") {
		t.Fatalf("detached: %s", why)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'"); err != nil || n != 5 {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// Stand-ins for ~/.aws and ~/.netrc under the test home cannot be read
// from inside.
func TestAWSAndNetrcAreHidden(t *testing.T) {
	needLandlock(t)
	w := newWorld(t)
	aws := filepath.Join(w.home, ".aws", "credentials")
	netrc := filepath.Join(w.home, ".netrc")
	writeFile(t, aws, "aws_secret_access_key = rejected\n")
	writeFile(t, netrc, "machine example.com password rejected\n")
	s := w.session()
	for _, path := range []string{aws, netrc} {
		if out, code := w.inside(s, s.Worktree, "cat", path); code == 0 || strings.Contains(out, "rejected") {
			t.Fatalf("read %s inside: %d %s", path, code, out)
		}
	}
	if out, code := w.inside(s, s.Worktree, "cat", filepath.Join(s.Worktree, "a.txt")); code != 0 || out != "one\n" {
		t.Fatalf("read the worktree: %d %s", code, out)
	}
}

const (
	ghHead  = "1111111111111111111111111111111111111111"
	ghMerge = "2222222222222222222222222222222222222222"
)

// mergeWorld is a world whose gh is a fake that logs each call to calls,
// answers pr view with pr.json, or after.json once a pr merge has run,
// fails pr merge when refuse exists, and exits 3 from run watch. The
// Session's repo has origin self/repo, and a repo under [[task]] has origin
// Owner/Mono with the rules base next squash, and base main from head next
// merge. wl-copy writes the clipboard to clip.
type mergeWorld struct {
	*world
	dir string
}

func newMergeWorld(t *testing.T) *mergeWorld {
	t.Helper()
	w := ghWorld(t)
	dir := t.TempDir()
	bin := t.TempDir()
	gh := "#!/bin/sh\nd=" + dir + "\necho \"$*\" >> \"$d/calls\"\ncase \"$1 $2\" in\n" +
		"\"pr view\") if [ -e \"$d/merged\" ]; then cat \"$d/after.json\"; else cat \"$d/pr.json\"; fi ;;\n" +
		"\"pr merge\") if [ -e \"$d/refuse\" ]; then echo 'head moved' >&2; exit 1; fi; touch \"$d/merged\"; echo \"fake gh $*\" ;;\n" +
		"\"run watch\") echo \"fake gh $*\"; exit 3 ;;\n" +
		"*) echo \"fake gh $*\" ;;\nesac\n"
	writeFile(t, filepath.Join(bin, "gh"), gh)
	writeFile(t, filepath.Join(bin, "wl-copy"), "#!/bin/sh\necho \"$WAYLAND_DISPLAY\" > "+dir+"/display\ncat > "+dir+"/clip\n")
	for _, name := range []string{"gh", "wl-copy"} {
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	w.broker.Env = append(w.broker.Env, "WAYLAND_DISPLAY=wayland-test")
	if _, err := git(w.repo, "remote", "add", "origin", "https://github.com/self/repo.git"); err != nil {
		t.Fatal(err)
	}
	repo, _ := w.taskRepo()
	if _, err := git(repo, "remote", "add", "origin", "git@github.com:Owner/Mono.git"); err != nil {
		t.Fatal(err)
	}
	task := &w.broker.Config.Tasks[len(w.broker.Config.Tasks)-1]
	task.Promote = []promoteRule{{Base: "next", Method: "squash"}, {Base: "main", Head: "next", Method: "merge"}}
	writeFile(t, filepath.Join(dir, "after.json"), `{"state":"MERGED","mergeCommit":{"oid":"`+ghMerge+`"}}`)
	return &mergeWorld{world: w, dir: dir}
}

// pr writes the pull request the fake gh reports and forgets earlier calls.
func (w *mergeWorld) pr(state, base, head, mergeState string, draft bool, checks string) {
	w.t.Helper()
	body := fmt.Sprintf(`{"state":%q,"isDraft":%t,"baseRefName":%q,"headRefName":%q,"headRefOid":%q,"mergeStateStatus":%q,"statusCheckRollup":%s}`,
		state, draft, base, head, ghHead, mergeState, checks)
	writeFile(w.t, filepath.Join(w.dir, "pr.json"), body)
	for _, name := range []string{"calls", "merged", "clip"} {
		_ = os.Remove(filepath.Join(w.dir, name))
	}
}

func (w *mergeWorld) calls() string {
	b, _ := os.ReadFile(filepath.Join(w.dir, "calls"))
	return string(b)
}

func (w *mergeWorld) gh(s *Session, args ...string) (int, string, string) {
	w.t.Helper()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "gh", Args: args, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil {
		w.t.Fatal(err)
	}
	return code, stdout.String(), stderr.String()
}

const greenChecks = `[{"__typename":"CheckRun","name":"ci","status":"COMPLETED","conclusion":"SUCCESS"},` +
	`{"__typename":"CheckRun","name":"lint","status":"COMPLETED","conclusion":"SKIPPED"},` +
	`{"__typename":"StatusContext","context":"deploy","state":"SUCCESS"}]`

// The agent names only the pull request and the repo. The broker reads it
// with its own fields, takes the method from the task's rules, base next
// squash and main from next merge, passes its own spelling of the slug and
// the head it read, re-reads MERGED, and records the merge commit. The
// Step is verified.
func TestGHMergeFollowsThePromotionRules(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	for _, c := range []struct{ base, head, method string }{{"next", "feature", "--squash"}, {"main", "next", "--merge"}} {
		w.pr("OPEN", c.base, c.head, "CLEAN", false, greenChecks)
		code, stdout, stderr := w.gh(s, "pr", "merge", "12", "-R", "owner/mono")
		if code != 0 || !strings.Contains(stdout, "merged Owner/Mono#12, "+c.head+" into "+c.base+" with "+c.method[2:]+", as "+ghMerge+"\n") {
			t.Fatalf("%s: %d %q %q", c.method, code, stdout, stderr)
		}
		want := "pr view 12 --repo Owner/Mono --json " + prViewFields + "\n" +
			"pr merge 12 --repo Owner/Mono " + c.method + " --match-head-commit " + ghHead + "\n" +
			"pr view 12 --repo Owner/Mono --json " + prViewFields + "\n"
		if got := w.calls(); got != want {
			t.Fatalf("%s calls:\n%s\nwant:\n%s", c.method, got, want)
		}
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 12 || checks[4] != (Check{Name: "merged", Result: "passed", Detail: ghMerge}) || checks[5] != lever(leverVerified) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
	if _, err := os.Stat(filepath.Join(deployDir(s.Worktree), ghPending)); !os.IsNotExist(err) {
		t.Fatalf("a green merge staged: %v", err)
	}
}

// A pull request no rule matches, a feature branch straight into main, is
// refused naming the config; so are a draft, a closed pull request, a merge
// on the Session's own repo, which has no rules, and a repo that is neither
// the Session's origin nor a task's. None of them runs gh pr merge.
func TestGHMergeIsRefusedWithoutARule(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	cases := []struct {
		state, base, head string
		draft             bool
		args              []string
		want              string
	}{
		{"OPEN", "main", "feature", false, []string{"pr", "merge", "3", "-R", "Owner/Mono"}, "no [[task.promote]] rule for Owner/Mono in " + ConfigPath(w.home) + " merges feature into main"},
		{"OPEN", "next", "feature", true, []string{"pr", "merge", "3", "--repo", "Owner/Mono"}, "is a draft, not open"},
		{"CLOSED", "next", "feature", false, []string{"pr", "merge", "3", "-R", "Owner/Mono"}, "is CLOSED, not open"},
		{"OPEN", "next", "feature", false, []string{"pr", "merge", "3"}, "no [[task.promote]] rule for self/repo"},
		{"OPEN", "next", "feature", false, []string{"pr", "merge", "3", "-R", "other/repo"}, "other/repo is not the origin of this Session's worktree or of a repo under [[task]]"},
	}
	for _, c := range cases {
		w.pr(c.state, c.base, c.head, "CLEAN", c.draft, greenChecks)
		code, stdout, stderr := w.gh(s, c.args...)
		if code == 0 || !strings.Contains(stderr, c.want) || strings.Contains(w.calls(), "pr merge") {
			t.Fatalf("%q: %d %q %q calls %q", c.args, code, stdout, stderr, w.calls())
		}
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'"); err != nil || n != len(cases) {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// Checks that are not green leave the pull request unmerged. The broker
// stages the exact argv it composed, prints the apply line, and puts only
// that line on the clipboard through wl-copy with the operator's
// WAYLAND_DISPLAY. The operator's apply refuses a stale hash, then runs the
// staged merge and consumes the stage once it re-reads MERGED.
func TestGHMergeStagesWhenChecksAreNotGreen(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	w.pr("OPEN", "main", "next", "BLOCKED", false, `[{"__typename":"CheckRun","name":"ci","status":"IN_PROGRESS","conclusion":""}]`)
	code, stdout, stderr := w.gh(s, "pr", "merge", "4", "-R", "owner/mono")
	argv := []string{"pr", "merge", "4", "--repo", "Owner/Mono", "--merge", "--match-head-commit", ghHead}
	body, _ := json.Marshal(argv)
	hash := stageHash(body)
	apply := "c3po harness gh apply --session " + s.ID + " --expect-hash " + hash
	if code != 0 || stdout != "staged gh "+strings.Join(argv, " ")+", sha256 "+hash+"; operator applies with: "+apply+"\n" {
		t.Fatalf("stage: %d %q %q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "mergeStateStatus is BLOCKED") || !strings.Contains(stderr, "the apply line is on the clipboard") {
		t.Fatalf("stage stderr: %q", stderr)
	}
	if strings.Contains(w.calls(), "pr merge") {
		t.Fatalf("a red pull request was merged: %q", w.calls())
	}
	if got := readFile(t, filepath.Join(w.dir, "clip")); got != apply {
		t.Fatalf("clipboard %q", got)
	}
	if got := readFile(t, filepath.Join(w.dir, "display")); got != "wayland-test\n" {
		t.Fatalf("wl-copy display %q", got)
	}
	pending := filepath.Join(deployDir(s.Worktree), ghPending)
	if got := readFile(t, pending); got != string(body) {
		t.Fatalf("staged %q", got)
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 4 || checks[3] != lever(leverReversible) {
		t.Fatalf("checks: %+v %v", checks, err)
	}

	var out, errb bytes.Buffer
	if code := w.broker.ghApply(s.ID, strings.Repeat("0", 64), &out, &errb); code == 0 || strings.Contains(w.calls(), "pr merge") {
		t.Fatalf("a stale apply ran: %d %q %q", code, out.String(), errb.String())
	}
	writeFile(t, filepath.Join(w.dir, "refuse"), "")
	if code := w.broker.ghApply(s.ID, hash, &out, &errb); code == 0 || !strings.Contains(errb.String(), "it stays staged") {
		t.Fatalf("a refused merge: %d %q %q", code, out.String(), errb.String())
	}
	if _, err := os.Stat(pending); err != nil {
		t.Fatalf("a failed apply consumed the stage: %v", err)
	}
	os.Remove(filepath.Join(w.dir, "refuse"))
	out.Reset()
	errb.Reset()
	if code := w.broker.ghApply(s.ID, hash, &out, &errb); code != 0 || !strings.HasPrefix(out.String(), "gh "+strings.Join(argv, " ")+"\n") ||
		!strings.Contains(out.String(), "merged Owner/Mono#4 as "+ghMerge+"\n") {
		t.Fatalf("apply: %d %q %q", code, out.String(), errb.String())
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("the stage was not consumed: %v", err)
	}
}

// An apply inside a Session is refused, and so is a staged file that is not
// a merge the broker composed, even with its hash.
func TestGHApplyIsTheOperators(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	h := strings.Repeat("a", 64)
	t.Setenv(brokerwire.SocketEnv, s.Socket)
	var stdout, stderr bytes.Buffer
	if code := ghCommand([]string{"apply", "--session", s.ID, "--expect-hash", h}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "outside every Session") {
		t.Fatalf("apply inside: %d %q", code, stderr.String())
	}
	dir, err := makeDeployDir(s.Worktree)
	if err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"api", "user"},
		{"pr", "merge", "4", "--repo", "Owner/Mono", "--admin", "--match-head-commit", ghHead},
		{"pr", "merge", "4", "--repo", "Owner/Mono", "--squash", "--match-head-commit", "HEAD"},
	} {
		body, _ := json.Marshal(argv)
		writeFile(t, filepath.Join(dir, ghPending), string(body))
		stderr.Reset()
		if code := w.broker.ghApply(s.ID, stageHash(body), &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "does not hold a merge the broker composed") {
			t.Fatalf("%q: %d %q", argv, code, stderr.String())
		}
	}
	if w.calls() != "" {
		t.Fatalf("gh ran: %q", w.calls())
	}
}

// pr view and run view print the broker's fixed fields, -R is replaced with
// the broker's slug, and run watch waits with --exit-status on the
// worktree's origin and returns the run's exit code. Each is verified.
func TestGHReadsUseTheBrokersFields(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	for _, c := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"pr", "view", "7"}, "pr view 7 --json " + prViewFields, 0},
		{[]string{"run", "view", "9", "-R", "OWNER/MONO"}, "run view 9 --repo Owner/Mono --json " + runViewFields, 0},
		{[]string{"run", "watch", "9"}, "run watch 9 --repo self/repo --exit-status", 3},
		{[]string{"pr", "checks", "7", "-R", "Self/Repo"}, "pr checks 7 --repo self/repo", 0},
		{[]string{"run", "list", "--limit", "5"}, "run list --limit 5", 0},
	} {
		w.pr("OPEN", "next", "feature", "CLEAN", false, greenChecks)
		code, stdout, stderr := w.gh(s, c.args...)
		if code != c.code || w.calls() != c.want+"\n" {
			t.Fatalf("%q: %d %q %q calls %q", c.args, code, stdout, stderr, w.calls())
		}
	}
	checks, err := stepChecks(s.ID, "run")
	if err != nil || len(checks) != 15 || checks[8] != lever(leverVerified) || checks[7] != (Check{Name: "exit", Result: "failed", Detail: "exit 3"}) {
		t.Fatalf("checks: %+v %v", checks, err)
	}
}

// run list and pr list may name a [[task]] repo with -R. The broker runs
// them with its own spelling of that origin, and passes the run list
// filters after --repo and --limit. A list without -R is unchanged. Each
// is verified.
func TestGHListsRunsOnATaskRepo(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"run", "list", "-R", "owner/mono"}, "run list --repo Owner/Mono"},
		{[]string{"run", "list", "--commit", "abc1234", "--branch", "release/next", "--workflow", "deploy.yml", "--limit", "3", "--repo", "OWNER/MONO"},
			"run list --repo Owner/Mono --limit 3 --workflow deploy.yml --branch release/next --commit abc1234"},
		{[]string{"run", "list", "--workflow", "ci.yml"}, "run list --workflow ci.yml"},
		{[]string{"pr", "list", "-R", "Owner/Mono", "--limit", "2"}, "pr list --repo Owner/Mono --limit 2"},
		{[]string{"run", "list", "--limit", "5"}, "run list --limit 5"},
		{[]string{"run", "list"}, "run list"},
	} {
		w.pr("OPEN", "next", "feature", "CLEAN", false, greenChecks)
		code, stdout, stderr := w.gh(s, c.args...)
		if code != 0 || w.calls() != c.want+"\n" || !strings.Contains(stdout, "fake gh "+c.want+"\n") {
			t.Fatalf("%q: %d %q %q calls %q", c.args, code, stdout, stderr, w.calls())
		}
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'executed'")
	checks, cerr := stepChecks(s.ID, "run")
	if err != nil || cerr != nil || n != 6 || len(checks) != 18 || checks[2] != lever(leverVerified) || checks[17] != lever(leverVerified) {
		t.Fatalf("steps %d %v checks %+v %v", n, err, checks, cerr)
	}
	for _, fact := range []string{"`gh run list -R <owner/name>`", "`[[task]]` repo", "`--workflow`, `--branch`, and `--commit` narrow that list",
		"`run view` and `run watch` take the id from that list and the same `-R`"} {
		if !strings.Contains(agentPrompt, fact) {
			t.Errorf("the prompt does not say %s", fact)
		}
	}
}

// A list on a repo that is neither the worktree's origin nor a [[task]]
// origin, a bad commit, a filter off run list, and an unknown flag are
// refused, and gh is not started.
func TestGHListIsRefusedOffTheTaskRepos(t *testing.T) {
	w := newMergeWorld(t)
	s := w.session()
	w.pr("OPEN", "next", "feature", "CLEAN", false, greenChecks)
	for _, c := range []struct {
		args []string
		why  string
	}{
		{[]string{"run", "list", "-R", "other/repo"}, "other/repo is not the origin of this Session's worktree or of a repo under [[task]] in " + ConfigPath(w.home)},
		{[]string{"pr", "list", "--repo", "other/repo"}, "other/repo is not the origin"},
		{[]string{"run", "list", "-R", "Owner/Mono", "--commit", "xyz1234"}, `the flag "--commit" needs a value`},
		{[]string{"run", "list", "--commit", "abc12"}, `the flag "--commit" needs a value`},
		{[]string{"run", "list", "-R", "Owner/Mono", "--status", "success"}, `the flag "--status" is not allowed`},
		{[]string{"run", "view", "9", "--workflow", "deploy.yml"}, "go only with run list"},
	} {
		code, stdout, stderr := w.gh(s, c.args...)
		if code == 0 || stdout != "" || !strings.Contains(stderr, c.why) || !strings.Contains(stderr, "does not run it") {
			t.Fatalf("%q: %d %q %q", c.args, code, stdout, stderr)
		}
	}
	if w.calls() != "" {
		t.Fatalf("gh ran: %q", w.calls())
	}
	n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND action = 'run' AND outcome = 'refused'")
	if err != nil || n != 6 {
		t.Fatalf("refused steps %d %v", n, err)
	}
}

// A stage whose wl-copy fails still succeeds and says the line was not
// copied.
func TestAFailedCopyDoesNotFailTheStage(t *testing.T) {
	w := newMergeWorld(t)
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "wl-copy"), "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "wl-copy"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, kv := range w.broker.Env {
		if strings.HasPrefix(kv, "PATH=") {
			w.broker.Env[i] = "PATH=" + bin + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	s := w.session()
	var stdout, stderr bytes.Buffer
	code, err := brokerwire.Call(s.Socket, brokerwire.Request{Op: "tesseract", Args: []string{"apply", "desktop"}, Dir: s.Worktree}, &stdout, &stderr)
	if err != nil || code != 0 || !strings.HasPrefix(stdout.String(), "staged tesseract apply desktop") || !strings.Contains(stderr.String(), "the apply line was not copied") {
		t.Fatalf("stage: %d %v %q %q", code, err, stdout.String(), stderr.String())
	}
}

func TestNotGreen(t *testing.T) {
	ok := ghPR{MergeStateStatus: "CLEAN", StatusCheckRollup: []ghCheck{{Name: "a", Conclusion: "SUCCESS"}, {Name: "b", Conclusion: "NEUTRAL"}, {Context: "c", State: "SUCCESS"}}}
	if why := ok.notGreen(); why != "" {
		t.Fatalf("green: %s", why)
	}
	for _, c := range []struct {
		pr   ghPR
		want string
	}{
		{ghPR{MergeStateStatus: "BEHIND", StatusCheckRollup: ok.StatusCheckRollup}, "mergeStateStatus is BEHIND"},
		{ghPR{MergeStateStatus: "CLEAN"}, "no check reported"},
		{ghPR{MergeStateStatus: "CLEAN", StatusCheckRollup: []ghCheck{{Name: "a", Conclusion: "FAILURE"}}}, "check a is FAILURE"},
		{ghPR{MergeStateStatus: "CLEAN", StatusCheckRollup: []ghCheck{{Name: "a"}}}, "check a has not concluded"},
		{ghPR{MergeStateStatus: "CLEAN", StatusCheckRollup: []ghCheck{{Context: "c", State: "PENDING"}}}, "check c is PENDING"},
	} {
		if why := c.pr.notGreen(); !strings.Contains(why, c.want) {
			t.Errorf("%+v: %q, want %q", c.pr, why, c.want)
		}
	}
}

func TestSlugOf(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/American-Dream-Enterprises-LLC/MONO-REPO.git": "American-Dream-Enterprises-LLC/MONO-REPO",
		"git@github.com:o/r.git":    "o/r",
		"ssh://git@github.com/o/r":  "o/r",
		"https://github.com/o/r/":   "o/r",
		"git@github-work:o/r.x.git": "o/r.x",
	} {
		if got, err := slugOf(url); err != nil || got != want {
			t.Errorf("%s: %q %v", url, got, err)
		}
	}
	for _, url := range []string{"", "/srv/git/r", "https://github.com/o"} {
		if got, err := slugOf(url); err == nil {
			t.Errorf("%s: %q", url, got)
		}
	}
}

// The parser accepts promotion rules and refuses a bad method, a missing
// base, a branch that is not one name, and the same base and head twice.
// A rule that names the head wins over one that names only the base.
func TestPromoteRules(t *testing.T) {
	dir := t.TempDir()
	load := func(rules string) (Config, error) {
		path := filepath.Join(dir, "config.toml")
		writeFile(t, path, "[[task]]\nrepo = \"/r\"\nagents = [\"claude\"]\n"+rules)
		return LoadConfig(path)
	}
	cfg, err := load("[[task.promote]]\nbase = \"next\"\nmethod = \"squash\"\n[[task.promote]]\nbase = \"main\"\nhead = \"next\"\nmethod = \"merge\"\n" +
		"[[task.promote]]\nbase = \"main\"\nmethod = \"rebase\"\n")
	if err != nil {
		t.Fatal(err)
	}
	task := cfg.Tasks[0]
	for _, c := range [][3]string{{"next", "feature", "squash"}, {"main", "next", "merge"}, {"main", "feature", "rebase"}, {"dev", "x", ""}} {
		if got := task.promoteMethod(c[0], c[1]); got != c[2] {
			t.Errorf("%s from %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
	for _, rules := range []string{
		"[[task.promote]]\nbase = \"next\"\nmethod = \"fast-forward\"\n",
		"[[task.promote]]\nbase = \"next\"\n",
		"[[task.promote]]\nhead = \"next\"\nmethod = \"merge\"\n",
		"[[task.promote]]\nbase = \"a..b\"\nmethod = \"merge\"\n",
		"[[task.promote]]\nbase = \"main\"\nhead = \"-x\"\nmethod = \"merge\"\n",
		"[[task.promote]]\nbase = \"next\"\nmethod = \"squash\"\n[[task.promote]]\nbase = \"next\"\nmethod = \"merge\"\n",
	} {
		if _, err := load(rules); err == nil {
			t.Errorf("accepted %q", rules)
		}
	}
}

// gh api reads: a GET, with or without -X GET or --method GET, and an
// endpoint whose query string holds ? and &, run in the broker as
// gh api --method GET <endpoint>, from the worktree or the scratch. A
// write, a field, an input, a jq filter, and a second endpoint are refused
// and gh does not start.
func TestGHAPIReadsAndRefusesAWrite(t *testing.T) {
	needLandlock(t)
	w := ghWorld(t)
	s := w.session()
	for _, c := range []struct{ dir, cmd, want string }{
		{s.Worktree, "gh api 'orgs/wiom-tech/repos?sort=pushed&per_page=15'", "fake gh api --method GET orgs/wiom-tech/repos?sort=pushed&per_page=15"},
		{s.Worktree, "gh api 'search/commits?q=fix+repo:o/r&sort=author-date'", "fake gh api --method GET search/commits?q=fix+repo:o/r&sort=author-date"},
		{s.Worktree, "gh api -X GET user", "fake gh api --method GET user"},
		{s.Scratch, "gh api --method GET repos/o/r", "fake gh api --method GET repos/o/r"},
	} {
		out, code := w.inside(s, c.dir, "sh", "-c", c.cmd)
		if code != 0 || !strings.Contains(out, c.want+"\n") {
			t.Fatalf("%s: %d %s", c.cmd, code, out)
		}
	}
	refused := []string{"gh api -X POST repos/o/r/issues", "gh api --method PATCH repos/o/r", "gh api repos/o/r/issues -f title=x",
		"gh api repos/o/r/issues -F n=1", "gh api --input body.json repos/o/r", "gh api user --jq .login", "gh api user extra",
		"gh api -X GET -X GET user", "gh api 'user;id'", "gh api 'user|id'", "gh api"}
	for _, cmd := range refused {
		out, code := w.inside(s, s.Worktree, "sh", "-c", cmd)
		if code == 0 || strings.Contains(out, "fake gh") || !strings.Contains(out, "does not run it") {
			t.Fatalf("%s: %d %s", cmd, code, out)
		}
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'refused' AND action = 'run'"); err != nil || n != len(refused) {
		t.Fatalf("refused steps %d %v", n, err)
	}
	if n, err := countWhere("harness_step", "session_id = "+q(s.ID)+" AND outcome = 'executed' AND action = 'run'"); err != nil || n != 4 {
		t.Fatalf("executed steps %d %v", n, err)
	}
}

// The metacharacter ban stays on every other shape: & in a run list
// branch is still refused.
func TestGHAPIKeepsTheBanElsewhere(t *testing.T) {
	for _, argv := range [][]string{{"run", "list", "--branch", "a&b"}, {"pr", "view", "1?x"}, {"pr", "list", "-R", "o/r&x"}} {
		if why := ghRefusal(argv); why == "" {
			t.Fatalf("%v was allowed", argv)
		}
	}
	if why := ghRefusal([]string{"api", "repos/o/r/pulls?state=open&per_page=5"}); why != "" {
		t.Fatalf("a GET was refused: %s", why)
	}
}
