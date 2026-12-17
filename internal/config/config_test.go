package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, dir, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

const validBody = `{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": ["internal/", "cmd/", "frontend/src/"],
  "editor_agents": ["dev-implementation", "test-writer"],
  "security_surface_paths": ["internal/auth/", "go.mod"]
}`

func TestFindWalksUpToRoot(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, validBody)
	deep := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	got, err := Find(deep)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	want := filepath.Join(root, FileName)
	if got != want {
		t.Errorf("Find = %q, want %q", got, want)
	}
}

func TestFindNoConfig(t *testing.T) {
	// t.TempDir() lives under /tmp; if a .pipeline-ai.json exists above it,
	// this test is inconclusive. We check the error type rather than absolute absence.
	dir := t.TempDir()
	if _, err := Find(dir); err == nil {
		t.Skip("a " + FileName + " exists above " + dir + "; nothing to test")
	} else if err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name: "valid config",
			body: validBody,
		},
		{
			name: "valid cli config",
			body: `{"version":1,"project_type":"cli","protected_paths":["internal/","cmd/"]}`,
		},
		{
			name: "valid enabled_modules",
			body: `{"version":1,"project_type":"api","protected_paths":["internal/"],"enabled_modules":["data-model","release-ops"]}`,
		},
		{
			name:    "enabled_modules with invalid module",
			body:    `{"version":1,"project_type":"api","protected_paths":["internal/"],"enabled_modules":["nonexistent-module"]}`,
			wantErr: true,
		},
		{
			name:    "enabled_modules with empty item",
			body:    `{"version":1,"project_type":"api","protected_paths":["internal/"],"enabled_modules":[""]}`,
			wantErr: true,
		},
		{
			name:    "missing project_type",
			body:    `{"version":1,"protected_paths":["internal/"]}`,
			wantErr: true,
		},
		{
			name:    "invalid project_type",
			body:    `{"version":1,"project_type":"mobile","protected_paths":["internal/"]}`,
			wantErr: true,
		},
		{
			name:    "empty protected_paths",
			body:    `{"version":1,"project_type":"api","protected_paths":[]}`,
			wantErr: true,
		},
		{
			name:    "future version",
			body:    `{"version":99,"project_type":"api","protected_paths":["internal/"]}`,
			wantErr: true,
		},
		{
			name:    "malformed JSON",
			body:    `{"version":1,`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)
			_, err := Load(dir)
			if tt.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, validBody)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.DeliveriesDir != "docs-ai/deliveries" {
		t.Errorf("DeliveriesDir = %q", c.DeliveriesDir)
	}
	if c.BaseRef != "origin/main" {
		t.Errorf("BaseRef = %q", c.BaseRef)
	}
	if filepath.ToSlash(c.IndexFile) != "docs-ai/deliveries/INDEX.md" {
		t.Errorf("IndexFile = %q", c.IndexFile)
	}
}

