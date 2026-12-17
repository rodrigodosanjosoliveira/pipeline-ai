package runner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir failed for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writeFile failed for %s: %v", path, err)
	}
}

func setupBaseWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	// pipeline-ai configuration
	cfgContent := `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update"]
}`
	writeFile(t, filepath.Join(dir, ".pipeline-ai.json"), cfgContent)

	// Go module with valid formatted code and a passing test
	writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "sample.go"), "package sampleapp\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	writeFile(t, filepath.Join(dir, "sample_test.go"), "package sampleapp\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"incorrect sum\")\n\t}\n}\n")

	// Hooks and skills layout required for doctor to pass
	writeFile(t, filepath.Join(dir, ".githooks", "pre-push"), "#!/bin/sh\nexit 0\n")
	writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(dir, ".agents", "hooks.json"), "{}")
	writeFile(t, filepath.Join(dir, ".agents", "skills", "test-writer", "SKILL.md"), "# Test Writer")

	return dir
}

func setupValidDelivery(t *testing.T, dir, deliveryID, taskCode string) {
	t.Helper()
	if err := state.Open(dir, deliveryID, taskCode, 24*time.Hour); err != nil {
		t.Fatalf("state.Open failed: %v", err)
	}

	reportContent := `---
delivery_id: ` + deliveryID + `
task_code: ` + taskCode + `
title: Test Delivery
status: ready
require_security: false
require_migration: false
require_performance: false
---

# Context

Test delivery context.

# Scope

Test delivery scope.

# Implementation

Test delivery implementation.

# Tests

=== RUN   TestAdd
--- PASS: TestAdd (0.00s)
PASS
ok  	sampleapp	0.002s

# Code Review

Approved with no blockers.

# Final Checklist

- [x] Tests passing
- [x] gofmt formatting
- [x] go vet analysis
`
	writeFile(t, filepath.Join(dir, "docs-ai", "deliveries", deliveryID, "report.md"), reportContent)
	writeFile(t, filepath.Join(dir, "docs-ai", "deliveries", "INDEX.md"), "| "+deliveryID+" | "+taskCode+" | Test Delivery | ready |\n")
}

func findStep(steps []StepResult, name string) *StepResult {
	for i := range steps {
		if steps[i].Name == name {
			return &steps[i]
		}
	}
	return nil
}

func TestRunner_SuccessWithActiveDelivery(t *testing.T) {
	dir := setupBaseWorkspace(t)
	setupValidDelivery(t, dir, "DEL-001", "TASK-001")

	opts := Options{
		Dir:   dir,
		NoGit: true,
	}

	res, err := Run(opts)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned res is nil")
	}

	if res.Overall != StatusPass {
		t.Errorf("res.Overall = %q, want %q", res.Overall, StatusPass)
	}
	if !res.OK {
		t.Errorf("res.OK = false, want true")
	}

	stepsExpected := []string{"doctor", "sensor", "validate"}
	for _, stepName := range stepsExpected {
		step := findStep(res.Steps, stepName)
		if step == nil {
			t.Fatalf("step %q not found in res.Steps: %+v", stepName, res.Steps)
		}
		if step.Status != StatusPass {
			t.Errorf("step %q status = %q, want %q (msg: %s)", stepName, step.Status, StatusPass, step.Message)
		}
	}
}

func TestRunner_NoActiveDelivery_SensorsAndDoctorOnly(t *testing.T) {
	dir := setupBaseWorkspace(t)
	// No active delivery and no report path configured

	opts := Options{
		Dir:   dir,
		NoGit: true,
	}

	res, err := Run(opts)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned res is nil")
	}

	if res.Overall != StatusPass {
		t.Errorf("res.Overall = %q, want %q", res.Overall, StatusPass)
	}
	if !res.OK {
		t.Errorf("res.OK = false, want true")
	}

	doctorStep := findStep(res.Steps, "doctor")
	if doctorStep == nil || doctorStep.Status != StatusPass {
		t.Errorf("doctorStep = %+v, want StatusPass", doctorStep)
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil || sensorStep.Status != StatusPass {
		t.Errorf("sensorStep = %+v, want StatusPass", sensorStep)
	}

	validateStep := findStep(res.Steps, "validate")
	if validateStep == nil {
		t.Fatal("validateStep not found in res.Steps")
	}
	if validateStep.Status != StatusSkip {
		t.Errorf("validateStep status = %q, want %q when there is no active delivery", validateStep.Status, StatusSkip)
	}
}

