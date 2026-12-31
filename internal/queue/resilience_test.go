package queue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	testMaxQueueFileBytes = 10 * 1024 * 1024
	validSeedQueueJSON    = `{"version":1,"tasks":[{"id":"T-1","title":"Seed task","kind":"implement","status":"pending","attempts":0,"max_attempts":3,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}]}` + "\n"
)

type queueOp struct {
	name string
	run  func() error
}

func allQueueOps(rootDir, existingID string) []queueOp {
	return []queueOp{
		{
			name: "Add",
			run: func() error {
				_, err := Add(rootDir, "T-NEW", "New task", KindImplement, 3)
				return err
			},
		},
		{
			name: "Next(claim=false)",
			run: func() error {
				_, err := Next(rootDir, false)
				return err
			},
		},
		{
			name: "Next(claim=true)",
			run: func() error {
				_, err := Next(rootDir, true)
				return err
			},
		},
		{
			name: "MarkDone",
			run: func() error {
				_, err := MarkDone(rootDir, existingID)
				return err
			},
		},
		{
			name: "MarkFailed",
			run: func() error {
				_, err := MarkFailed(rootDir, existingID, "failure reason")
				return err
			},
		},
		{
			name: "List",
			run: func() error {
				_, _, err := List(rootDir)
				return err
			},
		},
	}
}

func mustSymlink(t *testing.T, target, linkPath string) {
	t.Helper()
	if err := os.Symlink(target, linkPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks require elevated privileges on Windows: %v", err)
		}
		t.Fatalf("os.Symlink(%q, %q): %v", target, linkPath, err)
	}
}

func assertLockfilePermissions(t *testing.T, rootDir string) {
	t.Helper()
	lockPath := filepath.Join(rootDir, ".pipeline-state", "queue.json.lock")
	info, err := os.Lstat(lockPath)
	if err != nil {
		t.Fatalf("expected cross-process lockfile %s to exist: %v", lockPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("lockfile %s must not be a symlink", lockPath)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("lockfile %s must be a regular file, got mode %v", lockPath, info.Mode())
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("lockfile %s permissions = %04o, want 0600", lockPath, perm)
		}
	}
}

func assertNotExists(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("expected %s not to exist, got info=%v err=%v", path, info, err)
	}
}

// TestQueueCrossProcessHelper is a subprocess entrypoint invoked exclusively by
// TestQueueCrossProcessConcurrency. When run directly by `go test`, it exits
// immediately as a no-op.
func TestQueueCrossProcessHelper(t *testing.T) {
	if os.Getenv("PIPELINE_QUEUE_HELPER") != "1" {
		return
	}

	rootDir := os.Getenv("PIPELINE_QUEUE_ROOT")
	mode := os.Getenv("PIPELINE_QUEUE_MODE")
	workerID, err := strconv.Atoi(os.Getenv("PIPELINE_QUEUE_WORKER"))
	if err != nil {
		t.Fatalf("invalid PIPELINE_QUEUE_WORKER: %v", err)
	}
	count, err := strconv.Atoi(os.Getenv("PIPELINE_QUEUE_COUNT"))
	if err != nil {
		t.Fatalf("invalid PIPELINE_QUEUE_COUNT: %v", err)
	}
	resultFile := os.Getenv("PIPELINE_QUEUE_RESULT_FILE")

	kinds := []string{KindResolvePR, KindFinalize, KindImplement}
	var claimedIDs []string

	completeClaimed := func(task *Task) {
		claimedIDs = append(claimedIDs, task.ID)
		if strings.HasSuffix(task.ID, "-FAIL") {
			updated, failErr := MarkFailed(rootDir, task.ID, fmt.Sprintf("worker %d simulated failure", workerID))
			if failErr != nil {
				t.Fatalf("worker %d MarkFailed(%q) failed: %v", workerID, task.ID, failErr)
			}
			if updated.Status != StatusBlocked {
				t.Fatalf("worker %d MarkFailed(%q).Status = %q, want %q", workerID, task.ID, updated.Status, StatusBlocked)
			}
			return
		}
		updated, doneErr := MarkDone(rootDir, task.ID)
		if doneErr != nil {
			t.Fatalf("worker %d MarkDone(%q) failed: %v", workerID, task.ID, doneErr)
		}
		if updated.Status != StatusDone {
			t.Fatalf("worker %d MarkDone(%q).Status = %q, want %q", workerID, task.ID, updated.Status, StatusDone)
		}
	}

	switch mode {
	case "mixed":
		for i := 0; i < count; i++ {
			suffix := ""
			if i%4 == 3 {
				suffix = "-FAIL"
			}
			taskID := fmt.Sprintf("W%d-T%02d%s", workerID, i, suffix)
			kind := kinds[(workerID+i)%len(kinds)]

			if _, addErr := Add(rootDir, taskID, fmt.Sprintf("Cross-process task %s", taskID), kind, 1); addErr != nil {
				t.Fatalf("worker %d iter %d Add(%q) failed: %v", workerID, i, taskID, addErr)
			}

			if _, _, listErr := List(rootDir); listErr != nil {
				t.Fatalf("worker %d iter %d List() failed: %v", workerID, i, listErr)
			}

			if _, peekErr := Next(rootDir, false); peekErr != nil {
				t.Fatalf("worker %d iter %d Next(false) failed: %v", workerID, i, peekErr)
			}

			claimed, claimErr := Next(rootDir, true)
			if claimErr != nil {
				t.Fatalf("worker %d iter %d Next(true) failed: %v", workerID, i, claimErr)
			}
			if claimed != nil {
				completeClaimed(claimed)
			}
		}
	case "claim_race":
		for {
			if _, _, listErr := List(rootDir); listErr != nil {
				t.Fatalf("worker %d List() failed: %v", workerID, listErr)
			}

			claimed, claimErr := Next(rootDir, true)
			if claimErr != nil {
				t.Fatalf("worker %d Next(true) failed: %v", workerID, claimErr)
			}
			if claimed == nil {
				break
			}
			completeClaimed(claimed)
		}
	default:
		t.Fatalf("unknown PIPELINE_QUEUE_MODE: %q", mode)
	}

	if resultFile != "" {
		payload := strings.Join(claimedIDs, "\n")
		if len(claimedIDs) > 0 {
			payload += "\n"
		}
		if writeErr := os.WriteFile(resultFile, []byte(payload), 0o600); writeErr != nil {
			t.Fatalf("worker %d write result file %s: %v", workerID, resultFile, writeErr)
		}
	}
}

