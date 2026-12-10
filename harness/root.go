package harness

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
	"github.com/ryangerardwilson/c3po/internal/version"
)

// A harnessed agent never contacts root. It files a request with the
// broker; the operator releases or declines it with one key in tmux,
// outside every sandbox; a release starts a root agent in a pane of the
// permanent root session. The release key is the gate.

const rootUsage = "usage: c3po harness root pending [--peer <id>] [--json] | root release <request> | root decline <request> | " +
	"root runs [--json] | root unexplained [--json] | root explain <run> <text> | root start [<agent>] | root run <run> | " +
	"root resolve <request> --repo <harness repo> --commit <sha> --change <name> [--guard <name>]... | root usage [--json]"

// maxWant is the longest request, in bytes.
const maxWant = 8192

// RootRequest is one root request as the operator's views list it.
type RootRequest struct {
	ID          int    `json:"id"`
	Kind        string `json:"kind"`
	Session     string `json:"requested_by_session_id"`
	Peer        string `json:"peer"`
	RefusedStep int    `json:"refused_step_id"`
	Want        string `json:"want"`
	Status      string `json:"status"`
	ChangeRef   string `json:"change_ref"`
	RequestedAt int64  `json:"requested_at"`
	ReleasedAt  int64  `json:"released_at"`
	ResolvedAt  int64  `json:"resolved_at"`
	// RefusedAction, Guard, and RefusedDetail describe the cited refused
	// Step of an intervention.
	RefusedAction string `json:"refused_action"`
	Guard         string `json:"guard"`
	RefusedDetail string `json:"refused_detail"`
}

func rootRequests(where string) ([]RootRequest, error) {
	var rows []RootRequest
	err := sqlxdb.Query("SELECT r.id, r.kind, r.requested_by_session_id, COALESCE(r.refused_step_id, 0) AS refused_step_id, r.want, r.status, "+
		"COALESCE(r.change_ref, '') AS change_ref, r.requested_at, COALESCE(r.released_at, 0) AS released_at, COALESCE(r.resolved_at, 0) AS resolved_at, "+
		"COALESCE(s.action, '') AS refused_action, COALESCE(s.detail, '') AS refused_detail, "+
		"COALESCE((SELECT name FROM harness_check WHERE step_id = s.id AND result = 'refused'), '') AS guard "+
		"FROM harness_root_request r LEFT JOIN harness_step s ON s.id = r.refused_step_id WHERE "+where+" ORDER BY r.id", &rows)
	for i := range rows {
		rows[i].Peer, _ = sessionPeer(rows[i].Session)
	}
	return rows, err
}

func rootRequest(id int) (RootRequest, error) {
	rows, err := rootRequests("r.id = " + itoa(id))
	if err == nil && len(rows) == 0 {
		err = fmt.Errorf("no root request %d", id)
	}
	if err != nil {
		return RootRequest{}, err
	}
	return rows[0], nil
}

// jfdi is c3po harness jfdi <what> [--context <text>] from inside a
// Session: it files a jfdi request and starts nothing.
func (b *Broker) jfdi(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	what, context, err := parseWant(req.Args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err, "; usage: c3po harness jfdi <what needs doing> [--context <text>]")
		return 2
	}
	return b.fileRequest(s, "jfdi", 0, joinWant(what, context), stdout, stderr)
}

