package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

var (
	ghNumber = regexp.MustCompile(`^[0-9]+$`)
	ghLimit  = regexp.MustCompile(`^[1-9][0-9]*$`)
	ghSlug   = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*/[A-Za-z0-9_.][A-Za-z0-9_.-]*$`)
	ghOid    = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

	ghWorkflow = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*$`)
	ghBranch   = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./-]*$`)
	ghSha      = regexp.MustCompile(`^[0-9A-Fa-f]{7,40}$`)
)

// The fixed --json field lists the broker reads pr view and run view with.
// The agent never names them.
const (
	prViewFields  = "number,title,url,state,isDraft,baseRefName,headRefName,headRefOid,mergeStateStatus,mergeCommit,statusCheckRollup"
	runViewFields = "databaseId,status,conclusion,headSha,headBranch,event,workflowName,url"
)

// ghPending is the one gh command a Session staged, as a JSON argv, in its
// deploy directory.
const ghPending = "gh.argv"

// ghRequest is what the agent named: the shape (two words), an optional
// pull request or run number, an optional --limit, an optional -R/--repo
// slug, which the broker matches but never passes on, and on run list the
// optional --workflow, --branch, and --commit filters.
type ghRequest struct {
	Shape    string
	Number   string
	Limit    string
	Repo     string
	Workflow string
	Branch   string
	Commit   string
	// Endpoint is the one argument of gh api.
	Endpoint string
}

// flag is the field of r the agent's flag name fills and the form its
// value must have, or nil when the agent may not pass that flag.
func (r *ghRequest) flag(name string) (*string, *regexp.Regexp) {
	switch name {
	case "--limit":
		return &r.Limit, ghLimit
	case "-R", "--repo":
		return &r.Repo, ghSlug
	case "--workflow":
		return &r.Workflow, ghWorkflow
	case "--branch":
		return &r.Branch, ghBranch
	case "--commit":
		return &r.Commit, ghSha
	}
	return nil, nil
}

// filtered reports whether r carries a run list filter.
func (r ghRequest) filtered() bool {
	return r.Workflow != "" || r.Branch != "" || r.Commit != ""
}

// ghRefusal is why the broker will not run gh with argv, or "" when argv is
// one of the allowed shapes; parseGH says which.
func ghRefusal(argv []string) string {
	_, why := parseGH(argv)
	return why
}

// parseGH is the request argv names, or why it is refused. The shapes are
// run list [--limit N], run view <run-id>, run watch <run-id>, pr list
// [--limit N], pr view, pr checks, or pr diff [<number>], pr status, and pr
// merge <number>. -R or --repo <owner/name> may follow run list, pr list,
// or a shape that names a number, and then the number is required. run
// list alone may also take --workflow <name>, --branch <name>, and
// --commit <sha>. Each flag comes once. No argument may hold a shell
// metacharacter, and no other flag is passed: --json, --jq, --template, a
// merge method, --admin, --auto, --delete-branch, and --body among them,
// since the broker composes every flag it runs. Everything else, the token,
// the login, aliases, gists, repos, keys, the API, pr close, and pr
// comment among it, is refused. pr create has its own shape,
// prCreateRefusal, and so does gh api, parseGHAPI.
func parseGH(argv []string) (ghRequest, string) {
	if prCreate(argv) {
		return ghRequest{Shape: "pr create"}, prCreateRefusal(argv[2:])
	}
	if len(argv) > 0 && argv[0] == "api" {
		return parseGHAPI(argv[1:])
	}
	var r ghRequest
	for _, a := range argv {
		if strings.ContainsAny(a, "!$`;|&<>\n") {
			return r, fmt.Sprintf("%q holds a shell metacharacter", a)
		}
	}
	var words []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if !strings.HasPrefix(a, "-") {
			words = append(words, a)
			continue
		}
		field, form := r.flag(a)
		switch {
		case field == nil:
			return r, fmt.Sprintf("the flag %q is not allowed; the agent passes only --limit <n>, -R/--repo <owner/name>, and on run list --workflow <name>, --branch <name>, and --commit <sha>, and the broker composes every other flag", a)
		case *field != "":
			return r, fmt.Sprintf("the flag %q is given twice", a)
		case i+1 >= len(argv) || !form.MatchString(argv[i+1]):
			return r, fmt.Sprintf("the flag %q needs a value of the form %s", a, form)
		}
		*field = argv[i+1]
		i++
	}
	r.Shape = strings.Join(words[:min(2, len(words))], " ")
	rest := words[min(2, len(words)):]
	if len(rest) == 1 && ghNumber.MatchString(rest[0]) {
		r.Number = rest[0]
	}
	if r.filtered() && r.Shape != "run list" {
		return r, "--workflow, --branch, and --commit go only with run list"
	}
	ok := false
	switch r.Shape {
	case "run list", "pr list":
		ok = len(rest) == 0
	case "pr status":
		ok = len(rest) == 0 && r.Limit == "" && r.Repo == ""
	case "run view", "run watch", "pr merge":
		ok = len(rest) == 1 && r.Number != "" && r.Limit == ""
	case "pr view", "pr checks", "pr diff":
		ok = (len(rest) == 0 && r.Repo == "" || len(rest) == 1 && r.Number != "") && r.Limit == ""
	}
	if !ok {
		return r, "it is not run list, run view <run-id>, run watch <run-id>, pr list, pr view, pr checks, pr diff, pr status, pr merge <number>, or pr create, and -R/--repo needs run list, pr list, or a pull request or run number"
	}
	return r, ""
}

