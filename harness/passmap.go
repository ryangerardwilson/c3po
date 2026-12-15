package harness

import (
	"fmt"
	"io"

	"github.com/ryangerardwilson/c3po/internal/brokerwire"
	"github.com/ryangerardwilson/c3po/pass"
)

// passMap prints the operator's credential map, which credential name
// reaches which org and repo, for c3po pass map in a Session. The broker
// reads the file outside the sandbox; it holds names only, and the broker
// reads no token. The request is a verified run Step.
func (b *Broker) passMap(s *Session, req brokerwire.Request, stdout, stderr io.Writer) int {
	if len(req.Args) != 0 {
		fmt.Fprintln(stderr, "usage: c3po pass map")
		return 2
	}
	code := pass.PrintMap(pass.MapPath(b.Host.Home), stdout, stderr)
	checks := []Check{{Name: "passmap", Result: "allowed"}, exitCheck(code), lever(leverVerified)}
	if err := recordStep(s.ID, "run", "executed", "c3po pass map", checks); err != nil {
		fmt.Fprintf(stderr, "c3po: broker: record: %s\n", err)
	}
	return code
}
