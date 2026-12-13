// Package harness is the harness runtime: the launcher that is the only way
// an agent starts (c3po claude, c3po codex, c3po grok), the broker outside
// the sandbox that is the only writer of a Session's worktree, Sessions and
// their children, Leases, and the records the broker writes to c3po's
// sqlite.
package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/ryangerardwilson/c3po/harness/internal/landlock"
	"github.com/ryangerardwilson/c3po/harness/internal/seal"
	"github.com/ryangerardwilson/c3po/internal/brokerwire"
)

// NewBroker is the broker for this machine: the running c3po binary, the
// harness config, sessions under $XDG_STATE_HOME/c3po/harness, and sockets
// under $XDG_RUNTIME_DIR/c3po/harness.
func NewBroker() (*Broker, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	host := HostFromEnv()
	cfg, err := LoadConfig(ConfigPath(host.Home))
	if err != nil {
		return nil, err
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		state = filepath.Join(host.Home, ".local", "state")
	}
	run := host.RuntimeDir
	if run == "" {
		run = filepath.Join(os.TempDir(), fmt.Sprintf("c3po-%d", host.UID))
	}
	return &Broker{ConfigFile: ConfigPath(host.Home),
		Self: self, Host: host, Config: cfg, Env: os.Environ(),
		Root:    filepath.Join(state, "c3po", "harness"),
		Sockets: filepath.Join(run, "c3po", "harness"),
	}, nil
}

// Agent is the command for c3po claude, codex, or grok.
func Agent(name string) func([]string, io.Writer, io.Writer) int {
	return func(args []string, stdout, stderr io.Writer) int {
		b, err := NewBroker()
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		dir, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		l := Launcher{Broker: b, Dir: dir, Stdin: os.Stdin, Stdout: stdout, Stderr: stderr}
		return l.Start(name, args)
	}
}

