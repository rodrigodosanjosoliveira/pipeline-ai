package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const rbacCfgBody = `{
  "version": 1,
  "project_type": "cli",
  "protected_paths": ["internal/", "cmd/"],
  "immutable_paths": [".pipeline-ai.json", "AGENTS.md"],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update", "unlisted-editor"],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["**/*_test.go"]
    },
    "test-writer": {
      "allow": ["**/*_test.go", "**/testdata/**"]
    },
    "docs-update": {
      "allow": ["docs-ai/**", "docs/**", "**/*.md", "CHANGELOG.md"]
    },
    "pm-triage": {
      "allow": ["internal/**"]
    }
  }
}`

func buildAntigravityPayload(root, agent, target string) string {
	return fmt.Sprintf(`{
		"toolCall": {"name": "write_to_file", "args": {"TargetFile": %q}},
		"workspacePaths": [%q],
		"subagentId": %q
	}`, target, root, agent)
}

func buildLegacyPayload(root, agent, target string) string {
	return fmt.Sprintf(`{
		"tool_name": "Edit",
		"agent_type": %q,
		"cwd": %q,
		"tool_input": {"file_path": %q}
	}`, agent, root, target)
}

func TestAgentRBACHookEnforcement(t *testing.T) {
	tests := []struct {
		name               string
		agent              string
		relPath            string
		withActiveDelivery bool
		wantAllowed        bool
		wantReasonContains []string
	}{
		{
			name:               "dev-implementation blocked on protected test file",
			agent:              "dev-implementation",
			relPath:            filepath.Join("internal", "hook", "hook_test.go"),
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac", "dev-implementation"},
		},
		{
			name:               "dev-implementation blocked on root test file outside protected_paths",
			agent:              "dev-implementation",
			relPath:            "main_test.go",
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac", "dev-implementation"},
		},
		{
			name:        "dev-implementation allowed on production file",
			agent:       "dev-implementation",
			relPath:     filepath.Join("internal", "hook", "hook.go"),
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on nested test file",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "hook", "hook_test.go"),
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on root test file",
			agent:       "test-writer",
			relPath:     "main_test.go",
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on testdata fixture",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "config", "testdata", "sample.json"),
			wantAllowed: true,
		},
		{
			name:               "test-writer blocked on production go file",
			agent:              "test-writer",
			relPath:            filepath.Join("internal", "hook", "hook.go"),
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac", "test-writer"},
		},
		{
			name:               "test-writer blocked on unprotected README.md",
			agent:              "test-writer",
			relPath:            "README.md",
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac", "test-writer"},
		},
		{
			name:        "docs-update allowed on docs-ai report",
			agent:       "docs-update",
			relPath:     filepath.Join("docs-ai", "deliveries", "DEL-068", "report.md"),
			wantAllowed: true,
		},
		{
			name:        "docs-update allowed on README.md",
			agent:       "docs-update",
			relPath:     "README.md",
			wantAllowed: true,
		},
		{
			name:               "docs-update blocked on internal go file",
			agent:              "docs-update",
			relPath:            filepath.Join("internal", "hook", "hook.go"),
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac", "docs-update"},
		},
		{
			name:        "unlisted editor agent retains backward compatibility on protected path",
			agent:       "unlisted-editor",
			relPath:     filepath.Join("internal", "hook", "hook_test.go"),
			wantAllowed: true,
		},
		{
			name:               "SEC-03 active delivery does NOT bypass RBAC deny for dev-implementation",
			agent:              "dev-implementation",
			relPath:            filepath.Join("internal", "hook", "hook_test.go"),
			withActiveDelivery: true,
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac"},
		},
		{
			name:               "SEC-03 active delivery does NOT bypass RBAC allowlist for test-writer",
			agent:              "test-writer",
			relPath:            filepath.Join("internal", "hook", "hook.go"),
			withActiveDelivery: true,
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac"},
		},
		{
			name:               "SEC-03 immutable_paths overrides docs-update allowlist even with active delivery",
			agent:              "docs-update",
			relPath:            "AGENTS.md",
			withActiveDelivery: true,
			wantAllowed:        false,
			wantReasonContains: []string{"immutable"},
		},
		{
			name:               "SEC-04 uppercase padded agent still enforces RBAC",
			agent:              "  DEV-IMPLEMENTATION  ",
			relPath:            filepath.Join("internal", "hook", "hook_test.go"),
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac"},
		},
		{
			name:               "SEC-04 uppercase TEST-WRITER still enforces allowlist",
			agent:              "TEST-WRITER",
			relPath:            filepath.Join("internal", "hook", "hook.go"),
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "rbac"},
		},
		{
			name:               "SEC-06 non-editor agent in agent_permissions still blocked on protected_paths",
			agent:              "pm-triage",
			relPath:            filepath.Join("internal", "hook", "hook.go"),
			wantAllowed:        false,
			wantReasonContains: []string{"blocked", "pm-triage"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, protocol := range []string{"antigravity", "legacy"} {
				t.Run(protocol, func(t *testing.T) {
					root := setupProject(t, rbacCfgBody)
					if tt.withActiveDelivery {
						setActiveDelivery(t, root, "DEL-068", "TASK-068", time.Now().Add(1*time.Hour))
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
						if gotExit != exitAllow {
							t.Errorf("antigravity exit = %d, want %d (stderr: %s)", gotExit, exitAllow, stderr.String())
						}
						wantDecision := "deny"
						if tt.wantAllowed {
							wantDecision = "allow"
						}
						if !strings.Contains(stdout.String(), `"decision":"`+wantDecision+`"`) {
							t.Errorf("antigravity stdout = %s, want decision %q", stdout.String(), wantDecision)
						}
					} else {
						wantExit := exitBlock
						if tt.wantAllowed {
							wantExit = exitAllow
						}
						if gotExit != wantExit {
							t.Errorf("legacy exit = %d, want %d (stderr: %s)", gotExit, wantExit, stderr.String())
						}
					}

					if !tt.wantAllowed {
						combined := strings.ToLower(stdout.String() + "\n" + stderr.String())
						for _, substr := range tt.wantReasonContains {
							if !strings.Contains(combined, strings.ToLower(substr)) {
								t.Errorf("deny output missing %q:\nstdout: %s\nstderr: %s", substr, stdout.String(), stderr.String())
							}
						}
					}
				})
			}
		})
	}
}