// intervene is c3po harness intervene [--step <id>] <what> [--context
// <text>] from inside a Session: it files an intervention request that
// cites a refused Step of this Session, the named one or the latest.
func (b *Broker) intervene(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	var args []string
	step := 0
	for i := 0; i < len(req.Args); i++ {
		if req.Args[i] == "--step" && i+1 < len(req.Args) {
			i++
			step, _ = strconv.Atoi(req.Args[i])
			if step < 1 {
				fmt.Fprintln(stderr, "c3po: --step takes a Step id")
				return 2
			}
			continue
		}
		args = append(args, req.Args[i])
	}
	what, context, err := parseWant(args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err, "; usage: c3po harness intervene [--step <id>] <what the harness should allow> [--context <text>]")
		return 2
	}
	where := "session_id = " + q(s.ID) + " AND outcome = 'refused'"
	if step != 0 {
		where += " AND id = " + itoa(step)
	}
	var rows []struct {
		ID int `json:"id"`
	}
	if err := sqlxdb.Query("SELECT COALESCE(MAX(id), 0) AS id FROM harness_step WHERE "+where, &rows); err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if len(rows) == 0 || rows[0].ID == 0 {
		if step != 0 {
			fmt.Fprintf(stderr, "c3po: step %d is not a refused Step of session %s\n", step, s.ID)
		} else {
			fmt.Fprintf(stderr, "c3po: session %s has no refused Step to cite; an intervention starts from a refusal\n", s.ID)
		}
		return 1
	}
	return b.fileRequest(s, "intervention", rows[0].ID, joinWant(what, context), stdout, stderr)
}

// parseWant reads the fixed form: what needs doing, and --context.
func parseWant(args []string) (string, string, error) {
	var words []string
	context := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--context" && i+1 < len(args) {
			i++
			context = args[i]
			continue
		}
		words = append(words, args[i])
	}
	what := strings.Join(strings.Fields(strings.Join(words, " ")), " ")
	if what == "" {
		return "", "", fmt.Errorf("say what needs doing")
	}
	return what, strings.TrimSpace(context), nil
}

// joinWant is the stored form: the one-line ask, then the context.
func joinWant(what, context string) string {
	if context == "" {
		return what
	}
	return what + "\n\n" + context
}

// fileRequest records a root request as a message Step on s and marks the
// requesting pane through tesseract.
func (b *Broker) fileRequest(s *Session, kind string, refusedStep int, want string, stdout, stderr io.Writer) int {
	if len(want) > maxWant {
		fmt.Fprintf(stderr, "c3po: a request is at most %d bytes\n", maxWant)
		return 2
	}
	b.mu.Lock()
	step := "NULL"
	if refusedStep != 0 {
		step = itoa(refusedStep)
	}
	sql := stepSQL(s.ID, "message", "executed", kind+" request", []Check{{Name: "root_request", Result: "allowed", Detail: kind}, lever(leverVerified)}) +
		fmt.Sprintf("INSERT INTO harness_root_request(kind, requested_by_session_id, refused_step_id, want, status, requested_at) "+
			"VALUES (%s, %s, %s, %s, 'requested', %d)", q(kind), q(s.ID), step, q(want), now())
	err := sqlxdb.Exec(sql)
	b.mu.Unlock()
	if err != nil {
		fmt.Fprintln(stderr, "c3po: request:", err)
		return 1
	}
	rows, err := rootRequests("r.id = (SELECT MAX(id) FROM harness_root_request WHERE requested_by_session_id = " + q(s.ID) + ")")
	if err == nil && len(rows) == 0 {
		err = fmt.Errorf("no row")
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: request: not recorded:", err)
		return 1
	}
	id := rows[0].ID
	if peer := rows[0].Peer; peer != "" {
		if err := b.desk().MarkRequest(peer, fmt.Sprintf("%s %d pending", kind, id)); err != nil {
			fmt.Fprintf(stderr, "c3po: mark: %s\n", err)
		}
	}
	if kind == "jfdi" {
		fmt.Fprintf(stdout, "filed jfdi request %d; run c3po harness watch jfdi %d and tell the operator what the root agent did when it finishes\n", id, id)
	} else {
		fmt.Fprintf(stdout, "filed %s request %d; the operator releases or declines it with one key\n", kind, id)
	}
	return 0
}

