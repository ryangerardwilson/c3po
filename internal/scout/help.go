package scout

import (
	"fmt"
	"io"

	"github.com/ryangerardwilson/c3po/ast"
	"github.com/ryangerardwilson/c3po/harness"
)

const helpText = `c3po runs these apps.

Usage:
  c3po ast [args...]
  c3po clippy [text...]
  c3po deport list|<port>
  c3po dirt [<path>]
  c3po gcal [args...]
  c3po gdrive [args...]
  c3po gmail [args...]
  c3po harness shims|spawn|merge|lease|release|gaps [args...]
  c3po idealake [args...]
  c3po looptab [args...]
  c3po mess [tidy [add <path> [-b <branch>]]]
  c3po notify [-u <urgency>] heading "<title>" body "<message>"
  c3po pass <vault> <item> [args...]
  c3po skills save|remove|rename|promote [args...]
  c3po slack [args...]
  c3po tunnel add|remove|list|start|stop|status|logs|run
  c3po claude|codex|grok [args...]
  c3po fork <session> <position>
  c3po version [bump patch|minor|major | check [--root <dir>]]
  c3po usage [prefix]
  c3po help [-f <category> [feature]]

`

const helpFoot = `c3po help -f <category> explains that category.
c3po help -f ast <feature> explains one ast command.
`

const appText = `apps:
  ast       AST-aware edits, trace, and the agent boundary
  clippy    copy a multiline text to the clipboard
  deport    free a safe external port
  dirt      every dirty git repository under home or one path
  gcal      Google Calendar across presets
  gdrive    local-first Google Drive sync
  gmail     Gmail send, list, spam clean, and the hourly timer
  harness   the agent broker: shims, child sessions, merges, and leases
  idealake  ideas by topic, ranked by meaning
  looptab   registered jobs files, installed onto looptab
  mess      linked worktrees to tidy, and what is blocked until then
  notify    send an omarchy-shell toast
  pass      1Password vaults and items
  skills    save, remove, rename, and promote a skill
  slack     Slack messages across presets
  tunnel    Cloudflare Tunnel routes for ryangerardwilson.com

agents:
  claude    Claude Code inside the harness sandbox
  codex     Codex inside the harness sandbox
  grok      Grok Build inside the harness sandbox
  fork      a peer's agent forked into this pane
`

func writeHelp(w io.Writer) {
	fmt.Fprint(w, helpText)
	fmt.Fprint(w, appText)
	fmt.Fprint(w, helpFoot)
}

func helpArgs(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeHelp(stdout)
		return 0
	}
	if args[0] != "-f" || len(args) > 3 {
		return helpUsage(stderr)
	}
	if len(args) == 1 {
		return helpUsage(stderr)
	}
	feature := ""
	if len(args) == 3 {
		feature = args[2]
	}
	return helpCategory(args[1], feature, stdout, stderr)
}

func helpUsage(stderr io.Writer) int {
	fmt.Fprintln(stderr, "usage: c3po help -f <category> [feature]")
	writeHelp(stderr)
	return 2
}

func helpCategory(cat, feature string, stdout, stderr io.Writer) int {
	if cat == "ast" {
		return helpAst(feature, stdout, stderr)
	}
	if _, ok := launchers[cat]; ok && feature == "" {
		fmt.Fprint(stdout, harness.LauncherHelp)
		return 0
	}
	run, ok := apps[cat]
	if !ok {
		fmt.Fprintf(stderr, "unknown category %q\n", cat)
		writeHelp(stderr)
		return 2
	}
	return helpScout(feature, run, stdout, stderr)
}

func helpScout(feature string, run runFunc, stdout, stderr io.Writer) int {
	if feature != "" {
		fmt.Fprintf(stderr, "unknown feature %q\n", feature)
		writeHelp(stderr)
		return 2
	}
	return run([]string{"help"}, stdout, stderr)
}

func helpAst(feature string, stdout, stderr io.Writer) int {
	if ast.Help(feature, stdout) {
		return 0
	}
	fmt.Fprintf(stderr, "unknown feature %q\n", feature)
	ast.Help("", stderr)
	return 2
}
