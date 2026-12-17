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
