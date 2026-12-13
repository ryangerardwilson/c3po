package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// grokResume is what c3po grok --resume / -r / --continue / -c asks for.
// Rank 1 is the newest session. ID and Title are empty when Rank is set
// or the flag named no session.
type grokResume struct {
	Rank  int
	ID    string
	Title string
}

// grokResumeFlag reads Grok's resume flags. ok is false when the launch is
// not a resume. A value of -N is a rank. Anything else is tried as an id,
// then as a title.
func grokResumeFlag(args []string) (grokResume, bool, error) {
	var out grokResume
	found := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		var value string
		var bare bool
		switch {
		case a == "--continue" || a == "-c":
			found, bare = true, true
		case a == "--resume" || a == "-r":
			found = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				value = args[i]
			} else {
				bare = true
			}
		case strings.HasPrefix(a, "--resume="):
			found = true
			value = strings.TrimPrefix(a, "--resume=")
		case strings.HasPrefix(a, "-r="):
			found = true
			value = strings.TrimPrefix(a, "-r=")
		}
		if !found {
			continue
		}
		if bare {
			out.Rank = 1
			return out, true, nil
		}
		if value == "" {
			return grokResume{}, true, fmt.Errorf("grok resume: missing session")
		}
		if n, ok := resumeRank(value); ok {
			out.Rank = n
			return out, true, nil
		}
		out.ID = value
		out.Title = value
		return out, true, nil
	}
	return grokResume{}, false, nil
}

func resumeRank(value string) (int, bool) {
	if !strings.HasPrefix(value, "-") || len(value) < 2 {
		return 0, false
	}
	n, err := strconv.Atoi(value[1:])
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

type grokMeta struct {
	SessionID string   `json:"sessionId"`
	Title     string   `json:"title"`
	Updated   int64    `json:"updatedAtMs"`
	Archived  bool     `json:"isArchived"`
	Paths     []string `json:"workspacePaths"`
}

type grokHit struct {
	grokMeta
	Path string
}

// grokResumeWorktree is the harness worktree of the Grok session args names.
// requested is false when args do not resume. The path is under this
// machine's harness sessions directory and, when the directory exists,
// belongs to repo.
func grokResumeWorktree(home, root, repo string, args []string) (string, bool, error) {
	want, ok, err := grokResumeFlag(args)
	if err != nil || !ok {
		return "", ok, err
	}
	hits, err := grokHits(home)
	if err != nil {
		return "", true, err
	}
	var eligible []grokHit
	for _, hit := range hits {
		if grokEligible(hit, root, repo) {
			eligible = append(eligible, hit)
		}
	}
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].Updated > eligible[j].Updated })
	pick, err := pickGrok(eligible, want)
	if err != nil {
		return "", true, err
	}
	n, err := countWhere("harness_session", "ended_at IS NULL AND worktree = "+q(pick.Path))
	if err != nil {
		return "", true, err
	}
	if n > 0 {
		return "", true, fmt.Errorf("grok resume: %s is still in use", pick.Path)
	}
	if _, err := os.Stat(pick.Path); err != nil {
		branch := "c3po/" + filepath.Base(filepath.Dir(pick.Path))
		if _, err := git(repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
			return "", true, fmt.Errorf("grok resume: worktree %s is gone", pick.Path)
		}
	}
	return pick.Path, true, nil
}

func pickGrok(hits []grokHit, want grokResume) (grokHit, error) {
	if want.Rank > 0 {
		var live []grokHit
		for _, hit := range hits {
			if !hit.Archived {
				live = append(live, hit)
			}
		}
		if want.Rank > len(live) {
			return grokHit{}, fmt.Errorf("grok resume: there is no session %d", want.Rank)
		}
		return live[want.Rank-1], nil
	}
	for _, hit := range hits {
		if hit.SessionID == want.ID {
			return hit, nil
		}
	}
	var titled []grokHit
	for _, hit := range hits {
		if !hit.Archived && strings.EqualFold(hit.Title, want.Title) {
			titled = append(titled, hit)
		}
	}
	if len(titled) == 1 {
		return titled[0], nil
	}
	if len(titled) > 1 {
		return grokHit{}, fmt.Errorf("grok resume: %q matches %d sessions", want.Title, len(titled))
	}
	return grokHit{}, fmt.Errorf("grok resume: no session %q", want.ID)
}

