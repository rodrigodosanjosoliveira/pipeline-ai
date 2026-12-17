package scaffold

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

func TestScaffoldDesktop(t *testing.T) {
	dir := t.TempDir()

	opts := Options{
		Name:      "test-desktop-app",
		Type:      "desktop",
		Database:  "postgres",
		Module:    "github.com/test/desktop-app",
		TargetDir: dir,
		InitGit:   false,
	}

	if err := Scaffold(opts); err != nil {
		t.Fatalf("Scaffold failed: %v", err)
	}

	// 1. Validate .pipeline-ai.json via internal/config
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if cfg.ProjectType != "desktop" {
		t.Errorf("expected project_type desktop, got %s", cfg.ProjectType)
	}

	// 2. Validate go.mod
	goModBytes, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatalf("go.mod not found: %v", err)
	}
	goMod := string(goModBytes)
	if !strings.Contains(goMod, "module github.com/test/desktop-app") {
		t.Errorf("go.mod does not contain expected module: %s", goMod)
	}
	if !strings.Contains(goMod, "pipeline-hook") {
		t.Errorf("go.mod does not contain tool directive for pipeline-hook: %s", goMod)
	}

	// 3. Validate required files
	expectedFiles := []string{
		"main.go",
		"Taskfile.yml",
		".gitignore",
		".githooks/pre-push",
		".agents/hooks.json",
		".agents/rules/invariants.md",
		".agents/rules/handoff-contract.md",
		".agents/rules/orchestration.md",
		".agents/skills/pm-triage/SKILL.md",
		".agents/skills/pr-resolver/SKILL.md",
		".agents/skills/release-ops/SKILL.md",
		".agents/skills/dev-implementation/SKILL.md",
		".agents/skills/data-model/SKILL.md",
		".agents/skills/migration-reviewer/SKILL.md",
		".agents/skills/query-performance/SKILL.md",
		".agents/skills/context-loader/SKILL.md",
		"docs-ai/DECISIONS.md",
		"docs-ai/01-GLOBAL-INVARIANTS.md",
		"docs-ai/03-MODULE-QUICK-MAP.md",
		"docs-ai/deliveries/INDEX.md",
		"docs-ai/deliveries/_template/report.md",
		"AGENTS.md",
		"GEMINI.md",
	}

	for _, f := range expectedFiles {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("expected file %s does not exist: %v", f, err)
		}
	}

	// 4. Validate placeholder substitution
	agentsDoc, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("failed to read AGENTS.md: %v", err)
	}
	if strings.Contains(string(agentsDoc), "{{PROJECT_NAME}}") {
		t.Errorf("AGENTS.md still contains placeholder {{PROJECT_NAME}}")
	}
	if !strings.Contains(string(agentsDoc), "test-desktop-app") {
		t.Errorf("AGENTS.md does not contain interpolated project name")
	}
	if !strings.Contains(string(agentsDoc), "PostgreSQL") {
		t.Errorf("AGENTS.md does not contain PostgreSQL database")
	}
}

func TestScaffoldAPI(t *testing.T) {
	dir := t.TempDir()

	opts := Options{
		Name:      "test-api-svc",
		Type:      "api",
		Database:  "mongo",
		Module:    "github.com/test/api-svc",
		TargetDir: dir,
		InitGit:   false,
	}

	if err := Scaffold(opts); err != nil {
		t.Fatalf("Scaffold failed: %v", err)
	}

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if cfg.ProjectType != "api" {
		t.Errorf("expected project_type api, got %s", cfg.ProjectType)
	}

	expectedFiles := []string{
		"cmd/api/main.go",
		"Taskfile.yml",
		"migrations",
		".agents/skills/pm-triage/SKILL.md",
		"AGENTS.md",
	}

	for _, f := range expectedFiles {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("expected file %s does not exist: %v", f, err)
		}
	}

	agentsDoc, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(string(agentsDoc), "MongoDB") {
		t.Errorf("AGENTS.md does not contain interpolated MongoDB")
	}

	for _, a := range cfg.EditorAgents {
		if a == "query-performance" {
			t.Errorf("query-performance must not appear in editor_agents for the api template (it is an analysis/review agent, D-04)")
		}
	}
}

