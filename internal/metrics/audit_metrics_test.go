package metrics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

func TestGetDORAHookAudit(t *testing.T) {
	t.Run("absent audit log leaves HookAudit nil", func(t *testing.T) {
		dir := t.TempDir()
		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit != nil {
			t.Errorf("HookAudit = %+v, want nil when audit log does not exist", dora.HookAudit)
		}
	})

	t.Run("valid default audit log populates HookAudit summary", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		if _, err := audit.Append(logPath, audit.Entry{
			AgentType:  "",
			Tool:       "write_to_file",
			TargetPath: "internal/hook/hook.go",
			Decision:   "deny",
			Reason:     "protected path",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append 1: %v", err)
		}
		if _, err := audit.Append(logPath, audit.Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/hook/hook_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append 2: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil, want populated summary")
		}
		if !dora.HookAudit.ChainValid {
			t.Errorf("HookAudit.ChainValid = false, want true (err=%q)", dora.HookAudit.ChainError)
		}
		if dora.HookAudit.TotalEntries != 2 || dora.HookAudit.DenyTotal != 2 {
			t.Errorf("HookAudit counts = total:%d deny:%d, want 2/2", dora.HookAudit.TotalEntries, dora.HookAudit.DenyTotal)
		}
		if dora.HookAudit.ByAgent["main-session"] != 1 || dora.HookAudit.ByAgent["dev-implementation"] != 1 {
			t.Errorf("HookAudit.ByAgent = %v, want main-session:1 and dev-implementation:1", dora.HookAudit.ByAgent)
		}

		// CalculateDORAWithOptions must also populate HookAudit identically.
		doraVal, err := CalculateDORAWithOptions(dir)
		if err != nil {
			t.Fatalf("CalculateDORAWithOptions: %v", err)
		}
		if doraVal.HookAudit == nil || doraVal.HookAudit.DenyTotal != 2 {
			t.Errorf("CalculateDORAWithOptions HookAudit = %+v, want DenyTotal=2", doraVal.HookAudit)
		}
	})

	t.Run("custom hook_audit.path in config is respected", func(t *testing.T) {
		dir := t.TempDir()
		cfgBody := `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"hook_audit": {
				"path": "logs/custom-hook-audit.jsonl"
			}
		}`
		if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(cfgBody), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		customPath := filepath.Join(dir, "logs", "custom-hook-audit.jsonl")
		if _, err := audit.Append(customPath, audit.Entry{
			AgentType:  "test-writer",
			Tool:       "write_to_file",
			TargetPath: "internal/hook/hook.go",
			Decision:   "deny",
			Reason:     "RBAC allowlist",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append custom: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil for custom hook_audit.path")
		}
		if dora.HookAudit.DenyTotal != 1 || !dora.HookAudit.ChainValid {
			t.Errorf("unexpected custom HookAudit: %+v", dora.HookAudit)
		}
	})

	t.Run("SEC-03 tampered audit log surfaces ChainValid=false in DORA metrics", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		if _, err := audit.Append(logPath, audit.Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/a_test.go",
			Decision:   "deny",
			Reason:     "original-reason",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append: %v", err)
		}
		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		tampered := strings.Replace(string(raw), "original-reason", "forged-reason", 1)
		if err := os.WriteFile(logPath, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile tampered: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA should not fail on tampered audit log: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil on tampered log, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid {
			t.Errorf("HookAudit.ChainValid = true on tampered log, want false")
		}
		if strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("HookAudit.ChainError is empty on tampered log")
		}
	})

	t.Run("hardening dangling symlink at audit log path surfaces ChainValid=false", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, ".pipeline-state")
		if err := os.MkdirAll(stateDir, 0o750); err != nil {
			t.Fatalf("mkdir stateDir: %v", err)
		}
		linkPath := filepath.Join(stateDir, "hook-audit.jsonl")
		if err := os.Symlink(filepath.Join(dir, "nonexistent.jsonl"), linkPath); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA should not fail on dangling symlink audit log: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil on dangling symlink, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid {
			t.Errorf("HookAudit.ChainValid = true on dangling symlink, want false")
		}
		if strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("HookAudit.ChainError is empty on dangling symlink")
		}
	})
}