// ghAPIMeta are the characters a gh api endpoint may not hold. ?, &, and =
// may stand in a query string: the broker execs gh, and no shell reads it.
const ghAPIMeta = "!$`;|<>\n"

// parseGHAPI reads gh api <endpoint> [-X GET | --method GET], args being
// the words after api. The endpoint is one argument that does not start
// with -; the method, when given, is GET and given once. Any other method,
// a field (-f, -F, --field, --raw-field), --input, --jq, --template,
// --paginate, any other flag, and a second positional are refused, so the
// request only reads.
func parseGHAPI(args []string) (ghRequest, string) {
	r := ghRequest{Shape: "api"}
	method := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-X" || a == "--method":
			if method != "" {
				return r, "gh api takes -X GET or --method GET once"
			}
			if i+1 >= len(args) || args[i+1] != "GET" {
				return r, fmt.Sprintf("gh api %s takes only GET; the broker runs no write", a)
			}
			method = "GET"
			i++
		case strings.HasPrefix(a, "-"):
			return r, fmt.Sprintf("the flag %q is not allowed with gh api; it takes one endpoint and -X GET or --method GET", a)
		case r.Endpoint != "":
			return r, fmt.Sprintf("gh api takes one endpoint, not also %q", a)
		case strings.ContainsAny(a, ghAPIMeta):
			return r, fmt.Sprintf("%q holds a shell metacharacter", a)
		default:
			r.Endpoint = a
		}
	}
	if r.Endpoint == "" {
		return r, "gh api needs an endpoint"
	}
	return r, ""
}

// argv is the gh command line the broker runs for r: the shape, the
// number, --repo with the broker's own slug when it has one, --limit, the
// run list filters, and the flags the broker owns, the fixed --json of pr
// view and run view and --exit-status of run watch. pr create runs as the
// agent gave it, since prCreateRefusal allows only its fixed flags.
func (r ghRequest) argv(agent []string, slug string) []string {
	switch r.Shape {
	case "pr create":
		return agent
	case "api":
		return []string{"api", "--method", "GET", r.Endpoint}
	}
	argv := strings.Fields(r.Shape)
	if r.Number != "" {
		argv = append(argv, r.Number)
	}
	if slug != "" {
		argv = append(argv, "--repo", slug)
	}
	for _, f := range [][2]string{{"--limit", r.Limit}, {"--workflow", r.Workflow}, {"--branch", r.Branch}, {"--commit", r.Commit}} {
		if f[1] != "" {
			argv = append(argv, f[0], f[1])
		}
	}
	switch r.Shape {
	case "pr view":
		argv = append(argv, "--json", prViewFields)
	case "run view":
		argv = append(argv, "--json", runViewFields)
	case "run watch":
		argv = append(argv, "--exit-status")
	}
	return argv
}

