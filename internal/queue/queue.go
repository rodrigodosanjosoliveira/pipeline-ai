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

// Task representa uma tarefa na fila local de execução de agentes.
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

// Stats consolida contadores por status da fila.
type Stats struct {
	Total      int `json:"total"`
	Pending    int `json:"pending"`
	InProgress int `json:"in_progress"`
	Done       int `json:"done"`
	Blocked    int `json:"blocked"`
}

// QueueFile representa o formato persistido em .pipeline-state/queue.json.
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
		return nil, fmt.Errorf("queue: erro ao ler %s: %w", path, err)
	}

	var qf QueueFile
	if err := json.Unmarshal(data, &qf); err != nil {
		return nil, fmt.Errorf("queue: erro ao decodificar %s: %w", path, err)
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
		return fmt.Errorf("queue: erro ao criar diretório %s: %w", stateDir, err)
	}

	if qf.Version == 0 {
		qf.Version = 1
	}
	if qf.Tasks == nil {
		qf.Tasks = []Task{}
	}

	data, err := json.MarshalIndent(qf, "", "  ")
	if err != nil {
		return fmt.Errorf("queue: erro ao serializar fila: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(stateDir, "queue-*.tmp")
	if err != nil {
		return fmt.Errorf("queue: erro ao criar arquivo temporário: %w", err)
	}
	tmpPath := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("queue: erro ao gravar arquivo temporário: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("queue: erro ao fechar arquivo temporário: %w", err)
	}

	targetPath := queueFilePath(rootDir)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("queue: erro ao substituir %s: %w", targetPath, err)
	}
	return nil
}

// Add adiciona uma nova tarefa à fila persistida.
func Add(rootDir, id, title, kind string, maxAttempts int) (*Task, error) {
	id = strings.TrimSpace(id)
	title = strings.TrimSpace(title)
	kind = strings.TrimSpace(kind)

	if id == "" {
		return nil, errors.New("queue: id da tarefa é obrigatório")
	}
	if title == "" {
		return nil, errors.New("queue: title da tarefa é obrigatório")
	}
	if kind == "" {
		kind = KindImplement
	}
	if !isValidKind(kind) {
		return nil, fmt.Errorf("queue: kind inválido %q (esperado: %s, %s ou %s)", kind, KindResolvePR, KindFinalize, KindImplement)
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
			return nil, fmt.Errorf("queue: já existe uma tarefa com id %q", id)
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

// Next retorna a próxima tarefa pendente de maior prioridade (desempate FIFO por CreatedAt).
// Se claim for true, marca a tarefa como in_progress e persiste a fila.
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

// MarkDone marca uma tarefa como concluída e persiste a fila.
func MarkDone(rootDir, id string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("queue: id da tarefa é obrigatório")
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

	return nil, fmt.Errorf("queue: tarefa %q não encontrada", id)
}

// MarkFailed registra uma falha na tarefa e aciona o circuit breaker (blocked) ao atingir MaxAttempts.
func MarkFailed(rootDir, id, reason string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("queue: id da tarefa é obrigatório")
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

	return nil, fmt.Errorf("queue: tarefa %q não encontrada", id)
}

// List retorna uma cópia ordenada das tarefas (por prioridade e CreatedAt) e estatísticas consolidadas.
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
