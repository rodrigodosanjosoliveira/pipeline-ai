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
			name:      "go 1.23.2 (abaixo do requisito)",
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
			name:      "formato desconhecido",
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
				t.Errorf("ParseGoVersion(%q) = (%d, %d), esperado (%d, %d)", tt.output, major, minor, tt.wantMajor, tt.wantMinor)
			}
			isSatisfied := ok && (major > 1 || (major == 1 && minor >= 24))
			if isSatisfied != tt.wantOk {
				t.Errorf("isSatisfied = %v, esperado %v", isSatisfied, tt.wantOk)
			}
		})
	}
}

func TestCheckConfig(t *testing.T) {
	tmpDir := t.TempDir()

	// Caso 1: sem config
	res := CheckConfig(tmpDir)
	if res.Status != StatusFail {
		t.Errorf("CheckConfig em diretório vazio: status = %v, esperado %v", res.Status, StatusFail)
	}

	// Caso 2: config válida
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
		t.Errorf("CheckConfig com config válida: status = %v (msg: %s), esperado %v", res.Status, res.Message, StatusPass)
	}

	// Caso 3: config inválida
	cfgInvalid := `{"version": 1, "project_type": "invalido"}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgInvalid), 0644); err != nil {
		t.Fatal(err)
	}
	res = CheckConfig(tmpDir)
	if res.Status != StatusFail {
		t.Errorf("CheckConfig com tipo inválido: status = %v, esperado %v", res.Status, StatusFail)
	}
}

func runGitHelper(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v falhou em %q: %v\n%s", args, dir, err, string(out))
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
			name:       "diretorio sem .git",
			setup:      func(t *testing.T, repoDir string) {},
			wantStatus: StatusWarn,
		},
		{
			name: "repositorio git init sem pre-push",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
			},
			wantStatus: StatusWarn,
		},
		{
			name: "repositorio com .githooks/pre-push sem core.hooksPath configurado",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".githooks", "pre-push"))
			},
			wantStatus:  StatusWarn,
			msgContains: "core.hooksPath",
		},
		{
			name: "repositorio com .githooks/pre-push e core.hooksPath .githooks",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".githooks", "pre-push"))
				runGitHelper(t, repoDir, "config", "core.hooksPath", ".githooks")
			},
			wantStatus: StatusPass,
		},
		{
			name: "repositorio com .git/hooks/pre-push sem core.hooksPath",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, ".git", "hooks", "pre-push"))
			},
			wantStatus: StatusPass,
		},
		{
			name: "repositorio com core.hooksPath custom-hooks existente",
			setup: func(t *testing.T, repoDir string) {
				runGitHelper(t, repoDir, "init")
				writeHookFile(t, filepath.Join(repoDir, "custom-hooks", "pre-push"))
				runGitHelper(t, repoDir, "config", "core.hooksPath", "custom-hooks")
			},
			wantStatus: StatusPass,
		},
		{
			name: "repositorio com core.hooksPath custom-hooks sem pre-push",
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
			name:   "SEC-DOC-01 diretorio com espacos e metacaracteres no nome com core.hooksPath .githooks",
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
				t.Errorf("CheckGit(%q): status = %v (msg: %q), esperado %v", repoDir, res.Status, res.Message, tt.wantStatus)
			}
			if tt.msgContains != "" && !strings.Contains(res.Message, tt.msgContains) {
				t.Errorf("CheckGit(%q): message = %q, esperava conter %q", repoDir, res.Message, tt.msgContains)
			}
		})
	}
}

func TestRunDoctor(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(".", &stdout, &stderr)
	// Deve executar sem panic e gerar output no stdout
	if stdout.Len() == 0 {
		t.Errorf("esperava output no stdout")
	}
	t.Logf("doctor exit code: %d, output:\n%s", code, stdout.String())
}

func TestRunDoctorJSON(t *testing.T) {
	var stdout bytes.Buffer
	code := RunJSON(".", &stdout)
	if code != 0 {
		t.Errorf("esperava código de saída 0 no repositório atual, obteve %d", code)
	}

	raw := stdout.Bytes()
	var rep Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("saída não é JSON válido: %v\nOutput:\n%s", err, string(raw))
	}

	if !rep.OK {
		t.Errorf("esperava rep.OK == true no repositório atual")
	}
	if len(rep.Results) == 0 {
		t.Fatalf("esperava ao menos um resultado de verificação")
	}

	for _, r := range rep.Results {
		if r.Name == "" {
			t.Errorf("resultado sem campo 'name'")
		}
		if r.Status == "" {
			t.Errorf("resultado sem campo 'status'")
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
			name: "config válida com módulos e invariantes preservados",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": ["internal/", "cmd/"],
				"editor_agents": ["dev-implementation"],
				"enabled_modules": ["release-ops", "data-model"]
			}`,
			wantStatus:  StatusPass,
			msgContains: "módulos",
		},
		{
			name: "config com require_rollback ativo reportado no diagnóstico",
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
			name: "módulo desconhecido ou inválido em enabled_modules",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": ["internal/"],
				"enabled_modules": ["modulo-fantasma"]
			}`,
			wantStatus:  StatusFail,
			msgContains: "inválido",
		},
		{
			name: "invariante violado - protected_paths vazio",
			cfgJSON: `{
				"version": 1,
				"project_type": "desktop",
				"protected_paths": []
			}`,
			wantStatus:  StatusFail,
			msgContains: "protected_paths",
		},
		{
			name: "invariante violado - project_type inválido",
			cfgJSON: `{
				"version": 1,
				"project_type": "mobile",
				"protected_paths": ["internal/"]
			}`,
			wantStatus:  StatusFail,
			msgContains: "project_type",
		},
		{
			name: "invariante violado - version não suportada",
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
				t.Errorf("CheckConfig status = %v (msg: %s), esperado %v", res.Status, res.Message, tt.wantStatus)
			}
			if tt.msgContains != "" && !strings.Contains(strings.ToLower(res.Message), strings.ToLower(tt.msgContains)) {
				t.Errorf("CheckConfig message = %q, esperava conter %q", res.Message, tt.msgContains)
			}
		})
	}
}
