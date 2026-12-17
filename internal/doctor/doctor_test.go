package doctor

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGoVersion(t *testing.T) {
	tests := []struct {
		name      string
		output    string
		wantMajor int
		wantMinor int
		wantOk    bool
	}{
		{
			name:      "go 1.24.0",
			output:    "go version go1.24.0 linux/amd64",
			wantMajor: 1,
			wantMinor: 24,
			wantOk:    true,
		},
		{
			name:      "go 1.25beta1",
			output:    "go version go1.25beta1 darwin/arm64",
			wantMajor: 1,
			wantMinor: 25,
			wantOk:    true,
		},
		{
			name:      "go 1.23.2 (below requirement)",
			output:    "go version go1.23.2 linux/amd64",
			wantMajor: 1,
			wantMinor: 23,
			wantOk:    false,
		},
		{
			name:      "go 1.22",
			output:    "go version go1.22 linux/amd64",
			wantMajor: 1,
			wantMinor: 22,
			wantOk:    false,
		},
		{
			name:      "unknown format",
			output:    "not a valid go version output",
			wantMajor: 0,
			wantMinor: 0,
			wantOk:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			major, minor, ok := ParseGoVersion(tt.output)
			if major != tt.wantMajor || minor != tt.wantMinor {
				t.Errorf("ParseGoVersion(%q) = (%d, %d), want (%d, %d)", tt.output, major, minor, tt.wantMajor, tt.wantMinor)
			}
			isSatisfied := ok && (major > 1 || (major == 1 && minor >= 24))
			if isSatisfied != tt.wantOk {
				t.Errorf("isSatisfied = %v, want %v", isSatisfied, tt.wantOk)
			}
		})
	}
}

func TestCheckConfig(t *testing.T) {
	tmpDir := t.TempDir()

	// Case 1: missing config
	res := CheckConfig(tmpDir)
	if res.Status != StatusFail {
		t.Errorf("CheckConfig in empty directory: status = %v, want %v", res.Status, StatusFail)
	}

	// Case 2: valid config
	cfgValid := `{
		"version": 1,
		"project_type": "desktop",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation"]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgValid), 0644); err != nil {
		t.Fatal(err)
	}
	res = CheckConfig(tmpDir)
	if res.Status != StatusPass {
		t.Errorf("CheckConfig with valid config: status = %v (msg: %s), want %v", res.Status, res.Message, StatusPass)
	}

	// Case 3: invalid config
	cfgInvalid := `{"version": 1, "project_type": "invalid"}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgInvalid), 0644); err != nil {
		t.Fatal(err)
	}
	res = CheckConfig(tmpDir)
	if res.Status != StatusFail {
		t.Errorf("CheckConfig with invalid project_type: status = %v, want %v", res.Status, StatusFail)
	}
}

func runGitHelper(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed in %q: %v\n%s", args, dir, err, string(out))
	}
}

func writeHookFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGit(t *testing.T) {
	tests := []struct {
		name        string
		subDir      string
		setup       func(t *testing.T, repoDir string)
		wantStatus  CheckStatus
		msgContains string
	}{
		{
			name:       "directory without .git",
			setup:      func(t *testing.T, repoDir string) {},
			wantStatus: StatusWarn,
		},
		{
			name: "git init repository without pre-push",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
			},
			wantStatus: StatusWarn,
		},
		{
			name: "repository with .githooks/pre-push without core.hooksPath configured",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".githooks", "pre-push"))
			},
			wantStatus:  StatusWarn,
			msgContains: "core.hooksPath",
		},
		{
			name: "repository with .githooks/pre-push and core.hooksPath .githooks",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".githooks", "pre-push"))
				runGitHelper(t, repoDir, "config", "core.hooksPath", ".githooks")
			},
			wantStatus: StatusPass,
		},
		{
			name: "repository with .git/hooks/pre-push without core.hooksPath",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".git", "hooks", "pre-push"))
			},
			wantStatus: StatusPass,
		},
		{
			name: "repository with existing custom-hooks core.hooksPath",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, "custom-hooks", "pre-push"))
				runGitHelper(t, repoDir, "config", "core.hooksPath", "custom-hooks")
			},
			wantStatus: StatusPass,
		},
		{
			name: "repository with custom-hooks core.hooksPath without pre-push",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				if err := os.MkdirAll(filepath.Join(repoDir, "custom-hooks"), 0755); err != nil {
					t.Fatal(err)
				}
				runGitHelper(t, repoDir, "config", "core.hooksPath", "custom-hooks")
			},
			wantStatus: StatusWarn,
		},
		{
			name:   "SEC-DOC-01 directory with spaces and shell metacharacters with core.hooksPath .githooks",
			subDir: "repo with spaces; echo injected",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".githooks", "pre-push"))
				runGitHelper(t, repoDir, "config", "core.hooksPath", ".githooks")
			},
			wantStatus: StatusPass,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoDir := t.TempDir()
			if tt.subDir != "" {
				repoDir = filepath.Join(repoDir, tt.subDir)
				if err := os.MkdirAll(repoDir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			tt.setup(t, repoDir)

			res := CheckGit(repoDir)
			if res.Status != tt.wantStatus {
				t.Errorf("CheckGit(%q): status = %v (msg: %q), want %v", repoDir, res.Status, res.Message, tt.wantStatus)
			}
			if tt.msgContains != "" && !strings.Contains(res.Message, tt.msgContains) {
				t.Errorf("CheckGit(%q): message = %q, want it to contain %q", repoDir, res.Message, tt.msgContains)
			}
		})
	}
}

