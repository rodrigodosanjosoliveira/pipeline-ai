package queue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestQueuePriorityOrder(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-IMPL", "Implementar feature", KindImplement, 3); err != nil {
		t.Fatalf("Add(implement) erro inesperado: %v", err)
	}
	if _, err := Add(dir, "T-FIN", "Finalizar entrega", KindFinalize, 3); err != nil {
		t.Fatalf("Add(finalize) erro inesperado: %v", err)
	}
	if _, err := Add(dir, "T-PR", "Resolver PR #10", KindResolvePR, 3); err != nil {
		t.Fatalf("Add(resolve_pr) erro inesperado: %v", err)
	}

	steps := []struct {
		name     string
		wantID   string
		wantKind string
	}{
		{name: "primeiro resolve_pr", wantID: "T-PR", wantKind: KindResolvePR},
		{name: "segundo finalize", wantID: "T-FIN", wantKind: KindFinalize},
		{name: "terceiro implement", wantID: "T-IMPL", wantKind: KindImplement},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			got, err := Next(dir, false)
			if err != nil {
				t.Fatalf("Next() erro inesperado: %v", err)
			}
			if got == nil {
				t.Fatalf("Next() retornou nil, esperado %q", step.wantID)
			}
			if got.ID != step.wantID || got.Kind != step.wantKind {
				t.Errorf("Next() = (%q, %q), esperado (%q, %q)", got.ID, got.Kind, step.wantID, step.wantKind)
			}

			doneTask, err := MarkDone(dir, got.ID)
			if err != nil {
				t.Fatalf("MarkDone(%q) erro inesperado: %v", got.ID, err)
			}
			if doneTask.Status != StatusDone {
				t.Errorf("MarkDone(%q).Status = %q, esperado %q", got.ID, doneTask.Status, StatusDone)
			}
		})
	}

	// Após todas concluídas, Next deve retornar (nil, nil)
	got, err := Next(dir, false)
	if err != nil {
		t.Fatalf("Next() após fila vazia retornou erro: %v", err)
	}
	if got != nil {
		t.Errorf("Next() após fila vazia = %+v, esperado nil", got)
	}
}

func TestQueueClaimMarksInProgress(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-1", "Tarefa com claim", KindImplement, 3); err != nil {
		t.Fatalf("Add() erro inesperado: %v", err)
	}

	claimed, err := Next(dir, true)
	if err != nil {
		t.Fatalf("Next(claim=true) erro inesperado: %v", err)
	}
	if claimed == nil {
		t.Fatalf("Next(claim=true) retornou nil")
	}
	if claimed.Status != StatusInProgress {
		t.Errorf("claimed.Status = %q, esperado %q", claimed.Status, StatusInProgress)
	}

	// Verifica persistência em .pipeline-state/queue.json
	queuePath := filepath.Join(dir, ".pipeline-state", "queue.json")
	data, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatalf("erro ao ler %s: %v", queuePath, err)
	}

	var qf QueueFile
	if err := json.Unmarshal(data, &qf); err != nil {
		t.Fatalf("queue.json inválido: %v", err)
	}
	if len(qf.Tasks) != 1 {
		t.Fatalf("len(qf.Tasks) = %d, esperado 1", len(qf.Tasks))
	}
	if qf.Tasks[0].Status != StatusInProgress {
		t.Errorf("status persistido = %q, esperado %q", qf.Tasks[0].Status, StatusInProgress)
	}
}

