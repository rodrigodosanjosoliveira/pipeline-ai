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

	t.Run("SEC-03 rotated backups are aggregated in GetDORA HookAudit summary", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		// Small MaxBytes forces rotation across 3 appends -> active + .1 + .2.
		opts := audit.Options{RootDir: dir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"rotated-oldest", "rotated-mid", "active-latest"} {
			if _, err := audit.Append(logPath, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/pkg/file_test.go",
				Decision:   "deny",
				Reason:     reason,
			}, opts); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil, want aggregated summary")
		}
		if !dora.HookAudit.ChainValid {
			t.Fatalf("HookAudit.ChainValid = false (%q), want true", dora.HookAudit.ChainError)
		}
		if dora.HookAudit.TotalEntries != 3 || dora.HookAudit.DenyTotal != 3 {
			t.Errorf("HookAudit totals = %d/%d, want 3/3", dora.HookAudit.TotalEntries, dora.HookAudit.DenyTotal)
		}
		if dora.HookAudit.RotatedFiles != 2 || dora.HookAudit.FilesVerified != 3 {
			t.Errorf("HookAudit RotatedFiles/FilesVerified = %d/%d, want 2/3", dora.HookAudit.RotatedFiles, dora.HookAudit.FilesVerified)
		}
	})

	t.Run("SEC-03 tampered rotated backup .1 surfaces ChainValid=false in GetDORA", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		opts := audit.Options{RootDir: dir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"backup-entry", "active-entry"} {
			if _, err := audit.Append(logPath, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/pkg/file_test.go",
				Decision:   "deny",
				Reason:     reason,
			}, opts); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		b1 := logPath + ".1"
		raw, err := os.ReadFile(b1)
		if err != nil {
			t.Fatalf("ReadFile .1: %v", err)
		}
		tampered := strings.Replace(string(raw), "backup-entry", "forged-entry", 1)
		if err := os.WriteFile(b1, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile tampered .1: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid {
			t.Errorf("HookAudit.ChainValid = true despite tampered .1 backup, want false")
		}
		if !strings.Contains(dora.HookAudit.ChainError, "hook-audit.jsonl.1") {
			t.Errorf("HookAudit.ChainError = %q, want mention of hook-audit.jsonl.1", dora.HookAudit.ChainError)
		}
	})

	t.Run("SEC-03 deleted active log while .1 backup exists surfaces ChainValid=false (not nil)", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		opts := audit.Options{RootDir: dir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"backup-entry", "active-entry"} {
			if _, err := audit.Append(logPath, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/pkg/file_test.go",
				Decision:   "deny",
				Reason:     reason,
			}, opts); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		if err := os.Remove(logPath); err != nil {
			t.Fatalf("Remove active log: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil when active log deleted while .1 backup exists, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid {
			t.Errorf("HookAudit.ChainValid = true despite deleted active log with .1 backup present, want false")
		}
		if strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("HookAudit.ChainError is empty when active log deleted with .1 backup present")
		}
	})

	t.Run("BLOCKER-1 parent directory symlink to empty dir surfaces ChainValid=false in GetDORA", func(t *testing.T) {
		dir := t.TempDir()
		outsideEmpty := t.TempDir()
		if err := os.Symlink(outsideEmpty, filepath.Join(dir, ".pipeline-state")); err != nil {
			t.Fatalf("symlink .pipeline-state: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil for symlinked .pipeline-state -> empty, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid || strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("HookAudit = %+v, want ChainValid=false with ChainError", dora.HookAudit)
		}
	})

	t.Run("BLOCKER-1 parent directory symlink to forged valid audit log surfaces ChainValid=false in GetDORA", func(t *testing.T) {
		dir := t.TempDir()
		forgedDir := t.TempDir()
		if _, err := audit.Append(filepath.Join(forgedDir, "hook-audit.jsonl"), audit.Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/safe.go",
			Decision:   "allow",
			Reason:     "forged",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append forged: %v", err)
		}
		if err := os.Symlink(forgedDir, filepath.Join(dir, ".pipeline-state")); err != nil {
			t.Fatalf("symlink .pipeline-state -> forgedDir: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil for symlinked .pipeline-state -> forgedDir, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid || strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("GetDORA trusted forged log via symlinked parent: %+v, want ChainValid=false", dora.HookAudit)
		}
	})

	t.Run("BLOCKER-1 intermediate directory symlink for custom hook_audit.path surfaces ChainValid=false in GetDORA", func(t *testing.T) {
		dir := t.TempDir()
		outsideDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(outsideDir, "audit"), 0o750); err != nil {
			t.Fatalf("mkdir outside/audit: %v", err)
		}
		cfgBody := `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"hook_audit": {
				"path": "logs/audit/hooks.jsonl"
			}
		}`
		if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(cfgBody), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(dir, "logs")); err != nil {
			t.Fatalf("symlink logs -> outsideDir: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil for intermediate symlink logs/audit/hooks.jsonl, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid || strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("HookAudit = %+v, want ChainValid=false with ChainError", dora.HookAudit)
		}
	})

	t.Run("BLOCKER-2 case-variant tampered backup HOOK-AUDIT.JSONL.1 surfaces ChainValid=false in GetDORA", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))
		if _, err := audit.Append(logPath, audit.Entry{
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/a_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny",
		}, audit.Options{RootDir: dir}); err != nil {
			t.Fatalf("Append: %v", err)
		}
		upperBackup := filepath.Join(dir, ".pipeline-state", "HOOK-AUDIT.JSONL.1")
		if err := os.WriteFile(upperBackup, []byte(`{"forged":true}`+"\n"), 0o600); err != nil {
			t.Fatalf("write HOOK-AUDIT.JSONL.1: %v", err)
		}

		dora, err := GetDORA(dir)
		if err != nil {
			t.Fatalf("GetDORA: %v", err)
		}
		if dora.HookAudit == nil {
			t.Fatalf("HookAudit is nil, want non-nil with ChainValid=false")
		}
		if dora.HookAudit.ChainValid || strings.TrimSpace(dora.HookAudit.ChainError) == "" {
			t.Errorf("GetDORA missed tampered case-variant HOOK-AUDIT.JSONL.1: %+v", dora.HookAudit)
		}
	})
}
