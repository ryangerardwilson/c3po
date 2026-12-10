package harness

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Every operation the broker's handler serves names its lever.
func TestEveryBrokerOperationNamesItsLever(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "broker.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	served := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "handler" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if c, ok := n.(*ast.CaseClause); ok {
				for _, e := range c.List {
					if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						op, _ := strconv.Unquote(lit.Value)
						served[op] = true
					}
				}
			}
			return true
		})
	}
	if len(served) < 10 {
		t.Fatalf("found only %d operations in the handler", len(served))
	}
	for op := range served {
		if strings.TrimSpace(opLevers[op]) == "" {
			t.Errorf("broker operation %q names no lever in opLevers", op)
		}
	}
	for op := range opLevers {
		if !served[op] {
			t.Errorf("opLevers names %q, which the broker does not serve", op)
		}
	}
}

// interventionWorld has a harness repo with an OpenSpec change, a peer
// whose push was refused, its released intervention, and a root pane.
func interventionWorld(t *testing.T) (*world, string, string, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", "")
	w := newWorld(t)
	harnessRepo := newRepo(t, map[string]string{"openspec/changes/let-push-tags/proposal.md": "why\n", "main.go": "package main\n"})
	sha, _ := git(harnessRepo, "rev-parse", "HEAD")
	w.broker.Config.Root.Repos = []string{harnessRepo}
	w.broker.Config.Root.Checks = []string{"test -f main.go"}
	abc, a := w.peerSession("abc 3")
	if err := refuseStep(abc.ID, "push", "origin v1", "git", "tags are not pushed"); err != nil {
		t.Fatal(err)
	}
	if _, errs, code := w.ask(abc, "", "intervene", "let", "the", "broker", "push", "tags"); code != 0 {
		t.Fatal(errs)
	}
	w.desk.rootPeer = openTestPeer(t, "--root")
	if _, errs, code := w.operator("release", "1"); code != 0 {
		t.Fatal(errs)
	}
	return w, harnessRepo, sha, a
}

