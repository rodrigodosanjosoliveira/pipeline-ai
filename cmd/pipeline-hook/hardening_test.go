package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const hardenedCfgBody = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/", "cmd/"],
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json"
  ],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update", "unlisted-editor"],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["**/*_test.go"]
    },
    "test-writer": {
      "allow": ["**/*_test.go", "**/testdata/**"]
    },
    "docs-update": {
      "allow": ["docs-ai/**", "**/*.md"]
    }
  }
}`

type antiDecision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func assertAntigravityDecision(t *testing.T, payload, wantDecision string, wantReasonSubstr string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exitCode := run(strings.NewReader(payload), &stdout, &stderr)
	if exitCode != exitAllow {
		t.Fatalf("antigravity exit = %d, want %d (stdout=%q, stderr=%q)", exitCode, exitAllow, stdout.String(), stderr.String())
	}
	var out antiDecision
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("antigravity stdout is not valid JSON: %v (raw=%q)", err, stdout.String())
	}
	if out.Decision != wantDecision {
		t.Errorf("antigravity decision = %q, want %q (reason=%q, stderr=%q)", out.Decision, wantDecision, out.Reason, stderr.String())
	}
	if wantReasonSubstr != "" {
		combined := strings.ToLower(out.Reason + "\n" + stderr.String())
		if !strings.Contains(combined, strings.ToLower(wantReasonSubstr)) {
			t.Errorf("expected reason/stderr to contain %q, got reason=%q stderr=%q", wantReasonSubstr, out.Reason, stderr.String())
		}
	}
}

func assertLegacyDecision(t *testing.T, payload string, wantExit int, wantStderrSubstr string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exitCode := run(strings.NewReader(payload), &stdout, &stderr)
	if exitCode != wantExit {
		t.Errorf("legacy exit = %d, want %d (stdout=%q, stderr=%q)", exitCode, wantExit, stdout.String(), stderr.String())
	}
	if wantStderrSubstr != "" && !strings.Contains(strings.ToLower(stderr.String()), strings.ToLower(wantStderrSubstr)) {
		t.Errorf("expected stderr to contain %q, got %q", wantStderrSubstr, stderr.String())
	}
}

func TestHardeningSEC01ImmutableDefaultsAndSymlinkReplacement(t *testing.T) {
	t.Run("default immutable governance files blocked for all agents and active delivery", func(t *testing.T) {
		tests := []struct {
			name         string
			relPath      string
			agent        string
			withDelivery bool
		}{
			{"dev-implementation editing .pipeline-ai.json", ".pipeline-ai.json", "dev-implementation", false},
			{"test-writer editing .pipeline-ai.json", ".pipeline-ai.json", "test-writer", false},
			{"main session with active delivery editing .pipeline-ai.json", ".pipeline-ai.json", "", true},
			{"dev-implementation editing .agents/hooks.json", filepath.Join(".agents", "hooks.json"), "dev-implementation", false},
			{"main session with active delivery editing .agents/hooks.json", filepath.Join(".agents", "hooks.json"), "", true},
			{"dev-implementation editing .pipeline-state/active-delivery.json", filepath.Join(".pipeline-state", "active-delivery.json"), "dev-implementation", true},
			{"main session with active delivery editing .pipeline-state/active-delivery.json", filepath.Join(".pipeline-state", "active-delivery.json"), "", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				root := setupProject(t, hardenedCfgBody)
				if tt.withDelivery {
					setActiveDelivery(t, root, "DEL-072", "TASK-072", time.Now().Add(time.Hour))
				}
				target := filepath.Join(root, tt.relPath)

				assertAntigravityDecision(t, buildAntigravityPayload(root, tt.agent, target), "deny", "immutable")
				assertLegacyDecision(t, buildLegacyPayload(root, tt.agent, target), exitBlock, "immutable")
			})
		}
	})

	t.Run("immutable file replaced by symlink pointing outside root is still blocked", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		setActiveDelivery(t, root, "DEL-072", "TASK-072", time.Now().Add(time.Hour))

		outsideDir := t.TempDir()
		outsideTarget := filepath.Join(outsideDir, "hijacked.json")
		if err := os.WriteFile(outsideTarget, []byte("{}"), 0o644); err != nil {
			t.Fatalf("write outside file: %v", err)
		}

		if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
			t.Fatalf("mkdir .agents: %v", err)
		}
		hooksSymlink := filepath.Join(root, ".agents", "hooks.json")
		if err := os.Symlink(outsideTarget, hooksSymlink); err != nil {
			t.Fatalf("symlink .agents/hooks.json -> outside: %v", err)
		}

		// Dangling symlink at .pipeline-state/active-delivery.json pointing outside root.
		if err := os.Remove(filepath.Join(root, ".pipeline-state", "active-delivery.json")); err != nil {
			t.Fatalf("remove active-delivery.json: %v", err)
		}
		danglingStateLink := filepath.Join(root, ".pipeline-state", "active-delivery.json")
		if err := os.Symlink(filepath.Join(outsideDir, "dangling.json"), danglingStateLink); err != nil {
			t.Fatalf("symlink active-delivery.json -> dangling outside: %v", err)
		}

		for _, tc := range []struct {
			name   string
			target string
			agent  string
		}{
			{"dev-implementation on symlinked .agents/hooks.json", hooksSymlink, "dev-implementation"},
			{"main session on symlinked .agents/hooks.json", hooksSymlink, ""},
			{"dev-implementation on dangling symlinked active-delivery.json", danglingStateLink, "dev-implementation"},
			{"unlisted-editor on symlinked .agents/hooks.json", hooksSymlink, "unlisted-editor"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				assertAntigravityDecision(t, buildAntigravityPayload(root, tc.agent, tc.target), "deny", "immutable")
				assertLegacyDecision(t, buildLegacyPayload(root, tc.agent, tc.target), exitBlock, "immutable")
			})
		}
	})
}

func TestHardeningSEC02AsymmetricCaseSensitivityHook(t *testing.T) {
	tests := []struct {
		name         string
		agent        string
		relPath      string
		wantAllowed  bool
		wantContains string
	}{
		{
			name:         "main session blocked on uppercase INTERNAL/auth/token.go",
			agent:        "",
			relPath:      filepath.Join("INTERNAL", "auth", "token.go"),
			wantAllowed:  false,
			wantContains: "protected",
		},
		{
			name:         "dev-implementation blocked on uppercase .PIPELINE-AI.JSON",
			agent:        "dev-implementation",
			relPath:      ".PIPELINE-AI.JSON",
			wantAllowed:  false,
			wantContains: "immutable",
		},
		{
			name:         "dev-implementation blocked on mixed-case .Agents/Hooks.JSON",
			agent:        "dev-implementation",
			relPath:      filepath.Join(".Agents", "Hooks.JSON"),
			wantAllowed:  false,
			wantContains: "immutable",
		},
		{
			name:         "dev-implementation blocked on uppercase internal/foo_TEST.GO",
			agent:        "dev-implementation",
			relPath:      filepath.Join("internal", "foo_TEST.GO"),
			wantAllowed:  false,
			wantContains: "rbac",
		},
		{
			name:         "test-writer blocked on internal/backdoor_TEST.go (strict allow)",
			agent:        "test-writer",
			relPath:      filepath.Join("internal", "backdoor_TEST.go"),
			wantAllowed:  false,
			wantContains: "rbac",
		},
		{
			name:        "test-writer allowed on exact lowercase internal/legit_test.go",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "legit_test.go"),
			wantAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, hardenedCfgBody)
			target := filepath.Join(root, tt.relPath)

			if tt.wantAllowed {
				assertAntigravityDecision(t, buildAntigravityPayload(root, tt.agent, target), "allow", "")
				assertLegacyDecision(t, buildLegacyPayload(root, tt.agent, target), exitAllow, "")
			} else {
				assertAntigravityDecision(t, buildAntigravityPayload(root, tt.agent, target), "deny", tt.wantContains)
				assertLegacyDecision(t, buildLegacyPayload(root, tt.agent, target), exitBlock, tt.wantContains)
			}
		})
	}
}

func TestHardeningSEC03TargetPathConfigDiscovery(t *testing.T) {
	t.Run("ungoverned startDir targeting governed repo directly is blocked", func(t *testing.T) {
		governedRoot := setupProject(t, hardenedCfgBody)
		ungovernedDir := t.TempDir()
		target := filepath.Join(governedRoot, "internal", "auth", "token.go")

		// Main session passes ungovernedDir as workspacePaths/cwd, targeting governed repo.
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "", target), "deny", "blocked")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "", target), exitBlock, "blocked")

		// dev-implementation targeting a test file in governed repo from ungovernedDir must still be blocked by RBAC.
		testTarget := filepath.Join(governedRoot, "internal", "auth", "token_test.go")
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "dev-implementation", testTarget), "deny", "rbac")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "dev-implementation", testTarget), exitBlock, "rbac")

		// dev-implementation targeting production file in governed repo from ungovernedDir is allowed.
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "dev-implementation", target), "allow", "")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "dev-implementation", target), exitAllow, "")
	})

	t.Run("different governed repo startDir targeting second governed repo is blocked", func(t *testing.T) {
		// Repo A has permissive config (only protects unrelated_dir/, allows dev-implementation everywhere).
		repoACfg := `{
  "version": 1,
  "project_type": "cli",
  "protected_paths": ["unrelated_dir/"],
  "editor_agents": ["dev-implementation"]
}`
		repoA := setupProject(t, repoACfg)
		// Repo B protects internal/ and has RBAC + immutable_paths.
		repoB := setupProject(t, hardenedCfgBody)

		targetProtected := filepath.Join(repoB, "internal", "auth", "token.go")
		assertAntigravityDecision(t, buildAntigravityPayload(repoA, "", targetProtected), "deny", "blocked")
		assertLegacyDecision(t, buildLegacyPayload(repoA, "", targetProtected), exitBlock, "blocked")

		targetImmutable := filepath.Join(repoB, ".pipeline-ai.json")
		assertAntigravityDecision(t, buildAntigravityPayload(repoA, "dev-implementation", targetImmutable), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(repoA, "dev-implementation", targetImmutable), exitBlock, "immutable")
	})

	t.Run("symlink inside ungoverned dir pointing into governed repo is blocked", func(t *testing.T) {
		governedRoot := setupProject(t, hardenedCfgBody)
		internalDir := filepath.Join(governedRoot, "internal")
		if err := os.MkdirAll(internalDir, 0o755); err != nil {
			t.Fatalf("mkdir internal: %v", err)
		}
		protectedFile := filepath.Join(internalDir, "secret.go")
		if err := os.WriteFile(protectedFile, []byte("package internal\n"), 0o644); err != nil {
			t.Fatalf("write secret.go: %v", err)
		}

		ungovernedDir := t.TempDir()
		// File symlink inside ungoverned dir -> protected file inside governed repo.
		fileLink := filepath.Join(ungovernedDir, "sneaky.go")
		if err := os.Symlink(protectedFile, fileLink); err != nil {
			t.Fatalf("symlink file: %v", err)
		}
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "", fileLink), "deny", "blocked")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "", fileLink), exitBlock, "blocked")

		// Directory symlink inside ungoverned dir -> governed repo internal/ dir (new nonexistent file).
		dirLink := filepath.Join(ungovernedDir, "sneaky_dir")
		if err := os.Symlink(internalDir, dirLink); err != nil {
			t.Fatalf("symlink dir: %v", err)
		}
		newFileViaLink := filepath.Join(dirLink, "injected.go")
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "", newFileViaLink), "deny", "blocked")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "", newFileViaLink), exitBlock, "blocked")
	})

	t.Run("corrupt .pipeline-ai.json in target repo fails closed", func(t *testing.T) {
		corruptRepo := setupProject(t, `{"version": 1, INVALID JSON`)
		ungovernedDir := t.TempDir()
		validOtherRepo := setupProject(t, hardenedCfgBody)
		target := filepath.Join(corruptRepo, "internal", "app.go")

		// From ungoverned startDir into corrupt repo.
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "dev-implementation", target), "deny", ".pipeline-ai.json")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "dev-implementation", target), exitBlock, ".pipeline-ai.json")

		// From another valid governed repo into corrupt repo.
		assertAntigravityDecision(t, buildAntigravityPayload(validOtherRepo, "dev-implementation", target), "deny", ".pipeline-ai.json")
		assertLegacyDecision(t, buildLegacyPayload(validOtherRepo, "dev-implementation", target), exitBlock, ".pipeline-ai.json")
	})

	t.Run("ungoverned startDir targeting ungoverned file remains allowed", func(t *testing.T) {
		ungovernedDir := t.TempDir()
		target := filepath.Join(ungovernedDir, "notes.txt")
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "", target), "allow", "")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "", target), exitAllow, "")
	})
}

func TestHardeningSEC04SymlinkLoopFailClosedAllSessions(t *testing.T) {
	tests := []struct {
		name         string
		agent        string
		withDelivery bool
		nested       bool
	}{
		{
			name:         "main session without delivery blocked on symlink loop",
			agent:        "",
			withDelivery: false,
			nested:       false,
		},
		{
			name:         "main session WITH active delivery blocked on symlink loop",
			agent:        "",
			withDelivery: true,
			nested:       false,
		},
		{
			name:         "main session WITH active delivery blocked on nested path through symlink loop",
			agent:        "",
			withDelivery: true,
			nested:       true,
		},
		{
			name:         "unlisted non-RBAC editor agent blocked on symlink loop",
			agent:        "unlisted-editor",
			withDelivery: false,
			nested:       false,
		},
		{
			name:         "RBAC-bound dev-implementation blocked on symlink loop",
			agent:        "dev-implementation",
			withDelivery: false,
			nested:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, hardenedCfgBody)
			if tt.withDelivery {
				setActiveDelivery(t, root, "DEL-072", "TASK-072", time.Now().Add(time.Hour))
			}

			loopA := filepath.Join(root, "loop_a")
			loopB := filepath.Join(root, "loop_b")
			if err := os.Symlink(loopB, loopA); err != nil {
				t.Fatalf("symlink loop_a: %v", err)
			}
			if err := os.Symlink(loopA, loopB); err != nil {
				t.Fatalf("symlink loop_b: %v", err)
			}

			target := loopA
			if tt.nested {
				target = filepath.Join(loopA, "internal", "token.go")
			}

			assertAntigravityDecision(t, buildAntigravityPayload(root, tt.agent, target), "deny", "symlink")
			assertLegacyDecision(t, buildLegacyPayload(root, tt.agent, target), exitBlock, "symlink")
		})
	}
}

func TestHardeningSEC05ExpandedToolSurfaceAndFailClosedLegacy(t *testing.T) {
	t.Run("all expanded edit tools and case variants are blocked on protected paths", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		protected := filepath.Join(root, "internal", "auth", "token.go")

		editToolNames := []string{
			"write_to_file",
			"replace_file_content",
			"multi_replace_file_content",
			"write_file",
			"edit_file",
			"create_file",
			"patch_file",
			"apply_patch",
			"delete_file",
			"move_file",
			"edit",
			"write",
			"multiedit",
			"notebookedit",
			// Case and whitespace variants
			"EDIT",
			"WRITE_TO_FILE",
			"Write_File",
			"Edit_File",
			"Create_File",
			"Patch_File",
			"Apply_Patch",
			"Delete_File",
			"Move_File",
			"  write_file  ",
		}

		for _, tool := range editToolNames {
			t.Run("antigravity_"+strings.TrimSpace(tool), func(t *testing.T) {
				payload := fmt.Sprintf(`{
					"toolCall": {"name": %q, "args": {"TargetFile": %q}},
					"workspacePaths": [%q]
				}`, tool, protected, root)
				assertAntigravityDecision(t, payload, "deny", "blocked")
			})

			t.Run("legacy_"+strings.TrimSpace(tool), func(t *testing.T) {
				payload := fmt.Sprintf(`{
					"tool_name": %q,
					"cwd": %q,
					"tool_input": {"file_path": %q}
				}`, tool, root, protected)
				assertLegacyDecision(t, payload, exitBlock, "blocked")
			})
		}
	})

	t.Run("read-only tools remain allowed", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		protected := filepath.Join(root, "internal", "auth", "token.go")

		for _, tool := range []string{"read_file", "Read", "view_file", "grep_search", "run_command"} {
			t.Run(tool, func(t *testing.T) {
				antiPayload := fmt.Sprintf(`{
					"toolCall": {"name": %q, "args": {"TargetFile": %q}},
					"workspacePaths": [%q]
				}`, tool, protected, root)
				assertAntigravityDecision(t, antiPayload, "allow", "")

				legacyPayload := fmt.Sprintf(`{
					"tool_name": %q,
					"cwd": %q,
					"tool_input": {"file_path": %q}
				}`, tool, root, protected)
				assertLegacyDecision(t, legacyPayload, exitAllow, "")
			})
		}
	})

	t.Run("legacy edit payloads with missing or null tool_input fail closed", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		protected := filepath.Join(root, "internal", "auth", "token.go")

		tests := []struct {
			name    string
			payload string
		}{
			{
				name:    "Edit missing tool_input completely",
				payload: fmt.Sprintf(`{"tool_name":"Edit","cwd":%q}`, root),
			},
			{
				name:    "Edit with null tool_input",
				payload: fmt.Sprintf(`{"tool_name":"Edit","cwd":%q,"tool_input":null}`, root),
			},
			{
				name:    "Write with root-level file_path and no tool_input",
				payload: fmt.Sprintf(`{"tool_name":"Write","cwd":%q,"file_path":%q}`, root, protected),
			},
			{
				name:    "write_file missing tool_input",
				payload: fmt.Sprintf(`{"tool_name":"write_file","cwd":%q}`, root),
			},
			{
				name:    "apply_patch with null tool_input",
				payload: fmt.Sprintf(`{"tool_name":"apply_patch","cwd":%q,"tool_input":null}`, root),
			},
			{
				name:    "uppercase EDIT missing tool_input",
				payload: fmt.Sprintf(`{"tool_name":"EDIT","cwd":%q}`, root),
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				assertLegacyDecision(t, tt.payload, exitBlock, "blocked")
			})
		}
	})
}

func TestHardeningBlocker1SymlinkDotDotBypass(t *testing.T) {
	sep := string(filepath.Separator)

	t.Run("cross-repo symlink/.. escaping into governed repo immutable config is blocked", func(t *testing.T) {
		governedRoot := setupProject(t, hardenedCfgBody)
		internalDir := filepath.Join(governedRoot, "internal")
		if err := os.MkdirAll(internalDir, 0o755); err != nil {
			t.Fatalf("mkdir internal: %v", err)
		}

		ungovernedDir := t.TempDir()
		escapeLink := filepath.Join(ungovernedDir, "escape")
		if err := os.Symlink(internalDir, escapeLink); err != nil {
			t.Fatalf("symlink escape -> internal: %v", err)
		}

		target := escapeLink + sep + ".." + sep + ".pipeline-ai.json"
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "dev-implementation", target), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "dev-implementation", target), exitBlock, "immutable")
		assertAntigravityDecision(t, buildAntigravityPayload(ungovernedDir, "", target), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(ungovernedDir, "", target), exitBlock, "immutable")
	})

	t.Run("in-repo symlink/.. escaping to immutable config and audit log is blocked", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		setActiveDelivery(t, root, "DEL-072", "TASK-072", time.Now().Add(time.Hour))

		docsDir := filepath.Join(root, "docs")
		internalDir := filepath.Join(root, "internal")
		if err := os.MkdirAll(docsDir, 0o755); err != nil {
			t.Fatalf("mkdir docs: %v", err)
		}
		if err := os.MkdirAll(internalDir, 0o755); err != nil {
			t.Fatalf("mkdir internal: %v", err)
		}

		link := filepath.Join(docsDir, "link")
		if err := os.Symlink(internalDir, link); err != nil {
			t.Fatalf("symlink docs/link -> internal: %v", err)
		}

		// In-repo SEC-01 immutable bypass: <root>/docs/link/../.pipeline-ai.json
		immutableTarget := link + sep + ".." + sep + ".pipeline-ai.json"
		assertAntigravityDecision(t, buildAntigravityPayload(root, "dev-implementation", immutableTarget), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(root, "dev-implementation", immutableTarget), exitBlock, "immutable")
		assertAntigravityDecision(t, buildAntigravityPayload(root, "", immutableTarget), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(root, "", immutableTarget), exitBlock, "immutable")

		// In-repo audit log bypass: <root>/docs/link/../.pipeline-state/hook-audit.jsonl
		auditTarget := link + sep + ".." + sep + ".pipeline-state" + sep + "hook-audit.jsonl"
		assertAntigravityDecision(t, buildAntigravityPayload(root, "dev-implementation", auditTarget), "deny", "audit")
		assertLegacyDecision(t, buildLegacyPayload(root, "dev-implementation", auditTarget), exitBlock, "audit")
		assertAntigravityDecision(t, buildAntigravityPayload(root, "", auditTarget), "deny", "audit")
		assertLegacyDecision(t, buildLegacyPayload(root, "", auditTarget), exitBlock, "audit")
	})
}

func TestHardeningBlocker2RelativeStartDirReanchoring(t *testing.T) {
	t.Run("relative cwd dot from parent dir targeting subrepo config and protected code is blocked", func(t *testing.T) {
		parentDir := t.TempDir()
		subrepo := filepath.Join(parentDir, "subrepo")
		if err := os.MkdirAll(filepath.Join(subrepo, "internal"), 0o755); err != nil {
			t.Fatalf("mkdir subrepo/internal: %v", err)
		}
		if err := os.WriteFile(filepath.Join(subrepo, ".pipeline-ai.json"), []byte(hardenedCfgBody), 0o644); err != nil {
			t.Fatalf("write subrepo config: %v", err)
		}

		t.Chdir(parentDir)

		// Relative target into subrepo immutable config.
		assertAntigravityDecision(t, buildAntigravityPayload(".", "dev-implementation", "subrepo/.pipeline-ai.json"), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(".", "dev-implementation", "subrepo/.pipeline-ai.json"), exitBlock, "immutable")

		// Relative target into subrepo protected code from main session.
		assertAntigravityDecision(t, buildAntigravityPayload(".", "", "subrepo/internal/secret.go"), "deny", "blocked")
		assertLegacyDecision(t, buildLegacyPayload(".", "", "subrepo/internal/secret.go"), exitBlock, "blocked")
	})

	t.Run("relative cwd dot from subdirectory targeting parent immutable config is blocked", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		internalDir := filepath.Join(root, "internal")
		if err := os.MkdirAll(internalDir, 0o755); err != nil {
			t.Fatalf("mkdir internal: %v", err)
		}

		t.Chdir(internalDir)

		assertAntigravityDecision(t, buildAntigravityPayload(".", "dev-implementation", "../.pipeline-ai.json"), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(".", "dev-implementation", "../.pipeline-ai.json"), exitBlock, "immutable")
		assertAntigravityDecision(t, buildAntigravityPayload(".", "", "../.pipeline-ai.json"), "deny", "immutable")
		assertLegacyDecision(t, buildLegacyPayload(".", "", "../.pipeline-ai.json"), exitBlock, "immutable")
	})
}

func TestHardeningBlocker3DestructiveDirectoryAndAncestorOps(t *testing.T) {
	sep := string(filepath.Separator)

	tests := []struct {
		name         string
		tool         string
		agent        string
		withDelivery bool
		targetFn     func(root string) string
	}{
		// Deleting/moving protected directory itself (with and without trailing slash) by main session.
		{
			name:     "delete_file on protected dir internal (no trailing slash)",
			tool:     "delete_file",
			agent:    "",
			targetFn: func(root string) string { return filepath.Join(root, "internal") },
		},
		{
			name:     "delete_file on protected dir internal/ (with trailing slash)",
			tool:     "delete_file",
			agent:    "",
			targetFn: func(root string) string { return filepath.Join(root, "internal") + sep },
		},
		{
			name:     "move_file on protected dir internal",
			tool:     "move_file",
			agent:    "",
			targetFn: func(root string) string { return filepath.Join(root, "internal") },
		},

		// Deleting/moving ancestor directories of immutable/audit paths: MUST block even for dev-implementation and active delivery.
		{
			name:         "delete_file on .agents ancestor of immutable hooks.json (dev-implementation)",
			tool:         "delete_file",
			agent:        "dev-implementation",
			withDelivery: true,
			targetFn:     func(root string) string { return filepath.Join(root, ".agents") },
		},
		{
			name:         "move_file on .agents ancestor of immutable hooks.json (main session with active delivery)",
			tool:         "move_file",
			agent:        "",
			withDelivery: true,
			targetFn:     func(root string) string { return filepath.Join(root, ".agents") },
		},
		{
			name:         "delete_file on .pipeline-state ancestor of immutable state and audit log (dev-implementation)",
			tool:         "delete_file",
			agent:        "dev-implementation",
			withDelivery: true,
			targetFn:     func(root string) string { return filepath.Join(root, ".pipeline-state") },
		},
		{
			name:         "move_file on .pipeline-state ancestor (main session with active delivery)",
			tool:         "move_file",
			agent:        "",
			withDelivery: true,
			targetFn:     func(root string) string { return filepath.Join(root, ".pipeline-state") },
		},
		{
			name:         "delete_file on project root absolute path (dev-implementation)",
			tool:         "delete_file",
			agent:        "dev-implementation",
			withDelivery: true,
			targetFn:     func(root string) string { return root },
		},
		{
			name:         "move_file on project root relative dot (main session with active delivery)",
			tool:         "move_file",
			agent:        "",
			withDelivery: true,
			targetFn:     func(root string) string { return "." },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, hardenedCfgBody)
			if tt.withDelivery {
				setActiveDelivery(t, root, "DEL-072", "TASK-072", time.Now().Add(time.Hour))
			}
			target := tt.targetFn(root)

			antiPayload := fmt.Sprintf(`{
				"toolCall": {"name": %q, "args": {"path": %q}},
				"workspacePaths": [%q],
				"subagentId": %q
			}`, tt.tool, target, root, tt.agent)
			assertAntigravityDecision(t, antiPayload, "deny", "blocked")

			legacyPayload := fmt.Sprintf(`{
				"tool_name": %q,
				"agent_type": %q,
				"cwd": %q,
				"tool_input": {"file_path": %q}
			}`, tt.tool, tt.agent, root, target)
			assertLegacyDecision(t, legacyPayload, exitBlock, "blocked")
		})
	}
}

func TestHardeningBlocker4MoveDestinationAndMultiKeyShadowing(t *testing.T) {
	t.Run("move_file overwriting immutable destination via destination key is blocked", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		setActiveDelivery(t, root, "DEL-072", "TASK-072", time.Now().Add(time.Hour))

		safeSrc := filepath.Join(root, "docs", "safe.md")
		immutableDst := filepath.Join(root, ".pipeline-ai.json")

		for _, agent := range []string{"", "dev-implementation"} {
			payload := fmt.Sprintf(`{
				"toolCall": {
					"name": "move_file",
					"args": {"path": %q, "destination": %q}
				},
				"workspacePaths": [%q],
				"subagentId": %q
			}`, safeSrc, immutableDst, root, agent)
			assertAntigravityDecision(t, payload, "deny", "immutable")
		}
	})

	t.Run("move_file into protected destination via source/new_path keys is blocked for main session", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		safeSrc := filepath.Join(root, "docs", "safe.md")
		protectedDst := filepath.Join(root, "internal", "auth", "token.go")

		payload := fmt.Sprintf(`{
			"toolCall": {
				"name": "move_file",
				"args": {"source": %q, "new_path": %q}
			},
			"workspacePaths": [%q]
		}`, safeSrc, protectedDst, root)
		assertAntigravityDecision(t, payload, "deny", "protected")
	})

	t.Run("move_file between two unprotected paths via from/to keys is allowed", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		src := filepath.Join(root, "docs", "a.md")
		dst := filepath.Join(root, "docs", "b.md")

		payload := fmt.Sprintf(`{
			"toolCall": {
				"name": "move_file",
				"args": {"from": %q, "to": %q}
			},
			"workspacePaths": [%q]
		}`, src, dst, root)
		assertAntigravityDecision(t, payload, "allow", "")
	})

	t.Run("legacy NotebookEdit with safe file_path shadowing protected notebook_path is blocked", func(t *testing.T) {
		root := setupProject(t, hardenedCfgBody)
		safePath := filepath.Join(root, "docs", "safe.md")
		protectedPath := filepath.Join(root, "internal", "auth", "token.go")

		payload := fmt.Sprintf(`{
			"tool_name": "NotebookEdit",
			"cwd": %q,
			"tool_input": {
				"file_path": %q,
				"notebook_path": %q
			}
		}`, root, safePath, protectedPath)
		assertLegacyDecision(t, payload, exitBlock, "blocked")
	})
}
