package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHookAuditDefaultsAndOverrides(t *testing.T) {
	if DefaultHookAuditPath != ".pipeline-state/hook-audit.jsonl" {
		t.Errorf("DefaultHookAuditPath = %q, want %q", DefaultHookAuditPath, ".pipeline-state/hook-audit.jsonl")
	}
	if DefaultHookAuditMaxBytes != 1<<20 {
		t.Errorf("DefaultHookAuditMaxBytes = %d, want %d", DefaultHookAuditMaxBytes, int64(1<<20))
	}
	if DefaultHookAuditMaxBackups != 3 {
		t.Errorf("DefaultHookAuditMaxBackups = %d, want %d", DefaultHookAuditMaxBackups, 3)
	}

	t.Run("nil config returns safe defaults", func(t *testing.T) {
		var nilCfg *Config
		if !nilCfg.IsHookAuditEnabled() {
			t.Errorf("nilCfg.IsHookAuditEnabled() = false, want true")
		}
		if nilCfg.HookAuditLogAllow() {
			t.Errorf("nilCfg.HookAuditLogAllow() = true, want false")
		}
		if got := nilCfg.HookAuditPath(); got != DefaultHookAuditPath {
			t.Errorf("nilCfg.HookAuditPath() = %q, want %q", got, DefaultHookAuditPath)
		}
		if got := nilCfg.HookAuditMaxBytes(); got != DefaultHookAuditMaxBytes {
			t.Errorf("nilCfg.HookAuditMaxBytes() = %d, want %d", got, DefaultHookAuditMaxBytes)
		}
		if got := nilCfg.HookAuditMaxBackups(); got != DefaultHookAuditMaxBackups {
			t.Errorf("nilCfg.HookAuditMaxBackups() = %d, want %d", got, DefaultHookAuditMaxBackups)
		}
		if nilCfg.IsAuditLogPath("/tmp/.pipeline-state/hook-audit.jsonl") {
			t.Errorf("nilCfg.IsAuditLogPath() = true, want false")
		}
	})

	tests := []struct {
		name           string
		body           string
		wantEnabled    bool
		wantLogAllow   bool
		wantPath       string
		wantMaxBytes   int64
		wantMaxBackups int
	}{
		{
			name: "omitted hook_audit uses defaults",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"]
			}`,
			wantEnabled:    true,
			wantLogAllow:   false,
			wantPath:       DefaultHookAuditPath,
			wantMaxBytes:   DefaultHookAuditMaxBytes,
			wantMaxBackups: DefaultHookAuditMaxBackups,
		},
		{
			name: "empty hook_audit object uses defaults",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {}
			}`,
			wantEnabled:    true,
			wantLogAllow:   false,
			wantPath:       DefaultHookAuditPath,
			wantMaxBytes:   DefaultHookAuditMaxBytes,
			wantMaxBackups: DefaultHookAuditMaxBackups,
		},
		{
			name: "explicitly disabled hook_audit",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"enabled": false
				}
			}`,
			wantEnabled:    false,
			wantLogAllow:   false,
			wantPath:       DefaultHookAuditPath,
			wantMaxBytes:   DefaultHookAuditMaxBytes,
			wantMaxBackups: DefaultHookAuditMaxBackups,
		},
		{
			name: "full explicit overrides with backslash normalization",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"enabled": true,
					"path": "logs\\audit\\hooks.jsonl",
					"log_allow": true,
					"max_bytes": 4096,
					"max_backups": 5
				}
			}`,
			wantEnabled:    true,
			wantLogAllow:   true,
			wantPath:       "logs/audit/hooks.jsonl",
			wantMaxBytes:   4096,
			wantMaxBackups: 5,
		},
		{
			name: "zero max_bytes and max_backups fall back to defaults",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"max_bytes": 0,
					"max_backups": 0
				}
			}`,
			wantEnabled:    true,
			wantLogAllow:   false,
			wantPath:       DefaultHookAuditPath,
			wantMaxBytes:   DefaultHookAuditMaxBytes,
			wantMaxBackups: DefaultHookAuditMaxBackups,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tt.body)
			cfg, err := Load(dir)
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if got := cfg.IsHookAuditEnabled(); got != tt.wantEnabled {
				t.Errorf("IsHookAuditEnabled() = %v, want %v", got, tt.wantEnabled)
			}
			if got := cfg.HookAuditLogAllow(); got != tt.wantLogAllow {
				t.Errorf("HookAuditLogAllow() = %v, want %v", got, tt.wantLogAllow)
			}
			if got := cfg.HookAuditPath(); got != tt.wantPath {
				t.Errorf("HookAuditPath() = %q, want %q", got, tt.wantPath)
			}
			if got := cfg.HookAuditMaxBytes(); got != tt.wantMaxBytes {
				t.Errorf("HookAuditMaxBytes() = %d, want %d", got, tt.wantMaxBytes)
			}
			if got := cfg.HookAuditMaxBackups(); got != tt.wantMaxBackups {
				t.Errorf("HookAuditMaxBackups() = %d, want %d", got, tt.wantMaxBackups)
			}
		})
	}
}

func TestHookAuditConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name: "valid custom relative path",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".pipeline-state/custom-audit.jsonl",
					"max_bytes": 65536,
					"max_backups": 2
				}
			}`,
			wantErr: false,
		},
		{
			name: "SEC-05 path with NUL byte rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".pipeline-state/hook\u0000audit.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 unix absolute path rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "/tmp/hook-audit.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 windows drive path with slash rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "C:/temp/hook-audit.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 windows drive path with backslash rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "c:\\temp\\hook-audit.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 leading parent traversal rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "../outside.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 embedded parent traversal rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".pipeline-state/../escape.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 standalone double-dot rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".."
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 trailing slash directory path rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".pipeline-state/"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 trailing backslash directory path rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".pipeline-state\\"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 dot-only path rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "."
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 dot-slash path rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "./"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 dot-double-slash path rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".//"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 trailing slash-dot in .pipeline-state/. rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": ".pipeline-state/."
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 trailing slash-dot in logs/. rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "logs/."
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 trailing backslash-dot in logs\\. rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "logs\\."
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 path containing newline control character rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "logs/audit\n.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 path containing carriage return control character rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "logs/audit\r.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 path containing tab control character rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"path": "logs/audit\t.jsonl"
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 negative max_bytes rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"max_bytes": -1
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 negative max_backups rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"hook_audit": {
					"max_backups": -1
				}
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
				t.Fatalf("Load() expected validation error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
		})
	}
}