func TestQueueCrossProcessConcurrency(t *testing.T) {
	tests := []struct {
		name      string
		mode      string
		workers   int
		perWorker int
		seedCount int
	}{
		{
			name:      "SEC-01 concurrent OS processes running Add, Next, MarkDone, MarkFailed, and List preserve all tasks with zero duplicate claims",
			mode:      "mixed",
			workers:   6,
			perWorker: 8,
		},
		{
			name:      "SEC-01 concurrent OS processes racing to claim pre-seeded tasks claim each task exactly once",
			mode:      "claim_race",
			workers:   8,
			seedCount: 40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			resultsDir := t.TempDir()

			expectedIDs := make(map[string]struct{})
			if tt.mode == "claim_race" {
				kinds := []string{KindResolvePR, KindFinalize, KindImplement}
				for i := 0; i < tt.seedCount; i++ {
					suffix := ""
					if i%4 == 3 {
						suffix = "-FAIL"
					}
					id := fmt.Sprintf("SEED-T%02d%s", i, suffix)
					if _, err := Add(root, id, fmt.Sprintf("Seeded task %d", i), kinds[i%len(kinds)], 1); err != nil {
						t.Fatalf("seed Add(%q): %v", id, err)
					}
					expectedIDs[id] = struct{}{}
				}
			} else {
				for w := 0; w < tt.workers; w++ {
					for i := 0; i < tt.perWorker; i++ {
						suffix := ""
						if i%4 == 3 {
							suffix = "-FAIL"
						}
						id := fmt.Sprintf("W%d-T%02d%s", w, i, suffix)
						expectedIDs[id] = struct{}{}
					}
				}
			}

			var wg sync.WaitGroup
			errCh := make(chan error, tt.workers)
			resultFiles := make([]string, tt.workers)

			for w := 0; w < tt.workers; w++ {
				resultFiles[w] = filepath.Join(resultsDir, fmt.Sprintf("worker-%d.txt", w))
				wg.Add(1)
				go func(workerID int, resFile string) {
					defer wg.Done()
					cmd := exec.Command(os.Args[0], "-test.run=^TestQueueCrossProcessHelper$")
					cmd.Env = append(os.Environ(),
						"PIPELINE_QUEUE_HELPER=1",
						"PIPELINE_QUEUE_ROOT="+root,
						"PIPELINE_QUEUE_MODE="+tt.mode,
						"PIPELINE_QUEUE_WORKER="+strconv.Itoa(workerID),
						"PIPELINE_QUEUE_COUNT="+strconv.Itoa(tt.perWorker),
						"PIPELINE_QUEUE_RESULT_FILE="+resFile,
					)
					out, err := cmd.CombinedOutput()
					if err != nil {
						errCh <- fmt.Errorf("worker %d failed: %v\noutput:\n%s", workerID, err, string(out))
					}
				}(w, resultFiles[w])
			}

			wg.Wait()
			close(errCh)

			for err := range errCh {
				t.Errorf("%v", err)
			}
			if t.Failed() {
				return
			}

			assertLockfilePermissions(t, root)

			// Verify zero duplicate claims across all worker OS processes.
			claimedBy := make(map[string]int)
			for w, resFile := range resultFiles {
				raw, err := os.ReadFile(resFile)
				if err != nil {
					t.Fatalf("read result file for worker %d: %v", w, err)
				}
				for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
					id := strings.TrimSpace(line)
					if id == "" {
						continue
					}
					if prevWorker, dup := claimedBy[id]; dup {
						t.Errorf("SEC-01 duplicate claim detected for task %q: claimed by worker %d and worker %d", id, prevWorker, w)
					}
					claimedBy[id] = w
				}
			}

			tasks, stats, err := List(root)
			if err != nil {
				t.Fatalf("final List() failed: %v", err)
			}

			wantTotal := len(expectedIDs)
			if len(tasks) != wantTotal || stats.Total != wantTotal {
				t.Fatalf("final queue task count = %d (stats.Total=%d), want %d (lost tasks detected)", len(tasks), stats.Total, wantTotal)
			}
			if stats.InProgress != 0 {
				t.Errorf("final stats.InProgress = %d, want 0", stats.InProgress)
			}
			if stats.Pending+stats.InProgress+stats.Done+stats.Blocked != stats.Total {
				t.Errorf("inconsistent final stats: %+v", stats)
			}

			seen := make(map[string]Task, len(tasks))
			for _, task := range tasks {
				if _, dup := seen[task.ID]; dup {
					t.Errorf("duplicate task ID %q persisted in queue.json", task.ID)
				}
				seen[task.ID] = task
			}

			for id := range expectedIDs {
				task, ok := seen[id]
				if !ok {
					t.Errorf("SEC-01 lost task %q missing from final queue", id)
					continue
				}
				if _, wasClaimed := claimedBy[id]; wasClaimed {
					wantStatus := StatusDone
					if strings.HasSuffix(id, "-FAIL") {
						wantStatus = StatusBlocked
					}
					if task.Status != wantStatus {
						t.Errorf("claimed task %q final status = %q, want %q", id, task.Status, wantStatus)
					}
				} else if task.Status != StatusPending {
					t.Errorf("unclaimed task %q final status = %q, want %q", id, task.Status, StatusPending)
				}
			}

			if tt.mode == "claim_race" {
				if len(claimedBy) != tt.seedCount {
					t.Errorf("SEC-01 claim_race claimed %d unique tasks, want %d", len(claimedBy), tt.seedCount)
				}
				if stats.Pending != 0 {
					t.Errorf("SEC-01 claim_race final Pending = %d, want 0", stats.Pending)
				}
			}
		})
	}
}