func TestRunDoctor(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(".", &stdout, &stderr)
	// Must execute without panic and write output to stdout
	if stdout.Len() == 0 {
		t.Errorf("expected output on stdout")
	}
	t.Logf("doctor exit code: %d, output:\n%s", code, stdout.String())
}

func TestRunDoctorJSON(t *testing.T) {
	var stdout bytes.Buffer
	code := RunJSON(".", &stdout)
	if code != 0 {
		t.Errorf("expected exit code 0 in current repository, got %d", code)
	}

	raw := stdout.Bytes()
	var rep Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("output is not valid JSON: %v\nOutput:\n%s", err, string(raw))
	}

	if !rep.OK {
		t.Errorf("expected rep.OK == true in current repository")
	}
	if len(rep.Results) == 0 {
		t.Fatalf("expected at least one check result")
	}

	for _, r := range rep.Results {
		if r.Name == "" {
			t.Errorf("result missing 'name' field")
		}
		if r.Status == "" {
			t.Errorf("result missing 'status' field")
		}
	}
}

func TestDoctorModuleAndInvariantIntegrity(t *testing.T) {
	tests := []struct {
		name        string
		cfgJSON     string
		wantStatus  CheckStatus
		msgContains string
	}{
		{
			name: "valid config with modules and invariants preserved",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": ["internal/", "cmd/"],
				"editor_agents": ["dev-implementation"],
				"enabled_modules": ["release-ops", "data-model"]
			}`,
			wantStatus:  StatusPass,
			msgContains: "modules",
		},
		{
			name: "config with require_rollback enabled reported in diagnostic",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": ["internal/"],
				"require_rollback": true
			}`,
			wantStatus:  StatusPass,
			msgContains: "rollback",
		},
		{
			name: "unknown or invalid module in enabled_modules",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": ["internal/"],
				"enabled_modules": ["ghost-module"]
			}`,
			wantStatus:  StatusFail,
			msgContains: "enabled_modules",
		},
		{
			name: "violated invariant - empty protected_paths",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": []
			}`,
			wantStatus:  StatusFail,
			msgContains: "protected_paths",
		},
		{
			name: "violated invariant - invalid project_type",
			cfgJSON: `{
				"version": 1,
				"project_type": "mobile",
				"protected_paths": ["internal/"]
			}`,
			wantStatus:  StatusFail,
			msgContains: "project_type",
		},
		{
			name: "violated invariant - unsupported version",
			cfgJSON: `{
				"version": 99,
				"project_type": "desktop",
				"protected_paths": ["internal/"]
			}`,
			wantStatus:  StatusFail,
			msgContains: "version",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(tt.cfgJSON), 0644); err != nil {
				t.Fatal(err)
			}

			res := CheckConfig(tmpDir)
			if res.Status != tt.wantStatus {
				t.Errorf("CheckConfig status = %v (msg: %s), want %v", res.Status, res.Message, tt.wantStatus)
			}
			if tt.msgContains != "" && !strings.Contains(strings.ToLower(res.Message), strings.ToLower(tt.msgContains)) {
				t.Errorf("CheckConfig message = %q, want it to contain %q", res.Message, tt.msgContains)
			}
		})
	}
}
