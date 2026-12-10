package harness

import (
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

func TestRootUsageShowsRootShrinking(t *testing.T) {
	w := newWorld(t)
	abc, _ := w.peerSession("abc 3")
	root := openTestPeer(t, "--root")
	for i := 0; i < 3; i++ {
		guard := "git"
		if i == 2 {
			guard = "worktree"
		}
		if err := refuseStep(abc.ID, "push", "x", guard, "no"); err != nil {
			t.Fatal(err)
		}
		if _, errs, code := w.ask(abc, "", "intervene", "fix", guard); code != 0 {
			t.Fatal(errs)
		}
	}
	week49 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC).Unix()
	week50 := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC).Unix()
	sql := "UPDATE harness_root_request SET status = 'released', released_at = 1 WHERE id = 1;\n" +
		"INSERT INTO harness_root_run(peer_id, agent, mode, request_id, version_before, started_at) VALUES (" + q(root) + ", 'claude', 'interventionist', 1, 'v', " + itoa(int(week49)) + ");\n" +
		"INSERT INTO harness_root_run(peer_id, agent, mode, version_before, started_at, explained_by) VALUES (" + q(root) + ", 'claude', 'jfdi', 'v', " + itoa(int(week49)) + ", 'a guard');\n" +
		"INSERT INTO harness_root_run(peer_id, agent, mode, version_before, started_at) VALUES (" + q(root) + ", 'claude', 'jfdi', 'v', " + itoa(int(week49)) + ");\n" +
		"INSERT INTO harness_root_run(peer_id, agent, mode, version_before, started_at) VALUES (" + q(root) + ", 'claude', 'jfdi', 'v', " + itoa(int(week50)) + ")"
	if err := sqlxdb.Exec(sql); err != nil {
		t.Fatal(err)
	}
	out, errs, code := w.operator("usage")
	want := "week\tinterventionist\tjfdi\n2026-W49\t1\t2\n2026-W50\t0\t1\nunexplained jfdi runs: 2 (3, 4)\ninterventions per guard:\ngit\t2\trepeat\nworktree\t1\n"
	if code != 0 || out != want {
		t.Fatalf("usage %d %s\n got %q\nwant %q", code, errs, out, want)
	}
	out, _, _ = w.operator("usage", "--json")
	if !strings.Contains(out, `{"week":"2026-W49","interventionist":1,"jfdi":2}`) || !strings.Contains(out, `"unexplained":[3,4]`) ||
		!strings.Contains(out, `{"guard":"git","interventions":2,"repeat":true}`) {
		t.Fatalf("usage --json %s", out)
	}
	t.Setenv("C3PO_SESSION", abc.ID)
	if _, _, code := w.operator("usage"); code == 0 {
		t.Fatal("usage inside a Session")
	}
}
