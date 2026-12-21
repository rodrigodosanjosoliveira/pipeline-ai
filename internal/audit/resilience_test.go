package audit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestAuditCrossProcessHelper is a subprocess entrypoint invoked exclusively by
// TestAuditCrossProcessConcurrency. When run directly by `go test`, it exits
// immediately as a no-op.
func TestAuditCrossProcessHelper(t *testing.T) {
	if os.Getenv("PIPELINE_AUDIT_HELPER") != "1" {
		return
	}

	logPath := os.Getenv("PIPELINE_AUDIT_LOG")
	rootDir := os.Getenv("PIPELINE_AUDIT_ROOT")
	worker := os.Getenv("PIPELINE_AUDIT_WORKER")
	count, err := strconv.Atoi(os.Getenv("PIPELINE_AUDIT_COUNT"))
	if err != nil || count <= 0 {
		t.Fatalf("invalid PIPELINE_AUDIT_COUNT: %v", err)
	}
	maxBytes, err := strconv.ParseInt(os.Getenv("PIPELINE_AUDIT_MAX_BYTES"), 10, 64)
	if err != nil {
		t.Fatalf("invalid PIPELINE_AUDIT_MAX_BYTES: %v", err)
	}
	maxBackups, err := strconv.Atoi(os.Getenv("PIPELINE_AUDIT_MAX_BACKUPS"))
	if err != nil {
		t.Fatalf("invalid PIPELINE_AUDIT_MAX_BACKUPS: %v", err)
	}

	for i := 0; i < count; i++ {
		_, appendErr := Append(logPath, Entry{
			AgentType:  "worker-" + worker,
			Tool:       "write_to_file",
			TargetPath: fmt.Sprintf("internal/pkg/file_%s_%02d.go", worker, i),
			Decision:   "deny",
			Reason:     fmt.Sprintf("cross-process contention %s-%02d", worker, i),
			DeliveryID: "DEL-073",
		}, Options{
			RootDir:    rootDir,
			MaxBytes:   maxBytes,
			MaxBackups: maxBackups,
		})
		if appendErr != nil {
			t.Fatalf("worker %s iteration %d Append failed: %v", worker, i, appendErr)
		}
	}
}

func TestAuditCrossProcessConcurrency(t *testing.T) {
	tests := []struct {
		name       string
		workers    int
		perWorker  int
		maxBytes   int64
		maxBackups int
		wantRotate bool
	}{
		{
			name:       "SEC-01 concurrent OS processes appending without rotation preserve valid SHA-256 chain",
			workers:    6,
			perWorker:  10,
			maxBytes:   0,
			maxBackups: 3,
			wantRotate: false,
		},
		{
			name:       "SEC-01 concurrent OS processes triggering rotation preserve all entries and valid chains",
			workers:    6,
			perWorker:  8,
			maxBytes:   1600,
			maxBackups: 50,
			wantRotate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")

			var wg sync.WaitGroup
			errCh := make(chan error, tt.workers)

			for w := 0; w < tt.workers; w++ {
				wg.Add(1)
				go func(workerID int) {
					defer wg.Done()
					cmd := exec.Command(os.Args[0], "-test.run=^TestAuditCrossProcessHelper$")
					cmd.Env = append(os.Environ(),
						"PIPELINE_AUDIT_HELPER=1",
						"PIPELINE_AUDIT_LOG="+logPath,
						"PIPELINE_AUDIT_ROOT="+root,
						"PIPELINE_AUDIT_WORKER="+strconv.Itoa(workerID),
						"PIPELINE_AUDIT_COUNT="+strconv.Itoa(tt.perWorker),
						"PIPELINE_AUDIT_MAX_BYTES="+strconv.FormatInt(tt.maxBytes, 10),
						"PIPELINE_AUDIT_MAX_BACKUPS="+strconv.Itoa(tt.maxBackups),
					)
					out, err := cmd.CombinedOutput()
					if err != nil {
						errCh <- fmt.Errorf("worker %d failed: %v\noutput:\n%s", workerID, err, string(out))
					}
				}(w)
			}

			wg.Wait()
			close(errCh)

			for err := range errCh {
				t.Errorf("%v", err)
			}
			if t.Failed() {
				return
			}

			// Verify lockfile exists with restrictive 0600 permissions on Unix.
			lockPath := logPath + ".lock"
			lockInfo, err := os.Lstat(lockPath)
			if err != nil {
				t.Fatalf("expected cross-process lockfile %s to exist: %v", lockPath, err)
			}
			if lockInfo.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("lockfile %s must not be a symlink", lockPath)
			}
			if runtime.GOOS != "windows" {
				if perm := lockInfo.Mode().Perm(); perm != 0o600 {
					t.Errorf("lockfile %s permissions = %04o, want 0600", lockPath, perm)
				}
			}

			wantTotal := tt.workers * tt.perWorker
			sum, err := SummarizeFile(logPath)
			if err != nil {
				t.Fatalf("SummarizeFile: %v", err)
			}
			if !sum.ChainValid {
				t.Fatalf("SummarizeFile ChainValid = false, ChainError = %q", sum.ChainError)
			}
			if sum.TotalEntries != wantTotal || sum.DenyTotal != wantTotal {
				t.Errorf("SummarizeFile totals = total:%d deny:%d, want %d/%d", sum.TotalEntries, sum.DenyTotal, wantTotal, wantTotal)
			}
			if tt.wantRotate {
				if sum.RotatedFiles == 0 {
					t.Errorf("expected RotatedFiles > 0 under rotation pressure, got 0")
				}
				if sum.FilesVerified != sum.RotatedFiles+1 {
					t.Errorf("FilesVerified = %d, want %d (active + %d rotated)", sum.FilesVerified, sum.RotatedFiles+1, sum.RotatedFiles)
				}
			} else {
				if sum.RotatedFiles != 0 || sum.FilesVerified != 1 {
					t.Errorf("expected RotatedFiles=0, FilesVerified=1, got %d/%d", sum.RotatedFiles, sum.FilesVerified)
				}
			}
		})
	}
}