func TestRunner_SensorFailure(t *testing.T) {
	tests := []struct {
		name         string
		setupCorrupt func(t *testing.T, dir string)
	}{
		{
			name: "gofmt_failure",
			setupCorrupt: func(t *testing.T, dir string) {
				// Go file with non-gofmt formatting
				badGo := "package sampleapp\n\nfunc Unformatted(  a int  )   int{\nreturn a\n}\n"
				writeFile(t, filepath.Join(dir, "badfmt.go"), badGo)
			},
		},
		{
			name: "failing_test",
			setupCorrupt: func(t *testing.T, dir string) {
				failingTest := "package sampleapp\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) {\n\tt.Fatal(\"intentional test failure\")\n}\n"
				writeFile(t, filepath.Join(dir, "broken_test.go"), failingTest)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setupBaseWorkspace(t)
			setupValidDelivery(t, dir, "DEL-001", "TASK-001")
			tt.setupCorrupt(t, dir)

			opts := Options{
				Dir:   dir,
				NoGit: true,
			}

			res, err := Run(opts)
			if err != nil {
				t.Fatalf("Run returned unexpected error: %v", err)
			}
			if res == nil {
				t.Fatal("returned res is nil")
			}

			if res.Overall != StatusFail {
				t.Errorf("res.Overall = %q, want %q", res.Overall, StatusFail)
			}
			if res.OK {
				t.Errorf("res.OK = true, want false on sensor failure")
			}

			sensorStep := findStep(res.Steps, "sensor")
			if sensorStep == nil {
				t.Fatal("sensorStep missing from res.Steps")
			}
			if sensorStep.Status != StatusFail {
				t.Errorf("sensorStep status = %q, want %q", sensorStep.Status, StatusFail)
			}
		})
	}
}

func TestRunner_ValidateFailure(t *testing.T) {
	tests := []struct {
		name         string
		setupInvalid func(t *testing.T, dir string)
	}{
		{
			name: "incomplete_checklist",
			setupInvalid: func(t *testing.T, dir string) {
				setupValidDelivery(t, dir, "DEL-001", "TASK-001")
				reportPath := filepath.Join(dir, "docs-ai", "deliveries", "DEL-001", "report.md")
				content, err := os.ReadFile(reportPath)
				if err != nil {
					t.Fatalf("failed to read report: %v", err)
				}
				// Append an unchecked required item
				corrupted := string(content) + "\n- [ ] Pending required checklist item\n"
				writeFile(t, reportPath, corrupted)
			},
		},
		{
			name: "missing_test_evidence",
			setupInvalid: func(t *testing.T, dir string) {
				setupValidDelivery(t, dir, "DEL-001", "TASK-001")
				reportPath := filepath.Join(dir, "docs-ai", "deliveries", "DEL-001", "report.md")
				badReport := `---
delivery_id: DEL-001
task_code: TASK-001
title: Test Delivery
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
go test ./... ran successfully but without real log output.

# Code Review
Approved with no blockers.

# Final Checklist
- [x] Item 1
`
				writeFile(t, reportPath, badReport)
			},
		},
		{
			name: "missing_report_with_active_delivery",
			setupInvalid: func(t *testing.T, dir string) {
				if err := state.Open(dir, "DEL-404", "TASK-404", 24*time.Hour); err != nil {
					t.Fatalf("state.Open failed: %v", err)
				}
				// Intentionally do not create docs-ai/deliveries/DEL-404/report.md
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setupBaseWorkspace(t)
			tt.setupInvalid(t, dir)

			opts := Options{
				Dir:   dir,
				NoGit: true,
			}

			res, err := Run(opts)
			if err != nil {
				t.Fatalf("Run returned unexpected error: %v", err)
			}
			if res == nil {
				t.Fatal("returned res is nil")
			}

			if res.Overall != StatusFail {
				t.Errorf("res.Overall = %q, want %q", res.Overall, StatusFail)
			}
			if res.OK {
				t.Errorf("res.OK = true, want false when validate fails")
			}

			validateStep := findStep(res.Steps, "validate")
			if validateStep == nil {
				t.Fatal("validateStep missing from res.Steps")
			}
			if validateStep.Status != StatusFail {
				t.Errorf("validateStep status = %q, want %q", validateStep.Status, StatusFail)
			}
		})
	}
}

