package harness

// opLevers names the lever of every operation the broker serves: refused
// when its guard says no, reversible for a content-bearing change it did
// not judge, verified when it checked the outcome or only read. An
// operation missing here fails TestEveryBrokerOperationNamesItsLever,
// which an intervention's closing checks run.
var opLevers = map[string]string{
	"patch":     "reversible: the broker writes the Session's worktree on its branch",
	"create":    "reversible: the broker writes the Session's worktree on its branch",
	"append":    "reversible: the broker writes the Session's worktree on its branch",
	"delete":    "reversible: the broker writes the Session's worktree on its branch",
	"move":      "reversible: the broker writes the Session's worktree on its branch",
	"apply":     "reversible: the broker writes the Session's worktree on its branch",
	"spawn":     "reversible: the child works on its own branch until merged",
	"task":      "reversible: the task Session works on its own branch",
	"merge":     "verified when the checks pass on the merged result, reversible when one fails and the merge is reversed",
	"commit":    "reversible: the commit sits on the Session's branch",
	"land":      "reversible: it fast-forwards a clean [[task]] checkout, or the branch the task was cut from, to a task branch, and pushes only a fast-forward; the reflog holds the commit it left",
	"install":   "reversible: the broker runs a clean pushed [[task]] checkout's install.sh outside the sandbox and does not judge the installed files",
	"taskapply": "reversible: the broker applies a diff from a task's scratch in that task's worktree, on its branch, and does not judge the content",
	"fetch":     "verified: it only updates refs/remotes/<remote>/<branch>",
	"rebase":    "reversible: it replays only the target Session's own branch in its worktree",
	"push":      "reversible: it sends HEAD to the named branch without a force and refuses a non-fast-forward",
	"lease":     "reversible: the lease is released when the Session closes",
	"release":   "reversible: a released lease can be taken again",
	"tesseract": "verified for list desktop, reversible for a stage",
	"gh":        "verified for a read and a merge re-read as MERGED, reversible for pr create and a stage",
	"crypt":     "verified: a nebula crypt read run outside the sandbox; a write is refused",
	"aws":       "reversible: the operator's aws, run outside the sandbox as their terminal would; the broker does not judge the command",
	"container": "reversible: the operator's docker, podman, or supabase, run outside the sandbox as their terminal would; the broker does not judge the command",
	"agentread": "verified: an agent's help, version, or grok export, run with only the calling Session's scratch writable; it opens no Session",
	"passmap":   "verified: a read of the credential map's names, orgs, and repos; no secret",
	"launcher":  "reversible: a stage, applied by the operator with a backup",
	"send":      "verified for a report and an ask, reversible for a task, whose child works on its own branch until merged",
	"inbox":     "verified: a read",
	"read":      "verified: a read that marks the receipt",
	"reply":     "verified: one stored answer to an ask this peer received, sent back as a report",
	"tasks":     "verified: a read of the tasks this peer sent and their runners' logs",
	"whoami":    "verified: a read; a peerless Session first takes the peer tesseract names for its pane",
	"links":     "verified: a read of this peer's standing links that a send would get through",
	"jfdi":      "verified: the request is stored and shown; only the operator's key releases it",
	"intervene": "verified: the request is stored and shown; only the operator's key releases it",
}
