package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/harness/internal/seal"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// awsWait bounds one aws run; an s3 sync can take a while.
const awsWait = 30 * time.Minute

// awsCredentialEnv carry an AWS credential or point at one. They never
// reach a Session, and a request to the broker carries only arguments, so
// the broker's aws uses the operator's profiles and nothing the Session
// supplied.
var awsCredentialEnv = []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SHARED_CREDENTIALS_FILE"}

var (
	// awsChangeWords begin an operation that changes the account. A flag is
	// judged apart: --start-time on a read only narrows it.
	awsChangeWords = map[string]bool{"create": true, "delete": true, "put": true, "update": true, "modify": true,
		"terminate": true, "stop": true, "start": true, "upload": true, "deploy": true, "invoke": true, "run": true}
	// awsReadWords begin a service operation that only reads.
	awsReadWords = map[string]bool{"get": true, "list": true, "describe": true, "head": true}
	// awsLoginCommands sign in, write ~/.aws, or read its history.
	awsLoginCommands = map[string]bool{"login": true, "logout": true, "configure": true, "sso": true, "history": true}
	// awsLoginReads are the operations of awsLoginCommands that only read.
	awsLoginReads = map[string]bool{"configure list-profiles": true, "configure get": true,
		"sso list-accounts": true, "sso list-account-roles": true}
	// awsKeyNames are the configure names that hold a credential.
	awsKeyNames = map[string]bool{"aws_access_key_id": true, "aws_secret_access_key": true, "aws_session_token": true}
	// awsReadOps only read though their names do not start with a read word.
	awsReadOps = map[string]bool{"cloudtrail lookup-events": true}
	// awsCredentialOps hand out a credential or token, which stays with
	// the broker like the operator's own.
	awsCredentialOps = map[string]bool{"get-session-token": true, "get-federation-token": true, "get-delegated-access-token": true,
		"get-web-identity-token": true, "get-login-password": true, "get-login": true, "get-token": true,
		"get-authorization-token": true, "get-credentials-for-identity": true, "get-open-id-token": true,
		"get-open-id-token-for-developer-identity": true, "get-cluster-credentials": true,
		"get-cluster-credentials-with-iam": true, "get-role-credentials": true, "export-credentials": true,
		"generate-db-auth-token": true, "get-secret-value": true}
	// awsGlobalValueFlags take the next word as their value.
	awsGlobalValueFlags = map[string]bool{"--profile": true, "--region": true, "--output": true, "--query": true,
		"--color": true, "--cli-read-timeout": true, "--cli-connect-timeout": true, "--cli-binary-format": true, "--ca-bundle": true}
	// awsBoolFlags take no value.
	awsBoolFlags = map[string]bool{"--no-verify-ssl": true, "--no-paginate": true, "--no-sign-request": true,
		"--no-cli-pager": true, "--cli-auto-prompt": true, "--version": true, "--recursive": true, "--dryrun": true,
		"--dry-run": true, "--quiet": true, "--follow-symlinks": true, "--only-show-errors": true, "--exact-timestamps": true,
		"--size-only": true, "--human-readable": true, "--summarize": true, "--force-glacier-transfer": true,
		"--ignore-glacier-warnings": true, "--start-from-head": true}
	// awsTokenFlags would send the operator's session token to another
	// host or print it.
	awsTokenFlags = map[string]string{
		"--endpoint-url": "--endpoint-url sends the operator's signed requests and session token to another host",
		"--debug":        "--debug prints request headers, the operator's session token among them",
	}
)

// awsCall is an aws command line split into its words: the service and
// operation, the flag names, each flag's values, the words after the
// operation that are not a flag's first value, and every word that names
// a file:// input.
type awsCall struct {
	service, op string
	flags       []string
	values      map[string][]string
	positional  []string
	files       []string
}

// one is the value of the flag name when it is given exactly once with a
// value.
func (c awsCall) one(name string) (string, bool) {
	v := c.values[name]
	if len(v) != 1 || v[0] == "" {
		return "", false
	}
	return v[0], true
}

// awsConfig is the [aws] table: the uploads, ECS tasks, SSM commands, and
// IAM role policies the broker runs for a Session. None has a default, so
// with no entry every upload, every run, every send-command, and every
// put-role-policy stays refused.
type awsConfig struct {
	Uploads  []awsUpload     `toml:"upload"`
	Tasks    []awsTask       `toml:"task"`
	Commands []awsSSMCommand `toml:"command"`
	Policies []awsPolicy     `toml:"policy"`
}

// awsUpload is one [[aws.upload]] entry: s3 cp and s3 sync may upload a
// Session's files under s3://Bucket/Prefix with Profile, whose account
// must be Account.
type awsUpload struct {
	Profile string `toml:"profile"`
	Account string `toml:"account"`
	Bucket  string `toml:"bucket"`
	Prefix  string `toml:"prefix"`
}