const helpText = `c3po harness
the launcher's broker, from inside a Session, and its setup outside

  c3po harness shims <dir>
    write the claude, codex, and grok shims into dir; with dir first on
    PATH the bare names run c3po claude, c3po codex, and c3po grok
  c3po harness dispatchers [<dir>]
    write Omarchy's account dispatchers for each installed claude, codex,
    and grok into dir, ~/.local/state/omarchy/agent-accounts/bin by
    default, which leads the operator's PATH: each sets CLAUDE_CONFIG_DIR,
    CODEX_HOME, or GROK_HOME from omarchy-agent-account-home when it is
    unset, as Omarchy's own does, and then runs c3po claude, codex, or
    grok, so a bare name starts the harness launcher. install.sh runs it.
    omarchy-agent-account-dispatch writes Omarchy's back, and the next
    install writes these again (outside every Session)
  c3po harness spawn <agent> [--writable <path>]... [--lease <kind>:<name>]... [-- args...]
    ask the broker for a child Session (inside a Session)
  c3po harness task --repo <path> [--base <rev>] [--read-only] <agent> [-- args...]
    ask the broker to open a Session on another repo listed under [[task]]
    in the harness config, cut from --base or that repo's HEAD, and run
    agent there; a writable task holds that repo's writer lease (inside a
    Session)
  c3po harness merge <child-session>
    merge a closed child's branch into this Session's worktree and run the
    checks on the merged result; a failed check reverses it (inside a Session)
  c3po harness commit [-m <message>] [--session <id>]
    stage and commit one Session's worktree, unsigned and with hooks off,
    with the message "Session <id>" or -m; a clean worktree is nothing to
    commit. The target is this Session, or with --session this Session or a
    writable task it requested, open or ended; outside a Session --session
    is required and c3po runs the same checks and git itself. It takes no
    path, repo, or branch, and does not merge, rebase, fetch, or push: the
    branch stays c3po/<id> for the operator to merge. The Step is on the
    target, and its lever is reversible: nothing checked the content, and
    it sits on the target's branch
  c3po harness land --session <id>
    fast-forward the checkout listed under [[task]] for a task this Session
    requested to that task's branch, with git merge --ff-only and hooks
    off, and print the checkout and the commit it moved to. It refuses,
    writing nothing, a task this Session did not request, a checkout that
    is the task's worktree, is detached, has uncommitted or untracked
    files, or cannot fast-forward, unless the task was cut from a branch
    with --base: then it fast-forwards that branch with git update-ref,
    leaves the checkout's HEAD where it is, and fast-forward pushes the
    branch to its upstream, leaving the remote alone when that is not a
    fast-forward. It refuses a base branch that is missing, checked out,
    or not an ancestor of the task's branch. It does not rebase or force,
    and the task branch stays. The sandbox still cannot write that
    checkout's .git (inside a Session)
  c3po harness apply --session <id> <diff>
    apply a diff, or a c3po ast apply manifest, that a task this Session
    requested left in its scratch: the broker runs c3po ast apply on it in
    that task's worktree and nowhere else, for a task whose agent is gone.
    It refuses, writing nothing, a task this Session did not request, a
    read-only task, a repo whose writer lease a Session holds, a diff that
    is not a regular file in the task's scratch, and a diff that names a
    path outside the task's worktree or its .git. It holds the writer lease
    only for the apply and does not commit, push, or land. The sandbox
    still cannot write that worktree (inside a Session)
  c3po harness fetch [--session <id>] <remote> <branch>
  c3po harness rebase [--session <id>] <upstream>
  c3po harness push [--session <id>] <remote> <branch>
    publish one Session's branch. The target is this Session, or with
    --session this Session or a writable task it requested, open or ended;
    outside a Session --session is required and c3po runs the same checks
    and git itself. git runs only in the target's worktree, on its own
    branch, with no extra arguments. fetch updates only
    refs/remotes/<remote>/<branch>. rebase runs with hooks off, refuses
    while a rebase is in progress, and prints "already on <upstream>" when
    there is nothing to replay. push sends HEAD to refs/heads/<branch>
    without a force or the pre-push hook and refuses a non-fast-forward.
    A remote is a name from git remote, never a URL
  c3po harness lease <port_range|database|tunnel|job> <name> [--port <port>]
  c3po harness release <kind> <name>
    take or give back a Lease (inside a Session)
  c3po harness tesseract <args...>
    what the tesseract shim in a Session runs. list desktop goes to the
    broker, which runs it outside the sandbox and only prints. set,
    register, unregister, and apply, snapshot, or restore desktop
    ([tesseract] stage in the harness config) go to the broker, which does
    not run them: it stages the argv, replacing any earlier stage, in the
    Session's deploy directory, prints its sha256, and live Hypr stays
    unchanged. apply theme takes no directory: the broker copies this
    Session's worktree theme/ into the deploy directory, writes a diff
    against ~/.config/omarchy/themes/tesseract, keeps a copy of it and of
    ~/.local/state/omarchy/current/theme, and runs tesseract apply theme
    <that copy> outside the sandbox at once, with no operator apply; a
    failed apply puts the previous theme back. Any other command runs
    tesseract here
  c3po harness tesseract apply --session <id> --expect-hash <sha256>
    the operator, outside every Session, runs the desktop command that
    Session staged, with the operator's environment in the home directory,
    after keeping a copy of ~/.config/hypr in the deploy directory. The
    hash is the one the stage printed: when the staged argv's sha256
    differs, nothing runs and the current hash is printed. It prints the
    command before running it; a failed run stays staged
  c3po harness gh <args...>
    what the gh shim in a Session runs: the broker runs the real gh outside
    the sandbox, in this Session's worktree, with the operator's keyring,
    and composes every flag itself. The agent passes only these shapes:
    run list [--limit N], run view <run-id>, run watch <run-id>, pr list
    [--limit N], pr view, pr checks, or pr diff [<number>], pr status, and
    pr merge <number>. -R/--repo <owner/name> may follow run list, pr list,
    or a shape with a number, and only names the origin of this Session's
    worktree or of a repo under [[task]]; the broker passes the origin as
    git spells it. run list alone may also take --workflow <name>, --branch
    <name>, and --commit <sha>, which the broker passes after --repo.
    pr view and run view print the broker's fixed --json fields, and run
    watch runs with --exit-status, so its exit code is the run's
    conclusion; each read is verified. pr merge reads the pull request
    and merges it only when it is open, not a draft, matches a
    [[task.promote]] rule of that repo, which names the method, is CLEAN,
    and every check of at least one succeeded, was neutral, or was
    skipped: it runs gh pr merge --repo <slug> --<method>
    --match-head-commit <head>, re-reads it as MERGED, and the Step is
    verified. A pull request no rule matches is refused. When the checks
    are not green it stages that exact argv in the deploy directory and
    prints its sha256 and the apply line. pr create --title <text> --body
    <text> or pr create --fill, each with optional --draft and --base
    <branch>, runs only while the worktree's HEAD is this Session's branch
    and is reversible. A title or body may hold any punctuation but no
    newline. Any other command or flag (--json, --jq, --template, a merge
    method, --admin, --auto, --delete-branch, --body, --head, --web among
    them), a shell metacharacter, or a request from outside the worktree
    is refused. Outside a Session this execs the real gh
  c3po harness gh apply --session <id> --expect-hash <sha256>
    the operator, outside every Session, runs the merge that Session
    staged, with the operator's environment. The hash is the one the stage
    printed: when the staged argv's sha256 differs, nothing runs. A merge
    that re-reads as MERGED consumes the stage; a failed one stays staged
  c3po harness nebula <args...>
    what the nebula shim in a Session runs, and so what c3po pass reaches
    there. nebula crypt goes to the broker, which runs nebula crypt outside
    the sandbox with the operator's environment, where it reads the
    1Password service account token, and returns its stdout and exit
    status; the token stays outside the Session. Any vault and item the
    account can read: <vault> <item>, load <vault>, <vault> -l, <vault>
    --show <item>, get, list, describe, vaults, and items. create, put,
    delete, copy, --create, --edit, --delete, and --template are refused,
    and the operator runs them outside. A read is verified, and the Step
    holds the command, never the secret. Any other nebula subcommand, and
    nebula crypt outside a Session, execs the real nebula
  c3po harness aws <args...>
    what the aws shim in a Session runs. Inside a Session the broker runs
    the real aws outside the sandbox with the operator's environment and
    home, so it reads the operator's ~/.aws profiles, and returns its
    output and exit status; ~/.aws stays hidden from the Session, and the
    Session passes --profile. aws writes only the Session's scratch, build,
    and worktree and its own ~/.aws caches. Reads: help, sts, configure
    list-profiles and get, sso list-accounts and list-account-roles,
    cloudtrail lookup-events, get, list, describe, and head operations,
    and s3 ls, and s3 cp and sync from a bucket to a local path inside the
    Session.
    An [[aws.upload]] entry (profile, account, bucket, prefix) in the
    harness config lets s3 cp and sync, --dryrun too, upload from inside
    the Session to s3://<bucket>/<prefix>... with --profile <profile>; an
    [[aws.task]] entry (profile, account, cluster, family) lets ecs
    run-task start <family>[:<revision>] on <cluster> with that profile;
    an [[aws.command]] entry (profile, account, instance, document) lets
    ssm send-command run <document> on --instance-ids <instance> alone,
    with --parameters and --comment, and ssm get-command-invocation read
    --instance-id <instance>; an [[aws.policy]] entry (profile, account,
    role) with [[aws.policy.allow]] rows (action, resource, which may end
    in * for a prefix) lets iam put-role-policy --role-name <role>
    --policy-name <name> --policy-document <JSON or file://path in the
    Session> run when every statement is Allow with only Sid, Effect,
    Action, and Resource and every action and resource pair is one row;
    the broker reads the document and passes aws the one it judged. Before
    any of them the broker runs aws sts get-caller-identity --profile
    <profile> and refuses unless the account matches. login, logout, the
    rest of configure and sso, an operation starting with create, delete,
    put, update, modify, terminate, stop, start, upload, deploy, invoke, or
    run, iam attach-role-policy, --delete, s3 mb, rb, rm, and mv, ssm
    start-session, any other send-command, get-command-invocation, or
    put-role-policy, a credential-issuing operation or secret read such as
    secretsmanager get-secret-value, --endpoint-url, --debug, any other
    upload, and any other local path are refused; the operator runs aws
    login in their own terminal. A read is verified, an upload, task,
    command, or role policy reversible. Outside a Session this execs the
    real aws
  c3po harness launcher
    ask the broker to stage this Session's worktree file
    .config/hypr/launch-chromium-devtools.sh, or [launcher] path in the
    harness config, for the same path under the home: the bytes, a diff,
    and a backup of the live file go in the Session's deploy directory, the
    live file is unchanged, and the staged bytes' sha256 is printed (inside
    a Session)
  c3po harness launcher apply --session <id> --expect-hash <sha256>
    the operator, outside every Session, writes the bytes that Session
    staged onto the live launcher script, mode 0755, after keeping a backup,
    and prints the live path. The hash is the one the stage printed: when
    the staged bytes' sha256 differs, nothing is written and the current
    hash is printed
  c3po harness peer open [--root] | peer close <id> | peer list | peer status [--json]
    tesseract opens a peer for each pane of a managed session and stamps
    its id on the pane; root for a pane of the root session. The operator
    or tesseract runs these outside every Session. c3po claude, codex, and
    grok ask tesseract resolve session $TMUX_PANE where they run, and
    tesseract resolve pane $TMUX_PANE which peer they run as, and
    record it on the Session, and a Session with none asks again on send,
    inbox, read, reply, tasks, whoami, and links. A Session the store
    already names a peer for keeps it, and a Session never counts as the
    other open Session of its own peer; a peer has one open Session. The
    broker reads a Session's peer from the store every time. peer status
    prints each open peer's Session, unread messages, and running task
    children, for tesseract's peer view
  c3po harness stale [--json]
    list the open Sessions that started with another harness than this
    c3po, with their peers; each Session records the version that opened
    it and keeps that harness until the operator restarts it
  c3po harness link grant <from-peer> <to-peer> report|task|ask | link revoke <id> | link list
    the operator, outside every Session, lets one peer message another; a
    link allows one kind, stands until revoked, and never has a root peer
    on either end
  c3po harness send <session> <position> report|task|ask [--reply-to <id>] [--body <text>]
    ask the broker to message the peer at that address, along a link the
    operator granted for that kind; the body is stdin without --body, at
    most 32768 bytes. A report waits in the recipient's inbox and its pane
    gets one line; nothing comes back. A task is not answered by the pane
    it names: it opens a child Session under the recipient's open Session
    that runs the recipient's agent headless on the task (task_args under
    [agents.<name>]); the recipient's conversation is untouched, and when
    the child closes the sender gets a reply report with the checks and a
    summary while the recipient merges the child with c3po harness merge.
    A child that did no work, or never started, sends a report that says
    the task failed. An ask is how an agent gets that pane's own answer:
    it waits in the recipient's inbox and one line naming it and c3po
    harness reply goes into the recipient's own conversation once its
    agent is idle, never the body; that agent's answer comes back as a
    report. A task's child sends no task and no ask. With no link, a
    recipient with no open Session, or a root recipient the send is
    refused; root takes no ask and stays behind jfdi, and the refusal
    names what is missing and who fixes it: "session r2d2 is not managed;
    the operator runs tesseract manage session r2d2". A Session with no
    peer asks tesseract which peer owns its pane again before it sends or
    reads its inbox, so a session the operator manages after the agent
    started sends without a restart (inside a Session)
  c3po harness inbox | read <message-id> | watch <message-id> | watch jfdi <request>
    list the messages to this Session's peer, or print one and mark it
    read (inside the peer's own Session)
  c3po harness reply <ask-id> [--body <text>]
    answer an ask to this peer once; the body is stdin without --body, and
    the answer goes to the asking peer as a report in reply to the ask. It
    needs no link back (inside the asked peer's own Session)
  c3po harness tasks [<task-id>]
    list each task this peer sent with where it is now: waiting for its
    runner, running, finished with its exit status, or failed and why. With
    an id, print that task's child, its report, and the runner's output so
    far (inside a Session)
  c3po harness whoami
    print who this agent is: the Session id, its peer id and live address
    ("session <id>, peer <peer> at r2d2 1"), or why it has no peer and who
    fixes that. The launcher prints the same line when the Session starts
    (inside a Session)
  c3po harness links
    list each address this peer holds a link to and what the links there
    allow, report, task, ask, or several, one per line ("r2d2 1<TAB>report,
    task, ask"). Only what a send from here would get through now: no ids,
    no recipient without an open Session, and no task or ask link in a
    task's Session (inside a Session)
  c3po harness jfdi <what needs doing> [--context <text>]
    file a jfdi request with the broker when the operator says jfdi; the
    pane shows it pending and nothing runs until the operator releases it
    (inside a Session). Root cannot be messaged and takes no question or
    ask: when the operator wants root to do something, they say jfdi and
    the agent files it here
  c3po harness intervene [--step <id>] <what the harness should allow> [--context <text>]
    file an intervention request when the harness blocks the work; the
    broker attaches this Session's latest refused Step, or the one named,
    and the pane shows it pending. A released intervention runs a root
    agent in intervention mode to change the harness (inside a Session)
  c3po harness root pending [--peer <id>] [--json] | root release <request> | root decline <request>
  c3po harness root runs [--json] | root unexplained [--json] | root explain <run> <text>
  c3po harness root start [<agent>] | root run <run>
  c3po harness root resolve <request> --repo <harness repo> --commit <sha> --change <name> [--guard <name>]...
  c3po harness root usage [--json]
    the operator, outside every Session, and tesseract's release key: a
    release asks tesseract for a free pane of the root session, records the
    run, and starts c3po harness root run there. A jfdi run is unconfined;
    the harness records who asked, what for, when released and ended, the
    harness version before and after, which watched repositories ([root]
    repos, [[task]] repos, open worktrees) changed, and the files it wrote
    in open Sessions, which reconcile does not call bypasses. A jfdi run
    stays unexplained until root explain notes the harness change that
    would have made it unnecessary. root start runs one in a root pane with
    no request. An interventionist run is confined in a wide sandbox: the
    [root] repos (default ~/OpenSource/c3po, tesseract, nebula), the harness
    config directory, the agent's state, and the run's scratch are
    writable; secrets and escape sockets stay hidden. root resolve closes a
    released intervention only when the OpenSpec change exists at the
    commit, the c3po on PATH was built from that commit (the operator
    installs it; the root agent does not), and every [root] checks command
    (default the escape and lever tests, then go test ./...) passes in a
    clean checkout of it; each --guard records the intervention, and the
    requesting pane is told to restart. root usage shows root shrinking:
    interventionist and jfdi runs per ISO week, the unexplained jfdi runs,
    and interventions per guard, a guard cited twice marked a repeat
  c3po harness gaps
    print what this kernel's Landlock cannot enforce. When it names
    anything, c3po claude, codex, and grok refuse to start unless the
    operator passes --allow-kernel-gaps

each executed Step names its lever: verified when the broker checked the
outcome (a merge whose checks passed on the merged result, a gh pr merge
re-read as MERGED) or ran a fixed read-only command (a gh read or run
watch, tesseract list desktop, a nebula crypt read, an aws read); reversible for a
content-bearing change it did not judge (a commit on the Session's branch,
a configured aws upload or ECS task,
a stage, an apply that kept a backup, gh pr create, a merge reversed after
a failed check). After a launcher, tesseract, or gh stage the broker copies
the apply line it printed to the operator's clipboard with wl-copy and the
operator's WAYLAND_DISPLAY; a failed copy does not fail the stage
`