func TestIsProtected(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, validBody)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"inside internal", filepath.Join(dir, "internal", "auth", "token.go"), true},
		{"inside cmd", filepath.Join(dir, "cmd", "app", "main.go"), true},
		{"inside frontend", filepath.Join(dir, "frontend", "src", "App.tsx"), true},
		{"outside protected paths", filepath.Join(dir, "docs-ai", "note.md"), false},
		{"project root", filepath.Join(dir, "README.md"), false},
		{"partial prefix does not match", filepath.Join(dir, "internals", "x.go"), false},
		{"outside project root", filepath.Join(filepath.Dir(dir), "other", "internal", "x.go"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.IsProtected(tt.path); got != tt.want {
				t.Errorf("IsProtected(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsEditorAgent(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, validBody)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name  string
		agent string
		want  bool
	}{
		{"authorized agent", "dev-implementation", true},
		{"another authorized agent", "test-writer", true},
		{"case-insensitive", "Dev-Implementation", true},
		{"with whitespace", "  test-writer  ", true},
		{"unauthorized agent", "pm-triage", false},
		{"main session", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.IsEditorAgent(tt.agent); got != tt.want {
				t.Errorf("IsEditorAgent(%q) = %v, want %v", tt.agent, got, tt.want)
			}
		})
	}
}

func TestIsSecuritySurface(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, validBody)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"auth directory", "internal/auth/jwt.go", true},
		{"exact file go.mod", "go.mod", true},
		{"outside security surface", "internal/ui/render.go", false},
		{"unlisted go.sum", "go.sum", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.IsSecuritySurface(tt.path); got != tt.want {
				t.Errorf("IsSecuritySurface(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsModuleEnabled(t *testing.T) {
	const body = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "enabled_modules": ["data-model", "release-ops", "query-performance"]
}`
	dir := t.TempDir()
	writeConfig(t, dir, body)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name   string
		module string
		want   bool
	}{
		{"enabled module", "data-model", true},
		{"another enabled module", "release-ops", true},
		{"case-insensitive", "Query-Performance", true},
		{"with whitespace", "  data-model  ", true},
		{"valid but disabled module", "migration-reviewer", false},
		{"nonexistent module", "unknown", false},
		{"empty string", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.IsModuleEnabled(tt.module); got != tt.want {
				t.Errorf("IsModuleEnabled(%q) = %v, want %v", tt.module, got, tt.want)
			}
		})
	}
}

func TestIsModuleEnabledNoModules(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, validBody)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.IsModuleEnabled("data-model") {
		t.Errorf("IsModuleEnabled returned true with no enabled_modules configured")
	}
}

func TestIsProtectedSymlinks(t *testing.T) {
	root := t.TempDir()
	internalDir := filepath.Join(root, "internal")
	if err := os.MkdirAll(internalDir, 0o755); err != nil {
		t.Fatalf("mkdir internal: %v", err)
	}
	secretFile := filepath.Join(internalDir, "secret.go")
	if err := os.WriteFile(secretFile, []byte("package auth"), 0o644); err != nil {
		t.Fatalf("write secret.go: %v", err)
	}

	symlinkDir := filepath.Join(root, "link_to_internal")
	if err := os.Symlink(internalDir, symlinkDir); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	symlinkRoot := filepath.Join(t.TempDir(), "symroot")
	if err := os.Symlink(root, symlinkRoot); err != nil {
		t.Fatalf("symlink root: %v", err)
	}

	outsideDir := t.TempDir()
	escapeLink := filepath.Join(internalDir, "escape_link")
	if err := os.Symlink(outsideDir, escapeLink); err != nil {
		t.Fatalf("symlink escape: %v", err)
	}

	writeConfig(t, root, `{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": ["internal/"]
}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{
			name: "existing file via symlink to protected directory",
			path: filepath.Join(root, "link_to_internal", "secret.go"),
			want: true,
		},
		{
			name: "new or nonexistent file via symlink to protected directory",
			path: filepath.Join(root, "link_to_internal", "new_file.go"),
			want: true,
		},
		{
			name: "file in nonexistent nested subdirectory via symlink to protected directory",
			path: filepath.Join(root, "link_to_internal", "sub", "deep", "new_file.go"),
			want: true,
		},
		{
			name: "file in nonexistent nested subdirectory when root is loaded via symlink",
			path: filepath.Join(symlinkRoot, "internal", "auth", "token.go"),
			want: true,
		},
		{
			name: "direct existing file in internal",
			path: secretFile,
			want: true,
		},
		{
			name: "direct nonexistent file in internal",
			path: filepath.Join(internalDir, "new_file_direct.go"),
			want: true,
		},
		{
			name: "symlink inside protected directory pointing outside root",
			path: filepath.Join(internalDir, "escape_link", "outside.go"),
			want: false,
		},
		{
			name: "symlink inside protected directory with nonexistent subdirectory pointing outside root",
			path: filepath.Join(internalDir, "escape_link", "sub", "deep", "outside.go"),
			want: false,
		},
		{
			name: "file outside protected scope",
			path: filepath.Join(root, "README.md"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cfg.IsProtected(tt.path); got != tt.want {
				t.Errorf("IsProtected(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsImmutable(t *testing.T) {
	const cfgWithImmutable = `{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": ["internal/", "cmd/"],
  "immutable_paths": [
    ".pipeline-ai.json",
    "AGENTS.md",
    "internal/core/",
    "docs-ai/01-GLOBAL-INVARIANTS.md"
  ]
}`
	dir := t.TempDir()
	writeConfig(t, dir, cfgWithImmutable)
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{
			name: "exact file .pipeline-ai.json",
			path: filepath.Join(dir, ".pipeline-ai.json"),
			want: true,
		},
		{
			name: "exact file AGENTS.md",
			path: filepath.Join(dir, "AGENTS.md"),
			want: true,
		},
		{
			name: "file inside immutable directory internal/core/",
			path: filepath.Join(dir, "internal", "core", "guard.go"),
			want: true,
		},
		{
			name: "file in subdirectory inside internal/core/",
			path: filepath.Join(dir, "internal", "core", "sub", "rule.go"),
			want: true,
		},
		{
			name: "exact immutable file in docs-ai",
			path: filepath.Join(dir, "docs-ai", "01-GLOBAL-INVARIANTS.md"),
			want: true,
		},
		{
			name: "other file in docs-ai not listed in immutable_paths",
			path: filepath.Join(dir, "docs-ai", "DECISIONS.md"),
			want: false,
		},
		{
			name: "file in internal outside internal/core (protected only, not immutable)",
			path: filepath.Join(dir, "internal", "auth", "token.go"),
			want: false,
		},
		{
			name: "non-immutable file at root",
			path: filepath.Join(dir, "README.md"),
			want: false,
		},
		{
			name: "partial prefix does not match immutable directory",
			path: filepath.Join(dir, "internal", "core_extra", "file.go"),
			want: false,
		},
		{
			name: "path outside project root",
			path: filepath.Join(filepath.Dir(dir), "other", "AGENTS.md"),
			want: false,
		},
		{
			name: "empty path",
			path: "",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.IsImmutable(tt.path); got != tt.want {
				t.Errorf("IsImmutable(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestLoadImmutablePaths(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantCount int
	}{
		{
			name: "with immutable_paths configured",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"immutable_paths": [".pipeline-ai.json", "AGENTS.md"]
			}`,
			wantCount: 2,
		},
		{
			name: "without immutable_paths configured",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"]
			}`,
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)
			c, err := Load(dir)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(c.ImmutablePaths) != tt.wantCount {
				t.Errorf("len(c.ImmutablePaths) = %d, want %d", len(c.ImmutablePaths), tt.wantCount)
			}
		})
	}
}

func TestLoadFlexibleDeliveryConfig(t *testing.T) {
	tests := []struct {
		name                string
		body                string
		wantDeliveryPattern string
		wantTaskPattern     string
		wantCustomSections  []string
		wantIsIndexRequired bool
	}{
		{
			name: "flexible fields configured",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"delivery_id_pattern": "^DEL-[0-9]{3,}$",
				"task_code_pattern": "^TASK-[0-9]+$",
				"custom_sections": ["Architecture", "Rollback Plan"],
				"require_index": false
			}`,
			wantDeliveryPattern: "^DEL-[0-9]{3,}$",
			wantTaskPattern:     "^TASK-[0-9]+$",
			wantCustomSections:  []string{"Architecture", "Rollback Plan"},
			wantIsIndexRequired: false,
		},
		{
			name: "flexible fields omitted (default values)",
			body: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": ["internal/"]
			}`,
			wantDeliveryPattern: "",
			wantTaskPattern:     "",
			wantCustomSections:  nil,
			wantIsIndexRequired: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)
			c, err := Load(dir)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			if c.DeliveryIDPattern != tt.wantDeliveryPattern {
				t.Errorf("DeliveryIDPattern = %q, want %q", c.DeliveryIDPattern, tt.wantDeliveryPattern)
			}
			if c.TaskCodePattern != tt.wantTaskPattern {
				t.Errorf("TaskCodePattern = %q, want %q", c.TaskCodePattern, tt.wantTaskPattern)
			}
			if len(c.CustomSections) != len(tt.wantCustomSections) {
				t.Fatalf("len(CustomSections) = %d, want %d", len(c.CustomSections), len(tt.wantCustomSections))
			}
			for i, s := range tt.wantCustomSections {
				if c.CustomSections[i] != s {
					t.Errorf("CustomSections[%d] = %q, want %q", i, c.CustomSections[i], s)
				}
			}
			if got := c.IsIndexRequired(); got != tt.wantIsIndexRequired {
				t.Errorf("IsIndexRequired() = %v, want %v", got, tt.wantIsIndexRequired)
			}
		})
	}
}

func TestConfigPatternValidation(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name: "valid delivery_id_pattern regex",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"delivery_id_pattern": "^DEL-[0-9]+$"
			}`,
			wantErr: false,
		},
		{
			name: "invalid delivery_id_pattern regex",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"delivery_id_pattern": "[a-z"
			}`,
			wantErr: true,
		},
		{
			name: "valid task_code_pattern regex",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"task_code_pattern": "^[A-Z]+-[0-9]+$"
			}`,
			wantErr: false,
		},
		{
			name: "invalid task_code_pattern regex",
			body: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"task_code_pattern": "(?P<"
			}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)
			_, err := Load(dir)
			if tt.wantErr && err == nil {
				t.Errorf("expected validation error for invalid regex, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestIsIndexRequired(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "omitted in JSON returns true",
			body: `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"]}`,
			want: true,
		},
		{
			name: "explicitly true",
			body: `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "require_index": true}`,
			want: true,
		},
		{
			name: "explicitly false",
			body: `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "require_index": false}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)
			c, err := Load(dir)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := c.IsIndexRequired(); got != tt.want {
				t.Errorf("IsIndexRequired() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateDeliveryID(t *testing.T) {
	tests := []struct {
		name       string
		pattern    string
		deliveryID string
		wantErr    bool
	}{
		{
			name:       "default pattern valid case",
			pattern:    "",
			deliveryID: "DEL-001",
			wantErr:    false,
		},
		{
			name:       "default pattern valid 4-digit case",
			pattern:    "",
			deliveryID: "DEL-1234",
			wantErr:    false,
		},
		{
			name:       "default pattern wrong prefix",
			pattern:    "",
			deliveryID: "REL-001",
			wantErr:    true,
		},
		{
			name:       "default pattern empty",
			pattern:    "",
			deliveryID: "",
			wantErr:    true,
		},
		{
			name:       "default pattern lowercase",
			pattern:    "",
			deliveryID: "del-001",
			wantErr:    true,
		},
		{
			name:       "custom pattern valid",
			pattern:    "^REL-[0-9]{4}$",
			deliveryID: "REL-2026",
			wantErr:    false,
		},
		{
			name:       "custom pattern does not match default DEL",
			pattern:    "^REL-[0-9]{4}$",
			deliveryID: "DEL-001",
			wantErr:    true,
		},
		{
			name:       "custom pattern length mismatch",
			pattern:    "^REL-[0-9]{4}$",
			deliveryID: "REL-12",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				DeliveryIDPattern: tt.pattern,
			}
			err := cfg.ValidateDeliveryID(tt.deliveryID)
			if tt.wantErr && err == nil {
				t.Errorf("ValidateDeliveryID(%q) with pattern %q expected error, got nil", tt.deliveryID, tt.pattern)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("ValidateDeliveryID(%q) with pattern %q unexpected error: %v", tt.deliveryID, tt.pattern, err)
			}
		})
	}
}

func TestValidateTaskCode(t *testing.T) {
	tests := []struct {
		name     string
		pattern  string
		taskCode string
		wantErr  bool
	}{
		{
			name:     "default pattern valid case",
			pattern:  "",
			taskCode: "TASK-42",
			wantErr:  false,
		},
		{
			name:     "default pattern valid 3-digit case",
			pattern:  "",
			taskCode: "TASK-001",
			wantErr:  false,
		},
		{
			name:     "default pattern empty",
			pattern:  "",
			taskCode: "",
			wantErr:  true,
		},
		{
			name:     "default pattern unknown format",
			pattern:  "",
			taskCode: "INVALID",
			wantErr:  true,
		},
		{
			name:     "custom pattern valid Jira",
			pattern:  "^PROJ-[0-9]+$",
			taskCode: "PROJ-1234",
			wantErr:  false,
		},
		{
			name:     "custom pattern rejects TASK",
			pattern:  "^PROJ-[0-9]+$",
			taskCode: "TASK-42",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				TaskCodePattern: tt.pattern,
			}
			err := cfg.ValidateTaskCode(tt.taskCode)
			if tt.wantErr && err == nil {
				t.Errorf("ValidateTaskCode(%q) with pattern %q expected error, got nil", tt.taskCode, tt.pattern)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("ValidateTaskCode(%q) with pattern %q unexpected error: %v", tt.taskCode, tt.pattern, err)
			}
		})
	}
}

func FuzzValidateDeliveryID(f *testing.F) {
	f.Add("DEL-001")
	f.Add("DEL-9999")
	f.Add("TASK-001")
	f.Add("")
	f.Add("DEL-")
	f.Add("del-001")
	f.Add("DEL-001\n")
	f.Add("DEL-001; rm -rf /")

	cfg := &Config{}
	f.Fuzz(func(t *testing.T, s string) {
		// Must not panic on any arbitrary string.
		_ = cfg.ValidateDeliveryID(s)
	})
}

func TestConfig_RequireRollback(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantRequired bool
	}{
		{
			name:         "omitted defaults to false",
			body:         `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"]}`,
			wantRequired: false,
		},
		{
			name:         "explicitly false",
			body:         `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "require_rollback": false}`,
			wantRequired: false,
		},
		{
			name:         "explicitly true",
			body:         `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "require_rollback": true}`,
			wantRequired: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)

			cfg, err := Load(dir)
			if err != nil {
				t.Fatalf("Load failed: %v", err)
			}

			if got := cfg.IsRollbackRequired(); got != tt.wantRequired {
				t.Errorf("cfg.IsRollbackRequired() = %v, want %v", got, tt.wantRequired)
			}
		})
	}

	t.Run("nil receiver safe", func(t *testing.T) {
		var nilCfg *Config
		if nilCfg.IsRollbackRequired() != false {
			t.Errorf("nilCfg.IsRollbackRequired() should return false")
		}
	})
}