func TestIsAuditLogPath(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()

	stateDir := filepath.Join(root, ".pipeline-state")
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatalf("mkdir stateDir: %v", err)
	}
	auditFile := filepath.Join(stateDir, "hook-audit.jsonl")
	if err := os.WriteFile(auditFile, []byte(""), 0o600); err != nil {
		t.Fatalf("write auditFile: %v", err)
	}

	// Symlink to existing audit log.
	linkToAudit := filepath.Join(root, "disguised.txt")
	if err := os.Symlink(auditFile, linkToAudit); err != nil {
		t.Fatalf("symlink linkToAudit: %v", err)
	}

	// Dangling symlink to rotated backup .1 (does not exist yet).
	danglingLinkToBackup := filepath.Join(root, "backup_alias.txt")
	if err := os.Symlink(filepath.Join(stateDir, "hook-audit.jsonl.1"), danglingLinkToBackup); err != nil {
		t.Fatalf("symlink danglingLinkToBackup: %v", err)
	}

	// Directory symlink to .pipeline-state.
	stateDirLink := filepath.Join(root, "state_link")
	if err := os.Symlink(stateDir, stateDirLink); err != nil {
		t.Fatalf("symlink stateDirLink: %v", err)
	}

	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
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
			name: "exact absolute audit log path",
			path: auditFile,
			want: true,
		},
		{
			name: "exact relative audit log path",
			path: ".pipeline-state/hook-audit.jsonl",
			want: true,
		},
		{
			name: "relative backslash audit log path",
			path: `.pipeline-state\hook-audit.jsonl`,
			want: true,
		},
		{
			name: "traversal normalized to audit log path",
			path: filepath.Join(root, "internal", "..", ".pipeline-state", "hook-audit.jsonl"),
			want: true,
		},
		{
			name: "rotated backup .1",
			path: auditFile + ".1",
			want: true,
		},
		{
			name: "rotated backup .2",
			path: auditFile + ".2",
			want: true,
		},
		{
			name: "rotated backup .10",
			path: auditFile + ".10",
			want: true,
		},
		{
			name: "SEC-01 cross-process lockfile absolute path is protected",
			path: auditFile + ".lock",
			want: true,
		},
		{
			name: "SEC-01 cross-process lockfile relative path is protected",
			path: ".pipeline-state/hook-audit.jsonl.lock",
			want: true,
		},
		{
			name: "SEC-01 cross-process lockfile uppercase matches case-insensitively",
			path: ".Pipeline-State/HOOK-AUDIT.JSONL.LOCK",
			want: true,
		},
		{
			name: "SEC-01 symlink pointing to active audit log",
			path: linkToAudit,
			want: true,
		},
		{
			name: "SEC-01 dangling symlink pointing to rotated backup .1",
			path: danglingLinkToBackup,
			want: true,
		},
		{
			name: "SEC-01 directory symlink resolving to audit log",
			path: filepath.Join(stateDirLink, "hook-audit.jsonl"),
			want: true,
		},
		{
			name: "SEC-01 BLOCKER-1 uppercase audit log filename matches case-insensitively",
			path: ".pipeline-state/HOOK-AUDIT.JSONL",
			want: true,
		},
		{
			name: "SEC-01 BLOCKER-1 mixed-case directory and backup .1 match case-insensitively",
			path: ".Pipeline-State/Hook-Audit.jsonl.1",
			want: true,
		},
		{
			name: "SEC-01 BLOCKER-1 uppercase backup .2 matches case-insensitively",
			path: filepath.Join(root, ".pipeline-state", "HOOK-AUDIT.JSONL.2"),
			want: true,
		},
		{
			name: "unrelated file in .pipeline-state",
			path: filepath.Join(stateDir, "metrics.json"),
			want: false,
		},
		{
			name: "sibling file with underscore suffix does not match",
			path: auditFile + "_copy",
			want: false,
		},
		{
			name: "unrelated source file",
			path: filepath.Join(root, "internal", "hook", "hook.go"),
			want: false,
		},
		{
			name: "file outside root with same basename",
			path: filepath.Join(outsideDir, ".pipeline-state", "hook-audit.jsonl"),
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
			if got := cfg.IsAuditLogPath(tt.path); got != tt.want {
				t.Errorf("IsAuditLogPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}

	t.Run("custom hook_audit.path is protected along with its backups", func(t *testing.T) {
		customRoot := t.TempDir()
		writeConfig(t, customRoot, `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"hook_audit": {
				"path": "var/audit/decisions.jsonl"
			}
		}`)
		customCfg, err := Load(customRoot)
		if err != nil {
			t.Fatalf("Load custom: %v", err)
		}
		if !customCfg.IsAuditLogPath(filepath.Join(customRoot, "var", "audit", "decisions.jsonl")) {
			t.Errorf("expected custom audit path to be protected")
		}
		if !customCfg.IsAuditLogPath(filepath.Join(customRoot, "var", "audit", "decisions.jsonl.1")) {
			t.Errorf("expected custom audit backup .1 to be protected")
		}
		if !customCfg.IsAuditLogPath(filepath.Join(customRoot, "var", "audit", "decisions.jsonl.lock")) {
			t.Errorf("expected custom audit lockfile .lock to be protected")
		}
		if !customCfg.IsAuditLogPath(filepath.Join(customRoot, "VAR", "AUDIT", "DECISIONS.JSONL")) {
			t.Errorf("expected uppercase custom audit path to be protected case-insensitively")
		}
		if !customCfg.IsAuditLogPath(filepath.Join(customRoot, "Var", "Audit", "Decisions.jsonl.1")) {
			t.Errorf("expected mixed-case custom audit backup .1 to be protected case-insensitively")
		}
		if customCfg.IsAuditLogPath(filepath.Join(customRoot, ".pipeline-state", "hook-audit.jsonl")) {
			t.Errorf("default path should not match when custom hook_audit.path is configured")
		}
	})

	t.Run("SEC-01 BLOCKER-1 lexical protection holds when audit log path is replaced with symlink", func(t *testing.T) {
		cases := []struct {
			name          string
			symlinkTarget func(t *testing.T, root string) string
		}{
			{
				name: "symlink pointing to unprotected in-repo README.md",
				symlinkTarget: func(t *testing.T, root string) string {
					readme := filepath.Join(root, "README.md")
					if err := os.WriteFile(readme, []byte("# readme\n"), 0o644); err != nil {
						t.Fatalf("write README.md: %v", err)
					}
					return readme
				},
			},
			{
				name: "symlink pointing to file outside repo",
				symlinkTarget: func(t *testing.T, _ string) string {
					outsideFile := filepath.Join(t.TempDir(), "outside.txt")
					if err := os.WriteFile(outsideFile, []byte("outside\n"), 0o644); err != nil {
						t.Fatalf("write outsideFile: %v", err)
					}
					return outsideFile
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				lexRoot := t.TempDir()
				writeConfig(t, lexRoot, `{
					"version": 1,
					"project_type": "cli",
					"protected_paths": ["internal/"]
				}`)
				lexCfg, err := Load(lexRoot)
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				lexStateDir := filepath.Join(lexRoot, ".pipeline-state")
				if err := os.MkdirAll(lexStateDir, 0o750); err != nil {
					t.Fatalf("mkdir stateDir: %v", err)
				}
				auditPath := filepath.Join(lexStateDir, "hook-audit.jsonl")
				target := tc.symlinkTarget(t, lexRoot)
				if err := os.Symlink(target, auditPath); err != nil {
					t.Fatalf("symlink auditPath: %v", err)
				}

				if !lexCfg.IsAuditLogPath(auditPath) {
					t.Errorf("IsAuditLogPath(%q) = false, want true (lexical protection must hold even if replaced by symlink)", auditPath)
				}
				if !lexCfg.IsAuditLogPath(".pipeline-state/hook-audit.jsonl") {
					t.Errorf("IsAuditLogPath(relative) = false, want true (lexical protection must hold even if replaced by symlink)")
				}
			})
		}
	})
}