// awsTask is one [[aws.task]] entry: ecs run-task may start Family on
// Cluster with Profile, whose account must be Account.
type awsTask struct {
	Profile string `toml:"profile"`
	Account string `toml:"account"`
	Cluster string `toml:"cluster"`
	Family  string `toml:"family"`
}

// awsSSMCommand is one [[aws.command]] entry: ssm send-command may run
// Document on Instance, and ssm get-command-invocation may read Instance,
// with Profile, whose account must be Account.
type awsSSMCommand struct {
	Profile  string `toml:"profile"`
	Account  string `toml:"account"`
	Instance string `toml:"instance"`
	Document string `toml:"document"`
}

// awsPolicy is one [[aws.policy]] entry: iam put-role-policy may put an
// inline policy on Role with Profile, whose account must be Account, when
// every action and resource in it is one of the Allow rows.
type awsPolicy struct {
	Profile string           `toml:"profile"`
	Account string           `toml:"account"`
	Role    string           `toml:"role"`
	Allow   []awsPolicyAllow `toml:"allow"`
}

// awsPolicyAllow is one [[aws.policy.allow]] row: Action on Resource, or
// on every resource that starts with Resource less a trailing *.
type awsPolicyAllow struct {
	Action   string `toml:"action"`
	Resource string `toml:"resource"`
}

// awsGrant is what an [[aws.upload]], [[aws.task]], [[aws.command]], or
// [[aws.policy]] entry lets one call do: what names it for the Step, the
// profile the call names and the account that profile must be, for an
// upload its local source, and for a role policy the entry, whose rows the
// document must stay within, and the --policy-document value.
type awsGrant struct {
	what, profile, account, source string
	policy                         *awsPolicy
	document                       string
}

var (
	awsAccountRE  = regexp.MustCompile(`^[0-9]{12}$`)
	awsBucketRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	awsRevisionRE = regexp.MustCompile(`^[0-9]+$`)
	awsInstanceRE = regexp.MustCompile(`^i-[0-9a-f]{8,17}$`)
	awsActionRE   = regexp.MustCompile(`^[a-z0-9-]+:[A-Za-z0-9]+$`)
	awsNameRE     = regexp.MustCompile(`^[A-Za-z0-9+=,.@_-]+$`)
)

// check refuses an [[aws.upload]], [[aws.task]], [[aws.command]], or
// [[aws.policy]] entry with an empty field, an account that is not twelve
// digits, a bucket that is not a bucket name, a prefix that is not a clean
// key ending in /, a family that names a revision, an instance that is not
// an instance id, a document with a space, or an allow row awsPolicy.check
// refuses.
func (c awsConfig) check() error {
	for _, u := range c.Uploads {
		switch {
		case u.Profile == "" || u.Account == "" || u.Bucket == "" || u.Prefix == "":
			return fmt.Errorf("[[aws.upload]] needs profile, account, bucket, and prefix")
		case !awsAccountRE.MatchString(u.Account):
			return fmt.Errorf("[[aws.upload]] account %q is not twelve digits", u.Account)
		case !awsBucketRE.MatchString(u.Bucket):
			return fmt.Errorf("[[aws.upload]] bucket %q is not an S3 bucket name", u.Bucket)
		case !strings.HasSuffix(u.Prefix, "/") || !cleanS3Key(u.Prefix):
			return fmt.Errorf("[[aws.upload]] prefix %q is not a key prefix ending in / with no empty, ., or .. segment", u.Prefix)
		}
	}
	for _, t := range c.Tasks {
		switch {
		case t.Profile == "" || t.Account == "" || t.Cluster == "" || t.Family == "":
			return fmt.Errorf("[[aws.task]] needs profile, account, cluster, and family")
		case !awsAccountRE.MatchString(t.Account):
			return fmt.Errorf("[[aws.task]] account %q is not twelve digits", t.Account)
		case strings.Contains(t.Family, ":"):
			return fmt.Errorf("[[aws.task]] family %q names a revision; name the family alone", t.Family)
		}
	}
	for _, m := range c.Commands {
		switch {
		case m.Profile == "" || m.Account == "" || m.Instance == "" || m.Document == "":
			return fmt.Errorf("[[aws.command]] needs profile, account, instance, and document")
		case !awsAccountRE.MatchString(m.Account):
			return fmt.Errorf("[[aws.command]] account %q is not twelve digits", m.Account)
		case !awsInstanceRE.MatchString(m.Instance):
			return fmt.Errorf("[[aws.command]] instance %q is not i- and 8 to 17 hexadecimal digits", m.Instance)
		case strings.ContainsFunc(m.Document, unicode.IsSpace):
			return fmt.Errorf("[[aws.command]] document %q holds a space", m.Document)
		}
	}
	for _, p := range c.Policies {
		if err := p.check(); err != nil {
			return err
		}
	}
	return nil
}