func TestAgentRBACHookTraversalAndSymlinks(t *testing.T) {
	root := setupProject(t, rbacCfgBody)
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

	linkToTest := filepath.Join(root, "internal", "link.go")
	if err := os.Symlink(testFile, linkToTest); err != nil {
		t.Fatalf("symlink linkToTest: %v", err)
	}

	linkToProd := filepath.Join(root, "internal", "fake_test.go")
	if err := os.Symlink(prodFile, linkToProd); err != nil {
		t.Fatalf("symlink linkToProd: %v", err)
	}

	outsideTest := filepath.Join(outsideDir, "evil_test.go")
	if err := os.WriteFile(outsideTest, []byte("package evil\n"), 0o644); err != nil {
		t.Fatalf("write outsideTest: %v", err)
	}
	escapeLink := filepath.Join(root, "internal", "escape_test.go")
	if err := os.Symlink(outsideTest, escapeLink); err != nil {
		t.Fatalf("symlink escapeLink: %v", err)
	}

	tests := []struct {
		name   string
		agent  string
		target string
	}{
		{
			name:   "SEC-01 traversal to denied test file blocked",
			agent:  "dev-implementation",
			target: root + "/internal/../internal/hook/hook_test.go",
		},
		{
			name:   "SEC-01 outside-root write blocked for RBAC-bound agent",
			agent:  "dev-implementation",
			target: filepath.Join(outsideDir, "outside.go"),
		},
		{
			name:   "SEC-02 symlink inside repo pointing to denied test file blocked",
			agent:  "dev-implementation",
			target: linkToTest,
		},
		{
			name:   "SEC-02 test-named symlink pointing to production file blocked for test-writer",
			agent:  "test-writer",
			target: linkToProd,
		},
		{
			name:   "SEC-02 symlink pointing outside repo blocked for test-writer",
			agent:  "test-writer",
			target: escapeLink,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Antigravity protocol
			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(buildAntigravityPayload(root, tt.agent, tt.target)), &stdout, &stderr)
			if got != exitAllow {
				t.Errorf("antigravity exit = %d, want %d", got, exitAllow)
			}
			if !strings.Contains(stdout.String(), `"decision":"deny"`) {
				t.Errorf("antigravity expected deny, got: %s", stdout.String())
			}

			// Legacy CLI protocol
			stdout.Reset()
			stderr.Reset()
			got = run(strings.NewReader(buildLegacyPayload(root, tt.agent, tt.target)), &stdout, &stderr)
			if got != exitBlock {
				t.Errorf("legacy exit = %d, want %d (stderr: %s)", got, exitBlock, stderr.String())
			}
		})
	}
}