// watchJFDI waits on a jfdi request this Session filed. It prints each
// change, from pending through the root run, and returns when the root
// agent has written its summary, the run has ended, or the operator has
// declined it. A root agent stays in its pane after its summary, so the
// run's end, the request's resolution, and the repos come when it exits.
func (b *Broker) watchJFDI(s *Session, args []string, stdout, stderr io.Writer) int {
	id := 0
	if len(args) == 1 {
		id, _ = strconv.Atoi(args[0])
	}
	if id < 1 {
		fmt.Fprintln(stderr, "usage: c3po harness watch jfdi <request>")
		return 2
	}
	n, err := countWhere("harness_root_request", "id = "+itoa(id)+" AND kind = 'jfdi' AND requested_by_session_id = "+q(s.ID))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if n == 0 {
		fmt.Fprintf(stderr, "c3po: jfdi request %d was not filed by this session\n", id)
		return 1
	}
	deadline := time.Now().Add(watchLimit)
	last := ""
	for {
		rows, err := rootRequests("r.id = " + itoa(id))
		if err != nil || len(rows) == 0 {
			if err == nil {
				err = fmt.Errorf("jfdi request %d is gone", id)
			}
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		runs, err := rootRuns("q.id = " + itoa(id))
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		req := rows[0]
		var run RootRun
		if len(runs) > 0 {
			run = runs[len(runs)-1]
		}
		line := fmt.Sprintf("jfdi %d %s", id, req.Status)
		if run.ID != 0 {
			line = fmt.Sprintf("jfdi %d %s, root run %d", id, req.Status, run.ID)
			if run.EndedAt != 0 {
				line = fmt.Sprintf("jfdi %d ended, root run %d", id, run.ID)
			}
		}
		if line != last {
			fmt.Fprintln(stdout, line)
			last = line
		}
		summary := ""
		if run.ID != 0 {
			summary = summaryLine(filepath.Join(b.Root, "root-runs", itoa(run.ID), "summary"))
		}
		if req.Status == "declined" || req.Status == "abandoned" || run.EndedAt != 0 || summary != "" {
			if run.EndedAt != 0 || summary != "" {
				fmt.Fprintf(stdout, "summary: %s\n", or(summary, "no summary"))
			}
			if run.EndedAt != 0 && run.Repos != "" {
				fmt.Fprintf(stdout, "repos: %s\n", run.Repos)
			}
			return 0
		}
		if !time.Now().Before(deadline) {
			fmt.Fprintf(stderr, "c3po: jfdi request %d is still %s\n", id, req.Status)
			return 1
		}
		time.Sleep(watchEvery)
	}
}

// rootCommand is c3po harness root, which only the operator and tesseract
// run, outside every Session.
func rootCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if !outsideSessions("root", stderr) {
		return 1
	}
	b, err := NewBroker()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	return b.root(args, stdin, stdout, stderr)
}

// root runs one operator root command with this broker.
func (b *Broker) root(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if !outsideSessions("root", stderr) {
		return 1
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, rootUsage)
		return 2
	}
	rest := args[1:]
	asJSON := len(rest) > 0 && rest[len(rest)-1] == "--json"
	if asJSON {
		rest = rest[:len(rest)-1]
	}
	id := 0
	if len(rest) > 0 {
		id, _ = strconv.Atoi(rest[0])
	}
	switch {
	case args[0] == "pending" && (len(rest) == 0 || len(rest) == 2 && rest[0] == "--peer"):
		return b.rootPending(rest, asJSON, stdout, stderr)
	case args[0] == "release" && len(rest) == 1 && id > 0:
		return b.rootRelease(id, stdout, stderr)
	case args[0] == "decline" && len(rest) == 1 && id > 0:
		return b.rootDecline(id, stdout, stderr)
	case args[0] == "runs" && len(rest) == 0:
		return printRuns("1", asJSON, stdout, stderr)
	case args[0] == "unexplained" && len(rest) == 0:
		return printRuns("r.mode = 'jfdi' AND r.explained_by IS NULL", asJSON, stdout, stderr)
	case args[0] == "explain" && len(rest) >= 2 && id > 0:
		return explainRun(id, strings.Join(rest[1:], " "), stderr)
	case args[0] == "start" && len(rest) <= 1:
		return b.rootStart(strings.Join(rest, ""), stdin, stdout, stderr)
	case args[0] == "run" && len(rest) == 1 && id > 0:
		return b.rootRun(id, stdin, stdout, stderr)
	case args[0] == "resolve":
		return b.rootResolve(args[1:], stdout, stderr)
	case args[0] == "usage" && len(rest) == 0:
		return printUsage(asJSON, stdout, stderr)
	}
	fmt.Fprintln(stderr, rootUsage)
	return 2
}