func TestRun_PropagatesMaxOutputBytes(t *testing.T) {
	dir := setupBaseWorkspace(t)
	setupValidDelivery(t, dir, "DEL-037", "TASK-037")

	var testSrc strings.Builder
	testSrc.WriteString("package sampleapp\n\nimport \"testing\"\n")
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&testSrc, "\nfunc TestManyPass%02d(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"err\")\n\t}\n}\n", i)
	}
	writeFile(t, filepath.Join(dir, "sample_test.go"), testSrc.String())

	opts := Options{
		Dir:            dir,
		NoGit:          true,
		MaxOutputBytes: 128,
		VerboseOutput:  false,
	}

	res, err := Run(opts)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned res is nil")
	}
	if !res.OK || res.Overall != StatusPass {
		t.Fatalf("res.Overall = %q, res.OK = %v, want PASS/true", res.Overall, res.OK)
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil {
		t.Fatal("sensorStep missing from res.Steps")
	}

	sensorRes, ok := sensorStep.Details.(*sensor.Result)
	if !ok || sensorRes == nil {
		t.Fatalf("sensorStep.Details is not a valid *sensor.Result: %T", sensorStep.Details)
	}

	var testCheck *sensor.CheckResult
	for i := range sensorRes.Sensors {
		if sensorRes.Sensors[i].Name == "test" {
			testCheck = &sensorRes.Sensors[i]
			break
		}
	}
	if testCheck == nil {
		t.Fatal("sensor 'test' not found in sensorRes.Sensors")
	}
	if !testCheck.Truncated {
		t.Errorf("testCheck.Truncated = false, want true with MaxOutputBytes=128 and VerboseOutput=false")
	}
	if testCheck.OmittedBytes <= 0 {
		t.Errorf("testCheck.OmittedBytes = %d, want > 0", testCheck.OmittedBytes)
	}
}