func TestConfig_ModuleManagement(t *testing.T) {
	t.Run("EnableModule", func(t *testing.T) {
		dir := t.TempDir()
		body := `{
			"version": 1,
			"project_type": "desktop",
			"protected_paths": ["internal/"],
			"enabled_modules": ["release-ops"]
		}`
		writeConfig(t, dir, body)

		cfg, err := Load(dir)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		// 1. Enable a valid module.
		if err := cfg.EnableModule("data-model"); err != nil {
			t.Fatalf("EnableModule(\"data-model\") returned error: %v", err)
		}
		if !cfg.IsModuleEnabled("data-model") {
			t.Errorf("module data-model should be enabled")
		}

		// 2. Idempotency: enabling again does not duplicate.
		countBefore := len(cfg.EnabledModules)
		if err := cfg.EnableModule("data-model"); err != nil {
			t.Fatalf("repeated EnableModule failed: %v", err)
		}
		if len(cfg.EnabledModules) != countBefore {
			t.Errorf("EnableModule duplicated module: len before=%d, after=%d", countBefore, len(cfg.EnabledModules))
		}

		// 3. Case-insensitive normalization and trimming.
		if err := cfg.EnableModule("  agent-auditor  "); err != nil {
			t.Fatalf("EnableModule with spaces failed: %v", err)
		}
		if !cfg.IsModuleEnabled("agent-auditor") {
			t.Errorf("module agent-auditor should be enabled")
		}

		// 4. Error when enabling an invalid/nonexistent module.
		invalidCases := []string{
			"unknown-module",
			"",
			"   ",
			"../escape",
		}
		for _, inv := range invalidCases {
			if err := cfg.EnableModule(inv); err == nil {
				t.Errorf("EnableModule(%q) expected error, got nil", inv)
			}
		}

		// 5. Nil receiver safe.
		var nilCfg *Config
		if err := nilCfg.EnableModule("data-model"); err == nil {
			t.Errorf("nilCfg.EnableModule expected error, got nil")
		}
	})

	t.Run("DisableModule", func(t *testing.T) {
		dir := t.TempDir()
		body := `{
			"version": 1,
			"project_type": "desktop",
			"protected_paths": ["internal/"],
			"enabled_modules": ["release-ops", "data-model"]
		}`
		writeConfig(t, dir, body)

		cfg, err := Load(dir)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		// 1. Disable an enabled module.
		if err := cfg.DisableModule("release-ops"); err != nil {
			t.Fatalf("DisableModule(\"release-ops\") returned error: %v", err)
		}
		if cfg.IsModuleEnabled("release-ops") {
			t.Errorf("module release-ops should be disabled")
		}

		// 2. Idempotency: disabling an already disabled module does not fail.
		if err := cfg.DisableModule("release-ops"); err != nil {
			t.Errorf("repeated DisableModule returned error: %v", err)
		}
		if err := cfg.DisableModule("query-performance"); err != nil {
			t.Errorf("DisableModule on never-enabled module returned error: %v", err)
		}

		// 3. Case-insensitivity when disabling.
		if err := cfg.DisableModule("DATA-MODEL"); err != nil {
			t.Errorf("case-insensitive DisableModule returned error: %v", err)
		}
		if cfg.IsModuleEnabled("data-model") {
			t.Errorf("module data-model is still enabled")
		}

		// 4. Nil receiver safe.
		var nilCfg *Config
		if err := nilCfg.DisableModule("data-model"); err == nil {
			t.Errorf("nilCfg.DisableModule expected error, got nil")
		}
	})

	t.Run("Save", func(t *testing.T) {
		dir := t.TempDir()
		body := `{
			"version": 1,
			"project_type": "desktop",
			"protected_paths": ["internal/", "cmd/"],
			"editor_agents": ["dev-implementation", "test-writer"],
			"enabled_modules": ["release-ops"]
		}`
		writeConfig(t, dir, body)

		cfg, err := Load(dir)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		// Enable a new module and save.
		if err := cfg.EnableModule("context-loader"); err != nil {
			t.Fatalf("EnableModule failed: %v", err)
		}

		if err := cfg.Save(); err != nil {
			t.Fatalf("Save failed: %v", err)
		}

		// Reload from disk and verify persistence.
		reloaded, err := Load(dir)
		if err != nil {
			t.Fatalf("Load after Save failed: %v", err)
		}

		if !reloaded.IsModuleEnabled("context-loader") {
			t.Errorf("module context-loader was not persisted after Save")
		}
		if !reloaded.IsModuleEnabled("release-ops") {
			t.Errorf("module release-ops was lost after Save")
		}
		if reloaded.ProjectType != "desktop" {
			t.Errorf("project_type corrupted: %q", reloaded.ProjectType)
		}
		if len(reloaded.ProtectedPaths) != 2 {
			t.Errorf("protected_paths corrupted: %v", reloaded.ProtectedPaths)
		}

		// Nil receiver and empty root.
		var nilCfg *Config
		if err := nilCfg.Save(); err == nil {
			t.Errorf("nilCfg.Save expected error, got nil")
		}

		emptyRootCfg := &Config{}
		if err := emptyRootCfg.Save(); err == nil {
			t.Errorf("Save with empty root expected error, got nil")
		}
	})
}