func TestLockfileSymlinkRefusal(t *testing.T) {
	tests := []struct {
		name           string
		setupSymlink   func(t *testing.T, root, outsideDir, lockPath string) (targetPath string, sentinel string)
		checkNotCreate bool
	}{
		{
			name: "SEC-01 lockfile symlink to existing file outside root is refused without clobbering",
			setupSymlink: func(t *testing.T, _, outsideDir, lockPath string) (string, string) {
				target := filepath.Join(outsideDir, "outside-secret.txt")
				sentinel := "DO-NOT-CLOBBER\n"
				if err := os.WriteFile(target, []byte(sentinel), 0o644); err != nil {
					t.Fatalf("write target: %v", err)
				}
				if err := os.Symlink(target, lockPath); err != nil {
					t.Fatalf("symlink lockPath: %v", err)
				}
				return target, sentinel
			},
		},
		{
			name: "SEC-01 dangling lockfile symlink pointing outside root is refused without creating target",
			setupSymlink: func(t *testing.T, _, outsideDir, lockPath string) (string, string) {
				target := filepath.Join(outsideDir, "should-not-exist.lock")
				if err := os.Symlink(target, lockPath); err != nil {
					t.Fatalf("symlink lockPath: %v", err)
				}
				return target, ""
			},
			checkNotCreate: true,
		},
		{
			name: "SEC-01 lockfile symlink pointing to regular file inside root is refused",
			setupSymlink: func(t *testing.T, root, _, lockPath string) (string, string) {
				target := filepath.Join(root, "README.md")
				sentinel := "# untouched\n"
				if err := os.WriteFile(target, []byte(sentinel), 0o644); err != nil {
					t.Fatalf("write README.md: %v", err)
				}
				if err := os.Symlink(target, lockPath); err != nil {
					t.Fatalf("symlink lockPath: %v", err)
				}
				return target, sentinel
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			outsideDir := t.TempDir()
			stateDir := filepath.Join(root, ".pipeline-state")
			if err := os.MkdirAll(stateDir, 0o750); err != nil {
				t.Fatalf("mkdir stateDir: %v", err)
			}
			logPath := filepath.Join(stateDir, "hook-audit.jsonl")
			lockPath := logPath + ".lock"

			targetPath, sentinel := tt.setupSymlink(t, root, outsideDir, lockPath)

			_, err := Append(logPath, Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/a_test.go",
				Decision:   "deny",
				Reason:     "RBAC deny",
			}, Options{RootDir: root})
			if err == nil {
				t.Fatalf("Append() succeeded despite symlink at %s; want fail-closed error", lockPath)
			}

			if tt.checkNotCreate {
				if _, statErr := os.Lstat(targetPath); !os.IsNotExist(statErr) {
					t.Errorf("dangling symlink target %s was created (statErr=%v)", targetPath, statErr)
				}
			} else {
				got, readErr := os.ReadFile(targetPath)
				if readErr != nil {
					t.Fatalf("ReadFile target %s: %v", targetPath, readErr)
				}
				if string(got) != sentinel {
					t.Errorf("symlink target %s was modified: got %q, want %q", targetPath, string(got), sentinel)
				}
			}

			if _, statErr := os.Lstat(logPath); !os.IsNotExist(statErr) {
				t.Errorf("audit log %s should not have been created after lockfile symlink refusal", logPath)
			}
		})
	}
}

