package harness

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// An ask is a question for the agent in the named pane. A task is never
// answered by that pane: a headless child does the work. An ask waits in
// the recipient's inbox, one line naming it goes into the recipient's own
// conversation, and that agent answers with c3po harness reply, which
// sends the answer back to the asking peer as a report. Root takes no ask.

const replyUsage = "usage: c3po harness reply <ask-id> [--body <text>]"

// sendAsk records the ask and puts its line into the recipient's
// conversation. A task's Session sends no ask: nothing would be there to
// take the answer.
func (b *Broker) sendAsk(s *Session, r sendRequest, body []byte, from, to, address, detail string, checks []Check,
	refuse func(string, string) int, stdout, stderr io.Writer) int {
	if child, err := inTaskChild(s.ID); err != nil || child {
		return refuse("task_child", fmt.Sprintf("session %s works on a task, and a task's Session sends no ask, because it ends before an answer comes; the agent sends a report instead", s.ID))
	}
	id, err := deliver(s.ID, to, "ask", body, r.replyTo, address, detail, append(checks, lever(leverVerified)), "")
	if err != nil {
		fmt.Fprintf(stderr, "c3po: send: %s\n", err)
		return 1
	}
	b.prompt(to, id, askLine(id, b.address(from)), stderr)
	fmt.Fprintf(stdout, "sent ask %d to %s; its agent answers with c3po harness reply %d, and the answer comes to this peer's inbox as a report\n", id, address, id)
	return 0
}

// askLine is the one line an ask puts into the recipient's conversation.
// It names the ask and the reply command and never holds the body, which
// c3po harness read prints.
func askLine(id int, from string) string {
	return fmt.Sprintf("ask %d from %s: read it with c3po harness read %d and answer with c3po harness reply %d", id, from, id, id)
}

// prompt asks tesseract to put line into the recipient's conversation once
// its agent is idle, and records when it accepted. When tesseract cannot,
// the line goes on the pane's border instead and the ask waits in the
// inbox.
func (b *Broker) prompt(to string, id int, line string, stderr io.Writer) {
	if err := b.desk().Ask(to, line); err != nil {
		fmt.Fprintf(stderr, "c3po: ask: %s; the pane's border shows it instead and ask %d waits in the inbox\n", err, id)
		b.notify(to, id, line, stderr)
		return
	}
	if err := sqlxdb.Exec(fmt.Sprintf("UPDATE harness_receipt SET notified_at = %d WHERE message_id = %d", now(), id)); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
}

func parseReply(args []string) (int, []byte, bool, error) {
	var body []byte
	set := false
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--body" && i+1 < len(args):
			i++
			body, set = []byte(args[i]), true
		case strings.HasPrefix(a, "-"):
			return 0, nil, false, fmt.Errorf("unexpected flag %q; %s", a, replyUsage)
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 1 {
		return 0, nil, false, fmt.Errorf("%s", replyUsage)
	}
	id, err := strconv.Atoi(rest[0])
	if err != nil || id < 1 {
		return 0, nil, false, fmt.Errorf("%q is not a message id; %s", rest[0], replyUsage)
	}
	return id, body, set, nil
}

// reply is c3po harness reply: the asked peer's own Session answers an ask
// once, and the answer goes to the asking peer as a report in reply to it.
// It needs no link back: the ask link is the operator's permission for the
// answer too.
func (b *Broker) reply(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	unbound := b.bind(s, stderr)
	b.mu.Lock()
	defer b.mu.Unlock()
	id, body, set, err := parseReply(req.Args)
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 2
	}
	if !set {
		body = req.Stdin
	}
	detail := fmt.Sprintf("answer to ask %d", id)
	refuse := refuser(s, detail, stderr)
	me, err := ownPeer(s.ID)
	if err != nil {
		return refuse("sender", err.Error())
	}
	if me == "" {
		return refuse("sender", fmt.Sprintf("session %s has no peer, and only the asked peer's own Session answers an ask: %s", s.ID, unbound))
	}
	var asks []struct {
		From     string `json:"from_session_id"`
		Answered int    `json:"answered"`
	}
	err = sqlxdb.Query("SELECT m.from_session_id, COALESCE((SELECT MIN(a.id) FROM harness_message a JOIN harness_session r ON r.id = a.from_session_id "+
		"WHERE a.reply_to_id = m.id AND a.kind = 'report' AND r.peer_id = m.to_peer_id), 0) AS answered "+
		"FROM harness_message m WHERE m.id = "+itoa(id)+" AND m.kind = 'ask' AND m.to_peer_id = "+q(me), &asks)
	switch {
	case err != nil:
		return refuse("reply", err.Error())
	case len(asks) == 0:
		return refuse("reply", fmt.Sprintf("message %d is not an ask to this peer; the agent answers an ask c3po harness inbox lists", id))
	case asks[0].Answered != 0:
		return refuse("reply", fmt.Sprintf("ask %d is already answered by report %d; the agent sends anything more as a report", id, asks[0].Answered))
	}
	if why := bodyRefusal(body); why != "" {
		return refuse("body", why)
	}
	asker, err := sessionPeer(asks[0].From)
	if err == nil && asker == "" {
		err = fmt.Errorf("the Session that sent ask %d has no peer now, so nothing can take the answer", id)
	}
	if err != nil {
		return refuse("recipient", err.Error())
	}
	address := b.address(asker)
	rid, err := deliver(s.ID, asker, "report", body, id, address, detail,
		[]Check{{Name: "reply", Result: "allowed", Detail: "ask " + itoa(id)},
			{Name: "body", Result: "passed", Detail: strconv.Itoa(len(body)) + " bytes"}, lever(leverVerified)}, "")
	if err != nil {
		fmt.Fprintf(stderr, "c3po: reply: %s\n", err)
		return 1
	}
	b.notify(asker, rid, fmt.Sprintf("report %d from %s: answer to ask %d; c3po harness read %d", rid, b.address(me), id, rid), stderr)
	fmt.Fprintf(stdout, "sent report %d to %s in answer to ask %d\n", rid, address, id)
	return 0
}
