package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIRouting(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantExit   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "help with no arguments",
			args:       []string{},
			wantExit:   0,
			wantStdout: "Usage: pipeline-ai <command> [arguments]",
		},
		{
			name:       "help command",
			args:       []string{"help"},
			wantExit:   0,
			wantStdout: "Available commands:",
		},
		{
			name:       "version command",
			args:       []string{"version"},
			wantExit:   0,
			wantStdout: "pipeline-ai v0.16.0",
		},
		{
			name:       "unknown command",
			args:       []string{"nonexistent-command"},
			wantExit:   1,
			wantStderr: "unknown command: \"nonexistent-command\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run(tt.args, &stdout, &stderr)

			if exitCode != tt.wantExit {
				t.Errorf("run(%v) exitCode = %d, want %d", tt.args, exitCode, tt.wantExit)
			}
			if tt.wantStdout != "" && !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout does not contain %q; output:\n%s", tt.wantStdout, stdout.String())
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr does not contain %q; output:\n%s", tt.wantStderr, stderr.String())
			}
		})
	}
}

func TestCLISyncAndDoctor(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Doctor in an empty directory
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"doctor", "-dir", tmpDir}, &stdout, &stderr)
	if exitCode == 0 {
		t.Errorf("doctor should return non-zero exit code in an empty directory without config")
	}
	if !strings.Contains(stdout.String(), "pipeline-ai doctor") {
		t.Errorf("unexpected doctor output:\n%s", stdout.String())
	}

	// 2. Init with non-interactive flags
	stdout.Reset()
	stderr.Reset()
	initArgs := []string{
		"init",
		"-name", "my-test-app",
		"-type", "desktop",
		"-db", "postgres",
		"-dir", tmpDir,
		"-no-git",
	}
	exitCode = run(initArgs, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(init) failed: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}

	// 3. Sync in the newly created project
	stdout.Reset()
	stderr.Reset()
	exitCode = run([]string{"sync", "-dir", tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(sync) failed: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Sync completed successfully") {
		t.Errorf("unexpected sync output:\n%s", stdout.String())
	}

	// 4. Doctor in the initialized project
	stdout.Reset()
	stderr.Reset()
	_ = run([]string{"doctor", "-dir", tmpDir}, &stdout, &stderr)
	// Should report Go Runtime and Configuration (.pipeline-ai.json) with PASS
	if !strings.Contains(stdout.String(), "Configuration (.pipeline-ai.json)") {
		t.Errorf("doctor did not find configuration:\n%s", stdout.String())
	}

	// 5. Doctor with -json flag
	stdout.Reset()
	stderr.Reset()
	_ = run([]string{"doctor", "-dir", tmpDir, "-json"}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), `"ok":`) || !strings.Contains(stdout.String(), `"results":`) {
		t.Errorf("doctor -json did not return expected fields:\n%s", stdout.String())
	}
}

func TestCLIValidate(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// validate without report argument
	exitCode := run([]string{"validate"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Errorf("validate without arguments should fail with usage error")
	}

	// validate with nonexistent file
	stdout.Reset()
	stderr.Reset()
	exitCode = run([]string{"validate", "nonexistent-file.md"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Errorf("validate with nonexistent file should fail")
	}

	// validate with valid report and -no-git
	tmpDir := t.TempDir()
	validReport := `---
delivery_id: DEL-999
task_code: TASK-1
title: CLI Test
type: feat
status: draft
require_security: false
date: 2026-10-21
---

## Context

Explanatory context text describing the completed technical delivery.

## Scope

- Tested module

## Implementation

Implementation completed according to the approved scope.

## Tests

Unit tests executed.

## Code Review

Technical review completed.

## Final Checklist

- [x] Tests passing
- [x] Invariants respected
- [x] No warnings
`
	reportPath := filepath.Join(tmpDir, "report.md")
	if err := os.WriteFile(reportPath, []byte(validReport), 0644); err != nil {
		t.Fatal(err)
	}

	// Create fake config and fake index
	cfg := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "editor_agents": ["dev-implementation"]}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	_ = os.MkdirAll(delivDir, 0755)
	indexContent := "| DEL-999 | TASK-1 | CLI Test | feat | 2026-10-21 | draft |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = run([]string{"validate", "-no-git", reportPath}, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("validate failed on valid report: exitCode=%d, stdout:\n%s\nstderr:\n%s", exitCode, stdout.String(), stderr.String())
	}
}

