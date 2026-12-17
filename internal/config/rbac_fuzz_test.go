package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func FuzzCheckAgentWrite(f *testing.F) {
	f.Add("dev-implementation", "**/*_test.go", "internal/hook/hook_test.go")
	f.Add("test-writer", "**/testdata/**", "internal/config/testdata/a/b.json")
	f.Add("docs-update", "docs-ai/", "docs-ai/deliveries/DEL-068/report.md")
	f.Add("DEV-IMPLEMENTATION", "**/**/**/**/*_test.go", "a/a/a/a/a/a/a/a/file.go")
	f.Add("test-writer", "[unclosed", "internal/a.go")
	f.Add("test-writer", "../escape", "internal/a.go")
	f.Add("test-writer", "/etc/passwd", "/etc/passwd")
	f.Add("test-writer", "C:/Windows/**", "internal/a.go")
	f.Add("  test-writer  ", "*.go", "main.go")
	f.Add("", "**/*", "internal/a.go")

	root := f.TempDir()

	f.Fuzz(func(t *testing.T, agent, pattern, relInput string) {
		if len(agent) > 64 || len(pattern) > 128 || len(relInput) > 256 {
			return
		}
		if strings.ContainsRune(relInput, 0) || strings.ContainsRune(pattern, 0) {
			return
		}

		// 1. Validate config containing the fuzzed pattern; must never panic.
		cfg := &Config{
			Version:        1,
			ProjectType:    "cli",
			ProtectedPaths: []string{"internal/"},
			AgentPermissions: map[string]AgentPermission{
				agent: {Allow: []string{pattern}},
			},
			root: root,
		}
		if err := cfg.validate(); err != nil {
			// Invalid agent or pattern rejected cleanly.
			return
		}

		target := filepath.Join(root, relInput)

		// 2. CheckAgentWrite must never panic and must maintain core invariants.
		allowed, reason := cfg.CheckAgentWrite(agent, target)
		if !allowed && strings.TrimSpace(reason) == "" {
			t.Fatalf("denied without reason: agent=%q pattern=%q target=%q", agent, pattern, target)
		}
		if allowed && reason != "" {
			t.Fatalf("allowed with non-empty reason %q: agent=%q pattern=%q target=%q", reason, agent, pattern, target)
		}

		// 3. Case-insensitivity & whitespace trimming invariance (SEC-04).
		allowedUpper, _ := cfg.CheckAgentWrite(" "+strings.ToUpper(agent)+" ", target)
		if allowedUpper != allowed {
			t.Fatalf("SEC-04 case/whitespace mismatch: agent=%q allowed=%v upper=%v", agent, allowed, allowedUpper)
		}

		// 4. Outside-root fail-closed invariant (SEC-01).
		outsideTarget := filepath.Join(filepath.Dir(root), "outside-fuzz-file.go")
		if outAllowed, _ := cfg.CheckAgentWrite(agent, outsideTarget); outAllowed {
			t.Fatalf("SEC-01 outside-root path was allowed for RBAC-bound agent=%q pattern=%q", agent, pattern)
		}

		// 5. Explicit deny overrides allow invariant (SEC-03).
		denyWinsCfg := &Config{
			Version:        1,
			ProjectType:    "cli",
			ProtectedPaths: []string{"internal/"},
			AgentPermissions: map[string]AgentPermission{
				agent: {
					Allow: []string{pattern},
					Deny:  []string{pattern},
				},
			},
			root: root,
		}
		if err := denyWinsCfg.validate(); err != nil {
			t.Fatalf("expected valid config when duplicating valid pattern: %v", err)
		}
		if bothAllowed, _ := denyWinsCfg.CheckAgentWrite(agent, target); bothAllowed {
			t.Fatalf("SEC-03 deny did not override identical allow pattern=%q target=%q", pattern, target)
		}
	})
}
