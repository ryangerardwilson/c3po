package harness

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// A peer talks to another only by asking the broker, along a link the
// operator granted. A report waits in the recipient's inbox; the
// recipient's pane gets one line, never the body. An ask waits there too,
// and one line naming it goes into the recipient's own conversation, so
// that agent answers it with c3po harness reply.

const (
	sendUsage = "usage: c3po harness send <session> <position> report|task|ask [--reply-to <id>] [--body <text>]"
	// maxBody is the longest message body, in bytes.
	maxBody = 32768
)

type sendRequest struct {
	session  string
	position int
	kind     string
	replyTo  int
	body     []byte
	bodySet  bool
}

func parseSend(args []string) (sendRequest, error) {
	var r sendRequest
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case (a == "--reply-to" || a == "--body") && i+1 < len(args):
			i++
			if a == "--body" {
				r.body, r.bodySet = []byte(args[i]), true
				continue
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return r, fmt.Errorf("--reply-to takes a message id; %s", sendUsage)
			}
			r.replyTo = n
		case strings.HasPrefix(a, "-"):
			return r, fmt.Errorf("unexpected flag %q; %s", a, sendUsage)
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 3 || (rest[2] != "report" && rest[2] != "task" && rest[2] != "ask") {
		return r, fmt.Errorf("%s", sendUsage)
	}
	n, err := strconv.Atoi(rest[1])
	if err != nil || n < 1 {
		return r, fmt.Errorf("position %q is not a number from 1; %s", rest[1], sendUsage)
	}
	r.session, r.position, r.kind = rest[0], n, rest[2]
	return r, nil
}

// bodyCommand is c3po harness send or reply inside a Session. Without
// --body the body is stdin, read here, inside the sandbox, and sent to the
// broker.
func bodyCommand(op string, args []string, stdout, stderr io.Writer) int {
	var stdin []byte
	if !hasArg(args, "--body") {
		stdin, _ = io.ReadAll(io.LimitReader(os.Stdin, maxBody+1))
	}
	return toBrokerWith(op, args, stdin, stdout, stderr)
}

// refuser records a refused message Step for detail on the Session and
// prints the reason, naming what is missing and who fixes it.
func refuser(s *Session, detail string, stderr io.Writer) func(guard, why string) int {
	return func(guard, why string) int {
		if err := refuseStep(s.ID, "message", detail, guard, why); err != nil {
			fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
		}
		fmt.Fprintf(stderr, "c3po: send refused: %s\n", why)
		return 1
	}
}