func TestQueueConcurrentGoroutines(t *testing.T) {
	root := t.TempDir()

	const (
		seedTasks     = 10
		numWriters    = 4
		addsPerWriter = 8
		numClaimers   = 4
		numReaders    = 3
	)

	expectedIDs := make(map[string]struct{}, seedTasks+numWriters*addsPerWriter)
	kinds := []string{KindResolvePR, KindFinalize, KindImplement}

	for i := 0; i < seedTasks; i++ {
		suffix := ""
		if i%3 == 0 {
			suffix = "-FAIL"
		}
		id := fmt.Sprintf("G-SEED-%02d%s", i, suffix)
		if _, err := Add(root, id, "Seed task", kinds[i%len(kinds)], 1); err != nil {
			t.Fatalf("seed Add(%q): %v", id, err)
		}
		expectedIDs[id] = struct{}{}
	}
	for w := 0; w < numWriters; w++ {
		for i := 0; i < addsPerWriter; i++ {
			suffix := ""
			if i%4 == 3 {
				suffix = "-FAIL"
			}
			id := fmt.Sprintf("G-W%d-T%02d%s", w, i, suffix)
			expectedIDs[id] = struct{}{}
		}
	}

	var (
		writerWG  sync.WaitGroup
		claimerWG sync.WaitGroup
		readerWG  sync.WaitGroup
		claimMu   sync.Mutex
		claimed   = make(map[string]int)
	)
	writersDone := make(chan struct{})
	allMutatorsDone := make(chan struct{})
	errCh := make(chan error, 64)

	recordErr := func(err error) {
		select {
		case errCh <- err:
		default:
		}
	}

	// Continuous readers hitting List and Next(false) concurrently.
	for r := 0; r < numReaders; r++ {
		readerWG.Add(1)
		go func(readerID int) {
			defer readerWG.Done()
			for {
				select {
				case <-allMutatorsDone:
					return
				default:
				}
				if _, _, err := List(root); err != nil {
					recordErr(fmt.Errorf("reader %d List(): %w", readerID, err))
					return
				}
				if _, err := Next(root, false); err != nil {
					recordErr(fmt.Errorf("reader %d Next(false): %w", readerID, err))
					return
				}
			}
		}(r)
	}

	// Concurrent claimers hitting Next(true), MarkDone, and MarkFailed.
	for c := 0; c < numClaimers; c++ {
		claimerWG.Add(1)
		go func(claimerID int) {
			defer claimerWG.Done()
			for {
				doneBefore := false
				select {
				case <-writersDone:
					doneBefore = true
				default:
				}

				task, err := Next(root, true)
				if err != nil {
					recordErr(fmt.Errorf("claimer %d Next(true): %w", claimerID, err))
					return
				}
				if task == nil {
					if doneBefore {
						return
					}
					runtime.Gosched()
					continue
				}

				claimMu.Lock()
				claimed[task.ID]++
				count := claimed[task.ID]
				claimMu.Unlock()
				if count > 1 {
					recordErr(fmt.Errorf("SEC-01 duplicate in-process claim for task %q (count=%d)", task.ID, count))
					return
				}

				if strings.HasSuffix(task.ID, "-FAIL") {
					if _, err := MarkFailed(root, task.ID, "goroutine failure"); err != nil {
						recordErr(fmt.Errorf("claimer %d MarkFailed(%q): %w", claimerID, task.ID, err))
						return
					}
				} else {
					if _, err := MarkDone(root, task.ID); err != nil {
						recordErr(fmt.Errorf("claimer %d MarkDone(%q): %w", claimerID, task.ID, err))
						return
					}
				}
			}
		}(c)
	}

	// Concurrent writers hitting Add.
	for w := 0; w < numWriters; w++ {
		writerWG.Add(1)
		go func(writerID int) {
			defer writerWG.Done()
			for i := 0; i < addsPerWriter; i++ {
				suffix := ""
				if i%4 == 3 {
					suffix = "-FAIL"
				}
				id := fmt.Sprintf("G-W%d-T%02d%s", writerID, i, suffix)
				if _, err := Add(root, id, "Concurrent task", kinds[(writerID+i)%len(kinds)], 1); err != nil {
					recordErr(fmt.Errorf("writer %d Add(%q): %w", writerID, id, err))
					return
				}
			}
		}(w)
	}

	writerWG.Wait()
	close(writersDone)
	claimerWG.Wait()
	close(allMutatorsDone)
	readerWG.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("%v", err)
	}
	if t.Failed() {
		return
	}

	assertLockfilePermissions(t, root)

	tasks, stats, err := List(root)
	if err != nil {
		t.Fatalf("final List(): %v", err)
	}
	if len(tasks) != len(expectedIDs) || stats.Total != len(expectedIDs) {
		t.Fatalf("final tasks = %d (stats.Total=%d), want %d", len(tasks), stats.Total, len(expectedIDs))
	}
	if stats.Pending != 0 || stats.InProgress != 0 {
		t.Errorf("expected all tasks drained, got stats=%+v", stats)
	}
	if len(claimed) != len(expectedIDs) {
		t.Errorf("claimed unique tasks = %d, want %d", len(claimed), len(expectedIDs))
	}
	for _, task := range tasks {
		if _, ok := expectedIDs[task.ID]; !ok {
			t.Errorf("unexpected task ID %q", task.ID)
		}
		wantStatus := StatusDone
		if strings.HasSuffix(task.ID, "-FAIL") {
			wantStatus = StatusBlocked
		}
		if task.Status != wantStatus {
			t.Errorf("task %q status = %q, want %q", task.ID, task.Status, wantStatus)
		}
	}
}

