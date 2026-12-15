package harness

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Session is one agent launch: its own git worktree, scratch directory, and
// build directory, and one broker socket.
type Session struct {
	ID       string
	TaskID   string
	ParentID string
	Agent    string
	Repo     string
	Worktree string
	Branch   string
	Base     string
	// BaseBranch is the local branch --base named when the worktree was
	// cut from it, or "": c3po harness land fast-forwards it when the
	// task's checkout cannot.
	BaseBranch string
	Scratch    string
	Build      string
	Pane       string
	Socket     string
	Depth      int
	// RequestedBy is the Session that asked the broker for this one on
	// another repo with c3po harness task.
	RequestedBy string
	// ReadOnly Sessions get no broker write or merge.
	ReadOnly bool
	// PeerID is the tesseract pane this top-level Session runs in, or "".
	PeerID string
	// Extra are writable paths the parent granted the child.
	Extra []string
	// Unconfined is an agent the operator started in the root session: no
	// sandbox and no worktree, and its broker answers only its peer
	// commands.
	Unconfined bool
	profile    Profile
	ended      bool
}

// openSpec is what a new Session is made from. Repo is the git root for a
// top-level Session; a child takes its parent's.
type openSpec struct {
	Profile Profile
	Repo    string
	Parent  *Session
	Extra   []string
	Pane    string
	// Peer is the peer a top-level Session runs as, or "".
	Peer string
	// Adopt is an existing harness worktree to reuse, for grok --resume.
	Adopt string
	// Base is the revision a new worktree is cut from; empty is HEAD.
	Base string
	// Requester is the Session a task Session was opened for. It sets
	// requested_by and the depth, not the parent or the Task.
	Requester *Session
	ReadOnly  bool
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// open makes the Session's directories and worktree and records it. A
// top-level Session starts a Task; a child shares its parent's Task, and
// its scratch and build directories sit inside its parent's scratch.
func (b *Broker) open(o openSpec) (*Session, error) {
	o.Profile = accountProfile(o.Profile, withAccount(o.Profile.Name, b.Env))
	id := newID()
	s := &Session{ID: id, Agent: o.Profile.Name, Repo: o.Repo, Pane: o.Pane, PeerID: o.Peer, Extra: o.Extra, ReadOnly: o.ReadOnly, profile: o.Profile}
	if r := o.Requester; r != nil {
		s.RequestedBy, s.Depth = r.ID, r.Depth+1
	}
	s.Socket = filepath.Join(b.Sockets, id, "broker.sock")
	from := o.Repo
	if o.Adopt != "" {
		if err := b.adopt(s, o.Adopt); err != nil {
			return nil, err
		}
	} else {
		home := filepath.Join(b.Root, "sessions", id)
		s.Worktree = filepath.Join(home, "worktree")
		s.Scratch, s.Build = filepath.Join(home, "scratch"), filepath.Join(home, "build")
		s.Branch = "c3po/" + id
	}
	if p := o.Parent; p != nil {
		s.TaskID, s.ParentID, s.Repo, s.Depth = p.TaskID, p.ID, p.Repo, p.Depth+1
		s.Scratch = filepath.Join(p.Scratch, "children", id, "scratch")
		s.Build = filepath.Join(p.Scratch, "children", id, "build")
		from = p.Worktree
	}
	rev := "HEAD"
	if o.Base != "" {
		rev = o.Base + "^{commit}"
	}
	base, err := git(from, "rev-parse", "--verify", "--quiet", rev)
	if err != nil {
		return nil, fmt.Errorf("%s is not a commit in %s", strings.TrimSuffix(rev, "^{commit}"), from)
	}
	s.Base = base
	if o.Requester != nil {
		s.BaseBranch = baseBranch(from, o.Base, base)
	}
	if err := s.makeDirs(); err != nil {
		return nil, err
	}
	if err := writeSessionShims(s.bin(), b.Self); err != nil {
		return nil, err
	}
	if o.Adopt != "" {
		if err := s.ensureWorktree(); err != nil {
			return nil, err
		}
	} else if _, err := git(s.Repo, "worktree", "add", "--quiet", "-b", s.Branch, s.Worktree, s.Base); err != nil {
		return nil, err
	}
	if err := writeSessionHook(s.Worktree); err != nil {
		return nil, err
	}
	if o.Adopt != "" {
		reopened, err := reopenSession(s)
		if err != nil {
			return nil, err
		}
		if reopened {
			old := s.Socket
			s.Socket = filepath.Join(b.Sockets, s.ID, "broker.sock")
			if old != s.Socket {
				_ = os.RemoveAll(filepath.Dir(old))
			}
			if err := s.makeDirs(); err != nil {
				return nil, err
			}
			if err := recordSessionHook(s); err != nil {
				return nil, err
			}
			return s, nil
		}
	}
	if s.ParentID == "" {
		s.TaskID = newID()
		if err := insertTask(s.TaskID, s.Repo, s.RequestedBy, s.BaseBranch); err != nil {
			return nil, err
		}
	}
	if err := insertSession(s); err != nil {
		return nil, err
	}
	return s, recordSessionHook(s)
}

// brokeredTools are the programs whose shim in a Session's bin runs c3po
// harness <name>, which asks the broker.
var brokeredTools = append([]string{"tesseract", "gh", "nebula", "aws"}, containerCLIs...)

// writeSessionShims writes a Session's bin: a shim for each brokered tool,
// the path file, and the agent shims.
func writeSessionShims(bin, self string) error {
	for _, name := range brokeredTools {
		if err := writeShim(bin, name, self, "harness "+name); err != nil {
			return err
		}
	}
	if err := writePathFile(bin); err != nil {
		return err
	}
	for _, name := range shimNames {
		if err := writeShim(bin, name, self, name); err != nil {
			return err
		}
	}
	return nil
}

// adopt points s at an existing harness worktree instead of a new one.
func (b *Broker) adopt(s *Session, path string) error {
	path = filepath.Clean(path)
	if !harnessWorktree(b.Root, path) {
		return fmt.Errorf("%s is not a c3po grok worktree", path)
	}
	parent := filepath.Dir(path)
	s.Worktree = path
	s.Scratch = filepath.Join(parent, "scratch")
	s.Build = filepath.Join(parent, "build")
	s.Branch = "c3po/" + filepath.Base(parent)
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		if branch, err := git(path, "branch", "--show-current"); err == nil && branch != "" {
			s.Branch = branch
		}
	}
	return nil
}