func FuzzModuleManagement(f *testing.F) {
	f.Add("data-model")
	f.Add("release-ops")
	f.Add("query-performance")
	f.Add("migration-reviewer")
	f.Add("agent-auditor")
	f.Add("context-loader")
	f.Add("unknown-mod")
	f.Add("")
	f.Add("   ")
	f.Add("../path/traversal")
	f.Add("DATA-MODEL")

	dir := f.TempDir()
	cfg := &Config{
		root:           dir,
		Version:        1,
		ProjectType:    "desktop",
		ProtectedPaths: []string{"internal/"},
	}

	f.Fuzz(func(t *testing.T, mod string) {
		// Enable and Disable must not panic on any input.
		_ = cfg.EnableModule(mod)
		_ = cfg.DisableModule(mod)
	})
}

func TestModelRoutingAndResolveSkillModel(t *testing.T) {
	t.Run("DefaultModelRouting returns expected tier matrix", func(t *testing.T) {
		got := DefaultModelRouting()
		expected := map[string]string{
			"docs-update":             "gemini-4-hydrogen-low",
			"git-delivery":            "gemini-4-hydrogen-low",
			"pm-triage":               "gemini-4-hydrogen-medium",
			"dev-implementation":      "gemini-4-hydrogen-medium",
			"architecture-guardrails": "gemini-4-hydrogen-high",
			"code-reviewer":           "gemini-4-hydrogen-high",
			"security-review":         "gemini-4-hydrogen-high",
		}
		for skill, wantModel := range expected {
			if got[skill] != wantModel {
				t.Errorf("DefaultModelRouting[%q] = %q, want %q", skill, got[skill], wantModel)
			}
		}
	})

	t.Run("ResolveSkillModel with nil config or without ModelRouting", func(t *testing.T) {
		var nilCfg *Config
		if got := nilCfg.ResolveSkillModel("docs-update"); got != "gemini-4-hydrogen-low" {
			t.Errorf("nilCfg.ResolveSkillModel(docs-update) = %q, want %q", got, "gemini-4-hydrogen-low")
		}
		if got := nilCfg.ResolveSkillModel("architecture-guardrails"); got != "gemini-4-hydrogen-high" {
			t.Errorf("nilCfg.ResolveSkillModel(architecture-guardrails) = %q, want %q", got, "gemini-4-hydrogen-high")
		}
		if got := nilCfg.ResolveSkillModel("unknown-skill"); got != "gemini-4-hydrogen-medium" {
			t.Errorf("nilCfg.ResolveSkillModel(unknown-skill) = %q, want %q (default fallback)", got, "gemini-4-hydrogen-medium")
		}

		emptyCfg := &Config{}
		if got := emptyCfg.ResolveSkillModel("pm-triage"); got != "gemini-4-hydrogen-medium" {
			t.Errorf("emptyCfg.ResolveSkillModel(pm-triage) = %q, want %q", got, "gemini-4-hydrogen-medium")
		}
		if got := emptyCfg.ResolveSkillModel("unknown"); got != "gemini-4-hydrogen-medium" {
			t.Errorf("emptyCfg.ResolveSkillModel(unknown) = %q, want %q", got, "gemini-4-hydrogen-medium")
		}
	})

	t.Run("ResolveSkillModel with override via .pipeline-ai.json", func(t *testing.T) {
		dir := t.TempDir()
		body := `{
			"version": 1,
			"project_type": "desktop",
			"protected_paths": ["internal/"],
			"model_routing": {
				"code-reviewer": "gemini-4-hydrogen-xhigh"
			}
		}`
		writeConfig(t, dir, body)
		cfg, err := Load(dir)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		if got := cfg.ResolveSkillModel("code-reviewer"); got != "gemini-4-hydrogen-xhigh" {
			t.Errorf("cfg.ResolveSkillModel(code-reviewer) = %q, want %q (overridden)", got, "gemini-4-hydrogen-xhigh")
		}
		// Remaining skills must keep the default matrix values.
		if got := cfg.ResolveSkillModel("docs-update"); got != "gemini-4-hydrogen-low" {
			t.Errorf("cfg.ResolveSkillModel(docs-update) = %q, want %q", got, "gemini-4-hydrogen-low")
		}
		if got := cfg.ResolveSkillModel("security-review"); got != "gemini-4-hydrogen-high" {
			t.Errorf("cfg.ResolveSkillModel(security-review) = %q, want %q", got, "gemini-4-hydrogen-high")
		}
		if got := cfg.ResolveSkillModel("nonexistent-skill"); got != "gemini-4-hydrogen-medium" {
			t.Errorf("cfg.ResolveSkillModel(nonexistent-skill) = %q, want %q", got, "gemini-4-hydrogen-medium")
		}
	})

	t.Run("Load rejects model_routing with empty key or value", func(t *testing.T) {
		tests := []struct {
			name string
			body string
		}{
			{
				name: "empty key",
				body: `{
					"version": 1,
					"project_type": "desktop",
					"protected_paths": ["internal/"],
					"model_routing": {
						"": "gemini-4-hydrogen-low"
					}
				}`,
			},
			{
				name: "whitespace-only key",
				body: `{
					"version": 1,
					"project_type": "desktop",
					"protected_paths": ["internal/"],
					"model_routing": {
						"   ": "gemini-4-hydrogen-low"
					}
				}`,
			},
			{
				name: "empty value",
				body: `{
					"version": 1,
					"project_type": "desktop",
					"protected_paths": ["internal/"],
					"model_routing": {
						"docs-update": ""
					}
				}`,
			},
			{
				name: "whitespace-only value",
				body: `{
					"version": 1,
					"project_type": "desktop",
					"protected_paths": ["internal/"],
					"model_routing": {
						"docs-update": "   "
					}
				}`,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				writeConfig(t, dir, tt.body)
				_, err := Load(dir)
				if err == nil {
					t.Errorf("Load should reject %s, but succeeded", tt.name)
				}
			})
		}
	})
}