func TestAgentRBACHookMalformedConfigFailsClosed(t *testing.T) {
	tests := []struct {
		name string
		cfg  string
	}{
		{
			name: "SEC-05 traversal pattern in agent_permissions fails closed",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["../secret.go"]}
				}
			}`,
		},
		{
			name: "SEC-05 invalid glob syntax fails closed",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["test-writer"],
				"agent_permissions": {
					"test-writer": {"allow": ["[unclosed"]}
				}
			}`,
		},
		{
			name: "SEC-04 case-insensitive duplicate agent keys fail closed",
			cfg: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]},
					"Dev-Implementation": {"allow": ["internal/**"]}
				}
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
				t.Errorf("legacy expected fail-closed exitBlock, got %d (stderr: %s)", got, stderr.String())
			}
		})
	}
}

func TestAgentRBACHookDanglingSymlinksAndLoops(t *testing.T) {
	root := setupProject(t, rbacCfgBody)
	outsideDir := t.TempDir()

	hookDir := filepath.Join(root, "internal", "hook")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		t.Fatalf("mkdir hookDir: %v", err)
	}

	danglingOutsideFile := filepath.Join(root, "internal", "escape_test.go")
	if err := os.Symlink(filepath.Join(outsideDir, "new.go"), danglingOutsideFile); err != nil {
		t.Fatalf("symlink danglingOutsideFile: %v", err)
	}

	danglingToTest := filepath.Join(root, "internal", "helper.go")
	if err := os.Symlink(filepath.Join(hookDir, "new_test.go"), danglingToTest); err != nil {
		t.Fatalf("symlink danglingToTest: %v", err)
	}

	danglingToProd := filepath.Join(root, "internal", "fake_test.go")
	if err := os.Symlink(filepath.Join(hookDir, "backdoor.go"), danglingToProd); err != nil {
		t.Fatalf("symlink danglingToProd: %v", err)
	}

	danglingOutsideDir := filepath.Join(root, "internal", "outlink")
	if err := os.Symlink(filepath.Join(outsideDir, "nonexistent"), danglingOutsideDir); err != nil {
		t.Fatalf("symlink danglingOutsideDir: %v", err)
	}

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

	tests := []struct {
		name   string
		agent  string
		target string
	}{
		{
			name:   "FINDING-01 dangling symlink to non-existent outside-root file denied for test-writer",
			agent:  "test-writer",
			target: danglingOutsideFile,
		},
		{
			name:   "FINDING-01 dangling non-test symlink to non-existent test file denied for dev-implementation",
			agent:  "dev-implementation",
			target: danglingToTest,
		},
		{
			name:   "FINDING-01 dangling test-named symlink to non-existent production file denied for test-writer",
			agent:  "test-writer",
			target: danglingToProd,
		},
		{
			name:   "FINDING-01 dangling directory symlink pointing outside repo denied for test-writer",
			agent:  "test-writer",
			target: filepath.Join(danglingOutsideDir, "foo_test.go"),
		},
		{
			name:   "FINDING-01 circular symlink loop denied for dev-implementation",
			agent:  "dev-implementation",
			target: loopA,
		},
		{
			name:   "FINDING-01 circular test-named symlink loop denied for test-writer",
			agent:  "test-writer",
			target: loopATest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(buildAntigravityPayload(root, tt.agent, tt.target)), &stdout, &stderr)
			if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"deny"`) {
				t.Errorf("antigravity expected deny, got exit=%d stdout=%s stderr=%s", got, stdout.String(), stderr.String())
			}

			stdout.Reset()
			stderr.Reset()
			got = run(strings.NewReader(buildLegacyPayload(root, tt.agent, tt.target)), &stdout, &stderr)
			if got != exitBlock {
				t.Errorf("legacy expected exitBlock, got %d (stderr: %s)", got, stderr.String())
			}
		})
	}
}

func TestAgentRBACHookRelativePathsUnderShiftedCWD(t *testing.T) {
	root := setupProject(t, rbacCfgBody)
	docsDir := filepath.Join(root, "docs-ai")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatalf("mkdir docsDir: %v", err)
	}
	outsideCWD := t.TempDir()

	cwdVariants := []struct {
		name string
		dir  string
	}{
		{name: "cwd inside docs-ai subdir", dir: docsDir},
		{name: "cwd completely outside repo", dir: outsideCWD},
	}

	cases := []struct {
		name               string
		agent              string
		relTarget          string
		withActiveDelivery bool
		wantAllowed        bool
		wantReasonContains string
	}{
		{
			name:               "FINDING-02 relative AGENTS.md denied as immutable for docs-update even with active delivery",
			agent:              "docs-update",
			relTarget:          "AGENTS.md",
			withActiveDelivery: true,
			wantAllowed:        false,
			wantReasonContains: "immutable",
		},
		{
			name:               "FINDING-02 relative AGENTS.md denied as immutable for main session even with active delivery",
			agent:              "",
			relTarget:          "AGENTS.md",
			withActiveDelivery: true,
			wantAllowed:        false,
			wantReasonContains: "immutable",
		},
		{
			name:               "FINDING-02 relative internal/hook/hook_test.go denied by RBAC pattern for dev-implementation",
			agent:              "dev-implementation",
			relTarget:          "internal/hook/hook_test.go",
			wantAllowed:        false,
			wantReasonContains: "**/*_test.go",
		},
		{
			name:               "FINDING-02 relative internal/hook/hook.go denied by RBAC allowlist for test-writer",
			agent:              "test-writer",
			relTarget:          "internal/hook/hook.go",
			wantAllowed:        false,
			wantReasonContains: "allow",
		},
		{
			name:        "FINDING-02 relative internal/hook/hook.go denied for main session on protected path",
			agent:       "",
			relTarget:   "internal/hook/hook.go",
			wantAllowed: false,
		},
		{
			name:        "FINDING-02 relative internal/hook/hook.go allowed for dev-implementation",
			agent:       "dev-implementation",
			relTarget:   "internal/hook/hook.go",
			wantAllowed: true,
		},
	}

	for _, cw := range cwdVariants {
		t.Run(cw.name, func(t *testing.T) {
			t.Chdir(cw.dir)
			for _, tt := range cases {
				t.Run(tt.name, func(t *testing.T) {
					subRoot := setupProject(t, rbacCfgBody)
					if tt.withActiveDelivery {
						setActiveDelivery(t, subRoot, "DEL-068", "TASK-068", time.Now().Add(1*time.Hour))
					}

					// Antigravity protocol
					var stdout, stderr bytes.Buffer
					got := run(strings.NewReader(buildAntigravityPayload(subRoot, tt.agent, tt.relTarget)), &stdout, &stderr)
					wantDecision := "deny"
					if tt.wantAllowed {
						wantDecision = "allow"
					}
					if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"`+wantDecision+`"`) {
						t.Errorf("antigravity got exit=%d stdout=%s, want decision %q", got, stdout.String(), wantDecision)
					}
					if tt.wantReasonContains != "" && !strings.Contains(strings.ToLower(stdout.String()+"\n"+stderr.String()), strings.ToLower(tt.wantReasonContains)) {
						t.Errorf("antigravity output missing %q:\nstdout: %s\nstderr: %s", tt.wantReasonContains, stdout.String(), stderr.String())
					}

					// Legacy CLI protocol
					stdout.Reset()
					stderr.Reset()
					got = run(strings.NewReader(buildLegacyPayload(subRoot, tt.agent, tt.relTarget)), &stdout, &stderr)
					wantExit := exitBlock
					if tt.wantAllowed {
						wantExit = exitAllow
					}
					if got != wantExit {
						t.Errorf("legacy got exit=%d, want %d (stderr: %s)", got, wantExit, stderr.String())
					}
					if tt.wantReasonContains != "" && !strings.Contains(strings.ToLower(stdout.String()+"\n"+stderr.String()), strings.ToLower(tt.wantReasonContains)) {
						t.Errorf("legacy output missing %q:\nstdout: %s\nstderr: %s", tt.wantReasonContains, stdout.String(), stderr.String())
					}
				})
			}
		})
	}
}