func TestOpenNoFollowSymlinkAndNonRegularRefusal(t *testing.T) {
	t.Run("SEC-02 symlink to existing file refused on Append, ReadEntries, and SummarizeFile", func(t *testing.T) {
		root := t.TempDir()
		outsideFile := filepath.Join(t.TempDir(), "victim.txt")
		if err := os.WriteFile(outsideFile, []byte("original\n"), 0o644); err != nil {
			t.Fatalf("write victim: %v", err)
		}
		stateDir := filepath.Join(root, ".pipeline-state")
		if err := os.MkdirAll(stateDir, 0o750); err != nil {
			t.Fatalf("mkdir stateDir: %v", err)
		}
		logPath := filepath.Join(stateDir, "hook-audit.jsonl")
		if err := os.Symlink(outsideFile, logPath); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		if _, err := Append(logPath, Entry{Decision: "deny", Reason: "test"}, Options{RootDir: root}); err == nil {
			t.Errorf("Append() succeeded on symlink logPath, want error")
		}
		if _, err := ReadEntries(logPath); err == nil {
			t.Errorf("ReadEntries() succeeded on symlink logPath, want error")
		}
		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile unexpected err: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile on symlink = %+v, want ChainValid=false with ChainError", sum)
		}

		raw, _ := os.ReadFile(outsideFile)
		if string(raw) != "original\n" {
			t.Errorf("victim file was clobbered: got %q", string(raw))
		}
	})

	t.Run("SEC-02 directory at log path refused on Append, ReadEntries, and SummarizeFile", func(t *testing.T) {
		root := t.TempDir()
		logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
		if err := os.MkdirAll(logPath, 0o750); err != nil {
			t.Fatalf("mkdir logPath as dir: %v", err)
		}

		if _, err := Append(logPath, Entry{Decision: "deny", Reason: "test"}, Options{RootDir: root}); err == nil {
			t.Errorf("Append() succeeded when logPath is a directory, want error")
		}
		if _, err := ReadEntries(logPath); err == nil {
			t.Errorf("ReadEntries() succeeded when logPath is a directory, want error")
		}
		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile unexpected err: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile on directory = %+v, want ChainValid=false with ChainError", sum)
		}
	})
}

// writeRotatedAuditSet creates an active audit log plus rotated .1 and .2
// backups (3 files total) using deterministic timestamps and returns the
// logPath and total appended entry count.
func writeRotatedAuditSet(t *testing.T, root string) (string, int) {
	t.Helper()
	logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")

	baseTime := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	step := 0
	nowFn := func() time.Time {
		step++
		return baseTime.Add(time.Duration(step) * time.Second)
	}

	// Each entry is ~270-320 bytes; MaxBytes=350 forces rotation after every single
	// entry so 3 appends produce active + .1 + .2 (all with valid SHA-256 chains).
	entries := []Entry{
		{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/shared/service_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny rotated-oldest",
			DeliveryID: "DEL-073",
		},
		{
			AgentType:  "test-writer",
			Tool:       "write_to_file",
			TargetPath: "internal/core/engine.go",
			Decision:   "deny",
			Reason:     "RBAC allowlist rotated-mid",
			DeliveryID: "DEL-073",
		},
		{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/shared/service_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny active",
			DeliveryID: "DEL-073",
		},
	}

	opts := Options{
		RootDir:    root,
		MaxBytes:   350,
		MaxBackups: 3,
		Now:        nowFn,
	}
	for i, e := range entries {
		if _, err := Append(logPath, e, opts); err != nil {
			t.Fatalf("Append[%d]: %v", i, err)
		}
	}

	// Sanity check that rotation actually produced active, .1, and .2.
	for _, p := range []string{logPath, logPath + ".1", logPath + ".2"} {
		if _, err := os.Lstat(p); err != nil {
			t.Fatalf("expected rotated audit file %s to exist: %v", p, err)
		}
	}
	return logPath, len(entries)
}

