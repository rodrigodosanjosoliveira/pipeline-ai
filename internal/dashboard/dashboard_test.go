package dashboard_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics"
)

func setupTestWorkspace(t *testing.T) string {
	t.Helper()
	tmpDir := t.TempDir()

	// Create .pipeline-ai.json
	cfgJSON := `{
		"version": 1,
		"project_type": "api",
		"protected_paths": ["internal/", "cmd/"],
		"editor_agents": ["dev-implementation", "test-writer"],
		"enabled_modules": ["release-ops"]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgJSON), 0644); err != nil {
		t.Fatalf("failed to create .pipeline-ai.json: %v", err)
	}

	// Create metrics directory and metrics.json
	stateDir := filepath.Join(tmpDir, ".pipeline-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		t.Fatalf("failed to create .pipeline-state: %v", err)
	}
	now := time.Now()
	mStore := metrics.NewStore(tmpDir)
	_ = mStore.RecordEvent(metrics.Event{
		Type:       metrics.EventDeployment,
		DeliveryID: "DEL-001",
		Timestamp:  now.Add(-2 * time.Hour),
		Success:    true,
	})
	_ = mStore.RecordEvent(metrics.Event{
		Type:       metrics.EventDeployment,
		DeliveryID: "DEL-002",
		Timestamp:  now.Add(-1 * time.Hour),
		Success:    false,
	})
	_ = mStore.RecordEvent(metrics.Event{
		Type:       metrics.EventRestore,
		DeliveryID: "DEL-002",
		Timestamp:  now.Add(-30 * time.Minute),
		Duration:   30 * time.Minute,
		Success:    true,
	})
	_ = metrics.RecordSemanticEval(tmpDir, "DEL-002", "noul", 35*time.Millisecond, true, 0.94)
	_ = metrics.RecordSemanticEval(tmpDir, "DEL-002", "choice", 45*time.Millisecond, true, 0.88)
	_ = metrics.RecordSemanticEval(tmpDir, "DEL-002", "score", 55*time.Millisecond, false, 0.60)

	// Create docs-ai/deliveries/INDEX.md
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatalf("failed to create docs-ai/deliveries: %v", err)
	}
	indexContent := `# Deliveries Index

| ID | Task | Title | Type | Date | Status |
|---|---|---|---|---|---|
| DEL-002 | TASK-002 | Critical fix in semantic sensor | bugfix | 2026-10-28 | merged |
| DEL-001 | TASK-001 | DORA telemetry implementation | feat | 2026-10-27 | merged |
`
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatalf("failed to create INDEX.md: %v", err)
	}

	// Create Go file with a tracked deliberate shortcut
	srcDir := filepath.Join(tmpDir, "internal", "store")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatalf("failed to create internal/store: %v", err)
	}
	goFile := `package store

// shortcut: local JSON storage | upgrade: migrate to SQLite when > 50MB
type Store struct{}
`
	if err := os.WriteFile(filepath.Join(srcDir, "store.go"), []byte(goFile), 0644); err != nil {
		t.Fatalf("failed to create store.go: %v", err)
	}

	return tmpDir
}

func TestCollectDashboardData(t *testing.T) {
	tests := []struct {
		name      string
		setupFn   func(t *testing.T) string
		wantErr   bool
		checkData func(t *testing.T, data *dashboard.DashboardData)
	}{
		{
			name:    "complete workspace with metrics and INDEX.md",
			setupFn: setupTestWorkspace,
			wantErr: false,
			checkData: func(t *testing.T, data *dashboard.DashboardData) {
				if data == nil {
					t.Fatalf("expected non-nil DashboardData")
				}
				if len(data.Deliveries) != 2 {
					t.Errorf("len(Deliveries) = %d, want 2", len(data.Deliveries))
				}
				if data.Deliveries[0].ID != "DEL-002" {
					t.Errorf("Deliveries[0].ID = %q, want DEL-002", data.Deliveries[0].ID)
				}
				if len(data.Pillars) < 4 {
					t.Errorf("len(Pillars) = %d, want at least 4", len(data.Pillars))
				}
				if len(data.Skills) == 0 {
					t.Errorf("expected populated skills pipeline")
				}
				if data.DORA.DeploymentsTotal != 2 {
					t.Errorf("DORA.DeploymentsTotal = %d, want 2", data.DORA.DeploymentsTotal)
				}
				if data.DORA.Semantic.TotalEvaluations != 3 {
					t.Errorf("DORA.Semantic.TotalEvaluations = %d, want 3", data.DORA.Semantic.TotalEvaluations)
				}
				if data.DORA.Semantic.ApprovedTotal != 2 || data.DORA.Semantic.RejectedTotal != 1 {
					t.Errorf("DORA.Semantic Approved/Rejected = %d/%d, want 2/1", data.DORA.Semantic.ApprovedTotal, data.DORA.Semantic.RejectedTotal)
				}
				if data.DORA.Semantic.ByMode["noul"] != 1 || data.DORA.Semantic.ByMode["choice"] != 1 || data.DORA.Semantic.ByMode["score"] != 1 {
					t.Errorf("unexpected DORA.Semantic.ByMode: %v", data.DORA.Semantic.ByMode)
				}
				if data.Shortcuts.Total != 1 || len(data.Shortcuts.Items) != 1 {
					t.Errorf("Shortcuts.Total = %d, len(Items) = %d, want 1/1", data.Shortcuts.Total, len(data.Shortcuts.Items))
				} else {
					item := data.Shortcuts.Items[0]
					if item.Limit != "local JSON storage" || item.UpgradeTrigger != "migrate to SQLite when > 50MB" {
						t.Errorf("unexpected Shortcuts.Items[0]: %+v", item)
					}
				}
			},
		},
		{
			name: "workspace without metrics.json",
			setupFn: func(t *testing.T) string {
				dir := t.TempDir()
				delivDir := filepath.Join(dir, "docs-ai", "deliveries")
				_ = os.MkdirAll(delivDir, 0755)
				_ = os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte("| ID | Task | Title | Type | Date | Status |\n|---|---|---|---|---|---|\n| DEL-001 | TASK-001 | Demo | feat | 2026-10-28 | draft |\n"), 0644)
				return dir
			},
			wantErr: false,
			checkData: func(t *testing.T, data *dashboard.DashboardData) {
				if data == nil {
					t.Fatalf("expected non-nil DashboardData")
				}
				if len(data.Deliveries) != 1 {
					t.Errorf("len(Deliveries) = %d, want 1", len(data.Deliveries))
				}
				if data.DORA.DeploymentsTotal != 0 {
					t.Errorf("DORA.DeploymentsTotal = %d, want 0", data.DORA.DeploymentsTotal)
				}
			},
		},
		{
			name: "workspace without INDEX.md",
			setupFn: func(t *testing.T) string {
				dir := t.TempDir()
				stateDir := filepath.Join(dir, ".pipeline-state")
				_ = os.MkdirAll(stateDir, 0755)
				return dir
			},
			wantErr: false,
			checkData: func(t *testing.T, data *dashboard.DashboardData) {
				if data == nil {
					t.Fatalf("expected non-nil DashboardData")
				}
				if len(data.Deliveries) != 0 {
					t.Errorf("len(Deliveries) = %d, want 0", len(data.Deliveries))
				}
			},
		},
		{
			name: "empty clean workspace (empty temporary directory)",
			setupFn: func(t *testing.T) string {
				return t.TempDir()
			},
			wantErr: false,
			checkData: func(t *testing.T, data *dashboard.DashboardData) {
				if data == nil {
					t.Fatalf("expected non-nil DashboardData even in an empty directory")
				}
				if len(data.Deliveries) != 0 {
					t.Errorf("len(Deliveries) = %d, want 0", len(data.Deliveries))
				}
				if len(data.Pillars) < 4 {
					t.Errorf("len(Pillars) = %d, want 4 default pillars", len(data.Pillars))
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.setupFn(t)
			data, err := dashboard.CollectDashboardData(dir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("CollectDashboardData() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && tt.checkData != nil {
				tt.checkData(t, data)
			}
		})
	}
}

func TestRenderHTML(t *testing.T) {
	tests := []struct {
		name         string
		data         *dashboard.DashboardData
		wantErr      bool
		wantContains []string
	}{
		{
			name: "render complete dashboard with metrics and deliveries",
			data: &dashboard.DashboardData{
				ProjectName: "pipeline-ai",
				ProjectType: "api",
				GeneratedAt: time.Date(2026, 10, 28, 14, 0, 0, 0, time.UTC),
				DORA: metrics.DORAMetrics{
					DeploymentFrequency: 1.5,
					DeploymentsTotal:    3,
					LeadTimeForChanges:  45 * time.Minute,
					ChangeFailureRate:   33.3,
					FailedDeployments:   1,
					TimeToRestore:       15 * time.Minute,
					RestoresTotal:       1,
					Semantic: metrics.SemanticSummary{
						TotalEvaluations:  6,
						ApprovedTotal:     5,
						RejectedTotal:     1,
						ApprovalRate:      83.3333,
						AverageConfidence: 0.915,
						AverageDuration:   42 * time.Millisecond,
						ByMode: map[string]int{
							"noul":   3,
							"choice": 2,
							"score":  1,
						},
					},
				},
				Pillars: []dashboard.PillarInfo{
					{Name: "PreToolUse Fail-Closed", Description: "Deterministic blocking of direct edits", Status: "Active"},
					{Name: "Global Invariants", Description: "Go 1.24+, stdlib testing, zero CGO desktop", Status: "Active"},
					{Name: "Deterministic Gates", Description: "Integrated doctor/sensor validation suite", Status: "Active"},
					{Name: "Traceability and Security", Description: "Handoff contracts and shift-left security", Status: "Active"},
				},
				Skills: []dashboard.SkillInfo{
					{Name: "pm-triage", Description: "Entry point and classification"},
					{Name: "architecture-guardrails", Description: "Architecture boundaries"},
					{Name: "test-writer", Description: "Red-phase tests"},
					{Name: "dev-implementation", Description: "Green-phase implementation"},
				},
				Deliveries: []dashboard.DeliverySummary{
					{
						ID:     "DEL-022",
						Task:   "TASK-022",
						Title:  "Interactive HTML engineering dashboard",
						Type:   "feat",
						Date:   "2026-10-28",
						Status: "draft",
					},
				},
				Shortcuts: debt.Summary{
					Total: 1,
					Items: []debt.ShortcutItem{
						{
							File:           "internal/store/store.go",
							Line:           3,
							Limit:          "local JSON storage",
							UpgradeTrigger: "migrate to SQLite when > 50MB",
						},
					},
				},
				TotalDeploys: 3,
			},
			wantErr: false,
			wantContains: []string{
				"<!DOCTYPE html>",
				`<html lang="en" class="dark">`,
				"tailwindcss",
				"pipeline-ai",
				"Deployment Frequency",
				"Lead Time for Changes",
				"Change Failure Rate",
				"Time to Restore",
				"PreToolUse Fail-Closed",
				"Global Invariants",
				"Deterministic Gates",
				"Traceability and Security",
				"pm-triage",
				"test-writer",
				"dev-implementation",
				"DEL-022",
				"TASK-022",
				"Interactive HTML engineering dashboard",
				"draft",
				"Calibrated Semantic Sensor",
				"83.3%",
				"91.5%",
				"noul",
				"choice",
				"score",
				"internal/store/store.go",
				"local JSON storage",
				"migrate to SQLite when &gt; 50MB",
			},
		},
		{
			name: "graceful rendering with empty data (clean placeholders)",
			data: &dashboard.DashboardData{
				ProjectName: "new-project",
				ProjectType: "desktop",
				Deliveries:  []dashboard.DeliverySummary{},
			},
			wantErr: false,
			wantContains: []string{
				"<!DOCTYPE html>",
				`<html lang="en" class="dark">`,
				"tailwindcss",
				"new-project",
			},
		},
		{
			name:    "error when data is nil",
			data:    nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html, err := dashboard.RenderHTML(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("RenderHTML() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				for _, expected := range tt.wantContains {
					if !strings.Contains(html, expected) {
						t.Errorf("rendered HTML does not contain %q", expected)
					}
				}
			}
		})
	}
}

func TestRenderHTMLSemanticBreakdown(t *testing.T) {
	tests := []struct {
		name            string
		semantic        metrics.SemanticSummary
		wantContains    []string
		wantNotContains []string
		wantOrder       [][2]string
	}{
		{
			name: "provider and model breakdown sorted by descending count",
			semantic: metrics.SemanticSummary{
				TotalEvaluations: 10,
				ApprovedTotal:    9,
				RejectedTotal:    1,
				ByProvider: map[string]int{
					"ollama": 2,
					"gemini": 8,
				},
				ByModel: map[string]int{
					"llama3.2":          2,
					"gemini-4-hydrogen": 8,
				},
			},
			wantContains: []string{
				"Distribution by Provider",
				"Distribution by Model",
				"gemini",
				"ollama",
				"gemini-4-hydrogen",
				"llama3.2",
				"8",
				"2",
			},
			wantOrder: [][2]string{
				{"gemini", "ollama"},
				{"gemini-4-hydrogen", "llama3.2"},
			},
		},
		{
			name: "deterministic alphabetical tie-breaker when counts are equal",
			semantic: metrics.SemanticSummary{
				TotalEvaluations: 4,
				ByProvider: map[string]int{
					"ollama": 2,
					"gemini": 2,
				},
				ByModel: map[string]int{
					"llama3.2":          2,
					"gemini-4-hydrogen": 2,
				},
			},
			wantContains: []string{
				"Distribution by Provider",
				"Distribution by Model",
			},
			wantOrder: [][2]string{
				{"gemini", "ollama"},
				{"gemini-4-hydrogen", "llama3.2"},
			},
		},
		{
			name: "clean fallback when ByProvider and ByModel are empty or nil",
			semantic: metrics.SemanticSummary{
				TotalEvaluations: 0,
				ByProvider:       nil,
				ByModel:          map[string]int{},
			},
			wantContains: []string{
				"Distribution by Provider",
				"Distribution by Model",
				"No providers recorded",
				"No models recorded",
			},
		},
		{
			name: "safe HTML escaping for provider and model names with XSS payload",
			semantic: metrics.SemanticSummary{
				TotalEvaluations: 2,
				ByProvider: map[string]int{
					"<script>alert(1)</script>": 1,
				},
				ByModel: map[string]int{
					"<script>alert('model')</script>": 1,
				},
			},
			wantContains: []string{
				"&lt;script&gt;alert(1)&lt;/script&gt;",
				"&lt;script&gt;alert(&#39;model&#39;)&lt;/script&gt;",
			},
			wantNotContains: []string{
				"<script>alert(1)</script>",
				"<script>alert('model')</script>",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := &dashboard.DashboardData{
				ProjectName: "pipeline-ai",
				ProjectType: "api",
				GeneratedAt: time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC),
				DORA: metrics.DORAMetrics{
					Semantic: tt.semantic,
				},
			}

			html, err := dashboard.RenderHTML(data)
			if err != nil {
				t.Fatalf("RenderHTML() returned unexpected error: %v", err)
			}

			for _, expected := range tt.wantContains {
				if !strings.Contains(html, expected) {
					t.Errorf("rendered HTML does not contain %q", expected)
				}
			}

			for _, forbidden := range tt.wantNotContains {
				if strings.Contains(html, forbidden) {
					t.Errorf("rendered HTML contains unescaped payload %q", forbidden)
				}
			}

			for _, pair := range tt.wantOrder {
				idxFirst := strings.Index(html, pair[0])
				idxSecond := strings.Index(html, pair[1])
				if idxFirst == -1 || idxSecond == -1 {
					t.Errorf("could not verify order between %q (idx=%d) and %q (idx=%d)", pair[0], idxFirst, pair[1], idxSecond)
					continue
				}
				if idxFirst >= idxSecond {
					t.Errorf("expected %q (idx=%d) before %q (idx=%d) in HTML", pair[0], idxFirst, pair[1], idxSecond)
				}
			}
		})
	}
}