func TestModelRoutingForProfile(t *testing.T) {
	tests := []struct {
		name    string
		profile string
		want    map[string]string
	}{
		{
			name:    "empty profile uses hydrogen (backward-compatible default)",
			profile: "",
			want: map[string]string{
				"docs-update":        "gemini-4-hydrogen-low",
				"dev-implementation": "gemini-4-hydrogen-medium",
				"pr-resolver":        "gemini-4-hydrogen-medium",
				"security-review":    "gemini-4-hydrogen-high",
			},
		},
		{
			name:    "hydrogen profile",
			profile: "hydrogen",
			want: map[string]string{
				"docs-update":        "gemini-4-hydrogen-low",
				"dev-implementation": "gemini-4-hydrogen-medium",
				"pr-resolver":        "gemini-4-hydrogen-medium",
				"security-review":    "gemini-4-hydrogen-high",
			},
		},
		{
			name:    "neon profile",
			profile: "neon",
			want: map[string]string{
				"docs-update":        "gemini-4-hydrogen-low",
				"dev-implementation": "gemini-4-neon",
				"pr-resolver":        "gemini-4-neon",
				"security-review":    "gemini-4-neon-high",
			},
		},
		{
			name:    "carbon profile",
			profile: "carbon",
			want: map[string]string{
				"docs-update":        "gemini-4-hydrogen-low",
				"dev-implementation": "gemini-4-neon",
				"security-review":    "gemini-4-carbon",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ModelRoutingForProfile(tt.profile)
			for skill, wantModel := range tt.want {
				if got[skill] != wantModel {
					t.Errorf("ModelRoutingForProfile(%q)[%q] = %q, want %q", tt.profile, skill, got[skill], wantModel)
				}
			}
		})
	}
}