func TestCLIMCP(t *testing.T) {
	// Test clean MCP startup and shutdown via CLI
	var stdout, stderr bytes.Buffer
	stdin := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}\n")
	exitCode := runWithStdin([]string{"mcp"}, stdin, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("runWithStdin(mcp) want exit code 0, got %d. Stderr: %s", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"protocolVersion":"2024-11-05"`) {
		t.Errorf("initialize response not found in stdout:\n%s", stdout.String())
	}
}

func TestCLIInitCLI(t *testing.T) {
	tmpDir := t.TempDir()

	var stdout, stderr bytes.Buffer
	initArgs := []string{
		"init",
		"-name", "cli-tool",
		"-type", "cli",
		"-db", "postgres",
		"-dir", tmpDir,
		"-no-git",
	}
	exitCode := run(initArgs, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(init -type cli) failed: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}

	mainFile := filepath.Join(tmpDir, "cmd", "cli-tool", "main.go")
	if _, err := os.Stat(mainFile); err != nil {
		t.Errorf("CLI main file %s was not created: %v", mainFile, err)
	}
}

func TestCLIDeliveryCommands(t *testing.T) {
	tmpDir := t.TempDir()

	// Create .pipeline-ai.json to simulate a valid project
	cfg := `{"version": 1, "project_type": "api", "protected_paths": ["internal/"]}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		args       []string
		wantExit   int
		wantStdout string
		wantStderr string
		checkState func(t *testing.T, dir string)
	}{
		{
			name:       "delivery open without argument fails with usage error",
			args:       []string{"delivery", "open", "-dir", tmpDir},
			wantExit:   1,
			wantStderr: "delivery_id is required",
		},
		{
			name:       "delivery open DEL-001 opens successfully",
			args:       []string{"delivery", "open", "DEL-001", "-dir", tmpDir, "-ttl", "1h"},
			wantExit:   0,
			wantStdout: "DEL-001",
			checkState: func(t *testing.T, dir string) {
				stateFile := filepath.Join(dir, ".pipeline-state", "active-delivery.json")
				data, err := os.ReadFile(stateFile)
				if err != nil {
					t.Fatalf("file %s was not created: %v", stateFile, err)
				}
				if !strings.Contains(string(data), "DEL-001") {
					t.Errorf("active-delivery.json content does not contain DEL-001: %s", string(data))
				}
			},
		},
		{
			name:       "delivery status with active delivery displays details",
			args:       []string{"delivery", "status", "-dir", tmpDir},
			wantExit:   0,
			wantStdout: "DEL-001",
		},
		{
			name:       "delivery close closes the active delivery",
			args:       []string{"delivery", "close", "-dir", tmpDir},
			wantExit:   0,
			wantStdout: "closed",
			checkState: func(t *testing.T, dir string) {
				stateFile := filepath.Join(dir, ".pipeline-state", "active-delivery.json")
				if data, err := os.ReadFile(stateFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
					if strings.Contains(string(data), "DEL-001") {
						t.Errorf("active-delivery.json still contains DEL-001 after close: %s", string(data))
					}
				}
			},
		},
		{
			name:       "delivery status after close reports no active delivery",
			args:       []string{"delivery", "status", "-dir", tmpDir},
			wantExit:   0,
			wantStdout: "no active delivery",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run(tt.args, &stdout, &stderr)

			if exitCode != tt.wantExit {
				t.Errorf("run(%v) exitCode = %d, want %d (stdout: %s, stderr: %s)", tt.args, exitCode, tt.wantExit, stdout.String(), stderr.String())
			}

			if tt.wantStdout != "" {
				combined := strings.ToLower(stdout.String())
				if !strings.Contains(combined, strings.ToLower(tt.wantStdout)) {
					t.Errorf("stdout does not contain %q; output:\n%s", tt.wantStdout, stdout.String())
				}
			}

			if tt.wantStderr != "" {
				combined := strings.ToLower(stderr.String() + stdout.String())
				if !strings.Contains(combined, strings.ToLower(tt.wantStderr)) {
					t.Errorf("stderr does not contain %q; output:\n%s", tt.wantStderr, stderr.String())
				}
			}

			if tt.checkState != nil {
				tt.checkState(t, tmpDir)
			}
		})
	}

	t.Run("delivery close automatically records DORA metrics", func(t *testing.T) {
		delivDir := t.TempDir()
		var stdout, stderr bytes.Buffer

		if code := run([]string{"delivery", "open", "DEL-050", "-task", "TASK-050", "-dir", delivDir}, &stdout, &stderr); code != 0 {
			t.Fatalf("delivery open failed: code=%d, stderr=%s", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"delivery", "close", "-dir", delivDir}, &stdout, &stderr); code != 0 {
			t.Fatalf("delivery close failed: code=%d, stderr=%s", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"metrics", "summary", "-dir", delivDir, "-json"}, &stdout, &stderr); code != 0 {
			t.Fatalf("metrics summary -json failed: code=%d, stderr=%s", code, stderr.String())
		}

		var dora struct {
			DeploymentsTotal int `json:"deployments_total"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &dora); err != nil {
			t.Fatalf("invalid JSON in metrics summary: %v; raw:\n%s", err, stdout.String())
		}
		if dora.DeploymentsTotal != 1 {
			t.Errorf("DeploymentsTotal after delivery close = %d, want 1", dora.DeploymentsTotal)
		}
	})
}

func TestCLIValidateJSON(t *testing.T) {
	tmpDir := t.TempDir()
	validReport := `---
delivery_id: DEL-999
task_code: TASK-1
title: CLI JSON Test
type: feat
status: draft
require_security: false
date: 2026-10-21
---

## Context

Explanatory context text describing the completed technical delivery.

## Scope

- Tested module

## Implementation

Implementation completed according to the approved scope.

## Tests

$ go test ./...
ok   testmod 0.1s
PASS

## Code Review

Technical review completed.

## Final Checklist

- [x] Tests passing
- [x] Invariants respected
- [x] No warnings
`
	reportPath := filepath.Join(tmpDir, "report.md")
	if err := os.WriteFile(reportPath, []byte(validReport), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "editor_agents": ["dev-implementation"]}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	_ = os.MkdirAll(delivDir, 0755)
	indexContent := "| DEL-999 | TASK-1 | CLI JSON Test | feat | 2026-10-21 | draft |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"validate", "-json", "-no-git", reportPath}, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("validate -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
	}

	var res map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout of validate -json is not valid JSON: %v (raw: %s)", err, stdout.String())
	}

	if res["status"] != "PASS" {
		t.Errorf("res[\"status\"] = %v, want PASS", res["status"])
	}
	if res["ok"] != true {
		t.Errorf("res[\"ok\"] = %v, want true", res["ok"])
	}
}

func TestCLISensorJSON(t *testing.T) {
	tmpDir := t.TempDir()

	// Create minimal valid Go structure in tmpDir
	goMod := "module testcli\n\ngo 1.24\n"
	_ = os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0644)
	goCode := "package main\n\nfunc Hello() string { return \"world\" }\n"
	_ = os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(goCode), 0644)
	goTest := "package main\n\nimport \"testing\"\n\nfunc TestHello(t *testing.T) {\n\tif Hello() != \"world\" {\n\t\tt.Fatal(\"err\")\n\t}\n}\n"
	_ = os.WriteFile(filepath.Join(tmpDir, "main_test.go"), []byte(goTest), 0644)

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"sensor", "-dir", tmpDir, "-json"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("sensor -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
	}

	var res map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout of sensor -json is not valid JSON: %v (raw: %s)", err, stdout.String())
	}

	if res["overall"] != "PASS" {
		t.Errorf("res[\"overall\"] = %v, want PASS", res["overall"])
	}
	if res["ok"] != true {
		t.Errorf("res[\"ok\"] = %v, want true", res["ok"])
	}

	t.Run("-max-output-bytes and -verbose-output flags", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"sensor", "-dir", tmpDir, "-max-output-bytes", "32", "-verbose-output", "-json"}, &out, &errOut)
		if code != 0 {
			t.Fatalf("sensor with -max-output-bytes and -verbose-output failed with exitCode = %d, stderr: %s", code, errOut.String())
		}

		var parsed struct {
			Overall string `json:"overall"`
			OK      bool   `json:"ok"`
			Sensors []struct {
				Name         string `json:"name"`
				Truncated    bool   `json:"truncated"`
				TotalBytes   int    `json:"total_bytes"`
				OmittedBytes int    `json:"omitted_bytes"`
			} `json:"sensors"`
		}
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("stdout is not valid JSON: %v (raw: %s)", err, out.String())
		}
		if !parsed.OK || parsed.Overall != "PASS" {
			t.Errorf("parsed.Overall = %q, parsed.OK = %v, want PASS/true", parsed.Overall, parsed.OK)
		}

		foundTruncated := false
		for _, s := range parsed.Sensors {
			if s.Name == "test" && s.Truncated && s.OmittedBytes > 0 {
				foundTruncated = true
				break
			}
		}
		if !foundTruncated {
			t.Errorf("expected 'test' sensor truncated with -max-output-bytes 32; got: %+v", parsed.Sensors)
		}
	})
}

func TestCLIModuleCommands(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := `{
		"version": 1,
		"project_type": "desktop",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation"],
		"enabled_modules": ["release-ops"]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. pipeline-ai module list
	t.Run("module list", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "list", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Errorf("module list failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "release-ops") || !strings.Contains(out, "data-model") {
			t.Errorf("module list did not list expected modules. Output:\n%s", out)
		}
		// Should indicate that release-ops is enabled
		if !strings.Contains(strings.ToLower(out), "active") && !strings.Contains(strings.ToLower(out), "enabled") {
			t.Errorf("module list did not indicate active status. Output:\n%s", out)
		}
	})

	// 2. pipeline-ai module enable <module>
	t.Run("module enable valid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "enable", "data-model", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module enable failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			EnabledModules []string `json:"enabled_modules"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("corrupted JSON after enable: %v", err)
		}
		found := false
		for _, m := range parsed.EnabledModules {
			if m == "data-model" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("module data-model was not persisted in enabled_modules: %v", parsed.EnabledModules)
		}
	})

	// 3. pipeline-ai module disable <module>
	t.Run("module disable valid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "disable", "release-ops", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module disable failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			EnabledModules []string `json:"enabled_modules"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("corrupted JSON after disable: %v", err)
		}
		for _, m := range parsed.EnabledModules {
			if m == "release-ops" {
				t.Errorf("module release-ops still present in enabled_modules after disable")
			}
		}
	})

	// 4. pipeline-ai module enable <invalid-module>
	t.Run("module enable invalid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "enable", "nonexistent-module", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("module enable with invalid module should fail, got exitCode 0")
		}
		errStr := strings.ToLower(stderr.String())
		if !strings.Contains(errStr, "invalid") && !strings.Contains(errStr, "unknown") {
			t.Errorf("stderr expected message about invalid module, got: %s", stderr.String())
		}
	})

	// 5. invalid subcommands or missing arguments
	t.Run("invalid subcommands", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module"}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("pipeline-ai module without arguments should fail")
		}

		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"module", "enable", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("module enable without module name should fail")
		}

		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"module", "invalid-command"}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("module with invalid command should fail")
		}
	})
}

func TestCLIRunCommand(t *testing.T) {
	tmpDir := t.TempDir()

	writeMainFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir failed: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write failed: %v", err)
		}
	}

	cfgContent := `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update"]
}`
	writeMainFile(filepath.Join(tmpDir, ".pipeline-ai.json"), cfgContent)
	writeMainFile(filepath.Join(tmpDir, "go.mod"), "module cli_run_test\n\ngo 1.24\n")
	writeMainFile(filepath.Join(tmpDir, "calc.go"), "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	writeMainFile(filepath.Join(tmpDir, "calc_test.go"), "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"err\")\n\t}\n}\n")
	writeMainFile(filepath.Join(tmpDir, ".githooks", "pre-push"), "#!/bin/sh\nexit 0\n")
	writeMainFile(filepath.Join(tmpDir, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeMainFile(filepath.Join(tmpDir, ".agents", "hooks.json"), "{}")
	writeMainFile(filepath.Join(tmpDir, ".agents", "skills", "test-writer", "SKILL.md"), "# Test Writer")

	// Open delivery and create valid report
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"delivery", "open", "DEL-017", "-task", "TASK-017", "-dir", tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(delivery open) failed: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}

	reportContent := `---
delivery_id: DEL-017
task_code: TASK-017
title: Pipeline Runner
status: ready
require_security: false
require_migration: false
require_performance: false
---

# Context

Context.

# Scope

Scope.

# Implementation

Implementation.

# Tests

=== RUN   TestAdd
--- PASS: TestAdd (0.00s)
PASS
ok  	cli_run_test	0.001s

# Code Review

Approved with no issues.

# Final Checklist

- [x] Item 1
`
	writeMainFile(filepath.Join(tmpDir, "docs-ai", "deliveries", "DEL-017", "report.md"), reportContent)
	writeMainFile(filepath.Join(tmpDir, "docs-ai", "deliveries", "INDEX.md"), "| DEL-017 | TASK-017 | Pipeline Runner | ready |\n")

	t.Run("default text mode", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-no-git"}, &out, &errOut)
		if code != 0 {
			t.Errorf("text run returned exitCode = %d, want 0. stderr: %s", code, errOut.String())
		}
		outStr := out.String()
		if !strings.Contains(strings.ToLower(outStr), "doctor") || !strings.Contains(strings.ToLower(outStr), "sensor") {
			t.Errorf("text output does not contain expected steps:\n%s", outStr)
		}
	})

	t.Run("structured json mode", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-no-git", "-json"}, &out, &errOut)
		if code != 0 {
			t.Errorf("run -json returned exitCode = %d, want 0. stderr: %s", code, errOut.String())
		}

		var parsed struct {
			Overall    string `json:"overall"`
			OK         bool   `json:"ok"`
			DeliveryID string `json:"delivery_id"`
			Steps      []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"steps"`
		}
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("output is not valid JSON: %v; output:\n%s", err, out.String())
		}
		if parsed.Overall != "PASS" || !parsed.OK {
			t.Errorf("overall = %q, ok = %v, want PASS/true", parsed.Overall, parsed.OK)
		}
		if len(parsed.Steps) == 0 {
			t.Errorf("empty steps in JSON output")
		}
	})

	t.Run("explicit -dir, -no-git, and -delivery flags", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-delivery", "DEL-017", "-no-git", "-json"}, &out, &errOut)
		if code != 0 {
			t.Errorf("run with -delivery flag returned exitCode = %d, want 0. stderr: %s", code, errOut.String())
		}
		var parsed struct {
			DeliveryID string `json:"delivery_id"`
			Overall    string `json:"overall"`
			OK         bool   `json:"ok"`
		}
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if parsed.DeliveryID != "DEL-017" {
			t.Errorf("DeliveryID = %q, want %q", parsed.DeliveryID, "DEL-017")
		}
	})

	t.Run("-max-output-bytes flag in run", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-delivery", "DEL-017", "-no-git", "-max-output-bytes", "256", "-json"}, &out, &errOut)
		if code != 0 {
			t.Fatalf("run with -max-output-bytes returned exitCode = %d, want 0. stderr: %s", code, errOut.String())
		}
	})
}

func TestCLIHandOffValidate(t *testing.T) {
	tmpDir := t.TempDir()

	validHandoff := `FROM: architecture-guardrails
TO: test-writer
DELIVERY_ID: DEL-018
TASK_CODE: TASK-018
STATUS: ok
SCOPE: internal/handoff, cmd/pipeline-ai, internal/mcp
FILES: internal/handoff/handoff.go, internal/handoff/handoff_test.go
CONFIRMED: go test ./... executed successfully with 100% of tests passing
ASSUMPTIONS: none
RISKS: none
SIGNALS:
  SECURITY: no
  SUPPLY_CHAIN: no
  MIGRATION: no
  PERFORMANCE: no
NEXT: test-writer
REASON: TDD implementation
`
	validFile := filepath.Join(tmpDir, "valid_handoff.txt")
	if err := os.WriteFile(validFile, []byte(validHandoff), 0o644); err != nil {
		t.Fatalf("failed to create valid handoff file: %v", err)
	}

	invalidHandoff := `FROM: dev-implementation
TO: qa-validation
DELIVERY_ID: DEL-018
STATUS: invalid-status
CONFIRMED: verified and ok
NEXT: qa-validation
REASON: test
`
	invalidFile := filepath.Join(tmpDir, "invalid_handoff.txt")
	if err := os.WriteFile(invalidFile, []byte(invalidHandoff), 0o644); err != nil {
		t.Fatalf("failed to create invalid handoff file: %v", err)
	}

	t.Run("valid handoff via file", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", validFile}, &stdout, &stderr)
		if code != 0 {
			t.Errorf("handoff validate returned exitCode = %d, want 0; stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Valid") && !strings.Contains(strings.ToLower(stdout.String()), "ok") {
			t.Errorf("handoff validate output does not confirm validity:\n%s", stdout.String())
		}
	})

	t.Run("valid handoff with json output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", "-json", validFile}, &stdout, &stderr)
		if code != 0 {
			t.Errorf("handoff validate -json returned exitCode = %d, want 0; stderr:\n%s", code, stderr.String())
		}

		var res struct {
			Valid    bool           `json:"valid"`
			Errors   []string       `json:"errors"`
			Warnings []string       `json:"warnings"`
			Handoff  map[string]any `json:"handoff"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("output is not valid ValidationResult JSON: %v; raw:\n%s", err, stdout.String())
		}
		if !res.Valid {
			t.Errorf("res.Valid = false in json for valid handoff, errors: %v", res.Errors)
		}
	})

	t.Run("invalid handoff returns exit code 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", invalidFile}, &stdout, &stderr)
		if code != 1 {
			t.Errorf("handoff validate with invalid handoff returned exitCode = %d, want 1", code)
		}
	})

	t.Run("nonexistent file returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", filepath.Join(tmpDir, "nonexistent.txt")}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("expected error for nonexistent file, got 0")
		}
	})

	t.Run("inline handoff with slashes in scope validates successfully", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", validHandoff}, &stdout, &stderr)
		if code != 0 {
			t.Errorf("inline handoff validate returned exitCode = %d, want 0; stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Valid") && !strings.Contains(strings.ToLower(stdout.String()), "ok") {
			t.Errorf("inline handoff validate output does not confirm validity:\n%s", stdout.String())
		}
	})
}