// Run is c3po harness.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, helpText)
		return 0
	}
	switch args[0] {
	case "shims":
		return shimsCommand(args[1:], stdout, stderr)
	case "dispatchers":
		return dispatchersCommand(args[1:], stdout, stderr)
	case "gaps":
		fmt.Fprintf(stdout, "landlock abi %d\n", landlock.ABI())
		for _, gap := range landlock.Gaps() {
			fmt.Fprintln(stdout, gap)
		}
		return 0
	case "spawn", "task", "merge", "land", "lease", "release", "inbox", "read", "watch", "whoami", "links", "tasks":
		return toBroker(args[0], args[1:], stdout, stderr)
	case "apply":
		return toBroker(taskApplyOp, args[1:], stdout, stderr)
	case "send", "reply":
		return bodyCommand(args[0], args[1:], stdout, stderr)
	case "link":
		return linkCommand(args[1:], stdout, stderr)
	case "__assignment":
		return assignmentCommand(args[1:], stderr)
	case "jfdi", "intervene":
		return requestCommand(args[0], args[1:], stdout, stderr)
	case "root":
		return rootCommand(args[1:], os.Stdin, stdout, stderr)
	case "commit":
		if brokerwire.Socket() != "" {
			return toBroker(args[0], args[1:], stdout, stderr)
		}
		return commitCommand(args[1:], stdout, stderr)
	case "fetch", "rebase", "push":
		if brokerwire.Socket() != "" {
			return toBroker(args[0], args[1:], stdout, stderr)
		}
		return publishCommand(args[0], args[1:], stdout, stderr)
	case "tesseract":
		return tesseractCommand(args[1:], stdout, stderr)
	case "peer":
		return peerCommand(args[1:], stdout, stderr)
	case "stale":
		return staleCommand(args[1:], stdout, stderr)
	case "gh":
		return ghCommand(args[1:], stdout, stderr)
	case "nebula":
		return nebulaCommand(args[1:], stdout, stderr)
	case "aws":
		return awsCommand(args[1:], stdout, stderr)
	case "launcher":
		return launcherCommand(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "c3po harness: unknown command %q\n", args[0])
	fmt.Fprint(stderr, helpText)
	return 2
}

