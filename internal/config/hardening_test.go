package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsImmutableLexicalAndSymlinkHardening(t *testing.T) {
	const cfgBody = `{
  "version": 1,
  "project_type": "cli",
  "protected_paths": ["internal/"],
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json",
    "AGENTS.md",
    "internal/core/"
  ]
}`

	root := t.TempDir()
	writeConfig(t, root, cfgBody)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	// Replace immutable file AGENTS.md with a symlink pointing to an existing file outside root.
	agentsLink := filepath.Join(root, "AGENTS.md")
	if err := os.Symlink(outsideFile, agentsLink); err != nil {
		t.Fatalf("symlink AGENTS.md -> outside: %v", err)
	}

	// Replace immutable file .agents/hooks.json with a dangling symlink pointing outside root.
	if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatalf("mkdir .agents: %v", err)
	}
	danglingHooksLink := filepath.Join(root, ".agents", "hooks.json")
	if err := os.Symlink(filepath.Join(outsideDir, "nonexistent-hooks.json"), danglingHooksLink); err != nil {
		t.Fatalf("symlink .agents/hooks.json -> dangling outside: %v", err)
	}

	// Replace a subdirectory inside immutable directory internal/core/ with a symlink pointing outside root.
	if err := os.MkdirAll(filepath.Join(root, "internal", "core"), 0o755); err != nil {
		t.Fatalf("mkdir internal/core: %v", err)
	}
	coreEscapeLink := filepath.Join(root, "internal", "core", "escape")
	if err := os.Symlink(outsideDir, coreEscapeLink); err != nil {
		t.Fatalf("symlink internal/core/escape -> outside: %v", err)
	}

	// Create a symlink outside immutable paths that points INTO an immutable file.
	aliasToConfig := filepath.Join(root, "alias-config.json")
	if err := os.Symlink(filepath.Join(root, ".pipeline-ai.json"), aliasToConfig); err != nil {
		t.Fatalf("symlink alias -> .pipeline-ai.json: %v", err)
	}

	// Create a non-immutable symlink inside root pointing outside root.
	regularOutsideLink := filepath.Join(root, "regular-escape.txt")
	if err := os.Symlink(outsideFile, regularOutsideLink); err != nil {
		t.Fatalf("symlink regular-escape.txt -> outside: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{
			name: "SEC-01 exact immutable .pipeline-ai.json",
			path: filepath.Join(root, ".pipeline-ai.json"),
			want: true,
		},
		{
			name: "SEC-01 exact immutable .pipeline-state/active-delivery.json",
			path: filepath.Join(root, ".pipeline-state", "active-delivery.json"),
			want: true,
		},
		{
			name: "SEC-01 immutable file replaced with symlink pointing outside root is still blocked",
			path: agentsLink,
			want: true,
		},
		{
			name: "SEC-01 immutable file replaced with dangling symlink pointing outside root is still blocked",
			path: danglingHooksLink,
			want: true,
		},
		{
			name: "SEC-01 symlink inside immutable directory pointing outside root is still blocked",
			path: filepath.Join(coreEscapeLink, "outside.txt"),
			want: true,
		},
		{
			name: "SEC-01 symlink outside immutable paths pointing to immutable file is blocked",
			path: aliasToConfig,
			want: true,
		},
		{
			name: "non-immutable symlink pointing outside root is not immutable",
			path: regularOutsideLink,
			want: false,
		},
		{
			name: "file outside project root is not immutable",
			path: outsideFile,
			want: false,
		},
		{
			name: "traversal escaping root via immutable prefix is not immutable",
			path: filepath.Join(root, "internal", "core", "..", "..", "..", "outside.txt"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cfg.IsImmutable(tt.path); got != tt.want {
				t.Errorf("IsImmutable(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestCaseInsensitivePathGuards(t *testing.T) {
	const cfgBody = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/", "cmd/", "go.mod"],
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json",
    "AGENTS.md",
    "internal/core/"
  ],
  "security_surface_paths": ["internal/auth/", "go.mod", ".github/workflows/"]
}`

	root := t.TempDir()
	writeConfig(t, root, cfgBody)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	t.Run("IsProtected case-insensitive", func(t *testing.T) {
		tests := []struct {
			name string
			path string
			want bool
		}{
			{"SEC-02 uppercase INTERNAL dir", filepath.Join(root, "INTERNAL", "foo.go"), true},
			{"SEC-02 mixed case Internal/Auth", filepath.Join(root, "Internal", "Auth", "Token.go"), true},
			{"SEC-02 uppercase CMD dir", filepath.Join(root, "CMD", "app", "main.go"), true},
			{"SEC-02 mixed case Go.Mod", filepath.Join(root, "Go.Mod"), true},
			{"partial uppercase prefix does not match", filepath.Join(root, "INTERNALS", "foo.go"), false},
			{"unprotected uppercase dir", filepath.Join(root, "DOCS-AI", "note.md"), false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := cfg.IsProtected(tt.path); got != tt.want {
					t.Errorf("IsProtected(%q) = %v, want %v", tt.path, got, tt.want)
				}
			})
		}
	})

	t.Run("IsImmutable case-insensitive", func(t *testing.T) {
		tests := []struct {
			name string
			path string
			want bool
		}{
			{"SEC-02 uppercase AGENTS.MD", filepath.Join(root, "AGENTS.MD"), true},
			{"SEC-02 uppercase .PIPELINE-AI.JSON", filepath.Join(root, ".PIPELINE-AI.JSON"), true},
			{"SEC-02 mixed case .Agents/Hooks.JSON", filepath.Join(root, ".Agents", "Hooks.JSON"), true},
			{"SEC-02 mixed case .Pipeline-State/Active-Delivery.JSON", filepath.Join(root, ".Pipeline-State", "Active-Delivery.JSON"), true},
			{"SEC-02 uppercase INTERNAL/CORE dir", filepath.Join(root, "INTERNAL", "CORE", "guard.go"), true},
			{"unprotected uppercase README.MD", filepath.Join(root, "README.MD"), false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := cfg.IsImmutable(tt.path); got != tt.want {
					t.Errorf("IsImmutable(%q) = %v, want %v", tt.path, got, tt.want)
				}
			})
		}
	})

	t.Run("IsSecuritySurface case-insensitive", func(t *testing.T) {
		tests := []struct {
			name string
			rel  string
			want bool
		}{
			{"SEC-02 mixed case Go.mod", "Go.mod", true},
			{"SEC-02 uppercase GO.MOD", "GO.MOD", true},
			{"SEC-02 uppercase INTERNAL/AUTH", "INTERNAL/AUTH/jwt.go", true},
			{"SEC-02 mixed case .GitHub/Workflows", ".GitHub/Workflows/ci.yml", true},
			{"outside security surface uppercase", "INTERNAL/UI/render.go", false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := cfg.IsSecuritySurface(tt.rel); got != tt.want {
					t.Errorf("IsSecuritySurface(%q) = %v, want %v", tt.rel, got, tt.want)
				}
			})
		}
	})
}

func TestAsymmetricCaseSensitiveRBAC(t *testing.T) {
	const cfgBody = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/", "frontend/src/"],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update"],
  "agent_permissions": {
    "dev-implementation": {
      "deny": [
        "**/*_test.go",
        "**/*.test.*",
        "**/*.spec.*",
        "**/__tests__/**"
      ]
    },
    "test-writer": {
      "allow": [
        "**/*_test.go",
        "**/testdata/**"
      ]
    },
    "hybrid-agent": {
      "allow": ["internal/**"],
      "deny": ["internal/secret/**"]
    }
  }
}`

	root := t.TempDir()
	writeConfig(t, root, cfgBody)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	tests := []struct {
		name        string
		agent       string
		relPath     string
		wantAllowed bool
	}{
		// SEC-02: Deny is case-insensitive.
		{
			name:        "SEC-02 dev-implementation denied on uppercase _TEST.GO",
			agent:       "dev-implementation",
			relPath:     filepath.Join("internal", "foo_TEST.GO"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 dev-implementation denied on mixed case _Test.go",
			agent:       "dev-implementation",
			relPath:     filepath.Join("internal", "foo_Test.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 dev-implementation denied on root uppercase MAIN_TEST.GO",
			agent:       "dev-implementation",
			relPath:     "MAIN_TEST.GO",
			wantAllowed: false,
		},
		{
			name:        "SEC-02 dev-implementation denied on uppercase frontend .TEST.TSX",
			agent:       "dev-implementation",
			relPath:     filepath.Join("frontend", "src", "App.TEST.TSX"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 dev-implementation denied on uppercase frontend .SPEC.TS",
			agent:       "dev-implementation",
			relPath:     filepath.Join("frontend", "src", "utils.SPEC.TS"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 dev-implementation denied on uppercase __TESTS__ dir",
			agent:       "dev-implementation",
			relPath:     filepath.Join("frontend", "src", "__TESTS__", "helper.ts"),
			wantAllowed: false,
		},
		{
			name:        "dev-implementation allowed on regular Go production file",
			agent:       "dev-implementation",
			relPath:     filepath.Join("internal", "foo.go"),
			wantAllowed: true,
		},

		// SEC-02: Allow stays strictly case-sensitive so test-writer cannot smuggle foo_TEST.go into Linux prod builds.
		{
			name:        "SEC-02 test-writer DENIED on backdoor_TEST.go (strict allow)",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "backdoor_TEST.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 test-writer DENIED on backdoor_test.GO (strict allow)",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "backdoor_test.GO"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 test-writer DENIED on backdoor_Test.go (strict allow)",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "backdoor_Test.go"),
			wantAllowed: false,
		},
		{
			name:        "SEC-02 test-writer DENIED on uppercase TESTDATA dir (strict allow)",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "TESTDATA", "fixture.json"),
			wantAllowed: false,
		},
		{
			name:        "test-writer allowed on exact lowercase _test.go",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "legit_test.go"),
			wantAllowed: true,
		},
		{
			name:        "test-writer allowed on exact lowercase testdata",
			agent:       "test-writer",
			relPath:     filepath.Join("internal", "testdata", "fixture.json"),
			wantAllowed: true,
		},

		// Deny precedence with case-folding over strict allow.
		{
			name:        "SEC-02 case-folded deny overrides allow for hybrid-agent",
			agent:       "hybrid-agent",
			relPath:     filepath.Join("internal", "SECRET", "key.go"),
			wantAllowed: false,
		},
		{
			name:        "hybrid-agent denied on uppercase INTERNAL dir due to strict allow",
			agent:       "hybrid-agent",
			relPath:     filepath.Join("INTERNAL", "normal.go"),
			wantAllowed: false,
		},
		{
			name:        "hybrid-agent allowed on exact lowercase internal/normal.go",
			agent:       "hybrid-agent",
			relPath:     filepath.Join("internal", "normal.go"),
			wantAllowed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := filepath.Join(root, tt.relPath)
			got, reason := cfg.CheckAgentWrite(tt.agent, target)
			if got != tt.wantAllowed {
				t.Errorf("CheckAgentWrite(%q, %q) = (%v, %q), want %v", tt.agent, tt.relPath, got, reason, tt.wantAllowed)
			}
			if !got && strings.TrimSpace(reason) == "" {
				t.Errorf("CheckAgentWrite(%q, %q) denied without reason", tt.agent, tt.relPath)
			}
		})
	}
}

func TestValidatePathResolution(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, validBody)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	existingFile := filepath.Join(root, "existing.go")
	if err := os.WriteFile(existingFile, []byte("package p\n"), 0o644); err != nil {
		t.Fatalf("write existing.go: %v", err)
	}

	validLink := filepath.Join(root, "valid_link.go")
	if err := os.Symlink(existingFile, validLink); err != nil {
		t.Fatalf("symlink valid_link.go: %v", err)
	}

	danglingLink := filepath.Join(root, "dangling_link.go")
	if err := os.Symlink(filepath.Join(root, "does-not-exist-yet.go"), danglingLink); err != nil {
		t.Fatalf("symlink dangling_link.go: %v", err)
	}

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "clean_outside.txt")
	if err := os.WriteFile(outsideFile, []byte("ok"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	// Self-referencing symlink loop.
	selfLoop := filepath.Join(root, "self_loop")
	if err := os.Symlink(selfLoop, selfLoop); err != nil {
		t.Fatalf("symlink self_loop: %v", err)
	}

	// Mutual 2-node symlink loop: loop_a -> loop_b -> loop_a.
	loopA := filepath.Join(root, "loop_a")
	loopB := filepath.Join(root, "loop_b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatalf("symlink loop_a: %v", err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatalf("symlink loop_b: %v", err)
	}

	// Symlink chain exceeding maxSymlinkHops (45 links).
	chainDir := filepath.Join(root, "chain")
	if err := os.MkdirAll(chainDir, 0o755); err != nil {
		t.Fatalf("mkdir chain: %v", err)
	}
	prev := existingFile
	for i := 0; i < 45; i++ {
		next := filepath.Join(chainDir, "hop_"+string(rune('a'+i/26))+string(rune('a'+i%26)))
		if err := os.Symlink(prev, next); err != nil {
			t.Fatalf("symlink hop %d: %v", i, err)
		}
		prev = next
	}
	longChain := prev

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{
			name:    "existing file inside root",
			path:    existingFile,
			wantErr: false,
		},
		{
			name:    "non-existent file inside root",
			path:    filepath.Join(root, "internal", "new", "file.go"),
			wantErr: false,
		},
		{
			name:    "valid symlink inside root",
			path:    validLink,
			wantErr: false,
		},
		{
			name:    "dangling symlink inside root",
			path:    danglingLink,
			wantErr: false,
		},
		{
			name:    "valid existing file cleanly outside root",
			path:    outsideFile,
			wantErr: false,
		},
		{
			name:    "non-existent file cleanly outside root",
			path:    filepath.Join(outsideDir, "nested", "new.txt"),
			wantErr: false,
		},
		{
			name:    "SEC-04 self-referencing symlink loop fails closed",
			path:    selfLoop,
			wantErr: true,
		},
		{
			name:    "SEC-04 mutual symlink loop fails closed",
			path:    loopA,
			wantErr: true,
		},
		{
			name:    "SEC-04 nested target under symlink loop fails closed",
			path:    filepath.Join(loopA, "internal", "secret.go"),
			wantErr: true,
		},
		{
			name:    "SEC-04 symlink chain exceeding maxSymlinkHops fails closed",
			path:    longChain,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := cfg.ValidatePathResolution(tt.path)
			if tt.wantErr && err == nil {
				t.Errorf("ValidatePathResolution(%q) = nil, want non-nil error", tt.path)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("ValidatePathResolution(%q) = %v, want nil", tt.path, err)
			}
		})
	}
}

func FuzzCaseFoldedRBAC(f *testing.F) {
	f.Add("internal/foo_test.go")
	f.Add("internal/foo_TEST.go")
	f.Add("INTERNAL/FOO_TEST.GO")
	f.Add("main_Test.go")
	f.Add("internal/testdata/a.json")
	f.Add("internal/TESTDATA/a.json")
	f.Add("frontend/src/App.TEST.tsx")

	root := f.TempDir()
	cfg := &Config{
		Version:        1,
		ProjectType:    "api",
		ProtectedPaths: []string{"internal/"},
		ImmutablePaths: []string{".pipeline-ai.json", ".agents/hooks.json"},
		AgentPermissions: map[string]AgentPermission{
			"dev-implementation": {
				Deny: []string{"**/*_test.go", "**/*.test.*"},
			},
			"test-writer": {
				Allow: []string{"**/*_test.go", "**/testdata/**"},
			},
		},
		root: root,
	}

	f.Fuzz(func(t *testing.T, relInput string) {
		if len(relInput) > 200 || strings.ContainsRune(relInput, 0) {
			return
		}
		target := filepath.Join(root, relInput)

		// Must never panic.
		devAllowed, _ := cfg.CheckAgentWrite("dev-implementation", target)
		twAllowed, _ := cfg.CheckAgentWrite("test-writer", target)
		_ = cfg.IsProtected(target)
		_ = cfg.IsImmutable(target)

		norm := filepath.ToSlash(filepath.Clean(relInput))
		if strings.HasPrefix(norm, "..") || filepath.IsAbs(relInput) {
			return
		}

		// SEC-02 invariant 1: any case variant ending in _test.go must be denied for dev-implementation.
		if strings.HasSuffix(strings.ToLower(norm), "_test.go") && devAllowed {
			t.Fatalf("SEC-02 bypass: dev-implementation allowed on case-variant test file %q", relInput)
		}

		// SEC-02 invariant 2: test-writer must NEVER be allowed on a _test.go file whose suffix is not exact lowercase
		// (unless it lives under an exact lowercase testdata/ directory).
		if strings.HasSuffix(strings.ToLower(norm), "_test.go") &&
			!strings.HasSuffix(norm, "_test.go") &&
			!strings.Contains("/"+norm+"/", "/testdata/") &&
			twAllowed {
			t.Fatalf("SEC-02 bypass: test-writer allowed on non-lowercase test suffix %q", relInput)
		}
	})
}

// TestSymlinkDotDotResolutionHardening verifies BLOCKER-1: paths containing
// <symlink>/.. must expand the symlink BEFORE resolving "..", rather than
// prematurely applying lexical filepath.Clean.
func TestSymlinkDotDotResolutionHardening(t *testing.T) {
	const cfgBody = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json"
  ],
  "editor_agents": ["dev-implementation", "test-writer"],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["**/*_test.go"]
    },
    "docs-update": {
      "allow": ["docs/**"]
    }
  }
}`

	root := t.TempDir()
	writeConfig(t, root, cfgBody)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	docsDir := filepath.Join(root, "docs")
	internalDir := filepath.Join(root, "internal")
	authDir := filepath.Join(internalDir, "auth")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.MkdirAll(authDir, 0o755); err != nil {
		t.Fatalf("mkdir internal/auth: %v", err)
	}

	// <root>/docs/link_auth -> <root>/internal/auth
	// So <root>/docs/link_auth/../secret.go resolves via POSIX to <root>/internal/secret.go.
	linkAuth := filepath.Join(docsDir, "link_auth")
	if err := os.Symlink(authDir, linkAuth); err != nil {
		t.Fatalf("symlink link_auth: %v", err)
	}

	// <root>/docs/link_internal -> <root>/internal
	// So <root>/docs/link_internal/../.pipeline-ai.json resolves via POSIX to <root>/.pipeline-ai.json.
	linkInternal := filepath.Join(docsDir, "link_internal")
	if err := os.Symlink(internalDir, linkInternal); err != nil {
		t.Fatalf("symlink link_internal: %v", err)
	}

	sep := string(filepath.Separator)

	t.Run("BLOCKER-1 IsProtected resolves symlink before dotdot", func(t *testing.T) {
		target := linkAuth + sep + ".." + sep + "secret.go"
		if !cfg.IsProtected(target) {
			t.Errorf("IsProtected(%q) = false, want true (must resolve to internal/secret.go, not docs/secret.go)", target)
		}
	})

	t.Run("BLOCKER-1 IsImmutable resolves symlink before dotdot", func(t *testing.T) {
		target := linkInternal + sep + ".." + sep + ".pipeline-ai.json"
		if !cfg.IsImmutable(target) {
			t.Errorf("IsImmutable(%q) = false, want true (must resolve to .pipeline-ai.json)", target)
		}
	})

	t.Run("BLOCKER-1 IsAuditLogPath resolves symlink before dotdot", func(t *testing.T) {
		target := linkInternal + sep + ".." + sep + ".pipeline-state" + sep + "hook-audit.jsonl"
		if !cfg.IsAuditLogPath(target) {
			t.Errorf("IsAuditLogPath(%q) = false, want true (must resolve to .pipeline-state/hook-audit.jsonl)", target)
		}
	})

	t.Run("BLOCKER-1 CheckAgentWrite resolves symlink before dotdot", func(t *testing.T) {
		target := linkInternal + sep + ".." + sep + "internal" + sep + "foo_test.go"
		allowed, reason := cfg.CheckAgentWrite("dev-implementation", target)
		if allowed {
			t.Errorf("CheckAgentWrite(dev-implementation, %q) = (true, %q), want denied", target, reason)
		}

		// docs-update only allows docs/**; docs/link_internal/../internal/secret.go resolves to internal/secret.go
		// (NOT docs/internal/secret.go) and MUST be denied.
		escapeTarget := linkInternal + sep + ".." + sep + "internal" + sep + "secret.go"
		if docsAllowed, docsReason := cfg.CheckAgentWrite("docs-update", escapeTarget); docsAllowed {
			t.Errorf("CheckAgentWrite(docs-update, %q) = (true, %q), want denied (must resolve to internal/secret.go, not docs/internal/secret.go)", escapeTarget, docsReason)
		}
	})
}

// TestMatchesAnyDirectoryAndTrailingSlashHardening verifies BLOCKER-3:
// directory targets without trailing slash still match trailing-slash rules
// in protected_paths and immutable_paths without false-positive prefix matches.
func TestMatchesAnyDirectoryAndTrailingSlashHardening(t *testing.T) {
	const cfgBody = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "immutable_paths": ["internal/core/"]
}`

	root := t.TempDir()
	writeConfig(t, root, cfgBody)
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	sep := string(filepath.Separator)

	protectedTests := []struct {
		name string
		path string
		want bool
	}{
		{"BLOCKER-3 exact directory without trailing slash", filepath.Join(root, "internal"), true},
		{"BLOCKER-3 exact directory with trailing slash", filepath.Join(root, "internal") + sep, true},
		{"BLOCKER-3 uppercase directory without trailing slash", filepath.Join(root, "INTERNAL"), true},
		{"sibling prefix internals/x.go does not match", filepath.Join(root, "internals", "x.go"), false},
		{"sibling directory internals does not match", filepath.Join(root, "internals"), false},
	}

	for _, tt := range protectedTests {
		t.Run("IsProtected/"+tt.name, func(t *testing.T) {
			if got := cfg.IsProtected(tt.path); got != tt.want {
				t.Errorf("IsProtected(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}

	immutableTests := []struct {
		name string
		path string
		want bool
	}{
		{"BLOCKER-3 exact immutable directory without trailing slash", filepath.Join(root, "internal", "core"), true},
		{"BLOCKER-3 exact immutable directory with trailing slash", filepath.Join(root, "internal", "core") + sep, true},
		{"BLOCKER-3 uppercase immutable directory without trailing slash", filepath.Join(root, "INTERNAL", "CORE"), true},
		{"sibling prefix internal/core_extra does not match", filepath.Join(root, "internal", "core_extra"), false},
	}

	for _, tt := range immutableTests {
		t.Run("IsImmutable/"+tt.name, func(t *testing.T) {
			if got := cfg.IsImmutable(tt.path); got != tt.want {
				t.Errorf("IsImmutable(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// TestDenyPatternCaseFoldValidationAndNilReceiver verifies SUGGESTION-1:
// deny patterns whose lowercased/case-folded form is invalid path.Match syntax
// (e.g. "[A-_]" -> "[a-_]") are rejected at config load time, Unicode case-folding
// is consistent, and nil Config receivers are safe.
func TestDenyPatternCaseFoldValidationAndNilReceiver(t *testing.T) {
	t.Run("SUGGESTION-1 Load rejects deny pattern invalid after case-folding", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, `{
  "version": 1,
  "project_type": "cli",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation"],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["internal/[A-_]*.go"]
    }
  }
}`)
		if _, err := Load(dir); err == nil {
			t.Errorf("Load() succeeded for deny pattern %q whose folded form [a-_] is invalid path.Match syntax; want error", "internal/[A-_]*.go")
		}
	})

	t.Run("SUGGESTION-1 Unicode case-folding consistency", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, `{
  "version": 1,
  "project_type": "cli",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation"],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["internal/kelvin_k.go"]
    }
  }
}`)
		cfg, err := Load(dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		// U+212A KELVIN SIGN ('K') folds to 'k' under Unicode case-folding (ToLower(ToUpper)).
		kelvinTarget := filepath.Join(dir, "internal", "kelvin_\u212a.go")
		if allowed, _ := cfg.CheckAgentWrite("dev-implementation", kelvinTarget); allowed {
			t.Errorf("CheckAgentWrite allowed Unicode Kelvin sign variant %q despite deny pattern", kelvinTarget)
		}
	})

	t.Run("SUGGESTION-1 nil Config receiver safety", func(t *testing.T) {
		var nilCfg *Config
		if nilCfg.IsProtected("internal/x.go") {
			t.Errorf("(*Config)(nil).IsProtected = true, want false")
		}
		if nilCfg.IsImmutable(".pipeline-ai.json") {
			t.Errorf("(*Config)(nil).IsImmutable = true, want false")
		}
		if nilCfg.IsSecuritySurface("go.mod") {
			t.Errorf("(*Config)(nil).IsSecuritySurface = true, want false")
		}
		if nilCfg.IsAuditLogPath(".pipeline-state/hook-audit.jsonl") {
			t.Errorf("(*Config)(nil).IsAuditLogPath = true, want false")
		}
	})
}
