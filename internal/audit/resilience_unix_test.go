//go:build unix

package audit

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLockfileFIFORefusalWithoutHang(t *testing.T) {
	t.Run("BLOCKER-3 Append refuses FIFO lockfile immediately without hanging", func(t *testing.T) {
		root := t.TempDir()
		stateDir := filepath.Join(root, ".pipeline-state")
		if err := os.MkdirAll(stateDir, 0o750); err != nil {
			t.Fatalf("mkdir stateDir: %v", err)
		}
		logPath := filepath.Join(stateDir, "hook-audit.jsonl")
		lockPath := logPath + ".lock"

		if err := syscall.Mkfifo(lockPath, 0o600); err != nil {
			t.Fatalf("Mkfifo(%s): %v", lockPath, err)
		}

		done := make(chan error, 1)
		go func() {
			_, err := Append(logPath, Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/a_test.go",
				Decision:   "deny",
				Reason:     "RBAC deny",
			}, Options{RootDir: root})
			done <- err
		}()

		select {
		case err := <-done:
			if err == nil {
				t.Fatalf("Append() succeeded despite FIFO at %s, want error", lockPath)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("BLOCKER-3 Append() hung attempting to open FIFO lockfile %s", lockPath)
		}
	})

	t.Run("BLOCKER-3 SummarizeFile refuses FIFO lockfile immediately without hanging", func(t *testing.T) {
		root := t.TempDir()
		logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")

		if _, err := Append(logPath, Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/a_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny",
		}, Options{RootDir: root}); err != nil {
			t.Fatalf("Append: %v", err)
		}

		lockPath := logPath + ".lock"
		_ = os.Remove(lockPath)
		if err := syscall.Mkfifo(lockPath, 0o600); err != nil {
			t.Fatalf("Mkfifo(%s): %v", lockPath, err)
		}

		type result struct {
			sum Summary
			err error
		}
		done := make(chan result, 1)
		go func() {
			sum, err := SummarizeFileInRoot(root, logPath)
			done <- result{sum: sum, err: err}
		}()

		select {
		case res := <-done:
			if res.err != nil {
				t.Fatalf("SummarizeFileInRoot unexpected err: %v", res.err)
			}
			if res.sum.ChainValid || strings.TrimSpace(res.sum.ChainError) == "" {
				t.Fatalf("SummarizeFileInRoot on FIFO lockfile = %+v, want ChainValid=false with ChainError", res.sum)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("BLOCKER-3 SummarizeFileInRoot() hung attempting to open FIFO lockfile %s", lockPath)
		}
	})
}