func TestRunnerSemanticGate(t *testing.T) {
	t.Run("SemanticGate=true without credentials skips semantic step", func(t *testing.T) {
		t.Setenv("GEMINI_API_KEY", "")
		t.Setenv("PIPELINE_SEMANTIC_API_KEY", "")
		t.Setenv("JEV_API_KEY", "")
		t.Setenv("JEV_ENDPOINT", "")

		tmpDir := setupBaseWorkspace(t)
		setupValidDelivery(t, tmpDir, "DEL-043", "TASK-043")

		res, err := Run(Options{
			Dir:          tmpDir,
			NoGit:        true,
			SemanticGate: true,
		})
		if err != nil {
			t.Fatalf("Run returned unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("returned res is nil")
		}

		semStep := findStep(res.Steps, "semantic")
		if semStep == nil {
			t.Fatalf("step 'semantic' not found in res.Steps: %+v", res.Steps)
		}
		if semStep.Status != StatusSkip {
			t.Errorf("semStep.Status = %q, want %q", semStep.Status, StatusSkip)
		}
	})

	t.Run("SemanticGate=true with Gemini mock passes and returns StatusPass", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.95,\"reasoning\":\"approved\"}"}]}}]}`))
		}))
		defer srv.Close()

		tmpDir := setupBaseWorkspace(t)
		setupValidDelivery(t, tmpDir, "DEL-043", "TASK-043")

		res, err := Run(Options{
			Dir:              tmpDir,
			NoGit:            true,
			SemanticGate:     true,
			SemanticProvider: "gemini",
			SemanticEndpoint: srv.URL,
			SemanticAPIKey:   "gem-runner-secret",
		})
		if err != nil {
			t.Fatalf("Run returned unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("returned res is nil")
		}

		semStep := findStep(res.Steps, "semantic")
		if semStep == nil {
			t.Fatalf("step 'semantic' not found in res.Steps: %+v", res.Steps)
		}
		if semStep.Status != StatusPass {
			t.Errorf("semStep.Status = %q, want %q (msg: %s)", semStep.Status, StatusPass, semStep.Message)
		}
	})

	t.Run("SEC-03 HTTP 500 error with secret in body returns StatusWarn and does not leak API key", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"upstream failed with key gem-runner-secret"}`))
		}))
		defer srv.Close()

		tmpDir := setupBaseWorkspace(t)
		setupValidDelivery(t, tmpDir, "DEL-043", "TASK-043")

		res, err := Run(Options{
			Dir:              tmpDir,
			NoGit:            true,
			SemanticGate:     true,
			SemanticProvider: "gemini",
			SemanticEndpoint: srv.URL,
			SemanticAPIKey:   "gem-runner-secret",
		})
		if err != nil {
			t.Fatalf("Run returned unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("returned res is nil")
		}
		if !res.OK {
			t.Errorf("res.OK = false, want true (advisory semantic gate API failure must not break deterministic build)")
		}

		semStep := findStep(res.Steps, "semantic")
		if semStep == nil {
			t.Fatalf("step 'semantic' not found in res.Steps: %+v", res.Steps)
		}
		if semStep.Status != StatusWarn {
			t.Errorf("semStep.Status = %q, want %q (msg: %s)", semStep.Status, StatusWarn, semStep.Message)
		}
		if strings.Contains(semStep.Message, "gem-runner-secret") {
			t.Errorf("semStep.Message leaked API key: %q", semStep.Message)
		}
	})

	t.Run("SEC-03 upstream error does not leak KRONK_API_KEY even when SemanticAPIKey overrides apiKey", func(t *testing.T) {
		const (
			envKronkSecret = "kronk-runner-secret-env-token"
			overrideKey    = "other-override-key"
		)

		providers := []string{"kronk", "gemini"}
		for _, provider := range providers {
			t.Run("provider_"+provider, func(t *testing.T) {
				t.Setenv("KRONK_API_KEY", envKronkSecret)

				closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
				closedURL := closedSrv.URL
				closedSrv.Close()

				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, closedURL+"/runner-upstream-error/"+envKronkSecret, http.StatusFound)
				}))
				defer srv.Close()

				tmpDir := setupBaseWorkspace(t)
				setupValidDelivery(t, tmpDir, "DEL-066", "TASK-066")

				res, err := Run(Options{
					Dir:              tmpDir,
					NoGit:            true,
					SemanticGate:     true,
					SemanticProvider: provider,
					SemanticEndpoint: srv.URL,
					SemanticAPIKey:   overrideKey,
				})
				if err != nil {
					t.Fatalf("Run returned unexpected error: %v", err)
				}
				if res == nil {
					t.Fatal("returned res is nil")
				}
				if !res.OK {
					t.Errorf("res.OK = false, want true (semantic gate API failure is advisory)")
				}

				semStep := findStep(res.Steps, "semantic")
				if semStep == nil {
					t.Fatalf("step 'semantic' not found in res.Steps: %+v", res.Steps)
				}
				if semStep.Status != StatusWarn {
					t.Errorf("semStep.Status = %q, want %q (msg: %s)", semStep.Status, StatusWarn, semStep.Message)
				}
				if strings.Contains(semStep.Message, envKronkSecret) {
					t.Errorf("SEC-03 violation: semStep.Message leaked KRONK_API_KEY: %q", semStep.Message)
				}
				if strings.Contains(semStep.Message, overrideKey) {
					t.Errorf("SEC-03 violation: semStep.Message leaked SemanticAPIKey: %q", semStep.Message)
				}
				if !strings.Contains(semStep.Message, "[REDACTED]") {
					t.Errorf("expected [REDACTED] marker in semStep.Message, got: %q", semStep.Message)
				}
			})
		}
	})
}

func TestRunnerIncludeVulnOption(t *testing.T) {
	tmpDir := setupBaseWorkspace(t)
	setupValidDelivery(t, tmpDir, "DEL-045", "TASK-045")

	res, err := Run(Options{
		Dir:         tmpDir,
		NoGit:       true,
		IncludeVuln: true,
	})
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned res is nil")
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil {
		t.Fatal("sensorStep missing from res.Steps")
	}

	sensorRes, ok := sensorStep.Details.(*sensor.Result)
	if !ok || sensorRes == nil {
		t.Fatalf("sensorStep.Details is not a valid *sensor.Result: %T", sensorStep.Details)
	}

	var foundVuln bool
	for _, chk := range sensorRes.Sensors {
		if chk.Name == "vuln" {
			foundVuln = true
			break
		}
	}
	if !foundVuln {
		t.Errorf("check 'vuln' not found in 'sensor' step details: %+v", sensorRes.Sensors)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed in %s: %v\n%s", args, dir, err, string(out))
	}
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test User")
	runGit(t, dir, "config", "commit.gpgsign", "false")
}