func TestCLIMetricsCommand(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("metrics summary in empty workspace", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "summary", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics summary failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "Deployment Frequency") {
			t.Errorf("expected output containing 'Deployment Frequency', got:\n%s", out)
		}
		for _, expected := range []string{
			"Semantic Sensor (Jev):",
			"Total Evaluations",
			"Approval Rate",
			"Average Confidence",
			"By Mode:",
		} {
			if !strings.Contains(out, expected) {
				t.Errorf("metrics summary does not contain %q; output:\n%s", expected, out)
			}
		}
	})

	t.Run("metrics summary with -json flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "summary", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics summary -json failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		var dora map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &dora); err != nil {
			t.Fatalf("output is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if _, ok := dora["deployment_frequency"]; !ok {
			t.Errorf("deployment_frequency field missing from JSON: %v", dora)
		}
		if _, ok := dora["semantic"]; !ok {
			t.Errorf("semantic field missing from metrics summary JSON: %v", dora)
		}
	})

	t.Run("metrics list", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "list", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics list failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Recorded deliveries") {
			t.Errorf("expected output containing 'Recorded deliveries', got:\n%s", stdout.String())
		}
	})

	t.Run("metrics list with -json flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "list", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics list -json failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		var data map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &data); err != nil {
			t.Fatalf("output is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if _, ok := data["version"]; !ok {
			t.Errorf("version field missing from JSON: %v", data)
		}
	})
}

func TestCLIDashboard(t *testing.T) {
	tmpDir := t.TempDir()

	// Set up minimal environment with INDEX.md
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatalf("failed to create docs-ai/deliveries: %v", err)
	}
	indexContent := "| ID | Task | Title | Type | Date | Status |\n|---|---|---|---|---|---|\n| DEL-001 | TASK-001 | Dashboard Test | feat | 2026-10-28 | merged |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatalf("failed to create INDEX.md: %v", err)
	}

	t.Run("dashboard default stdout output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"dashboard", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("dashboard failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "<!DOCTYPE html>") && !strings.Contains(out, "<html") {
			t.Errorf("expected HTML output, got:\n%s", out)
		}
	})

	t.Run("dashboard with -output flag", func(t *testing.T) {
		outFile := filepath.Join(tmpDir, "dashboard-report.html")
		var stdout, stderr bytes.Buffer
		code := run([]string{"dashboard", "-dir", tmpDir, "-output", outFile}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("dashboard -output failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		content, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("failed to read generated file %s: %v", outFile, err)
		}
		if !strings.Contains(string(content), "<html") {
			t.Errorf("generated file does not contain html tags: %s", string(content))
		}
	})

	t.Run("dashboard with invalid -output directory", func(t *testing.T) {
		invalidOutput := filepath.Join(tmpDir, "nonexistent", "sub", "dashboard.html")
		var stdout, stderr bytes.Buffer
		code := run([]string{"dashboard", "-dir", tmpDir, "-output", invalidOutput}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("expected error exit code for invalid output path, got 0")
		}
	})
}

func TestCLIPluginCommand(t *testing.T) {
	// Set up complete valid mock bundle in tempDir
	bundleDir := t.TempDir()
	manifestJSON := `{
		"name": "pipeline-ai",
		"description": "Deterministic governance for multi-agent AI pipelines",
		"displayName": "Pipeline AI",
		"version": "0.9.0",
		"suggestedPrompts": ["Triage", "Delivery"],
		"repository": "https://github.com/rodrigodosanjosoliveira/pipeline-ai"
	}`
	if err := os.WriteFile(filepath.Join(bundleDir, "plugin.json"), []byte(manifestJSON), 0644); err != nil {
		t.Fatalf("failed to create plugin.json: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(bundleDir, "rules"), 0755); err != nil {
		t.Fatalf("failed to create rules directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "rules", "AGENTS.md"), []byte("# Rules\n"), 0644); err != nil {
		t.Fatalf("failed to create rules/AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "mcp_config.json"), []byte(`{"mcpServers":{}}`), 0644); err != nil {
		t.Fatalf("failed to create mcp_config.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "hooks.json"), []byte(`{"hooks":{}}`), 0644); err != nil {
		t.Fatalf("failed to create hooks.json: %v", err)
	}
	skillDir := filepath.Join(bundleDir, "skills", "pm-triage")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatalf("failed to create skill directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: pm-triage\n---\n"), 0644); err != nil {
		t.Fatalf("failed to create SKILL.md: %v", err)
	}

	t.Run("plugin verify on valid bundle", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "verify", "-dir", bundleDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("plugin verify failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(strings.ToLower(stdout.String()), "valid") && !strings.Contains(strings.ToLower(stdout.String()), "ok") {
			t.Errorf("expected output confirming valid bundle, got:\n%s", stdout.String())
		}
	})

	t.Run("plugin verify on bundle with missing files", func(t *testing.T) {
		invalidBundle := t.TempDir()
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "verify", "-dir", invalidBundle}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("plugin verify should fail in an empty directory without bundle files")
		}
	})

	t.Run("plugin install with valid target", func(t *testing.T) {
		targetDir := filepath.Join(t.TempDir(), "installed")
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "install", "-dir", bundleDir, "-target", targetDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("plugin install failed: code=%d, stderr:\n%s", code, stderr.String())
		}
		if _, err := os.Stat(filepath.Join(targetDir, "plugin.json")); err != nil {
			t.Fatalf("plugin.json not found in target directory: %v", err)
		}
	})

	t.Run("plugin install without -target flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "install", "-dir", bundleDir}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("plugin install without -target should return an error, got code=0")
		}
	})

	t.Run("plugin unknown subcommand", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "nonexistent"}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("unknown plugin subcommand should return an error")
		}
	})
}