func TestQueueFileAndLockSymlinkAndDirRefusal(t *testing.T) {
	tests := []struct {
		name           string
		setup          func(t *testing.T, stateDir, outsideDir string) (watchPath string, wantContent string, mustNotExist bool)
		checkQueueSame bool
	}{
		{
			name: "SEC-02 symlink at queue.json.lock pointing to existing outside file",
			setup: func(t *testing.T, stateDir, outsideDir string) (string, string, bool) {
				if err := os.WriteFile(filepath.Join(stateDir, "queue.json"), []byte(validSeedQueueJSON), 0o600); err != nil {
					t.Fatalf("write seed queue.json: %v", err)
				}
				target := filepath.Join(outsideDir, "outside-secret.txt")
				sentinel := "DO-NOT-CLOBBER-LOCK\n"
				if err := os.WriteFile(target, []byte(sentinel), 0o644); err != nil {
					t.Fatalf("write outside target: %v", err)
				}
				mustSymlink(t, target, filepath.Join(stateDir, "queue.json.lock"))
				return target, sentinel, false
			},
			checkQueueSame: true,
		},
		{
			name: "SEC-02 dangling symlink at queue.json.lock",
			setup: func(t *testing.T, stateDir, outsideDir string) (string, string, bool) {
				if err := os.WriteFile(filepath.Join(stateDir, "queue.json"), []byte(validSeedQueueJSON), 0o600); err != nil {
					t.Fatalf("write seed queue.json: %v", err)
				}
				target := filepath.Join(outsideDir, "dangling-lock-target.txt")
				mustSymlink(t, target, filepath.Join(stateDir, "queue.json.lock"))
				return target, "", true
			},
			checkQueueSame: true,
		},
		{
			name: "SEC-02 symlink at queue.json pointing to existing outside file",
			setup: func(t *testing.T, stateDir, outsideDir string) (string, string, bool) {
				target := filepath.Join(outsideDir, "outside-queue.json")
				if err := os.WriteFile(target, []byte(validSeedQueueJSON), 0o644); err != nil {
					t.Fatalf("write outside target: %v", err)
				}
				mustSymlink(t, target, filepath.Join(stateDir, "queue.json"))
				return target, validSeedQueueJSON, false
			},
		},
		{
			name: "SEC-02 dangling symlink at queue.json",
			setup: func(t *testing.T, stateDir, outsideDir string) (string, string, bool) {
				target := filepath.Join(outsideDir, "dangling-queue-target.json")
				mustSymlink(t, target, filepath.Join(stateDir, "queue.json"))
				return target, "", true
			},
		},
		{
			name: "SEC-02 directory planted at queue.json",
			setup: func(t *testing.T, stateDir, _ string) (string, string, bool) {
				if err := os.Mkdir(filepath.Join(stateDir, "queue.json"), 0o755); err != nil {
					t.Fatalf("mkdir queue.json: %v", err)
				}
				return "", "", false
			},
		},
		{
			name: "SEC-02 directory planted at queue.json.lock",
			setup: func(t *testing.T, stateDir, _ string) (string, string, bool) {
				if err := os.WriteFile(filepath.Join(stateDir, "queue.json"), []byte(validSeedQueueJSON), 0o600); err != nil {
					t.Fatalf("write seed queue.json: %v", err)
				}
				if err := os.Mkdir(filepath.Join(stateDir, "queue.json.lock"), 0o755); err != nil {
					t.Fatalf("mkdir queue.json.lock: %v", err)
				}
				return "", "", false
			},
			checkQueueSame: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opNames := []string{"Add", "Next(claim=false)", "Next(claim=true)", "MarkDone", "MarkFailed", "List"}
			for idx, opName := range opNames {
				t.Run(opName, func(t *testing.T) {
					root := t.TempDir()
					outsideDir := t.TempDir()
					stateDir := filepath.Join(root, ".pipeline-state")
					if err := os.MkdirAll(stateDir, 0o750); err != nil {
						t.Fatalf("mkdir stateDir: %v", err)
					}

					watchPath, wantContent, mustNotExist := tt.setup(t, stateDir, outsideDir)
					ops := allQueueOps(root, "T-1")
					err := ops[idx].run()
					if err == nil {
						t.Fatalf("%s succeeded despite hostile target (%s); want fail-closed error", opName, tt.name)
					}

					if watchPath != "" {
						if mustNotExist {
							assertNotExists(t, watchPath)
						} else {
							got, readErr := os.ReadFile(watchPath)
							if readErr != nil {
								t.Fatalf("ReadFile(%s): %v", watchPath, readErr)
							}
							if string(got) != wantContent {
								t.Errorf("outside target %s was clobbered: got %q, want %q", watchPath, string(got), wantContent)
							}
						}
					}

					if tt.checkQueueSame {
						gotQueue, readErr := os.ReadFile(filepath.Join(stateDir, "queue.json"))
						if readErr != nil {
							t.Fatalf("ReadFile(queue.json): %v", readErr)
						}
						if string(gotQueue) != validSeedQueueJSON {
							t.Errorf("queue.json was mutated despite hostile lockfile: got %q", string(gotQueue))
						}
					}
				})
			}
		})
	}
}