func TestTemplateAPIEditorAgents(t *testing.T) {
	data, err := templateFS.ReadFile("templates/pipeline-ai.api.json")
	if err != nil {
		t.Fatalf("failed to read templates/pipeline-ai.api.json: %v", err)
	}
	var tmpl struct {
		EditorAgents []string `json:"editor_agents"`
	}
	if err := json.Unmarshal(data, &tmpl); err != nil {
		t.Fatalf("failed to parse templates/pipeline-ai.api.json: %v", err)
	}
	for _, a := range tmpl.EditorAgents {
		if a == "query-performance" {
			t.Errorf("templates/pipeline-ai.api.json contains query-performance in editor_agents, but it is an analysis/review agent (D-04)")
		}
	}
}

func TestScaffoldCLI(t *testing.T) {
	dir := t.TempDir()

	opts := Options{
		Name:      "test-cli-tool",
		Type:      "cli",
		Database:  "postgres",
		Module:    "github.com/test/cli-tool",
		TargetDir: dir,
		InitGit:   false,
	}

	if err := Scaffold(opts); err != nil {
		t.Fatalf("Scaffold failed: %v", err)
	}

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if cfg.ProjectType != "cli" {
		t.Errorf("expected project_type cli, got %s", cfg.ProjectType)
	}

	expectedFiles := []string{
		"cmd/test-cli-tool/main.go",
		"Taskfile.yml",
		".pipeline-ai.json",
		".agents/skills/pm-triage/SKILL.md",
		"AGENTS.md",
		"GEMINI.md",
		"docs-ai/01-GLOBAL-INVARIANTS.md",
	}

	for _, f := range expectedFiles {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("expected file %s does not exist: %v", f, err)
		}
	}

	frontendDir := filepath.Join(dir, "frontend")
	if _, err := os.Stat(frontendDir); !os.IsNotExist(err) {
		t.Errorf("cli project should not contain frontend/ directory: %v", err)
	}

	agentsDoc, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("failed to read AGENTS.md: %v", err)
	}
	if !strings.Contains(string(agentsDoc), "**Format:** cli") {
		t.Errorf("AGENTS.md does not contain interpolated cli format: %s", string(agentsDoc))
	}
	if strings.Contains(string(agentsDoc), "frontend/src") {
		t.Errorf("CLI project AGENTS.md should not reference frontend/src")
	}
}

func TestScaffoldCLIAliasTUI(t *testing.T) {
	opts := Options{
		Name: "test-tui-app",
		Type: "tui",
	}
	if err := opts.Normalize(); err != nil {
		t.Fatalf("Normalize() failed for 'tui' alias: %v", err)
	}
	if opts.Type != "cli" {
		t.Errorf("expected normalized type 'cli', got %s", opts.Type)
	}
}

func TestScaffoldValidation(t *testing.T) {
	tests := []struct {
		name    string
		opts    Options
		wantErr bool
	}{
		{
			name:    "missing name",
			opts:    Options{Type: "desktop"},
			wantErr: true,
		},
		{
			name:    "invalid type",
			opts:    Options{Name: "app", Type: "mobile"},
			wantErr: true,
		},
		{
			name:    "valid desktop",
			opts:    Options{Name: "app", Type: "desktop"},
			wantErr: false,
		},
		{
			name:    "valid cli",
			opts:    Options{Name: "app", Type: "cli"},
			wantErr: false,
		},
		{
			name:    "valid tui alias",
			opts:    Options{Name: "app", Type: "tui"},
			wantErr: false,
		},
		{
			name:    "malicious double relative path traversal name",
			opts:    Options{Name: "../../escape", Type: "desktop"},
			wantErr: true,
		},
		{
			name:    "malicious single relative path traversal name",
			opts:    Options{Name: "../escape", Type: "desktop"},
			wantErr: true,
		},
		{
			name:    "name with slash",
			opts:    Options{Name: "foo/bar", Type: "desktop"},
			wantErr: true,
		},
		{
			name:    "name with absolute path",
			opts:    Options{Name: "/tmp/abs", Type: "desktop"},
			wantErr: true,
		},
		{
			name:    "name with at-sign special character",
			opts:    Options{Name: "test@name", Type: "desktop"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.opts.Normalize()
			if (err != nil) != tt.wantErr {
				t.Errorf("Normalize() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestScaffoldInvalidProjectNames(t *testing.T) {
	tests := []struct {
		name        string
		projectName string
	}{
		{name: "double relative path traversal", projectName: "../../escape"},
		{name: "single relative path traversal", projectName: "../escape"},
		{name: "subdirectory with slash", projectName: "foo/bar"},
		{name: "unix absolute path", projectName: "/tmp/abs"},
		{name: "at-sign special character", projectName: "test@name"},
		{name: "space special character", projectName: "test project"},
		{name: "single dot", projectName: "."},
		{name: "double dot", projectName: ".."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			targetDir := filepath.Join(dir, "target")
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}

			opts := Options{
				Name:      tt.projectName,
				Type:      "cli",
				TargetDir: targetDir,
			}

			err := Scaffold(opts)
			if err == nil {
				t.Fatalf("Scaffold(%q) should have rejected invalid/malicious name with a descriptive error, got nil", tt.projectName)
			}

			// Verify no files were created outside targetDir (in parent dir)
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				t.Fatalf("ReadDir failed: %v", readErr)
			}
			for _, entry := range entries {
				if entry.Name() != "target" {
					t.Errorf("file or directory %q created outside TargetDir for malicious name %q", entry.Name(), tt.projectName)
				}
			}
		})
	}
}

func TestScaffoldWithGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found in PATH")
	}

	dir := t.TempDir()
	opts := Options{
		Name:      "test-git-app",
		Type:      "desktop",
		TargetDir: dir,
		InitGit:   true,
	}

	if err := Scaffold(opts); err != nil {
		t.Fatalf("Scaffold failed: %v", err)
	}

	gitDir := filepath.Join(dir, ".git")
	if info, err := os.Stat(gitDir); err != nil || !info.IsDir() {
		t.Fatalf("expected .git directory to be created: %v", err)
	}
}

