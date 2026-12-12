package harness

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/harness/internal/seal"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// An interventionist changes the harness so a blocked agent can continue.
// It is confined, widely: the harness repositories and the harness config
// are writable, everything else is read-only, and secrets stay hidden. An
// intervention is resolved only when its change is specified, checked, and
// installed by the operator from the reviewed commit.

// defaultRootChecks are the [root] checks when the config names none: the
// escape tests (escape_test.go, the wide sandbox, and the jfdi key), the
// lever test, then the full suite.
var defaultRootChecks = []string{
	"go test ./harness/ -count=1 -run 'Escape|Tmux|Secrets|ReadOnlyInside|SaveASkill|Interventionist|NoAgentStartsJfdi|Lever'",
	"go test ./...",
}

// interventionPolicy is the wide sandbox of an interventionist run whose
// scratch is dir.
func (b *Broker) interventionPolicy(p Profile, dir string) landlock.Policy {
	writable := []string{dir, filepath.Dir(ConfigPath(b.Host.Home))}
	for _, repo := range b.Config.rootRepos(b.Host.Home) {
		if info, err := os.Stat(repo); err == nil && info.IsDir() {
			writable = append(writable, repo)
		}
	}
	writable = append(writable, p.State...)
	return landlock.Policy{
		Writable: writable,
		Locked:   p.Locked,
		Hidden:   append(b.Host.Hidden(), b.Config.othersState(p.Name, b.Host.Home)...),
		Devices:  devices,
	}
}

// interventionist is the confined command of an interventionist run and
// its environment: the escape-socket variables and the 1Password token
// are gone, and temporary files and caches go to the run's directory.
func (b *Broker) interventionist(run RootRun, p Profile, bin string, argv, env []string) (*exec.Cmd, []string, error) {
	dir := filepath.Join(b.Root, "root-runs", itoa(run.ID))
	for _, d := range []string{filepath.Join(dir, "tmp"), filepath.Join(dir, "cache"), filepath.Dir(ConfigPath(b.Host.Home))} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, nil, err
		}
	}
	policy, err := json.Marshal(b.interventionPolicy(p, dir))
	if err != nil {
		return nil, nil, err
	}
	drop := map[string]bool{"TMPDIR": true, "GOCACHE": true, "XDG_CACHE_HOME": true}
	for _, list := range [][]string{strippedEnv, tokenVars} {
		for _, name := range list {
			drop[name] = true
		}
	}
	var out []string
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); !drop[name] {
			out = append(out, kv)
		}
	}
	out = append(out, "TMPDIR="+filepath.Join(dir, "tmp"), "XDG_CACHE_HOME="+filepath.Join(dir, "cache"), "GOCACHE="+filepath.Join(dir, "cache", "go-build"))
	args := []string{"__confine"}
	if b.AllowKernelGaps {
		args = append(args, allowKernelGaps)
	}
	cmd := exec.Command(b.Self, append(append(args, string(policy), "--", bin), argv...)...)
	cmd.SysProcAttr = seal.Namespace()
	return cmd, out, nil
}

// installedCommit is the commit the c3po on the operator's PATH was built
// from, with -dirty when its tree was modified, read from its Go build
// info.
var installedCommit = func(env []string) (string, error) {
	bin, err := agentBinary("c3po", envValue(env, "PATH"))
	if err != nil {
		return "", err
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return "", err
	}
	revision, modified := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if revision == "" {
		return "", fmt.Errorf("%s carries no build commit", bin)
	}
	if modified {
		revision += "-dirty"
	}
	return revision, nil
}

const resolveUsage = "usage: c3po harness root resolve <request> --repo <harness repo> --commit <sha> --change <openspec change> [--guard <name>]..."

type resolveRequest struct {
	id                   int
	repo, commit, change string
	guards               []string
}

func parseResolve(args []string) (resolveRequest, error) {
	var r resolveRequest
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") && i+1 < len(args) {
			i++
			switch a {
			case "--repo":
				r.repo = args[i]
			case "--commit":
				r.commit = args[i]
			case "--change":
				r.change = args[i]
			case "--guard":
				r.guards = append(r.guards, args[i])
			default:
				return r, fmt.Errorf("%s", resolveUsage)
			}
			continue
		}
		if r.id != 0 {
			return r, fmt.Errorf("%s", resolveUsage)
		}
		r.id, _ = strconv.Atoi(a)
	}
	if r.id < 1 || r.repo == "" || r.commit == "" || r.change == "" {
		return r, fmt.Errorf("%s", resolveUsage)
	}
	return r, nil
}