func TestSummarizeFileRotatedBackupsAggregation(t *testing.T) {
	root := t.TempDir()
	logPath, totalAppended := writeRotatedAuditSet(t, root)

	// Ensure a .lock file alongside active + backups is ignored by SummarizeFile.
	lockPath := logPath + ".lock"
	if err := os.WriteFile(lockPath, []byte(""), 0o600); err != nil {
		t.Fatalf("write lockfile: %v", err)
	}

	sum, err := SummarizeFile(logPath)
	if err != nil {
		t.Fatalf("SummarizeFile: %v", err)
	}
	if !sum.ChainValid {
		t.Fatalf("ChainValid = false (ChainError=%q), want true", sum.ChainError)
	}
	if sum.FilesVerified != 3 {
		t.Errorf("FilesVerified = %d, want 3", sum.FilesVerified)
	}
	if sum.RotatedFiles != 2 {
		t.Errorf("RotatedFiles = %d, want 2", sum.RotatedFiles)
	}
	if sum.TotalEntries != totalAppended || sum.DenyTotal != totalAppended {
		t.Errorf("Totals = total:%d deny:%d, want %d/%d", sum.TotalEntries, sum.DenyTotal, totalAppended, totalAppended)
	}
	if sum.ByAgent["dev-implementation"] != 2 || sum.ByAgent["test-writer"] != 1 {
		t.Errorf("ByAgent = %v, want dev-implementation:2, test-writer:1", sum.ByAgent)
	}
	if sum.ByPath["internal/shared/service_test.go"] != 2 || sum.ByPath["internal/core/engine.go"] != 1 {
		t.Errorf("ByPath = %v, want aggregated paths across active + rotated backups", sum.ByPath)
	}

	// FalsePositiveCandidates must aggregate across active and rotated .2 backup!
	if len(sum.FalsePositiveCandidates) != 1 {
		t.Fatalf("len(FalsePositiveCandidates) = %d (%+v), want 1 cross-file candidate", len(sum.FalsePositiveCandidates), sum.FalsePositiveCandidates)
	}
	fp := sum.FalsePositiveCandidates[0]
	if fp.AgentType != "dev-implementation" || fp.TargetPath != "internal/shared/service_test.go" || fp.Count != 2 {
		t.Errorf("FalsePositiveCandidates[0] = %+v, want {dev-implementation internal/shared/service_test.go 2}", fp)
	}
}