// send delivers one message from the Session's peer, or records why not as
// a refused message Step.
func (b *Broker) send(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	unbound := b.bind(s, stderr)
	b.mu.Lock()
	defer b.mu.Unlock()
	r, err := parseSend(req.Args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	body := r.body
	if !r.bodySet {
		body = req.Stdin
	}
	address := fmt.Sprintf("%s %d", r.session, r.position)
	detail := r.kind + " to " + address
	refuse := refuser(s, detail, stderr)
	from, err := sessionPeer(s.ID)
	if err != nil {
		return refuse("sender", err.Error())
	}
	if from == "" {
		return refuse("sender", fmt.Sprintf("session %s has no peer, and only a peer's Session sends: %s", s.ID, unbound))
	}
	if why := bodyRefusal(body); why != "" {
		return refuse("body", why)
	}
	to, err := b.desk().Resolve(r.session, r.position)
	if err != nil {
		return refuse("address", b.addressRefusal(r.session, r.position, err))
	}
	if why := recipientRefusal(to, address, r.kind); why != "" {
		return refuse("recipient", why)
	}
	if _, ok, err := standingLink(from, to, r.kind); err != nil || !ok {
		return refuse("link", b.linkRefusal(from, to, address, r.kind))
	}
	if why := replyRefusal(r.replyTo, from); why != "" {
		return refuse("reply_to", why)
	}
	checks := []Check{{Name: "link", Result: "allowed"}, {Name: "recipient", Result: "allowed", Detail: to},
		{Name: "body", Result: "passed", Detail: strconv.Itoa(len(body)) + " bytes"}}
	switch r.kind {
	case "task":
		return b.sendTask(s, r, body, from, to, address, detail, checks, refuse, stdout, stderr)
	case "ask":
		return b.sendAsk(s, r, body, from, to, address, detail, checks, refuse, stdout, stderr)
	}
	id, err := deliver(s.ID, to, r.kind, body, r.replyTo, address, detail, append(checks, lever(leverVerified)), "")
	if err != nil {
		fmt.Fprintf(stderr, "c3po: send: %s\n", err)
		return 1
	}
	b.notify(to, id, fmt.Sprintf("report %d from %s: c3po harness read %d", id, b.address(from), id), stderr)
	fmt.Fprintf(stdout, "sent report %d to %s\n", id, address)
	return 0
}

func bodyRefusal(body []byte) string {
	switch {
	case len(body) == 0:
		return "the body is empty; the agent sends one with --body or on stdin"
	case len(body) > maxBody:
		return fmt.Sprintf("the body is %d bytes or more, over the %d-byte limit; the agent shortens it", len(body), maxBody)
	case bytes.IndexByte(body, 0) >= 0:
		return "the body holds a NUL byte; the agent removes it"
	}
	return ""
}

// addressRefusal says why session position named no peer, and who fixes
// it: the operator manages the session, or the agent picks an address.
func (b *Broker) addressRefusal(session string, position int, err error) string {
	n, perr := b.desk().Panes(session)
	switch {
	case perr != nil:
		return fmt.Sprintf("%s %d does not resolve: %s; the operator checks tesseract list peers", session, position, err)
	case n == 0:
		return fmt.Sprintf("session %s is not managed; the operator runs tesseract manage session %s", session, session)
	case position > n:
		return fmt.Sprintf("session %s has %d panes, so there is no %s %d; the agent sends to an address c3po harness links lists", session, n, session, position)
	}
	return fmt.Sprintf("%s %d does not resolve: %s; the operator runs tesseract enforce row %s", session, position, err, session)
}

// linkRefusal says that no link lets from send to a message of kind, and
// the operator's command that grants one.
func (b *Broker) linkRefusal(from, to, address, kind string) string {
	sender := b.address(from)
	grant := fmt.Sprintf("c3po harness link grant %s %s %s", from, to, kind)
	if !strings.HasPrefix(sender, "peer ") {
		grant = fmt.Sprintf("tesseract grant link %s %s %s", sender, address, kind)
	}
	return fmt.Sprintf("no link lets %s send %s a %s; the operator runs %s", sender, address, kind, grant)
}

// recipientRefusal says why peer, at address, cannot receive a message of
// kind, and who fixes it, or "": it must be an open harnessed peer with an
// open harness Session. A pane running only a shell is refused, not queued.
// Root takes no message and no question.
func recipientRefusal(peer, address, kind string) string {
	var rows []struct {
		Kind   string `json:"kind"`
		Closed int64  `json:"closed_at"`
		Open   int    `json:"open"`
	}
	err := sqlxdb.Query("SELECT kind, COALESCE(closed_at, 0) AS closed_at, "+
		"(SELECT COUNT(*) FROM harness_session WHERE peer_id = p.id AND ended_at IS NULL) AS open FROM harness_peer p WHERE id = "+q(peer), &rows)
	switch {
	case err != nil:
		return err.Error()
	case len(rows) == 0:
		return fmt.Sprintf("%s is peer %s, which c3po has no record of; the operator checks c3po harness peer list", address, peer)
	case rows[0].Kind != "harnessed" && kind == "ask":
		return fmt.Sprintf("%s is a root peer, and no ask goes to root: root takes no question; when the operator wants root to act, they say jfdi and the agent files c3po harness jfdi", address)
	case rows[0].Kind != "harnessed":
		return fmt.Sprintf("%s is a root peer, and no message goes to root; when the operator wants root to act, they say jfdi and the agent files c3po harness jfdi", address)
	case rows[0].Closed != 0:
		return fmt.Sprintf("%s is peer %s, which is closed; the operator checks c3po harness peer list", address, peer)
	case rows[0].Open == 0:
		return fmt.Sprintf("%s runs no harness Session, so a message to it is refused, not queued; the operator starts c3po claude, codex, or grok there", address)
	}
	return ""
}

// replyRefusal says why replyTo cannot be replied to by peer, or "": a
// reply answers a message that peer received.
func replyRefusal(replyTo int, peer string) string {
	if replyTo == 0 {
		return ""
	}
	n, err := countWhere("harness_message", "id = "+itoa(replyTo)+" AND to_peer_id = "+q(peer))
	if err != nil {
		return err.Error()
	}
	if n == 0 {
		return fmt.Sprintf("message %d was not sent to this peer; the agent replies to a message c3po harness inbox lists", replyTo)
	}
	return ""
}

// deliver writes the message Step, its Checks, the message, and its
// receipt in one transaction and returns the message id. extra is more
// statements for the same transaction.
func deliver(session, to, kind string, body []byte, replyTo int, address, detail string, checks []Check, extra string) (int, error) {
	sum := sha256.Sum256(body)
	reply := "NULL"
	if replyTo != 0 {
		reply = itoa(replyTo)
	}
	sql := stepSQL(session, "message", "executed", detail, checks) +
		fmt.Sprintf("INSERT INTO harness_message(from_session_id, to_peer_id, kind, body, body_sha256, reply_to_id, address_as_typed, step_id, sent_at) "+
			"VALUES (%s, %s, %s, %s, %s, %s, %s, (SELECT MAX(id) FROM harness_step WHERE session_id = %s), %d);\n",
			q(session), q(to), q(kind), q(string(body)), q(hex.EncodeToString(sum[:])), reply, q(address), q(session), now()) +
		"INSERT INTO harness_receipt(message_id) VALUES ((SELECT MAX(id) FROM harness_message WHERE from_session_id = " + q(session) + "))" + extra
	if err := sqlxdb.Exec(sql); err != nil {
		return 0, err
	}
	var rows []struct {
		ID int `json:"id"`
	}
	err := sqlxdb.Query("SELECT MAX(id) AS id FROM harness_message WHERE from_session_id = "+q(session), &rows)
	if err != nil || len(rows) == 0 {
		return 0, fmt.Errorf("the message was not recorded: %v", err)
	}
	return rows[0].ID, nil
}

// notify asks tesseract to show the recipient's pane line, one line about
// message id that never holds its body, and records when it accepted.
func (b *Broker) notify(to string, id int, line string, stderr io.Writer) {
	if err := b.desk().Notice(to, line); err != nil {
		fmt.Fprintf(stderr, "c3po: notice: %s; message %d waits in the inbox\n", err, id)
		return
	}
	if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_receipt SET notified_at = %d WHERE message_id = %d", now(), id)); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
}

// address is the peer's live address as tesseract places it, or its id.
func (b *Broker) address(peer string) string {
	if addr, err := b.desk().Locate(peer); err == nil && addr != "" {
		return addr
	}
	return "peer " + peer
}

// sessionPeer is the peer a Session acts for: its own, or the first one
// found walking up parents and then a task's requester. "" when none.
func sessionPeer(id string) (string, error) {
	var rows []struct {
		Peer string `json:"peer"`
	}
	err := sqlxdb.Query("WITH RECURSIVE up(id, next, peer, depth) AS ("+
		"SELECT s.id, COALESCE(s.parent_id, t.requested_by), s.peer_id, 0 FROM harness_session s JOIN harness_task t ON t.id = s.task_id WHERE s.id = "+q(id)+
		" UNION ALL SELECT s.id, COALESCE(s.parent_id, t.requested_by), s.peer_id, up.depth + 1 FROM up "+
		"JOIN harness_session s ON s.id = up.next JOIN harness_task t ON t.id = s.task_id WHERE up.peer IS NULL AND up.depth < 64) "+
		"SELECT peer FROM up WHERE peer IS NOT NULL ORDER BY depth LIMIT 1", &rows)
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0].Peer, nil
}