func TestSecurityShiftLeftTemplates(t *testing.T) {
	tests := []struct {
		name        string
		filePath    string
		mustContain []string
	}{
		{
			name:     "handoff-contract formally defines SECURITY_REQUIREMENTS gated by SECURITY: yes",
			filePath: "templates/agents/rules/handoff-contract.md",
			mustContain: []string{
				"SECURITY_REQUIREMENTS",
				"SECURITY: yes",
			},
		},
		{
			name:     "architecture-guardrails instructs threat modeling and SECURITY_REQUIREMENTS in handoff",
			filePath: "templates/agents/skills/architecture-guardrails/SKILL.md",
			mustContain: []string{
				"SECURITY_REQUIREMENTS",
				"SECURITY: yes",
				"threat",
			},
		},
		{
			name:     "test-writer instructs adversarial and negative tests for SECURITY_REQUIREMENTS",
			filePath: "templates/agents/skills/test-writer/SKILL.md",
			mustContain: []string{
				"SECURITY_REQUIREMENTS",
				"adversarial",
			},
		},
		{
			name:     "security-review instructs cross-audit against PRE SECURITY_REQUIREMENTS",
			filePath: "templates/agents/skills/security-review/SKILL.md",
			mustContain: []string{
				"SECURITY_REQUIREMENTS",
			},
		},
		{
			name:     "DECISIONS.md documents D-13 with bidirectional PRE and POST model",
			filePath: "templates/docs-ai/DECISIONS.md",
			mustContain: []string{
				"D-13",
				"bidirectional",
			},
		},
		{
			name:     "03-MODULE-QUICK-MAP.md reflects security in PRE and POST",
			filePath: "templates/docs-ai/03-MODULE-QUICK-MAP.md",
			mustContain: []string{
				"SECURITY_REQUIREMENTS",
			},
		},
		{
			name:     "AGENTS.md.tmpl reflects execution flow with PRE and POST security",
			filePath: "templates/AGENTS.md.tmpl",
			mustContain: []string{
				"SECURITY_REQUIREMENTS",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := templateFS.ReadFile(tt.filePath)
			if err != nil {
				t.Fatalf("failed to read embedded file %s: %v", tt.filePath, err)
			}
			content := string(data)
			for _, exp := range tt.mustContain {
				if !strings.Contains(strings.ToLower(content), strings.ToLower(exp)) {
					t.Errorf("template %s does not contain %q", tt.filePath, exp)
				}
			}
		})
	}
}