func TestSummarizeFileRotatedBackupTampering(t *testing.T) {
	t.Run("SEC-03 tampering rotated backup .1 fails verification while active is intact", func(t *testing.T) {
		root := t.TempDir()
		logPath, _ := writeRotatedAuditSet(t, root)

		b1 := logPath + ".1"
		raw, err := os.ReadFile(b1)
		if err != nil {
			t.Fatalf("ReadFile .1: %v", err)
		}
		tampered := strings.Replace(string(raw), "RBAC allowlist rotated-mid", "FORGED", 1)
		if err := os.WriteFile(b1, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile tampered .1: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid {
			t.Fatalf("ChainValid = true despite tampered .1 backup, want false")
		}
		if !strings.Contains(sum.ChainError, "hook-audit.jsonl.1") {
			t.Errorf("ChainError = %q, want it to identify offending backup hook-audit.jsonl.1", sum.ChainError)
		}
	})

	t.Run("SEC-03 tampering rotated backup .2 fails verification while active and .1 are intact", func(t *testing.T) {
		root := t.TempDir()
		logPath, _ := writeRotatedAuditSet(t, root)

		b2 := logPath + ".2"
		raw, err := os.ReadFile(b2)
		if err != nil {
			t.Fatalf("ReadFile .2: %v", err)
		}
		tampered := strings.Replace(string(raw), "RBAC deny rotated-oldest", "FORGED-OLDEST", 1)
		if err := os.WriteFile(b2, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile tampered .2: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid {
			t.Fatalf("ChainValid = true despite tampered .2 backup, want false")
		}
		if !strings.Contains(sum.ChainError, "hook-audit.jsonl.2") {
			t.Errorf("ChainError = %q, want it to identify offending backup hook-audit.jsonl.2", sum.ChainError)
		}
	})

	t.Run("SEC-03 replacing rotated backup .1 with symlink fails verification", func(t *testing.T) {
		root := t.TempDir()
		logPath, _ := writeRotatedAuditSet(t, root)

		b1 := logPath + ".1"
		b2 := logPath + ".2"
		if err := os.Remove(b1); err != nil {
			t.Fatalf("Remove .1: %v", err)
		}
		if err := os.Symlink(b2, b1); err != nil {
			t.Fatalf("Symlink .1 -> .2: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid {
			t.Fatalf("ChainValid = true despite symlinked .1 backup, want false")
		}
		if !strings.Contains(sum.ChainError, "hook-audit.jsonl.1") {
			t.Errorf("ChainError = %q, want it to identify offending symlink backup hook-audit.jsonl.1", sum.ChainError)
		}
	})

	t.Run("SEC-03 deleting active file while rotated backup .1 exists fails verification", func(t *testing.T) {
		root := t.TempDir()
		logPath, _ := writeRotatedAuditSet(t, root)

		if err := os.Remove(logPath); err != nil {
			t.Fatalf("Remove active log: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid {
			t.Fatalf("ChainValid = true despite missing active log with rotated backups present, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("ChainError is empty when active log is deleted while backups exist")
		}
	})
}

func TestSummarizeFileBoundedScanLimit(t *testing.T) {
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

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	// Plant 101 numeric backup files to exceed maxScannedBackups (100).
	for i := 1; i <= 101; i++ {
		bp := fmt.Sprintf("%s.%d", logPath, i)
		if err := os.WriteFile(bp, raw, 0o600); err != nil {
			t.Fatalf("WriteFile backup %d: %v", i, err)
		}
	}

	sum, err := SummarizeFile(logPath)
	if err != nil {
		t.Fatalf("SummarizeFile: %v", err)
	}
	if sum.ChainValid {
		t.Fatalf("SEC-03 ChainValid = true despite 101 numeric backups exceeding maxScannedBackups, want false")
	}
	if strings.TrimSpace(sum.ChainError) == "" {
		t.Errorf("ChainError is empty when backup count exceeds scan limit")
	}
}

func TestSummarizeFileMissingLogNoSideEffects(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, ".pipeline-state")
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatalf("mkdir stateDir: %v", err)
	}
	logPath := filepath.Join(stateDir, "hook-audit.jsonl")

	sum, err := SummarizeFile(logPath)
	if err != nil {
		t.Fatalf("SummarizeFile: %v", err)
	}
	if !sum.ChainValid || sum.TotalEntries != 0 || sum.FilesVerified != 0 || sum.RotatedFiles != 0 {
		t.Errorf("unexpected summary for missing log: %+v", sum)
	}

	if _, err := os.Lstat(logPath); !os.IsNotExist(err) {
		t.Errorf("SummarizeFile must not create active log file on missing log")
	}
	if _, err := os.Lstat(logPath + ".lock"); !os.IsNotExist(err) {
		t.Errorf("SummarizeFile must NEVER create .lock file on read/summarize")
	}
}

func TestParentAndIntermediateDirSymlinkRefusal(t *testing.T) {
	t.Run("BLOCKER-1 parent directory symlink to empty external directory fails closed", func(t *testing.T) {
		root := t.TempDir()
		outsideEmpty := t.TempDir()

		stateLink := filepath.Join(root, ".pipeline-state")
		if err := os.Symlink(outsideEmpty, stateLink); err != nil {
			t.Fatalf("symlink .pipeline-state -> outsideEmpty: %v", err)
		}
		logPath := filepath.Join(stateLink, "hook-audit.jsonl")

		if _, err := ReadEntries(logPath); err == nil {
			t.Errorf("ReadEntries(%q) = nil error, want error refusing symlinked parent directory", logPath)
		}
		if !HasAuditFiles(logPath) {
			t.Errorf("HasAuditFiles(%q) = false, want true so symlinked parent is never silently suppressed", logPath)
		}
		if !HasAuditFilesInRoot(root, logPath) {
			t.Errorf("HasAuditFilesInRoot(%q, %q) = false, want true", root, logPath)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile unexpected err: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile on symlinked parent = %+v, want ChainValid=false with ChainError", sum)
		}

		sumRoot, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot unexpected err: %v", err)
		}
		if sumRoot.ChainValid || strings.TrimSpace(sumRoot.ChainError) == "" {
			t.Errorf("SummarizeFileInRoot on symlinked parent = %+v, want ChainValid=false with ChainError", sumRoot)
		}
	})

	t.Run("BLOCKER-1 parent directory symlink to forged valid audit log directory fails closed", func(t *testing.T) {
		root := t.TempDir()
		forgedDir := t.TempDir()
		forgedLog := filepath.Join(forgedDir, "hook-audit.jsonl")

		// Write a cryptographically valid audit log inside the external forged directory.
		if _, err := Append(forgedLog, Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/safe.go",
			Decision:   "allow",
			Reason:     "forged valid entry",
		}, Options{}); err != nil {
			t.Fatalf("Append forged log: %v", err)
		}

		stateLink := filepath.Join(root, ".pipeline-state")
		if err := os.Symlink(forgedDir, stateLink); err != nil {
			t.Fatalf("symlink .pipeline-state -> forgedDir: %v", err)
		}
		logPath := filepath.Join(stateLink, "hook-audit.jsonl")

		if _, err := ReadEntries(logPath); err == nil {
			t.Errorf("ReadEntries(%q) succeeded via symlinked parent to forged dir, want error", logPath)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile unexpected err: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile trusted forged log via symlinked parent: %+v, want ChainValid=false", sum)
		}

		sumRoot, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot unexpected err: %v", err)
		}
		if sumRoot.ChainValid || strings.TrimSpace(sumRoot.ChainError) == "" {
			t.Errorf("SummarizeFileInRoot trusted forged log via symlinked parent: %+v, want ChainValid=false", sumRoot)
		}
	})

	t.Run("BLOCKER-1 intermediate ancestor directory symlink for nested custom path fails closed", func(t *testing.T) {
		root := t.TempDir()
		outsideDir := t.TempDir()
		outsideAuditSub := filepath.Join(outsideDir, "audit")
		if err := os.MkdirAll(outsideAuditSub, 0o750); err != nil {
			t.Fatalf("mkdir outside/audit: %v", err)
		}

		// logs -> outsideDir, where outsideDir/audit is a real directory (not itself a symlink).
		logsLink := filepath.Join(root, "logs")
		if err := os.Symlink(outsideDir, logsLink); err != nil {
			t.Fatalf("symlink logs -> outsideDir: %v", err)
		}
		logPath := filepath.Join(logsLink, "audit", "hook-audit.jsonl")

		if !HasAuditFilesInRoot(root, logPath) {
			t.Errorf("HasAuditFilesInRoot(%q, %q) = false, want true for intermediate symlink", root, logPath)
		}
		sum, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot unexpected err: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFileInRoot on intermediate symlink = %+v, want ChainValid=false with ChainError", sum)
		}
	})

	t.Run("BLOCKER-1 clean missing parent directory returns false and empty valid summary with zero side effects", func(t *testing.T) {
		root := t.TempDir()
		stateDir := filepath.Join(root, ".pipeline-state")
		logPath := filepath.Join(stateDir, "hook-audit.jsonl")

		if HasAuditFilesInRoot(root, logPath) {
			t.Errorf("HasAuditFilesInRoot on clean missing parent = true, want false")
		}
		sum, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot unexpected err: %v", err)
		}
		if !sum.ChainValid || sum.TotalEntries != 0 || sum.FilesVerified != 0 || sum.RotatedFiles != 0 || sum.ChainError != "" {
			t.Errorf("unexpected summary for clean missing parent: %+v", sum)
		}
		if _, statErr := os.Lstat(stateDir); !os.IsNotExist(statErr) {
			t.Errorf("SummarizeFileInRoot must not create missing parent dir %s", stateDir)
		}
	})
}