// inboxRow is one message as the recipient's inbox shows it.
type inboxRow struct {
	ID      int    `json:"id"`
	Kind    string `json:"kind"`
	From    string `json:"from_session_id"`
	Body    string `json:"body"`
	ReplyTo int    `json:"reply_to_id"`
	SentAt  int64  `json:"sent_at"`
	ReadAt  int64  `json:"read_at"`
}

func inboxRows(peer, where string) ([]inboxRow, error) {
	var rows []inboxRow
	err := sqlxdb.Query("SELECT m.id, m.kind, m.from_session_id, m.body, COALESCE(m.reply_to_id, 0) AS reply_to_id, m.sent_at, "+
		"COALESCE(r.read_at, 0) AS read_at FROM harness_message m LEFT JOIN harness_receipt r ON r.message_id = m.id "+
		"WHERE m.to_peer_id = "+q(peer)+where+" ORDER BY m.id", &rows)
	return rows, err
}

// inboxOwner is the peer s is the own Session of, as the store records it,
// binding a peerless Session first; otherwise it says why not and returns
// "".
func (b *Broker) inboxOwner(s *Session, stderr io.Writer) string {
	why := b.bind(s, stderr)
	peer, err := ownPeer(s.ID)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return ""
	}
	if peer == "" {
		fmt.Fprintf(stderr, "c3po: session %s has no peer, and only a peer's own Session reads the inbox: %s\n", s.ID, why)
	}
	return peer
}