// toBroker sends a request to this Session's broker. Outside a Session
// there is none.
func toBroker(op string, args []string, stdout, stderr io.Writer) int {
	return toBrokerWith(op, args, nil, stdout, stderr)
}

// toBrokerWith is toBroker with bytes for the request's stdin.
func toBrokerWith(op string, args []string, stdin []byte, stdout, stderr io.Writer) int {
	sock := brokerwire.PeerSocket()
	if sock == "" {
		fmt.Fprintf(stderr, "c3po harness %s: not inside a harness Session; it must be run inside one\n", op)
		return 1
	}
	dir, _ := os.Getwd()
	code, err := brokerwire.Call(sock, brokerwire.Request{Op: op, Args: args, Dir: dir, Stdin: stdin}, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
	}
	return code
}

// ConfineMain is c3po __confine [--allow-kernel-gaps] <policy> --
// <program> [args...]. It seals the policy's locked paths read-only in a
// private mount namespace, drops every capability, confines this process
// with Landlock, and executes program in its place, so the program and
// everything it starts stay confined. It must be started with
// seal.Namespace. It refuses to run the program unconfined or unsealed, and
// refuses a kernel whose Landlock has gaps unless --allow-kernel-gaps is
// given.
func ConfineMain(args []string, stderr io.Writer) int {
	allow := len(args) > 0 && args[0] == allowKernelGaps
	if allow {
		args = args[1:]
	}
	if len(args) < 3 || args[1] != "--" {
		fmt.Fprintln(stderr, "usage: c3po __confine [--allow-kernel-gaps] <policy-json> -- <program> [args...]")
		return 2
	}
	var p landlock.Policy
	if err := json.Unmarshal([]byte(args[0]), &p); err != nil {
		fmt.Fprintln(stderr, "c3po: sandbox policy:", err)
		return 2
	}
	bin, err := exec.LookPath(args[2])
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 127
	}
	runtime.LockOSThread()
	gaps := landlock.Gaps()
	for _, gap := range gaps {
		fmt.Fprintln(stderr, "c3po: sandbox:", gap)
	}
	if refuseForGaps(gaps, allow) {
		fmt.Fprintf(stderr, "c3po: sandbox: this kernel cannot enforce the policy; refusing without %s\n", allowKernelGaps)
		return 1
	}
	if err := seal.Lock(p.Locked); err != nil {
		fmt.Fprintln(stderr, "c3po: sandbox:", err)
		return 1
	}
	if err := seal.DropCapabilities(); err != nil {
		fmt.Fprintln(stderr, "c3po: sandbox:", err)
		return 1
	}
	if err := landlock.Restrict(p); err != nil {
		fmt.Fprintln(stderr, "c3po: sandbox:", err)
		return 1
	}
	err = syscall.Exec(bin, args[2:], os.Environ())
	fmt.Fprintln(stderr, "c3po: exec:", err)
	return 127
}