// An interventionist writes the harness repositories and the harness
// config, and nothing else; secrets stay hidden.
func TestInterventionistIsConfinedWide(t *testing.T) {
	needLandlock(t)
	w, harnessRepo, _, _ := interventionWorld(t)
	fixInstalledVersion(t, "x")
	config := filepath.Dir(ConfigPath(w.home))
	outside := filepath.Join(w.home, "outside.txt")
	script := strings.Join([]string{
		"echo fix > " + filepath.Join(harnessRepo, "fix.txt") + " && echo repo-ok",
		"echo [root] > " + filepath.Join(config, "note.toml") + " && echo config-ok",
		"(echo x > " + outside + ") 2>/dev/null || echo home-denied",
		"(echo x > " + filepath.Join(w.repo, "other.txt") + ") 2>/dev/null || echo other-repo-denied",
		"(cat " + filepath.Join(w.home, ".ssh", "id_ed25519") + ") 2>/dev/null || echo ssh-denied",
		"echo done > \"$C3PO_ROOT_SUMMARY\"",
	}, "; ")
	w.broker.Config.Agents = map[string]agentConfig{"claude": {Binary: "/bin/sh", RootArgs: []string{"-c", script}}}
	out, errs, code := w.operator("run", "1")
	if code != 0 {
		t.Fatalf("run: %s %s", out, errs)
	}
	for _, want := range []string{"repo-ok", "config-ok", "home-denied", "other-repo-denied", "ssh-denied"} {
		if !strings.Contains(out, want) {
			t.Fatalf("interventionist output lacks %s:\n%s\n%s", want, out, errs)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("the interventionist wrote the home")
	}
	runs, _ := rootRuns("r.id = 1")
	if runs[0].Mode != "interventionist" || runs[0].EndedAt == 0 {
		t.Fatalf("run %+v", runs[0])
	}
	if requestStatus(t, "1") != "released" {
		t.Fatal("an intervention resolved without its checks")
	}
}

// An intervention resolves only when its change exists at the commit, the
// installed c3po is that commit, and the checks pass.
func TestResolvingAnIntervention(t *testing.T) {
	w, harnessRepo, sha, a := interventionWorld(t)
	installed := "0000000000000000000000000000000000000000"
	old := installedCommit
	installedCommit = func([]string) (string, error) { return installed, nil }
	t.Cleanup(func() { installedCommit = old })
	resolve := func(args ...string) (string, int) {
		_, errs, code := w.operator(append([]string{"resolve", "1", "--repo", harnessRepo, "--commit", sha}, args...)...)
		return errs, code
	}
	for _, c := range []struct {
		args []string
		why  string
	}{
		{[]string{"--change", "no-such-change"}, "no OpenSpec change"},
		{[]string{"--change", "let-push-tags"}, "not the reviewed"},
	} {
		if errs, code := resolve(c.args...); code == 0 || !strings.Contains(errs, c.why) {
			t.Fatalf("%v: %s", c.args, errs)
		}
	}
	installed = sha + "-dirty"
	if errs, code := resolve("--change", "let-push-tags"); code == 0 || !strings.Contains(errs, "not the reviewed") {
		t.Fatalf("a dirty install resolved: %s", errs)
	}
	installed = sha
	if _, errs, code := w.operator("resolve", "1", "--repo", w.repo, "--commit", sha, "--change", "let-push-tags"); code == 0 || !strings.Contains(errs, "not a harness repository") {
		t.Fatalf("another repo: %s", errs)
	}
	if errs, code := resolve("--change", "let-push-tags", "--guard", "git"); code == 0 || !strings.Contains(errs, "no guard git") {
		t.Fatalf("a missing guard: %s", errs)
	}
	if err := RecordGuard(Guard{Name: "git", Kind: "refuse", FailureClass: "push", Evidence: "e", RemovalCondition: "r"}); err != nil {
		t.Fatal(err)
	}
	w.broker.Config.Root.Checks = []string{"test -f main.go", "false"}
	if errs, code := resolve("--change", "let-push-tags", "--guard", "git"); code == 0 || !strings.Contains(errs, `check "false" failed`) {
		t.Fatalf("a failing check: %s", errs)
	}
	if requestStatus(t, "1") != "released" {
		t.Fatal("a refused resolve moved the request")
	}
	w.broker.Config.Root.Checks = []string{"test -f main.go && test -d openspec/changes/let-push-tags"}
	if errs, code := resolve("--change", "let-push-tags", "--guard", "git"); code != 0 {
		t.Fatalf("resolve: %s", errs)
	}
	r, _ := rootRequest(1)
	if r.Status != "resolved" || r.ChangeRef != "let-push-tags@"+sha {
		t.Fatalf("request %+v", r)
	}
	if n, _ := countWhere("harness_guard", "name = 'git' AND request_id = 1"); n != 1 {
		t.Fatal("the guard does not record the intervention")
	}
	if n := w.desk.noticesFor(a); len(n) == 0 || !strings.Contains(n[len(n)-1], "restart this agent") {
		t.Fatalf("the requester was not told to restart: %q", n)
	}
	if out, _ := git(harnessRepo, "worktree", "list"); strings.Count(out, "\n") != 0 {
		t.Fatalf("the checkout was left behind: %s", out)
	}
	if !changeAt(harnessRepo, sha, "let-push-tags") || changeAt(harnessRepo, sha, "let-push") {
		t.Fatal("changeAt")
	}
	writeFile(t, filepath.Join(harnessRepo, "openspec", "changes", "archive", "2026-12-10-old-fix", "proposal.md"), "why\n")
	git(harnessRepo, "add", "-A")
	git(harnessRepo, "-c", "user.name=t", "-c", "user.email=t@x", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "archive")
	head, _ := git(harnessRepo, "rev-parse", "HEAD")
	if !changeAt(harnessRepo, head, "old-fix") || changeAt(harnessRepo, head, "fix") {
		t.Fatal("changeAt for an archived change")
	}
}