// ensureWorktree checks out s.Branch at s.Worktree when the directory is gone.
func (s *Session) ensureWorktree() error {
	if info, err := os.Stat(s.Worktree); err == nil && info.IsDir() {
		return nil
	}
	if _, err := git(s.Repo, "show-ref", "--verify", "--quiet", "refs/heads/"+s.Branch); err == nil {
		_, err = git(s.Repo, "worktree", "add", "--quiet", s.Worktree, s.Branch)
		return err
	}
	_, err := git(s.Repo, "worktree", "add", "--quiet", "-b", s.Branch, s.Worktree, s.Base)
	return err
}

// bin holds the Session's shims, first on its agent's PATH. It sits beside
// the scratch directory, so the agent cannot write it.
func (s *Session) bin() string {
	return filepath.Join(filepath.Dir(s.Scratch), "bin")
}

func (s *Session) makeDirs() error {
	for _, dir := range []string{filepath.Dir(s.Worktree), filepath.Join(s.Scratch, "tmp"), s.Build, s.bin(), filepath.Dir(s.Socket)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// within reports whether path, with symlinks resolved, is root or inside it.
func within(root, path string) bool {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// fileHash is the SHA-256 of a file's bytes, the hash c3po ast prints, or ""
// when there is no file.
func fileHash(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// gitScoped are the variables that point git at another repository, index,
// or object store. gitRaw clears them, so a command a hook ran before
// cannot retarget the next git.
var gitScoped = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY",
	"GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_ALTERNATE_OBJECT_DIRECTORIES"}

// gitEnv is this process's environment without gitScoped and with prompts
// off. The rest, the credential helper's variables and SSH_AUTH_SOCK
// among them, is kept.
// baseBranch is the local branch rev names when it is one and is at
// commit, or "": a commit, a tag, a remote-tracking ref, an expression
// such as main~1, or HEAD names no branch a land could move.
func baseBranch(dir, rev, commit string) string {
	name := strings.TrimPrefix(rev, "refs/heads/")
	if name == "" || name == "HEAD" {
		return ""
	}
	if at, err := git(dir, "show-ref", "--verify", "--hash", "refs/heads/"+name); err != nil || at != commit {
		return ""
	}
	return name
}

func gitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "GIT_TERMINAL_PROMPT" && !slices.Contains(gitScoped, name) {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_TERMINAL_PROMPT=0")
}

// git runs git in dir with prompts off and returns trimmed stdout.
func git(dir string, args ...string) (string, error) {
	out, err := gitRaw(dir, args...)
	return strings.TrimSpace(out), err
}

func gitRaw(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("git %s: %s", args[0], msg)
	}
	return stdout.String(), nil
}

// repoRoot is the git root that holds dir.
func repoRoot(dir string) (string, error) {
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", errors.New("c3po starts an agent only inside a git repository: " + err.Error())
	}
	return root, nil
}