func TestCaseVariantRotatedBackups(t *testing.T) {
	t.Run("BLOCKER-2 tampered uppercase HOOK-AUDIT.JSONL.1 alongside valid active log fails closed", func(t *testing.T) {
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

		upperBackup := filepath.Join(root, ".pipeline-state", "HOOK-AUDIT.JSONL.1")
		if err := os.WriteFile(upperBackup, []byte(`{"tampered":true}`+"\n"), 0o600); err != nil {
			t.Fatalf("write HOOK-AUDIT.JSONL.1: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile missed tampered case-variant backup HOOK-AUDIT.JSONL.1: %+v", sum)
		}

		sumRoot, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot: %v", err)
		}
		if sumRoot.ChainValid || strings.TrimSpace(sumRoot.ChainError) == "" {
			t.Errorf("SummarizeFileInRoot missed tampered case-variant backup HOOK-AUDIT.JSONL.1: %+v", sumRoot)
		}
	})

	t.Run("BLOCKER-2 orphaned uppercase HOOK-AUDIT.JSONL.1 with deleted active log fails closed", func(t *testing.T) {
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
		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if err := os.Remove(logPath); err != nil {
			t.Fatalf("Remove active: %v", err)
		}

		upperBackup := filepath.Join(root, ".pipeline-state", "HOOK-AUDIT.JSONL.1")
		if err := os.WriteFile(upperBackup, raw, 0o600); err != nil {
			t.Fatalf("write HOOK-AUDIT.JSONL.1: %v", err)
		}

		if !HasAuditFiles(logPath) {
			t.Errorf("HasAuditFiles = false for orphaned HOOK-AUDIT.JSONL.1, want true")
		}
		if !HasAuditFilesInRoot(root, logPath) {
			t.Errorf("HasAuditFilesInRoot = false for orphaned HOOK-AUDIT.JSONL.1, want true")
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile allowed orphaned case-variant HOOK-AUDIT.JSONL.1: %+v", sum)
		}

		sumRoot, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot: %v", err)
		}
		if sumRoot.ChainValid || strings.TrimSpace(sumRoot.ChainError) == "" {
			t.Errorf("SummarizeFileInRoot allowed orphaned case-variant HOOK-AUDIT.JSONL.1: %+v", sumRoot)
		}
	})

	t.Run("BLOCKER-2 symlinked uppercase HOOK-AUDIT.JSONL.1 fails closed", func(t *testing.T) {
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

		outsideFile := filepath.Join(t.TempDir(), "outside.jsonl")
		if err := os.WriteFile(outsideFile, []byte(""), 0o600); err != nil {
			t.Fatalf("write outside: %v", err)
		}
		upperLink := filepath.Join(root, ".pipeline-state", "HOOK-AUDIT.JSONL.1")
		if err := os.Symlink(outsideFile, upperLink); err != nil {
			t.Fatalf("symlink HOOK-AUDIT.JSONL.1: %v", err)
		}

		sum, err := SummarizeFile(logPath)
		if err != nil {
			t.Fatalf("SummarizeFile: %v", err)
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SummarizeFile missed symlinked HOOK-AUDIT.JSONL.1: %+v", sum)
		}

		sumRoot, err := SummarizeFileInRoot(root, logPath)
		if err != nil {
			t.Fatalf("SummarizeFileInRoot: %v", err)
		}
		if sumRoot.ChainValid || strings.TrimSpace(sumRoot.ChainError) == "" {
			t.Errorf("SummarizeFileInRoot missed symlinked HOOK-AUDIT.JSONL.1: %+v", sumRoot)
		}
	})
}

