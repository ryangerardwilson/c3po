// Package seal makes a sandbox's locked paths read-only with bind mounts in
// the sandbox's own mount namespace, and then gives up every capability, so
// nothing inside can remount, unmount, or unshare its way back to a
// writable copy. The operator's mounts are not touched.
//
// Landlock alone cannot do this: it only grants, and a right on a directory
// reaches every descendant, so a locked path inside a writable directory
// would leave that directory unable to gain a file.
package seal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Namespace is the SysProcAttr that starts c3po __confine in a new user
// namespace where the operator's uid and gid are 0. That is the only map
// an unprivileged process may write, and it is what lets __confine mount.
// On the host the sandbox's files stay the operator's. The starting
// process, still in the operator's namespace, writes the map before the
// child execs, and leaves nothing behind. A Go process cannot enter a new
// user namespace itself once its runtime has threads.
func Namespace() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
	}
}

// Lock gives the calling thread its own mount namespace, makes every mount
// in it private, and bind-mounts each locked path onto itself read-only,
// files and directories alike. A symlink is resolved and its target sealed.
// A missing path is created empty first, a file when its name contains a
// dot and a directory otherwise, so a session cannot plant a file the next
// session would load. Call it from a locked OS thread just before exec, in
// a process started with Namespace. It fails when any step fails; the
// caller must then not exec.
func Lock(paths []string) error {
	if err := unix.Unshare(unix.CLONE_NEWNS); err != nil {
		return fmt.Errorf("mount namespace: %w", err)
	}
	// A shared mount would carry the read-only binds to the operator.
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("private mounts: %w", err)
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			return fmt.Errorf("locked path %s is not absolute", p)
		}
		real, err := filepath.EvalSymlinks(p)
		if errors.Is(err, fs.ErrNotExist) {
			if err := materialize(p); err != nil {
				return fmt.Errorf("locked path %s: %w", p, err)
			}
			real = p
		} else if err != nil {
			return fmt.Errorf("locked path %s: %w", p, err)
		}
		if err := readOnly(real); err != nil {
			return fmt.Errorf("seal %s: %w", real, err)
		}
	}
	return nil
}

// materialize creates a missing locked path empty. A base name that
// contains a dot is a file (settings.json, CLAUDE.md); any other name is a
// directory (skills, rules). An existing path is left unchanged.
func materialize(p string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if strings.Contains(filepath.Base(p), ".") {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return f.Close()
	}
	err := os.Mkdir(p, 0o700)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}

// readOnly binds path onto itself and remounts the bind read-only. The
// remount keeps the flags of the mount it came from: a user namespace may
// not clear nosuid, nodev, noexec, or the atime mode of a mount it did not
// make.
func readOnly(path string) error {
	if err := unix.Mount(path, path, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		return fmt.Errorf("bind: %w", err)
	}
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return err
	}
	flags := uintptr(unix.MS_BIND | unix.MS_REMOUNT | unix.MS_RDONLY)
	for _, f := range kept {
		if int64(st.Flags)&f.st != 0 {
			flags |= f.ms
		}
	}
	if err := unix.Mount("", path, "", flags, ""); err != nil {
		return fmt.Errorf("remount read-only: %w", err)
	}
	if err := unix.Statfs(path, &st); err != nil {
		return err
	}
	if int64(st.Flags)&unix.ST_RDONLY == 0 {
		return errors.New("still writable after the remount")
	}
	return nil
}

var kept = []struct {
	st int64
	ms uintptr
}{
	{unix.ST_NOSUID, unix.MS_NOSUID},
	{unix.ST_NODEV, unix.MS_NODEV},
	{unix.ST_NOEXEC, unix.MS_NOEXEC},
	{unix.ST_NOATIME, unix.MS_NOATIME},
	{unix.ST_NODIRATIME, unix.MS_NODIRATIME},
	{unix.ST_RELATIME, unix.MS_RELATIME},
}

// DropCapabilities clears the calling thread's bounding, ambient,
// inheritable, permitted, and effective capabilities. Uid 0 in the
// sandbox's namespace would otherwise keep them across exec. Call it on the
// thread that will exec, after Lock.
func DropCapabilities() error {
	for c := 0; c < 64; c++ {
		if err := unix.Prctl(unix.PR_CAPBSET_DROP, uintptr(c), 0, 0, 0); err != nil {
			if errors.Is(err, unix.EINVAL) && c > 0 {
				break // past the last capability this kernel has
			}
			return fmt.Errorf("bounding capability %d: %w", c, err)
		}
	}
	if err := unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0); err != nil {
		return fmt.Errorf("ambient capabilities: %w", err)
	}
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capset(&hdr, &data[0]); err != nil {
		return fmt.Errorf("capabilities: %w", err)
	}
	if err := unix.Capget(&hdr, &data[0]); err != nil {
		return fmt.Errorf("capabilities: %w", err)
	}
	for _, d := range data {
		if d.Effective != 0 || d.Permitted != 0 || d.Inheritable != 0 {
			return errors.New("capabilities remain after the drop")
		}
	}
	return nil
}