func TestHasGoModChanges(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, dir string)
		want  bool
	}{
		{
			name: "directory_without_git",
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
			},
			want: false,
		},
		{
			name: "clean_git_repo",
			setup: func(t *testing.T, dir string) {
				initGitRepo(t, dir)
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
				writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
				runGit(t, dir, "add", ".")
				runGit(t, dir, "commit", "-m", "initial commit")
			},
			want: false,
		},
		{
			name: "only_main_go_modified",
			setup: func(t *testing.T, dir string) {
				initGitRepo(t, dir)
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
				writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
				runGit(t, dir, "add", ".")
				runGit(t, dir, "commit", "-m", "initial commit")
				writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() { println(\"hi\") }\n")
			},
			want: false,
		},
		{
			name: "go_mod_modified_unstaged",
			setup: func(t *testing.T, dir string) {
				initGitRepo(t, dir)
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
				writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
				runGit(t, dir, "add", ".")
				runGit(t, dir, "commit", "-m", "initial commit")
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n\n// updated\n")
			},
			want: true,
		},
		{
			name: "go_sum_created_staged",
			setup: func(t *testing.T, dir string) {
				initGitRepo(t, dir)
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
				writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
				runGit(t, dir, "add", ".")
				runGit(t, dir, "commit", "-m", "initial commit")
				writeFile(t, filepath.Join(dir, "go.sum"), "example.com/dep v1.0.0 h1:abc=\n")
				runGit(t, dir, "add", "go.sum")
			},
			want: true,
		},
		{
			name: "feat_dep_branch_with_go_mod_commit",
			setup: func(t *testing.T, dir string) {
				initGitRepo(t, dir)
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
				writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
				runGit(t, dir, "add", ".")
				runGit(t, dir, "commit", "-m", "initial commit")
				runGit(t, dir, "checkout", "-b", "feat/dep")
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n\n// branch dep update\n")
				runGit(t, dir, "add", "go.mod")
				runGit(t, dir, "commit", "-m", "chore: update go.mod")
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.setup(t, dir)

			got := hasGoModChanges(dir)
			if got != tt.want {
				t.Errorf("hasGoModChanges(%q) = %v, want %v", dir, got, tt.want)
			}
		})
	}
}

func TestRunnerAutoVulnOnGoModChange(t *testing.T) {
	tmpDir := setupBaseWorkspace(t)
	// Remove the mock .git created by setupBaseWorkspace to initialize a real git repository.
	if err := os.RemoveAll(filepath.Join(tmpDir, ".git")); err != nil {
		t.Fatalf("failed to remove initial .git: %v", err)
	}
	initGitRepo(t, tmpDir)
	runGit(t, tmpDir, "add", ".")
	runGit(t, tmpDir, "commit", "-m", "initial commit")

	// Modify go.mod to trigger govulncheck automatically even with IncludeVuln=false.
	writeFile(t, filepath.Join(tmpDir, "go.mod"), "module sampleapp\n\ngo 1.24\n\n// auto-vuln trigger\n")

	res, err := Run(Options{
		Dir:         tmpDir,
		IncludeVuln: false,
	})
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned res is nil")
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil {
		t.Fatal("sensorStep missing from res.Steps")
	}

	sensorRes, ok := sensorStep.Details.(*sensor.Result)
	if !ok || sensorRes == nil {
		t.Fatalf("sensorStep.Details is not a valid *sensor.Result: %T", sensorStep.Details)
	}

	var foundVuln bool
	for _, chk := range sensorRes.Sensors {
		if chk.Name == "vuln" {
			foundVuln = true
			break
		}
	}
	if !foundVuln {
		t.Errorf("check 'vuln' not found in 'sensor' step details despite go.mod change: %+v", sensorRes.Sensors)
	}

	if !strings.Contains(sensorStep.Message, "go.mod") {
		t.Errorf("sensorStep.Message = %q, expected mention of automatic trigger from go.mod/go.sum changes", sensorStep.Message)
	}
}