func TestQueueParentDirRefusalAndNulRoot(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(t *testing.T) (rootDir string, verify func(t *testing.T))
		seedID string
	}{
		{
			name:   "SEC-03 .pipeline-state symlink to empty external directory",
			seedID: "T-1",
			setup: func(t *testing.T) (string, func(t *testing.T)) {
				root := t.TempDir()
				outsideDir := t.TempDir()
				mustSymlink(t, outsideDir, filepath.Join(root, ".pipeline-state"))
				return root, func(t *testing.T) {
					entries, err := os.ReadDir(outsideDir)
					if err != nil {
						t.Fatalf("ReadDir(outsideDir): %v", err)
					}
					if len(entries) != 0 {
						t.Errorf("external directory was written through symlinked .pipeline-state: entries=%v", entries)
					}
				}
			},
		},
		{
			name:   "SEC-03 .pipeline-state symlink to external directory with forged queue.json",
			seedID: "T-1",
			setup: func(t *testing.T) (string, func(t *testing.T)) {
				root := t.TempDir()
				outsideDir := t.TempDir()
				forgedPath := filepath.Join(outsideDir, "queue.json")
				if err := os.WriteFile(forgedPath, []byte(validSeedQueueJSON), 0o644); err != nil {
					t.Fatalf("write forged queue.json: %v", err)
				}
				mustSymlink(t, outsideDir, filepath.Join(root, ".pipeline-state"))
				return root, func(t *testing.T) {
					got, err := os.ReadFile(forgedPath)
					if err != nil {
						t.Fatalf("ReadFile(forgedPath): %v", err)
					}
					if string(got) != validSeedQueueJSON {
						t.Errorf("forged external queue.json was modified: got %q", string(got))
					}
					assertNotExists(t, filepath.Join(outsideDir, "queue.json.lock"))
				}
			},
		},
		{
			name:   "SEC-03 .pipeline-state is a regular file",
			seedID: "T-1",
			setup: func(t *testing.T) (string, func(t *testing.T)) {
				root := t.TempDir()
				stateFile := filepath.Join(root, ".pipeline-state")
				sentinel := "regular-file-not-a-dir\n"
				if err := os.WriteFile(stateFile, []byte(sentinel), 0o600); err != nil {
					t.Fatalf("write .pipeline-state file: %v", err)
				}
				return root, func(t *testing.T) {
					got, err := os.ReadFile(stateFile)
					if err != nil {
						t.Fatalf("ReadFile(.pipeline-state): %v", err)
					}
					if string(got) != sentinel {
						t.Errorf(".pipeline-state regular file was modified: got %q", string(got))
					}
				}
			},
		},
		{
			name:   "SEC-03 rootDir containing NUL byte fails closed",
			seedID: "T-1",
			setup: func(t *testing.T) (string, func(t *testing.T)) {
				return filepath.Join(t.TempDir(), "bad\x00dir"), func(t *testing.T) {}
			},
		},
	}

	opNames := []string{"Add", "Next(claim=false)", "Next(claim=true)", "MarkDone", "MarkFailed", "List"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for idx, opName := range opNames {
				t.Run(opName, func(t *testing.T) {
					root, verify := tt.setup(t)
					ops := allQueueOps(root, tt.seedID)
					if err := ops[idx].run(); err == nil {
						t.Fatalf("%s succeeded despite %s; want fail-closed error", opName, tt.name)
					}
					verify(t)
				})
			}
		})
	}
}