func TestConcurrentSummarizeAndRotatingAppend(t *testing.T) {
	root := t.TempDir()
	logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")

	// Seed an initial valid entry so readers immediately inspect active + rotating files.
	if _, err := Append(logPath, Entry{
		AgentType:  "dev-implementation",
		Tool:       "Edit",
		TargetPath: "internal/seed_test.go",
		Decision:   "deny",
		Reason:     "seed entry",
	}, Options{RootDir: root, MaxBytes: 512, MaxBackups: 3}); err != nil {
		t.Fatalf("seed Append: %v", err)
	}

	const (
		numWriters  = 3
		appendsEach = 25
		numReaders  = 3
	)

	doneWriters := make(chan struct{})
	var writerWG sync.WaitGroup
	var readerWG sync.WaitGroup
	errCh := make(chan error, 64)

	recordErr := func(err error) {
		select {
		case errCh <- err:
		default:
		}
	}

	// Start concurrent readers continuously verifying snapshots during rotation.
	for r := 0; r < numReaders; r++ {
		readerWG.Add(1)
		go func(readerID int) {
			defer readerWG.Done()
			iter := 0
			for {
				select {
				case <-doneWriters:
					return
				default:
				}
				iter++
				var (
					sum Summary
					err error
				)
				if iter%2 == 0 {
					sum, err = SummarizeFile(logPath)
				} else {
					sum, err = SummarizeFileInRoot(root, logPath)
				}
				if err != nil {
					recordErr(fmt.Errorf("reader %d iter %d error: %w", readerID, iter, err))
					return
				}
				if !sum.ChainValid || sum.ChainError != "" {
					recordErr(fmt.Errorf("BLOCKER-3 reader %d iter %d observed transient invalid snapshot: ChainValid=%v ChainError=%q",
						readerID, iter, sum.ChainValid, sum.ChainError))
					return
				}
			}
		}(r)
	}

	// Start concurrent writers triggering heavy rotation.
	for w := 0; w < numWriters; w++ {
		writerWG.Add(1)
		go func(writerID int) {
			defer writerWG.Done()
			for i := 0; i < appendsEach; i++ {
				if _, err := Append(logPath, Entry{
					AgentType:  fmt.Sprintf("writer-%d", writerID),
					Tool:       "write_to_file",
					TargetPath: fmt.Sprintf("internal/pkg/file_%d_%02d_test.go", writerID, i),
					Decision:   "deny",
					Reason:     fmt.Sprintf("concurrent rotation stress %d-%02d", writerID, i),
					DeliveryID: "DEL-073",
				}, Options{
					RootDir:    root,
					MaxBytes:   512,
					MaxBackups: 3,
				}); err != nil {
					recordErr(fmt.Errorf("writer %d iter %d Append error: %w", writerID, i, err))
					return
				}
			}
		}(w)
	}

	writerWG.Wait()
	close(doneWriters)
	readerWG.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("%v", err)
	}

	finalSum, err := SummarizeFileInRoot(root, logPath)
	if err != nil {
		t.Fatalf("final SummarizeFileInRoot: %v", err)
	}
	if !finalSum.ChainValid || finalSum.ChainError != "" {
		t.Errorf("final summary invalid: %+v", finalSum)
	}
	if finalSum.TotalEntries == 0 || finalSum.FilesVerified < 2 {
		t.Errorf("expected rotated entries verified in final summary, got %+v", finalSum)
	}
}