func TestCLIEval(t *testing.T) {
	t.Run("eval without arguments", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"eval"}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("eval without arguments should fail with non-zero exit code")
		}
		out := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(out), "state") && !strings.Contains(strings.ToLower(out), "usage") && !strings.Contains(strings.ToLower(out), "required") {
			t.Errorf("expected parameter error message, got: %s", out)
		}
	})

	t.Run("eval with empty state or question", func(t *testing.T) {
		tests := []struct {
			name string
			args []string
		}{
			{name: "empty state", args: []string{"eval", "-state", "", "-question", "ok?"}},
			{name: "empty question", args: []string{"eval", "-state", "something", "-question", ""}},
			{name: "both empty", args: []string{"eval", "-state", "", "-question", ""}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code := run(tt.args, &stdout, &stderr)
				if code == 0 {
					t.Errorf("expected non-zero exit code for invalid parameters in %s", tt.name)
				}
			})
		}
	})

	t.Run("eval when sensor is not configured", func(t *testing.T) {
		t.Setenv("PIPELINE_SEMANTIC_ENDPOINT", "")
		t.Setenv("PIPELINE_SEMANTIC_API_KEY", "")
		t.Setenv("JEV_ENDPOINT", "")
		t.Setenv("JEV_API_KEY", "")

		var stdout, stderr bytes.Buffer
		code := run([]string{"eval", "-state", "var a = 1", "-question", "has secrets?"}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("expected non-zero exit code when sensor is not configured")
		}
		out := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(out), "configur") && !strings.Contains(strings.ToLower(out), "endpoint") {
			t.Errorf("expected message indicating sensor is not configured, got: %s", out)
		}
	})

	t.Run("eval with HTTP mock server success and formatted output", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"decision": true,
				"confidence": 0.96,
				"reason": "Code has no hardcoded credentials and is well structured.",
				"latency_ms": 35
			}`))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "test-token",
			"-state", "const a = 123;",
			"-question", "Are there exposed credentials?",
			"-threshold", "0.8",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval failed with exit code %d, stderr: %s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "true") && !strings.Contains(strings.ToLower(out), "yes") && !strings.Contains(strings.ToLower(out), "decision") {
			t.Errorf("formatted output does not indicate decision: %s", out)
		}
		if !strings.Contains(out, "0.96") && !strings.Contains(out, "96%") {
			t.Errorf("formatted output does not contain confidence: %s", out)
		}
		if !strings.Contains(out, "Code has no hardcoded credentials") {
			t.Errorf("formatted output does not contain reason: %s", out)
		}
	})

	t.Run("eval with -json flag", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"decision": false,
				"confidence": 0.88,
				"reason": "Potential vulnerability found.",
				"latency_ms": 50
			}`))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "test-token",
			"-state", "auth_token = '1234'",
			"-question", "Is code secure?",
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -json failed with exit code %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Decision   bool    `json:"decision"`
			Confidence float64 `json:"confidence"`
			Reason     string  `json:"reason"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("output with -json is not valid JSON: %v; output: %s", err, stdout.String())
		}
		if res.Decision != false {
			t.Errorf("res.Decision want false, got %v", res.Decision)
		}
		if res.Confidence != 0.88 {
			t.Errorf("res.Confidence want 0.88, got %v", res.Confidence)
		}
		if res.Reason != "Potential vulnerability found." {
			t.Errorf("res.Reason want 'Potential vulnerability found.', got %q", res.Reason)
		}
	})

	t.Run("eval with -state pointing to file on disk", func(t *testing.T) {
		tmpDir := t.TempDir()
		stateFile := filepath.Join(tmpDir, "state.txt")
		stateContent := "content read from file for semantic sensing test"
		if err := os.WriteFile(stateFile, []byte(stateContent), 0644); err != nil {
			t.Fatal(err)
		}

		var receivedBody bytes.Buffer
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(&receivedBody, r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"decision": true, "confidence": 0.9, "reason": "ok"}`))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "dummy",
			"-state", stateFile,
			"-question", "valid content?",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval with file failed: code %d, stderr: %s", code, stderr.String())
		}
		if !strings.Contains(receivedBody.String(), stateContent) {
			t.Errorf("mock server did not receive file content; payload: %s", receivedBody.String())
		}
	})

	t.Run("eval security SEC-01 token redaction on error", func(t *testing.T) {
		secretToken := "sk-super-secret-token-eval-998877"
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal server failure with " + secretToken))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", secretToken,
			"-state", "test",
			"-question", "test?",
		}
		code := run(args, &stdout, &stderr)
		if code == 0 {
			t.Errorf("expected error exit code for 500 server response")
		}
		combined := stdout.String() + stderr.String()
		if strings.Contains(combined, secretToken) {
			t.Fatalf("SEC-01 violation: secret token reflected in output:\n%s", combined)
		}
	})

	t.Run("eval security SEC-02 state size limit max 512KB", func(t *testing.T) {
		tmpDir := t.TempDir()
		largeFile := filepath.Join(tmpDir, "large_state.txt")
		largeData := make([]byte, 513*1024)
		for i := range largeData {
			largeData[i] = 'A'
		}
		if err := os.WriteFile(largeFile, largeData, 0644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", "http://127.0.0.1:9999",
			"-api-key", "token",
			"-state", largeFile,
			"-question", "too large?",
		}
		code := run(args, &stdout, &stderr)
		if code == 0 {
			t.Errorf("SEC-02: expected error when reading state exceeding 512KB")
		}
		combined := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(combined), "size") && !strings.Contains(strings.ToLower(combined), "limit") && !strings.Contains(strings.ToLower(combined), "large") && !strings.Contains(strings.ToLower(combined), "512") {
			t.Errorf("SEC-02: expected message indicating state size limit exceeded, got: %s", combined)
		}
	})

	t.Run("eval security SEC-03 mandatory timeout via context", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"decision": true, "confidence": 0.9, "reason": "ok"}`))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "token",
			"-state", "test",
			"-question", "timeout?",
			"-timeout", "50ms",
		}
		code := run(args, &stdout, &stderr)
		if code == 0 {
			t.Errorf("SEC-03: expected error exit code on timeout")
		}
		combined := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(combined), "timeout") && !strings.Contains(strings.ToLower(combined), "context") && !strings.Contains(strings.ToLower(combined), "deadline") {
			t.Errorf("SEC-03: expected mention of timeout or cancellation, got: %s", combined)
		}
	})

	t.Run("eval -mode choice with valid and invalid -choices", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"selected": "bugfix",
				"confidence": 0.91,
				"options": {"feature": 0.05, "bugfix": 0.91, "refactor": 0.04},
				"reason": "Fixes nil pointer failure",
				"latency_ms": 22
			}`))
		}))
		defer mockServer.Close()

		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "test-token",
			"-mode", "choice",
			"-choices", "feature,bugfix,refactor",
			"-state", "if ptr == nil { return }",
			"-question", "What is the change type?",
			"-dir", tmpDir,
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -mode choice failed with code %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Selected   string  `json:"selected"`
			Confidence float64 `json:"confidence"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("invalid JSON output for choice: %v; raw: %s", err, stdout.String())
		}
		if res.Selected != "bugfix" {
			t.Errorf("Selected = %q, want \"bugfix\"", res.Selected)
		}

		// Error when -choices has fewer than 2 options
		stdout.Reset()
		stderr.Reset()
		badArgs := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "test-token",
			"-mode", "choice",
			"-choices", "only_one",
			"-state", "if ptr == nil { return }",
			"-question", "What is the change type?",
		}
		if code := run(badArgs, &stdout, &stderr); code == 0 {
			t.Errorf("expected error when -choices has fewer than 2 options")
		}
	})

	t.Run("eval -mode score with -max-score", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"score": 9.0,
				"max_score": 10.0,
				"reason": "Excellent test coverage",
				"latency_ms": 18
			}`))
		}))
		defer mockServer.Close()

		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "test-token",
			"-mode", "score",
			"-max-score", "10",
			"-threshold", "0.8",
			"-state", "func TestX(t *testing.T) {}",
			"-question", "What is the suite score?",
			"-dir", tmpDir,
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -mode score failed with code %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Score    float64 `json:"score"`
			MaxScore float64 `json:"max_score"`
			Reason   string  `json:"reason"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("invalid JSON output for score: %v; raw: %s", err, stdout.String())
		}
		if res.Score != 9.0 || res.MaxScore != 10.0 {
			t.Errorf("Score/MaxScore = %v/%v, want 9.0/10.0", res.Score, res.MaxScore)
		}
	})
}

func TestRunDebt(t *testing.T) {
	tmpDir := t.TempDir()
	srcFile := filepath.Join(tmpDir, "service.go")
	srcContent := `package service

// shortcut: in-memory storage | upgrade: when exceeding 10k records
func Save() {}
`
	if err := os.WriteFile(srcFile, []byte(srcContent), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("default text output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"debt", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run(debt) exitCode = %d, want 0; stderr: %s", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{"service.go", "in-memory storage", "when exceeding 10k records"} {
			if !strings.Contains(out, want) {
				t.Errorf("debt stdout does not contain %q; output:\n%s", want, out)
			}
		}
	})

	t.Run("structured json output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"debt", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run(debt -json) exitCode = %d, want 0; stderr: %s", code, stderr.String())
		}
		var summary struct {
			Total int `json:"total"`
			Items []struct {
				File           string `json:"file"`
				Line           int    `json:"line"`
				Limit          string `json:"limit"`
				UpgradeTrigger string `json:"upgrade_trigger"`
			} `json:"items"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &summary); err != nil {
			t.Fatalf("invalid JSON output in debt -json: %v; raw: %s", err, stdout.String())
		}
		if summary.Total != 1 || len(summary.Items) != 1 {
			t.Fatalf("summary.Total = %d, len(Items) = %d, want 1/1", summary.Total, len(summary.Items))
		}
		if summary.Items[0].File != "service.go" || summary.Items[0].Limit != "in-memory storage" {
			t.Errorf("unexpected Item[0]: %+v", summary.Items[0])
		}
	})
}

func TestRunEvalPresetYAGNI(t *testing.T) {
	var receivedBody bytes.Buffer
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(&receivedBody, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"decision": true,
			"confidence": 0.95,
			"reason": "Lean code without speculative abstractions.",
			"latency_ms": 12
		}`))
	}))
	defer mockServer.Close()

	t.Run("yagni preset without passing -question", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-preset", "yagni",
			"-state", "package p\n\nfunc Add(a, b int) int { return a + b }",
			"-endpoint", mockServer.URL,
			"-api-key", "test-key",
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -preset yagni failed with code %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Decision   bool    `json:"decision"`
			Confidence float64 `json:"confidence"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("invalid JSON: %v; raw: %s", err, stdout.String())
		}
		if !res.Decision {
			t.Errorf("expected Decision=true, got false")
		}
		if !strings.Contains(strings.ToLower(receivedBody.String()), "yagni") {
			t.Errorf("payload sent to sensor does not contain YAGNI question: %s", receivedBody.String())
		}
	})

	t.Run("unknown preset returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-preset", "invalid-preset",
			"-state", "package p",
			"-endpoint", mockServer.URL,
			"-api-key", "test-key",
		}
		if code := run(args, &stdout, &stderr); code == 0 {
			t.Errorf("expected error when passing invalid preset")
		}
	})
}

