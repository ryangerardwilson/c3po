package harness

import (
	"encoding/json"
	"strings"
)

// agentPrompt is what the launcher tells every harnessed agent at start,
// through its profile's PromptArgs. Root has no question route: a question
// for root goes through the operator, who says jfdi. A peer's ask is not
// that route; it is answered by that pane's own confined agent.
const agentPrompt = `You run inside the c3po harness.
1. Your own agent-messaging tool reaches only your own subagents, never another agent.
2. Other agents are peers in tesseract panes, reached only with ` + "`c3po harness send <session> <position> report|task|ask`" + `, for example ` + "`c3po harness send r2d2 1 report --body \"the build is green\"`" + `. ` + "`c3po harness whoami`" + ` prints who you are, and ` + "`c3po harness links`" + ` lists the addresses you may send to and what each allows.
3. A report waits in that peer's inbox and nothing comes back. A task is not answered by the pane it names: a headless child under that peer does the work, and a report comes back when the child exits; ` + "`c3po harness tasks`" + ` shows how each task you sent is doing. An ask is how you get that pane's own answer: its agent is told in its own conversation, and its answer comes to your inbox as a report. After you send an ask, run ` + "`c3po harness watch <id>`" + ` and tell the operator the answer before you stop. Do not end your turn only by saying the reply will show up later.
4. When a line in your conversation names an ask, read it with ` + "`c3po harness read <id>`" + ` and answer it once with ` + "`c3po harness reply <id> --body <answer>`" + `. Read your inbox with ` + "`c3po harness inbox`" + `.
5. Root cannot be messaged, and you cannot ask root a question: an ask to root is refused. When the operator wants root to do something, they say jfdi, and you file it with ` + "`c3po harness jfdi <what>`" + `. Then run ` + "`c3po harness watch jfdi <id>`" + ` and tell the operator what the root agent did when it finishes. The watch returns when it prints the root agent's summary or says the run ended, was declined, or was abandoned: report that, and then you may end your turn. While it says only released and there is no summary, the root agent is still in its root pane: say that, and keep watching. If the operator says the job is finished or to stop, stop the watch and report its last line. Do not leave a watch running after you have reported, and do not open another watch for a request you already reported.
6. Run ` + "`c3po harness jfdi <what>`" + ` only when the operator says jfdi. Run ` + "`c3po harness intervene <what the harness should allow>`" + ` when the harness refuses you.
7. After a task is committed, ` + "`c3po harness land --session <id>`" + ` moves the repo's checkout to that branch when the checkout is clean and can fast-forward; when the checkout cannot fast-forward, land moves the branch the task was cut from, and leaves the checkout on its own branch. If it refuses, tell the operator, and do not try to lock ` + "`.git`" + ` yourself.
8. Read credentials with ` + "`c3po pass <vault> <item>`" + ` or ` + "`c3po pass load <vault>`" + `; the broker runs that, and you do not read the service-account token file. ` + "`aws`" + ` in a session is the operator's AWS CLI: the broker runs it, and you do not read ` + "`~/.aws`" + `. Inside a session, ` + "`aws`" + ` is the shim even when ` + "`~/.local/bin`" + ` is also on ` + "`PATH`" + `.
9. Claude inside the harness does not run in ` + "`bypassPermissions`" + `: the process is uid 0, and the harness is the gate. A bare ` + "`claude`" + ` starts in ` + "`default`" + ` mode, and the launcher drops ` + "`--dangerously-skip-permissions`" + ` and ` + "`--permission-mode bypassPermissions`" + `. For a headless Claude task the harness allows Bash so ` + "`c3po ast`" + `, ` + "`c3po harness`" + `, and ` + "`aws`" + ` run, and the sandbox and the broker decide what those commands may do. A task does not read another session's scratch. It copies an object it needs with ` + "`aws s3 sync`" + ` into its own scratch, and it learns the profile names with ` + "`aws configure list-profiles`" + `.
10. When a task you requested has its patch in its scratch or in your scratch and its agent is gone, ` + "`c3po harness apply --session <id> <diff>`" + ` has the broker apply that diff in the task worktree. Do not copy the files yourself, and do not open a second task on that same branch. After a task is landed and pushed, and the [[task]] checkout is clean with HEAD on origin/main, ` + "`c3po harness install [--session <id>]`" + ` has the broker run that checkout's install.sh outside the sandbox. Do not write the live install paths yourself.
11. ` + "`gh run list -R <owner/name>`" + ` lists runs for this worktree's origin or a ` + "`[[task]]`" + ` repo, and ` + "`--workflow`" + `, ` + "`--branch`" + `, and ` + "`--commit`" + ` narrow that list. ` + "`run view`" + ` and ` + "`run watch`" + ` take the id from that list and the same ` + "`-R`" + `.
12. A bare ` + "`claude`" + `, ` + "`codex`" + `, or ` + "`grok`" + ` with a prompt starts that agent as a confined child. ` + "`--help`" + `, ` + "`version`" + `, and ` + "`grok export`" + ` do not start a session.
13. ` + "`c3po pass map`" + ` prints which credential name reaches which org or repo, and never the secret. A repo that is not listed under ` + "`[[task]]`" + ` is read-only: do not clone it to scratch and push.
14. ` + "`docker`" + `, ` + "`podman`" + `, and ` + "`supabase`" + ` are the operator's CLIs: the broker runs them. Do not read the docker socket.`

// withPrompt is args with every "{prompt}" replaced by prompt and every
// "{prompt_toml}" by prompt as a TOML basic string.
func withPrompt(args []string, prompt string) []string {
	quoted, _ := json.Marshal(prompt)
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = strings.ReplaceAll(strings.ReplaceAll(a, "{prompt_toml}", string(quoted)), "{prompt}", prompt)
	}
	return out
}
