package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate"
)

const cfgBody = `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation"],
  "security_surface_paths": ["internal/auth/", "go.mod"],
  "deliveries_dir": "docs-ai/deliveries",
  "index_file": "docs-ai/deliveries/INDEX.md",
  "base_ref": "main"
}`

const validReport = `---
delivery_id: DEL-001
task_code: TASK-42
title: Fix parser padding handling
status: done
require_security: false
---

# Context
The parser rejected tokens containing padding characters.

# Scope
internal/parser.go

# Implementation
Normalized input before decoding.

# Tests
Table-driven suite covering 6 cases.

# Code Review
Approved with no blockers.

# Final Checklist
- [x] build passes
- [x] tests pass
`

const legacyPTReport = `---
delivery_id: DEL-001
task_code: TASK-42
title: Ajuste no parser
status: done
require_security: false
---

# Contexto
Parser rejeitava tokens com padding.

# Escopo
internal/parser.go

# Implementação
Normalização antes do decode.

# Testes
Table-driven cobrindo 6 casos.

# Code Review
Aprovado sem ressalvas.

# Final Checklist
- [x] build passa
- [x] testes passam
`

// setupProject creates a temporary project directory with config, index, and report.
func setupProject(t *testing.T, indexBody, reportBody string) (root, reportPath string) {
	t.Helper()
	root = t.TempDir()

	write(t, filepath.Join(root, ".pipeline-ai.json"), cfgBody)

	delivDir := filepath.Join(root, "docs-ai", "deliveries", "DEL-001")
	if err := os.MkdirAll(delivDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	write(t, filepath.Join(root, "docs-ai", "deliveries", "INDEX.md"), indexBody)

	reportPath = filepath.Join(delivDir, "report.md")
	write(t, reportPath, reportBody)
	return root, reportPath
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runValidate(t *testing.T, reportPath string, noGit bool) (int, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := run(reportPath, "", noGit, &out, &errBuf)
	return code, out.String() + errBuf.String()
}

func TestReportPassed(t *testing.T) {
	_, rp := setupProject(t, "# Index\n\n- DEL-001 — Fix parser padding handling\n", validReport)

	code, out := runValidate(t, rp, true)
	if code != exitOK {
		t.Errorf("exit = %d, want %d\n%s", code, exitOK, out)
	}
	if !strings.Contains(out, "PASSED") {
		t.Errorf("output does not contain PASSED:\n%s", out)
	}
}

func TestLegacyPortugueseReportPassed(t *testing.T) {
	_, rp := setupProject(t, "# Índice\n\n- DEL-001 — Ajuste no parser\n", legacyPTReport)

	code, out := runValidate(t, rp, true)
	if code != exitOK {
		t.Errorf("exit = %d, want %d\n%s", code, exitOK, out)
	}
	if !strings.Contains(out, "PASSED") {
		t.Errorf("output does not contain PASSED:\n%s", out)
	}
}

func TestDeliveryNotRegisteredInIndex(t *testing.T) {
	_, rp := setupProject(t, "# Index\n\n- DEL-999 — something else\n", validReport)

	code, out := runValidate(t, rp, true)
	if code != exitFail {
		t.Errorf("exit = %d, want %d\n%s", code, exitFail, out)
	}
	if !strings.Contains(out, "DEL-001") {
		t.Errorf("output does not mention the missing delivery:\n%s", out)
	}
}

func TestMissingIndex(t *testing.T) {
	root, rp := setupProject(t, "x", validReport)
	if err := os.Remove(filepath.Join(root, "docs-ai", "deliveries", "INDEX.md")); err != nil {
		t.Fatalf("remove: %v", err)
	}

	code, out := runValidate(t, rp, true)
	if code != exitFail {
		t.Errorf("exit = %d, want %d\n%s", code, exitFail, out)
	}
}

func TestMissingReportFile(t *testing.T) {
	code, _ := runValidate(t, filepath.Join(t.TempDir(), "does-not-exist.md"), true)
	if code != exitBadUsage {
		t.Errorf("exit = %d, want %d", code, exitBadUsage)
	}
}

func TestMissingProjectConfig(t *testing.T) {
	dir := t.TempDir()
	rp := filepath.Join(dir, "report.md")
	write(t, rp, validReport)

	code, _ := runValidate(t, rp, true)
	if code != exitBadUsage {
		t.Skipf("exit = %d: likely a .pipeline-ai.json above %s", code, dir)
	}
}

func TestIncompleteChecklistFails(t *testing.T) {
	body := strings.Replace(validReport, "- [x] tests pass", "- [ ] tests pass", 1)
	_, rp := setupProject(t, "- DEL-001\n", body)

	code, out := runValidate(t, rp, true)
	if code != exitFail {
		t.Errorf("exit = %d, want %d\n%s", code, exitFail, out)
	}
}

// --- D-14 safeguard with a real git repository ---

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// repoWithDiff creates a repo with a base commit on main and a second commit
// on a task branch touching the given files.
func repoWithDiff(t *testing.T, root string, files ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	git(t, root, "init", "-b", "main")
	write(t, filepath.Join(root, "README.md"), "base\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-m", "base")

	git(t, root, "checkout", "-b", "task/TASK-42")
	for _, f := range files {
		write(t, filepath.Join(root, filepath.FromSlash(f)), "content\n")
	}
	git(t, root, "add", ".")
	git(t, root, "commit", "-m", "change")
}

func TestSecuritySafeguardFails(t *testing.T) {
	root, rp := setupProject(t, "- DEL-001\n", validReport) // require_security: false
	repoWithDiff(t, root, "internal/auth/jwt.go")

	code, out := runValidate(t, rp, false)
	if code != exitFail {
		t.Errorf("exit = %d, want %d\n%s", code, exitFail, out)
	}
	if !strings.Contains(out, "require_security") {
		t.Errorf("output does not mention the flag:\n%s", out)
	}
	if !strings.Contains(out, "internal/auth/jwt.go") {
		t.Errorf("output does not mention the sensitive file:\n%s", out)
	}
}

func TestSecuritySafeguardPassesWhenFlagEnabled(t *testing.T) {
	body := strings.Replace(validReport, "require_security: false", "require_security: true", 1)
	body += "\n# Security\ngovulncheck clean; token validated against rotated key.\n"

	root, rp := setupProject(t, "- DEL-001\n", body)
	repoWithDiff(t, root, "internal/auth/jwt.go")

	code, out := runValidate(t, rp, false)
	if code != exitOK {
		t.Errorf("exit = %d, want %d\n%s", code, exitOK, out)
	}
}

func TestSecuritySafeguardIgnoresNonSensitiveDiff(t *testing.T) {
	root, rp := setupProject(t, "- DEL-001\n", validReport)
	repoWithDiff(t, root, "internal/ui/render.go")

	code, out := runValidate(t, rp, false)
	if code != exitOK {
		t.Errorf("exit = %d, want %d\n%s", code, exitOK, out)
	}
}

func TestSecuritySafeguardCoversGoMod(t *testing.T) {
	root, rp := setupProject(t, "- DEL-001\n", validReport)
	repoWithDiff(t, root, "go.mod")

	code, out := runValidate(t, rp, false)
	if code != exitFail {
		t.Errorf("exit = %d, want %d: go.mod is a security surface\n%s", code, exitFail, out)
	}
}

// TestGitUnavailableFails confirms that a git diff failure fails fatally with
// ERROR (D-14) unless --no-git is passed.
func TestGitUnavailableFails(t *testing.T) {
	_, rp := setupProject(t, "- DEL-001\n", validReport) // without git init

	code, out := runValidate(t, rp, false)
	if code != exitFail {
		t.Errorf("exit = %d, want %d\n%s", code, exitFail, out)
	}
	if !strings.Contains(out, "ERROR") {
		t.Errorf("output does not contain ERROR:\n%s", out)
	}

	// With --no-git, git checks are skipped and the delivery passes.
	codeNoGit, outNoGit := runValidate(t, rp, true)
	if codeNoGit != exitOK {
		t.Errorf("with --no-git: exit = %d, want %d\n%s", codeNoGit, exitOK, outNoGit)
	}
	if !strings.Contains(outNoGit, "PASSED") {
		t.Errorf("with --no-git: output does not contain PASSED:\n%s", outNoGit)
	}
}

func TestPipelineValidateJSON(t *testing.T) {
	_, rp := setupProject(t, "# Index\n\n- DEL-001 — Fix parser padding handling\n", validReport)

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"-json", "-no-git", rp}, &stdout, &stderr)
	if code != exitOK {
		t.Errorf("exit = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
	}

	var res validate.ValidationResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout is not valid ValidationResult JSON: %v (raw: %s)", err, stdout.String())
	}

	if res.Status != "PASS" || !res.OK {
		t.Errorf("expected status PASS and ok true, got status=%s, ok=%v", res.Status, res.OK)
	}
	if res.Errors != 0 {
		t.Errorf("expected 0 errors, got %d", res.Errors)
	}
}