func TestPlanInitAndPlanSync_DryRunReadOnly(t *testing.T) {
	t.Run("PlanInit in empty directory has no side effects", func(t *testing.T) {
		tmpDir := t.TempDir()

		plan, err := PlanInit(Options{
			Name:      "app-dry",
			Type:      "api",
			Database:  "PostgreSQL",
			TargetDir: tmpDir,
			InitGit:   false,
		})
		if err != nil {
			t.Fatalf("PlanInit() returned unexpected error: %v", err)
		}
		if !plan.DryRun {
			t.Errorf("plan.DryRun = false, want true")
		}
		if plan.Total != len(plan.Entries) {
			t.Errorf("plan.Total = %d, but len(plan.Entries) = %d", plan.Total, len(plan.Entries))
		}
		if plan.Total <= 0 {
			t.Fatalf("plan.Total = %d, want > 0", plan.Total)
		}
		for _, e := range plan.Entries {
			if e.Action != "create" {
				t.Errorf("entry %q has Action = %q, want %q in empty directory", e.Path, e.Action, "create")
			}
		}

		entries, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatalf("os.ReadDir(%s) failed: %v", tmpDir, err)
		}
		if len(entries) != 0 {
			t.Errorf("PlanInit created %d items on disk, want 0 (read-only)", len(entries))
		}
	})

	t.Run("PlanSync classifies overwrite and create without modifying disk", func(t *testing.T) {
		tmpDir := t.TempDir()
		hooksPath := filepath.Join(tmpDir, ".agents", "hooks.json")
		if err := os.MkdirAll(filepath.Dir(hooksPath), 0o755); err != nil {
			t.Fatalf("mkdir failed: %v", err)
		}
		sentinel := `{"sentinel":true}`
		if err := os.WriteFile(hooksPath, []byte(sentinel), 0o644); err != nil {
			t.Fatalf("write failed: %v", err)
		}

		plan, err := PlanSync(tmpDir)
		if err != nil {
			t.Fatalf("PlanSync() returned unexpected error: %v", err)
		}
		if !plan.DryRun {
			t.Errorf("plan.DryRun = false, want true")
		}
		if plan.Total != len(plan.Entries) {
			t.Errorf("plan.Total = %d, but len(plan.Entries) = %d", plan.Total, len(plan.Entries))
		}
		if plan.Total <= 0 {
			t.Fatalf("plan.Total = %d, want > 0", plan.Total)
		}

		var foundHooks bool
		var createCount int
		for _, e := range plan.Entries {
			normalized := filepath.ToSlash(e.Path)
			if normalized == ".agents/hooks.json" {
				foundHooks = true
				if e.Action != "overwrite" {
					t.Errorf("entry .agents/hooks.json has Action = %q, want %q", e.Action, "overwrite")
				}
			} else {
				if e.Action != "create" {
					t.Errorf("entry %q has Action = %q, want %q", e.Path, e.Action, "create")
				}
				createCount++
			}
		}
		if !foundHooks {
			t.Errorf("entry .agents/hooks.json not found in plan.Entries")
		}
		if createCount == 0 {
			t.Errorf("expected at least one entry with Action == 'create' besides .agents/hooks.json")
		}

		got, err := os.ReadFile(hooksPath)
		if err != nil {
			t.Fatalf("failed to re-read %s: %v", hooksPath, err)
		}
		if string(got) != sentinel {
			t.Errorf("PlanSync modified %s on disk: got %q, want %q", hooksPath, string(got), sentinel)
		}
	})
}

func TestScaffoldGeneratesClaudeMD(t *testing.T) {
	dir := t.TempDir()
	opts := Options{
		Name:      "test-claude-md",
		Type:      "api",
		Database:  "postgres",
		Module:    "github.com/test/claude-md",
		TargetDir: dir,
		InitGit:   false,
	}

	plan, err := PlanInit(opts)
	if err != nil {
		t.Fatalf("PlanInit() returned unexpected error: %v", err)
	}

	var foundClaudeMD bool
	for _, e := range plan.Entries {
		if filepath.ToSlash(e.Path) == "CLAUDE.md" {
			foundClaudeMD = true
			if e.Action != "create" {
				t.Errorf("entry CLAUDE.md has Action = %q, want %q", e.Action, "create")
			}
			break
		}
	}
	if !foundClaudeMD {
		t.Errorf("CLAUDE.md not found in PlanInit plan.Entries")
	}

	if err := Scaffold(opts); err != nil {
		t.Fatalf("Scaffold() returned unexpected error: %v", err)
	}

	claudePath := filepath.Join(dir, "CLAUDE.md")
	data, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatalf("CLAUDE.md was not created at %s: %v", claudePath, err)
	}
	if !strings.Contains(string(data), "AGENTS.md") {
		t.Errorf("CLAUDE.md does not reference AGENTS.md: %q", string(data))
	}
}