func (b *Broker) rootPending(rest []string, asJSON bool, stdout, stderr io.Writer) int {
	rows, err := rootRequests("r.status = 'requested'")
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if len(rest) == 2 {
		var mine []RootRequest
		for _, r := range rows {
			if r.Peer == rest[1] {
				mine = append(mine, r)
			}
		}
		rows = mine
	}
	if asJSON {
		if rows == nil {
			rows = []RootRequest{}
		}
		return encodeJSON(stdout, stderr, rows)
	}
	for _, r := range rows {
		first, _, _ := strings.Cut(r.Want, "\n")
		refused := ""
		if r.RefusedStep != 0 {
			refused = fmt.Sprintf("\trefused %s by %s: %s", r.RefusedAction, r.Guard, r.RefusedDetail)
		}
		fmt.Fprintf(stdout, "%d\t%s\tfrom %s\t%s%s\n", r.ID, r.Kind, b.senderAddress(r.Session), first, refused)
	}
	return 0
}

// rootRelease is the operator's key: it moves the request to released,
// asks tesseract for a free root pane, records the run there, and has
// tesseract start c3po harness root run in that pane.
func (b *Broker) rootRelease(id int, stdout, stderr io.Writer) int {
	r, err := rootRequest(id)
	if err == nil && r.Status != "requested" {
		err = fmt.Errorf("request %d is %s, not requested", id, r.Status)
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: release:", err)
		return 1
	}
	agent := b.Config.Root.Agent
	if agent == "" {
		if s, err := loadSession(r.Session); err == nil {
			agent = s.Agent
		}
	}
	if _, ok := b.Config.Profile(agent, b.Host.Home); !ok {
		fmt.Fprintf(stderr, "c3po: release: no root agent %q; set [root] agent\n", agent)
		return 1
	}
	peer, err := b.desk().FreeRootPane()
	if err != nil {
		fmt.Fprintln(stderr, "c3po: release: no root pane:", err)
		return 1
	}
	mode := "jfdi"
	if r.Kind == "intervention" {
		mode = "interventionist"
	}
	t := now()
	err = sqlxdb.Exec(fmt.Sprintf("UPDATE harness_root_request SET status = 'released', released_at = %d WHERE id = %d AND status = 'requested';\n"+
		"INSERT INTO harness_root_run(peer_id, agent, mode, request_id, version_before, started_at) VALUES (%s, %s, %s, %d, %s, %d)",
		t, id, q(peer), q(agent), q(mode), id, q(version.String()), t))
	if err != nil {
		fmt.Fprintln(stderr, "c3po: release:", err)
		return 1
	}
	run, err := runOfRequest(id)
	if err != nil {
		fmt.Fprintln(stderr, "c3po: release:", err)
		return 1
	}
	if err := b.desk().StartRoot(peer, mode, []string{b.Self, "harness", "root", "run", itoa(run)}); err != nil {
		fmt.Fprintf(stderr, "c3po: release: tesseract did not start run %d: %s; run c3po harness root run %d in a root pane\n", run, err, run)
	}
	if r.Peer != "" {
		_ = b.desk().MarkRequest(r.Peer, "")
		_ = b.desk().Notice(r.Peer, fmt.Sprintf("%s request %d released: root run %d at %s", r.Kind, id, run, b.address(peer)))
	}
	fmt.Fprintf(stdout, "released %s request %d: %s run %d at %s\n", r.Kind, id, mode, run, b.address(peer))
	return 0
}

