package queue

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

func queueFilePath(rootDir string) string {
	return filepath.Join(rootDir, ".pipeline-state", "queue.json")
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

func load(rootDir string) (*QueueFile, error) {
	path := queueFilePath(rootDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &QueueFile{
				Version: 1,
				Tasks:   []Task{},
			}, nil
		}
		return nil, fmt.Errorf("queue: failed to read %s: %w", path, err)
	}

	var qf QueueFile
	if err := json.Unmarshal(data, &qf); err != nil {
		return nil, fmt.Errorf("queue: failed to decode %s: %w", path, err)
	}
	if qf.Version == 0 {
		qf.Version = 1
	}
	if qf.Tasks == nil {
		qf.Tasks = []Task{}
	}
	return &qf, nil
}

func save(rootDir string, qf *QueueFile) error {
	stateDir := filepath.Join(rootDir, ".pipeline-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("queue: failed to create directory %s: %w", stateDir, err)
	}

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

	tmp, err := os.CreateTemp(stateDir, "queue-*.tmp")
	if err != nil {
		return fmt.Errorf("queue: failed to create temporary file: %w", err)
	}
	tmpPath := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("queue: failed to write temporary file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("queue: failed to close temporary file: %w", err)
	}

	targetPath := queueFilePath(rootDir)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("queue: failed to replace %s: %w", targetPath, err)
	}
	return nil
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

	qf, err := load(rootDir)
	if err != nil {
		return nil, err
	}

	for _, existing := range qf.Tasks {
		if existing.ID == id {
			return nil, fmt.Errorf("queue: a task with id %q already exists", id)
		}
	}

	now := time.Now().UTC()
	task := Task{
		ID:          id,
		Title:       title,
		Kind:        kind,
		Status:      StatusPending,
		Attempts:    0,
		MaxAttempts: maxAttempts,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	qf.Tasks = append(qf.Tasks, task)
	if err := save(rootDir, qf); err != nil {
		return nil, err
	}

	res := task
	return &res, nil
}

// Next returns the highest-priority pending task (FIFO tie-breaker by CreatedAt).
// If claim is true, marks the task as in_progress and persists the queue.
func Next(rootDir string, claim bool) (*Task, error) {
	qf, err := load(rootDir)
	if err != nil {
		return nil, err
	}

	bestIdx := -1
	for i := range qf.Tasks {
		t := qf.Tasks[i]
		if t.Status != StatusPending {
			continue
		}
		if bestIdx == -1 {
			bestIdx = i
			continue
		}
		best := qf.Tasks[bestIdx]
		pCur := kindPriority(t.Kind)
		pBest := kindPriority(best.Kind)
		if pCur < pBest || (pCur == pBest && t.CreatedAt.Before(best.CreatedAt)) {
			bestIdx = i
		}
	}

	if bestIdx == -1 {
		return nil, nil
	}

	if claim {
		qf.Tasks[bestIdx].Status = StatusInProgress
		qf.Tasks[bestIdx].UpdatedAt = time.Now().UTC()
		if err := save(rootDir, qf); err != nil {
			return nil, err
		}
	}

	res := qf.Tasks[bestIdx]
	return &res, nil
}

// MarkDone marks a task as done and persists the queue.
func MarkDone(rootDir, id string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("queue: task id is required")
	}

	qf, err := load(rootDir)
	if err != nil {
		return nil, err
	}

	for i := range qf.Tasks {
		if qf.Tasks[i].ID == id {
			qf.Tasks[i].Status = StatusDone
			qf.Tasks[i].UpdatedAt = time.Now().UTC()
			if err := save(rootDir, qf); err != nil {
				return nil, err
			}
			res := qf.Tasks[i]
			return &res, nil
		}
	}

	return nil, fmt.Errorf("queue: task %q not found", id)
}

// MarkFailed records a task failure and trips the circuit breaker (blocked) once MaxAttempts is reached.
func MarkFailed(rootDir, id, reason string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("queue: task id is required")
	}

	qf, err := load(rootDir)
	if err != nil {
		return nil, err
	}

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

			if err := save(rootDir, qf); err != nil {
				return nil, err
			}
			res := qf.Tasks[i]
			return &res, nil
		}
	}

	return nil, fmt.Errorf("queue: task %q not found", id)
}

// List returns a sorted copy of the tasks (by priority and CreatedAt) and aggregated statistics.
func List(rootDir string) ([]Task, Stats, error) {
	qf, err := load(rootDir)
	if err != nil {
		return nil, Stats{}, err
	}

	tasks := make([]Task, len(qf.Tasks))
	copy(tasks, qf.Tasks)

	sort.SliceStable(tasks, func(i, j int) bool {
		pi := kindPriority(tasks[i].Kind)
		pj := kindPriority(tasks[j].Kind)
		if pi != pj {
			return pi < pj
		}
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})

	stats := Stats{Total: len(tasks)}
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

	return tasks, stats, nil
}