// check refuses an [[aws.policy]] entry with an empty field or no allow
// row, an account that is not twelve digits, an action that is not
// service:Action with no wildcard, or a resource that is empty, * alone,
// holds a space, or holds * other than as its last character.
func (p awsPolicy) check() error {
	switch {
	case p.Profile == "" || p.Account == "" || p.Role == "" || len(p.Allow) == 0:
		return fmt.Errorf("[[aws.policy]] needs profile, account, role, and one or more [[aws.policy.allow]] rows")
	case !awsAccountRE.MatchString(p.Account):
		return fmt.Errorf("[[aws.policy]] account %q is not twelve digits", p.Account)
	}
	for _, a := range p.Allow {
		star := strings.Index(a.Resource, "*")
		switch {
		case !awsActionRE.MatchString(a.Action):
			return fmt.Errorf("[[aws.policy.allow]] action %q is not service:Action with no wildcard", a.Action)
		case a.Resource == "" || a.Resource == "*" || strings.ContainsFunc(a.Resource, unicode.IsSpace):
			return fmt.Errorf("[[aws.policy.allow]] resource %q is empty, * alone, or holds a space", a.Resource)
		case star >= 0 && star != len(a.Resource)-1:
			return fmt.Errorf("[[aws.policy.allow]] resource %q holds * other than as its last character", a.Resource)
		}
	}
	return nil
}

