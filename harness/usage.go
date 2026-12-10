package harness

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/ryangerardwilson/c3po/internal/sqlxdb"
)

// Root should shrink: the usage report shows root runs per week, the jfdi
// runs no one has explained, and the guards interventions keep citing.
// Every number is derived.

// RootUsage is c3po harness root usage.
type RootUsage struct {
	Weeks       []WeekUsage  `json:"weeks"`
	Unexplained []int        `json:"unexplained"`
	Guards      []GuardUsage `json:"guards"`
}

// WeekUsage is the root runs started in one ISO week.
type WeekUsage struct {
	Week            string `json:"week"`
	Interventionist int    `json:"interventionist"`
	Jfdi            int    `json:"jfdi"`
}

// GuardUsage is how many interventions cited a refusal by one guard.
type GuardUsage struct {
	Guard         string `json:"guard"`
	Interventions int    `json:"interventions"`
	Repeat        bool   `json:"repeat"`
}

// isoWeek is the ISO week of a unix time, YYYY-Www, in UTC.
func isoWeek(unix int64) string {
	year, week := time.Unix(unix, 0).UTC().ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week)
}

func usageReport() (RootUsage, error) {
	u := RootUsage{Weeks: []WeekUsage{}, Unexplained: []int{}, Guards: []GuardUsage{}}
	runs, err := rootRuns("1")
	if err != nil {
		return u, err
	}
	byWeek := map[string]*WeekUsage{}
	for _, r := range runs {
		week := isoWeek(r.StartedAt)
		if byWeek[week] == nil {
			byWeek[week] = &WeekUsage{Week: week}
		}
		if r.Mode == "jfdi" {
			byWeek[week].Jfdi++
			if r.ExplainedBy == "" {
				u.Unexplained = append(u.Unexplained, r.ID)
			}
		} else {
			byWeek[week].Interventionist++
		}
	}
	for _, w := range byWeek {
		u.Weeks = append(u.Weeks, *w)
	}
	sort.Slice(u.Weeks, func(i, j int) bool { return u.Weeks[i].Week < u.Weeks[j].Week })
	err = sqlxdb.Query("SELECT c.name AS guard, COUNT(*) AS interventions FROM harness_root_request r "+
		"JOIN harness_check c ON c.step_id = r.refused_step_id AND c.result = 'refused' "+
		"WHERE r.kind = 'intervention' GROUP BY c.name ORDER BY COUNT(*) DESC, c.name", &u.Guards)
	for i := range u.Guards {
		u.Guards[i].Repeat = u.Guards[i].Interventions > 1
	}
	if u.Guards == nil {
		u.Guards = []GuardUsage{}
	}
	return u, err
}

func printUsage(asJSON bool, stdout, stderr io.Writer) int {
	u, err := usageReport()
	if err != nil {
		fmt.Fprintln(stderr, "c3po:", err)
		return 1
	}
	if asJSON {
		return encodeJSON(stdout, stderr, u)
	}
	fmt.Fprintln(stdout, "week\tinterventionist\tjfdi")
	for _, w := range u.Weeks {
		fmt.Fprintf(stdout, "%s\t%d\t%d\n", w.Week, w.Interventionist, w.Jfdi)
	}
	fmt.Fprintf(stdout, "unexplained jfdi runs: %d", len(u.Unexplained))
	for i, id := range u.Unexplained {
		sep := ", "
		if i == 0 {
			sep = " ("
		}
		fmt.Fprintf(stdout, "%s%d", sep, id)
	}
	if len(u.Unexplained) > 0 {
		fmt.Fprint(stdout, ")")
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "interventions per guard:")
	for _, g := range u.Guards {
		repeat := ""
		if g.Repeat {
			repeat = "\trepeat"
		}
		fmt.Fprintf(stdout, "%s\t%d%s\n", g.Guard, g.Interventions, repeat)
	}
	return 0
}