func grokHits(home string) ([]grokHit, error) {
	old, err := grokHostHits(home)
	if err != nil {
		return nil, err
	}
	cur, err := grokCLIHits(home)
	if err != nil {
		return nil, err
	}
	return append(old, cur...), nil
}

// grokHostHits reads the older agent-host index, one meta.json per session.
func grokHostHits(home string) ([]grokHit, error) {
	dir := filepath.Join(home, ".grok", "agent-host", "sessions")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []grokHit
	for _, entry := range entries {
		body, err := os.ReadFile(filepath.Join(dir, entry.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var meta grokMeta
		if json.Unmarshal(body, &meta) != nil || meta.SessionID == "" || len(meta.Paths) == 0 {
			continue
		}
		out = append(out, grokHit{grokMeta: meta, Path: filepath.Clean(meta.Paths[0])})
	}
	return out, nil
}

// grokCLIHits reads the Grok CLI index: ~/.grok/sessions/<cwd>/<id>/summary.json.
// The resume id Grok prints lives here, not in the agent-host index.
func grokCLIHits(home string) ([]grokHit, error) {
	root := filepath.Join(home, ".grok", "sessions")
	workspaces, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []grokHit
	for _, ws := range workspaces {
		if !ws.IsDir() {
			continue
		}
		sessions, err := os.ReadDir(filepath.Join(root, ws.Name()))
		if err != nil {
			continue
		}
		for _, s := range sessions {
			if !s.IsDir() {
				continue
			}
			body, err := os.ReadFile(filepath.Join(root, ws.Name(), s.Name(), "summary.json"))
			if err != nil {
				continue
			}
			if hit, ok := grokSummaryHit(body); ok {
				out = append(out, hit)
			}
		}
	}
	return out, nil
}

type grokSummary struct {
	Info struct {
		ID  string `json:"id"`
		Cwd string `json:"cwd"`
	} `json:"info"`
	Title   string `json:"generated_title"`
	Summary string `json:"session_summary"`
	Updated string `json:"updated_at"`
	GitRoot string `json:"git_root_dir"`
}

func grokSummaryHit(body []byte) (grokHit, bool) {
	var s grokSummary
	if json.Unmarshal(body, &s) != nil || s.Info.ID == "" {
		return grokHit{}, false
	}
	path := strings.TrimRight(s.Info.Cwd, "/")
	if path == "" {
		path = strings.TrimRight(s.GitRoot, "/")
	}
	if path == "" {
		return grokHit{}, false
	}
	title := s.Title
	if title == "" {
		title = s.Summary
	}
	var updated int64
	if t, err := time.Parse(time.RFC3339Nano, s.Updated); err == nil {
		updated = t.UnixMilli()
	}
	return grokHit{
		grokMeta: grokMeta{SessionID: s.Info.ID, Title: title, Updated: updated},
		Path:     filepath.Clean(path),
	}, true
}

func grokEligible(hit grokHit, root, repo string) bool {
	if !harnessWorktree(root, hit.Path) {
		return false
	}
	info, err := os.Stat(hit.Path)
	if err != nil || !info.IsDir() {
		return true
	}
	return sameGit(repo, hit.Path)
}

// harnessWorktree reports whether path is <root>/sessions/<id>/worktree.
func harnessWorktree(root, path string) bool {
	path = filepath.Clean(path)
	rel, err := filepath.Rel(filepath.Join(root, "sessions"), path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	parent, base := filepath.Split(rel)
	return base == "worktree" && parent != "" && !strings.Contains(strings.TrimSuffix(parent, string(filepath.Separator)), string(filepath.Separator))
}

func sameGit(repo, dir string) bool {
	a, err := gitCommon(repo)
	if err != nil {
		return false
	}
	b, err := gitCommon(dir)
	if err != nil {
		return false
	}
	return a == b
}

func gitCommon(dir string) (string, error) {
	raw, err := git(dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(dir, raw)
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}
