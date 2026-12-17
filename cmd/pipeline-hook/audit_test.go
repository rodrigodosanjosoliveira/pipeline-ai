package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

func TestHookAuditLogsEveryDenyAndRespectsLogAllow(t *testing.T) {
	tests := []struct {
		name               string
		cfg                string
		agent              string
		relPath            string
		withActiveDelivery bool
		expiredDelivery    bool
		wantAllowed        bool
		wantLogged         bool
		wantDecision       string
		wantDeliveryID     string
		wantRelTarget      string
	}{
		{
			name:           "main session deny on protected path logs 1 deny entry",
			cfg:            rbacCfgBody,
			agent:          "",
			relPath:        filepath.Join("internal", "auth", "token.go"),
			wantAllowed:    false,
			wantLogged:     true,
			wantDecision:   "deny",
			wantDeliveryID: "",
			wantRelTarget:  "internal/auth/token.go",
		},
		{
			name:           "unauthorized agent pm-triage deny logs 1 deny entry",
			cfg:            rbacCfgBody,
			agent:          "pm-triage",
			relPath:        filepath.Join("internal", "hook", "hook.go"),
			wantAllowed:    false,
			wantLogged:     true,
			wantDecision:   "deny",
			wantDeliveryID: "",
			wantRelTarget:  "internal/hook/hook.go",
		},
		{
			name:               "RBAC deny with active delivery logs delivery_id",
			cfg:                rbacCfgBody,
			agent:              "dev-implementation",
			relPath:            filepath.Join("internal", "hook", "hook_test.go"),
			withActiveDelivery: true,
			wantAllowed:        false,
			wantLogged:         true,
			wantDecision:       "deny",
			wantDeliveryID:     "DEL-070",
			wantRelTarget:      "internal/hook/hook_test.go",
		},
		{
			name:               "immutable path deny logs 1 deny entry",
			cfg:                rbacCfgBody,
			agent:              "docs-update",
			relPath:            "AGENTS.md",
			withActiveDelivery: true,
			wantAllowed:        false,
			wantLogged:         true,
			wantDecision:       "deny",
			wantDeliveryID:     "DEL-070",
			wantRelTarget:      "AGENTS.md",
		},
		{
			name:            "expired active delivery deny logs delivery_id",
			cfg:             rbacCfgBody,
			agent:           "",
			relPath:         filepath.Join("internal", "hook", "hook.go"),
			expiredDelivery: true,
			wantAllowed:     false,
			wantLogged:      true,
			wantDecision:    "deny",
			wantDeliveryID:  "DEL-070",
			wantRelTarget:   "internal/hook/hook.go",
		},
		{
			name:        "allow does NOT append by default (log_allow=false)",
			cfg:         rbacCfgBody,
			agent:       "dev-implementation",
			relPath:     filepath.Join("internal", "hook", "hook.go"),
			wantAllowed: true,
			wantLogged:  false,
		},
		{
			name:        "allow on unprotected path does NOT append by default",
			cfg:         rbacCfgBody,
			agent:       "",
			relPath:     "README.md",
			wantAllowed: true,
			wantLogged:  false,
		},
		{
			name: "allow DOES append when hook_audit.log_allow is true",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"hook_audit": {
					"log_allow": true
				}
			}`,
			agent:              "dev-implementation",
			relPath:            filepath.Join("internal", "hook", "hook.go"),
			withActiveDelivery: true,
			wantAllowed:        true,
			wantLogged:         true,
			wantDecision:       "allow",
			wantDeliveryID:     "DEL-070",
			wantRelTarget:      "internal/hook/hook.go",
		},
		{
			name: "hook_audit.enabled=false still denies but writes no audit log",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"hook_audit": {
					"enabled": false
				}
			}`,
			agent:       "",
			relPath:     filepath.Join("internal", "hook", "hook.go"),
			wantAllowed: false,
			wantLogged:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, protocol := range []string{"antigravity", "legacy"} {
				t.Run(protocol, func(t *testing.T) {
					root := setupProject(t, tt.cfg)
					if tt.withActiveDelivery {
						setActiveDelivery(t, root, "DEL-070", "TASK-070", time.Now().Add(1*time.Hour))
					}
					if tt.expiredDelivery {
						setActiveDelivery(t, root, "DEL-070", "TASK-070", time.Now().Add(-15*time.Minute))
					}

					target := filepath.Join(root, tt.relPath)
					var payload string
					if protocol == "antigravity" {
						payload = buildAntigravityPayload(root, tt.agent, target)
					} else {
						payload = buildLegacyPayload(root, tt.agent, target)
					}

					var stdout, stderr bytes.Buffer
					gotExit := run(strings.NewReader(payload), &stdout, &stderr)

					if protocol == "antigravity" {
						wantDec := "deny"
						if tt.wantAllowed {
							wantDec = "allow"
						}
						if gotExit != exitAllow || !strings.Contains(stdout.String(), `"decision":"`+wantDec+`"`) {
							t.Fatalf("antigravity exit=%d stdout=%s, want decision %q", gotExit, stdout.String(), wantDec)
						}
					} else {
						wantExit := exitBlock
						if tt.wantAllowed {
							wantExit = exitAllow
						}
						if gotExit != wantExit {
							t.Fatalf("legacy exit=%d, want %d (stderr=%s)", gotExit, wantExit, stderr.String())
						}
					}

					auditPath := filepath.Join(root, filepath.FromSlash(config.DefaultHookAuditPath))
					entries, err := audit.ReadEntries(auditPath)
					if err != nil {
						t.Fatalf("ReadEntries(%s): %v", auditPath, err)
					}

					if !tt.wantLogged {
						if len(entries) != 0 {
							t.Fatalf("expected 0 audit entries, got %d: %+v", len(entries), entries)
						}
						return
					}

					if len(entries) != 1 {
						t.Fatalf("expected 1 audit entry, got %d", len(entries))
					}
					e := entries[0]
					if e.Decision != tt.wantDecision {
						t.Errorf("Decision = %q, want %q", e.Decision, tt.wantDecision)
					}
					if e.AgentType != tt.agent {
						t.Errorf("AgentType = %q, want %q", e.AgentType, tt.agent)
					}
					if e.TargetPath != tt.wantRelTarget {
						t.Errorf("TargetPath = %q, want %q", e.TargetPath, tt.wantRelTarget)
					}
					if e.DeliveryID != tt.wantDeliveryID {
						t.Errorf("DeliveryID = %q, want %q", e.DeliveryID, tt.wantDeliveryID)
					}
					if e.Tool == "" || e.TS == "" || e.Reason == "" {
						t.Errorf("expected non-empty Tool/TS/Reason, got %+v", e)
					}
					if err := audit.VerifyChain(entries); err != nil {
						t.Errorf("VerifyChain failed: %v", err)
					}
				})
			}
		})
	}
}