// cleanS3Key reports whether key, less a trailing /, has no empty, ., or
// .. segment.
func cleanS3Key(key string) bool {
	for _, seg := range strings.Split(strings.TrimSuffix(key, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// awsCommand is c3po harness aws, which the aws shim in a Session runs.
// Inside a Session it is a request to the broker, the only party that
// reads ~/.aws. Outside a Session it runs the aws on PATH past the shims.
func awsCommand(args []string, stdout, stderr io.Writer) int {
	if brokerwire.Socket() != "" {
		return toBroker("aws", args, stdout, stderr)
	}
	bin, err := agentBinary("aws", os.Getenv("PATH"))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	err = syscall.Exec(bin, append([]string{"aws"}, args...), os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}

// parseAWS splits args. Before the operation only a global flag the
// broker knows may appear, since an unknown one might take the service
// name as its value.
func parseAWS(args []string) (awsCall, string) {
	c := awsCall{values: map[string][]string{}}
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if path, ok := fileInput(a); ok {
			c.files = append(c.files, path)
		}
		if !strings.HasPrefix(a, "--") {
			words = append(words, a)
			continue
		}
		name, value, joined := strings.Cut(a, "=")
		c.flags = append(c.flags, name)
		if len(words) < 2 && !awsGlobalValueFlags[name] && !awsBoolFlags[name] && awsTokenFlags[name] == "" {
			return c, fmt.Sprintf("%s before the operation is not a global flag the broker knows", name)
		}
		if !joined && !awsBoolFlags[name] && !strings.HasPrefix(name, "--no-") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			i++
			value = args[i]
			if path, ok := fileInput(args[i]); ok {
				c.files = append(c.files, path)
			}
		}
		c.values[name] = append(c.values[name], value)
	}
	if len(words) > 0 {
		c.service = words[0]
	}
	if len(words) > 1 {
		c.op, c.positional = words[1], words[2:]
	}
	return c, ""
}

// fileInput is the local path a file:// or fileb:// word names.
func fileInput(word string) (string, bool) {
	for _, scheme := range []string{"fileb://", "file://"} {
		if _, path, ok := strings.Cut(word, scheme); ok {
			return path, true
		}
	}
	return "", false
}

// awsRefusal is why the broker will not run aws with args, or "" when
// args is a read or a change cfg names. For a change it also returns the
// grant, whose account the broker checks before it runs. A local path is
// checked apart, by awsLocalPaths.
func awsRefusal(args []string, cfg awsConfig) (string, *awsGrant) {
	c, why := parseAWS(args)
	if why != "" {
		return why, nil
	}
	for _, f := range c.flags {
		if why := awsTokenFlags[f]; why != "" {
			return why, nil
		}
		if f == "--delete" {
			return "--delete deletes what the source lacks; the operator runs it outside the Session", nil
		}
	}
	switch {
	case c.service == "" || c.service == "help" || c.op == "help" || len(c.positional) == 1 && c.positional[0] == "help":
		return "", nil
	case awsLoginCommands[c.service]:
		return loginRefusal(c), nil
	case c.service == "s3":
		return s3Refusal(c, cfg)
	case c.service == "ssm" && c.op == "start-session":
		return "ssm start-session is a shell on the operator's machines, not a read", nil
	case c.service == "ssm" && (c.op == "send-command" || c.op == "get-command-invocation"):
		return cfg.commandRefusal(c)
	case c.service == "ecs" && c.op == "run-task":
		return cfg.taskRefusal(c)
	case c.service == "iam" && c.op == "put-role-policy":
		return cfg.policyRefusal(c)
	}
	return awsOpRefusal(c), nil
}

// loginRefusal allows the reads among the login commands: configure
// list-profiles, configure get of a name that holds no credential, and
// sso list-accounts and list-account-roles. The rest sign in or write
// ~/.aws.
func loginRefusal(c awsCall) string {
	read := awsLoginReads[c.service+" "+c.op]
	switch {
	case read && c.op == "list-profiles":
		read = len(c.positional) == 0
	case read && c.op == "get":
		if len(c.positional) != 1 {
			return "configure get takes one name"
		}
		name := c.positional[0]
		if awsKeyNames[strings.ToLower(name[strings.LastIndex(name, ".")+1:])] {
			return fmt.Sprintf("configure get %s prints a credential, and the operator's credentials stay with the broker", name)
		}
	}
	if read {
		return ""
	}
	return fmt.Sprintf("aws %s signs in or writes ~/.aws, and this Session has no desktop for a browser sign-in and cannot write ~/.aws; "+
		"the operator runs aws login in their own terminal, and the Session then reads with aws --profile <name>", c.service)
}

// awsCommandFlags are the flags ssm send-command and get-command-invocation
// may carry beside the global flags: the ones the entry fixes and the
// ones that name no target, instance, or document.
var awsCommandFlags = map[string]map[string]bool{
	"send-command":           {"--instance-ids": true, "--document-name": true, "--parameters": true, "--comment": true},
	"get-command-invocation": {"--instance-id": true, "--command-id": true, "--plugin-name": true},
}

// commandRefusal is why ssm send-command or get-command-invocation is not
// a command an [[aws.command]] entry names, or that entry's grant. The
// instance, the document, and the profile are the boundary; the
// parameters and the comment are the caller's.
func (cfg awsConfig) commandRefusal(c awsCall) (string, *awsGrant) {
	profile, _ := c.one("--profile")
	fixed := len(c.positional) == 0
	for _, f := range c.flags {
		fixed = fixed && (awsCommandFlags[c.op][f] || awsGlobalValueFlags[f] || awsBoolFlags[f])
	}
	if fixed {
		for _, m := range cfg.Commands {
			if profile == m.Profile && commandNames(c, m) {
				return "", &awsGrant{what: "ssm " + c.op + " on " + m.Instance + " with " + m.Document, profile: m.Profile, account: m.Account}
			}
		}
	}
	return fmt.Sprintf("ssm %s runs only with --instance-ids <instance> (one id), --document-name <document>, and --profile, "+
		"or for get-command-invocation --instance-id <instance>, --command-id, and --profile, each given once, that one "+
		"[[aws.command]] entry in the harness config names, beside only --parameters and --comment; "+
		"the operator runs any other command outside the Session", c.op), nil
}

// commandNames reports whether c names m's instance, and for send-command
// m's document, each once.
func commandNames(c awsCall, m awsSSMCommand) bool {
	if c.op == "get-command-invocation" {
		instance, _ := c.one("--instance-id")
		_, id := c.one("--command-id")
		return instance == m.Instance && id
	}
	instances, _ := c.one("--instance-ids")
	document, _ := c.one("--document-name")
	return instances == m.Instance && document == m.Document
}

// taskRefusal is why ecs run-task is not a task an [[aws.task]] entry
// names, or that entry's grant. The cluster, the task family, and the
// profile are the boundary; the network and overrides are the caller's.
func (cfg awsConfig) taskRefusal(c awsCall) (string, *awsGrant) {
	cluster, _ := c.one("--cluster")
	def, _ := c.one("--task-definition")
	profile, _ := c.one("--profile")
	family, rev, revised := strings.Cut(def, ":")
	if len(c.values["--cli-input-json"])+len(c.values["--cli-input-yaml"]) == 0 && (!revised || awsRevisionRE.MatchString(rev)) {
		for _, t := range cfg.Tasks {
			if cluster == t.Cluster && family == t.Family && profile == t.Profile {
				return "", &awsGrant{what: "ecs task " + t.Family + " on " + t.Cluster, profile: t.Profile, account: t.Account}
			}
		}
	}
	return "ecs run-task runs only with --cluster, --task-definition <family>[:<revision>], and --profile, each given once, " +
		"that one [[aws.task]] entry in the harness config names; the operator runs any other task outside the Session", nil
}

// awsPolicyFlags are the flags iam put-role-policy may carry beside the
// global flags.
var awsPolicyFlags = map[string]bool{"--role-name": true, "--policy-name": true, "--policy-document": true}

// policyRefusal is why iam put-role-policy is not a call an [[aws.policy]]
// entry names, or that entry's grant. The role and the profile are the
// boundary here; the broker judges the document against the entry's rows
// with policyDocument before it runs.
func (cfg awsConfig) policyRefusal(c awsCall) (string, *awsGrant) {
	role, _ := c.one("--role-name")
	profile, _ := c.one("--profile")
	name, _ := c.one("--policy-name")
	document, _ := c.one("--policy-document")
	fixed := len(c.positional) == 0 && awsNameRE.MatchString(name) && document != ""
	for _, f := range c.flags {
		fixed = fixed && (awsPolicyFlags[f] || awsGlobalValueFlags[f] || awsBoolFlags[f])
	}
	if fixed {
		for i, p := range cfg.Policies {
			if role == p.Role && profile == p.Profile {
				return "", &awsGrant{what: "iam role policy " + name + " on " + p.Role, profile: p.Profile, account: p.Account,
					policy: &cfg.Policies[i], document: document}
			}
		}
	}
	return "iam put-role-policy runs only with --role-name <role> and --profile <profile> that one [[aws.policy]] entry " +
		"in the harness config names, --policy-name <letters, digits, and +=,.@_->, and --policy-document <JSON or " +
		"file://path>, each given once, and no other flag; the operator runs any other policy outside the Session", nil
}

// awsPolicyMax bounds a policy document the broker reads; IAM takes far
// less.
const awsPolicyMax = 1 << 20

// policyDocument is the --policy-document grant names, read from the
// Session when it is file://, judged against the entry, and encoded again,
// or why it is refused. The broker passes aws the encoded document, so a
// file changed after this read or a key the JSON repeats cannot change
// what IAM receives.
func (s *Session) policyDocument(grant *awsGrant, dir, home string) (string, string) {
	data := []byte(grant.document)
	if path, ok := strings.CutPrefix(grant.document, "file://"); ok {
		var why string
		if data, why = s.readPolicyFile(path, dir, home); why != "" {
			return "", why
		}
	}
	doc, why := judgePolicy(*grant.policy, data)
	if why != "" {
		return "", "the policy document " + why
	}
	return doc, ""
}

// readPolicyFile is the regular file path names, resolved from dir with
// symlinks followed, inside the Session's scratch, build, or worktree
// directory, or why it is refused.
func (s *Session) readPolicyFile(path, dir, home string) ([]byte, string) {
	real := awsResolve(path, dir, home)
	if !s.awsInside(real) {
		return nil, fmt.Sprintf("%s is outside this Session's scratch, build, and worktree directories", path)
	}
	f, err := os.OpenFile(real, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Sprintf("the policy document %s cannot be read: %s", path, err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Sprintf("the policy document %s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, awsPolicyMax+1))
	if err != nil || len(data) > awsPolicyMax {
		return nil, fmt.Sprintf("the policy document %s cannot be read whole", path)
	}
	return data, ""
}

// awsPolicyKeys are the keys a policy document may hold, and
// awsStatementKeys those a statement may hold.
var (
	awsPolicyKeys    = map[string]bool{"Version": true, "Id": true, "Statement": true}
	awsStatementKeys = map[string]bool{"Sid": true, "Effect": true, "Action": true, "Resource": true}
)

// judgePolicy is data, a policy document, encoded again when it is one
// object whose only statement list is Statement and every statement
// allows only action and resource pairs one row of p names, or why not.
// Keys are matched exactly, so "statement" or "NotAction" is refused.
func judgePolicy(p awsPolicy, data []byte) (string, string) {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil || doc == nil {
		return "", "is not one JSON object"
	}
	for k, v := range doc {
		if _, text := v.(string); !awsPolicyKeys[k] || k != "Statement" && !text {
			return "", fmt.Sprintf("holds %q; a document holds only Version, Id, and a Statement list", k)
		}
	}
	list, _ := doc["Statement"].([]any)
	if len(list) == 0 {
		return "", "has no Statement list"
	}
	for i, st := range list {
		if why := judgeStatement(p, st); why != "" {
			return "", fmt.Sprintf("statement %d %s", i+1, why)
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return "", "cannot be encoded again"
	}
	return string(out), ""
}

// judgeStatement is why st is not an Allow statement with only Sid,
// Effect, Action, and Resource whose every action and resource pair is one
// row of p, or "".
func judgeStatement(p awsPolicy, st any) string {
	m, ok := st.(map[string]any)
	if !ok {
		return "is not an object"
	}
	for k := range m {
		if !awsStatementKeys[k] {
			return fmt.Sprintf("holds %q; a statement holds only Sid, Effect, Action, and Resource", k)
		}
	}
	if sid, ok := m["Sid"]; ok {
		if _, text := sid.(string); !text {
			return "has a Sid that is not a string"
		}
	}
	if m["Effect"] != "Allow" {
		return "is not Effect Allow"
	}
	actions, resources := policyStrings(m["Action"]), policyStrings(m["Resource"])
	if actions == nil || resources == nil {
		return "needs an Action and a Resource, each a string or a list of strings"
	}
	for _, a := range actions {
		for _, r := range resources {
			if !p.allows(a, r) {
				return fmt.Sprintf("allows %s on %s, which no [[aws.policy.allow]] row of role %s names", a, r, p.Role)
			}
		}
	}
	return ""
}

// policyStrings is v as a list of non-empty strings when it is one or a
// non-empty list of them, or nil.
func policyStrings(v any) []string {
	if s, ok := v.(string); ok {
		v = []any{s}
	}
	list, _ := v.([]any)
	var out []string
	for _, e := range list {
		s, ok := e.(string)
		if !ok || s == "" {
			return nil
		}
		out = append(out, s)
	}
	return out
}

// allows reports whether one allow row of p is action exactly on resource
// exactly, or on a prefix of resource when the row's resource ends in *.
func (p awsPolicy) allows(action, resource string) bool {
	for _, a := range p.Allow {
		prefix, star := strings.CutSuffix(a.Resource, "*")
		if a.Action == action && (resource == a.Resource || star && strings.HasPrefix(resource, prefix)) {
			return true
		}
	}
	return false
}

// withPolicyDocument is args with the --policy-document value replaced by
// doc.
func withPolicyDocument(args []string, doc string) []string {
	out := append([]string{}, args...)
	for i, a := range out {
		switch {
		case a == "--policy-document" && i+1 < len(out):
			out[i+1] = doc
		case strings.HasPrefix(a, "--policy-document="):
			out[i] = "--policy-document=" + doc
		}
	}
	return out
}

// awsOpRefusal judges a service operation by its name.
func awsOpRefusal(c awsCall) string {
	word, _, _ := strings.Cut(c.op, "-")
	switch {
	case c.op == "":
		return fmt.Sprintf("aws %s names no operation", c.service)
	case awsChangeWords[word]:
		return fmt.Sprintf("%s %s changes the account; the operator runs it outside the Session", c.service, c.op)
	case awsCredentialOps[c.op] || word == "assume":
		return fmt.Sprintf("%s %s issues a credential, and the operator's credentials stay with the broker", c.service, c.op)
	case c.service == "sts" || awsReadWords[word] || awsReadOps[c.service+" "+c.op]:
		return ""
	}
	return fmt.Sprintf("%s %s is not a get, list, describe, or head read, and the broker refuses what it cannot tell only reads", c.service, c.op)
}

// s3Refusal allows s3 ls, s3 cp and s3 sync from a bucket to a local
// path or, for cp, to stdout, and an upload cfg names.
func s3Refusal(c awsCall, cfg awsConfig) (string, *awsGrant) {
	switch c.op {
	case "ls":
		return "", nil
	case "mb", "rb", "rm", "mv":
		return fmt.Sprintf("s3 %s changes the account; the operator runs it outside the Session", c.op), nil
	case "cp", "sync":
	default:
		return fmt.Sprintf("s3 %s is not a read; the broker runs s3 ls, cp, and sync from a bucket", c.op), nil
	}
	if len(c.positional) != 2 {
		return fmt.Sprintf("s3 %s takes a source and a destination", c.op), nil
	}
	src, dst := c.positional[0], c.positional[1]
	switch {
	case strings.HasPrefix(dst, "s3://"):
		return cfg.uploadRefusal(c, src, dst)
	case !strings.HasPrefix(src, "s3://"):
		return fmt.Sprintf("s3 %s reads only from an s3:// source", c.op), nil
	case dst == "-" && c.op == "sync":
		return "s3 sync needs a local directory", nil
	}
	return "", nil
}

// uploadRefusal is why s3 cp or sync from src to dst, an s3:// URL, is not
// an upload an [[aws.upload]] entry names, or that entry's grant.
func (cfg awsConfig) uploadRefusal(c awsCall, src, dst string) (string, *awsGrant) {
	if strings.HasPrefix(src, "s3://") || src == "-" {
		return fmt.Sprintf("s3 %s to %s uploads only a local file or directory inside the Session", c.op, dst), nil
	}
	profile, _ := c.one("--profile")
	for _, u := range cfg.Uploads {
		key, ok := strings.CutPrefix(dst, "s3://"+u.Bucket+"/"+u.Prefix)
		if !ok || key != "" && !cleanS3Key(key) {
			continue
		}
		if profile != u.Profile {
			return fmt.Sprintf("s3 %s to %s needs --profile %s, given once", c.op, dst, u.Profile), nil
		}
		return "", &awsGrant{what: "upload to s3://" + u.Bucket + "/" + u.Prefix, profile: u.Profile, account: u.Account, source: src}
	}
	return fmt.Sprintf("s3 %s to %s uploads to a bucket prefix no [[aws.upload]] entry in the harness config names; "+
		"the operator runs it outside the Session", c.op, dst), nil
}

// awsLocalPaths are the words of args that name a local file: a file://
// input, the local source or destination of s3 cp or sync, and any other
// word after a service operation that is not a flag's value, such as
// s3api get-object's outfile.
func awsLocalPaths(args []string) []string {
	c, _ := parseAWS(args)
	out := c.files
	switch {
	case c.service == "s3" && (c.op == "cp" || c.op == "sync") && len(c.positional) == 2:
		for _, p := range c.positional {
			if p != "-" && !strings.HasPrefix(p, "s3://") {
				out = append(out, p)
			}
		}
	case c.service != "s3" && c.service != "configure":
		for _, p := range c.positional {
			if p != "help" {
				out = append(out, p)
			}
		}
	}
	return out
}

// awsWritable are the directories the broker's aws may write for s: its
// scratch, build, and worktree.
func (s *Session) awsWritable() []string {
	return []string{s.Scratch, s.Build, s.Worktree}
}

// awsPathRefusal is why a local path in args, resolved from dir with
// symlinks followed as far as the path exists, is not one aws may touch,
// or "".
func (s *Session) awsPathRefusal(args []string, dir, home string) string {
	for _, p := range awsLocalPaths(args) {
		if !s.awsInside(awsResolve(p, dir, home)) {
			return fmt.Sprintf("%s is outside this Session's scratch, build, and worktree directories, where aws may write", p)
		}
	}
	return ""
}

// awsResolve is the local path p resolved from dir, with ~ as home and
// symlinks resolved as far as the path exists.
func awsResolve(p, dir, home string) string {
	if rest, ok := strings.CutPrefix(p, "~"); ok {
		p = home + rest
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return resolveExisting(filepath.Clean(p))
}

// awsInside reports whether real, a resolved path, is inside the Session's
// scratch, build, or worktree directory.
func (s *Session) awsInside(real string) bool {
	for _, root := range s.awsWritable() {
		if within(root, real) {
			return true
		}
	}
	return false
}

// awsTreeRefusal is why the upload source root, already inside the
// Session, holds a symlink that leads out of it, which aws would follow
// and upload, or "". A symlink to a directory inside is walked too.
func (s *Session) awsTreeRefusal(root string) string {
	seen := map[string]bool{}
	var why string
	var walk func(string)
	walk = func(dir string) {
		if seen[dir] {
			return
		}
		seen[dir] = true
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if why != "" {
				return filepath.SkipAll
			}
			if err != nil || d.Type()&fs.ModeSymlink == 0 {
				return nil
			}
			real := resolveExisting(path)
			if !s.awsInside(real) {
				why = fmt.Sprintf("%s is a symlink out of this Session's scratch, build, and worktree directories, and aws would upload what it leads to", path)
				return filepath.SkipAll
			}
			if info, err := os.Stat(real); err == nil && info.IsDir() {
				walk(real)
			}
			return nil
		})
	}
	walk(root)
	return why
}

// resolveExisting is path with symlinks resolved in its longest existing
// prefix, so a link that leads out of a directory is followed even when
// the file it would write does not exist yet.
func resolveExisting(path string) string {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest)
		}
		if p == filepath.Dir(p) {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// awsGrants is the AWS allowlist. A broker loaded from a config file reads
// that file again, so the operator can add an allow row while the session
// is open. A broker with no file uses the config it was given.
func (b *Broker) awsGrants() (awsConfig, error) {
	if b.ConfigFile == "" {
		return b.Config.AWS, nil
	}
	cfg, err := LoadConfig(b.ConfigFile)
	if err != nil {
		return awsConfig{}, err
	}
	return cfg.AWS, nil
}

// aws runs one aws read, or an upload, ECS task, SSM command, or IAM role
// policy the harness config names, for the Session outside its sandbox,
// with the operator's environment and home, so aws reads ~/.aws there and
// the Session never sees it. It returns aws's stdout, stderr, and exit
// status. A login, another change, a credential, a local path outside the
// Session, a policy document wider than its entry, or a grant whose
// profile is not the configured account is refused and aws is not
// started. The request is a run Step whose detail is the command line; a
// read is verified, and a grant is reversible.
func (b *Broker) aws(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	detail := strings.Join(append([]string{"aws"}, req.Args...), " ")
	refuse := func(why string, code int) int {
		fmt.Fprintf(stderr, "c3po: broker: %s\n", why)
		if err := refuseStep(s.ID, "run", detail, "aws", why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		return code
	}
	dir := or(req.Dir, s.Worktree)
	grants, err := b.awsGrants()
	if err != nil {
		return refuse(err.Error(), 1)
	}
	why, grant := awsRefusal(req.Args, grants)
	if why == "" {
		why = s.awsPathRefusal(req.Args, dir, b.Host.Home)
	}
	if why == "" && grant != nil && grant.source != "" {
		why = s.awsTreeRefusal(awsResolve(grant.source, dir, b.Host.Home))
	}
	argv := req.Args
	if why == "" && grant != nil && grant.policy != nil {
		var doc string
		if doc, why = s.policyDocument(grant, dir, b.Host.Home); why == "" {
			argv = withPolicyDocument(req.Args, doc)
		}
	}
	if why != "" {
		return refuse(detail+": "+why+"; the broker does not run it", 1)
	}
	checks, kind, hidden := []Check{{Name: "aws", Result: "allowed"}}, leverVerified, []string(nil)
	if grant != nil {
		account, err := b.awsAccount(s, grant.profile, dir)
		if err == nil && account != grant.account {
			err = fmt.Errorf("--profile %s is account %s, not the account %s the harness config names", grant.profile, account, grant.account)
		}
		if err != nil {
			return refuse(detail+": "+err.Error()+"; the broker does not run it", 1)
		}
		checks = []Check{{Name: "aws", Result: "allowed", Detail: grant.what}, {Name: "account", Result: "passed", Detail: account}}
		kind, hidden = leverReversible, b.Host.awsHidden()
	}
	code, err := b.runAWS(s, argv, dir, hidden, stdout, stderr)
	if err != nil {
		return refuse(err.Error(), 127)
	}
	checks = append(checks, exitCheck(code), lever(kind))
	if err := recordStep(s.ID, "run", "executed", detail, checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}

// awsAccount is the account aws sts get-caller-identity reports for
// profile, run like any aws read.
func (b *Broker) awsAccount(s *Session, profile, dir string) (string, error) {
	var out, errOut bytes.Buffer
	code, err := b.runAWS(s, []string{"sts", "get-caller-identity", "--profile", profile, "--output", "json"}, dir, nil, &out, &errOut)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("aws sts get-caller-identity --profile %s failed with exit %d: %s", profile, code, strings.TrimSpace(errOut.String()))
	}
	var id struct{ Account string }
	if err := json.Unmarshal(out.Bytes(), &id); err != nil || id.Account == "" {
		return "", fmt.Errorf("aws sts get-caller-identity --profile %s printed no account", profile)
	}
	return id.Account, nil
}

// awsHidden is every path the Host hides from a sandbox except ~/.aws,
// which aws reads. An upload or task runs with them hidden, so a symlink
// swapped in after the broker looked cannot upload them.
func (h Host) awsHidden() []string {
	var out []string
	for _, p := range h.Hidden() {
		if p != filepath.Join(h.Home, ".aws") {
			out = append(out, p)
		}
	}
	return out
}

// runAWS runs the aws on the operator's PATH with argv in dir, stdin
// empty and no pager, behind a Landlock fence that lets it write only the
// Session's scratch, build, and worktree and the CLI's own ~/.aws caches.
// It reads everything else but hidden, ~/.aws among it.
func (b *Broker) runAWS(s *Session, argv []string, dir string, hidden []string, stdout, stderr io.Writer) (int, error) {
	env := append(operatorEnv(b.Env), "AWS_PAGER=")
	bin, err := agentBinary("aws", envValue(env, "PATH"))
	if err != nil {
		return 0, err
	}
	fence, err := json.Marshal(landlock.Policy{
		Writable: append(s.awsWritable(), filepath.Join(b.Host.Home, ".aws")),
		Hidden:   hidden,
		Devices:  devices,
	})
	if err != nil {
		return 0, err
	}
	args := []string{"__confine"}
	if b.AllowKernelGaps {
		args = append(args, allowKernelGaps)
	}
	ctx, cancel := context.WithTimeout(context.Background(), awsWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.Self, append(append(args, string(fence), "--", bin), argv...)...)
	cmd.SysProcAttr = seal.Namespace()
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return exitCode(cmd.Run()), nil
}
