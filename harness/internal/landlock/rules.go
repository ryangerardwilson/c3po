package landlock

import (
	"os"
	"path/filepath"
	"strings"
)

// Rules maps each path to the rights granted beneath it. Landlock only
// grants, so a path is kept out by granting each of its siblings instead of
// its parent, all the way down from the root of the grant. A directory on
// the way to a hidden path gets no rule of its own: it can be walked
// through but not listed or, for writes, added to. Entries made there after
// the grant are not reachable either. Locked paths get no exception: each
// writable root is granted in full, and the locked paths in it are
// read-only mounts.
func Rules(p Policy) map[string]uint64 {
	rules := map[string]uint64{}
	hidden := canonical(p.Hidden)
	grant(rules, "/", hidden, readAccess)
	for _, root := range canonical(p.Writable) {
		if exists(root) {
			grant(rules, root, hidden, writeAccess)
		}
	}
	for _, dev := range p.Devices {
		if exists(dev) {
			rules[dev] |= deviceAccess
		}
	}
	for _, dir := range canonical(p.Sockets) {
		if exists(dir) {
			rules[dir] |= resolveUnix
		}
	}
	return rules
}

// grant gives access beneath path except beneath any path in except.
func grant(rules map[string]uint64, path string, except []string, access uint64) {
	switch relation(path, except) {
	case kept:
		return
	case clear:
		rules[path] |= access
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}
	for _, e := range entries {
		child := filepath.Join(path, e.Name())
		if e.Type()&os.ModeSymlink != 0 && !linkClear(child, except) {
			continue
		}
		grant(rules, child, except, access)
	}
}

type place int

const (
	clear    place = iota // nothing in except is at or beneath path
	kept                  // path is in except or beneath one
	contains              // something in except is beneath path
)

func relation(path string, except []string) place {
	out := clear
	for _, x := range except {
		switch {
		case beneath(path, x):
			return kept
		case beneath(x, path):
			out = contains
		}
	}
	return out
}

// beneath reports whether path is dir or inside it.
func beneath(path, dir string) bool {
	if path == dir || dir == "/" {
		return true
	}
	return strings.HasPrefix(path, dir+"/")
}

// linkClear reports whether a symlink leads somewhere grantable in full. A
// rule on a link applies to its target, so a link into or above a kept path
// is skipped, and so is a dangling one.
func linkClear(link string, except []string) bool {
	target, err := filepath.EvalSymlinks(link)
	if err != nil {
		return false
	}
	return relation(target, except) == clear
}

// canonical resolves symlinks in each path that exists, so a rule and an
// exception compare as the kernel sees them.
func canonical(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		} else if real, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
			p = filepath.Join(real, filepath.Base(p))
		}
		out = append(out, p)
	}
	return out
}
