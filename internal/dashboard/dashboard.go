// Package dashboard collects metrics, delivery history, and pipeline-ai governance data
// to generate an interactive, self-contained, responsive HTML dashboard.
package dashboard

import (
	"bytes"
	"errors"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics"
)

var (
	ErrNotImplemented = errors.New("not implemented")
	ErrNilData        = errors.New("dashboard data cannot be nil")
)

// DeliverySummary represents a row in the dashboard deliveries table.
type DeliverySummary struct {
	ID     string `json:"id"`
	Task   string `json:"task"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Date   string `json:"date"`
	Status string `json:"status"`
}

// PillarInfo summarizes one of the 4 governance pillars of the pipeline-ai architecture.
type PillarInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// SkillInfo summarizes a skill in the pipeline workflow.
type SkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Optional    bool   `json:"optional"`
}

// BreakdownItem represents a sorted distribution item (e.g., by provider or model).
type BreakdownItem struct {
	Name    string  `json:"name"`
	Count   int     `json:"count"`
	Percent float64 `json:"percent"`
}

func sortedBreakdown(m map[string]int) []BreakdownItem {
	if len(m) == 0 {
		return []BreakdownItem{}
	}
	total := 0
	for _, count := range m {
		if count > 0 {
			total += count
		}
	}
	items := make([]BreakdownItem, 0, len(m))
	for name, count := range m {
		pct := 0.0
		if total > 0 && count > 0 {
			pct = float64(count) * 100.0 / float64(total)
			if pct < 0.0 {
				pct = 0.0
			} else if pct > 100.0 {
				pct = 100.0
			}
		}
		items = append(items, BreakdownItem{
			Name:    name,
			Count:   count,
			Percent: pct,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Name < items[j].Name
	})
	return items
}

// DashboardData aggregates all information required to render the HTML dashboard.
type DashboardData struct {
	ProjectName  string              `json:"project_name"`
	ProjectType  string              `json:"project_type"`
	GeneratedAt  time.Time           `json:"generated_at"`
	DORA         metrics.DORAMetrics `json:"dora"`
	Pillars      []PillarInfo        `json:"pillars"`
	Skills       []SkillInfo         `json:"skills"`
	Deliveries   []DeliverySummary   `json:"deliveries"`
	Shortcuts    debt.Summary        `json:"shortcuts"`
	TotalDeploys int                 `json:"total_deploys"`
}

// CollectDashboardData collects metrics, deliveries, and configuration data starting from rootDir.
func CollectDashboardData(rootDir string) (*DashboardData, error) {
	if rootDir == "" {
		rootDir = "."
	}

	projectName := resolveProjectName(rootDir)
	projectType := "api"

	cfg, _ := config.Load(rootDir)
	if cfg != nil && cfg.ProjectType != "" {
		projectType = cfg.ProjectType
	}

	// 1. DORA metrics
	dora := metrics.DORAMetrics{}
	if d, err := metrics.GetDORA(rootDir); err == nil && d != nil {
		dora = *d
	}

	// 2. Deliveries recorded in INDEX.md
	deliveries := loadDeliveries(rootDir, cfg)

	// 3. Governance pillars
	pillars := defaultPillars()

	// 4. Pipeline skills catalog
	skills := defaultSkills()

	// 5. Tracked deliberate shortcuts (Shortcuts / Debt Ledger)
	shortcuts := debt.Summary{Total: 0, Items: []debt.ShortcutItem{}}
	if s, err := debt.ScanDir(rootDir); err == nil && s != nil {
		shortcuts = *s
	}

	return &DashboardData{
		ProjectName:  projectName,
		ProjectType:  projectType,
		GeneratedAt:  time.Now(),
		DORA:         dora,
		Pillars:      pillars,
		Skills:       skills,
		Deliveries:   deliveries,
		Shortcuts:    shortcuts,
		TotalDeploys: dora.DeploymentsTotal,
	}, nil
}

func resolveProjectName(rootDir string) string {
	goModPath := filepath.Join(rootDir, "go.mod")
	if data, err := os.ReadFile(goModPath); err == nil {
		lines := strings.Split(string(data), "\n")
		for _, l := range lines {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "module ") {
				mod := strings.TrimSpace(strings.TrimPrefix(l, "module"))
				if mod != "" {
					return filepath.Base(mod)
				}
			}
		}
	}
	base := filepath.Base(rootDir)
	if base == "." || base == "/" || base == "" {
		return "pipeline-ai"
	}
	return base
}

func defaultPillars() []PillarInfo {
	return []PillarInfo{
		{
			Name:        "PreToolUse Fail-Closed",
			Description: "Deterministic blocking of direct edits without an authorized agent",
			Status:      "Active",
		},
		{
			Name:        "Global Invariants",
			Description: "Go 1.24+, stdlib testing, zero CGO for desktop, and strict governance",
			Status:      "Active",
		},
		{
			Name:        "Deterministic Gates",
			Description: "Integrated validation suite with doctor, sensor, and pipeline runner",
			Status:      "Active",
		},
		{
			Name:        "Traceability and Security",
			Description: "Traceable handoff contracts and shift-left security in PRE and POST stages",
			Status:      "Active",
		},
	}
}

func defaultSkills() []SkillInfo {
	return []SkillInfo{
		{Name: "pm-triage", Description: "Entry point, triage, and scope definition", Optional: false},
		{Name: "architecture-guardrails", Description: "Architecture boundaries and security requirements", Optional: false},
		{Name: "data-model", Description: "Data modeling and relational/NoSQL schemas", Optional: true},
		{Name: "test-writer", Description: "Automated Red-phase tests before implementation", Optional: false},
		{Name: "dev-implementation", Description: "Green-phase implementation strictly within scope", Optional: false},
		{Name: "code-reviewer", Description: "Static code review and quality contracts", Optional: false},
		{Name: "migration-reviewer", Description: "Database migration DDL script review", Optional: true},
		{Name: "query-performance", Description: "Query performance and index analysis", Optional: true},
		{Name: "security-review", Description: "Shift-left security surface audit", Optional: false},
		{Name: "supply-chain-review", Description: "External dependency and go.mod audit", Optional: false},
		{Name: "qa-validation", Description: "Behavioral validation and gate execution", Optional: false},
		{Name: "release-ops", Description: "Semantic versioning and operational packaging", Optional: true},
		{Name: "agent-auditor", Description: "Handoff quality and compliance audit", Optional: true},
		{Name: "context-loader", Description: "On-demand context loading and documentation synthesis", Optional: true},
		{Name: "docs-update", Description: "Documentation updates and delivery report generation", Optional: false},
		{Name: "git-delivery", Description: "Branch, commit, and Pull Request formalization", Optional: false},
	}
}

func loadDeliveries(rootDir string, cfg *config.Config) []DeliverySummary {
	deliveries := []DeliverySummary{}

	indexPath := filepath.Join(rootDir, "docs-ai", "deliveries", "INDEX.md")
	if cfg != nil && cfg.IndexFile != "" {
		cand := filepath.Join(rootDir, filepath.FromSlash(cfg.IndexFile))
		if _, err := os.Stat(cand); err == nil {
			indexPath = cand
		}
	}

	data, err := os.ReadFile(indexPath)
	if err != nil {
		return deliveries
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		rawParts := strings.Split(line, "|")
		var parts []string
		for _, p := range rawParts {
			p = strings.TrimSpace(p)
			if p != "" {
				parts = append(parts, p)
			}
		}
		if len(parts) < 3 {
			continue
		}
		if strings.EqualFold(parts[0], "ID") || strings.Contains(parts[0], "---") || strings.Contains(parts[1], "---") {
			continue
		}
		if !strings.HasPrefix(parts[0], "DEL-") {
			continue
		}

		item := DeliverySummary{
			ID:    parts[0],
			Task:  parts[1],
			Title: parts[2],
		}
		if len(parts) == 4 {
			item.Status = parts[3]
		} else if len(parts) == 5 {
			item.Type = parts[3]
			item.Status = parts[4]
		} else if len(parts) >= 6 {
			item.Type = parts[3]
			item.Date = parts[4]
			item.Status = parts[5]
		}

		deliveries = append(deliveries, item)
	}

	return deliveries
}

const dashboardHTMLTemplate = `<!DOCTYPE html>
<html lang="en" class="dark">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Pipeline-AI Engineering Dashboard - {{.ProjectName}}</title>
  <script src="https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js"></script>
</head>
<body class="bg-slate-950 text-slate-100 min-h-screen font-sans antialiased">
  <header class="border-b border-slate-800 bg-slate-900/60 backdrop-blur sticky top-0 z-50">
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-4 flex flex-wrap items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <div class="h-10 w-10 rounded-xl bg-indigo-600 flex items-center justify-center font-black text-xl text-white shadow-lg shadow-indigo-500/30">
          π
        </div>
        <div>
          <div class="flex items-center gap-2">
            <h1 class="text-xl font-bold tracking-tight text-white">{{.ProjectName}}</h1>
            <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold uppercase tracking-wider bg-indigo-500/10 text-indigo-400 border border-indigo-500/20">
              {{.ProjectType}}
            </span>
          </div>
          <p class="text-xs text-slate-400">Engineering Governance and Metrics Dashboard</p>
        </div>
      </div>
      <div class="flex items-center gap-4 text-xs text-slate-400">
        <div>
          Total Deploys: <span class="font-semibold text-slate-200">{{.TotalDeploys}}</span>
        </div>
        <div class="border-l border-slate-800 pl-4">
          Generated at: <span class="font-mono text-slate-300">{{.GeneratedAt.Format "2006-01-02 15:04:05 UTC"}}</span>
        </div>
      </div>
    </div>
  </header>

  <main class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8 space-y-8">
    <!-- Tab Navigation -->
    <div class="border-b border-slate-800 flex gap-2">
      <button id="btn-tab-dora" onclick="showTab('tab-dora')" class="tab-btn px-4 py-2 text-sm font-medium rounded-t-lg bg-indigo-600 text-white transition-colors">
        DORA Metrics
      </button>
      <button id="btn-tab-pipeline" onclick="showTab('tab-pipeline')" class="tab-btn px-4 py-2 text-sm font-medium rounded-t-lg text-slate-400 hover:text-slate-200 hover:bg-slate-900 transition-colors">
        Skills Pipeline
      </button>
      <button id="btn-tab-deliveries" onclick="showTab('tab-deliveries')" class="tab-btn px-4 py-2 text-sm font-medium rounded-t-lg text-slate-400 hover:text-slate-200 hover:bg-slate-900 transition-colors">
        Recent Deliveries ({{len .Deliveries}})
      </button>
      <button id="btn-tab-pillars" onclick="showTab('tab-pillars')" class="tab-btn px-4 py-2 text-sm font-medium rounded-t-lg text-slate-400 hover:text-slate-200 hover:bg-slate-900 transition-colors">
        Governance Pillars
      </button>
    </div>

    <!-- Tab 1: DORA Metrics -->
    <section id="tab-dora" class="tab-content space-y-6">
      <div>
        <h2 class="text-lg font-bold text-white">Four Key DORA Metrics (DevOps Research and Assessment)</h2>
        <p class="text-sm text-slate-400">Objective indicators of delivery velocity and operational stability.</p>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <!-- Deployment Frequency -->
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Deployment Frequency</span>
            <span class="px-2 py-0.5 text-xs rounded bg-blue-500/10 text-blue-400 border border-blue-500/20 font-medium">Cadence</span>
          </div>
          <div class="text-2xl font-black text-white">
            {{printf "%.2f" .DORA.DeploymentFrequency}} <span class="text-sm font-normal text-slate-400">deploys/day</span>
          </div>
          <p class="text-xs text-slate-400">Total of {{.DORA.DeploymentsTotal}} deploys in window</p>
        </div>

        <!-- Lead Time for Changes -->
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Lead Time for Changes</span>
            <span class="px-2 py-0.5 text-xs rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20 font-medium">Velocity</span>
          </div>
          <div class="text-2xl font-black text-white">
            {{if eq .DORA.LeadTimeForChanges 0}}0s{{else}}{{.DORA.LeadTimeForChanges}}{{end}}
          </div>
          <p class="text-xs text-slate-400">Average cycle time per delivery</p>
        </div>

        <!-- Change Failure Rate -->
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Change Failure Rate</span>
            <span class="px-2 py-0.5 text-xs rounded bg-amber-500/10 text-amber-400 border border-amber-500/20 font-medium">Stability</span>
          </div>
          <div class="text-2xl font-black text-white">
            {{printf "%.1f" .DORA.ChangeFailureRate}}%
          </div>
          <p class="text-xs text-slate-400">{{.DORA.FailedDeployments}} recorded failures</p>
        </div>

        <!-- Time to Restore -->
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Time to Restore</span>
            <span class="px-2 py-0.5 text-xs rounded bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 font-medium">Recovery</span>
          </div>
          <div class="text-2xl font-black text-white">
            {{if eq .DORA.TimeToRestore 0}}0s{{else}}{{.DORA.TimeToRestore}}{{end}}
          </div>
          <p class="text-xs text-slate-400">{{.DORA.RestoresTotal}} restores completed</p>
        </div>
      </div>

      <!-- Calibrated Semantic Sensor (System 1 / Jev) -->
      <div class="pt-4 border-t border-slate-800/80 space-y-4">
        <div>
          <h3 class="text-base font-bold text-white">Calibrated Semantic Sensor (System 1 / Jev)</h3>
          <p class="text-xs text-slate-400">Telemetry for semantic evaluations executed in noul, choice, and score modes.</p>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          <!-- Total Evaluations -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Total Evaluations</span>
              <span class="px-2 py-0.5 text-xs rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20 font-medium">Volume</span>
            </div>
            <div class="text-2xl font-black text-white">
              {{.DORA.Semantic.TotalEvaluations}}
            </div>
            <p class="text-xs text-slate-400">{{.DORA.Semantic.ApprovedTotal}} approved • {{.DORA.Semantic.RejectedTotal}} rejected</p>
          </div>

          <!-- Approval Rate -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Approval Rate</span>
              <span class="px-2 py-0.5 text-xs rounded bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 font-medium">Accuracy</span>
            </div>
            <div class="text-2xl font-black text-white">
              {{printf "%.1f" .DORA.Semantic.ApprovalRate}}%
            </div>
            <p class="text-xs text-slate-400">Compliance against configured threshold</p>
          </div>

          <!-- Average Confidence -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Average Confidence</span>
              <span class="px-2 py-0.5 text-xs rounded bg-purple-500/10 text-purple-400 border border-purple-500/20 font-medium">Calibration</span>
            </div>
            <div class="text-2xl font-black text-white">
              {{printf "%.1f" (mul100 .DORA.Semantic.AverageConfidence)}}%
            </div>
            <p class="text-xs text-slate-400">Average latency: {{if eq .DORA.Semantic.AverageDuration 0}}0s{{else}}{{.DORA.Semantic.AverageDuration}}{{end}}</p>
          </div>

          <!-- Distribution by Mode -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Distribution by Mode</span>
              <span class="px-2 py-0.5 text-xs rounded bg-blue-500/10 text-blue-400 border border-blue-500/20 font-medium">Modes</span>
            </div>
            <div class="flex items-center gap-3 text-sm font-mono text-slate-200 pt-1">
              <span>noul: <strong>{{modeCount .DORA.Semantic.ByMode "noul"}}</strong></span>
              <span>choice: <strong>{{modeCount .DORA.Semantic.ByMode "choice"}}</strong></span>
              <span>score: <strong>{{modeCount .DORA.Semantic.ByMode "score"}}</strong></span>
            </div>
            <p class="text-xs text-slate-400">Cumulative count by primitive</p>
          </div>
        </div>

        <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <!-- Distribution by Provider -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Distribution by Provider</span>
              <span class="px-2 py-0.5 text-xs rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20 font-medium">Providers</span>
            </div>
            {{$providers := sortedBreakdown .DORA.Semantic.ByProvider}}
            {{if $providers}}
            <div class="space-y-3">
              {{range $providers}}
              <div class="space-y-1">
                <div class="flex items-center justify-between text-xs">
                  <span class="font-mono font-medium text-slate-200">{{.Name}}</span>
                  <span class="font-mono text-slate-400"><strong class="text-slate-200">{{.Count}}</strong> ({{printf "%.1f" .Percent}}%)</span>
                </div>
                <div class="w-full h-1.5 bg-slate-800 rounded-full overflow-hidden">
                  <div class="h-full bg-indigo-500 rounded-full" style="width: {{printf "%.1f" .Percent}}%"></div>
                </div>
              </div>
              {{end}}
            </div>
            {{else}}
            <p class="text-xs text-slate-500">No providers recorded</p>
            {{end}}
          </div>

          <!-- Distribution by Model -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Distribution by Model</span>
              <span class="px-2 py-0.5 text-xs rounded bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 font-medium">Models</span>
            </div>
            {{$models := sortedBreakdown .DORA.Semantic.ByModel}}
            {{if $models}}
            <div class="space-y-3">
              {{range $models}}
              <div class="space-y-1">
                <div class="flex items-center justify-between text-xs">
                  <span class="font-mono font-medium text-slate-200">{{.Name}}</span>
                  <span class="font-mono text-slate-400"><strong class="text-slate-200">{{.Count}}</strong> ({{printf "%.1f" .Percent}}%)</span>
                </div>
                <div class="w-full h-1.5 bg-slate-800 rounded-full overflow-hidden">
                  <div class="h-full bg-emerald-500 rounded-full" style="width: {{printf "%.1f" .Percent}}%"></div>
                </div>
              </div>
              {{end}}
            </div>
            {{else}}
            <p class="text-xs text-slate-500">No models recorded</p>
            {{end}}
          </div>
        </div>
      </div>

      <!-- PreToolUse Hook Audit Log -->
      <div class="pt-4 border-t border-slate-800/80 space-y-4">
        <div class="flex items-center justify-between">
          <div>
            <h3 class="text-base font-bold text-white">PreToolUse Hook Audit Log</h3>
            <p class="text-xs text-slate-400">Tamper-evident SHA-256 hash-chained decision log across active and rotated audit files.</p>
          </div>
          {{if .DORA.HookAudit}}
            {{if .DORA.HookAudit.ChainValid}}
            <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold uppercase tracking-wider bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
              VALID
            </span>
            {{else}}
            <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold uppercase tracking-wider bg-rose-500/10 text-rose-400 border border-rose-500/20">
              TAMPERED
            </span>
            {{end}}
          {{end}}
        </div>

        {{if .DORA.HookAudit}}
        {{if .DORA.HookAudit.ChainError}}
        <div class="bg-rose-950/50 border border-rose-500/30 rounded-xl p-4 text-xs text-rose-200 font-mono">
          <span class="font-semibold text-rose-400">Chain Error:</span> {{.DORA.HookAudit.ChainError}}
        </div>
        {{end}}

        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Chain Integrity</span>
              <span class="px-2 py-0.5 text-xs rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20 font-medium">SHA-256</span>
            </div>
            <div class="text-2xl font-black {{if .DORA.HookAudit.ChainValid}}text-emerald-400{{else}}text-rose-400{{end}}">
              {{if .DORA.HookAudit.ChainValid}}VALID{{else}}TAMPERED{{end}}
            </div>
            <p class="text-xs text-slate-400">{{if gt .DORA.HookAudit.RotatedFiles 0}}{{.DORA.HookAudit.FilesVerified}} files verified ({{.DORA.HookAudit.RotatedFiles}} rotated){{else}}{{.DORA.HookAudit.FilesVerified}} file(s) verified{{end}}</p>
          </div>

          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Total Entries</span>
              <span class="px-2 py-0.5 text-xs rounded bg-blue-500/10 text-blue-400 border border-blue-500/20 font-medium">Volume</span>
            </div>
            <div class="text-2xl font-black text-white">
              {{.DORA.HookAudit.TotalEntries}}
            </div>
            <p class="text-xs text-slate-400">Audited PreToolUse decisions</p>
          </div>

          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Denied Edits</span>
              <span class="px-2 py-0.5 text-xs rounded bg-rose-500/10 text-rose-400 border border-rose-500/20 font-medium">Blocked</span>
            </div>
            <div class="text-2xl font-black text-white">
              {{.DORA.HookAudit.DenyTotal}}
            </div>
            <p class="text-xs text-slate-400">Blocked by governance or RBAC</p>
          </div>

          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Allowed Edits</span>
              <span class="px-2 py-0.5 text-xs rounded bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 font-medium">Permitted</span>
            </div>
            <div class="text-2xl font-black text-white">
              {{.DORA.HookAudit.AllowTotal}}
            </div>
            <p class="text-xs text-slate-400">Logged when log_allow is enabled</p>
          </div>
        </div>

        <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
          <!-- Denials by Agent -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Denials by Agent</span>
              <span class="px-2 py-0.5 text-xs rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20 font-medium">Agents</span>
            </div>
            {{$auditAgents := sortedBreakdown .DORA.HookAudit.ByAgent}}
            {{if $auditAgents}}
            <div class="space-y-3">
              {{range $auditAgents}}
              <div class="space-y-1">
                <div class="flex items-center justify-between text-xs">
                  <span class="font-mono font-medium text-slate-200">{{.Name}}</span>
                  <span class="font-mono text-slate-400"><strong class="text-slate-200">{{.Count}}</strong> ({{printf "%.1f" .Percent}}%)</span>
                </div>
                <div class="w-full h-1.5 bg-slate-800 rounded-full overflow-hidden">
                  <div class="h-full bg-indigo-500 rounded-full" style="width: {{printf "%.1f" .Percent}}%"></div>
                </div>
              </div>
              {{end}}
            </div>
            {{else}}
            <p class="text-xs text-slate-500">No agent denials recorded</p>
            {{end}}
          </div>

          <!-- Denials by Path -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Denials by Path</span>
              <span class="px-2 py-0.5 text-xs rounded bg-amber-500/10 text-amber-400 border border-amber-500/20 font-medium">Paths</span>
            </div>
            {{$auditPaths := sortedBreakdown .DORA.HookAudit.ByPath}}
            {{if $auditPaths}}
            <div class="space-y-3">
              {{range $auditPaths}}
              <div class="space-y-1">
                <div class="flex items-center justify-between text-xs">
                  <span class="font-mono font-medium text-slate-200">{{.Name}}</span>
                  <span class="font-mono text-slate-400"><strong class="text-slate-200">{{.Count}}</strong> ({{printf "%.1f" .Percent}}%)</span>
                </div>
                <div class="w-full h-1.5 bg-slate-800 rounded-full overflow-hidden">
                  <div class="h-full bg-amber-500 rounded-full" style="width: {{printf "%.1f" .Percent}}%"></div>
                </div>
              </div>
              {{end}}
            </div>
            {{else}}
            <p class="text-xs text-slate-500">No path denials recorded</p>
            {{end}}
          </div>

          <!-- Denials by Reason -->
          <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">Denials by Reason</span>
              <span class="px-2 py-0.5 text-xs rounded bg-rose-500/10 text-rose-400 border border-rose-500/20 font-medium">Reasons</span>
            </div>
            {{$auditReasons := sortedBreakdown .DORA.HookAudit.ByReason}}
            {{if $auditReasons}}
            <div class="space-y-3">
              {{range $auditReasons}}
              <div class="space-y-1">
                <div class="flex items-center justify-between text-xs">
                  <span class="font-mono font-medium text-slate-200">{{.Name}}</span>
                  <span class="font-mono text-slate-400"><strong class="text-slate-200">{{.Count}}</strong> ({{printf "%.1f" .Percent}}%)</span>
                </div>
                <div class="w-full h-1.5 bg-slate-800 rounded-full overflow-hidden">
                  <div class="h-full bg-rose-500 rounded-full" style="width: {{printf "%.1f" .Percent}}%"></div>
                </div>
              </div>
              {{end}}
            </div>
            {{else}}
            <p class="text-xs text-slate-500">No denial reasons recorded</p>
            {{end}}
          </div>
        </div>

        {{if .DORA.HookAudit.FalsePositiveCandidates}}
        <div class="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden shadow-sm">
          <div class="px-4 py-3 border-b border-slate-800 flex items-center justify-between">
            <span class="text-xs font-semibold uppercase tracking-wider text-slate-400">False-Positive Candidates</span>
            <span class="text-xs text-slate-500">Repeated denials (&gt;= 2) for same agent &amp; path</span>
          </div>
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse text-sm">
              <thead>
                <tr class="border-b border-slate-800 bg-slate-900/80 text-xs font-semibold text-slate-400 uppercase tracking-wider">
                  <th class="px-4 py-3">Agent</th>
                  <th class="px-4 py-3">Target Path</th>
                  <th class="px-4 py-3">Count</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/60">
                {{range .DORA.HookAudit.FalsePositiveCandidates}}
                <tr class="hover:bg-slate-800/40 transition-colors">
                  <td class="px-4 py-3 font-mono text-xs text-indigo-400">{{.AgentType}}</td>
                  <td class="px-4 py-3 font-mono text-xs text-slate-200">{{.TargetPath}}</td>
                  <td class="px-4 py-3 font-mono text-xs text-amber-300 font-semibold">{{.Count}}</td>
                </tr>
                {{end}}
              </tbody>
            </table>
          </div>
        </div>
        {{end}}
        {{else}}
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-4 text-xs text-slate-500">
          No PreToolUse hook audit events recorded yet.
        </div>
        {{end}}
      </div>

      <!-- Deliberate Shortcuts (Shortcuts / Debt Ledger) -->
      <div class="pt-4 border-t border-slate-800/80 space-y-4">
        <div class="flex items-center justify-between">
          <div>
            <h3 class="text-base font-bold text-white">Deliberate Shortcuts (Debt Ledger)</h3>
            <p class="text-xs text-slate-400">Inventory of intentional simplifications (// shortcut:) with known limits and upgrade triggers.</p>
          </div>
          <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold bg-amber-500/10 text-amber-400 border border-amber-500/20">
            Total: {{.Shortcuts.Total}}
          </span>
        </div>

        {{if .Shortcuts.Items}}
        <div class="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden shadow-sm">
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse text-sm">
              <thead>
                <tr class="border-b border-slate-800 bg-slate-900/80 text-xs font-semibold text-slate-400 uppercase tracking-wider">
                  <th class="px-4 py-3">File:Line</th>
                  <th class="px-4 py-3">Known Limit</th>
                  <th class="px-4 py-3">Upgrade Trigger</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-800/60">
                {{range .Shortcuts.Items}}
                <tr class="hover:bg-slate-800/40 transition-colors">
                  <td class="px-4 py-3 font-mono text-xs text-indigo-400">{{.File}}:{{.Line}}</td>
                  <td class="px-4 py-3 text-slate-200">{{.Limit}}</td>
                  <td class="px-4 py-3 text-amber-300 font-medium">{{.UpgradeTrigger}}</td>
                </tr>
                {{end}}
              </tbody>
            </table>
          </div>
        </div>
        {{else}}
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-4 text-xs text-slate-500">
          No deliberate shortcuts recorded in the source code.
        </div>
        {{end}}
      </div>
    </section>

    <!-- Tab 2: Skills Pipeline -->
    <section id="tab-pipeline" class="tab-content hidden space-y-6">
      <div>
        <h2 class="text-lg font-bold text-white">Execution Pipeline and Native Skills Catalog</h2>
        <p class="text-sm text-slate-400">Deterministic workflow with gates and automated agent transitions.</p>
      </div>

      <!-- Visual Pipeline Steps -->
      <div class="bg-slate-900 border border-slate-800 rounded-xl p-6 overflow-x-auto shadow-sm">
        <div class="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-4">Main Pipeline Flow</div>
        <div class="flex items-center gap-2 min-w-[900px]">
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">1. pm-triage</div>
            <div class="text-xs text-slate-400 mt-1">Triage &amp; Scope</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">2. architecture-guardrails</div>
            <div class="text-xs text-slate-400 mt-1">Guardrails &amp; PRE</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">3. test-writer</div>
            <div class="text-xs text-slate-400 mt-1">Red-Phase Tests</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">4. dev-implementation</div>
            <div class="text-xs text-slate-400 mt-1">Green Phase</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">5. code-reviewer</div>
            <div class="text-xs text-slate-400 mt-1">Static Review</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">6. security-review</div>
            <div class="text-xs text-slate-400 mt-1">Shift-Left Audit</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">7. qa-validation</div>
            <div class="text-xs text-slate-400 mt-1">Gate Validation</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">8. docs-update</div>
            <div class="text-xs text-slate-400 mt-1">Report &amp; Docs</div>
          </div>
          <div class="text-slate-500 font-bold">→</div>
          <div class="flex-1 bg-slate-800/80 border border-slate-700/60 rounded-lg p-3 text-center">
            <div class="text-xs font-bold text-indigo-400">9. git-delivery</div>
            <div class="text-xs text-slate-400 mt-1">Branch, Commit &amp; PR</div>
          </div>
        </div>
      </div>

      <!-- Catalog of 16 Skills -->
      <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {{range .Skills}}
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-4 shadow-sm space-y-2">
          <div class="flex items-center justify-between">
            <span class="font-mono text-sm font-semibold text-white">{{.Name}}</span>
            {{if .Optional}}
            <span class="px-2 py-0.5 text-xs rounded bg-slate-800 text-slate-400 border border-slate-700">Optional</span>
            {{else}}
            <span class="px-2 py-0.5 text-xs rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20 font-semibold">Required</span>
            {{end}}
          </div>
          <p class="text-xs text-slate-400 leading-relaxed">{{.Description}}</p>
        </div>
        {{end}}
      </div>
    </section>

    <!-- Tab 3: Recent Deliveries -->
    <section id="tab-deliveries" class="tab-content hidden space-y-6">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-lg font-bold text-white">Delivery History and Status</h2>
          <p class="text-sm text-slate-400">Formalized deliveries recorded in the pipeline index file.</p>
        </div>
      </div>

      <div class="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden shadow-sm">
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse text-sm">
            <thead>
              <tr class="border-b border-slate-800 bg-slate-900/80 text-xs font-semibold text-slate-400 uppercase tracking-wider">
                <th class="px-4 py-3">ID</th>
                <th class="px-4 py-3">Task</th>
                <th class="px-4 py-3">Title</th>
                <th class="px-4 py-3">Type</th>
                <th class="px-4 py-3">Date</th>
                <th class="px-4 py-3">Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-800/60">
              {{range .Deliveries}}
              <tr class="hover:bg-slate-800/40 transition-colors">
                <td class="px-4 py-3 font-mono font-bold text-indigo-400">{{.ID}}</td>
                <td class="px-4 py-3 font-mono text-slate-300">{{.Task}}</td>
                <td class="px-4 py-3 text-slate-200 font-medium">{{.Title}}</td>
                <td class="px-4 py-3">
                  <span class="px-2 py-0.5 rounded text-xs font-medium bg-slate-800 text-slate-300">
                    {{.Type}}
                  </span>
                </td>
                <td class="px-4 py-3 font-mono text-xs text-slate-400">{{.Date}}</td>
                <td class="px-4 py-3">
                  <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold uppercase tracking-wider
                    {{if eq .Status "merged"}}bg-emerald-500/10 text-emerald-400 border border-emerald-500/20
                    {{else if eq .Status "draft"}}bg-amber-500/10 text-amber-400 border border-amber-500/20
                    {{else}}bg-blue-500/10 text-blue-400 border border-blue-500/20{{end}}">
                    {{.Status}}
                  </span>
                </td>
              </tr>
              {{else}}
              <tr>
                <td colspan="6" class="px-4 py-8 text-center text-sm text-slate-500">
                  No deliveries recorded yet.
                </td>
              </tr>
              {{end}}
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- Tab 4: Governance Pillars -->
    <section id="tab-pillars" class="tab-content hidden space-y-6">
      <div>
        <h2 class="text-lg font-bold text-white">Four Core Governance Pillars</h2>
        <p class="text-sm text-slate-400">Safeguards ensuring hallucination-free autonomy and deterministic compliance.</p>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        {{range .Pillars}}
        <div class="bg-slate-900 border border-slate-800 rounded-xl p-5 shadow-sm space-y-2">
          <div class="flex items-center justify-between">
            <span class="font-bold text-white text-base">{{.Name}}</span>
            <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold uppercase tracking-wider bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
              {{.Status}}
            </span>
          </div>
          <p class="text-sm text-slate-400 leading-relaxed">{{.Description}}</p>
        </div>
        {{end}}
      </div>
    </section>
  </main>

  <footer class="border-t border-slate-800 bg-slate-950 py-6 text-center text-xs text-slate-500">
    pipeline-ai • Deterministic Governance Toolkit for AI Agents
  </footer>

  <script>
    function showTab(tabId) {
      document.querySelectorAll('.tab-content').forEach(el => el.classList.add('hidden'));
      document.querySelectorAll('.tab-btn').forEach(el => {
        el.classList.remove('bg-indigo-600', 'text-white');
        el.classList.add('text-slate-400', 'hover:text-slate-200', 'hover:bg-slate-900');
      });
      const activeTab = document.getElementById(tabId);
      if (activeTab) activeTab.classList.remove('hidden');
      const activeBtn = document.getElementById('btn-' + tabId);
      if (activeBtn) {
        activeBtn.classList.remove('text-slate-400', 'hover:text-slate-200', 'hover:bg-slate-900');
        activeBtn.classList.add('bg-indigo-600', 'text-white');
      }
    }
  </script>
</body>
</html>
`

var parsedTemplate = template.Must(template.New("dashboard").Funcs(template.FuncMap{
	"mul100": func(v float64) float64 {
		return v * 100.0
	},
	"modeCount": func(m map[string]int, k string) int {
		if m == nil {
			return 0
		}
		return m[k]
	},
	"sortedBreakdown": sortedBreakdown,
}).Parse(dashboardHTMLTemplate))

// RenderHTML renders the self-contained interactive HTML page with TailwindCSS from the aggregated data.
func RenderHTML(data *DashboardData) (string, error) {
	if data == nil {
		return "", ErrNilData
	}

	var buf bytes.Buffer
	if err := parsedTemplate.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// GenerateDashboardHTML is an alias for RenderHTML.
func GenerateDashboardHTML(data *DashboardData) (string, error) {
	return RenderHTML(data)
}
