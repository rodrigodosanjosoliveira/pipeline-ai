package plugin_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin"
)

func TestValidateManifest(t *testing.T) {
	validManifest := plugin.Manifest{
		Name:        "pipeline-ai",
		Description: "Deterministic governance for multi-agent AI pipelines",
		DisplayName: "Pipeline AI",
		Version:     "0.9.0",
		SuggestedPrompts: []string{
			"Start a new delivery with pm-triage",
			"Validate delivery before opening a PR",
		},
		Repository: "https://github.com/rodrigodosanjosoliveira/pipeline-ai",
	}

	validJSON, err := json.Marshal(validManifest)
	if err != nil {
		t.Fatalf("failed to marshal valid manifest: %v", err)
	}

	makeJSONWithModifier := func(modify func(m *plugin.Manifest)) []byte {
		m := validManifest
		modify(&m)
		data, _ := json.Marshal(m)
		return data
	}

	tests := []struct {
		name    string
		data    []byte
		wantErr bool
		errMsg  string
	}{
		{
			name:    "complete valid manifest with 2 prompts",
			data:    validJSON,
			wantErr: false,
		},
		{
			name: "valid manifest with empty suggestedPrompts",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.SuggestedPrompts = []string{}
			}),
			wantErr: false,
		},
		{
			name: "valid manifest with maximum 3 suggestedPrompts",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.SuggestedPrompts = []string{"prompt 1", "prompt 2", "prompt 3"}
			}),
			wantErr: false,
		},
		{
			name: "invalid when suggestedPrompts exceeds 3 items",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.SuggestedPrompts = []string{"p1", "p2", "p3", "p4"}
			}),
			wantErr: true,
			errMsg:  "suggestedPrompts",
		},
		{
			name: "invalid when name field is empty",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.Name = ""
			}),
			wantErr: true,
			errMsg:  "name",
		},
		{
			name: "invalid when name field contains only whitespace",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.Name = "   "
			}),
			wantErr: true,
			errMsg:  "name",
		},
		{
			name: "invalid when description field is empty",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.Description = ""
			}),
			wantErr: true,
			errMsg:  "description",
		},
		{
			name: "invalid when displayName field is empty",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.DisplayName = ""
			}),
			wantErr: true,
			errMsg:  "displayName",
		},
		{
			name: "invalid when version field is empty",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.Version = ""
			}),
			wantErr: true,
			errMsg:  "version",
		},
		{
			name: "invalid when repository field is empty",
			data: makeJSONWithModifier(func(m *plugin.Manifest) {
				m.Repository = ""
			}),
			wantErr: true,
			errMsg:  "repository",
		},
		{
			name:    "malformed JSON",
			data:    []byte(`{"name": "test", "description": `),
			wantErr: true,
		},
		{
			name:    "empty payload",
			data:    []byte(""),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := plugin.ValidateManifest(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateManifest() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr {
				if tt.errMsg != "" && !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.errMsg)) {
					t.Errorf("ValidateManifest() error = %q, want it to contain %q", err.Error(), tt.errMsg)
				}
				return
			}
			if m == nil {
				t.Fatalf("ValidateManifest() returned nil manifest for valid input")
			}
			if m.Name != "pipeline-ai" {
				t.Errorf("manifest.Name = %q, want %q", m.Name, "pipeline-ai")
			}
		})
	}
}

func FuzzValidateManifest(f *testing.F) {
	// Initial valid seed
	validManifest := plugin.Manifest{
		Name:             "pipeline-ai",
		Description:      "Deterministic governance for multi-agent AI pipelines",
		DisplayName:      "Pipeline AI",
		Version:          "0.9.0",
		SuggestedPrompts: []string{"prompt 1", "prompt 2"},
		Repository:       "https://github.com/rodrigodosanjosoliveira/pipeline-ai",
	}
	validJSON, _ := json.Marshal(validManifest)
	f.Add(validJSON)

	// Edge-case seeds
	f.Add([]byte("{}"))
	f.Add([]byte(`{"name": "", "version": "1.0.0"}`))
	f.Add([]byte(`{"suggestedPrompts": ["1", "2", "3", "4"]}`))
	f.Add([]byte(`invalid json text string`))
	f.Add([]byte(""))

	f.Fuzz(func(t *testing.T, data []byte) {
		// The validator must never panic on arbitrary input
		_, _ = plugin.ValidateManifest(data)
	})
}