func TestHookAuditSelfTamperingProtection(t *testing.T) {
	tests := []struct {
		name               string
		agent              string
		withActiveDelivery bool
		targetBuilder      func(t *testing.T, root string) string
	}{
		{
			name:               "SEC-01 main session with active delivery cannot edit active audit log",
			agent:              "",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
			},
		},
		{
			name:               "SEC-01 dev-implementation cannot edit active audit log",
			agent:              "dev-implementation",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
			},
		},
		{
			name:               "SEC-01 test-writer cannot edit active audit log",
			agent:              "test-writer",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
			},
		},
		{
			name:               "SEC-01 docs-update cannot edit active audit log",
			agent:              "docs-update",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
			},
		},
		{
			name:               "SEC-01 unlisted-editor cannot edit rotated backup .1",
			agent:              "unlisted-editor",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return filepath.Join(root, ".pipeline-state", "hook-audit.jsonl.1")
			},
		},
		{
			name:               "SEC-01 main session with active delivery cannot edit rotated backup .2 via relative path",
			agent:              "",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return ".pipeline-state/hook-audit.jsonl.2"
			},
		},
		{
			name:               "SEC-01 traversal path to audit log is blocked",
			agent:              "dev-implementation",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return root + "/internal/../.pipeline-state/hook-audit.jsonl"
			},
		},
		{
			name:               "SEC-01 backslash path to audit log is blocked",
			agent:              "dev-implementation",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return `.pipeline-state\hook-audit.jsonl`
			},
		},
		{
			name:               "SEC-01 dangling symlink pointing to audit log is blocked",
			agent:              "dev-implementation",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				link := filepath.Join(root, "notes.txt")
				target := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
				if err := os.Symlink(target, link); err != nil {
					t.Fatalf("symlink: %v", err)
				}
				return link
			},
		},
		{
			name:               "SEC-01 symlink pointing to backup .1 is blocked",
			agent:              "unlisted-editor",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				link := filepath.Join(root, "backup_link.txt")
				target := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl.1")
				if err := os.Symlink(target, link); err != nil {
					t.Fatalf("symlink: %v", err)
				}
				return link
			},
		},
		{
			name:               "SEC-01 BLOCKER-1 dev-implementation targeting uppercase .pipeline-state/HOOK-AUDIT.JSONL is blocked",
			agent:              "dev-implementation",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return filepath.Join(root, ".pipeline-state", "HOOK-AUDIT.JSONL")
			},
		},
		{
			name:               "SEC-01 BLOCKER-1 main session with active delivery targeting mixed-case .Pipeline-State/Hook-Audit.jsonl.1 is blocked",
			agent:              "",
			withActiveDelivery: true,
			targetBuilder: func(t *testing.T, root string) string {
				return ".Pipeline-State/Hook-Audit.jsonl.1"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, protocol := range []string{"antigravity", "legacy"} {
				t.Run(protocol, func(t *testing.T) {
					root := setupProject(t, rbacCfgBody)
					if tt.withActiveDelivery {
						setActiveDelivery(t, root, "DEL-070", "TASK-070", time.Now().Add(1*time.Hour))
					}
					target := tt.targetBuilder(t, root)

					var payload string
					if protocol == "antigravity" {
						payload = buildAntigravityPayload(root, tt.agent, target)
					} else {
						payload = buildLegacyPayload(root, tt.agent, target)
					}

					var stdout, stderr bytes.Buffer
					gotExit := run(strings.NewReader(payload), &stdout, &stderr)

					if protocol == "antigravity" {
						if gotExit != exitAllow || !strings.Contains(stdout.String(), `"decision":"deny"`) {
							t.Fatalf("antigravity expected deny for audit tampering, got exit=%d stdout=%s", gotExit, stdout.String())
						}
					} else {
						if gotExit != exitBlock {
							t.Fatalf("legacy expected exitBlock for audit tampering, got %d (stderr=%s)", gotExit, stderr.String())
						}
					}

					// SEC-01: The tampering attempt itself MUST be recorded in the audit log.
					auditPath := filepath.Join(root, filepath.FromSlash(config.DefaultHookAuditPath))
					entries, err := audit.ReadEntries(auditPath)
					if err != nil {
						t.Fatalf("ReadEntries: %v", err)
					}
					if len(entries) != 1 {
						t.Fatalf("expected tampering attempt to be logged (1 entry), got %d", len(entries))
					}
					if entries[0].Decision != "deny" {
						t.Errorf("tampering entry Decision = %q, want deny", entries[0].Decision)
					}
					if err := audit.VerifyChain(entries); err != nil {
						t.Errorf("VerifyChain failed after recording tampering attempt: %v", err)
					}
				})
			}
		})
	}
}

