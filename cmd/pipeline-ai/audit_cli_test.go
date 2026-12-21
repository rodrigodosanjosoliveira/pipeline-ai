package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

func TestCLIMetricsAudit(t *testing.T) {
	t.Run("empty project with no audit log returns exit 0 and VALID", func(t *testing.T) {
		dir := t.TempDir()

		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics audit exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "VALID") {
			t.Errorf("expected VALID in text output, got:\n%s", stdout.String())
		}

		stdout.Reset()
		stderr.Reset()
		code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics audit -json exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if !sum.ChainValid || sum.TotalEntries != 0 {
			t.Errorf("unexpected empty summary: %+v", sum)
		}
	})

	t.Run("populated valid audit log reports totals, breakdowns, and false-positive candidates", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		entries := []audit.Entry{
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook_test.go", Decision: "deny", Reason: "RBAC deny"},
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook_test.go", Decision: "deny", Reason: "RBAC deny"},
			{AgentType: "", Tool: "write_to_file", TargetPath: "internal/auth/token.go", Decision: "deny", Reason: "protected path"},
			{AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/hook/hook.go", Decision: "allow", Reason: "authorized"},
		}
		for i, e := range entries {
			if _, err := audit.Append(logPath, e, audit.Options{}); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		// Text mode
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics audit exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{"VALID", "dev-implementation", "main-session", "internal/hook/hook_test.go", "RBAC deny"} {
			if !strings.Contains(out, want) {
				t.Errorf("metrics audit text output missing %q:\n%s", want, out)
			}
		}

		// -json mode
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics audit -json exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if !sum.ChainValid || sum.TotalEntries != 4 || sum.DenyTotal != 3 || sum.AllowTotal != 1 {
			t.Errorf("unexpected JSON summary: %+v", sum)
		}
		if len(sum.FalsePositiveCandidates) != 1 || sum.FalsePositiveCandidates[0].Count != 2 {
			t.Errorf("unexpected FalsePositiveCandidates: %+v", sum.FalsePositiveCandidates)
		}

		// -agent mode automatically emits JSON
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"-agent", "metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("-agent metrics audit exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		var agentSum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &agentSum); err != nil {
			t.Fatalf("-agent output is not valid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if !agentSum.ChainValid || agentSum.DenyTotal != 3 {
			t.Errorf("unexpected -agent summary: %+v", agentSum)
		}
	})

	t.Run("SEC-03 tampered audit log exits 1 in both text and JSON modes", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		if _, err := audit.Append(logPath, audit.Entry{
			AgentType:  "dev-implementation",
			Tool:       "write_to_file",
			TargetPath: "internal/hook/hook_test.go",
			Decision:   "deny",
			Reason:     "RBAC deny",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append: %v", err)
		}

		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		tampered := strings.Replace(string(raw), "RBAC deny", "TAMPERED", 1)
		if err := os.WriteFile(logPath, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		// Text mode -> exit 1 and reports TAMPERED
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("metrics audit(tampered) exit = %d, want 1", code)
		}
		combined := stdout.String() + "\n" + stderr.String()
		if !strings.Contains(combined, "TAMPERED") {
			t.Errorf("expected TAMPERED in output, got:\n%s", combined)
		}

		// JSON mode -> exit 1 and chain_valid: false
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("metrics audit -json(tampered) exit = %d, want 1", code)
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON on tampered log: %v\nraw:\n%s", err, stdout.String())
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("expected ChainValid=false and non-empty ChainError, got: %+v", sum)
		}
	})

	t.Run("SEC-03 BLOCKER-3 blank line or unknown JSON field exits 1 as TAMPERED", func(t *testing.T) {
		cases := []struct {
			name   string
			tamper func(raw string) string
		}{
			{
				name: "blank line inserted between entries",
				tamper: func(raw string) string {
					lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
					return lines[0] + "\n\n" + lines[1] + "\n"
				},
			},
			{
				name: "unknown JSON field injected into entry",
				tamper: func(raw string) string {
					lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
					return strings.TrimSuffix(lines[0], "}") + `,"tampered":true}` + "\n" + lines[1] + "\n"
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))
				for i := 0; i < 2; i++ {
					if _, err := audit.Append(logPath, audit.Entry{
						AgentType:  "dev-implementation",
						Tool:       "Edit",
						TargetPath: "internal/hook/hook_test.go",
						Decision:   "deny",
						Reason:     "RBAC deny",
					}, audit.Options{}); err != nil {
						t.Fatalf("Append[%d]: %v", i, err)
					}
				}
				raw, err := os.ReadFile(logPath)
				if err != nil {
					t.Fatalf("ReadFile: %v", err)
				}
				if err := os.WriteFile(logPath, []byte(tc.tamper(string(raw))), 0o600); err != nil {
					t.Fatalf("WriteFile tampered: %v", err)
				}

				var stdout, stderr bytes.Buffer
				code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("metrics audit text exit = %d, want 1 (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
				}
				if !strings.Contains(stdout.String()+"\n"+stderr.String(), "TAMPERED") {
					t.Errorf("expected TAMPERED in output, got:\nstdout:%s\nstderr:%s", stdout.String(), stderr.String())
				}

				stdout.Reset()
				stderr.Reset()
				code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("metrics audit -json exit = %d, want 1", code)
				}
				var sum audit.Summary
				if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
					t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
				}
				if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
					t.Errorf("expected ChainValid=false and non-empty ChainError, got %+v", sum)
				}
			})
		}
	})

	t.Run("hardening double-dash --dir flag works before audit subcommand", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))
		if _, err := audit.Append(logPath, audit.Entry{
			AgentType:  "pm-triage",
			Tool:       "write_to_file",
			TargetPath: "internal/hook/hook.go",
			Decision:   "deny",
			Reason:     "unauthorized agent",
		}, audit.Options{}); err != nil {
			t.Fatalf("Append: %v", err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "--dir", dir, "audit", "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics --dir <dir> audit -json exit = %d, want 0 (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if !sum.ChainValid || sum.DenyTotal != 1 {
			t.Errorf("expected ChainValid=true and DenyTotal=1, got %+v", sum)
		}
	})

	t.Run("SEC-03 rotated backups aggregated in metrics audit text and JSON modes", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		opts := audit.Options{RootDir: dir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"rotated-oldest", "rotated-mid", "active-latest"} {
			if _, err := audit.Append(logPath, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/hook/hook_test.go",
				Decision:   "deny",
				Reason:     reason,
			}, opts); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		// Text mode
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics audit exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		outLower := strings.ToLower(stdout.String())
		if !strings.Contains(stdout.String(), "VALID") {
			t.Errorf("expected VALID in text output, got:\n%s", stdout.String())
		}
		if !strings.Contains(outLower, "rotated") {
			t.Errorf("expected rotated file info in text output when RotatedFiles > 0, got:\n%s", stdout.String())
		}

		// JSON mode
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics audit -json exit = %d, want 0 (stderr: %s)", code, stderr.String())
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if !sum.ChainValid || sum.TotalEntries != 3 || sum.DenyTotal != 3 || sum.FilesVerified != 3 || sum.RotatedFiles != 2 {
			t.Errorf("unexpected rotated JSON summary: %+v", sum)
		}
	})

	t.Run("SEC-03 tampered rotated backup .1 causes metrics audit to exit 1 and report TAMPERED", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		opts := audit.Options{RootDir: dir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"backup-entry", "active-entry"} {
			if _, err := audit.Append(logPath, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/hook/hook_test.go",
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
		tampered := strings.Replace(string(raw), "backup-entry", "FORGED", 1)
		if err := os.WriteFile(b1, []byte(tampered), 0o600); err != nil {
			t.Fatalf("WriteFile tampered .1: %v", err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("metrics audit(tampered .1) exit = %d, want 1", code)
		}
		combined := stdout.String() + "\n" + stderr.String()
		if !strings.Contains(combined, "TAMPERED") || !strings.Contains(combined, "hook-audit.jsonl.1") {
			t.Errorf("expected TAMPERED and hook-audit.jsonl.1 in output, got:\n%s", combined)
		}

		stdout.Reset()
		stderr.Reset()
		code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("metrics audit -json(tampered .1) exit = %d, want 1", code)
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if sum.ChainValid || !strings.Contains(sum.ChainError, "hook-audit.jsonl.1") {
			t.Errorf("expected ChainValid=false mentioning hook-audit.jsonl.1, got: %+v", sum)
		}
	})

	t.Run("SEC-03 deleted active log while .1 backup exists causes metrics audit to exit 1", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))

		opts := audit.Options{RootDir: dir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"backup-entry", "active-entry"} {
			if _, err := audit.Append(logPath, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/hook/hook_test.go",
				Decision:   "deny",
				Reason:     reason,
			}, opts); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		if err := os.Remove(logPath); err != nil {
			t.Fatalf("Remove active log: %v", err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("metrics audit(missing active with .1) exit = %d, want 1", code)
		}
		if !strings.Contains(stdout.String()+"\n"+stderr.String(), "TAMPERED") {
			t.Errorf("expected TAMPERED when active log deleted while .1 exists, got:\n%s", stdout.String())
		}

		stdout.Reset()
		stderr.Reset()
		code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("metrics audit -json(missing active with .1) exit = %d, want 1", code)
		}
		var sum audit.Summary
		if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
		}
		if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("expected ChainValid=false with ChainError, got: %+v", sum)
		}
	})

	t.Run("BLOCKER-1 parent and intermediate symlinked directories exit 1 and report TAMPERED", func(t *testing.T) {
		cases := []struct {
			name  string
			setup func(t *testing.T, dir string)
		}{
			{
				name: "parent .pipeline-state symlink to empty external dir",
				setup: func(t *testing.T, dir string) {
					outsideEmpty := t.TempDir()
					if err := os.Symlink(outsideEmpty, filepath.Join(dir, ".pipeline-state")); err != nil {
						t.Fatalf("symlink .pipeline-state: %v", err)
					}
				},
			},
			{
				name: "parent .pipeline-state symlink to forged valid audit log dir",
				setup: func(t *testing.T, dir string) {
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
						t.Fatalf("symlink .pipeline-state -> forged: %v", err)
					}
				},
			},
			{
				name: "intermediate symlink for custom hook_audit.path",
				setup: func(t *testing.T, dir string) {
					outsideDir := t.TempDir()
					if err := os.MkdirAll(filepath.Join(outsideDir, "audit"), 0o750); err != nil {
						t.Fatalf("mkdir outside/audit: %v", err)
					}
					cfgBody := `{
						"version": 1,
						"project_type": "cli",
						"protected_paths": ["internal/"],
						"hook_audit": {"path": "logs/audit/hooks.jsonl"}
					}`
					if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(cfgBody), 0o644); err != nil {
						t.Fatalf("write config: %v", err)
					}
					if err := os.Symlink(outsideDir, filepath.Join(dir, "logs")); err != nil {
						t.Fatalf("symlink logs: %v", err)
					}
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				tc.setup(t, dir)

				var stdout, stderr bytes.Buffer
				code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("metrics audit exit = %d, want 1 (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
				}
				if !strings.Contains(stdout.String()+"\n"+stderr.String(), "TAMPERED") {
					t.Errorf("expected TAMPERED in output, got:\nstdout:%s\nstderr:%s", stdout.String(), stderr.String())
				}

				stdout.Reset()
				stderr.Reset()
				code = run([]string{"metrics", "audit", "-dir", dir, "-json"}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("metrics audit -json exit = %d, want 1", code)
				}
				var sum audit.Summary
				if err := json.Unmarshal(stdout.Bytes(), &sum); err != nil {
					t.Fatalf("invalid JSON: %v\nraw:\n%s", err, stdout.String())
				}
				if sum.ChainValid || strings.TrimSpace(sum.ChainError) == "" {
					t.Errorf("expected ChainValid=false with ChainError, got: %+v", sum)
				}
			})
		}
	})

	t.Run("BLOCKER-2 case-variant tampered or orphaned HOOK-AUDIT.JSONL.1 exits 1 and reports TAMPERED", func(t *testing.T) {
		for _, orphan := range []bool{false, true} {
			subName := "tampered_with_active"
			if orphan {
				subName = "orphaned_without_active"
			}
			t.Run(subName, func(t *testing.T) {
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
				if orphan {
					raw, _ := os.ReadFile(logPath)
					_ = os.Remove(logPath)
					if err := os.WriteFile(upperBackup, raw, 0o600); err != nil {
						t.Fatalf("write orphaned HOOK-AUDIT.JSONL.1: %v", err)
					}
				} else {
					if err := os.WriteFile(upperBackup, []byte(`{"forged":true}`+"\n"), 0o600); err != nil {
						t.Fatalf("write tampered HOOK-AUDIT.JSONL.1: %v", err)
					}
				}

				var stdout, stderr bytes.Buffer
				code := run([]string{"metrics", "audit", "-dir", dir}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("metrics audit exit = %d, want 1 (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
				}
				if !strings.Contains(stdout.String()+"\n"+stderr.String(), "TAMPERED") {
					t.Errorf("expected TAMPERED in output, got:\nstdout:%s\nstderr:%s", stdout.String(), stderr.String())
				}
			})
		}
	})
}

