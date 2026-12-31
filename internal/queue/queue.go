package queue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	KindResolvePR = "resolve_pr"
	KindFinalize  = "finalize"
	KindImplement = "implement"

	StatusPending    = "pending"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
	StatusBlocked    = "blocked"

	DefaultMaxAttempts = 3

	maxQueueFileBytes = 10 * 1024 * 1024
)

// Task represents a task in the local agent execution queue.
type Task struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Kind        string    `json:"kind"`
	Status      string    `json:"status"`
	Attempts    int       `json:"attempts"`
	MaxAttempts int       `json:"max_attempts"`
	LastError   string    `json:"last_error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Stats aggregates queue counters by status.
type Stats struct {
	Total      int `json:"total"`
	Pending    int `json:"pending"`
	InProgress int `json:"in_progress"`
	Done       int `json:"done"`
	Blocked    int `json:"blocked"`
}

// QueueFile represents the persisted format in .pipeline-state/queue.json.
type QueueFile struct {
	Version int    `json:"version"`
	Tasks   []Task `json:"tasks"`
}

type refRWMutex struct {
	mu   sync.RWMutex
	refs int
}

var (
	pathLocksMu sync.Mutex
	pathLocks   = make(map[string]*refRWMutex)
)

// acquirePathLock acquires a per-path in-process RWMutex (exclusive when write
// is true, shared when false) keyed by the canonical queue path. Callers must
// always acquire this in-process lock before any cross-process OS lock and
// release the OS lock before releasing this lock.
func acquirePathLock(queuePath string, write bool) func() {
	key := filepath.Clean(queuePath)
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}

	pathLocksMu.Lock()
	entry, ok := pathLocks[key]
	if !ok {
		entry = &refRWMutex{}
		pathLocks[key] = entry
	}
	entry.refs++
	pathLocksMu.Unlock()

	if write {
		entry.mu.Lock()
	} else {
		entry.mu.RLock()
	}

	return func() {
		if write {
			entry.mu.Unlock()
		} else {
			entry.mu.RUnlock()
		}
		pathLocksMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(pathLocks, key)
		}
		pathLocksMu.Unlock()
	}
}

func resolveQueuePaths(rootDir string) (stateDir, queuePath, lockPath string, err error) {
	if strings.ContainsRune(rootDir, 0) {
		return "", "", "", errors.New("queue: invalid root directory")
	}
	if strings.TrimSpace(rootDir) == "" {
		rootDir = "."
	}

	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", "", "", fmt.Errorf("queue: failed to resolve root directory %s: %w", rootDir, err)
	}

	canonicalRoot, err := canonicalizeRootPath(absRoot)
	if err != nil {
		return "", "", "", err
	}

	stateDir = filepath.Join(canonicalRoot, ".pipeline-state")
	queuePath = filepath.Join(stateDir, "queue.json")
	lockPath = queuePath + ".lock"
	return stateDir, queuePath, lockPath, nil
}

func canonicalizeRootPath(absRoot string) (string, error) {
	cur := filepath.Clean(absRoot)
	var missing []string

	for {
		info, err := os.Lstat(cur)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, evalErr := filepath.EvalSymlinks(cur)
				if evalErr != nil {
					return "", fmt.Errorf("queue: failed to resolve symlink root directory %s: %w", cur, evalErr)
				}
				return rejoinMissingSegments(resolved, missing), nil
			}
			canonicalAncestor, evalErr := filepath.EvalSymlinks(cur)
			if evalErr != nil {
				return "", fmt.Errorf("queue: failed to canonicalize root directory %s: %w", cur, evalErr)
			}
			return rejoinMissingSegments(canonicalAncestor, missing), nil
		}

		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("queue: failed to inspect root directory %s: %w", cur, err)
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return rejoinMissingSegments(cur, missing), nil
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
}

func rejoinMissingSegments(base string, reversed []string) string {
	result := base
	for i := len(reversed) - 1; i >= 0; i-- {
		result = filepath.Join(result, reversed[i])
	}
	return result
}

func verifyStateDir(stateDir string) (bool, error) {
	info, err := os.Lstat(stateDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("queue: failed to inspect state directory %s: %w", stateDir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("queue: refusing symlinked state directory %s", stateDir)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("queue: state path %s is not a directory", stateDir)
	}
	return true, nil
}

func rejectNonRegularIfExists(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("queue: failed to inspect %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("queue: refusing symlink path %s", path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("queue: refusing non-regular file %s", path)
	}
	return nil
}

func kindPriority(kind string) int {
	switch kind {
	case KindResolvePR:
		return 0
	case KindFinalize:
		return 1
	case KindImplement:
		return 2
	default:
		return 3
	}
}

func isValidKind(kind string) bool {
	switch kind {
	case KindResolvePR, KindFinalize, KindImplement:
		return true
	default:
		return false
	}
}

func decodeQueueJSON(data []byte) (*QueueFile, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("queue: empty queue JSON")
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	var qf *QueueFile
	if err := dec.Decode(&qf); err != nil {
		return nil, fmt.Errorf("queue: invalid JSON: %w", err)
	}
	if qf == nil {
		return nil, errors.New("queue: expected JSON object, got null")
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("queue: unexpected trailing JSON data")
		}
		return nil, fmt.Errorf("queue: trailing data after JSON object: %w", err)
	}

	if qf.Version == 0 {
		qf.Version = 1
	}
	if qf.Tasks == nil {
		qf.Tasks = []Task{}
	}
	return qf, nil
}

func loadLocked(queuePath string) (*QueueFile, error) {
	if err := rejectNonRegularIfExists(queuePath); err != nil {
		return nil, err
	}

	f, err := openNoFollow(queuePath, os.O_RDONLY, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &QueueFile{
				Version: 1,
				Tasks:   []Task{},
			}, nil
		}
		return nil, fmt.Errorf("queue: failed to open %s: %w", queuePath, err)
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxQueueFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("queue: failed to read %s: %w", queuePath, err)
	}
	if len(data) > maxQueueFileBytes {
		return nil, fmt.Errorf("queue: %s exceeds maximum allowed size of %d bytes", queuePath, maxQueueFileBytes)
	}

	qf, err := decodeQueueJSON(data)
	if err != nil {
		return nil, fmt.Errorf("queue: failed to decode %s: %w", queuePath, err)
	}
	return qf, nil
}

func saveLocked(stateDir, queuePath string, qf *QueueFile) error {
	if qf.Version == 0 {
		qf.Version = 1
	}
	if qf.Tasks == nil {
		qf.Tasks = []Task{}
	}

	data, err := json.MarshalIndent(qf, "", "  ")
	if err != nil {
		return fmt.Errorf("queue: failed to marshal queue: %w", err)
	}
	data = append(data, '\n')
	if len(data) > maxQueueFileBytes {
		return fmt.Errorf("queue: queue file exceeds maximum size of %d bytes", maxQueueFileBytes)
	}

	tmp, err := os.CreateTemp(stateDir, "queue-*.tmp")
	if err != nil {
		return fmt.Errorf("queue: failed to create temporary file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("queue: failed to write temporary file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("queue: sync temp queue file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("queue: failed to close temporary file: %w", err)
	}

	exists, err := verifyStateDir(stateDir)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("queue: state directory %s missing before rename", stateDir)
	}
	if err := rejectNonRegularIfExists(queuePath); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, queuePath); err != nil {
		return fmt.Errorf("queue: failed to replace %s: %w", queuePath, err)
	}
	cleanup = false
	return nil
}

func withReadLock(rootDir string, fn func(qf *QueueFile) error) error {
	stateDir, queuePath, lockPath, err := resolveQueuePaths(rootDir)
	if err != nil {
		return err
	}

	releasePath := acquirePathLock(queuePath, false)
	defer releasePath()

	exists, err := verifyStateDir(stateDir)
	if err != nil {
		return err
	}
	if !exists {
		return fn(&QueueFile{Version: 1, Tasks: []Task{}})
	}

	releaseCross, err := acquireCrossProcessReadLock(lockPath)
	if err != nil {
		return err
	}
	defer releaseCross()

	exists, err = verifyStateDir(stateDir)
	if err != nil {
		return err
	}
	if !exists {
		return fn(&QueueFile{Version: 1, Tasks: []Task{}})
	}

	qf, err := loadLocked(queuePath)
	if err != nil {
		return err
	}
	return fn(qf)
}

func withWriteLock(rootDir string, createIfMissing bool, fn func(qf *QueueFile) (bool, error)) error {
	stateDir, queuePath, lockPath, err := resolveQueuePaths(rootDir)
	if err != nil {
		return err
	}

	releasePath := acquirePathLock(queuePath, true)
	defer releasePath()

	exists, err := verifyStateDir(stateDir)
	if err != nil {
		return err
	}
	if !exists {
		if !createIfMissing {
			dirty, err := fn(&QueueFile{Version: 1, Tasks: []Task{}})
			if err != nil {
				return err
			}
			if dirty {
				return fmt.Errorf("queue: cannot persist mutation without state directory %s", stateDir)
			}
			return nil
		}
		if err := os.MkdirAll(stateDir, 0o750); err != nil {
			return fmt.Errorf("queue: failed to create directory %s: %w", stateDir, err)
		}
		exists, err = verifyStateDir(stateDir)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("queue: state directory %s missing after creation", stateDir)
		}
	}

	releaseCross, err := acquireCrossProcessLock(lockPath)
	if err != nil {
		return err
	}
	defer releaseCross()

	exists, err = verifyStateDir(stateDir)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("queue: state directory %s missing under lock", stateDir)
	}

	qf, err := loadLocked(queuePath)
	if err != nil {
		return err
	}

	dirty, err := fn(qf)
	if err != nil {
		return err
	}
	if !dirty {
		return nil
	}
	return saveLocked(stateDir, queuePath, qf)
}

func selectBestPendingIndex(tasks []Task) int {
	bestIdx := -1
	for i := range tasks {
		t := tasks[i]
		if t.Status != StatusPending {
			continue
		}
		if bestIdx == -1 {
			bestIdx = i
			continue
		}
		best := tasks[bestIdx]
		pCur := kindPriority(t.Kind)
		pBest := kindPriority(best.Kind)
		if pCur < pBest || (pCur == pBest && t.CreatedAt.Before(best.CreatedAt)) {
			bestIdx = i
		}
	}
	return bestIdx
}

// Add appends a new task to the persisted queue.
func Add(rootDir, id, title, kind string, maxAttempts int) (*Task, error) {
	id = strings.TrimSpace(id)
	title = strings.TrimSpace(title)
	kind = strings.TrimSpace(kind)

	if id == "" {
		return nil, errors.New("queue: task id is required")
	}
	if title == "" {
		return nil, errors.New("queue: task title is required")
	}
	if kind == "" {
		kind = KindImplement
	}
	if !isValidKind(kind) {
		return nil, fmt.Errorf("queue: invalid kind %q (expected: %s, %s, or %s)", kind, KindResolvePR, KindFinalize, KindImplement)
	}
	if maxAttempts <= 0 {
		maxAttempts = DefaultMaxAttempts
	}

	var created Task
	err := withWriteLock(rootDir, true, func(qf *QueueFile) (bool, error) {
		for _, existing := range qf.Tasks {
			if existing.ID == id {
				return false, fmt.Errorf("queue: a task with id %q already exists", id)
			}
		}

		now := time.Now().UTC()
		created = Task{
			ID:          id,
			Title:       title,
			Kind:        kind,
			Status:      StatusPending,
			Attempts:    0,
			MaxAttempts: maxAttempts,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		qf.Tasks = append(qf.Tasks, created)
		return true, nil
	})
	if err != nil {
		return nil, err
	}

	res := created
	return &res, nil
}

// Next returns the highest-priority pending task (FIFO tie-breaker by CreatedAt).
// If claim is true, marks the task as in_progress and persists the queue.
func Next(rootDir string, claim bool) (*Task, error) {
	var selected *Task
	if !claim {
		err := withReadLock(rootDir, func(qf *QueueFile) error {
			bestIdx := selectBestPendingIndex(qf.Tasks)
			if bestIdx == -1 {
				return nil
			}
			res := qf.Tasks[bestIdx]
			selected = &res
			return nil
		})
		if err != nil {
			return nil, err
		}
		return selected, nil
	}

	err := withWriteLock(rootDir, false, func(qf *QueueFile) (bool, error) {
		bestIdx := selectBestPendingIndex(qf.Tasks)
		if bestIdx == -1 {
			return false, nil
		}
		qf.Tasks[bestIdx].Status = StatusInProgress
		qf.Tasks[bestIdx].UpdatedAt = time.Now().UTC()
		res := qf.Tasks[bestIdx]
		selected = &res
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return selected, nil
}

// MarkDone marks a task as done and persists the queue.
func MarkDone(rootDir, id string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("queue: task id is required")
	}

	var updated Task
	err := withWriteLock(rootDir, false, func(qf *QueueFile) (bool, error) {
		for i := range qf.Tasks {
			if qf.Tasks[i].ID == id {
				qf.Tasks[i].Status = StatusDone
				qf.Tasks[i].UpdatedAt = time.Now().UTC()
				updated = qf.Tasks[i]
				return true, nil
			}
		}
		return false, fmt.Errorf("queue: task %q not found", id)
	})
	if err != nil {
		return nil, err
	}

	res := updated
	return &res, nil
}

// MarkFailed records a task failure and trips the circuit breaker (blocked) once MaxAttempts is reached.
func MarkFailed(rootDir, id, reason string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("queue: task id is required")
	}

	var updated Task
	err := withWriteLock(rootDir, false, func(qf *QueueFile) (bool, error) {
		for i := range qf.Tasks {
			if qf.Tasks[i].ID == id {
				qf.Tasks[i].Attempts++
				qf.Tasks[i].LastError = strings.TrimSpace(reason)
				qf.Tasks[i].UpdatedAt = time.Now().UTC()

				maxAttempts := qf.Tasks[i].MaxAttempts
				if maxAttempts <= 0 {
					maxAttempts = DefaultMaxAttempts
				}
				if qf.Tasks[i].Attempts >= maxAttempts {
					qf.Tasks[i].Status = StatusBlocked
				} else {
					qf.Tasks[i].Status = StatusPending
				}

				updated = qf.Tasks[i]
				return true, nil
			}
		}
		return false, fmt.Errorf("queue: task %q not found", id)
	})
	if err != nil {
		return nil, err
	}

	res := updated
	return &res, nil
}

// List returns a sorted copy of the tasks (by priority and CreatedAt) and aggregated statistics.
func List(rootDir string) ([]Task, Stats, error) {
	var tasks []Task
	var stats Stats

	err := withReadLock(rootDir, func(qf *QueueFile) error {
		tasks = make([]Task, len(qf.Tasks))
		copy(tasks, qf.Tasks)

		sort.SliceStable(tasks, func(i, j int) bool {
			pi := kindPriority(tasks[i].Kind)
			pj := kindPriority(tasks[j].Kind)
			if pi != pj {
				return pi < pj
			}
			return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
		})

		stats = Stats{Total: len(tasks)}
		for _, t := range tasks {
			switch t.Status {
			case StatusPending:
				stats.Pending++
			case StatusInProgress:
				stats.InProgress++
			case StatusDone:
				stats.Done++
			case StatusBlocked:
				stats.Blocked++
			}
		}
		return nil
	})
	if err != nil {
		return nil, Stats{}, err
	}

	return tasks, stats, nil
}