func TestHookAuditZeroSecretsAndNoContentLeakage(t *testing.T) {
	const secretAPIKey = "SUPER_SECRET_API_KEY_99999"
	const secretPrivateKey = "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0\n-----END PRIVATE KEY-----"

	cfgWithAllow := `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation"],
		"hook_audit": {
			"log_allow": true
		}
	}`
	root := setupProject(t, cfgWithAllow)

	// 1. Denied write_to_file carrying CodeContent with secrets.
	denyPayload := fmt.Sprintf(`{
		"toolCall": {
			"name": "write_to_file",
			"args": {
				"TargetFile": %q,
				"CodeContent": %q
			}
		},
		"workspacePaths": [%q]
	}`, filepath.Join(root, "internal", "auth", "secrets.go"), "const key = "+secretAPIKey, root)

	var stdout, stderr bytes.Buffer
	_ = run(strings.NewReader(denyPayload), &stdout, &stderr)

	// 2. Allowed replace_file_content carrying ReplacementContent with secrets.
	allowPayload := fmt.Sprintf(`{
		"toolCall": {
			"name": "replace_file_content",
			"args": {
				"TargetFile": %q,
				"ReplacementContent": %q,
				"content": %q
			}
		},
		"workspacePaths": [%q],
		"subagentId": "dev-implementation"
	}`, filepath.Join(root, "internal", "auth", "ok.go"), secretPrivateKey, secretAPIKey, root)

	stdout.Reset()
	stderr.Reset()
	_ = run(strings.NewReader(allowPayload), &stdout, &stderr)

	auditPath := filepath.Join(root, filepath.FromSlash(config.DefaultHookAuditPath))
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", auditPath, err)
	}
	text := string(raw)

	// SEC-04: Secrets and file contents must NEVER appear in the JSONL audit log.
	if strings.Contains(text, secretAPIKey) || strings.Contains(text, "BEGIN PRIVATE KEY") {
		t.Fatalf("SEC-04 VIOLATION: file content/secret leaked into audit log:\n%s", text)
	}

	entries, err := audit.ReadEntries(auditPath)
	if err != nil {
		t.Fatalf("ReadEntries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries (1 deny + 1 allow), got %d", len(entries))
	}
	if err := audit.VerifyChain(entries); err != nil {
		t.Errorf("VerifyChain failed: %v", err)
	}
}

