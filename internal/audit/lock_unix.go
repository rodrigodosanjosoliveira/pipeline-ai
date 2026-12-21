//go:build unix

package audit

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// openNoFollow opens path with O_NOFOLLOW|O_NONBLOCK to prevent TOCTOU symlink
// races and FIFO open hangs, and verifies the opened descriptor refers to a
// regular file.
func openNoFollow(path string, flag int, perm os.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, flag|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, perm)
	if err != nil {
		return nil, err
	}
	info, statErr := f.Stat()
	if statErr != nil {
		_ = f.Close()
		return nil, fmt.Errorf("audit: failed to stat %s: %w", path, statErr)
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("audit: refusing non-regular file %s", path)
	}
	return f, nil
}

// acquireCrossProcessLock opens lockPath safely (O_NOFOLLOW|O_NONBLOCK, regular
// file, 0600) and acquires an exclusive POSIX flock across OS processes. The
// lock file is intentionally retained on release to preserve POSIX inode
// identity across concurrent waiters.
func acquireCrossProcessLock(lockPath string) (func(), error) {
	if err := rejectNonRegularIfExists(lockPath); err != nil {
		return nil, err
	}
	f, err := openNoFollow(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("audit: failed to open lockfile %s: %w", lockPath, err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err == nil {
			break
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		_ = f.Close()
		return nil, fmt.Errorf("audit: failed to acquire lock %s: %w", lockPath, err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// acquireCrossProcessReadLock acquires a shared POSIX flock on lockPath if it
// exists, without ever creating lockPath. If lockPath does not exist, it returns
// a no-op release function. Symlinks, FIFOs, and non-regular files fail closed.
func acquireCrossProcessReadLock(lockPath string) (func(), error) {
	info, statErr := os.Lstat(lockPath)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return func() {}, nil
		}
		return nil, fmt.Errorf("audit: failed to inspect lockfile %s: %w", lockPath, statErr)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("audit: refusing symlink lockfile %s", lockPath)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("audit: refusing non-regular lockfile %s", lockPath)
	}

	f, err := openNoFollow(lockPath, os.O_RDONLY, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return func() {}, nil
		}
		return nil, fmt.Errorf("audit: failed to open lockfile %s: %w", lockPath, err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH)
		if err == nil {
			break
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		_ = f.Close()
		return nil, fmt.Errorf("audit: failed to acquire shared lock %s: %w", lockPath, err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