func TestCLIMetricsSummaryIncludesHookAudit(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, filepath.FromSlash(config.DefaultHookAuditPath))
	if _, err := audit.Append(logPath, audit.Entry{
		AgentType:  "pm-triage",
		Tool:       "write_to_file",
		TargetPath: "internal/hook/hook.go",
		Decision:   "deny",
		Reason:     "unauthorized agent",
	}, audit.Options{}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	// Text summary includes Hook Audit Log section.
	var stdout, stderr bytes.Buffer
	code := run([]string{"metrics", "summary", "-dir", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("metrics summary exit = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Hook Audit Log:") {
		t.Errorf("metrics summary text output missing 'Hook Audit Log:' section:\n%s", stdout.String())
	}

	// JSON summary includes hook_audit object.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"metrics", "summary", "-dir", dir, "-json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("metrics summary -json exit = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	var parsed struct {
		HookAudit *audit.Summary `json:"hook_audit"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON in metrics summary: %v\nraw:\n%s", err, stdout.String())
	}
	if parsed.HookAudit == nil || parsed.HookAudit.DenyTotal != 1 || !parsed.HookAudit.ChainValid {
		t.Errorf("unexpected hook_audit in metrics summary JSON: %+v", parsed.HookAudit)
	}

	t.Run("metrics summary prints Files Verified when rotated backups exist", func(t *testing.T) {
		rotDir := t.TempDir()
		rotLog := filepath.Join(rotDir, filepath.FromSlash(config.DefaultHookAuditPath))
		opts := audit.Options{RootDir: rotDir, MaxBytes: 350, MaxBackups: 3}
		for i, reason := range []string{"rotated-1", "rotated-2", "active-3"} {
			if _, err := audit.Append(rotLog, audit.Entry{
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/hook/hook_test.go",
				Decision:   "deny",
				Reason:     reason,
			}, opts); err != nil {
				t.Fatalf("Append[%d]: %v", i, err)
			}
		}

		var outBuf, errBuf bytes.Buffer
		c := run([]string{"metrics", "summary", "-dir", rotDir}, &outBuf, &errBuf)
		if c != 0 {
			t.Fatalf("metrics summary exit = %d, want 0 (stderr: %s)", c, errBuf.String())
		}
		out := outBuf.String()
		if !strings.Contains(out, "VALID") {
			t.Errorf("metrics summary missing VALID:\n%s", out)
		}
		if !strings.Contains(out, "Files Verified:") {
			t.Errorf("metrics summary missing 'Files Verified:' when rotated backups exist:\n%s", out)
		}
	})
}

func TestCLISchemaMetricsIncludesAudit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"schema", "metrics"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("schema metrics exit = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	var cmd CommandSchema
	if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
		t.Fatalf("invalid JSON from schema metrics: %v", err)
	}
	if !strings.Contains(cmd.Description, "audit") && !strings.Contains(cmd.Usage, "audit") {
		t.Errorf("schema metrics should mention 'audit' in Description (%q) or Usage (%q)", cmd.Description, cmd.Usage)
	}
}