// setupValidBundle creates a complete, valid bundle structure in a temporary directory.
func setupValidBundle(t *testing.T) string {
	t.Helper()
	bundleDir := t.TempDir()

	// 1. plugin.json
	manifest := plugin.Manifest{
		Name:             "pipeline-ai",
		Description:      "Governance kit",
		DisplayName:      "Pipeline AI",
		Version:          "0.9.0",
		SuggestedPrompts: []string{"Start delivery"},
		Repository:       "https://github.com/rodrigodosanjosoliveira/pipeline-ai",
	}
	mData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("failed to marshal manifest json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "plugin.json"), mData, 0644); err != nil {
		t.Fatalf("failed to write plugin.json: %v", err)
	}

	// 2. rules/AGENTS.md
	rulesDir := filepath.Join(bundleDir, "rules")
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		t.Fatalf("failed to create rules directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rulesDir, "AGENTS.md"), []byte("# Bundle rules\n"), 0644); err != nil {
		t.Fatalf("failed to write AGENTS.md: %v", err)
	}

	// 3. mcp_config.json
	if err := os.WriteFile(filepath.Join(bundleDir, "mcp_config.json"), []byte(`{"mcpServers":{}}`), 0644); err != nil {
		t.Fatalf("failed to write mcp_config.json: %v", err)
	}

	// 4. hooks.json
	if err := os.WriteFile(filepath.Join(bundleDir, "hooks.json"), []byte(`{"hooks":{}}`), 0644); err != nil {
		t.Fatalf("failed to write hooks.json: %v", err)
	}

	// 5. skills/ catalog with at least 1 skill containing SKILL.md
	skillDir := filepath.Join(bundleDir, "skills", "pm-triage")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatalf("failed to create skill directory: %v", err)
	}
	skillContent := "---\nname: pm-triage\ndescription: Task triage\n---\n# PM Triage\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillContent), 0644); err != nil {
		t.Fatalf("failed to write SKILL.md: %v", err)
	}

	return bundleDir
}

func TestVerifyBundle(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T) string
		wantErr bool
		errMsg  string
	}{
		{
			name: "complete valid bundle",
			setup: func(t *testing.T) string {
				return setupValidBundle(t)
			},
			wantErr: false,
		},
		{
			name: "bundle missing plugin.json",
			setup: func(t *testing.T) string {
				dir := setupValidBundle(t)
				_ = os.Remove(filepath.Join(dir, "plugin.json"))
				return dir
			},
			wantErr: true,
			errMsg:  "plugin.json",
		},
		{
			name: "bundle missing rules/AGENTS.md",
			setup: func(t *testing.T) string {
				dir := setupValidBundle(t)
				_ = os.Remove(filepath.Join(dir, "rules", "AGENTS.md"))
				return dir
			},
			wantErr: true,
			errMsg:  "AGENTS.md",
		},
		{
			name: "bundle missing mcp_config.json",
			setup: func(t *testing.T) string {
				dir := setupValidBundle(t)
				_ = os.Remove(filepath.Join(dir, "mcp_config.json"))
				return dir
			},
			wantErr: true,
			errMsg:  "mcp_config.json",
		},
		{
			name: "bundle missing hooks.json",
			setup: func(t *testing.T) string {
				dir := setupValidBundle(t)
				_ = os.Remove(filepath.Join(dir, "hooks.json"))
				return dir
			},
			wantErr: true,
			errMsg:  "hooks.json",
		},
		{
			name: "bundle missing skills catalog",
			setup: func(t *testing.T) string {
				dir := setupValidBundle(t)
				_ = os.RemoveAll(filepath.Join(dir, "skills"))
				return dir
			},
			wantErr: true,
			errMsg:  "skills",
		},
		{
			name: "bundle with empty skills directory",
			setup: func(t *testing.T) string {
				dir := setupValidBundle(t)
				_ = os.RemoveAll(filepath.Join(dir, "skills"))
				_ = os.Mkdir(filepath.Join(dir, "skills"), 0755)
				return dir
			},
			wantErr: true,
			errMsg:  "skills",
		},
		{
			name: "bundle pointing to nonexistent directory",
			setup: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "nonexistent-dir")
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bundleDir := tt.setup(t)
			err := plugin.VerifyBundle(bundleDir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("VerifyBundle() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errMsg != "" {
				if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.errMsg)) {
					t.Errorf("VerifyBundle() error = %q, want it to contain %q", err.Error(), tt.errMsg)
				}
			}
		})
	}
}