func TestQueueOversizedAndMalformedJSON(t *testing.T) {
	t.Run("SEC-04 oversized queue.json exceeding 10 MiB fails closed across all operations", func(t *testing.T) {
		// Construct syntactically valid JSON > 10 MiB so only the explicit byte limit rejects it.
		var buf bytes.Buffer
		buf.Grow(testMaxQueueFileBytes + 1024)
		buf.WriteString(`{"version":1,"tasks":[]}`)
		for buf.Len() <= testMaxQueueFileBytes+256 {
			buf.WriteString("                                                                \n")
		}
		oversizedPayload := buf.Bytes()

		opNames := []string{"Add", "Next(claim=false)", "Next(claim=true)", "MarkDone", "MarkFailed", "List"}
		for idx, opName := range opNames {
			t.Run(opName, func(t *testing.T) {
				root := t.TempDir()
				stateDir := filepath.Join(root, ".pipeline-state")
				if err := os.MkdirAll(stateDir, 0o750); err != nil {
					t.Fatalf("mkdir stateDir: %v", err)
				}
				if err := os.WriteFile(filepath.Join(stateDir, "queue.json"), oversizedPayload, 0o600); err != nil {
					t.Fatalf("write oversized queue.json: %v", err)
				}

				ops := allQueueOps(root, "T-1")
				if err := ops[idx].run(); err == nil {
					t.Fatalf("%s succeeded on %d-byte queue.json (> %d limit); want fail-closed error", opName, len(oversizedPayload), testMaxQueueFileBytes)
				}
			})
		}
	})

	t.Run("SEC-04 malformed JSON and trailing garbage in queue.json fail closed", func(t *testing.T) {
		badPayloads := []struct {
			name string
			data []byte
		}{
			{name: "empty file", data: []byte("")},
			{name: "whitespace only", data: []byte("   \n\t  ")},
			{name: "truncated json", data: []byte(`{"version":1,"tasks":[`)},
			{name: "invalid syntax", data: []byte(`{not-valid-json}`)},
			{name: "wrong root type array", data: []byte(`[]`)},
			{name: "json null", data: []byte("null")},
			{name: "trailing json object", data: []byte(`{"version":1,"tasks":[]}{"version":2,"tasks":[]}`)},
			{name: "trailing non-json garbage", data: []byte(`{"version":1,"tasks":[]} trailing garbage`)},
			{name: "trailing json number", data: []byte(`{"version":1,"tasks":[]} 42`)},
		}

		opNames := []string{"Add", "Next(claim=false)", "Next(claim=true)", "MarkDone", "MarkFailed", "List"}
		for _, payload := range badPayloads {
			t.Run(payload.name, func(t *testing.T) {
				for idx, opName := range opNames {
					t.Run(opName, func(t *testing.T) {
						root := t.TempDir()
						stateDir := filepath.Join(root, ".pipeline-state")
						if err := os.MkdirAll(stateDir, 0o750); err != nil {
							t.Fatalf("mkdir stateDir: %v", err)
						}
						if err := os.WriteFile(filepath.Join(stateDir, "queue.json"), payload.data, 0o600); err != nil {
							t.Fatalf("write queue.json: %v", err)
						}

						ops := allQueueOps(root, "T-1")
						if err := ops[idx].run(); err == nil {
							t.Fatalf("%s succeeded on malformed queue.json (%s); want fail-closed error", opName, payload.name)
						}
					})
				}
			})
		}
	})

	t.Run("SEC-04 decodeQueueJSON table-driven validation", func(t *testing.T) {
		tests := []struct {
			name        string
			input       []byte
			wantErr     bool
			wantVersion int
			wantTasks   int
		}{
			{
				name:        "valid queue with trailing whitespace",
				input:       []byte("  " + validSeedQueueJSON + "\t\n  "),
				wantErr:     false,
				wantVersion: 1,
				wantTasks:   1,
			},
			{
				name:        "omitted version defaults to 1",
				input:       []byte(`{"tasks":[]}`),
				wantErr:     false,
				wantVersion: 1,
				wantTasks:   0,
			},
			{
				name:        "null tasks normalized to non-nil empty slice",
				input:       []byte(`{"version":2,"tasks":null}`),
				wantErr:     false,
				wantVersion: 2,
				wantTasks:   0,
			},
			{
				name:    "empty input",
				input:   []byte(""),
				wantErr: true,
			},
			{
				name:    "whitespace only",
				input:   []byte(" \n\t "),
				wantErr: true,
			},
			{
				name:    "truncated object",
				input:   []byte(`{"version":1,"tasks":[{`),
				wantErr: true,
			},
			{
				name:    "wrong root type string",
				input:   []byte(`"queue"`),
				wantErr: true,
			},
			{
				name:    "json null",
				input:   []byte("null"),
				wantErr: true,
			},
			{
				name:    "concatenated json objects",
				input:   []byte(`{"version":1,"tasks":[]}{"version":1,"tasks":[]}`),
				wantErr: true,
			},
			{
				name:    "trailing garbage bytes",
				input:   []byte(`{"version":1,"tasks":[]} garbage`),
				wantErr: true,
			},
			{
				name:    "trailing json token on next line",
				input:   []byte("{\"version\":1,\"tasks\":[]}\n123\n"),
				wantErr: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				qf, err := decodeQueueJSON(tt.input)
				if tt.wantErr {
					if err == nil {
						t.Fatalf("decodeQueueJSON(%q) = %+v, nil; want error", string(tt.input), qf)
					}
					return
				}
				if err != nil {
					t.Fatalf("decodeQueueJSON(%q) unexpected error: %v", string(tt.input), err)
				}
				if qf == nil {
					t.Fatalf("decodeQueueJSON(%q) returned nil QueueFile", string(tt.input))
				}
				if qf.Version != tt.wantVersion {
					t.Errorf("qf.Version = %d, want %d", qf.Version, tt.wantVersion)
				}
				if qf.Tasks == nil {
					t.Errorf("qf.Tasks = nil, want non-nil slice")
				}
				if len(qf.Tasks) != tt.wantTasks {
					t.Errorf("len(qf.Tasks) = %d, want %d", len(qf.Tasks), tt.wantTasks)
				}
			})
		}
	})
}

func FuzzDecodeQueueJSON(f *testing.F) {
	seeds := [][]byte{
		[]byte(""),
		[]byte("   \n\t "),
		[]byte(`{}`),
		[]byte(`{"version":1,"tasks":[]}`),
		[]byte(`{"version":0,"tasks":null}`),
		[]byte(validSeedQueueJSON),
		[]byte(`{"version":1,"tasks":[]}{"extra":true}`),
		[]byte(`{"version":1,"tasks":[]} trailing`),
		[]byte(`{"version":1,"tasks":[`),
		[]byte(`[]`),
		[]byte(`null`),
		[]byte(`{"version":-1,"tasks":[{"id":"","attempts":-99}]}`),
		[]byte("{\x00}"),
		[]byte{0xff, 0xfe, 0xfd},
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		qf, err := decodeQueueJSON(data)
		if err != nil {
			return
		}
		if qf == nil {
			t.Fatalf("decodeQueueJSON returned nil QueueFile with nil error")
		}
		if qf.Version == 0 {
			t.Errorf("decodeQueueJSON returned Version == 0 without defaulting to 1")
		}
		if qf.Tasks == nil {
			t.Errorf("decodeQueueJSON returned nil Tasks slice")
		}
		if _, marshalErr := json.Marshal(qf); marshalErr != nil {
			t.Errorf("decoded QueueFile failed re-marshal: %v", marshalErr)
		}
	})
}