func TestAgentRBACHookActiveDeliveryNamedNonEditorBlocked(t *testing.T) {
	tests := []struct {
		name        string
		agent       string
		wantAllowed bool
	}{
		{
			name:        "FINDING-03 named non-editor pm-triage with agent_permissions allow is DENIED even with active delivery",
			agent:       "pm-triage",
			wantAllowed: false,
		},
		{
			name:        "FINDING-03 named read-only code-reviewer without editor_agents is DENIED even with active delivery",
			agent:       "code-reviewer",
			wantAllowed: false,
		},
		{
			name:        "FINDING-03 main session with active delivery remains ALLOWED on non-immutable protected path",
			agent:       "",
			wantAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, rbacCfgBody)
			setActiveDelivery(t, root, "DEL-068", "TASK-068", time.Now().Add(1*time.Hour))
			target := filepath.Join(root, "internal", "auth", "token.go")

			// Antigravity protocol
			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(buildAntigravityPayload(root, tt.agent, target)), &stdout, &stderr)
			wantDecision := "deny"
			if tt.wantAllowed {
				wantDecision = "allow"
			}
			if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"`+wantDecision+`"`) {
				t.Errorf("antigravity got exit=%d stdout=%s, want decision %q", got, stdout.String(), wantDecision)
			}

			// Legacy CLI protocol
			stdout.Reset()
			stderr.Reset()
			got = run(strings.NewReader(buildLegacyPayload(root, tt.agent, target)), &stdout, &stderr)
			wantExit := exitBlock
			if tt.wantAllowed {
				wantExit = exitAllow
			}
			if got != wantExit {
				t.Errorf("legacy got exit=%d, want %d (stderr: %s)", got, wantExit, stderr.String())
			}
		})
	}
}

func TestAgentRBACHookBackslashPaths(t *testing.T) {
	tests := []struct {
		name        string
		agent       string
		target      func(root string) string
		wantAllowed bool
	}{
		{
			name:        "FINDING-04 relative backslash test path denied for dev-implementation",
			agent:       "dev-implementation",
			target:      func(string) string { return `internal\hook\hook_test.go` },
			wantAllowed: false,
		},
		{
			name:        "FINDING-04 relative backslash traversal test path denied for dev-implementation",
			agent:       "dev-implementation",
			target:      func(string) string { return `internal\..\internal\hook\hook_test.go` },
			wantAllowed: false,
		},
		{
			name:        "FINDING-04 root-prefixed backslash test path denied for dev-implementation",
			agent:       "dev-implementation",
			target:      func(root string) string { return filepath.Join(root, `internal\hook\hook_test.go`) },
			wantAllowed: false,
		},
		{
			name:        "FINDING-04 relative backslash docs path allowed for docs-update",
			agent:       "docs-update",
			target:      func(string) string { return `docs-ai\report.md` },
			wantAllowed: true,
		},
		{
			name:        "FINDING-04 root-prefixed backslash docs path allowed for docs-update",
			agent:       "docs-update",
			target:      func(root string) string { return filepath.Join(root, `docs-ai\report.md`) },
			wantAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, rbacCfgBody)
			target := tt.target(root)

			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(buildAntigravityPayload(root, tt.agent, target)), &stdout, &stderr)
			wantDecision := "deny"
			if tt.wantAllowed {
				wantDecision = "allow"
			}
			if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"`+wantDecision+`"`) {
				t.Errorf("antigravity got exit=%d stdout=%s, want decision %q", got, stdout.String(), wantDecision)
			}

			stdout.Reset()
			stderr.Reset()
			got = run(strings.NewReader(buildLegacyPayload(root, tt.agent, target)), &stdout, &stderr)
			wantExit := exitBlock
			if tt.wantAllowed {
				wantExit = exitAllow
			}
			if got != wantExit {
				t.Errorf("legacy got exit=%d, want %d (stderr: %s)", got, wantExit, stderr.String())
			}
		})
	}
}