// slugOf is owner/name of a git remote URL: https, ssh://, or
// user@host:owner/name, with or without .git. A local path has none.
func slugOf(url string) (string, error) {
	u := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(url), "/"), ".git")
	var path string
	if _, rest, ok := strings.Cut(u, "://"); ok {
		_, path, _ = strings.Cut(rest, "/")
	} else if host, rest, ok := strings.Cut(u, ":"); ok && !strings.Contains(host, "/") {
		path = rest
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 2 {
		if slug := parts[len(parts)-2] + "/" + parts[len(parts)-1]; ghSlug.MatchString(slug) {
			return slug, nil
		}
	}
	return "", fmt.Errorf("origin %q is not a GitHub owner/name", url)
}

// originSlug is owner/name of the origin of the repo holding dir.
func originSlug(dir string) (string, error) {
	url, err := git(dir, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	return slugOf(url)
}

// ghRepo is the owner/name the broker passes to gh as --repo. With asked
// empty it is the origin of the Session's worktree. Otherwise asked must
// equal, ignoring case, the origin of the worktree or of a repo listed
// under [[task]], and the result is that origin as git spells it, never
// the agent's string. It returns why when there is none.
func (b *Broker) ghRepo(s *Session, asked string) (string, string) {
	own, err := originSlug(s.Worktree)
	if asked == "" {
		if err != nil {
			return "", fmt.Sprintf("this Session's worktree has no GitHub origin (%v)", err)
		}
		return own, ""
	}
	if err == nil && strings.EqualFold(own, asked) {
		return own, ""
	}
	for _, t := range b.Config.Tasks {
		if slug, err := originSlug(expand(t.Repo, b.Host.Home)); err == nil && strings.EqualFold(slug, asked) {
			return slug, ""
		}
	}
	return "", fmt.Sprintf("%s is not the origin of this Session's worktree or of a repo under [[task]] in %s", asked, ConfigPath(b.Host.Home))
}

// promoteMethod is the merge method of the first [[task.promote]] rule
// for a pull request from head into base on slug, taken from the [[task]]
// entries whose origin is slug, or "" when none matches.
func (b *Broker) promoteMethod(slug, base, head string) string {
	for _, t := range b.Config.Tasks {
		if len(t.Promote) == 0 {
			continue
		}
		if own, err := originSlug(expand(t.Repo, b.Host.Home)); err != nil || !strings.EqualFold(own, slug) {
			continue
		}
		if m := t.promoteMethod(base, head); m != "" {
			return m
		}
	}
	return ""
}

// ghPR is the broker's fixed read of a pull request.
type ghPR struct {
	State             string    `json:"state"`
	IsDraft           bool      `json:"isDraft"`
	BaseRefName       string    `json:"baseRefName"`
	HeadRefName       string    `json:"headRefName"`
	HeadRefOid        string    `json:"headRefOid"`
	MergeStateStatus  string    `json:"mergeStateStatus"`
	MergeCommit       *ghCommit `json:"mergeCommit"`
	StatusCheckRollup []ghCheck `json:"statusCheckRollup"`
}

type ghCommit struct {
	Oid string `json:"oid"`
}

// ghCheck is one rollup entry: a check run has a conclusion once it
// completes, a commit status has a state.
type ghCheck struct {
	Name       string `json:"name"`
	Context    string `json:"context"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

// notGreen is why the pull request's checks do not let the broker merge
// it, or "" when mergeStateStatus is CLEAN and every rollup entry, of at
// least one, concluded SUCCESS, NEUTRAL, or SKIPPED.
func (pr ghPR) notGreen() string {
	if pr.MergeStateStatus != "CLEAN" {
		return "mergeStateStatus is " + or(pr.MergeStateStatus, "empty") + ", not CLEAN"
	}
	if len(pr.StatusCheckRollup) == 0 {
		return "no check reported on it"
	}
	for _, c := range pr.StatusCheckRollup {
		result := c.Conclusion
		if result == "" {
			result = c.State
		}
		switch result {
		case "SUCCESS", "NEUTRAL", "SKIPPED":
		case "":
			return fmt.Sprintf("check %s has not concluded", or(c.Name, c.Context))
		default:
			return fmt.Sprintf("check %s is %s", or(c.Name, c.Context), result)
		}
	}
	return ""
}

// readPR is the broker's fixed read of pull request number on slug.
func readPR(bin string, env []string, dir, number, slug string) (ghPR, error) {
	cmd := exec.Command(bin, "pr", "view", number, "--repo", slug, "--json", prViewFields)
	cmd.Dir, cmd.Env = dir, env
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return ghPR{}, fmt.Errorf("gh pr view %s --repo %s: %v %s", number, slug, err, strings.TrimSpace(errb.String()))
	}
	var pr ghPR
	if err := json.Unmarshal(out, &pr); err != nil {
		return ghPR{}, fmt.Errorf("gh pr view %s --repo %s: %v", number, slug, err)
	}
	return pr, nil
}

// composedMerge reports whether argv is a merge the broker composed: pr
// merge <number> --repo <owner/name> --<method> --match-head-commit <oid>.
func composedMerge(argv []string) bool {
	if len(argv) != 8 || argv[0] != "pr" || argv[1] != "merge" || !ghNumber.MatchString(argv[2]) ||
		argv[3] != "--repo" || !ghSlug.MatchString(argv[4]) || argv[6] != "--match-head-commit" || !ghOid.MatchString(argv[7]) {
		return false
	}
	switch argv[5] {
	case "--squash", "--merge", "--rebase":
		return true
	}
	return false
}

// mergedCheck re-reads the pull request after a merge and is a passed
// Check naming the merge commit only when its state is MERGED.
func mergedCheck(bin string, env []string, dir, number, slug string) Check {
	pr, err := readPR(bin, env, dir, number, slug)
	switch {
	case err != nil:
		return Check{Name: "merged", Result: "failed", Detail: err.Error()}
	case pr.State != "MERGED":
		return Check{Name: "merged", Result: "failed", Detail: "state " + pr.State}
	case pr.MergeCommit == nil || pr.MergeCommit.Oid == "":
		return Check{Name: "merged", Result: "failed", Detail: "no merge commit"}
	}
	return Check{Name: "merged", Result: "passed", Detail: pr.MergeCommit.Oid}
}

// prCreate reports whether argv is gh pr create.
func prCreate(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "pr" && argv[1] == "create"
}

// prCreateRefusal is why the broker will not run gh pr create with args, or
// "" when args is --title <text> --body <text> or --fill, each with an
// optional --draft and --base <branch>, each flag once. gh runs by exec,
// not a shell, so a title or body may hold any punctuation, but not a
// newline, and may not be empty. Every other argument keeps the
// metacharacter ban. --repo, -R, --head, --body-file, --web, --title=...,
// and any other flag are refused, so gh opens the pull request from the
// checked-out branch, which the broker requires to be the Session's.
func prCreateRefusal(args []string) string {
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.ContainsAny(a, "!$`;|&<>\n") {
			return fmt.Sprintf("%q holds a shell metacharacter", a)
		}
		if seen[a] {
			return fmt.Sprintf("the flag %q is given twice", a)
		}
		seen[a] = true
		switch a {
		case "--fill", "--draft":
		case "--title", "--body":
			if i+1 >= len(args) {
				return a + " needs a value"
			}
			i++
			if strings.TrimSpace(args[i]) == "" {
				return a + " is empty"
			}
			if strings.ContainsAny(args[i], "\r\n") {
				return a + " holds a newline"
			}
		case "--base":
			if i+1 >= len(args) {
				return "--base needs a branch"
			}
			i++
			if err := refName("base", args[i]); err != nil {
				return err.Error()
			}
		default:
			return fmt.Sprintf("pr create takes only --title <text> --body <text> or --fill, with --draft and --base <branch>, not %q", a)
		}
	}
	if seen["--fill"] == (seen["--title"] || seen["--body"]) || seen["--title"] != seen["--body"] {
		return "pr create takes either --title <text> --body <text> or --fill"
	}
	return ""
}