func (b *Broker) rootDecline(id int, stdout, stderr io.Writer) int {
	r, err := rootRequest(id)
	if err == nil && r.Status != "requested" {
		err = fmt.Errorf("request %d is %s, not requested", id, r.Status)
	}
	if err == nil {
		err = sqlxdb.Exec(fmt.Sprintf("UPDATE harness_root_request SET status = 'declined' WHERE id = %d AND status = 'requested'", id))
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: decline:", err)
		return 1
	}
	if r.Peer != "" {
		_ = b.desk().MarkRequest(r.Peer, "")
		_ = b.desk().Notice(r.Peer, fmt.Sprintf("%s request %d declined", r.Kind, id))
	}
	fmt.Fprintf(stdout, "declined %s request %d\n", r.Kind, id)
	return 0
}

func runOfRequest(request int) (int, error) {
	var rows []struct {
		ID int `json:"id"`
	}
	err := sqlxdb.Query("SELECT id FROM harness_root_run WHERE request_id = "+itoa(request), &rows)
	if err == nil && len(rows) == 0 {
		err = fmt.Errorf("request %d has no run", request)
	}
	if err != nil {
		return 0, err
	}
	return rows[0].ID, nil
}

// RootRun is one root run as the operator's views list it.
type RootRun struct {
	ID            int    `json:"id"`
	Peer          string `json:"peer_id"`
	Agent         string `json:"agent"`
	Mode          string `json:"mode"`
	Request       int    `json:"request_id"`
	Kind          string `json:"kind"`
	Want          string `json:"want"`
	Session       string `json:"requested_by_session_id"`
	ReleasedAt    int64  `json:"released_at"`
	StartedAt     int64  `json:"started_at"`
	EndedAt       int64  `json:"ended_at"`
	VersionBefore string `json:"version_before"`
	VersionAfter  string `json:"version_after"`
	ExplainedBy   string `json:"explained_by"`
	Repos         string `json:"repos"`
}

func rootRuns(where string) ([]RootRun, error) {
	var rows []RootRun
	err := sqlxdb.Query("SELECT r.id, r.peer_id, r.agent, r.mode, COALESCE(r.request_id, 0) AS request_id, COALESCE(q.kind, '') AS kind, "+
		"COALESCE(q.want, '') AS want, COALESCE(q.requested_by_session_id, '') AS requested_by_session_id, COALESCE(q.released_at, 0) AS released_at, "+
		"r.started_at, COALESCE(r.ended_at, 0) AS ended_at, r.version_before, COALESCE(r.version_after, '') AS version_after, "+
		"COALESCE(r.explained_by, '') AS explained_by, r.repos FROM harness_root_run r LEFT JOIN harness_root_request q ON q.id = r.request_id "+
		"WHERE "+where+" ORDER BY r.id", &rows)
	return rows, err
}

func printRuns(where string, asJSON bool, stdout, stderr io.Writer) int {
	rows, err := rootRuns(where)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if asJSON {
		if rows == nil {
			rows = []RootRun{}
		}
		return encodeJSON(stdout, stderr, rows)
	}
	for _, r := range rows {
		what, _, _ := strings.Cut(r.Want, "\n")
		if r.Request == 0 {
			what = "started by the operator in a root pane"
		}
		state := "running"
		if r.EndedAt != 0 {
			state = "ended"
		}
		fmt.Fprintf(stdout, "%d\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Mode, r.Agent, state, or(r.ExplainedBy, "unexplained"), what)
	}
	return 0
}

// explainRun notes, once, what harness change would have made a jfdi run
// unnecessary.
func explainRun(id int, text string, stderr io.Writer) int {
	text = strings.TrimSpace(text)
	n, err := countWhere("harness_root_run", "id = "+itoa(id)+" AND explained_by IS NULL")
	if err == nil && n == 0 {
		err = fmt.Errorf("run %d does not exist or is already explained", id)
	}
	if err == nil && text == "" {
		err = fmt.Errorf("say what harness change would have made run %d unnecessary", id)
	}
	if err == nil {
		err = sqlxdb.Exec(fmt.Sprintf("UPDATE harness_root_run SET explained_by = %s WHERE id = %d AND explained_by IS NULL", q(text), id))
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po: explain:", err)
		return 1
	}
	return 0
}