func TestAgentRBACHookConflictingAgentFields(t *testing.T) {
	tests := []struct {
		name         string
		subagentID   string
		agentType    string
		relPath      string
		wantDecision string
	}{
		{
			name:         "FINDING-05 conflicting subagentId=test-writer and agent_type=dev-implementation targeting prod file fails closed",
			subagentID:   "test-writer",
			agentType:    "dev-implementation",
			relPath:      filepath.Join("internal", "hook", "hook.go"),
			wantDecision: "deny",
		},
		{
			name:         "FINDING-05 conflicting subagentId=dev-implementation and agent_type=test-writer targeting test file fails closed",
			subagentID:   "dev-implementation",
			agentType:    "test-writer",
			relPath:      filepath.Join("internal", "hook", "hook_test.go"),
			wantDecision: "deny",
		},
		{
			name:         "FINDING-05 conflicting subagentId=test-writer and agent_type=dev-implementation targeting test file fails closed",
			subagentID:   "test-writer",
			agentType:    "dev-implementation",
			relPath:      filepath.Join("internal", "hook", "hook_test.go"),
			wantDecision: "deny",
		},
		{
			name:         "FINDING-05 conflicting subagentId=dev-implementation and agent_type=test-writer targeting prod file fails closed",
			subagentID:   "dev-implementation",
			agentType:    "test-writer",
			relPath:      filepath.Join("internal", "hook", "hook.go"),
			wantDecision: "deny",
		},
		{
			name:         "FINDING-05 matching subagentId and agent_type (case-insensitive trimmed) works normally when allowed",
			subagentID:   "  TEST-WRITER ",
			agentType:    "test-writer",
			relPath:      filepath.Join("internal", "hook", "hook_test.go"),
			wantDecision: "allow",
		},
		{
			name:         "FINDING-05 matching subagentId and agent_type (case-insensitive trimmed) enforces deny rule",
			subagentID:   "DEV-IMPLEMENTATION",
			agentType:    " dev-implementation ",
			relPath:      filepath.Join("internal", "hook", "hook_test.go"),
			wantDecision: "deny",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, rbacCfgBody)
			target := filepath.Join(root, tt.relPath)
			payload := fmt.Sprintf(`{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": %q}},
				"workspacePaths": [%q],
				"subagentId": %q,
				"agent_type": %q
			}`, target, root, tt.subagentID, tt.agentType)

			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(payload), &stdout, &stderr)
			if got != exitAllow {
				t.Errorf("antigravity exit = %d, want %d (stderr: %s)", got, exitAllow, stderr.String())
			}
			if !strings.Contains(stdout.String(), `"decision":"`+tt.wantDecision+`"`) {
				t.Errorf("antigravity stdout = %s, want decision %q", stdout.String(), tt.wantDecision)
			}
		})
	}
}