func TestExtractAgentModeAndIsTTY(t *testing.T) {
	t.Run("-agent flag enables agentMode", func(t *testing.T) {
		mode, filtered := extractAgentMode([]string{"-agent", "version"})
		if !mode {
			t.Errorf("expected agentMode=true with -agent flag")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("--agent flag enables agentMode", func(t *testing.T) {
		mode, filtered := extractAgentMode([]string{"--agent", "doctor"})
		if !mode {
			t.Errorf("expected agentMode=true with --agent flag")
		}
		if len(filtered) != 1 || filtered[0] != "doctor" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("-no-agent flag overrides env", func(t *testing.T) {
		t.Setenv("PIPELINE_AGENT_MODE", "1")
		mode, filtered := extractAgentMode([]string{"doctor", "-no-agent"})
		if mode {
			t.Errorf("expected agentMode=false with -no-agent flag")
		}
		if len(filtered) != 1 || filtered[0] != "doctor" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("--no-agent flag overrides env", func(t *testing.T) {
		t.Setenv("AI_AGENT", "true")
		mode, filtered := extractAgentMode([]string{"module", "list", "--no-agent"})
		if mode {
			t.Errorf("expected agentMode=false with --no-agent flag")
		}
		if len(filtered) != 2 || filtered[0] != "module" || filtered[1] != "list" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("env PIPELINE_AGENT_MODE=1 enables agentMode", func(t *testing.T) {
		t.Setenv("PIPELINE_AGENT_MODE", "1")
		mode, filtered := extractAgentMode([]string{"version"})
		if !mode {
			t.Errorf("expected agentMode=true with PIPELINE_AGENT_MODE=1")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("env AI_AGENT=1 enables agentMode", func(t *testing.T) {
		t.Setenv("AI_AGENT", "1")
		mode, filtered := extractAgentMode([]string{"version"})
		if !mode {
			t.Errorf("expected agentMode=true with AI_AGENT=1")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("env PIPELINE_AGENT_MODE=0 disables agentMode", func(t *testing.T) {
		t.Setenv("PIPELINE_AGENT_MODE", "0")
		mode, filtered := extractAgentMode([]string{"version"})
		if mode {
			t.Errorf("expected agentMode=false with PIPELINE_AGENT_MODE=0")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("unexpected filtered: %v", filtered)
		}
	})

	t.Run("isTTY with buffers and readers", func(t *testing.T) {
		if isTTY(&bytes.Buffer{}) {
			t.Errorf("expected isTTY(&bytes.Buffer{}) == false")
		}
		if isTTY(strings.NewReader("x")) {
			t.Errorf("expected isTTY(strings.NewReader(\"x\")) == false")
		}
		if isTTY(nil) {
			t.Errorf("expected isTTY(nil) == false")
		}
		if isTTY(io.Discard) {
			t.Errorf("expected isTTY(io.Discard) == false")
		}
	})
}

func TestCLIAgentModeAndJSONSubcommands(t *testing.T) {
	t.Run("version -json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"version", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("version -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if res.Name != "pipeline-ai" || res.Version != version {
			t.Errorf("unexpected response: %+v (want name=pipeline-ai and version=%s)", res, version)
		}
	})

	t.Run("-agent version emits JSON automatically", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"-agent", "version"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("-agent version failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if res.Name != "pipeline-ai" || res.Version != version {
			t.Errorf("unexpected response: %+v", res)
		}
	})

	t.Run("delivery status -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfg := `{"version": 1, "project_type": "api", "protected_paths": ["internal/"]}`
		if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
			t.Fatal(err)
		}

		// Without active delivery
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"delivery", "status", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("delivery status -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var st struct {
			Active     bool   `json:"active"`
			Expired    bool   `json:"expired"`
			DeliveryID string `json:"delivery_id"`
			TaskCode   string `json:"task_code"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if st.Active {
			t.Errorf("expected active=false with no open delivery, got: %+v", st)
		}

		// Open delivery DEL-038
		stdout.Reset()
		stderr.Reset()
		openCode := run([]string{"delivery", "open", "DEL-038", "-task", "T-038", "-dir", tmpDir}, &stdout, &stderr)
		if openCode != 0 {
			t.Fatalf("failed to open delivery: %s", stderr.String())
		}

		// With active delivery
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"delivery", "status", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("delivery status -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var stActive struct {
			Active     bool   `json:"active"`
			Expired    bool   `json:"expired"`
			DeliveryID string `json:"delivery_id"`
			TaskCode   string `json:"task_code"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &stActive); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if !stActive.Active || stActive.DeliveryID != "DEL-038" || stActive.TaskCode != "T-038" {
			t.Errorf("unexpected active delivery data: %+v", stActive)
		}
	})

	t.Run("module list -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfg := `{
			"version": 1,
			"project_type": "desktop",
			"protected_paths": ["internal/"],
			"enabled_modules": ["release-ops"]
		}`
		if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "list", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module list -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Modules []struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			} `json:"modules"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if len(res.Modules) == 0 {
			t.Fatalf("no modules returned in JSON: %+v", res)
		}
		foundReleaseOps := false
		foundDataModel := false
		for _, m := range res.Modules {
			if m.Name == "release-ops" {
				foundReleaseOps = true
				if !m.Enabled {
					t.Errorf("expected release-ops enabled=true")
				}
			}
			if m.Name == "data-model" {
				foundDataModel = true
				if m.Enabled {
					t.Errorf("expected data-model enabled=false")
				}
			}
		}
		if !foundReleaseOps || !foundDataModel {
			t.Errorf("expected modules not found in JSON response: %+v", res.Modules)
		}
	})

	t.Run("plugin verify and install -json", func(t *testing.T) {
		// plugin verify
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"plugin", "verify", "-dir", "plugin", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("plugin verify -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var verifyRes struct {
			OK      bool   `json:"ok"`
			Dir     string `json:"dir"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &verifyRes); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if !verifyRes.OK {
			t.Errorf("expected plugin verify ok=true, got: %+v", verifyRes)
		}

		// plugin install
		targetDir := filepath.Join(t.TempDir(), "installed-plugin")
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"plugin", "install", "-src", "plugin", "-target", targetDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("plugin install -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var installRes struct {
			OK      bool   `json:"ok"`
			Dir     string `json:"dir"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &installRes); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if !installRes.OK {
			t.Errorf("expected plugin install ok=true, got: %+v", installRes)
		}
	})

	t.Run("sync -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		var initOut, initErr bytes.Buffer
		initArgs := []string{
			"init",
			"-name", "app-sync-json",
			"-type", "desktop",
			"-db", "postgres",
			"-dir", tmpDir,
			"-no-git",
		}
		if code := run(initArgs, &initOut, &initErr); code != 0 {
			t.Fatalf("failed to prepare project for sync: %s", initErr.String())
		}

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sync", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("sync -json failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var syncRes struct {
			OK      bool   `json:"ok"`
			Dir     string `json:"dir"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &syncRes); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if !syncRes.OK {
			t.Errorf("expected sync ok=true, got: %+v", syncRes)
		}
	})

	t.Run("PIPELINE_AGENT_MODE=1 emits JSON automatically and -no-agent restores text", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfg := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"]}`
		if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
			t.Fatal(err)
		}

		t.Setenv("PIPELINE_AGENT_MODE", "1")

		// 1. Without passing -json, should emit JSON because agentMode == true
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "list", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module list failed with agent mode active: exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Modules []struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			} `json:"modules"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("output with PIPELINE_AGENT_MODE=1 should be valid JSON, failed: %v; raw:\n%s", err, stdout.String())
		}

		// 2. With -no-agent, force human text mode
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"module", "list", "-dir", tmpDir, "-no-agent"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module list with -no-agent failed: exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		outText := stdout.String()
		if !strings.Contains(outText, "Optional pipeline-ai modules:") {
			t.Errorf("output with -no-agent should be human-readable text, got:\n%s", outText)
		}
		if strings.HasPrefix(strings.TrimSpace(outText), "{") {
			t.Errorf("output with -no-agent should not start with JSON: %s", outText)
		}
	})
}

func TestCLIInitNonInteractiveHardening(t *testing.T) {
	t.Run("init without -name and non-TTY stdin fails immediately with usage hint", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		stdin := strings.NewReader("")

		exitCode := runWithStdin([]string{"init", "-dir", tmpDir, "-no-git"}, stdin, &stdout, &stderr)
		if exitCode != 1 {
			t.Fatalf("expected exitCode = 1 for init without -name on non-TTY stdin, got %d", exitCode)
		}
		errOut := stderr.String()
		if !strings.Contains(strings.ToLower(errOut), "-name") && !strings.Contains(strings.ToLower(errOut), "name") {
			t.Errorf("stderr should contain hint about -name flag; output:\n%s", errOut)
		}
	})

	t.Run("init without -name with -json flag fails emitting JSON with ok false and hint", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		stdin := strings.NewReader("")

		exitCode := runWithStdin([]string{"init", "-dir", tmpDir, "-no-git", "-json"}, stdin, &stdout, &stderr)
		if exitCode != 1 {
			t.Fatalf("expected exitCode = 1, got %d. Stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
			Hint  string `json:"hint"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout is not valid JSON: %v; raw:\n%s", err, stdout.String())
		}
		if res.OK {
			t.Errorf("expected ok=false in JSON, got: %+v", res)
		}
		if res.Error == "" {
			t.Errorf("expected non-empty error field in JSON: %+v", res)
		}
		if !strings.Contains(strings.ToLower(res.Hint), "-name") {
			t.Errorf("expected hint mentioning -name, got: %q", res.Hint)
		}
	})

	t.Run("init with -name and -non-interactive applies desktop and postgres defaults without blocking", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		stdin := strings.NewReader("")

		args := []string{
			"init",
			"-name", "app-auto",
			"-dir", tmpDir,
			"-no-git",
			"-non-interactive",
		}
		exitCode := runWithStdin(args, stdin, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("init -non-interactive failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		// Verify defaults were applied
		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf(".pipeline-ai.json file not found: %v", err)
		}
		var cfg struct {
			ProjectType string `json:"project_type"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatalf("failed to decode .pipeline-ai.json: %v", err)
		}
		if cfg.ProjectType != "desktop" {
			t.Errorf("expected default project_type=desktop, got: %s", cfg.ProjectType)
		}

		agentsPath := filepath.Join(tmpDir, "AGENTS.md")
		agentsData, err := os.ReadFile(agentsPath)
		if err != nil {
			t.Fatalf("AGENTS.md file not found: %v", err)
		}
		if !strings.Contains(string(agentsData), "PostgreSQL") {
			t.Errorf("expected default database PostgreSQL in AGENTS.md, got:\n%s", string(agentsData))
		}
	})

	t.Run("init under active agentMode applies defaults automatically without explicit flag", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		stdin := strings.NewReader("")

		t.Setenv("PIPELINE_AGENT_MODE", "1")
		args := []string{
			"init",
			"-name", "app-agent-auto",
			"-dir", tmpDir,
			"-no-git",
		}
		exitCode := runWithStdin(args, stdin, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("init under agentMode failed with exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf(".pipeline-ai.json file not found: %v", err)
		}
		if !strings.Contains(string(data), "desktop") {
			t.Errorf("expected default desktop in .pipeline-ai.json")
		}
	})
}

func TestCLIEvalGeminiProvider(t *testing.T) {
	apiKey := "gem-cli-secret-999"

	t.Run("eval with gemini provider, api key via GEMINI_API_KEY, and thinkingLevel low", func(t *testing.T) {
		t.Setenv("GEMINI_API_KEY", apiKey)

		var capturedReq *http.Request
		var capturedBody []byte

		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			bodyBytes, _ := io.ReadAll(r.Body)
			capturedBody = bodyBytes
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.94,\"reason\":\"CLI gemini ok\"}"}]}}]}`))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-provider", "gemini",
			"-endpoint", mockServer.URL,
			"-state", "func a(){}",
			"-question", "ok?",
			"-json",
		}

		exitCode := run(args, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(eval -provider gemini) failed: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
		}

		if capturedReq.Header.Get("x-goog-api-key") != apiKey {
			t.Errorf("Header x-goog-api-key = %q, want %q", capturedReq.Header.Get("x-goog-api-key"), apiKey)
		}
		if auth := capturedReq.Header.Get("Authorization"); auth != "" {
			t.Errorf("Authorization header must not be sent for gemini provider, got %q", auth)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("Body sent to mock is not JSON: %v, raw: %s", err, string(capturedBody))
		}
		genCfg, ok := payload["generationConfig"].(map[string]any)
		if !ok {
			t.Fatalf("generationConfig missing in payload: %s", string(capturedBody))
		}
		thinkingCfg, ok := genCfg["thinkingConfig"].(map[string]any)
		if !ok || thinkingCfg["thinkingLevel"] != "low" {
			t.Errorf("thinkingConfig.thinkingLevel want 'low', got: %v", thinkingCfg)
		}

		var res struct {
			Decision   bool    `json:"decision"`
			Confidence float64 `json:"confidence"`
			Reason     string  `json:"reason"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout is not valid JSON: %v, out: %s", err, stdout.String())
		}
		if !res.Decision {
			t.Errorf("expected decision=true, got false")
		}
	})

	t.Run("eval security: gemini provider error does not expose GEMINI_API_KEY", func(t *testing.T) {
		t.Setenv("GEMINI_API_KEY", apiKey)

		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("gemini upstream failure containing " + apiKey))
		}))
		defer mockServer.Close()

		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-provider", "gemini",
			"-endpoint", mockServer.URL,
			"-state", "func a(){}",
			"-question", "ok?",
			"-json",
		}

		exitCode := run(args, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("expected non-zero exitCode for 500 server response")
		}

		combined := stdout.String() + stderr.String()
		if strings.Contains(combined, apiKey) {
			t.Fatalf("SEC-03 violation: GEMINI_API_KEY reflected in CLI error output:\n%s", combined)
		}
	})
}

func TestCLISchemaIntrospection(t *testing.T) {
	extractNames := func(t *testing.T, raw json.RawMessage) []string {
		t.Helper()
		if len(raw) == 0 || string(raw) == "null" {
			return nil
		}
		var strList []string
		if err := json.Unmarshal(raw, &strList); err == nil {
			return strList
		}
		var objList []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &objList); err == nil {
			names := make([]string, 0, len(objList))
			for _, item := range objList {
				names = append(names, item.Name)
			}
			return names
		}
		var objMap map[string]json.RawMessage
		if err := json.Unmarshal(raw, &objMap); err == nil {
			names := make([]string, 0, len(objMap))
			for k := range objMap {
				names = append(names, k)
			}
			return names
		}
		t.Fatalf("unexpected JSON format for item list: %s", string(raw))
		return nil
	}

	assertContainsAll := func(t *testing.T, label string, got []string, want []string) {
		t.Helper()
		seen := make(map[string]bool, len(got))
		for _, g := range got {
			seen[g] = true
			seen[strings.TrimLeft(g, "-")] = true
		}
		for _, w := range want {
			if !seen[w] && !seen[strings.TrimLeft(w, "-")] {
				t.Errorf("%s does not contain %q; got: %v", label, w, got)
			}
		}
	}

	t.Run("extractSchemaFlag", func(t *testing.T) {
		tests := []struct {
			name         string
			args         []string
			wantMode     bool
			wantFiltered []string
		}{
			{
				name:         "without schema flag",
				args:         []string{"eval", "-json"},
				wantMode:     false,
				wantFiltered: []string{"eval", "-json"},
			},
			{
				name:         "only -schema",
				args:         []string{"-schema"},
				wantMode:     true,
				wantFiltered: nil,
			},
			{
				name:         "command with --schema",
				args:         []string{"eval", "--schema", "-json"},
				wantMode:     true,
				wantFiltered: []string{"eval", "-json"},
			},
			{
				name:         "multiple schema flags",
				args:         []string{"-schema", "init", "--schema"},
				wantMode:     true,
				wantFiltered: []string{"init"},
			},
			{
				name:         "empty args",
				args:         nil,
				wantMode:     false,
				wantFiltered: nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				gotMode, gotFiltered := extractSchemaFlag(tt.args)
				if gotMode != tt.wantMode {
					t.Errorf("extractSchemaFlag(%v) mode = %v, want %v", tt.args, gotMode, tt.wantMode)
				}
				if len(gotFiltered) != len(tt.wantFiltered) {
					t.Fatalf("extractSchemaFlag(%v) filtered = %v, want %v", tt.args, gotFiltered, tt.wantFiltered)
				}
				for i := range tt.wantFiltered {
					if gotFiltered[i] != tt.wantFiltered[i] {
						t.Errorf("filtered[%d] = %q, want %q", i, gotFiltered[i], tt.wantFiltered[i])
					}
				}
			})
		}
	})

	expectedCommands := []string{
		"init", "doctor", "validate", "handoff", "run", "sync",
		"delivery", "module", "sensor", "metrics", "dashboard",
		"mcp", "plugin", "eval", "debt", "version", "schema",
	}

	rootInvocations := []struct {
		name string
		args []string
	}{
		{name: "pipeline-ai schema", args: []string{"schema"}},
		{name: "pipeline-ai --schema", args: []string{"--schema"}},
		{name: "pipeline-ai -schema", args: []string{"-schema"}},
	}

	for _, inv := range rootInvocations {
		t.Run(inv.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run(inv.args, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(%v) exitCode = %d, want 0; stderr:\n%s", inv.args, exitCode, stderr.String())
			}

			var root struct {
				Name        string          `json:"name"`
				Version     string          `json:"version"`
				GlobalFlags json.RawMessage `json:"global_flags"`
				EnvVars     json.RawMessage `json:"env_vars"`
				Commands    json.RawMessage `json:"commands"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &root); err != nil {
				t.Fatalf("stdout is not valid JSON: %v\noutput:\n%s", err, stdout.String())
			}

			if root.Name != "pipeline-ai" {
				t.Errorf("name = %q, want %q", root.Name, "pipeline-ai")
			}
			if root.Version != version {
				t.Errorf("version = %q, want %q", root.Version, version)
			}

			globalFlags := extractNames(t, root.GlobalFlags)
			if len(globalFlags) < 3 {
				t.Errorf("global_flags len = %d, want >= 3 (%v)", len(globalFlags), globalFlags)
			}
			assertContainsAll(t, "global_flags", globalFlags, []string{"-agent", "-no-agent", "-schema"})

			envVars := extractNames(t, root.EnvVars)
			if len(envVars) < 3 {
				t.Errorf("env_vars len = %d, want >= 3 (%v)", len(envVars), envVars)
			}
			assertContainsAll(t, "env_vars", envVars, []string{"PIPELINE_AGENT_MODE", "AI_AGENT", "GEMINI_API_KEY"})

			cmds := extractNames(t, root.Commands)
			if len(cmds) < len(expectedCommands) {
				t.Errorf("commands len = %d, want >= %d", len(cmds), len(expectedCommands))
			}
			assertContainsAll(t, "commands", cmds, expectedCommands)
		})
	}

	t.Run("eval --schema and schema eval", func(t *testing.T) {
		for _, args := range [][]string{{"eval", "--schema"}, {"schema", "eval"}} {
			var stdout, stderr bytes.Buffer
			exitCode := run(args, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(%v) exitCode = %d, want 0; stderr:\n%s", args, exitCode, stderr.String())
			}

			var cmd struct {
				Name         string          `json:"name"`
				SupportsJSON bool            `json:"supports_json"`
				Flags        json.RawMessage `json:"flags"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
				t.Fatalf("run(%v) stdout is not valid JSON: %v\n%s", args, err, stdout.String())
			}
			if cmd.Name != "eval" {
				t.Errorf("run(%v) name = %q, want %q", args, cmd.Name, "eval")
			}
			if !cmd.SupportsJSON {
				t.Errorf("run(%v) supports_json = false, want true", args)
			}
			flags := extractNames(t, cmd.Flags)
			assertContainsAll(t, "eval.flags", flags, []string{
				"state", "question", "preset", "mode", "provider", "model", "thinking-level", "json",
			})
		}
	})

	t.Run("init --schema has no side effects", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		args := []string{"init", "--schema", "-dir", tmpDir}
		exitCode := runWithStdin(args, strings.NewReader(""), &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("runWithStdin(%v) exitCode = %d, want 0; stderr:\n%s", args, exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "init" {
			t.Errorf("name = %q, want %q", cmd.Name, "init")
		}

		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
			t.Fatalf("init --schema must not create %s", cfgPath)
		}
	})

	t.Run("sensor --schema", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sensor", "--schema"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(sensor --schema) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name  string          `json:"name"`
			Flags json.RawMessage `json:"flags"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "sensor" {
			t.Errorf("name = %q, want %q", cmd.Name, "sensor")
		}
		flags := extractNames(t, cmd.Flags)
		assertContainsAll(t, "sensor.flags", flags, []string{"max-output-bytes", "verbose-output"})
	})

	t.Run("pipeline-ai schema nonexistent-command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "nonexistent-command"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}

		combined := strings.TrimSpace(stdout.String())
		if combined == "" {
			combined = strings.TrimSpace(stderr.String())
		}

		var errResp struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
			Hint  string `json:"hint"`
		}
		if err := json.Unmarshal([]byte(combined), &errResp); err != nil {
			t.Fatalf("error output is not valid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("expected ok=false, got ok=true")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("expected non-empty error")
		}
		if !strings.Contains(errResp.Hint, "pipeline-ai schema") {
			t.Errorf("hint = %q, expected to contain %q", errResp.Hint, "pipeline-ai schema")
		}
	})
}

func TestCLIHelpfulErrorsAndGuidedRecovery(t *testing.T) {
	t.Run("suggestCommand", func(t *testing.T) {
		tests := []struct {
			name  string
			input string
			want  string
		}{
			{name: "sensro suggests sensor", input: "sensro", want: "sensor"},
			{name: "sensr suggests sensor", input: "sensr", want: "sensor"},
			{name: "valdiate suggests validate", input: "valdiate", want: "validate"},
			{name: "validte suggests validate", input: "validte", want: "validate"},
			{name: "distant command returns empty", input: "zzzzunknown", want: ""},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := suggestCommand(tt.input); got != tt.want {
					t.Errorf("suggestCommand(%q) = %q, want %q", tt.input, got, tt.want)
				}
			})
		}
	})

	t.Run("unknown command in text mode suggests close command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sensr"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr.String(), "sensor") {
			t.Errorf("stderr = %q, expected to contain suggestion %q", stderr.String(), "sensor")
		}
	})

	t.Run("unknown command in -agent mode emits structured JSON", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"-agent", "sensr"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, want false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("empty error")
		}
		if strings.TrimSpace(errResp.Cause) == "" {
			t.Errorf("empty cause")
		}
		if !strings.Contains(errResp.Hint, "sensor") {
			t.Errorf("hint = %q, expected to mention %q", errResp.Hint, "sensor")
		}
		if strings.TrimSpace(errResp.FixCommand) == "" {
			t.Errorf("empty fix_command")
		}
	})

	t.Run("init without -name in non-interactive mode with -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		exitCode := runWithStdin([]string{"init", "-non-interactive", "-json", "-dir", tmpDir}, strings.NewReader(""), &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, want false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("empty error")
		}
		if strings.TrimSpace(errResp.Cause) == "" {
			t.Errorf("empty cause")
		}
		if strings.TrimSpace(errResp.Hint) == "" {
			t.Errorf("empty hint")
		}
		if !strings.Contains(errResp.FixCommand, "pipeline-ai init -name") {
			t.Errorf("fix_command = %q, expected to contain %q", errResp.FixCommand, "pipeline-ai init -name")
		}
	})

	t.Run("validate without report in directory with no active delivery", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"validate", "-json"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, want false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("empty error")
		}
		if strings.TrimSpace(errResp.Cause) == "" {
			t.Errorf("empty cause")
		}
		if strings.TrimSpace(errResp.Hint) == "" {
			t.Errorf("empty hint")
		}
		if !strings.Contains(errResp.FixCommand, "pipeline-ai delivery open") {
			t.Errorf("fix_command = %q, expected to contain %q", errResp.FixCommand, "pipeline-ai delivery open")
		}
	})

	t.Run("eval without credentials with -json", func(t *testing.T) {
		t.Setenv("GEMINI_API_KEY", "")
		t.Setenv("JEV_ENDPOINT", "")
		t.Setenv("JEV_API_KEY", "")

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"eval", "-state", "const x = 1", "-question", "is valid?", "-json"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, want 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, want false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("empty error")
		}
		if !strings.Contains(errResp.Hint, "GEMINI_API_KEY") && !strings.Contains(errResp.Hint, "JEV_ENDPOINT") {
			t.Errorf("hint = %q, expected guidance on GEMINI_API_KEY or JEV_ENDPOINT", errResp.Hint)
		}
		if !strings.Contains(errResp.FixCommand, "GEMINI_API_KEY") && !strings.Contains(errResp.FixCommand, "JEV_ENDPOINT") {
			t.Errorf("fix_command = %q, expected guidance on GEMINI_API_KEY or JEV_ENDPOINT", errResp.FixCommand)
		}
	})
}

func TestCLIRunSemanticGateFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"schema", "run"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(schema run) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
	}

	var cmd struct {
		Name  string `json:"name"`
		Flags []struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			Default any    `json:"default"`
		} `json:"flags"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
		t.Fatalf("stdout of schema run is not valid JSON: %v\n%s", err, stdout.String())
	}

	var found bool
	for _, f := range cmd.Flags {
		if f.Name == "semantic-gate" {
			found = true
			if f.Type != "bool" {
				t.Errorf("flag semantic-gate type = %q, want %q", f.Type, "bool")
			}
			if f.Default != false {
				t.Errorf("flag semantic-gate default = %v (%T), want false", f.Default, f.Default)
			}
			break
		}
	}
	if !found {
		t.Errorf("flag 'semantic-gate' not found in schema for 'run' command: %+v", cmd.Flags)
	}
}

func TestCLIVulnFlagSchema(t *testing.T) {
	for _, cmdName := range []string{"sensor", "run"} {
		t.Run("schema "+cmdName+" exposes vuln flag", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run([]string{"schema", cmdName}, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(schema %s) exitCode = %d, want 0; stderr:\n%s", cmdName, exitCode, stderr.String())
			}

			var cmd struct {
				Name  string `json:"name"`
				Flags []struct {
					Name    string `json:"name"`
					Type    string `json:"type"`
					Default any    `json:"default"`
				} `json:"flags"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
				t.Fatalf("stdout of schema %s is not valid JSON: %v\n%s", cmdName, err, stdout.String())
			}

			var found bool
			for _, f := range cmd.Flags {
				if f.Name == "vuln" {
					found = true
					if f.Type != "bool" {
						t.Errorf("flag vuln in %s: type = %q, want %q", cmdName, f.Type, "bool")
					}
					if f.Default != false && f.Default != "false" {
						t.Errorf("flag vuln in %s: default = %v (%T), want false", cmdName, f.Default, f.Default)
					}
					break
				}
			}
			if !found {
				t.Errorf("flag 'vuln' not found in schema for %q command: %+v", cmdName, cmd.Flags)
			}
		})
	}
}