// ghCommand is c3po harness gh. Inside a Session it asks the broker, which
// runs the real gh outside the sandbox. apply --session <id> --expect-hash
// <sha256> is the operator running the gh command a Session staged, and is
// refused inside a Session. Outside a Session anything else execs gh here.
func ghCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "apply" {
		return operatorApply("gh", args, stderr, func(b *Broker, id, hash string) int {
			return b.ghApply(id, hash, stdout, stderr)
		})
	}
	if brokerwire.Socket() != "" {
		return toBroker("gh", args, stdout, stderr)
	}
	bin, err := agentBinary("gh", os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{"gh"}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// gh runs one allowed gh command for the Session outside the sandbox, with
// the operator's environment so the keyring login is visible, always in the
// Session's worktree. A command parseGH refuses, a -R/--repo that ghRepo
// does not reach, or a request made from outside the worktree is refused
// and gh is not started; so is pr create unless the worktree's HEAD is the
// Session's own branch. The broker runs the argv it composes, not the
// agent's. The request is recorded as a run Step. A read, run watch
// included, is verified: the fixed read is its whole effect. pr create is
// reversible: the broker did not judge the title or body. pr merge is
// prMerge.
func (b *Broker) gh(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"gh"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "gh", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	r, why := parseGH(req.Args)
	if why != "" {
		return refuse(detail+": "+why+"; the broker does not run it", 1)
	}
	if req.Dir != "" && !s.ownsDir(req.Dir) {
		return refuse(fmt.Sprintf("%s was asked from %s, outside this Session's worktree, scratch, and build directory; the broker does not run it", detail, req.Dir), 1)
	}
	slug := ""
	if r.Repo != "" || r.Shape == "pr merge" || r.Shape == "run watch" {
		if slug, why = b.ghRepo(s, r.Repo); why != "" {
			return refuse(detail+": "+why+"; the broker does not run it", 1)
		}
	}
	kind := leverVerified
	if r.Shape == "pr create" {
		kind = leverReversible
		head, err := git(s.Worktree, "rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return refuse(fmt.Sprintf("%s: %v; the broker does not run it", detail, err), 1)
		}
		if head != s.Branch {
			return refuse(fmt.Sprintf("%s: the worktree is on %s, not this Session's branch %s; the broker does not run it", detail, head, s.Branch), 1)
		}
	}
	env := operatorEnv(b.Env)
	bin, err := agentBinary("gh", envValue(env, "PATH"))
	if err != nil {
		return refuse(err.Error(), 127)
	}
	if r.Shape == "pr merge" {
		return b.prMerge(s, r.Number, slug, bin, env, detail, refuse, stdout, stderr)
	}
	cmd := exec.Command(bin, r.argv(req.Args, slug)...)
	cmd.Dir = s.Worktree
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	if err := recordStep(s.ID, "run", "executed", detail, []Check{{Name: "gh", Result: "allowed"}, exitCheck(code), lever(kind)}); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// prMerge merges pull request number on slug only as the operator's
// [[task.promote]] rules say. It reads the pull request with the broker's
// fixed fields and refuses, merging nothing, one that is not open, is a
// draft, matches no rule, or has no 40-hex head. When mergeStateStatus is
// CLEAN and every check of at least one concluded success, neutral, or
// skipped, it runs gh pr merge <number> --repo <slug> --<method>
// --match-head-commit <head oid>, re-reads the pull request, and requires
// MERGED: the Step is verified and names the merge commit. Otherwise it
// merges nothing and stages that exact argv for the operator, stageGH.
func (b *Broker) prMerge(s *Session, number, slug, bin string, env []string, detail string, refuse func(string, int) int, stdout, stderr io.Writer) int {
	pr, err := readPR(bin, env, s.Worktree, number, slug)
	if err != nil {
		return refuse(fmt.Sprintf("%s: %v; the broker does not merge it", detail, err), 1)
	}
	if pr.State != "OPEN" || pr.IsDraft {
		state := pr.State
		if pr.IsDraft {
			state = "a draft"
		}
		return refuse(fmt.Sprintf("%s: %s#%s is %s, not open; the broker does not merge it", detail, slug, number, state), 1)
	}
	method := b.promoteMethod(slug, pr.BaseRefName, pr.HeadRefName)
	if method == "" {
		return refuse(fmt.Sprintf("%s: no [[task.promote]] rule for %s in %s merges %s into %s; the broker does not merge it",
			detail, slug, ConfigPath(b.Host.Home), pr.HeadRefName, pr.BaseRefName), 1)
	}
	if !ghOid.MatchString(pr.HeadRefOid) {
		return refuse(fmt.Sprintf("%s: head oid %q is not a commit id; the broker does not merge it", detail, pr.HeadRefOid), 1)
	}
	argv := []string{"pr", "merge", number, "--repo", slug, "--" + method, "--match-head-commit", pr.HeadRefOid}
	if why := pr.notGreen(); why != "" {
		return b.stageGH(s, argv, why, detail, refuse, stdout, stderr)
	}
	cmd := exec.Command(bin, argv...)
	cmd.Dir = s.Worktree
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	exit := exitCheck(code)
	merged := Check{Name: "merged", Result: "failed", Detail: "gh pr merge failed"}
	if code == 0 {
		merged = mergedCheck(bin, env, s.Worktree, number, slug)
	}
	if merged.Result == "passed" {
		fmt.Fprintf(stdout, "merged %s#%s, %s into %s with %s, as %s\n", slug, number, pr.HeadRefName, pr.BaseRefName, method, merged.Detail)
	} else {
		fmt.Fprintf(stderr, "c3po: broker: %s#%s is not merged: %s\n", slug, number, merged.Detail)
		code = max(code, 1)
	}
	checks := []Check{{Name: "gh", Result: "allowed"},
		{Name: "pr", Result: "passed", Detail: fmt.Sprintf("open, %s into %s, %s, %d checks green", pr.HeadRefName, pr.BaseRefName, pr.MergeStateStatus, len(pr.StatusCheckRollup))},
		{Name: "method", Result: "passed", Detail: method}, exit, merged, lever(leverVerified)}
	if err := recordStep(s.ID, "run", "executed", strings.Join(append([]string{"gh"}, argv...), " "), checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// stageGH writes argv, a merge the broker composed and did not run because
// of why, to the Session's deploy directory, replacing any earlier gh
// stage, prints its SHA-256 with the line c3po harness gh apply --session
// <id> --expect-hash <sha256>, and copies that line to the operator's
// clipboard. The Step's lever is reversible: a stage.
func (b *Broker) stageGH(s *Session, argv []string, why, detail string, refuse func(string, int) int, stdout, stderr io.Writer) int {
	body, err := json.Marshal(argv)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	b.mu.Lock()
	dir, err := makeDeployDir(s.Worktree)
	pending := filepath.Join(dir, ghPending)
	if err == nil {
		err = writePrivate(pending, body)
	}
	b.mu.Unlock()
	if err != nil {
		return refuse(err.Error(), 1)
	}
	command := strings.Join(append([]string{"gh"}, argv...), " ")
	checks := []Check{{Name: "gh", Result: "allowed"}, {Name: "checks", Result: "failed", Detail: why},
		{Name: "stage", Result: "passed", Detail: pending}, lever(leverReversible)}
	if err := recordStep(s.ID, "run", "executed", "stage "+command, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	fmt.Fprintf(stderr, "c3po: broker: %s: %s, so the broker does not merge it\n", detail, why)
	hash := stageHash(body)
	apply := fmt.Sprintf("c3po harness gh apply --session %s --expect-hash %s", s.ID, hash)
	fmt.Fprintf(stdout, "staged %s, sha256 %s; operator applies with: %s\n", command, hash, apply)
	b.copyApplyLine(apply, stderr)
	return 0
}

// ghApply is the operator's c3po harness gh apply --session <id>
// --expect-hash <sha256>. It reads the one gh command that Session staged
// and refuses, running nothing, unless the SHA-256 of the staged file is
// hash and it is a merge the broker composed. Then it prints the command
// and runs it with the operator's environment in the operator's home. The
// --match-head-commit in it makes GitHub refuse the merge when the head
// moved since the stage. A merge that re-reads as MERGED consumes the
// stage; any other stays staged. It is a run Step on the Session whose
// lever is verified: the broker re-read the outcome.
func (b *Broker) ghApply(id, hash string, stdout, stderr io.Writer) int {
	s, err := stagedSession(id)
	if err != nil {
		fmt.Fprintln(stderr, "c3po harness gh apply:", err)
		return 1
	}
	detail := "apply gh"
	refuse := func(why string, code int) int {
		fmt.Fprintln(stderr, "c3po harness gh apply:", why)
		if err := refuseStep(s.ID, "run", detail, "gh", why); err != nil {
			fmt.Fprintf(stderr, "c3po: record: %s\n", err)
		}
		return code
	}
	pending := filepath.Join(deployDir(s.Worktree), ghPending)
	body, err := readStaged(pending)
	if err != nil {
		return refuse(err.Error(), 1)
	}
	if err := checkStageHash(body, hash); err != nil {
		return refuse(err.Error(), 1)
	}
	var argv []string
	if err := json.Unmarshal(body, &argv); err != nil {
		return refuse(fmt.Sprintf("%s: %v", pending, err), 1)
	}
	command := strings.Join(append([]string{"gh"}, argv...), " ")
	detail = "apply " + command
	if !composedMerge(argv) {
		return refuse(fmt.Sprintf("%s does not hold a merge the broker composed", pending), 1)
	}
	env := operatorEnv(b.Env)
	bin, err := agentBinary("gh", envValue(env, "PATH"))
	if err != nil {
		return refuse(err.Error(), 127)
	}
	fmt.Fprintln(stdout, command)
	cmd := exec.Command(bin, argv...)
	cmd.Dir = b.Host.Home
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	code := exitCode(cmd.Run())
	exit := exitCheck(code)
	merged := Check{Name: "merged", Result: "failed", Detail: "gh pr merge failed"}
	if code == 0 {
		merged = mergedCheck(bin, env, b.Host.Home, argv[2], argv[4])
	}
	if merged.Result == "passed" {
		_ = os.Remove(pending)
		fmt.Fprintf(stdout, "merged %s#%s as %s\n", argv[4], argv[2], merged.Detail)
	} else {
		fmt.Fprintf(stderr, "c3po harness gh apply: %s#%s is not merged: %s; it stays staged\n", argv[4], argv[2], merged.Detail)
		code = max(code, 1)
	}
	checks := []Check{{Name: "gh", Result: "allowed"}, exit, merged, lever(leverVerified)}
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: record: %s\n", err)
	}
	return code
}