func TestInstallToDir(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T) (srcDir, targetDir string)
		verify  func(t *testing.T, srcDir, targetDir string)
		wantErr bool
	}{
		{
			name: "full installation into clean directory",
			setup: func(t *testing.T) (string, string) {
				src := setupValidBundle(t)
				target := filepath.Join(t.TempDir(), "installed-plugin")
				return src, target
			},
			verify: func(t *testing.T, srcDir, targetDir string) {
				// Verify essential files installed in target
				requiredFiles := []string{
					"plugin.json",
					filepath.Join("rules", "AGENTS.md"),
					"mcp_config.json",
					"hooks.json",
					filepath.Join("skills", "pm-triage", "SKILL.md"),
				}
				for _, rf := range requiredFiles {
					p := filepath.Join(targetDir, rf)
					info, err := os.Stat(p)
					if err != nil {
						t.Errorf("required file not installed: %s (error: %v)", rf, err)
						continue
					}
					if info.IsDir() {
						t.Errorf("expected file, got directory: %s", rf)
					}
				}

				// Compare plugin.json contents
				srcContent, _ := os.ReadFile(filepath.Join(srcDir, "plugin.json"))
				targetContent, _ := os.ReadFile(filepath.Join(targetDir, "plugin.json"))
				if string(srcContent) != string(targetContent) {
					t.Errorf("plugin.json contents differ between src and target")
				}
			},
			wantErr: false,
		},
		{
			name: "idempotent installation into existing directory with files",
			setup: func(t *testing.T) (string, string) {
				src := setupValidBundle(t)
				target := filepath.Join(t.TempDir(), "idempotent-plugin")
				// First installation
				if err := plugin.InstallToDir(src, target); err != nil {
					t.Fatalf("first InstallToDir call failed: %v", err)
				}
				return src, target
			},
			verify: func(t *testing.T, srcDir, targetDir string) {
				// After second installation (executed by test), files must remain intact
				manifestPath := filepath.Join(targetDir, "plugin.json")
				if _, err := os.Stat(manifestPath); err != nil {
					t.Fatalf("plugin.json missing after idempotent install: %v", err)
				}
			},
			wantErr: false,
		},
		{
			name: "nonexistent source must return error",
			setup: func(t *testing.T) (string, string) {
				return filepath.Join(t.TempDir(), "nonexistent-src"), filepath.Join(t.TempDir(), "target")
			},
			verify:  nil,
			wantErr: true,
		},
		{
			name: "corrupted/incomplete source bundle must return error",
			setup: func(t *testing.T) (string, string) {
				src := setupValidBundle(t)
				_ = os.Remove(filepath.Join(src, "plugin.json"))
				target := filepath.Join(t.TempDir(), "target")
				return src, target
			},
			verify:  nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srcDir, targetDir := tt.setup(t)
			err := plugin.InstallToDir(srcDir, targetDir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("InstallToDir() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && tt.verify != nil {
				tt.verify(t, srcDir, targetDir)
			}
		})
	}
}

func TestOfficialPluginBundleVersion(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "plugin", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", manifestPath, err)
	}
	m, err := plugin.ValidateManifest(data)
	if err != nil {
		t.Fatalf("ValidateManifest(%s) returned error: %v", manifestPath, err)
	}
	if m.Version != "0.16.0" {
		t.Errorf("plugin/plugin.json Version = %q, want %q", m.Version, "0.16.0")
	}
}

func TestPlanInstallToDir_DryRunReadOnly(t *testing.T) {
	srcDir := filepath.Join("..", "..", "plugin")
	targetDir := filepath.Join(t.TempDir(), "plugin-dry-target")

	plan, err := plugin.PlanInstallToDir(srcDir, targetDir)
	if err != nil {
		t.Fatalf("PlanInstallToDir(%s, %s) returned unexpected error: %v", srcDir, targetDir, err)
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
			t.Errorf("entry %q has Action = %q, want %q", e.Path, e.Action, "create")
		}
	}

	if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
		t.Errorf("PlanInstallToDir created targetDir %s on disk (err = %v), expected it not to exist", targetDir, err)
	}
}
