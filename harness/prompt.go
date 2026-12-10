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
5. Root cannot be messaged, and you cannot ask root a question: an ask to root is refused. When the operator wants root to do something, they say jfdi, and you file it with ` + "`c3po harness jfdi <what>`" + `. Then run ` + "`c3po harness watch jfdi <id>`" + ` and tell the operator what the root agent did when it finishes. Do not end your turn while the request is pending or the root agent is still working.
6. Run ` + "`c3po harness jfdi <what>`" + ` only when the operator says jfdi. Run ` + "`c3po harness intervene <what the harness should allow>`" + ` when the harness refuses you.`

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