func TestAgentRBACHookRelativeParentDanglingInSymlinkDir(t *testing.T) {
	root := setupProject(t, rbacCfgBody)
	outsideDir := t.TempDir()

	// Scenario 1: outside-repo escape via symlinked dir + relative ".." dangling symlink.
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
	if err := os.Symlink("../escape_test.go", filepath.Join(outsideSub, "dangling_test.go")); err != nil {
		t.Fatalf("symlink dangling_test.go: %v", err)
	}

	// Scenario 2: intra-repo privilege escalation (docs-update writing internal/backdoor.go).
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
	if err := os.Symlink("../backdoor.go", filepath.Join(hookDir, "dangling.md")); err != nil {
		t.Fatalf("symlink dangling.md: %v", err)
	}

	tests := []struct {
		name   string
		agent  string
		target string
	}{
		{
			name:   "FINDING-01b outside-repo escape via symlinked dir + relative parent dangling symlink denied for test-writer",
			agent:  "test-writer",
			target: filepath.Join(symOutsideDir, "dangling_test.go"),
		},
		{
			name:   "FINDING-01b intra-repo privilege escalation via symlinked dir + relative parent dangling symlink denied for docs-update",
			agent:  "docs-update",
			target: filepath.Join(docsSymDir, "dangling.md"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(buildAntigravityPayload(root, tt.agent, tt.target)), &stdout, &stderr)
			if got != exitAllow || !strings.Contains(stdout.String(), `"decision":"deny"`) {
				t.Errorf("antigravity expected deny, got exit=%d stdout=%s stderr=%s", got, stdout.String(), stderr.String())
			}

			stdout.Reset()
			stderr.Reset()
			got = run(strings.NewReader(buildLegacyPayload(root, tt.agent, tt.target)), &stdout, &stderr)
			if got != exitBlock {
				t.Errorf("legacy expected exitBlock, got %d (stderr: %s)", got, stderr.String())
			}
		})
	}
}
