package queue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestQueuePriorityOrder(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-IMPL", "Implement feature", KindImplement, 3); err != nil {
		t.Fatalf("Add(implement) unexpected error: %v", err)
	}
	if _, err := Add(dir, "T-FIN", "Finalize delivery", KindFinalize, 3); err != nil {
		t.Fatalf("Add(finalize) unexpected error: %v", err)
	}
	if _, err := Add(dir, "T-PR", "Resolve PR #10", KindResolvePR, 3); err != nil {
		t.Fatalf("Add(resolve_pr) unexpected error: %v", err)
	}

	steps := []struct {
		name     string
		wantID   string
		wantKind string
	}{
		{name: "first resolve_pr", wantID: "T-PR", wantKind: KindResolvePR},
		{name: "second finalize", wantID: "T-FIN", wantKind: KindFinalize},
		{name: "third implement", wantID: "T-IMPL", wantKind: KindImplement},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			got, err := Next(dir, false)
			if err != nil {
				t.Fatalf("Next() unexpected error: %v", err)
			}
			if got == nil {
				t.Fatalf("Next() returned nil, want %q", step.wantID)
			}
			if got.ID != step.wantID || got.Kind != step.wantKind {
				t.Errorf("Next() = (%q, %q), want (%q, %q)", got.ID, got.Kind, step.wantID, step.wantKind)
			}

			doneTask, err := MarkDone(dir, got.ID)
			if err != nil {
				t.Fatalf("MarkDone(%q) unexpected error: %v", got.ID, err)
			}
			if doneTask.Status != StatusDone {
				t.Errorf("MarkDone(%q).Status = %q, want %q", got.ID, doneTask.Status, StatusDone)
			}
		})
	}

	// After all tasks are done, Next must return (nil, nil)
	got, err := Next(dir, false)
	if err != nil {
		t.Fatalf("Next() on empty queue returned error: %v", err)
	}
	if got != nil {
		t.Errorf("Next() on empty queue = %+v, want nil", got)
	}
}

func TestQueueClaimMarksInProgress(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-1", "Task with claim", KindImplement, 3); err != nil {
		t.Fatalf("Add() unexpected error: %v", err)
	}

	claimed, err := Next(dir, true)
	if err != nil {
		t.Fatalf("Next(claim=true) unexpected error: %v", err)
	}
	if claimed == nil {
		t.Fatalf("Next(claim=true) returned nil")
	}
	if claimed.Status != StatusInProgress {
		t.Errorf("claimed.Status = %q, want %q", claimed.Status, StatusInProgress)
	}

	// Verify persistence in .pipeline-state/queue.json
	queuePath := filepath.Join(dir, ".pipeline-state", "queue.json")
	data, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", queuePath, err)
	}

	var qf QueueFile
	if err := json.Unmarshal(data, &qf); err != nil {
		t.Fatalf("invalid queue.json: %v", err)
	}
	if len(qf.Tasks) != 1 {
		t.Fatalf("len(qf.Tasks) = %d, want 1", len(qf.Tasks))
	}
	if qf.Tasks[0].Status != StatusInProgress {
		t.Errorf("persisted status = %q, want %q", qf.Tasks[0].Status, StatusInProgress)
	}
}

func TestQueueCircuitBreaker(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-CB", "Flaky task", KindImplement, 2); err != nil {
		t.Fatalf("Add() unexpected error: %v", err)
	}

	// 1st failure: remains pending with Attempts == 1
	t1, err := MarkFailed(dir, "T-CB", "transient error")
	if err != nil {
		t.Fatalf("1st MarkFailed() unexpected error: %v", err)
	}
	if t1.Status != StatusPending {
		t.Errorf("after 1st failure: Status = %q, want %q", t1.Status, StatusPending)
	}
	if t1.Attempts != 1 {
		t.Errorf("after 1st failure: Attempts = %d, want 1", t1.Attempts)
	}
	if t1.LastError != "transient error" {
		t.Errorf("after 1st failure: LastError = %q, want %q", t1.LastError, "transient error")
	}

	// 2nd failure: reaches maxAttempts=2 -> blocked
	t2, err := MarkFailed(dir, "T-CB", "fatal error")
	if err != nil {
		t.Fatalf("2nd MarkFailed() unexpected error: %v", err)
	}
	if t2.Status != StatusBlocked {
		t.Errorf("after 2nd failure: Status = %q, want %q", t2.Status, StatusBlocked)
	}
	if t2.Attempts != 2 {
		t.Errorf("after 2nd failure: Attempts = %d, want 2", t2.Attempts)
	}
	if t2.LastError != "fatal error" {
		t.Errorf("after 2nd failure: LastError = %q, want %q", t2.LastError, "fatal error")
	}

	// Next must skip blocked task and return nil
	next, err := Next(dir, false)
	if err != nil {
		t.Fatalf("Next() after circuit breaker unexpected error: %v", err)
	}
	if next != nil {
		t.Errorf("Next() returned %+v, want nil for blocked task", next)
	}
}

func TestQueueValidationAndDuplicate(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-EXISTING", "Existing task", KindImplement, 3); err != nil {
		t.Fatalf("initial Add() failed: %v", err)
	}

	tests := []struct {
		name  string
		id    string
		title string
		kind  string
	}{
		{name: "empty id", id: "", title: "No ID", kind: KindImplement},
		{name: "invalid kind", id: "T-BAD-KIND", title: "Invalid kind", kind: "unknown_kind"},
		{name: "duplicate id", id: "T-EXISTING", title: "Duplicate", kind: KindFinalize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Add(dir, tt.id, tt.title, tt.kind, 3); err == nil {
				t.Errorf("Add(%q, %q, %q) expected error, got nil", tt.id, tt.title, tt.kind)
			}
		})
	}
}

func TestQueueListAndStats(t *testing.T) {
	dir := t.TempDir()

	if _, err := Add(dir, "T-IMPL", "Implement", KindImplement, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "T-FIN", "Finalize", KindFinalize, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "T-PR", "Resolve PR", KindResolvePR, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(dir, "T-IMPL-2", "Implement 2", KindImplement, 3); err != nil {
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
		t.Fatalf("expected claim of T-FIN, got %+v", claimed)
	}
	// T-IMPL -> blocked (maxAttempts = 1)
	if _, err := MarkFailed(dir, "T-IMPL", "failed"); err != nil {
		t.Fatal(err)
	}
	// T-IMPL-2 stays pending

	tasks, stats, err := List(dir)
	if err != nil {
		t.Fatalf("List() unexpected error: %v", err)
	}

	if stats.Total != 4 || stats.Pending != 1 || stats.InProgress != 1 || stats.Done != 1 || stats.Blocked != 1 {
		t.Errorf("stats = %+v, want {Total:4 Pending:1 InProgress:1 Done:1 Blocked:1}", stats)
	}

	if len(tasks) != 4 {
		t.Fatalf("len(tasks) = %d, want 4", len(tasks))
	}
	// Priority ordering: resolve_pr (T-PR), finalize (T-FIN), then implement
	if tasks[0].Kind != KindResolvePR {
		t.Errorf("tasks[0].Kind = %q, want %q", tasks[0].Kind, KindResolvePR)
	}
	if tasks[1].Kind != KindFinalize {
		t.Errorf("tasks[1].Kind = %q, want %q", tasks[1].Kind, KindFinalize)
	}
	if tasks[2].Kind != KindImplement || tasks[3].Kind != KindImplement {
		t.Errorf("tasks[2..3].Kind = (%q, %q), want (%q, %q)", tasks[2].Kind, tasks[3].Kind, KindImplement, KindImplement)
	}
}