func TestQueueReadOnlyAndInvalidInputsZeroSideEffects(t *testing.T) {
	t.Run("SEC-05 read-only operations on clean directory create no .pipeline-state, queue.json, or lockfile", func(t *testing.T) {
		tests := []struct {
			name string
			run  func(t *testing.T, dir string)
		}{
			{
				name: "List on clean dir",
				run: func(t *testing.T, dir string) {
					tasks, stats, err := List(dir)
					if err != nil {
						t.Fatalf("List() unexpected error: %v", err)
					}
					if len(tasks) != 0 || stats != (Stats{}) {
						t.Errorf("List() = (%+v, %+v), want empty", tasks, stats)
					}
				},
			},
			{
				name: "Next(claim=false) on clean dir",
				run: func(t *testing.T, dir string) {
					task, err := Next(dir, false)
					if err != nil {
						t.Fatalf("Next(false) unexpected error: %v", err)
					}
					if task != nil {
						t.Errorf("Next(false) = %+v, want nil", task)
					}
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				tt.run(t, dir)

				stateDir := filepath.Join(dir, ".pipeline-state")
				assertNotExists(t, stateDir)
				assertNotExists(t, filepath.Join(stateDir, "queue.json"))
				assertNotExists(t, filepath.Join(stateDir, "queue.json.lock"))
			})
		}
	})

	t.Run("SEC-05 read-only operations when .pipeline-state exists without lockfile create no lockfile", func(t *testing.T) {
		tests := []struct {
			name      string
			seedQueue bool
		}{
			{name: "empty .pipeline-state directory", seedQueue: false},
			{name: ".pipeline-state with existing queue.json and no lockfile", seedQueue: true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				stateDir := filepath.Join(dir, ".pipeline-state")
				if err := os.MkdirAll(stateDir, 0o750); err != nil {
					t.Fatalf("mkdir stateDir: %v", err)
				}
				queuePath := filepath.Join(stateDir, "queue.json")
				if tt.seedQueue {
					if err := os.WriteFile(queuePath, []byte(validSeedQueueJSON), 0o600); err != nil {
						t.Fatalf("write seed queue.json: %v", err)
					}
				}

				tasks, stats, err := List(dir)
				if err != nil {
					t.Fatalf("List() unexpected error: %v", err)
				}
				nextTask, err := Next(dir, false)
				if err != nil {
					t.Fatalf("Next(false) unexpected error: %v", err)
				}

				if tt.seedQueue {
					if len(tasks) != 1 || stats.Total != 1 || nextTask == nil || nextTask.ID != "T-1" {
						t.Errorf("unexpected seeded read result: tasks=%+v stats=%+v next=%+v", tasks, stats, nextTask)
					}
				} else {
					if len(tasks) != 0 || stats != (Stats{}) || nextTask != nil {
						t.Errorf("unexpected empty read result: tasks=%+v stats=%+v next=%+v", tasks, stats, nextTask)
					}
					assertNotExists(t, queuePath)
				}
				assertNotExists(t, filepath.Join(stateDir, "queue.json.lock"))
			})
		}
	})

	t.Run("SEC-05 invalid Add, MarkDone, and MarkFailed calls create no state files or lockfile", func(t *testing.T) {
		invalidCalls := []struct {
			name string
			run  func(dir string) error
		}{
			{
				name: "Add empty id",
				run: func(dir string) error {
					_, err := Add(dir, "", "Valid title", KindImplement, 3)
					return err
				},
			},
			{
				name: "Add whitespace id",
				run: func(dir string) error {
					_, err := Add(dir, "   \t ", "Valid title", KindImplement, 3)
					return err
				},
			},
			{
				name: "Add empty title",
				run: func(dir string) error {
					_, err := Add(dir, "T-1", "", KindImplement, 3)
					return err
				},
			},
			{
				name: "Add whitespace title",
				run: func(dir string) error {
					_, err := Add(dir, "T-1", "   ", KindImplement, 3)
					return err
				},
			},
			{
				name: "Add invalid kind",
				run: func(dir string) error {
					_, err := Add(dir, "T-1", "Valid title", "not_a_kind", 3)
					return err
				},
			},
			{
				name: "MarkDone empty id",
				run: func(dir string) error {
					_, err := MarkDone(dir, "")
					return err
				},
			},
			{
				name: "MarkDone whitespace id",
				run: func(dir string) error {
					_, err := MarkDone(dir, "   ")
					return err
				},
			},
			{
				name: "MarkFailed empty id",
				run: func(dir string) error {
					_, err := MarkFailed(dir, "", "reason")
					return err
				},
			},
			{
				name: "MarkFailed whitespace id",
				run: func(dir string) error {
					_, err := MarkFailed(dir, " \t ", "reason")
					return err
				},
			},
		}

		for _, precreateStateDir := range []bool{false, true} {
			modeName := "clean dir"
			if precreateStateDir {
				modeName = "existing empty .pipeline-state"
			}
			t.Run(modeName, func(t *testing.T) {
				for _, tc := range invalidCalls {
					t.Run(tc.name, func(t *testing.T) {
						dir := t.TempDir()
						stateDir := filepath.Join(dir, ".pipeline-state")
						if precreateStateDir {
							if err := os.MkdirAll(stateDir, 0o750); err != nil {
								t.Fatalf("mkdir stateDir: %v", err)
							}
						}

						if err := tc.run(dir); err == nil {
							t.Fatalf("%s expected validation error, got nil", tc.name)
						}

						if !precreateStateDir {
							assertNotExists(t, stateDir)
						}
						assertNotExists(t, filepath.Join(stateDir, "queue.json"))
						assertNotExists(t, filepath.Join(stateDir, "queue.json.lock"))
					})
				}
			})
		}
	})

	t.Run("FINDING-1 no-op mutators on clean directory without .pipeline-state create no state dir or lockfile", func(t *testing.T) {
		tests := []struct {
			name string
			run  func(t *testing.T, dir string)
		}{
			{
				name: "MarkDone on missing queue returns not found without side effects",
				run: func(t *testing.T, dir string) {
					task, err := MarkDone(dir, "TASK-999")
					if err == nil {
						t.Fatalf("MarkDone(TASK-999) = %+v, nil; want task not found error", task)
					}
					if !strings.Contains(err.Error(), "not found") {
						t.Errorf("MarkDone(TASK-999) err = %q, want substring %q", err.Error(), "not found")
					}
				},
			},
			{
				name: "MarkFailed on missing queue returns not found without side effects",
				run: func(t *testing.T, dir string) {
					task, err := MarkFailed(dir, "TASK-999", "err")
					if err == nil {
						t.Fatalf("MarkFailed(TASK-999) = %+v, nil; want task not found error", task)
					}
					if !strings.Contains(err.Error(), "not found") {
						t.Errorf("MarkFailed(TASK-999) err = %q, want substring %q", err.Error(), "not found")
					}
				},
			},
			{
				name: "Next(claim=true) on missing queue returns nil without side effects",
				run: func(t *testing.T, dir string) {
					task, err := Next(dir, true)
					if err != nil {
						t.Fatalf("Next(claim=true) unexpected error: %v", err)
					}
					if task != nil {
						t.Errorf("Next(claim=true) = %+v, want nil", task)
					}
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				tt.run(t, dir)

				stateDir := filepath.Join(dir, ".pipeline-state")
				assertNotExists(t, stateDir)
				assertNotExists(t, filepath.Join(stateDir, "queue.json"))
				assertNotExists(t, filepath.Join(stateDir, "queue.json.lock"))
			})
		}
	})
}

