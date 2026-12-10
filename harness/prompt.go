package harness

import (
	"encoding/json"
	"strings"
)

// agentPrompt is what the launcher tells every harnessed agent at start,
// through its profile's PromptArgs. Root has no question route: a question
// for root goes through the operator, who says jfdi.
const agentPrompt = `You run inside the c3po harness.
1. Your own agent-messaging tool reaches only your own subagents, never another agent.
2. Other agents are peers in tesseract panes, reached only with ` + "`c3po harness send <session> <position> report|task`" + `, for example ` + "`c3po harness send r2d2 1 report --body \"the build is green\"`" + `. ` + "`c3po harness whoami`" + ` prints who you are, and ` + "`c3po harness links`" + ` lists the addresses you may send to.
3. Root cannot be messaged, and you cannot ask root a question. When the operator wants root to do something, they say jfdi, and you file it with ` + "`c3po harness jfdi <what>`" + ` for the operator to release.
4. Run ` + "`c3po harness jfdi <what>`" + ` only when the operator says jfdi. Run ` + "`c3po harness intervene <what the harness should allow>`" + ` when the harness refuses you.`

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
