package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadAgentPermissionsValidation(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name: "valid agent_permissions with allow, deny, and both",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/", "cmd/"],
				"editor_agents": ["dev-implementation", "test-writer", "docs-update"],
				"agent_permissions": {
					"dev-implementation": {
						"deny": ["**/*_test.go"]
					},
					"test-writer": {
						"allow": ["**/*_test.go", "**/testdata/**"],
						"deny": ["internal/secret/**"]
					},
					"docs-update": {
						"allow": ["docs-ai/", "docs/**", "**/*.md", "CHANGELOG.md"]
					}
				}
			}`,
			wantErr: false,
		},
		{
			name: "omitted agent_permissions is valid for backward compatibility",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"]
			}`,
			wantErr: false,
		},
		{
			name: "empty agent_permissions object is valid",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {}
			}`,
			wantErr: false,
		},
		{
			name: "SEC-04 empty agent name rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"": {"deny": ["**/*_test.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-04 whitespace-only agent name rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"   ": {"deny": ["**/*_test.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-04 case-insensitive duplicate agent names rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]},
					"Dev-Implementation": {"allow": ["internal/**"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-04 trimmed duplicate agent names rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["**/*_test.go"]},
					" test-writer ": {"deny": ["internal/**"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "agent rule with both allow and deny empty rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {}
				}
			}`,
			wantErr: true,
		},
		{
			name: "agent rule with explicitly empty allow and deny arrays rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"allow": [], "deny": []}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 empty pattern in allow rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": [""]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 whitespace pattern in deny rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["   "]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 unix absolute path pattern in allow rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["/etc/passwd"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 unix absolute path pattern in deny rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["/var/log/**"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 windows drive path pattern rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["C:/Windows/System32/**"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 lowercase windows drive path with backslash rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["c:\\secret\\file.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 parent traversal at start of pattern rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["../outside_test.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 embedded parent traversal segment rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["internal/../secret.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 standalone double-dot pattern rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": [".."]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 invalid glob syntax unclosed bracket in allow rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["internal/[unclosed"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "SEC-05 invalid glob syntax unclosed bracket in deny rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_[test.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "FINDING-06 dot pattern in allow rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["."]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "FINDING-06 dot-slash pattern in deny rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["./"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "FINDING-06 dot-double-slash pattern in allow rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": [".//"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "FINDING-06 pattern containing NUL byte rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["internal/\u0000file_test.go"]}
				}
			}`,
			wantErr: true,
		},
		{
			name: "FINDING-06 agent name containing NUL byte rejected",
			body: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev\u0000impl": {"deny": ["**/*_test.go"]}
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

func TestCheckAgentWrite(t *testing.T) {
	const rbacConfig = `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/", "cmd/"],
		"editor_agents": ["dev-implementation", "test-writer", "docs-update", "unlisted-editor"],
		"agent_permissions": {
			"dev-implementation": {
				"deny": ["**/*_test.go", "docs-ai/"]
			},
			"test-writer": {
				"allow": ["**/*_test.go", "**/testdata/**"],
				"deny": ["internal/locked/**"]
			},
			"docs-update": {
				"allow": ["docs-ai/**", "docs/", "**/*.md", "CHANGELOG.md", "LICENSE"]
			},
			"wildcard-agent": {
				"allow": ["internal/?.go", "pkg/[ab].go", "*.txt"]
			}
		}
	}`

	root := t.TempDir()
	writeConfig(t, root, rbacConfig)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name        string
		cfg         *Config
		agent       string
		path        string
		wantAllowed bool
	}{
		// Backward compatibility & nil/empty guards
		{
			name:        "nil config allows",
			cfg:         nil,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: true,
		},
		{
			name:        "empty agent (main session) bypasses RBAC check",
			cfg:         cfg,
			agent:       "",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: true,
		},
		{
			name:        "whitespace agent bypasses RBAC check",
			cfg:         cfg,
			agent:       "   ",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: true,
		},
		{
			name:        "unlisted agent has no RBAC restriction (backward compatibility)",
			cfg:         cfg,
			agent:       "unlisted-editor",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: true,
		},

		// Deny-only rule (dev-implementation)
		{
			name:        "dev-implementation denied on nested test file via **/*_test.go",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: false,
		},
		{
			name:        "dev-implementation denied on root test file via **/*_test.go (zero dirs)",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "main_test.go"),
			wantAllowed: false,
		},
		{
			name:        "dev-implementation denied on trailing slash directory docs-ai/",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "docs-ai", "deliveries", "DEL-068", "report.md"),
			wantAllowed: false,
		},
		{
			name:        "dev-implementation allowed on sibling dir docs-ai-extra (trailing slash boundary)",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "docs-ai-extra", "notes.md"),
			wantAllowed: true,
		},
		{
			name:        "dev-implementation allowed on production go file",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "internal", "hook", "hook.go"),
			wantAllowed: true,
		},
		{
			name:        "dev-implementation allowed on root production file",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(root, "main.go"),
			wantAllowed: true,
		},

		// Allowlist + explicit deny override (test-writer)
		{
			name:        "test-writer allowed on root test file",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "main_test.go"),
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on deeply nested test file",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "internal", "config", "sub", "rbac_test.go"),
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on root testdata file via **/testdata/**",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "testdata", "fixture.json"),
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on nested testdata file via **/testdata/**",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "internal", "config", "testdata", "nested", "fixture.json"),
			wantAllowed: true,
		},
		{
			name:        "test-writer denied on production go file (allowlist default-deny)",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "internal", "hook", "hook.go"),
			wantAllowed: false,
		},
		{
			name:        "test-writer denied on README.md (allowlist default-deny)",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "README.md"),
			wantAllowed: false,
		},
		{
			name:        "test-writer explicit deny overrides allow on internal/locked/a_test.go",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(root, "internal", "locked", "a_test.go"),
			wantAllowed: false,
		},

		// docs-update allowlist patterns
		{
			name:        "docs-update allowed on docs-ai/** nested report",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "docs-ai", "deliveries", "DEL-068", "report.md"),
			wantAllowed: true,
		},
		{
			name:        "docs-update allowed on trailing slash docs/ nested file",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "docs", "guides", "intro.txt"),
			wantAllowed: true,
		},
		{
			name:        "docs-update allowed on root markdown via **/*.md",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "README.md"),
			wantAllowed: true,
		},
		{
			name:        "docs-update allowed on exact file CHANGELOG.md",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "CHANGELOG.md"),
			wantAllowed: true,
		},
		{
			name:        "docs-update allowed on exact file LICENSE at root",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "LICENSE"),
			wantAllowed: true,
		},
		{
			name:        "docs-update denied on exact file LICENSE inside subdirectory",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "internal", "LICENSE"),
			wantAllowed: false,
		},
		{
			name:        "docs-update denied on production go file",
			cfg:         cfg,
			agent:       "docs-update",
			path:        filepath.Join(root, "internal", "config", "config.go"),
			wantAllowed: false,
		},

		// Segment wildcards (?, [], single *)
		{
			name:        "single-char wildcard ? matches single char",
			cfg:         cfg,
			agent:       "wildcard-agent",
			path:        filepath.Join(root, "internal", "x.go"),
			wantAllowed: true,
		},
		{
			name:        "single-char wildcard ? does not match two chars",
			cfg:         cfg,
			agent:       "wildcard-agent",
			path:        filepath.Join(root, "internal", "xy.go"),
			wantAllowed: false,
		},
		{
			name:        "character class [ab] matches a.go",
			cfg:         cfg,
			agent:       "wildcard-agent",
			path:        filepath.Join(root, "pkg", "a.go"),
			wantAllowed: true,
		},
		{
			name:        "character class [ab] does not match c.go",
			cfg:         cfg,
			agent:       "wildcard-agent",
			path:        filepath.Join(root, "pkg", "c.go"),
			wantAllowed: false,
		},
		{
			name:        "single star *.txt matches root txt file",
			cfg:         cfg,
			agent:       "wildcard-agent",
			path:        filepath.Join(root, "notes.txt"),
			wantAllowed: true,
		},
		{
			name:        "single star *.txt does not cross directory boundary",
			cfg:         cfg,
			agent:       "wildcard-agent",
			path:        filepath.Join(root, "sub", "notes.txt"),
			wantAllowed: false,
		},

		// SEC-01: Path traversal & normalization & fail-closed outside root
		{
			name:        "SEC-01 traversal internal/../internal/hook/hook_test.go normalized and denied",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        root + "/internal/../internal/hook/hook_test.go",
			wantAllowed: false,
		},
		{
			name:        "SEC-01 dot-slash ./internal/hook/hook_test.go normalized and denied",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        root + "/./internal/hook/hook_test.go",
			wantAllowed: false,
		},
		{
			name:        "SEC-01 outside-root path denied fail-closed for deny-only agent",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        filepath.Join(filepath.Dir(root), "outside.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-01 outside-root test file denied fail-closed for allowlist agent",
			cfg:         cfg,
			agent:       "test-writer",
			path:        filepath.Join(filepath.Dir(root), "outside_test.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-01 absolute /etc/passwd denied fail-closed for RBAC-bound agent",
			cfg:         cfg,
			agent:       "dev-implementation",
			path:        "/etc/passwd",
			wantAllowed: false,
		},

		// SEC-04: Case-insensitivity & whitespace trimming on agent name
		{
			name:        "SEC-04 uppercase DEV-IMPLEMENTATION matches dev-implementation rule",
			cfg:         cfg,
			agent:       "DEV-IMPLEMENTATION",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-04 padded mixed-case Dev-Implementation matches dev-implementation rule",
			cfg:         cfg,
			agent:       "  Dev-Implementation  ",
			path:        filepath.Join(root, "internal", "hook", "hook_test.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-04 uppercase TEST-WRITER matches test-writer allowlist",
			cfg:         cfg,
			agent:       "  TEST-WRITER ",
			path:        filepath.Join(root, "internal", "hook", "hook.go"),
			wantAllowed: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotAllowed, reason := tt.cfg.CheckAgentWrite(tt.agent, tt.path)
			if gotAllowed != tt.wantAllowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (%v, %q), want allowed=%v", tt.agent, tt.path, gotAllowed, reason, tt.wantAllowed)
			}
			if !gotAllowed && strings.TrimSpace(reason) == "" {
				t.Errorf("CheckAgentWrite(%q, %q) returned allowed=false with empty reason", tt.agent, tt.path)
			}
			if gotAllowed && reason != "" {
				t.Errorf("CheckAgentWrite(%q, %q) returned allowed=true with non-empty reason %q", tt.agent, tt.path, reason)
			}
		})
	}
}

func TestCheckAgentWriteSymlinks(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()

	hookDir := filepath.Join(root, "internal", "hook")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		t.Fatalf("mkdir hookDir: %v", err)
	}
	testFile := filepath.Join(hookDir, "hook_test.go")
	if err := os.WriteFile(testFile, []byte("package hook\n"), 0o644); err != nil {
		t.Fatalf("write testFile: %v", err)
	}
	prodFile := filepath.Join(hookDir, "hook.go")
	if err := os.WriteFile(prodFile, []byte("package hook\n"), 0o644); err != nil {
		t.Fatalf("write prodFile: %v", err)
	}

	// Symlink named like a production file pointing to a denied test file.
	linkToTest := filepath.Join(root, "internal", "link.go")
	if err := os.Symlink(testFile, linkToTest); err != nil {
		t.Fatalf("symlink linkToTest: %v", err)
	}

	// Symlink named like a test file pointing to a production file.
	linkToProd := filepath.Join(root, "internal", "disguised_test.go")
	if err := os.Symlink(prodFile, linkToProd); err != nil {
		t.Fatalf("symlink linkToProd: %v", err)
	}

	// Symlink pointing to an outside file named like a test file.
	outsideTest := filepath.Join(outsideDir, "evil_test.go")
	if err := os.WriteFile(outsideTest, []byte("package evil\n"), 0o644); err != nil {
		t.Fatalf("write outsideTest: %v", err)
	}
	escapeFileLink := filepath.Join(root, "internal", "escape_test.go")
	if err := os.Symlink(outsideTest, escapeFileLink); err != nil {
		t.Fatalf("symlink escapeFileLink: %v", err)
	}

	// Symlink directory pointing outside root (with nonexistent child).
	escapeDirLink := filepath.Join(root, "internal", "escape_dir")
	if err := os.Symlink(outsideDir, escapeDirLink); err != nil {
		t.Fatalf("symlink escapeDirLink: %v", err)
	}

	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation", "test-writer"],
		"agent_permissions": {
			"dev-implementation": {
				"deny": ["**/*_test.go"]
			},
			"test-writer": {
				"allow": ["**/*_test.go"]
			}
		}
	}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name        string
		agent       string
		path        string
		wantAllowed bool
	}{
		{
			name:        "SEC-02 dev-implementation blocked via symlink to denied test file",
			agent:       "dev-implementation",
			path:        linkToTest,
			wantAllowed: false,
		},
		{
			name:        "SEC-02 test-writer blocked via test-named symlink to production file",
			agent:       "test-writer",
			path:        linkToProd,
			wantAllowed: false,
		},
		{
			name:        "SEC-02 test-writer blocked via symlink escaping outside repo",
			agent:       "test-writer",
			path:        escapeFileLink,
			wantAllowed: false,
		},
		{
			name:        "SEC-02 dev-implementation blocked via directory symlink escaping outside repo",
			agent:       "dev-implementation",
			path:        filepath.Join(escapeDirLink, "new_sub", "file.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 test-writer allowed via symlink whose resolved target is a test file inside repo",
			agent:       "test-writer",
			path:        linkToTest,
			wantAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotAllowed, reason := cfg.CheckAgentWrite(tt.agent, tt.path)
			if gotAllowed != tt.wantAllowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (%v, %q), want allowed=%v", tt.agent, tt.path, gotAllowed, reason, tt.wantAllowed)
			}
		})
	}
}

func TestCheckAgentWritePathologicalGlobComplexity(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"agent_permissions": {
			"dev-implementation": {
				"deny": [
					"**/**/**/**/**/**/**/**/**/**",
					"a/**/a/**/a/**/a/**/a/**/a/**/a/**/a/**/*_test.go"
				]
			},
			"test-writer": {
				"allow": [
					"**/**/**/**/**/**/**/**/**/*_test.go",
					"a/**/a/**/a/**/a/**/a/**/a/**/a/**/b_test.go"
				]
			}
		}
	}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	deepNonMatching := filepath.Join(root, "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "a", "file.go")

	start := time.Now()
	allowed, reason := cfg.CheckAgentWrite("test-writer", deepNonMatching)
	elapsed := time.Since(start)

	if allowed {
		t.Errorf("expected deep non-matching path to be denied for test-writer")
	}
	if reason == "" {
		t.Errorf("expected non-empty reason on denial")
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("SEC-05 pathological glob took %v (possible exponential backtracking)", elapsed)
	}

	start = time.Now()
	allowed, _ = cfg.CheckAgentWrite("dev-implementation", deepNonMatching)
	elapsed = time.Since(start)
	if allowed {
		t.Errorf("expected multi-** deny rule to deny path")
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("SEC-05 multi-** deny rule took %v (possible exponential backtracking)", elapsed)
	}
}

func TestCheckAgentWriteDanglingSymlinksAndLoops(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()

	hookDir := filepath.Join(root, "internal", "hook")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		t.Fatalf("mkdir hookDir: %v", err)
	}

	// 1. Dangling symlink inside repo pointing to non-existent outside-root file.
	danglingOutsideFile := filepath.Join(root, "internal", "escape_test.go")
	if err := os.Symlink(filepath.Join(outsideDir, "new.go"), danglingOutsideFile); err != nil {
		t.Fatalf("symlink danglingOutsideFile: %v", err)
	}

	// 2. Dangling symlink with non-test name pointing to non-existent *_test.go file.
	danglingToTest := filepath.Join(root, "internal", "helper.go")
	if err := os.Symlink(filepath.Join(hookDir, "new_test.go"), danglingToTest); err != nil {
		t.Fatalf("symlink danglingToTest: %v", err)
	}

	// 3. Dangling symlink with test name pointing to non-existent production file.
	danglingToProd := filepath.Join(root, "internal", "fake_test.go")
	if err := os.Symlink(filepath.Join(hookDir, "backdoor.go"), danglingToProd); err != nil {
		t.Fatalf("symlink danglingToProd: %v", err)
	}

	// 4. Dangling directory symlink pointing outside repo.
	danglingOutsideDir := filepath.Join(root, "internal", "outlink")
	if err := os.Symlink(filepath.Join(outsideDir, "nonexistent"), danglingOutsideDir); err != nil {
		t.Fatalf("symlink danglingOutsideDir: %v", err)
	}

	// 5. Circular symlink loops (both production-named and test-named).
	loopA := filepath.Join(root, "internal", "loop_a.go")
	loopB := filepath.Join(root, "internal", "loop_b.go")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatalf("symlink loopA: %v", err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatalf("symlink loopB: %v", err)
	}

	loopATest := filepath.Join(root, "internal", "loop_a_test.go")
	loopBTest := filepath.Join(root, "internal", "loop_b_test.go")
	if err := os.Symlink(loopBTest, loopATest); err != nil {
		t.Fatalf("symlink loopATest: %v", err)
	}
	if err := os.Symlink(loopATest, loopBTest); err != nil {
		t.Fatalf("symlink loopBTest: %v", err)
	}

	// 6. Relative dangling symlink inside repo pointing to non-existent *_test.go.
	relDanglingToTest := filepath.Join(root, "internal", "rel_helper.go")
	if err := os.Symlink(filepath.Join("hook", "rel_new_test.go"), relDanglingToTest); err != nil {
		t.Fatalf("symlink relDanglingToTest: %v", err)
	}

	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation", "test-writer"],
		"agent_permissions": {
			"dev-implementation": {
				"deny": ["**/*_test.go"]
			},
			"test-writer": {
				"allow": ["**/*_test.go"]
			}
		}
	}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name  string
		agent string
		path  string
	}{
		{
			name:  "FINDING-01 dangling symlink to non-existent outside-root file denied for test-writer",
			agent: "test-writer",
			path:  danglingOutsideFile,
		},
		{
			name:  "FINDING-01 dangling symlink to non-existent outside-root file denied for dev-implementation",
			agent: "dev-implementation",
			path:  danglingOutsideFile,
		},
		{
			name:  "FINDING-01 dangling non-test symlink to non-existent test file denied for dev-implementation",
			agent: "dev-implementation",
			path:  danglingToTest,
		},
		{
			name:  "FINDING-01 relative dangling non-test symlink to non-existent test file denied for dev-implementation",
			agent: "dev-implementation",
			path:  relDanglingToTest,
		},
		{
			name:  "FINDING-01 dangling test-named symlink to non-existent production file denied for test-writer",
			agent: "test-writer",
			path:  danglingToProd,
		},
		{
			name:  "FINDING-01 dangling directory symlink pointing outside repo denied for test-writer",
			agent: "test-writer",
			path:  filepath.Join(danglingOutsideDir, "foo_test.go"),
		},
		{
			name:  "FINDING-01 dangling directory symlink pointing outside repo denied for dev-implementation",
			agent: "dev-implementation",
			path:  filepath.Join(danglingOutsideDir, "foo.go"),
		},
		{
			name:  "FINDING-01 circular symlink loop fails closed for dev-implementation",
			agent: "dev-implementation",
			path:  loopA,
		},
		{
			name:  "FINDING-01 circular test-named symlink loop fails closed for test-writer",
			agent: "test-writer",
			path:  loopATest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, reason := cfg.CheckAgentWrite(tt.agent, tt.path)
			if allowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (true, %q), want allowed=false", tt.agent, tt.path, reason)
			}
			if strings.TrimSpace(reason) == "" {
				t.Errorf("CheckAgentWrite(%q, %q) returned empty reason on denial", tt.agent, tt.path)
			}
		})
	}
}

func TestCheckAgentWriteEmptyAndNullPaths(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation", "test-writer"],
		"agent_permissions": {
			"dev-implementation": {
				"deny": ["**/*_test.go"]
			},
			"test-writer": {
				"allow": ["**/*_test.go"]
			}
		}
	}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Shift process CWD inside cfg.Root() to verify empty absPath does NOT resolve to "." and allow.
	t.Chdir(root)

	tests := []struct {
		name  string
		agent string
		path  string
	}{
		{
			name:  "FINDING-02 empty path fails closed for dev-implementation inside root CWD",
			agent: "dev-implementation",
			path:  "",
		},
		{
			name:  "FINDING-02 whitespace path fails closed for dev-implementation inside root CWD",
			agent: "dev-implementation",
			path:  "   ",
		},
		{
			name:  "FINDING-02 empty path fails closed for test-writer inside root CWD",
			agent: "test-writer",
			path:  "",
		},
		{
			name:  "FINDING-06 NUL byte in absPath fails closed for dev-implementation",
			agent: "dev-implementation",
			path:  filepath.Join(root, "internal", "file\x00.go"),
		},
		{
			name:  "FINDING-06 NUL byte in absPath fails closed for test-writer",
			agent: "test-writer",
			path:  filepath.Join(root, "internal", "file\x00_test.go"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, reason := cfg.CheckAgentWrite(tt.agent, tt.path)
			if allowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (true, %q), want allowed=false", tt.agent, tt.path, reason)
			}
			if strings.TrimSpace(reason) == "" {
				t.Errorf("CheckAgentWrite(%q, %q) returned empty reason on denial", tt.agent, tt.path)
			}
		})
	}
}

func TestCheckAgentWriteBackslashPaths(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation", "docs-update"],
		"agent_permissions": {
			"dev-implementation": {
				"deny": ["**/*_test.go"]
			},
			"docs-update": {
				"allow": ["docs-ai/**"]
			}
		}
	}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	t.Chdir(root)

	tests := []struct {
		name        string
		agent       string
		path        string
		wantAllowed bool
	}{
		{
			name:        "FINDING-04 relative backslash test path denied for dev-implementation",
			agent:       "dev-implementation",
			path:        `internal\hook\hook_test.go`,
			wantAllowed: false,
		},
		{
			name:        "FINDING-04 relative backslash traversal test path denied for dev-implementation",
			agent:       "dev-implementation",
			path:        `internal\..\internal\hook\hook_test.go`,
			wantAllowed: false,
		},
		{
			name:        "FINDING-04 root-prefixed backslash test path denied for dev-implementation",
			agent:       "dev-implementation",
			path:        filepath.Join(root, `internal\hook\hook_test.go`),
			wantAllowed: false,
		},
		{
			name:        "FINDING-04 relative backslash docs path allowed for docs-update",
			agent:       "docs-update",
			path:        `docs-ai\report.md`,
			wantAllowed: true,
		},
		{
			name:        "FINDING-04 root-prefixed backslash docs path allowed for docs-update",
			agent:       "docs-update",
			path:        filepath.Join(root, `docs-ai\report.md`),
			wantAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, reason := cfg.CheckAgentWrite(tt.agent, tt.path)
			if allowed != tt.wantAllowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (%v, %q), want allowed=%v", tt.agent, tt.path, allowed, reason, tt.wantAllowed)
			}
		})
	}
}

func TestCheckAgentWriteRelativeParentDanglingInSymlinkDir(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()

	// Scenario 1: outside-repo escape via symlinked directory + relative ".." dangling symlink.
	outsideSub := filepath.Join(outsideDir, "sub")
	if err := os.MkdirAll(outsideSub, 0o755); err != nil {
		t.Fatalf("mkdir outsideSub: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "internal"), 0o755); err != nil {
		t.Fatalf("mkdir internal: %v", err)
	}
	symOutsideDir := filepath.Join(root, "internal", "symdir")
	if err := os.Symlink(outsideSub, symOutsideDir); err != nil {
		t.Fatalf("symlink symOutsideDir: %v", err)
	}
	// <outsideDir>/sub/dangling_test.go -> ../escape_test.go (non-existent outside repo)
	if err := os.Symlink("../escape_test.go", filepath.Join(outsideSub, "dangling_test.go")); err != nil {
		t.Fatalf("symlink dangling_test.go: %v", err)
	}

	// Scenario 2: intra-repo privilege escalation (docs-update writing production .go in internal/).
	hookDir := filepath.Join(root, "internal", "hook")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		t.Fatalf("mkdir hookDir: %v", err)
	}
	docsDir := filepath.Join(root, "docs-ai")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatalf("mkdir docsDir: %v", err)
	}
	docsSymDir := filepath.Join(docsDir, "symdir")
	if err := os.Symlink(hookDir, docsSymDir); err != nil {
		t.Fatalf("symlink docsSymDir: %v", err)
	}
	// <root>/internal/hook/dangling.md -> ../backdoor.go (non-existent internal/backdoor.go)
	if err := os.Symlink("../backdoor.go", filepath.Join(hookDir, "dangling.md")); err != nil {
		t.Fatalf("symlink dangling.md: %v", err)
	}

	writeConfig(t, root, `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["test-writer", "docs-update"],
		"agent_permissions": {
			"test-writer": {
				"allow": ["**/*_test.go"]
			},
			"docs-update": {
				"allow": ["docs-ai/**"]
			}
		}
	}`)

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name  string
		agent string
		path  string
	}{
		{
			name:  "FINDING-01b outside-repo escape via symlinked dir + relative parent dangling symlink denied for test-writer",
			agent: "test-writer",
			path:  filepath.Join(symOutsideDir, "dangling_test.go"),
		},
		{
			name:  "FINDING-01b intra-repo privilege escalation via symlinked dir + relative parent dangling symlink denied for docs-update",
			agent: "docs-update",
			path:  filepath.Join(docsSymDir, "dangling.md"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, reason := cfg.CheckAgentWrite(tt.agent, tt.path)
			if allowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (true, %q), want allowed=false", tt.agent, tt.path, reason)
			}
			if strings.TrimSpace(reason) == "" {
				t.Errorf("CheckAgentWrite(%q, %q) returned empty reason on denial", tt.agent, tt.path)
			}
		})
	}
}