func TestQueueNonExistentRootUnderSymlinkedParentAndDanglingRoot(t *testing.T) {
	t.Run("BLOCKER-2 non-existent nested root under symlinked parent preserves mutual exclusion across symlinked and real paths", func(t *testing.T) {
		baseDir := t.TempDir()
		linkParent := t.TempDir()
		symParent := filepath.Join(linkParent, "sym-parent")
		mustSymlink(t, baseDir, symParent)

		symRoot := filepath.Join(symParent, "nested", "new-repo")
		realRoot := filepath.Join(baseDir, "nested", "new-repo")

		symStateDir, symQueuePath, symLockPath, err := resolveQueuePaths(symRoot)
		if err != nil {
			t.Fatalf("resolveQueuePaths(symRoot): %v", err)
		}
		realStateDir, realQueuePath, realLockPath, err := resolveQueuePaths(realRoot)
		if err != nil {
			t.Fatalf("resolveQueuePaths(realRoot): %v", err)
		}
		if symStateDir != realStateDir || symQueuePath != realQueuePath || symLockPath != realLockPath {
			t.Fatalf("BLOCKER-2 resolveQueuePaths diverged for non-existent nested root under symlinked parent:\n  sym:  (%q, %q, %q)\n  real: (%q, %q, %q)",
				symStateDir, symQueuePath, symLockPath, realStateDir, realQueuePath, realLockPath)
		}

		const (
			numWriters    = 6
			addsPerWriter = 8
			numReaders    = 2
		)

		expectedIDs := make(map[string]struct{}, numWriters*addsPerWriter)
		for w := 0; w < numWriters; w++ {
			for i := 0; i < addsPerWriter; i++ {
				expectedIDs[fmt.Sprintf("SYM-W%d-T%02d", w, i)] = struct{}{}
			}
		}

		var (
			writerWG sync.WaitGroup
			readerWG sync.WaitGroup
		)
		writersDone := make(chan struct{})
		errCh := make(chan error, 64)

		recordErr := func(err error) {
			select {
			case errCh <- err:
			default:
			}
		}

		for r := 0; r < numReaders; r++ {
			readerWG.Add(1)
			go func(readerID int) {
				defer readerWG.Done()
				targetRoot := symRoot
				if readerID%2 == 1 {
					targetRoot = realRoot
				}
				for {
					select {
					case <-writersDone:
						return
					default:
					}
					if _, _, err := List(targetRoot); err != nil {
						recordErr(fmt.Errorf("reader %d List(%q): %w", readerID, targetRoot, err))
						return
					}
				}
			}(r)
		}

		for w := 0; w < numWriters; w++ {
			writerWG.Add(1)
			go func(writerID int) {
				defer writerWG.Done()
				targetRoot := symRoot
				if writerID%2 == 1 {
					targetRoot = realRoot
				}
				for i := 0; i < addsPerWriter; i++ {
					id := fmt.Sprintf("SYM-W%d-T%02d", writerID, i)
					if _, err := Add(targetRoot, id, "Nested symlinked root task", KindImplement, 3); err != nil {
						recordErr(fmt.Errorf("writer %d Add(%q, %q): %w", writerID, targetRoot, id, err))
						return
					}
				}
			}(w)
		}

		writerWG.Wait()
		close(writersDone)
		readerWG.Wait()
		close(errCh)

		for err := range errCh {
			t.Errorf("%v", err)
		}
		if t.Failed() {
			return
		}

		assertLockfilePermissions(t, realRoot)

		for _, check := range []struct {
			label string
			path  string
		}{
			{label: "symRoot", path: symRoot},
			{label: "realRoot", path: realRoot},
		} {
			tasks, stats, err := List(check.path)
			if err != nil {
				t.Fatalf("final List(%s): %v", check.label, err)
			}
			if len(tasks) != len(expectedIDs) || stats.Total != len(expectedIDs) {
				t.Fatalf("final List(%s) count = %d (stats.Total=%d), want %d (lost tasks under mixed symlinked/real root)",
					check.label, len(tasks), stats.Total, len(expectedIDs))
			}
			seen := make(map[string]struct{}, len(tasks))
			for _, task := range tasks {
				seen[task.ID] = struct{}{}
			}
			for id := range expectedIDs {
				if _, ok := seen[id]; !ok {
					t.Errorf("final List(%s) missing expected task %q", check.label, id)
				}
			}
		}
	})

	t.Run("BLOCKER-2 dangling symlink rootDir fails closed across all operations", func(t *testing.T) {
		opNames := []string{"Add", "Next(claim=false)", "Next(claim=true)", "MarkDone", "MarkFailed", "List"}
		for idx, opName := range opNames {
			t.Run(opName, func(t *testing.T) {
				parent := t.TempDir()
				missingTarget := filepath.Join(t.TempDir(), "nonexistent", "target", "path")
				danglingRoot := filepath.Join(parent, "dangling-root")
				mustSymlink(t, missingTarget, danglingRoot)

				ops := allQueueOps(danglingRoot, "T-1")
				if err := ops[idx].run(); err == nil {
					t.Fatalf("%s succeeded on dangling symlink rootDir %s; want fail-closed error", opName, danglingRoot)
				}
				assertNotExists(t, missingTarget)
			})
		}
	})
}