func TestResolveSkillModelWithProfileAndOverride(t *testing.T) {
	tests := []struct {
		name  string
		cfg   *Config
		skill string
		want  string
	}{
		{
			name:  "neon resolves dev-implementation",
			cfg:   &Config{RoutingProfile: "neon"},
			skill: "dev-implementation",
			want:  "gemini-4-neon",
		},
		{
			name:  "neon resolves security-review",
			cfg:   &Config{RoutingProfile: "neon"},
			skill: "security-review",
			want:  "gemini-4-neon-high",
		},
		{
			name:  "neon fallback for unknown skill",
			cfg:   &Config{RoutingProfile: "neon"},
			skill: "unknown-skill",
			want:  "gemini-4-neon",
		},
		{
			name: "explicit override in ModelRouting takes precedence over RoutingProfile",
			cfg: &Config{
				RoutingProfile: "neon",
				ModelRouting: map[string]string{
					"dev-implementation": "gemini-4-carbon",
				},
			},
			skill: "dev-implementation",
			want:  "gemini-4-carbon",
		},
		{
			name: "non-overridden skill follows RoutingProfile even when ModelRouting has other keys",
			cfg: &Config{
				RoutingProfile: "neon",
				ModelRouting: map[string]string{
					"dev-implementation": "gemini-4-carbon",
				},
			},
			skill: "security-review",
			want:  "gemini-4-neon-high",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.ResolveSkillModel(tt.skill); got != tt.want {
				t.Errorf("ResolveSkillModel(%q) = %q, want %q", tt.skill, got, tt.want)
			}
		})
	}
}