func TestHookAuditMalformedConfigFailsClosed(t *testing.T) {
	tests := []struct {
		name string
		cfg  string
	}{
		{
			name: "SEC-05 traversal hook_audit.path fails closed",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"hook_audit": {"path": "../outside.jsonl"}
			}`,
		},
		{
			name: "SEC-05 absolute hook_audit.path fails closed",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"hook_audit": {"path": "/etc/audit.jsonl"}
			}`,
		},
		{
			name: "SEC-05 negative max_bytes fails closed",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"hook_audit": {"max_bytes": -10}
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, tt.cfg)
			target := filepath.Join(root, "internal", "hook", "hook.go")

			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(buildAntigravityPayload(root, "dev-implementation", target)), &stdout, &stderr)
			if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"deny"`) {
				t.Errorf("antigravity expected fail-closed deny, got exit=%d stdout=%s", got, stdout.String())
			}

			stdout.Reset()
			stderr.Reset()
			got = run(strings.NewReader(buildLegacyPayload(root, "dev-implementation", target)), &stdout, &stderr)
			if got != exitBlock {
				t.Errorf("legacy expected fail-closed exitBlock, got %d (stderr=%s)", got, stderr.String())
			}
		})
	}
}

func TestHookAuditIntermediateAncestorSymlinkWarningAndNoEscape(t *testing.T) {
	const cfgCustom = `{
		"version": 1,
		"project_type": "cli",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation"],
		"hook_audit": {
			"path": "logs/audit/hook-audit.jsonl"
		}
	}`

	for _, protocol := range []string{"antigravity", "legacy"} {
		t.Run("SEC-02 BLOCKER-2 "+protocol, func(t *testing.T) {
			root := setupProject(t, cfgCustom)
			outsideDir := t.TempDir()

			// Plant intermediate ancestor symlink <root>/logs -> <outsideDir>.
			if err := os.Symlink(outsideDir, filepath.Join(root, "logs")); err != nil {
				t.Fatalf("symlink logs: %v", err)
			}

			target := filepath.Join(root, "internal", "hook", "hook.go")
			var payload string
			if protocol == "antigravity" {
				payload = buildAntigravityPayload(root, "", target)
			} else {
				payload = buildLegacyPayload(root, "", target)
			}

			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(payload), &stdout, &stderr)

			if protocol == "antigravity" {
				if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"deny"`) {
					t.Fatalf("antigravity expected deny, got exit=%d stdout=%s", got, stdout.String())
				}
			} else {
				if got != exitBlock {
					t.Fatalf("legacy expected exitBlock, got %d (stderr=%s)", got, stderr.String())
				}
			}

			// Must emit a warning on stderr about audit log failure.
			errOut := strings.ToLower(stderr.String())
			if !strings.Contains(errOut, "warning") || !strings.Contains(errOut, "audit") {
				t.Errorf("expected audit warning on stderr, got:\n%s", stderr.String())
			}

			// Must NOT create <outsideDir>/audit or write any file outside root.
			if _, err := os.Stat(filepath.Join(outsideDir, "audit")); !os.IsNotExist(err) {
				t.Fatalf("outsideDir/audit was created via intermediate symlink: err=%v", err)
			}
			dirEntries, err := os.ReadDir(outsideDir)
			if err != nil {
				t.Fatalf("ReadDir(outsideDir): %v", err)
			}
			if len(dirEntries) != 0 {
				t.Fatalf("expected outsideDir to remain empty, found %d entries", len(dirEntries))
			}
		})
	}
}
