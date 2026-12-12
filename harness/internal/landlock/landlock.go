// Package landlock confines the calling process, and every process it starts,
// with Linux Landlock. A Landlock domain only narrows: nothing inside can
// widen or leave it, and no_new_privs is set with it, so a confined process
// cannot drop the confinement.
package landlock

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Access rights from linux/landlock.h. resolveUnix (connecting to a pathname
// UNIX socket) is newer than x/sys.
const (
	readAccess  = unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR
	resolveUnix = 1 << 16
	writeAccess = unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_REMOVE_DIR |
		unix.LANDLOCK_ACCESS_FS_REMOVE_FILE | unix.LANDLOCK_ACCESS_FS_MAKE_CHAR |
		unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_REG |
		unix.LANDLOCK_ACCESS_FS_MAKE_SOCK | unix.LANDLOCK_ACCESS_FS_MAKE_FIFO |
		unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK | unix.LANDLOCK_ACCESS_FS_MAKE_SYM |
		unix.LANDLOCK_ACCESS_FS_REFER | unix.LANDLOCK_ACCESS_FS_TRUNCATE |
		unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	deviceAccess = unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_TRUNCATE |
		unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	// fileAccess is what a rule on a file that is not a directory may carry.
	fileAccess = unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_WRITE_FILE |
		unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_TRUNCATE |
		unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	scopes      = unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL
	restrictAll = unix.LANDLOCK_RESTRICT_SELF_TSYNC
)

// Policy is what a confined process may reach. Everything is readable except
// Hidden. Only Writable and Devices are writable. Locked is not Landlock's:
// a locked path inside a writable one would leave its directory unable to
// gain a file, so c3po __confine mounts it read-only before Restrict. Pathname
// UNIX sockets resolve only beneath Sockets. Abstract UNIX sockets and
// signals do not reach outside the domain, and Landlock already refuses
// ptrace of a process outside it.
type Policy struct {
	Writable []string `json:"writable"`
	Locked   []string `json:"locked"`
	Hidden   []string `json:"hidden"`
	Sockets  []string `json:"sockets"`
	Devices  []string `json:"devices"`
}

// ABI is the Landlock ABI version the kernel offers, or 0 when Landlock is
// off or absent.
func ABI() int {
	v, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 {
		return 0
	}
	return int(v)
}

// Gaps names each part of a Policy this kernel cannot enforce. Restrict
// still applies the rest.
func Gaps() []string {
	if ABI() < 1 {
		return []string{"Landlock is not available, so nothing is confined"}
	}
	var gaps []string
	if handled(resolveUnix) == 0 {
		gaps = append(gaps, "this kernel's Landlock cannot refuse a connection to a pathname UNIX socket (tmux, the user bus, D-Bus, Docker, the SSH agent, and Wayland stay reachable)")
	}
	if scoped(scopes) != scopes {
		gaps = append(gaps, "this kernel's Landlock cannot refuse abstract UNIX sockets or signals outside the sandbox")
	}
	return gaps
}

// Restrict confines the calling process to p. Call it from a locked OS
// thread just before exec: the new program and everything it starts stay
// confined. It fails, and confines nothing, when Landlock is absent.
func Restrict(p Policy) error {
	if ABI() < 1 {
		return errors.New("Landlock is not available on this kernel; refusing to start unconfined")
	}
	fs := handled(readAccess | writeAccess | resolveUnix)
	attr := unix.LandlockRulesetAttr{Access_fs: fs, Scoped: scoped(scopes)}
	fd, err := createRuleset(&attr)
	if err != nil {
		return fmt.Errorf("landlock ruleset: %w", err)
	}
	defer unix.Close(fd)
	for path, access := range Rules(p) {
		if err := addRule(fd, path, access&fs); err != nil {
			return fmt.Errorf("landlock rule %s: %w", path, err)
		}
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("no_new_privs: %w", err)
	}
	if err := restrictSelf(fd, restrictAll); err == nil {
		return nil
	}
	if err := restrictSelf(fd, 0); err != nil {
		return fmt.Errorf("landlock restrict: %w", err)
	}
	return nil
}

// handled is the part of want this kernel can handle, one right at a time.
func handled(want uint64) uint64 {
	var got uint64
	for bit := uint64(1); bit <= want; bit <<= 1 {
		if want&bit == 0 {
			continue
		}
		attr := unix.LandlockRulesetAttr{Access_fs: bit}
		if fd, err := createRuleset(&attr); err == nil {
			unix.Close(fd)
			got |= bit
		}
	}
	return got
}

func scoped(want uint64) uint64 {
	var got uint64
	for bit := uint64(1); bit <= want; bit <<= 1 {
		if want&bit == 0 {
			continue
		}
		attr := unix.LandlockRulesetAttr{Scoped: bit}
		if fd, err := createRuleset(&attr); err == nil {
			unix.Close(fd)
			got |= bit
		}
	}
	return got
}

func createRuleset(attr *unix.LandlockRulesetAttr) (int, error) {
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(attr)), unsafe.Sizeof(*attr), 0)
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

// addRule grants access beneath path. A rule on a file that is not a
// directory keeps only the rights a file can carry.
func addRule(ruleset int, path string, access uint64) error {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.EACCES) {
			return nil
		}
		return err
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		access &= fileAccess
	}
	if access == 0 {
		return nil
	}
	attr := unix.LandlockPathBeneathAttr{Allowed_access: access, Parent_fd: int32(fd)}
	_, _, errno := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, uintptr(ruleset), unix.LANDLOCK_RULE_PATH_BENEATH,
		uintptr(unsafe.Pointer(&attr)), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func restrictSelf(ruleset int, flags uintptr) error {
	_, _, errno := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, uintptr(ruleset), flags, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

// exists reports whether path names anything, following symlinks.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