func TestCLIDryRunPreviewJSON(t *testing.T) {
	type planJSON struct {
		OK      bool `json:"ok"`
		DryRun  bool `json:"dry_run"`
		Total   int  `json:"total"`
		Entries []struct {
			Path   string `json:"path"`
			Action string `json:"action"`
		} `json:"entries"`
	}

	t.Run("init -dry-run -json does not create files", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"init", "-name", "app-dry", "-dir", tmpDir, "-no-git", "-dry-run", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(init -dry-run -json) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var res planJSON
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout of init -dry-run -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if !res.OK {
			t.Errorf("res.OK = false, want true")
		}
		if !res.DryRun {
			t.Errorf("res.DryRun = false, want true")
		}
		if res.Total <= 0 || len(res.Entries) == 0 {
			t.Errorf("expected total > 0 and non-empty entries; got total=%d, len(entries)=%d", res.Total, len(res.Entries))
		}

		dirEntries, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatalf("os.ReadDir(%s) failed: %v", tmpDir, err)
		}
		if len(dirEntries) != 0 {
			t.Errorf("init -dry-run created %d items in %s, want 0", len(dirEntries), tmpDir)
		}
	})

	t.Run("sync -dry-run -json does not create files", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sync", "-dir", tmpDir, "-dry-run", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(sync -dry-run -json) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var res planJSON
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout of sync -dry-run -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if !res.OK {
			t.Errorf("res.OK = false, want true")
		}
		if !res.DryRun {
			t.Errorf("res.DryRun = false, want true")
		}
		if res.Total <= 0 || len(res.Entries) == 0 {
			t.Errorf("expected total > 0 and non-empty entries; got total=%d, len(entries)=%d", res.Total, len(res.Entries))
		}

		dirEntries, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatalf("os.ReadDir(%s) failed: %v", tmpDir, err)
		}
		if len(dirEntries) != 0 {
			t.Errorf("sync -dry-run created %d items in %s, want 0", len(dirEntries), tmpDir)
		}
	})

	t.Run("plugin install -dry-run -json does not create target directory", func(t *testing.T) {
		targetDir := filepath.Join(t.TempDir(), "plugin-target")
		srcDir := filepath.Join("..", "..", "plugin")
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"plugin", "install", "-src", srcDir, "-target", targetDir, "-dry-run", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(plugin install -dry-run -json) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var res planJSON
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout of plugin install -dry-run -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if !res.OK {
			t.Errorf("res.OK = false, want true")
		}
		if !res.DryRun {
			t.Errorf("res.DryRun = false, want true")
		}
		if res.Total <= 0 || len(res.Entries) == 0 {
			t.Errorf("expected total > 0 and non-empty entries; got total=%d, len(entries)=%d", res.Total, len(res.Entries))
		}

		if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
			t.Errorf("plugin install -dry-run created targetDir %s on disk (err = %v), expected not to exist", targetDir, err)
		}
	})

	for _, cmdName := range []string{"init", "sync", "plugin"} {
		t.Run("schema "+cmdName+" exposes dry-run flag", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run([]string{"schema", cmdName}, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(schema %s) exitCode = %d, want 0; stderr:\n%s", cmdName, exitCode, stderr.String())
			}

			var cmd struct {
				Name  string `json:"name"`
				Flags []struct {
					Name    string `json:"name"`
					Type    string `json:"type"`
					Default any    `json:"default"`
				} `json:"flags"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
				t.Fatalf("stdout of schema %s is not valid JSON: %v\n%s", cmdName, err, stdout.String())
			}

			var found bool
			for _, f := range cmd.Flags {
				if f.Name == "dry-run" {
					found = true
					if f.Type != "bool" {
						t.Errorf("flag dry-run in %s: type = %q, want %q", cmdName, f.Type, "bool")
					}
					if f.Default != false && f.Default != "false" {
						t.Errorf("flag dry-run in %s: default = %v (%T), want false", cmdName, f.Default, f.Default)
					}
					break
				}
			}
			if !found {
				t.Errorf("flag 'dry-run' not found in schema for %q command: %+v", cmdName, cmd.Flags)
			}
		})
	}
}

func TestCLITriageClassify(t *testing.T) {
	t.Run("triage classify with text, paths, and json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"triage", "classify",
			"-text", "fix auth bug in internal/auth/jwt.go",
			"-paths", "internal/auth/jwt.go",
			"-json",
		}
		exitCode := run(args, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(%v) exitCode = %d, want 0; stderr:\n%s", args, exitCode, stderr.String())
		}

		var res struct {
			Type            string `json:"type"`
			RequireSecurity bool   `json:"require_security"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout of triage classify -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if res.Type != "fix" {
			t.Errorf("res.Type = %q, want %q", res.Type, "fix")
		}
		if !res.RequireSecurity {
			t.Errorf("res.RequireSecurity = false, want true")
		}
	})

	t.Run("triage classify without arguments fails with helpful error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"triage", "classify"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("run(triage classify) exitCode = %d, want 1; stdout:\n%s", exitCode, stdout.String())
		}
		if strings.TrimSpace(stderr.String()) == "" {
			t.Errorf("empty stderr when calling triage classify without flags, expected helpful error message")
		}
	})

	t.Run("schema triage returns triage command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "triage"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema triage) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout of schema triage is not valid JSON: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "triage" {
			t.Errorf("schema triage: name = %q, want %q", cmd.Name, "triage")
		}
	})
}