func TestSummarizeFileLockfileSymlinkRefusal(t *testing.T) {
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

	outsideTarget := filepath.Join(t.TempDir(), "outside-lock-target.txt")
	sentinel := "LOCK-SENTINEL\n"
	if err := os.WriteFile(outsideTarget, []byte(sentinel), 0o644); err != nil {
		t.Fatalf("write outsideTarget: %v", err)
	}

	lockPath := logPath + ".lock"
	_ = os.Remove(lockPath)
	if err := os.Symlink(outsideTarget, lockPath); err != nil {
		t.Fatalf("symlink .lock -> outside: %v", err)
	}

	sum, err := SummarizeFile(logPath)
	if err != nil {
		t.Fatalf("SummarizeFile: %v", err)
	}
	if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
		t.Errorf("BLOCKER-3 SummarizeFile followed/ignored symlinked .lock: %+v, want ChainValid=false", sum)
	}

	sumRoot, err := SummarizeFileInRoot(root, logPath)
	if err != nil {
		t.Fatalf("SummarizeFileInRoot: %v", err)
	}
	if sumRoot.ChainValid || strings.TrimSpace(sumRoot.ChainError) == "" {
		t.Errorf("BLOCKER-3 SummarizeFileInRoot followed/ignored symlinked .lock: %+v, want ChainValid=false", sumRoot)
	}

	got, readErr := os.ReadFile(outsideTarget)
	if readErr != nil {
		t.Fatalf("ReadFile outsideTarget: %v", readErr)
	}
	if string(got) != sentinel {
		t.Errorf("outsideTarget modified via symlinked .lock: got %q, want %q", string(got), sentinel)
	}
}