// rootResolve closes a released intervention when every condition holds,
// and names the first that does not.
func (b *Broker) rootResolve(args []string, stdout, stderr io.Writer) int {
	r, err := parseResolve(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	req, sha, why := b.resolvable(r)
	if why == "" {
		why = b.runRootChecks(r.repo, sha, stdout)
	}
	if why != "" {
		fmt.Fprintf(stderr, "c3po: resolve: intervention %d stays %s: %s\n", r.id, or(req.Status, "unresolved"), why)
		return 1
	}
	sql := fmt.Sprintf("UPDATE harness_root_request SET status = 'resolved', resolved_at = %d, change_ref = %s WHERE id = %d AND status = 'released'",
		now(), q(r.change+"@"+sha), r.id)
	for _, g := range r.guards {
		sql += fmt.Sprintf(";\nUPDATE harness_guard SET request_id = %d WHERE name = %s", r.id, q(g))
	}
	if err := sqlxdb.Exec(sql); err != nil {
		fmt.Fprintln(stderr, "c3po: resolve:", err)
		return 1
	}
	if req.Peer != "" {
		_ = b.desk().Notice(req.Peer, fmt.Sprintf("intervention %d resolved by %s at %.12s: restart this agent to run the new harness", r.id, r.change, sha))
	}
	fmt.Fprintf(stdout, "resolved intervention %d: %s at %s\n", r.id, r.change, sha)
	return 0
}

// resolvable checks everything but the test commands: the request, the
// repository, the commit, the change at it, the installed binary, and the
// guards. It returns why not, or "".
func (b *Broker) resolvable(r resolveRequest) (RootRequest, string, string) {
	req, err := rootRequest(r.id)
	switch {
	case err != nil:
		return req, "", err.Error()
	case req.Kind != "intervention":
		return req, "", fmt.Sprintf("request %d is a %s, not an intervention", r.id, req.Kind)
	case req.Status != "released":
		return req, "", fmt.Sprintf("request %d is %s; only a released intervention resolves", r.id, req.Status)
	}
	repo := resolvedRoot(r.repo)
	harnessRepo := false
	for _, h := range b.Config.rootRepos(b.Host.Home) {
		harnessRepo = harnessRepo || (repo != "" && resolvedRoot(h) == repo)
	}
	if !harnessRepo {
		return req, "", fmt.Sprintf("%s is not a harness repository under [root] repos", r.repo)
	}
	sha, err := git(repo, "rev-parse", "--verify", "--quiet", r.commit+"^{commit}")
	if err != nil || sha == "" {
		return req, "", fmt.Sprintf("%s is not a commit in %s", r.commit, repo)
	}
	if !changeAt(repo, sha, r.change) {
		return req, sha, fmt.Sprintf("no OpenSpec change %s at %s, open or archived", r.change, sha)
	}
	installed, err := installedCommit(operatorEnv(b.Env))
	if err != nil {
		return req, sha, "the installed c3po: " + err.Error()
	}
	if installed != sha {
		return req, sha, fmt.Sprintf("the installed c3po was built from %s, not the reviewed %s; the operator installs that commit first", installed, sha)
	}
	for _, g := range r.guards {
		if n, err := countWhere("harness_guard", "name = "+q(g)); err != nil || n == 0 {
			return req, sha, fmt.Sprintf("no guard %s", g)
		}
	}
	return req, sha, ""
}

// changeAt reports whether the OpenSpec change exists at sha, open or
// archived under a date.
func changeAt(repo, sha, change string) bool {
	out, err := git(repo, "ls-tree", "-d", "--name-only", sha, "openspec/changes/", "openspec/changes/archive/")
	if err != nil {
		return false
	}
	archived := regexp.MustCompile(`^openspec/changes/archive/\d{4}-\d{2}-\d{2}-` + regexp.QuoteMeta(change) + `$`)
	for _, line := range strings.Split(out, "\n") {
		if line == "openspec/changes/"+change || archived.MatchString(line) {
			return true
		}
	}
	return false
}

// runRootChecks runs each [root] check in a clean detached checkout of
// sha, with GOWORK=off and no SQLX_ENGINE, and returns the first failure.
func (b *Broker) runRootChecks(repo, sha string, stdout io.Writer) string {
	dir, err := os.MkdirTemp("", "c3po-resolve-")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(dir)
	tree := filepath.Join(dir, "tree")
	repo = resolvedRoot(repo)
	if _, err := git(repo, "worktree", "add", "--detach", "--quiet", tree, sha); err != nil {
		return err.Error()
	}
	defer func() { _, _ = git(repo, "worktree", "remove", "--force", tree) }()
	env := []string{"GOWORK=off"}
	for _, kv := range operatorEnv(b.Env) {
		if name, _, _ := strings.Cut(kv, "="); name != "SQLX_ENGINE" && name != "GOWORK" {
			env = append(env, kv)
		}
	}
	for _, check := range orList(b.Config.Root.Checks, defaultRootChecks) {
		cmd := exec.Command("/bin/sh", "-c", check)
		cmd.Dir, cmd.Env = tree, env
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			return fmt.Sprintf("check %q failed: %s: %s", check, err, strings.TrimSpace(tail(out.String(), 400)))
		}
		fmt.Fprintf(stdout, "check %s: passed\n", check)
	}
	return ""
}