func TestCLIPRSchemaAndUsage(t *testing.T) {
	t.Run("schema pr returns pr command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "pr"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema pr) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout of schema pr is not valid JSON: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "pr" {
			t.Errorf("schema pr: name = %q, want %q", cmd.Name, "pr")
		}
	})

	t.Run("pr without subcommand fails with helpful message", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"pr"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("run(pr) exitCode = %d, want 1; stdout:\n%s", exitCode, stdout.String())
		}
		if strings.TrimSpace(stderr.String()) == "" {
			t.Errorf("empty stderr when calling pr without subcommand, expected helpful message")
		}
	})
}

func TestCLIDeliveryWorktreeSchema(t *testing.T) {
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"schema", "delivery"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(schema delivery) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
	}

	out := stdout.String()
	if !strings.Contains(out, `"worktree"`) {
		t.Errorf("schema delivery does not list the worktree flag:\n%s", out)
	}
	if !strings.Contains(out, `"remove-worktree"`) {
		t.Errorf("schema delivery does not list the remove-worktree flag:\n%s", out)
	}
}

func TestCLIQueue(t *testing.T) {
	t.Run("flow add -> next -claim -json -> done -json -> list -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer

		// 1. queue add
		exitCode := run([]string{"queue", "add", "-dir", tmpDir, "-id", "DEL-056-T1", "-title", "Implement queue", "-kind", "implement"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue add) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		// 2. queue next -claim -json
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"queue", "next", "-dir", tmpDir, "-claim", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue next -claim -json) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}
		var nextTask struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &nextTask); err != nil {
			t.Fatalf("stdout of queue next -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if nextTask.ID != "DEL-056-T1" || nextTask.Status != "in_progress" {
			t.Errorf("nextTask = %+v, want id=DEL-056-T1 status=in_progress", nextTask)
		}

		// 3. queue done -json
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"queue", "done", "-dir", tmpDir, "-id", "DEL-056-T1", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue done -json) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}
		var doneTask struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doneTask); err != nil {
			t.Fatalf("stdout of queue done -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if doneTask.ID != "DEL-056-T1" || doneTask.Status != "done" {
			t.Errorf("doneTask = %+v, want id=DEL-056-T1 status=done", doneTask)
		}

		// 4. queue list -json
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"queue", "list", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue list -json) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}
		var listOut struct {
			Tasks []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"tasks"`
			Stats struct {
				Total int `json:"total"`
				Done  int `json:"done"`
			} `json:"stats"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &listOut); err != nil {
			t.Fatalf("stdout of queue list -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if listOut.Stats.Total != 1 || listOut.Stats.Done != 1 || len(listOut.Tasks) != 1 {
			t.Errorf("unexpected listOut: %+v", listOut)
		}
	})

	t.Run("schema queue returns queue command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "queue"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema queue) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout of schema queue is not valid JSON: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "queue" {
			t.Errorf("schema queue: name = %q, want %q", cmd.Name, "queue")
		}
	})
}

func TestCLIEvalPresetsBatch(t *testing.T) {
	t.Run("eval -presets yagni,minimalism with kronk provider", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/decide" {
				t.Errorf("expected path /v1/decide, got %q", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"model":"chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0","answers":{"yagni":{"type":"noul","noul":0.92},"minimalism":{"type":"noul","noul":0.85}}}`))
		}))
		defer srv.Close()

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{
			"eval",
			"-provider", "kronk",
			"-endpoint", srv.URL,
			"-presets", "yagni,minimalism",
			"-state", "simple map cache",
			"-json",
		}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(eval -presets) exitCode = %d, want 0; stdout:\n%s\nstderr:\n%s", exitCode, stdout.String(), stderr.String())
		}

		var out struct {
			Approved bool                       `json:"approved"`
			Results  map[string]json.RawMessage `json:"results"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("stdout of eval -presets -json is not valid JSON: %v\n%s", err, stdout.String())
		}
		if !out.Approved {
			t.Errorf("approved = false, want true; stdout:\n%s", stdout.String())
		}
		if _, ok := out.Results["yagni"]; !ok {
			t.Errorf("results does not contain 'yagni': %s", stdout.String())
		}
		if _, ok := out.Results["minimalism"]; !ok {
			t.Errorf("results does not contain 'minimalism': %s", stdout.String())
		}
	})

	t.Run("schema eval lists presets flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "eval"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema eval) exitCode = %d, want 0; stderr:\n%s", exitCode, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"presets"`) {
			t.Errorf("schema eval does not list \"presets\" flag:\n%s", stdout.String())
		}
	})
}

func TestCLIEvalKronkAPIKeyRedaction(t *testing.T) {
	const (
		envKronkSecret = "kronk-super-secret-env-token"
		overrideKey    = "other-override-key"
	)

	tests := []struct {
		name      string
		extraArgs []string
	}{
		{
			name: "SEC-03 eval single json with overridden -api-key redacts KRONK_API_KEY",
			extraArgs: []string{
				"-provider", "kronk",
				"-api-key", overrideKey,
				"-state", "func ok() {}",
				"-question", "is valid?",
				"-json",
			},
		},
		{
			name: "SEC-03 eval single text with overridden -api-key redacts KRONK_API_KEY",
			extraArgs: []string{
				"-provider", "kronk",
				"-api-key", overrideKey,
				"-state", "func ok() {}",
				"-question", "is valid?",
			},
		},
		{
			name: "SEC-03 eval batch presets with overridden -api-key redacts KRONK_API_KEY",
			extraArgs: []string{
				"-provider", "kronk",
				"-api-key", overrideKey,
				"-presets", "yagni,minimalism",
				"-state", "func ok() {}",
				"-json",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("KRONK_API_KEY", envKronkSecret)

			closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			closedURL := closedSrv.URL
			closedSrv.Close()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, closedURL+"/upstream-error/"+envKronkSecret, http.StatusFound)
			}))
			defer srv.Close()

			args := append([]string{"eval", "-dir", t.TempDir(), "-endpoint", srv.URL}, tt.extraArgs...)
			var stdout, stderr bytes.Buffer
			exitCode := run(args, &stdout, &stderr)
			if exitCode == 0 {
				t.Fatalf("expected non-zero exitCode for upstream transport error, got 0; stdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
			}

			combined := stdout.String() + stderr.String()
			if strings.Contains(combined, envKronkSecret) {
				t.Errorf("SEC-03 violation: KRONK_API_KEY leaked in CLI output:\n%s", combined)
			}
			if strings.Contains(combined, overrideKey) {
				t.Errorf("SEC-03 violation: -api-key leaked in CLI output:\n%s", combined)
			}
			if !strings.Contains(combined, "[REDACTED]") {
				t.Errorf("expected [REDACTED] marker in sanitized error output, got:\n%s", combined)
			}
		})
	}
}
