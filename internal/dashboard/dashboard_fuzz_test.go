package dashboard_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics"
)

func FuzzRenderHTML(f *testing.F) {
	f.Add("pipeline-ai", "api", "DEL-001", "TASK-001", "feat", "Sample Title")
	f.Add("", "", "", "", "", "")
	f.Add("<script>alert(1)</script>", "\x00\xff", "DEL-999", "TASK-999", "bugfix", "Special character: \n\r\t")

	f.Fuzz(func(t *testing.T, projName, projType, delivID, task, delivType, title string) {
		data := &dashboard.DashboardData{
			ProjectName: projName,
			ProjectType: projType,
			GeneratedAt: time.Now(),
			DORA: metrics.DORAMetrics{
				DeploymentFrequency: 1.0,
				DeploymentsTotal:    1,
				HookAudit: &audit.Summary{
					TotalEntries:  3,
					DenyTotal:     2,
					AllowTotal:    1,
					FilesVerified: 2,
					RotatedFiles:  1,
					ChainValid:    false,
					ChainError:    title,
					ByAgent:       map[string]int{projName: 2},
					ByPath:        map[string]int{delivID: 2},
					ByReason:      map[string]int{task: 2},
					FalsePositiveCandidates: []audit.Candidate{
						{AgentType: projName, TargetPath: delivID, Count: 2},
					},
				},
			},
			Pillars: []dashboard.PillarInfo{
				{Name: "Fuzz Pillar", Description: "Desc", Status: "Active"},
			},
			Skills: []dashboard.SkillInfo{
				{Name: "skill-fuzz", Description: "Desc"},
			},
			Deliveries: []dashboard.DeliverySummary{
				{
					ID:     delivID,
					Task:   task,
					Title:  title,
					Type:   delivType,
					Date:   "2026-10-28",
					Status: "merged",
				},
			},
		}

		// Rendering must never panic and must auto-escape script injection payloads.
		html, err := dashboard.RenderHTML(data)
		if err != nil {
			t.Fatalf("RenderHTML returned error: %v", err)
		}
		if strings.Contains(html, "<script>alert(1)</script>") {
			t.Fatalf("SEC-05 unescaped script payload rendered in HTML")
		}
	})
}
