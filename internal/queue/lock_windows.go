//go:build windows

package queue

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	modKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = modKernel32.NewProc("LockFileEx")
	procUnlockFileEx = modKernel32.NewProc("UnlockFileEx")
)

const lockfileExclusiveLock = 0x00000002

// openNoFollow rejects symlinks and non-regular files via os.Lstat before
// calling stdlib os.OpenFile (which does not expose an atomic O_NOFOLLOW flag
// on Windows without CGO or external dependencies), and verifies the opened
// file handle refers to a regular file via f.Stat().Mode().IsRegular().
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
		return nil, fmt.Errorf("queue: failed to stat %s: %w", path, statErr)
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("queue: refusing non-regular file %s", path)
	}
	return f, nil
}

// acquireCrossProcessLock opens lockPath safely and acquires an exclusive
// Windows file lock via kernel32 LockFileEx without CGO or external dependencies.
// The lock file is intentionally retained on release.
func acquireCrossProcessLock(lockPath string) (func(), error) {
	if err := procLockFileEx.Find(); err != nil {
		return nil, fmt.Errorf("queue: kernel32 LockFileEx unavailable: %w", err)
	}
	if err := procUnlockFileEx.Find(); err != nil {
		return nil, fmt.Errorf("queue: kernel32 UnlockFileEx unavailable: %w", err)
	}
	f, err := openNoFollow(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("queue: failed to open lockfile %s: %w", lockPath, err)
	}
	var ol syscall.Overlapped
	r1, _, callErr := procLockFileEx.Call(
		f.Fd(),
		uintptr(lockfileExclusiveLock),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ol)),
	)
	if r1 == 0 {
		_ = f.Close()
		return nil, fmt.Errorf("queue: failed to acquire lock %s: %w", lockPath, callErr)
	}
	return func() {
		var unlockOL syscall.Overlapped
		_, _, _ = procUnlockFileEx.Call(
			f.Fd(),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&unlockOL)),
		)
		_ = f.Close()
	}, nil
}

// acquireCrossProcessReadLock acquires a shared Windows file lock on lockPath
// if it exists, without creating lockPath. If lockPath does not exist, it
// returns a no-op release function. Symlinks and non-regular files fail closed.
func acquireCrossProcessReadLock(lockPath string) (func(), error) {
	info, statErr := os.Lstat(lockPath)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return func() {}, nil
		}
		return nil, fmt.Errorf("queue: failed to inspect lockfile %s: %w", lockPath, statErr)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("queue: refusing symlink lockfile %s", lockPath)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("queue: refusing non-regular lockfile %s", lockPath)
	}
	if err := procLockFileEx.Find(); err != nil {
		return nil, fmt.Errorf("queue: kernel32 LockFileEx unavailable: %w", err)
	}
	if err := procUnlockFileEx.Find(); err != nil {
		return nil, fmt.Errorf("queue: kernel32 UnlockFileEx unavailable: %w", err)
	}

	f, err := openNoFollow(lockPath, os.O_RDONLY, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return func() {}, nil
		}
		return nil, fmt.Errorf("queue: failed to open lockfile %s: %w", lockPath, err)
	}
	var ol syscall.Overlapped
	r1, _, callErr := procLockFileEx.Call(
		f.Fd(),
		0,
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ol)),
	)
	if r1 == 0 {
		_ = f.Close()
		return nil, fmt.Errorf("queue: failed to acquire shared lock %s: %w", lockPath, callErr)
	}
	return func() {
		var unlockOL syscall.Overlapped
		_, _, _ = procUnlockFileEx.Call(
			f.Fd(),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&unlockOL)),
		)
		_ = f.Close()
	}, nil
}
