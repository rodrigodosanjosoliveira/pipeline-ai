//go:build !unix && !windows

package audit

import (
	"errors"
	"fmt"
	"os"
)

// openNoFollow rejects symlinks and non-regular files before opening and
// verifies the opened file descriptor refers to a regular file.
func openNoFollow(path string, flag int, perm os.FileMode) (*os.File, error) {
	if err := rejectNonRegularIfExists(path); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, flag, perm)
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

// acquireCrossProcessLock rejects non-regular lock paths and returns a no-op
// release closure on platforms without POSIX flock or Windows LockFileEx.
func acquireCrossProcessLock(lockPath string) (func(), error) {
	if err := rejectNonRegularIfExists(lockPath); err != nil {
		return nil, err
	}
	return func() {}, nil
}

// acquireCrossProcessReadLock validates lockPath if it exists without creating
// it, rejecting symlinks and non-regular files.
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
	return func() {}, nil
}