// inbox lists the messages to the Session's peer. Only the peer's own
// top-level Session reads its inbox.
func (b *Broker) inbox(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	peer := b.inboxOwner(s, stderr)
	if peer == "" {
		return 1
	}
	rows, err := inboxRows(peer, "")
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	for _, r := range rows {
		state := "unread"
		if r.ReadAt != 0 {
			state = "read"
		}
		first, _, _ := strings.Cut(r.Body, "\n")
		if len(first) > 72 {
			first = first[:72] + "..."
		}
		fmt.Fprintf(stdout, "%d\t%s\tfrom %s\t%s\t%s\n", r.ID, r.Kind, b.senderAddress(r.From), state, first)
	}
	return 0
}

// watchEvery and watchLimit are how often and how long watch looks for the
// reply report. Tests shorten them.
var (
	watchEvery = 200 * time.Millisecond
	watchLimit = 2 * time.Hour
)

// watch waits until a report answering message id is in this Session's
// inbox, prints it, and marks it read. The sender runs it after an ask so
// the operator hears the answer in the same turn.
func (b *Broker) watch(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	if len(req.Args) >= 1 && req.Args[0] == "jfdi" {
		return b.watchJFDI(s, req.Args[1:], stdout, stderr)
	}
	peer := b.inboxOwner(s, stderr)
	if peer == "" {
		return 1
	}
	id := 0
	if len(req.Args) == 1 {
		id, _ = strconv.Atoi(req.Args[0])
	}
	if id < 1 {
		fmt.Fprintln(stderr, "usage: c3po harness watch <message-id>")
		return 2
	}
	n, err := countWhere("harness_message", "id = "+itoa(id)+" AND from_session_id = "+q(s.ID))
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if n == 0 {
		fmt.Fprintf(stderr, "c3po: message %d was not sent by this session\n", id)
		return 1
	}
	deadline := time.Now().Add(watchLimit)
	for {
		rows, err := inboxRows(peer, " AND m.reply_to_id = "+itoa(id)+" AND m.kind = 'report'")
		if err != nil {
			fmt.Fprintln(stderr, "c3po:", err)
			return 1
		}
		if len(rows) > 0 {
			r := rows[0]
			fmt.Fprintf(stdout, "%s %d from %s, sent %s\n", r.Kind, r.ID, b.senderAddress(r.From), time.Unix(r.SentAt, 0).Format(time.RFC3339))
			fmt.Fprintf(stdout, "in reply to %d\n\n%s\n", r.ReplyTo, strings.TrimRight(r.Body, "\n"))
			if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_receipt SET read_at = %d WHERE message_id = %d AND read_at IS NULL", now(), r.ID)); err != nil {
				fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
			}
			return 0
		}
		if !time.Now().Before(deadline) {
			fmt.Fprintf(stderr, "c3po: message %d has no answer yet\n", id)
			return 1
		}
		time.Sleep(watchEvery)
	}
}

// read prints one message to the Session's peer and marks it read.
func (b *Broker) read(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	peer := b.inboxOwner(s, stderr)
	if peer == "" {
		return 1
	}
	id := 0
	if len(req.Args) == 1 {
		id, _ = strconv.Atoi(req.Args[0])
	}
	if id < 1 {
		fmt.Fprintln(stderr, "usage: c3po harness read <message-id>")
		return 2
	}
	rows, err := inboxRows(peer, " AND m.id = "+itoa(id))
	if err == nil && len(rows) == 0 {
		err = fmt.Errorf("message %d was not sent to this peer", id)
	}
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	r := rows[0]
	fmt.Fprintf(stdout, "%s %d from %s, sent %s\n", r.Kind, r.ID, b.senderAddress(r.From), time.Unix(r.SentAt, 0).Format(time.RFC3339))
	if r.ReplyTo != 0 {
		fmt.Fprintf(stdout, "in reply to %d\n", r.ReplyTo)
	}
	fmt.Fprintf(stdout, "\n%s\n", strings.TrimRight(r.Body, "\n"))
	if r.Kind == "ask" {
		fmt.Fprintf(stdout, "\nanswer with c3po harness reply %d --body <answer>\n", r.ID)
	}
	if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_receipt SET read_at = %d WHERE message_id = %d AND read_at IS NULL", now(), id)); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	if unread, err := inboxRows(peer, " AND r.read_at IS NULL"); err == nil && len(unread) == 0 {
		_ = b.desk().Notice(peer, "")
	}
	return 0
}

// senderAddress is where the Session that sent a message sits now.
func (b *Broker) senderAddress(session string) string {
	peer, err := sessionPeer(session)
	if err != nil || peer == "" {
		return "session " + session
	}
	return b.address(peer)
}