func TestQueueCircuitBreaker(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-CB", "Tarefa instável", KindImplement, 2); err != nil {
		t.Fatalf("Add() erro inesperado: %v", err)
	}

	// 1ª falha: mantém pending com Attempts == 1
	t1, err := MarkFailed(dir, "T-CB", "erro transitório")
	if err != nil {
		t.Fatalf("1ª MarkFailed() erro inesperado: %v", err)
	}
	if t1.Status != StatusPending {
		t.Errorf("após 1ª falha: Status = %q, esperado %q", t1.Status, StatusPending)
	}
	if t1.Attempts != 1 {
		t.Errorf("após 1ª falha: Attempts = %d, esperado 1", t1.Attempts)
	}
	if t1.LastError != "erro transitório" {
		t.Errorf("após 1ª falha: LastError = %q, esperado %q", t1.LastError, "erro transitório")
	}

	// 2ª falha: atinge maxAttempts=2 -> blocked
	t2, err := MarkFailed(dir, "T-CB", "erro fatal")
	if err != nil {
		t.Fatalf("2ª MarkFailed() erro inesperado: %v", err)
	}
	if t2.Status != StatusBlocked {
		t.Errorf("após 2ª falha: Status = %q, esperado %q", t2.Status, StatusBlocked)
	}
	if t2.Attempts != 2 {
		t.Errorf("após 2ª falha: Attempts = %d, esperado 2", t2.Attempts)
	}
	if t2.LastError != "erro fatal" {
		t.Errorf("após 2ª falha: LastError = %q, esperado %q", t2.LastError, "erro fatal")
	}

	// Next deve ignorar tarefa blocked e retornar nil
	next, err := Next(dir, false)
	if err != nil {
		t.Fatalf("Next() após circuit breaker erro inesperado: %v", err)
	}
	if next != nil {
		t.Errorf("Next() retornou %+v, esperado nil para tarefa blocked", next)
	}
}

func TestQueueValidationAndDuplicate(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-EXISTING", "Tarefa existente", KindImplement, 3); err != nil {
		t.Fatalf("Add() inicial falhou: %v", err)
	}

	tests := []struct {
		name  string
		id    string
		title string
		kind  string
	}{
		{name: "id vazio", id: "", title: "Sem ID", kind: KindImplement},
		{name: "kind inválido", id: "T-BAD-KIND", title: "Tipo inválido", kind: "unknown_kind"},
		{name: "id duplicado", id: "T-EXISTING", title: "Duplicada", kind: KindFinalize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Add(dir, tt.id, tt.title, tt.kind, 3); err == nil {
				t.Errorf("Add(%q, %q, %q) deveria retornar erro, mas retornou nil", tt.id, tt.title, tt.kind)
			}
		})
	}
}

func TestQueueListAndStats(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-IMPL", "Implementar", KindImplement, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "T-FIN", "Finalizar", KindFinalize, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "T-PR", "Resolver PR", KindResolvePR, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "T-IMPL-2", "Implementar 2", KindImplement, 3); err != nil {
		t.Fatal(err)
	}

	// T-PR -> done
	if _, err := MarkDone(dir, "T-PR"); err != nil {
		t.Fatal(err)
	}
	// T-FIN -> in_progress (via Next claim)
	claimed, err := Next(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.ID != "T-FIN" {
		t.Fatalf("esperado claim de T-FIN, obtido %+v", claimed)
	}
	// T-IMPL -> blocked (maxAttempts = 1)
	if _, err := MarkFailed(dir, "T-IMPL", "falhou"); err != nil {
		t.Fatal(err)
	}
	// T-IMPL-2 permanece pending

	tasks, stats, err := List(dir)
	if err != nil {
		t.Fatalf("List() erro inesperado: %v", err)
	}

	if stats.Total != 4 || stats.Pending != 1 || stats.InProgress != 1 || stats.Done != 1 || stats.Blocked != 1 {
		t.Errorf("stats = %+v, esperado {Total:4 Pending:1 InProgress:1 Done:1 Blocked:1}", stats)
	}

	if len(tasks) != 4 {
		t.Fatalf("len(tasks) = %d, esperado 4", len(tasks))
	}
	// Ordenação por prioridade: resolve_pr (T-PR), finalize (T-FIN), depois implement
	if tasks[0].Kind != KindResolvePR {
		t.Errorf("tasks[0].Kind = %q, esperado %q", tasks[0].Kind, KindResolvePR)
	}
	if tasks[1].Kind != KindFinalize {
		t.Errorf("tasks[1].Kind = %q, esperado %q", tasks[1].Kind, KindFinalize)
	}
	if tasks[2].Kind != KindImplement || tasks[3].Kind != KindImplement {
		t.Errorf("tasks[2..3].Kind = (%q, %q), esperado (%q, %q)", tasks[2].Kind, tasks[3].Kind, KindImplement, KindImplement)
	}
}
