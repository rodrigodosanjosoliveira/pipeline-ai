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
			name:       "ajuda sem argumentos",
			args:       []string{},
			wantExit:   0,
			wantStdout: "Uso: pipeline-ai <comando> [argumentos]",
		},
		{
			name:       "comando help",
			args:       []string{"help"},
			wantExit:   0,
			wantStdout: "Comandos disponíveis:",
		},
		{
			name:       "comando version",
			args:       []string{"version"},
			wantExit:   0,
			wantStdout: "pipeline-ai v0.15.0",
		},
		{
			name:       "comando desconhecido",
			args:       []string{"comando-inexistente"},
			wantExit:   1,
			wantStderr: "comando desconhecido: \"comando-inexistente\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run(tt.args, &stdout, &stderr)

			if exitCode != tt.wantExit {
				t.Errorf("run(%v) exitCode = %d, esperado %d", tt.args, exitCode, tt.wantExit)
			}
			if tt.wantStdout != "" && !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout não contém %q; saída:\n%s", tt.wantStdout, stdout.String())
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr não contém %q; saída:\n%s", tt.wantStderr, stderr.String())
			}
		})
	}
}

func TestCLISyncAndDoctor(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Doctor em diretório vazio
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"doctor", "-dir", tmpDir}, &stdout, &stderr)
	if exitCode == 0 {
		t.Errorf("doctor deveria retornar código diferente de 0 em diretório vazio sem config")
	}
	if !strings.Contains(stdout.String(), "pipeline-ai doctor") {
		t.Errorf("saída do doctor inesperada:\n%s", stdout.String())
	}

	// 2. Init com flags não-interativas
	stdout.Reset()
	stderr.Reset()
	initArgs := []string{
		"init",
		"-name", "meu-app-teste",
		"-type", "desktop",
		"-db", "postgres",
		"-dir", tmpDir,
		"-no-git",
	}
	exitCode = run(initArgs, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(init) falhou: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}

	// 3. Sync no projeto recém-criado
	stdout.Reset()
	stderr.Reset()
	exitCode = run([]string{"sync", "-dir", tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(sync) falhou: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Sincronização concluída com sucesso") {
		t.Errorf("saída do sync inesperada:\n%s", stdout.String())
	}

	// 4. Doctor no projeto inicializado
	stdout.Reset()
	stderr.Reset()
	_ = run([]string{"doctor", "-dir", tmpDir}, &stdout, &stderr)
	// Deve reportar Go Runtime e Configuração (.pipeline-ai.json) com PASS
	if !strings.Contains(stdout.String(), "Configuração (.pipeline-ai.json)") {
		t.Errorf("doctor não encontrou configuração:\n%s", stdout.String())
	}

	// 5. Doctor com flag -json
	stdout.Reset()
	stderr.Reset()
	_ = run([]string{"doctor", "-dir", tmpDir, "-json"}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), `"ok":`) || !strings.Contains(stdout.String(), `"results":`) {
		t.Errorf("doctor -json não retornou campos esperados:\n%s", stdout.String())
	}
}

func TestCLIValidate(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// validate sem argumento de relatório
	exitCode := run([]string{"validate"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Errorf("validate sem argumentos deveria falhar com erro de uso")
	}

	// validate com arquivo inexistente
	stdout.Reset()
	stderr.Reset()
	exitCode = run([]string{"validate", "arquivo-inexistente.md"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Errorf("validate com arquivo inexistente deveria falhar")
	}

	// validate com relatório válido e no-git
	tmpDir := t.TempDir()
	validReport := `---
delivery_id: DEL-999
task_code: TASK-1
title: Teste CLI
type: feat
status: draft
require_security: false
date: 2026-10-21
---

## Contexto

Texto de contexto explicativo sobre a entrega técnica realizada.

## Escopo

- Módulo testado

## Implementação

Implementação realizada de acordo com o escopo aprovado.

## Testes

Testes de unidade executados.

## Code Review

Revisão técnica executada.

## Final Checklist

- [x] Testes passando
- [x] Invariantes respeitados
- [x] Sem warnings
`
	reportPath := filepath.Join(tmpDir, "report.md")
	if err := os.WriteFile(reportPath, []byte(validReport), 0644); err != nil {
		t.Fatal(err)
	}

	// Cria config fake e index fake
	cfg := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "editor_agents": ["dev-implementation"]}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	_ = os.MkdirAll(delivDir, 0755)
	indexContent := "| DEL-999 | TASK-1 | Teste CLI | feat | 2026-10-21 | draft |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = run([]string{"validate", "-no-git", reportPath}, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("validate falhou em relatório válido: exitCode=%d, stdout:\n%s\nstderr:\n%s", exitCode, stdout.String(), stderr.String())
	}
}

func TestCLIMCP(t *testing.T) {
	// Testa inicialização e encerramento limpo do MCP via CLI
	var stdout, stderr bytes.Buffer
	stdin := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}\n")
	exitCode := runWithStdin([]string{"mcp"}, stdin, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("runWithStdin(mcp) esperava exit code 0, obteve %d. Stderr: %s", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"protocolVersion":"2024-11-05"`) {
		t.Errorf("resposta do initialize não encontrada no stdout:\n%s", stdout.String())
	}
}

func TestCLIInitCLI(t *testing.T) {
	tmpDir := t.TempDir()

	var stdout, stderr bytes.Buffer
	initArgs := []string{
		"init",
		"-name", "ferramenta-cli",
		"-type", "cli",
		"-db", "postgres",
		"-dir", tmpDir,
		"-no-git",
	}
	exitCode := run(initArgs, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(init -type cli) falhou: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
	}

	mainFile := filepath.Join(tmpDir, "cmd", "ferramenta-cli", "main.go")
	if _, err := os.Stat(mainFile); err != nil {
		t.Errorf("arquivo principal do CLI %s não foi criado: %v", mainFile, err)
	}
}

func TestCLIDeliveryCommands(t *testing.T) {
	tmpDir := t.TempDir()

	// Cria arquivo .pipeline-ai.json para simular projeto válido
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
			name:       "delivery open sem argumento falha com erro de uso",
			args:       []string{"delivery", "open", "-dir", tmpDir},
			wantExit:   1,
			wantStderr: "delivery_id é obrigatório",
		},
		{
			name:       "delivery open DEL-001 abre com sucesso",
			args:       []string{"delivery", "open", "DEL-001", "-dir", tmpDir, "-ttl", "1h"},
			wantExit:   0,
			wantStdout: "DEL-001",
			checkState: func(t *testing.T, dir string) {
				stateFile := filepath.Join(dir, ".pipeline-state", "active-delivery.json")
				data, err := os.ReadFile(stateFile)
				if err != nil {
					t.Fatalf("arquivo %s não foi criado: %v", stateFile, err)
				}
				if !strings.Contains(string(data), "DEL-001") {
					t.Errorf("conteúdo de active-delivery.json não contém DEL-001: %s", string(data))
				}
			},
		},
		{
			name:       "delivery status com delivery ativa exibe detalhes",
			args:       []string{"delivery", "status", "-dir", tmpDir},
			wantExit:   0,
			wantStdout: "DEL-001",
		},
		{
			name:       "delivery close fecha a delivery ativa",
			args:       []string{"delivery", "close", "-dir", tmpDir},
			wantExit:   0,
			wantStdout: "fechada",
			checkState: func(t *testing.T, dir string) {
				stateFile := filepath.Join(dir, ".pipeline-state", "active-delivery.json")
				if data, err := os.ReadFile(stateFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
					if strings.Contains(string(data), "DEL-001") {
						t.Errorf("active-delivery.json ainda contém DEL-001 após close: %s", string(data))
					}
				}
			},
		},
		{
			name:       "delivery status apos close indica nenhuma delivery ativa",
			args:       []string{"delivery", "status", "-dir", tmpDir},
			wantExit:   0,
			wantStdout: "nenhuma delivery ativa",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run(tt.args, &stdout, &stderr)

			if exitCode != tt.wantExit {
				t.Errorf("run(%v) exitCode = %d, quer %d (stdout: %s, stderr: %s)", tt.args, exitCode, tt.wantExit, stdout.String(), stderr.String())
			}

			if tt.wantStdout != "" {
				combined := strings.ToLower(stdout.String())
				if !strings.Contains(combined, strings.ToLower(tt.wantStdout)) {
					t.Errorf("stdout não contém %q; saída:\n%s", tt.wantStdout, stdout.String())
				}
			}

			if tt.wantStderr != "" {
				combined := strings.ToLower(stderr.String() + stdout.String())
				if !strings.Contains(combined, strings.ToLower(tt.wantStderr)) {
					t.Errorf("stderr não contém %q; saída:\n%s", tt.wantStderr, stderr.String())
				}
			}

			if tt.checkState != nil {
				tt.checkState(t, tmpDir)
			}
		})
	}

	t.Run("delivery close registra metricas DORA automaticamente", func(t *testing.T) {
		delivDir := t.TempDir()
		var stdout, stderr bytes.Buffer

		if code := run([]string{"delivery", "open", "DEL-050", "-task", "TASK-050", "-dir", delivDir}, &stdout, &stderr); code != 0 {
			t.Fatalf("delivery open falhou: code=%d, stderr=%s", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"delivery", "close", "-dir", delivDir}, &stdout, &stderr); code != 0 {
			t.Fatalf("delivery close falhou: code=%d, stderr=%s", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"metrics", "summary", "-dir", delivDir, "-json"}, &stdout, &stderr); code != 0 {
			t.Fatalf("metrics summary -json falhou: code=%d, stderr=%s", code, stderr.String())
		}

		var dora struct {
			DeploymentsTotal int `json:"deployments_total"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &dora); err != nil {
			t.Fatalf("JSON inválido em metrics summary: %v; raw:\n%s", err, stdout.String())
		}
		if dora.DeploymentsTotal != 1 {
			t.Errorf("DeploymentsTotal após delivery close = %d, esperado 1", dora.DeploymentsTotal)
		}
	})
}

func TestCLIValidateJSON(t *testing.T) {
	tmpDir := t.TempDir()
	validReport := `---
delivery_id: DEL-999
task_code: TASK-1
title: Teste CLI JSON
type: feat
status: draft
require_security: false
date: 2026-10-21
---

## Contexto

Texto de contexto explicativo sobre a entrega técnica realizada.

## Escopo

- Módulo testado

## Implementação

Implementação realizada de acordo com o escopo aprovado.

## Testes

$ go test ./...
ok   testmod 0.1s
PASS

## Code Review

Revisão técnica executada.

## Final Checklist

- [x] Testes passando
- [x] Invariantes respeitados
- [x] Sem warnings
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
	indexContent := "| DEL-999 | TASK-1 | Teste CLI JSON | feat | 2026-10-21 | draft |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"validate", "-json", "-no-git", reportPath}, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("validate -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
	}

	var res map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout de validate -json não é JSON válido: %v (raw: %s)", err, stdout.String())
	}

	if res["status"] != "PASS" {
		t.Errorf("res[\"status\"] = %v, quer PASS", res["status"])
	}
	if res["ok"] != true {
		t.Errorf("res[\"ok\"] = %v, quer true", res["ok"])
	}
}

func TestCLISensorJSON(t *testing.T) {
	tmpDir := t.TempDir()

	// Cria estrutura Go mínima válida no tmpDir
	goMod := "module testcli\n\ngo 1.24\n"
	_ = os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0644)
	goCode := "package main\n\nfunc Hello() string { return \"world\" }\n"
	_ = os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(goCode), 0644)
	goTest := "package main\n\nimport \"testing\"\n\nfunc TestHello(t *testing.T) {\n\tif Hello() != \"world\" {\n\t\tt.Fatal(\"err\")\n\t}\n}\n"
	_ = os.WriteFile(filepath.Join(tmpDir, "main_test.go"), []byte(goTest), 0644)

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"sensor", "-dir", tmpDir, "-json"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Errorf("sensor -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
	}

	var res map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout de sensor -json não é JSON válido: %v (raw: %s)", err, stdout.String())
	}

	if res["overall"] != "PASS" {
		t.Errorf("res[\"overall\"] = %v, quer PASS", res["overall"])
	}
	if res["ok"] != true {
		t.Errorf("res[\"ok\"] = %v, quer true", res["ok"])
	}

	t.Run("flags -max-output-bytes e -verbose-output", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"sensor", "-dir", tmpDir, "-max-output-bytes", "32", "-verbose-output", "-json"}, &out, &errOut)
		if code != 0 {
			t.Fatalf("sensor com -max-output-bytes e -verbose-output falhou com exitCode = %d, stderr: %s", code, errOut.String())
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
			t.Fatalf("stdout não é JSON válido: %v (raw: %s)", err, out.String())
		}
		if !parsed.OK || parsed.Overall != "PASS" {
			t.Errorf("parsed.Overall = %q, parsed.OK = %v, quer PASS/true", parsed.Overall, parsed.OK)
		}

		foundTruncated := false
		for _, s := range parsed.Sensors {
			if s.Name == "test" && s.Truncated && s.OmittedBytes > 0 {
				foundTruncated = true
				break
			}
		}
		if !foundTruncated {
			t.Errorf("esperava sensor 'test' truncado com -max-output-bytes 32; obtido: %+v", parsed.Sensors)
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
			t.Errorf("module list falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "release-ops") || !strings.Contains(out, "data-model") {
			t.Errorf("module list não listou módulos esperados. Saída:\n%s", out)
		}
		// Deve indicar que release-ops está ativo
		if !strings.Contains(strings.ToLower(out), "ativo") && !strings.Contains(strings.ToLower(out), "enabled") {
			t.Errorf("module list não indicou status de ativação. Saída:\n%s", out)
		}
	})

	// 2. pipeline-ai module enable <modulo>
	t.Run("module enable valido", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "enable", "data-model", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module enable falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			EnabledModules []string `json:"enabled_modules"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("JSON corrompido após enable: %v", err)
		}
		found := false
		for _, m := range parsed.EnabledModules {
			if m == "data-model" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("módulo data-model não foi persistido em enabled_modules: %v", parsed.EnabledModules)
		}
	})

	// 3. pipeline-ai module disable <modulo>
	t.Run("module disable valido", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "disable", "release-ops", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module disable falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			EnabledModules []string `json:"enabled_modules"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("JSON corrompido após disable: %v", err)
		}
		for _, m := range parsed.EnabledModules {
			if m == "release-ops" {
				t.Errorf("módulo release-ops ainda consta em enabled_modules após disable")
			}
		}
	})

	// 4. pipeline-ai module enable <modulo-invalido>
	t.Run("module enable invalido", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "enable", "modulo-inexistente", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("module enable com módulo inválido deveria falhar, obteve exitCode 0")
		}
		errStr := strings.ToLower(stderr.String())
		if !strings.Contains(errStr, "inválido") && !strings.Contains(errStr, "invalido") && !strings.Contains(errStr, "desconhecido") {
			t.Errorf("stderr esperava mensagem sobre módulo inválido, obteve: %s", stderr.String())
		}
	})

	// 5. subcomandos inválidos ou argumentos ausentes
	t.Run("subcomandos invalidos", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module"}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("pipeline-ai module sem argumentos deveria falhar")
		}

		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"module", "enable", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("module enable sem nome do módulo deveria falhar")
		}

		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"module", "comando-invalido"}, &stdout, &stderr)
		if exitCode == 0 {
			t.Errorf("module com comando inválido deveria falhar")
		}
	})
}

func TestCLIRunCommand(t *testing.T) {
	tmpDir := t.TempDir()

	writeMainFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir falhou: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write falhou: %v", err)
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

	// Abre delivery e cria report válido
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"delivery", "open", "DEL-017", "-task", "TASK-017", "-dir", tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(delivery open) falhou: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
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

# Contexto

Contexto.

# Escopo

Escopo.

# Implementação

Implementação.

# Testes

=== RUN   TestAdd
--- PASS: TestAdd (0.00s)
PASS
ok  	cli_run_test	0.001s

# Code Review

Aprovado sem ressalvas.

# Final Checklist

- [x] Item 1
`
	writeMainFile(filepath.Join(tmpDir, "docs-ai", "deliveries", "DEL-017", "report.md"), reportContent)
	writeMainFile(filepath.Join(tmpDir, "docs-ai", "deliveries", "INDEX.md"), "| DEL-017 | TASK-017 | Pipeline Runner | ready |\n")

	t.Run("modo textual padrao", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-no-git"}, &out, &errOut)
		if code != 0 {
			t.Errorf("run textual retornou exitCode = %d, esperado 0. stderr: %s", code, errOut.String())
		}
		outStr := out.String()
		if !strings.Contains(strings.ToLower(outStr), "doctor") || !strings.Contains(strings.ToLower(outStr), "sensor") {
			t.Errorf("saída textual não contém steps esperados:\n%s", outStr)
		}
	})

	t.Run("modo json estruturado", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-no-git", "-json"}, &out, &errOut)
		if code != 0 {
			t.Errorf("run -json retornou exitCode = %d, esperado 0. stderr: %s", code, errOut.String())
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
			t.Fatalf("saída não é JSON válido: %v; saída:\n%s", err, out.String())
		}
		if parsed.Overall != "PASS" || !parsed.OK {
			t.Errorf("overall = %q, ok = %v, esperado PASS/true", parsed.Overall, parsed.OK)
		}
		if len(parsed.Steps) == 0 {
			t.Errorf("steps vazio no JSON de saída")
		}
	})

	t.Run("flags -dir, -no-git e -delivery explicita", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-delivery", "DEL-017", "-no-git", "-json"}, &out, &errOut)
		if code != 0 {
			t.Errorf("run com flag -delivery retornou exitCode = %d, esperado 0. stderr: %s", code, errOut.String())
		}
		var parsed struct {
			DeliveryID string `json:"delivery_id"`
			Overall    string `json:"overall"`
			OK         bool   `json:"ok"`
		}
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		if parsed.DeliveryID != "DEL-017" {
			t.Errorf("DeliveryID = %q, esperado %q", parsed.DeliveryID, "DEL-017")
		}
	})

	t.Run("flag -max-output-bytes no run", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := run([]string{"run", "-dir", tmpDir, "-delivery", "DEL-017", "-no-git", "-max-output-bytes", "256", "-json"}, &out, &errOut)
		if code != 0 {
			t.Fatalf("run com -max-output-bytes retornou exitCode = %d, esperado 0. stderr: %s", code, errOut.String())
		}
	})
}

func TestCLIHandOffValidate(t *testing.T) {
	tmpDir := t.TempDir()

	validHandoff := `DE: architecture-guardrails
PARA: test-writer
DELIVERY_ID: DEL-018
TASK_CODE: TASK-018
STATUS: ok
ESCOPO: internal/handoff, cmd/pipeline-ai, internal/mcp
ARQUIVOS: internal/handoff/handoff.go, internal/handoff/handoff_test.go
CONFIRMADO: go test ./... executado com sucesso e 100% dos testes passando
ASSUNCOES: nenhuma
RISCOS: nenhum
SINAIS:
  SECURITY: nao
  SUPPLY_CHAIN: nao
  MIGRATION: nao
  PERFORMANCE: nao
PROXIMO: test-writer
MOTIVO: implementacao TDD
`
	validFile := filepath.Join(tmpDir, "valid_handoff.txt")
	if err := os.WriteFile(validFile, []byte(validHandoff), 0o644); err != nil {
		t.Fatalf("falha ao criar arquivo de handoff valido: %v", err)
	}

	invalidHandoff := `DE: dev-implementation
PARA: qa-validation
DELIVERY_ID: DEL-018
STATUS: status-invalido
CONFIRMADO: Verifiquei e está ok
PROXIMO: qa-validation
MOTIVO: teste
`
	invalidFile := filepath.Join(tmpDir, "invalid_handoff.txt")
	if err := os.WriteFile(invalidFile, []byte(invalidHandoff), 0o644); err != nil {
		t.Fatalf("falha ao criar arquivo de handoff invalido: %v", err)
	}

	t.Run("handoff valido via arquivo", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", validFile}, &stdout, &stderr)
		if code != 0 {
			t.Errorf("handoff validate retornou exitCode = %d, esperado 0; stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Válido") && !strings.Contains(strings.ToLower(stdout.String()), "ok") {
			t.Errorf("saida de handoff validate nao contem confirmacao de validade:\n%s", stdout.String())
		}
	})

	t.Run("handoff valido com saida json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", "-json", validFile}, &stdout, &stderr)
		if code != 0 {
			t.Errorf("handoff validate -json retornou exitCode = %d, esperado 0; stderr:\n%s", code, stderr.String())
		}

		var res struct {
			Valid    bool           `json:"valid"`
			Errors   []string       `json:"errors"`
			Warnings []string       `json:"warnings"`
			Handoff  map[string]any `json:"handoff"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("saida nao e JSON de ValidationResult valido: %v; raw:\n%s", err, stdout.String())
		}
		if !res.Valid {
			t.Errorf("res.Valid = false no json para handoff valido, erros: %v", res.Errors)
		}
	})

	t.Run("handoff invalido gera exit code 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", invalidFile}, &stdout, &stderr)
		if code != 1 {
			t.Errorf("handoff validate com handoff invalido retornou exitCode = %d, esperado 1", code)
		}
	})

	t.Run("arquivo inexistente gera erro", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", filepath.Join(tmpDir, "inexistente.txt")}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("esperava erro para arquivo inexistente, obteve 0")
		}
	})

	t.Run("handoff inline com barra no escopo valida com sucesso", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"handoff", "validate", validHandoff}, &stdout, &stderr)
		if code != 0 {
			t.Errorf("handoff validate inline retornou exitCode = %d, esperado 0; stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Válido") && !strings.Contains(strings.ToLower(stdout.String()), "ok") {
			t.Errorf("saida de handoff validate inline nao contem confirmacao de validade:\n%s", stdout.String())
		}
	})
}

func TestCLIMetricsCommand(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("metrics summary em workspace vazio", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "summary", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics summary falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "Deployment Frequency") {
			t.Errorf("saída esperada contendo 'Deployment Frequency', obteve:\n%s", out)
		}
		for _, expected := range []string{
			"Sensor Semântico (Jev):",
			"Total de Avaliações",
			"Taxa de Aprovação",
			"Confiança Média",
			"Por Modo:",
		} {
			if !strings.Contains(out, expected) {
				t.Errorf("metrics summary não contém %q; saída:\n%s", expected, out)
			}
		}
	})

	t.Run("metrics summary com flag -json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "summary", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics summary -json falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		var dora map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &dora); err != nil {
			t.Fatalf("saída não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if _, ok := dora["deployment_frequency"]; !ok {
			t.Errorf("campo deployment_frequency ausente no JSON: %v", dora)
		}
		if _, ok := dora["semantic"]; !ok {
			t.Errorf("campo semantic ausente no JSON de metrics summary: %v", dora)
		}
	})

	t.Run("metrics list", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "list", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics list falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Entregas registradas") {
			t.Errorf("saída esperada contendo 'Entregas registradas', obteve:\n%s", stdout.String())
		}
	})

	t.Run("metrics list com flag -json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"metrics", "list", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("metrics list -json falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		var data map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &data); err != nil {
			t.Fatalf("saída não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if _, ok := data["version"]; !ok {
			t.Errorf("campo version ausente no JSON: %v", data)
		}
	})
}

func TestCLIDashboard(t *testing.T) {
	tmpDir := t.TempDir()

	// Configura ambiente mínimo com INDEX.md
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatalf("falha ao criar docs-ai/deliveries: %v", err)
	}
	indexContent := "| ID | Task | Título | Tipo | Data | Status |\n|---|---|---|---|---|---|\n| DEL-001 | TASK-001 | Teste Dashboard | feat | 2026-10-28 | merged |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(indexContent), 0644); err != nil {
		t.Fatalf("falha ao criar INDEX.md: %v", err)
	}

	t.Run("dashboard saída padrão stdout", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"dashboard", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("dashboard falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "<!DOCTYPE html>") && !strings.Contains(out, "<html") {
			t.Errorf("saída esperada contendo HTML, obteve:\n%s", out)
		}
	})

	t.Run("dashboard com flag -output", func(t *testing.T) {
		outFile := filepath.Join(tmpDir, "relatorio-dashboard.html")
		var stdout, stderr bytes.Buffer
		code := run([]string{"dashboard", "-dir", tmpDir, "-output", outFile}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("dashboard -output falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		content, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("falha ao ler arquivo gerado %s: %v", outFile, err)
		}
		if !strings.Contains(string(content), "<html") {
			t.Errorf("arquivo gerado não contém tags html: %s", string(content))
		}
	})

	t.Run("dashboard com diretório inválido para -output", func(t *testing.T) {
		invalidOutput := filepath.Join(tmpDir, "inexistente", "sub", "dashboard.html")
		var stdout, stderr bytes.Buffer
		code := run([]string{"dashboard", "-dir", tmpDir, "-output", invalidOutput}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("esperava código de erro para caminho inválido de saída, obteve 0")
		}
	})
}

func TestCLIPluginCommand(t *testing.T) {
	// Configura mock de bundle válido completo em tempDir
	bundleDir := t.TempDir()
	manifestJSON := `{
		"name": "pipeline-ai",
		"description": "Governança determinística de esteiras com múltiplos agentes em IA",
		"displayName": "Pipeline AI",
		"version": "0.9.0",
		"suggestedPrompts": ["Triage", "Delivery"],
		"repository": "https://github.com/rodrigodosanjosoliveira/pipeline-ai"
	}`
	if err := os.WriteFile(filepath.Join(bundleDir, "plugin.json"), []byte(manifestJSON), 0644); err != nil {
		t.Fatalf("falha ao criar plugin.json: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(bundleDir, "rules"), 0755); err != nil {
		t.Fatalf("falha ao criar pasta rules: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "rules", "AGENTS.md"), []byte("# Regras\n"), 0644); err != nil {
		t.Fatalf("falha ao criar rules/AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "mcp_config.json"), []byte(`{"mcpServers":{}}`), 0644); err != nil {
		t.Fatalf("falha ao criar mcp_config.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "hooks.json"), []byte(`{"hooks":{}}`), 0644); err != nil {
		t.Fatalf("falha ao criar hooks.json: %v", err)
	}
	skillDir := filepath.Join(bundleDir, "skills", "pm-triage")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatalf("falha ao criar pasta skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: pm-triage\n---\n"), 0644); err != nil {
		t.Fatalf("falha ao criar SKILL.md: %v", err)
	}

	t.Run("plugin verify em bundle válido", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "verify", "-dir", bundleDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("plugin verify falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		if !strings.Contains(strings.ToLower(stdout.String()), "válido") && !strings.Contains(strings.ToLower(stdout.String()), "ok") {
			t.Errorf("saída esperada confirmando bundle válido, obteve:\n%s", stdout.String())
		}
	})

	t.Run("plugin verify em bundle com arquivo faltando", func(t *testing.T) {
		invalidBundle := t.TempDir()
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "verify", "-dir", invalidBundle}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("plugin verify deveria falhar em diretório vazio sem arquivos de bundle")
		}
	})

	t.Run("plugin install com target válido", func(t *testing.T) {
		targetDir := filepath.Join(t.TempDir(), "installed")
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "install", "-dir", bundleDir, "-target", targetDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("plugin install falhou: code=%d, stderr:\n%s", code, stderr.String())
		}
		if _, err := os.Stat(filepath.Join(targetDir, "plugin.json")); err != nil {
			t.Fatalf("plugin.json não encontrado no diretório de destino: %v", err)
		}
	})

	t.Run("plugin install sem flag -target", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "install", "-dir", bundleDir}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("plugin install sem -target deveria retornar erro, obteve code=0")
		}
	})

	t.Run("plugin subcomando desconhecido", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"plugin", "inexistente"}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("subcomando desconhecido de plugin deveria retornar erro")
		}
	})
}

func TestCLIEval(t *testing.T) {
	t.Run("eval sem argumentos", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"eval"}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("eval sem argumentos deveria falhar com código != 0")
		}
		out := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(out), "state") && !strings.Contains(strings.ToLower(out), "uso") && !strings.Contains(strings.ToLower(out), "obrigatório") {
			t.Errorf("esperada mensagem de erro de parâmetros, obteve: %s", out)
		}
	})

	t.Run("eval com state ou question vazios", func(t *testing.T) {
		tests := []struct {
			name string
			args []string
		}{
			{name: "state vazio", args: []string{"eval", "-state", "", "-question", "ok?"}},
			{name: "question vazia", args: []string{"eval", "-state", "algo", "-question", ""}},
			{name: "ambos vazios", args: []string{"eval", "-state", "", "-question", ""}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code := run(tt.args, &stdout, &stderr)
				if code == 0 {
					t.Errorf("esperava código != 0 para parâmetros inválidos em %s", tt.name)
				}
			})
		}
	})

	t.Run("eval quando sensor nao configurado", func(t *testing.T) {
		t.Setenv("PIPELINE_SEMANTIC_ENDPOINT", "")
		t.Setenv("PIPELINE_SEMANTIC_API_KEY", "")
		t.Setenv("JEV_ENDPOINT", "")
		t.Setenv("JEV_API_KEY", "")

		var stdout, stderr bytes.Buffer
		code := run([]string{"eval", "-state", "var a = 1", "-question", "tem segredos?"}, &stdout, &stderr)
		if code == 0 {
			t.Errorf("esperava código != 0 quando sensor não configurado")
		}
		out := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(out), "configur") && !strings.Contains(strings.ToLower(out), "endpoint") {
			t.Errorf("esperava mensagem indicando que o sensor não está configurado, obteve: %s", out)
		}
	})

	t.Run("eval com mock server HTTP sucesso e saida formatada", func(t *testing.T) {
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
				"reason": "Código sem credenciais hardcoded e bem estruturado.",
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
			"-question", "Há credenciais expostas?",
			"-threshold", "0.8",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval falhou com código %d, stderr: %s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "true") && !strings.Contains(strings.ToLower(out), "sim") && !strings.Contains(strings.ToLower(out), "decisão") {
			t.Errorf("saída formatada não contém indicação da decisão: %s", out)
		}
		if !strings.Contains(out, "0.96") && !strings.Contains(out, "96%") {
			t.Errorf("saída formatada não contém confiança: %s", out)
		}
		if !strings.Contains(out, "Código sem credenciais hardcoded") {
			t.Errorf("saída formatada não contém justificativa: %s", out)
		}
	})

	t.Run("eval com flag -json", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"decision": false,
				"confidence": 0.88,
				"reason": "Encontrada vulnerabilidade potencial.",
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
			"-question", "Código seguro?",
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -json falhou com código %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Decision   bool    `json:"decision"`
			Confidence float64 `json:"confidence"`
			Reason     string  `json:"reason"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("saída com -json não é JSON válido: %v; saída: %s", err, stdout.String())
		}
		if res.Decision != false {
			t.Errorf("res.Decision esperada false, obteve %v", res.Decision)
		}
		if res.Confidence != 0.88 {
			t.Errorf("res.Confidence esperada 0.88, obteve %v", res.Confidence)
		}
		if res.Reason != "Encontrada vulnerabilidade potencial." {
			t.Errorf("res.Reason esperada 'Encontrada vulnerabilidade potencial.', obteve %q", res.Reason)
		}
	})

	t.Run("eval com -state apontando para arquivo no disco", func(t *testing.T) {
		tmpDir := t.TempDir()
		stateFile := filepath.Join(tmpDir, "state.txt")
		stateContent := "conteúdo lido a partir do arquivo para teste de sensoriamento"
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
			"-question", "conteúdo válido?",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval com arquivo falhou: código %d, stderr: %s", code, stderr.String())
		}
		if !strings.Contains(receivedBody.String(), stateContent) {
			t.Errorf("o servidor mock não recebeu o conteúdo lido do arquivo; payload: %s", receivedBody.String())
		}
	})

	t.Run("eval seguranca SEC-01 token redaction em caso de erro", func(t *testing.T) {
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
			t.Errorf("esperava código de erro para servidor com 500")
		}
		combined := stdout.String() + stderr.String()
		if strings.Contains(combined, secretToken) {
			t.Fatalf("SEC-01 violação: token secreto refletido na saída:\n%s", combined)
		}
	})

	t.Run("eval seguranca SEC-02 limitacao de tamanho do state max 512KB", func(t *testing.T) {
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
			"-question", "muito grande?",
		}
		code := run(args, &stdout, &stderr)
		if code == 0 {
			t.Errorf("SEC-02: esperava erro ao ler state que excede 512KB")
		}
		combined := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(combined), "tamanho") && !strings.Contains(strings.ToLower(combined), "limite") && !strings.Contains(strings.ToLower(combined), "large") && !strings.Contains(strings.ToLower(combined), "512") {
			t.Errorf("SEC-02: esperava mensagem indicando limite de tamanho do state excedido, obteve: %s", combined)
		}
	})

	t.Run("eval seguranca SEC-03 timeout mandatorio via context", func(t *testing.T) {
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
			"-state", "teste",
			"-question", "timeout?",
			"-timeout", "50ms",
		}
		code := run(args, &stdout, &stderr)
		if code == 0 {
			t.Errorf("SEC-03: esperava código de erro por timeout")
		}
		combined := stdout.String() + stderr.String()
		if !strings.Contains(strings.ToLower(combined), "timeout") && !strings.Contains(strings.ToLower(combined), "context") && !strings.Contains(strings.ToLower(combined), "deadline") {
			t.Errorf("SEC-03: esperava menção a timeout ou cancelamento, obteve: %s", combined)
		}
	})

	t.Run("eval -mode choice com -choices valido e invalido", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"selected": "bugfix",
				"confidence": 0.91,
				"options": {"feature": 0.05, "bugfix": 0.91, "refactor": 0.04},
				"reason": "Corrige falha de ponteiro nulo",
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
			"-question", "Qual o tipo da mudança?",
			"-dir", tmpDir,
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -mode choice falhou com código %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Selected   string  `json:"selected"`
			Confidence float64 `json:"confidence"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("saída JSON inválida para choice: %v; raw: %s", err, stdout.String())
		}
		if res.Selected != "bugfix" {
			t.Errorf("Selected = %q, esperado \"bugfix\"", res.Selected)
		}

		// Erro quando -choices tem menos de 2 opções
		stdout.Reset()
		stderr.Reset()
		badArgs := []string{
			"eval",
			"-endpoint", mockServer.URL,
			"-api-key", "test-token",
			"-mode", "choice",
			"-choices", "apenas_uma",
			"-state", "if ptr == nil { return }",
			"-question", "Qual o tipo da mudança?",
		}
		if code := run(badArgs, &stdout, &stderr); code == 0 {
			t.Errorf("esperava erro quando -choices possui menos de 2 opções")
		}
	})

	t.Run("eval -mode score com -max-score", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"score": 9.0,
				"max_score": 10.0,
				"reason": "Excelente cobertura de testes",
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
			"-question", "Qual a nota da suíte?",
			"-dir", tmpDir,
			"-json",
		}
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("eval -mode score falhou com código %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Score    float64 `json:"score"`
			MaxScore float64 `json:"max_score"`
			Reason   string  `json:"reason"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("saída JSON inválida para score: %v; raw: %s", err, stdout.String())
		}
		if res.Score != 9.0 || res.MaxScore != 10.0 {
			t.Errorf("Score/MaxScore = %v/%v, esperado 9.0/10.0", res.Score, res.MaxScore)
		}
	})
}

func TestRunDebt(t *testing.T) {
	tmpDir := t.TempDir()
	srcFile := filepath.Join(tmpDir, "service.go")
	srcContent := `package service

// shortcut: armazenamento em memória | upgrade: quando exceder 10k registros
func Save() {}
`
	if err := os.WriteFile(srcFile, []byte(srcContent), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("saida textual padrao", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"debt", "-dir", tmpDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run(debt) exitCode = %d, esperado 0; stderr: %s", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{"service.go", "armazenamento em memória", "quando exceder 10k registros"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout de debt não contém %q; saída:\n%s", want, out)
			}
		}
	})

	t.Run("saida json estruturada", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"debt", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run(debt -json) exitCode = %d, esperado 0; stderr: %s", code, stderr.String())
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
			t.Fatalf("saída JSON inválida em debt -json: %v; raw: %s", err, stdout.String())
		}
		if summary.Total != 1 || len(summary.Items) != 1 {
			t.Fatalf("summary.Total = %d, len(Items) = %d, esperado 1/1", summary.Total, len(summary.Items))
		}
		if summary.Items[0].File != "service.go" || summary.Items[0].Limit != "armazenamento em memória" {
			t.Errorf("Item[0] inesperado: %+v", summary.Items[0])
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
			"reason": "Código enxuto sem abstrações especulativas.",
			"latency_ms": 12
		}`))
	}))
	defer mockServer.Close()

	t.Run("preset yagni sem passar -question", func(t *testing.T) {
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
			t.Fatalf("eval -preset yagni falhou com código %d, stderr: %s", code, stderr.String())
		}
		var res struct {
			Decision   bool    `json:"decision"`
			Confidence float64 `json:"confidence"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("JSON inválido: %v; raw: %s", err, stdout.String())
		}
		if !res.Decision {
			t.Errorf("esperava Decision=true, obteve false")
		}
		if !strings.Contains(strings.ToLower(receivedBody.String()), "yagni") {
			t.Errorf("payload enviado ao sensor não contém pergunta YAGNI: %s", receivedBody.String())
		}
	})

	t.Run("preset desconhecido retorna erro", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"eval",
			"-preset", "preset-invalido",
			"-state", "package p",
			"-endpoint", mockServer.URL,
			"-api-key", "test-key",
		}
		if code := run(args, &stdout, &stderr); code == 0 {
			t.Errorf("esperava erro ao passar preset inválido")
		}
	})
}

func TestExtractAgentModeAndIsTTY(t *testing.T) {
	t.Run("flag -agent ativa agentMode", func(t *testing.T) {
		mode, filtered := extractAgentMode([]string{"-agent", "version"})
		if !mode {
			t.Errorf("esperava agentMode=true com flag -agent")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("flag --agent ativa agentMode", func(t *testing.T) {
		mode, filtered := extractAgentMode([]string{"--agent", "doctor"})
		if !mode {
			t.Errorf("esperava agentMode=true com flag --agent")
		}
		if len(filtered) != 1 || filtered[0] != "doctor" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("flag -no-agent sobrescreve env", func(t *testing.T) {
		t.Setenv("PIPELINE_AGENT_MODE", "1")
		mode, filtered := extractAgentMode([]string{"doctor", "-no-agent"})
		if mode {
			t.Errorf("esperava agentMode=false com flag -no-agent")
		}
		if len(filtered) != 1 || filtered[0] != "doctor" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("flag --no-agent sobrescreve env", func(t *testing.T) {
		t.Setenv("AI_AGENT", "true")
		mode, filtered := extractAgentMode([]string{"module", "list", "--no-agent"})
		if mode {
			t.Errorf("esperava agentMode=false com flag --no-agent")
		}
		if len(filtered) != 2 || filtered[0] != "module" || filtered[1] != "list" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("env PIPELINE_AGENT_MODE=1 ativa agentMode", func(t *testing.T) {
		t.Setenv("PIPELINE_AGENT_MODE", "1")
		mode, filtered := extractAgentMode([]string{"version"})
		if !mode {
			t.Errorf("esperava agentMode=true com PIPELINE_AGENT_MODE=1")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("env AI_AGENT=1 ativa agentMode", func(t *testing.T) {
		t.Setenv("AI_AGENT", "1")
		mode, filtered := extractAgentMode([]string{"version"})
		if !mode {
			t.Errorf("esperava agentMode=true com AI_AGENT=1")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("env PIPELINE_AGENT_MODE=0 desativa agentMode", func(t *testing.T) {
		t.Setenv("PIPELINE_AGENT_MODE", "0")
		mode, filtered := extractAgentMode([]string{"version"})
		if mode {
			t.Errorf("esperava agentMode=false com PIPELINE_AGENT_MODE=0")
		}
		if len(filtered) != 1 || filtered[0] != "version" {
			t.Errorf("filtered inesperado: %v", filtered)
		}
	})

	t.Run("isTTY com buffers e readers", func(t *testing.T) {
		if isTTY(&bytes.Buffer{}) {
			t.Errorf("esperava isTTY(&bytes.Buffer{}) == false")
		}
		if isTTY(strings.NewReader("x")) {
			t.Errorf("esperava isTTY(strings.NewReader(\"x\")) == false")
		}
		if isTTY(nil) {
			t.Errorf("esperava isTTY(nil) == false")
		}
		if isTTY(io.Discard) {
			t.Errorf("esperava isTTY(io.Discard) == false")
		}
	})
}

func TestCLIAgentModeAndJSONSubcommands(t *testing.T) {
	t.Run("version -json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"version", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("version -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if res.Name != "pipeline-ai" || res.Version != version {
			t.Errorf("resposta inesperada: %+v (esperava name=pipeline-ai e version=%s)", res, version)
		}
	})

	t.Run("-agent version emite JSON automaticamente", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"-agent", "version"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("-agent version falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if res.Name != "pipeline-ai" || res.Version != version {
			t.Errorf("resposta inesperada: %+v", res)
		}
	})

	t.Run("delivery status -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfg := `{"version": 1, "project_type": "api", "protected_paths": ["internal/"]}`
		if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
			t.Fatal(err)
		}

		// Sem delivery ativa
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"delivery", "status", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("delivery status -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var st struct {
			Active     bool   `json:"active"`
			Expired    bool   `json:"expired"`
			DeliveryID string `json:"delivery_id"`
			TaskCode   string `json:"task_code"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if st.Active {
			t.Errorf("esperava active=false sem delivery aberta, obteve: %+v", st)
		}

		// Abre delivery DEL-038
		stdout.Reset()
		stderr.Reset()
		openCode := run([]string{"delivery", "open", "DEL-038", "-task", "T-038", "-dir", tmpDir}, &stdout, &stderr)
		if openCode != 0 {
			t.Fatalf("falha ao abrir delivery: %s", stderr.String())
		}

		// Com delivery ativa
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"delivery", "status", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("delivery status -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var stActive struct {
			Active     bool   `json:"active"`
			Expired    bool   `json:"expired"`
			DeliveryID string `json:"delivery_id"`
			TaskCode   string `json:"task_code"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &stActive); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if !stActive.Active || stActive.DeliveryID != "DEL-038" || stActive.TaskCode != "T-038" {
			t.Errorf("dados de delivery ativa inesperados: %+v", stActive)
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
			t.Fatalf("module list -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Modules []struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			} `json:"modules"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if len(res.Modules) == 0 {
			t.Fatalf("nenhum módulo retornado no JSON: %+v", res)
		}
		foundReleaseOps := false
		foundDataModel := false
		for _, m := range res.Modules {
			if m.Name == "release-ops" {
				foundReleaseOps = true
				if !m.Enabled {
					t.Errorf("esperava release-ops enabled=true")
				}
			}
			if m.Name == "data-model" {
				foundDataModel = true
				if m.Enabled {
					t.Errorf("esperava data-model enabled=false")
				}
			}
		}
		if !foundReleaseOps || !foundDataModel {
			t.Errorf("módulos esperados não encontrados na resposta JSON: %+v", res.Modules)
		}
	})

	t.Run("plugin verify e install -json", func(t *testing.T) {
		// plugin verify
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"plugin", "verify", "-dir", "plugin", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("plugin verify -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var verifyRes struct {
			OK      bool   `json:"ok"`
			Dir     string `json:"dir"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &verifyRes); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if !verifyRes.OK {
			t.Errorf("esperava plugin verify ok=true, obteve: %+v", verifyRes)
		}

		// plugin install
		targetDir := filepath.Join(t.TempDir(), "installed-plugin")
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"plugin", "install", "-src", "plugin", "-target", targetDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("plugin install -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var installRes struct {
			OK      bool   `json:"ok"`
			Dir     string `json:"dir"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &installRes); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if !installRes.OK {
			t.Errorf("esperava plugin install ok=true, obteve: %+v", installRes)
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
			t.Fatalf("falha ao preparar projeto para sync: %s", initErr.String())
		}

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sync", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("sync -json falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var syncRes struct {
			OK      bool   `json:"ok"`
			Dir     string `json:"dir"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &syncRes); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if !syncRes.OK {
			t.Errorf("esperava sync ok=true, obteve: %+v", syncRes)
		}
	})

	t.Run("PIPELINE_AGENT_MODE=1 emite JSON automaticamente e -no-agent restaura texto", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfg := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"]}`
		if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
			t.Fatal(err)
		}

		t.Setenv("PIPELINE_AGENT_MODE", "1")

		// 1. Sem passar -json, deve emitir JSON porque agentMode == true
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"module", "list", "-dir", tmpDir}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module list falhou com agent mode ativo: exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			Modules []struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			} `json:"modules"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("saída com PIPELINE_AGENT_MODE=1 deveria ser JSON válido, mas falhou: %v; raw:\n%s", err, stdout.String())
		}

		// 2. Com -no-agent, força modo texto humano
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"module", "list", "-dir", tmpDir, "-no-agent"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("module list com -no-agent falhou: exitCode = %d, stderr: %s", exitCode, stderr.String())
		}
		outText := stdout.String()
		if !strings.Contains(outText, "Módulos opcionais do pipeline-ai:") {
			t.Errorf("saída com -no-agent deveria ser texto humano, mas foi:\n%s", outText)
		}
		if strings.HasPrefix(strings.TrimSpace(outText), "{") {
			t.Errorf("saída com -no-agent não deveria começar com JSON: %s", outText)
		}
	})
}

func TestCLIInitNonInteractiveHardening(t *testing.T) {
	t.Run("init sem -name e stdin não-TTY falha imediatamente com dica de uso", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		stdin := strings.NewReader("")

		exitCode := runWithStdin([]string{"init", "-dir", tmpDir, "-no-git"}, stdin, &stdout, &stderr)
		if exitCode != 1 {
			t.Fatalf("esperava exitCode = 1 para init sem -name em stdin não-TTY, obteve %d", exitCode)
		}
		errOut := stderr.String()
		if !strings.Contains(strings.ToLower(errOut), "-name") && !strings.Contains(strings.ToLower(errOut), "nome") {
			t.Errorf("stderr deveria conter dica sobre flag -name; saída:\n%s", errOut)
		}
	})

	t.Run("init sem -name com flag -json falha emitindo JSON com ok false e hint", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		stdin := strings.NewReader("")

		exitCode := runWithStdin([]string{"init", "-dir", tmpDir, "-no-git", "-json"}, stdin, &stdout, &stderr)
		if exitCode != 1 {
			t.Fatalf("esperava exitCode = 1, obteve %d. Stderr: %s", exitCode, stderr.String())
		}
		var res struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
			Hint  string `json:"hint"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout não é JSON válido: %v; raw:\n%s", err, stdout.String())
		}
		if res.OK {
			t.Errorf("esperava ok=false no JSON, obteve: %+v", res)
		}
		if res.Error == "" {
			t.Errorf("esperava campo error preenchido no JSON: %+v", res)
		}
		if !strings.Contains(strings.ToLower(res.Hint), "-name") {
			t.Errorf("esperava hint mencionando -name, obteve: %q", res.Hint)
		}
	})

	t.Run("init com -name e -non-interactive aplica defaults desktop e postgres sem bloquear", func(t *testing.T) {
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
			t.Fatalf("init -non-interactive falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		// Valida que defaults foram aplicados
		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf("arquivo .pipeline-ai.json não encontrado: %v", err)
		}
		var cfg struct {
			ProjectType string `json:"project_type"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatalf("erro ao decodificar .pipeline-ai.json: %v", err)
		}
		if cfg.ProjectType != "desktop" {
			t.Errorf("esperava default project_type=desktop, obteve: %s", cfg.ProjectType)
		}

		agentsPath := filepath.Join(tmpDir, "AGENTS.md")
		agentsData, err := os.ReadFile(agentsPath)
		if err != nil {
			t.Fatalf("arquivo AGENTS.md não encontrado: %v", err)
		}
		if !strings.Contains(string(agentsData), "PostgreSQL") {
			t.Errorf("esperava default de banco PostgreSQL no AGENTS.md, obteve:\n%s", string(agentsData))
		}
	})

	t.Run("init sob agentMode ativo aplica defaults automaticamente sem flag explicita", func(t *testing.T) {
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
			t.Fatalf("init sob agentMode falhou com exitCode = %d, stderr: %s", exitCode, stderr.String())
		}

		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf("arquivo .pipeline-ai.json não encontrado: %v", err)
		}
		if !strings.Contains(string(data), "desktop") {
			t.Errorf("esperava default desktop no .pipeline-ai.json")
		}
	})
}

func TestCLIEvalGeminiProvider(t *testing.T) {
	apiKey := "gem-cli-secret-999"

	t.Run("eval com provider gemini, api key via GEMINI_API_KEY e thinkingLevel low", func(t *testing.T) {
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
			t.Fatalf("run(eval -provider gemini) falhou: exitCode=%d, stderr:\n%s", exitCode, stderr.String())
		}

		if capturedReq.Header.Get("x-goog-api-key") != apiKey {
			t.Errorf("Header x-goog-api-key = %q, esperado %q", capturedReq.Header.Get("x-goog-api-key"), apiKey)
		}
		if auth := capturedReq.Header.Get("Authorization"); auth != "" {
			t.Errorf("Header Authorization não deve ser enviado no provider gemini, obteve %q", auth)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("Body enviado ao mock não é JSON: %v, raw: %s", err, string(capturedBody))
		}
		genCfg, ok := payload["generationConfig"].(map[string]any)
		if !ok {
			t.Fatalf("generationConfig ausente no payload: %s", string(capturedBody))
		}
		thinkingCfg, ok := genCfg["thinkingConfig"].(map[string]any)
		if !ok || thinkingCfg["thinkingLevel"] != "low" {
			t.Errorf("thinkingConfig.thinkingLevel esperado 'low', obteve: %v", thinkingCfg)
		}

		var res struct {
			Decision   bool    `json:"decision"`
			Confidence float64 `json:"confidence"`
			Reason     string  `json:"reason"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout não é JSON válido: %v, out: %s", err, stdout.String())
		}
		if !res.Decision {
			t.Errorf("esperava decision=true, obteve false")
		}
	})

	t.Run("eval seguranca: erro do provider gemini nao expoe GEMINI_API_KEY", func(t *testing.T) {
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
			t.Errorf("esperava exitCode != 0 para servidor retornando 500")
		}

		combined := stdout.String() + stderr.String()
		if strings.Contains(combined, apiKey) {
			t.Fatalf("SEC-03 violação: GEMINI_API_KEY refletida na saída de erro do CLI:\n%s", combined)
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
		t.Fatalf("formato JSON inesperado para lista de itens: %s", string(raw))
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
				t.Errorf("%s não contém %q; obtidos: %v", label, w, got)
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
				name:         "sem flag schema",
				args:         []string{"eval", "-json"},
				wantMode:     false,
				wantFiltered: []string{"eval", "-json"},
			},
			{
				name:         "apenas -schema",
				args:         []string{"-schema"},
				wantMode:     true,
				wantFiltered: nil,
			},
			{
				name:         "comando com --schema",
				args:         []string{"eval", "--schema", "-json"},
				wantMode:     true,
				wantFiltered: []string{"eval", "-json"},
			},
			{
				name:         "multiplas flags schema",
				args:         []string{"-schema", "init", "--schema"},
				wantMode:     true,
				wantFiltered: []string{"init"},
			},
			{
				name:         "args vazio",
				args:         nil,
				wantMode:     false,
				wantFiltered: nil,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				gotMode, gotFiltered := extractSchemaFlag(tt.args)
				if gotMode != tt.wantMode {
					t.Errorf("extractSchemaFlag(%v) mode = %v, esperado %v", tt.args, gotMode, tt.wantMode)
				}
				if len(gotFiltered) != len(tt.wantFiltered) {
					t.Fatalf("extractSchemaFlag(%v) filtered = %v, esperado %v", tt.args, gotFiltered, tt.wantFiltered)
				}
				for i := range tt.wantFiltered {
					if gotFiltered[i] != tt.wantFiltered[i] {
						t.Errorf("filtered[%d] = %q, esperado %q", i, gotFiltered[i], tt.wantFiltered[i])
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
				t.Fatalf("run(%v) exitCode = %d, esperado 0; stderr:\n%s", inv.args, exitCode, stderr.String())
			}

			var root struct {
				Name        string          `json:"name"`
				Version     string          `json:"version"`
				GlobalFlags json.RawMessage `json:"global_flags"`
				EnvVars     json.RawMessage `json:"env_vars"`
				Commands    json.RawMessage `json:"commands"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &root); err != nil {
				t.Fatalf("stdout não é JSON válido: %v\nsaída:\n%s", err, stdout.String())
			}

			if root.Name != "pipeline-ai" {
				t.Errorf("name = %q, esperado %q", root.Name, "pipeline-ai")
			}
			if root.Version != version {
				t.Errorf("version = %q, esperado %q", root.Version, version)
			}

			globalFlags := extractNames(t, root.GlobalFlags)
			if len(globalFlags) < 3 {
				t.Errorf("global_flags len = %d, esperado >= 3 (%v)", len(globalFlags), globalFlags)
			}
			assertContainsAll(t, "global_flags", globalFlags, []string{"-agent", "-no-agent", "-schema"})

			envVars := extractNames(t, root.EnvVars)
			if len(envVars) < 3 {
				t.Errorf("env_vars len = %d, esperado >= 3 (%v)", len(envVars), envVars)
			}
			assertContainsAll(t, "env_vars", envVars, []string{"PIPELINE_AGENT_MODE", "AI_AGENT", "GEMINI_API_KEY"})

			cmds := extractNames(t, root.Commands)
			if len(cmds) < len(expectedCommands) {
				t.Errorf("commands len = %d, esperado >= %d", len(cmds), len(expectedCommands))
			}
			assertContainsAll(t, "commands", cmds, expectedCommands)
		})
	}

	t.Run("eval --schema e schema eval", func(t *testing.T) {
		for _, args := range [][]string{{"eval", "--schema"}, {"schema", "eval"}} {
			var stdout, stderr bytes.Buffer
			exitCode := run(args, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(%v) exitCode = %d, esperado 0; stderr:\n%s", args, exitCode, stderr.String())
			}

			var cmd struct {
				Name         string          `json:"name"`
				SupportsJSON bool            `json:"supports_json"`
				Flags        json.RawMessage `json:"flags"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
				t.Fatalf("run(%v) stdout não é JSON válido: %v\n%s", args, err, stdout.String())
			}
			if cmd.Name != "eval" {
				t.Errorf("run(%v) name = %q, esperado %q", args, cmd.Name, "eval")
			}
			if !cmd.SupportsJSON {
				t.Errorf("run(%v) supports_json = false, esperado true", args)
			}
			flags := extractNames(t, cmd.Flags)
			assertContainsAll(t, "eval.flags", flags, []string{
				"state", "question", "preset", "mode", "provider", "model", "thinking-level", "json",
			})
		}
	})

	t.Run("init --schema nao executa efeitos colaterais", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		args := []string{"init", "--schema", "-dir", tmpDir}
		exitCode := runWithStdin(args, strings.NewReader(""), &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("runWithStdin(%v) exitCode = %d, esperado 0; stderr:\n%s", args, exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout não é JSON válido: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "init" {
			t.Errorf("name = %q, esperado %q", cmd.Name, "init")
		}

		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
			t.Fatalf("init --schema não deve criar %s", cfgPath)
		}
	})

	t.Run("sensor --schema", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sensor", "--schema"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(sensor --schema) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name  string          `json:"name"`
			Flags json.RawMessage `json:"flags"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout não é JSON válido: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "sensor" {
			t.Errorf("name = %q, esperado %q", cmd.Name, "sensor")
		}
		flags := extractNames(t, cmd.Flags)
		assertContainsAll(t, "sensor.flags", flags, []string{"max-output-bytes", "verbose-output"})
	})

	t.Run("pipeline-ai schema comando-inexistente", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "comando-inexistente"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, esperado 1", exitCode)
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
			t.Fatalf("saída de erro não é JSON válido: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("esperava ok=false, obteve ok=true")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("esperava error não vazio")
		}
		if !strings.Contains(errResp.Hint, "pipeline-ai schema") {
			t.Errorf("hint = %q, esperado conter %q", errResp.Hint, "pipeline-ai schema")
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
			{name: "sensro sugere sensor", input: "sensro", want: "sensor"},
			{name: "sensr sugere sensor", input: "sensr", want: "sensor"},
			{name: "valdiate sugere validate", input: "valdiate", want: "validate"},
			{name: "validte sugere validate", input: "validte", want: "validate"},
			{name: "comando muito distante retorna vazio", input: "zzzzunknown", want: ""},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := suggestCommand(tt.input); got != tt.want {
					t.Errorf("suggestCommand(%q) = %q, esperado %q", tt.input, got, tt.want)
				}
			})
		}
	})

	t.Run("comando desconhecido em modo texto sugere comando proximo", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sensr"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, esperado 1", exitCode)
		}
		if !strings.Contains(stderr.String(), "sensor") {
			t.Errorf("stderr = %q, esperado conter sugestão %q", stderr.String(), "sensor")
		}
	})

	t.Run("comando desconhecido em modo -agent emite JSON estruturado", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"-agent", "sensr"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, esperado 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout não é JSON válido: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, esperado false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("error vazio")
		}
		if strings.TrimSpace(errResp.Cause) == "" {
			t.Errorf("cause vazio")
		}
		if !strings.Contains(errResp.Hint, "sensor") {
			t.Errorf("hint = %q, esperado mencionar %q", errResp.Hint, "sensor")
		}
		if strings.TrimSpace(errResp.FixCommand) == "" {
			t.Errorf("fix_command vazio")
		}
	})

	t.Run("init sem -name em modo nao-interativo com -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		exitCode := runWithStdin([]string{"init", "-non-interactive", "-json", "-dir", tmpDir}, strings.NewReader(""), &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, esperado 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout não é JSON válido: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, esperado false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("error vazio")
		}
		if strings.TrimSpace(errResp.Cause) == "" {
			t.Errorf("cause vazio")
		}
		if strings.TrimSpace(errResp.Hint) == "" {
			t.Errorf("hint vazio")
		}
		if !strings.Contains(errResp.FixCommand, "pipeline-ai init -name") {
			t.Errorf("fix_command = %q, esperado conter %q", errResp.FixCommand, "pipeline-ai init -name")
		}
	})

	t.Run("validate sem -report em diretorio sem delivery ativa", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"validate", "-json"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, esperado 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout não é JSON válido: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, esperado false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("error vazio")
		}
		if strings.TrimSpace(errResp.Cause) == "" {
			t.Errorf("cause vazio")
		}
		if strings.TrimSpace(errResp.Hint) == "" {
			t.Errorf("hint vazio")
		}
		if !strings.Contains(errResp.FixCommand, "pipeline-ai delivery open") {
			t.Errorf("fix_command = %q, esperado conter %q", errResp.FixCommand, "pipeline-ai delivery open")
		}
	})

	t.Run("eval sem credenciais com -json", func(t *testing.T) {
		t.Setenv("GEMINI_API_KEY", "")
		t.Setenv("JEV_ENDPOINT", "")
		t.Setenv("JEV_API_KEY", "")

		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"eval", "-state", "const x = 1", "-question", "is valid?", "-json"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("exitCode = %d, esperado 1", exitCode)
		}

		var errResp struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause"`
			Hint       string `json:"hint"`
			FixCommand string `json:"fix_command"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &errResp); err != nil {
			t.Fatalf("stdout não é JSON válido: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
		if errResp.OK {
			t.Errorf("ok = true, esperado false")
		}
		if strings.TrimSpace(errResp.Error) == "" {
			t.Errorf("error vazio")
		}
		if !strings.Contains(errResp.Hint, "GEMINI_API_KEY") && !strings.Contains(errResp.Hint, "JEV_ENDPOINT") {
			t.Errorf("hint = %q, esperado orientar sobre GEMINI_API_KEY ou JEV_ENDPOINT", errResp.Hint)
		}
		if !strings.Contains(errResp.FixCommand, "GEMINI_API_KEY") && !strings.Contains(errResp.FixCommand, "JEV_ENDPOINT") {
			t.Errorf("fix_command = %q, esperado orientar sobre GEMINI_API_KEY ou JEV_ENDPOINT", errResp.FixCommand)
		}
	})
}

func TestCLIRunSemanticGateFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"schema", "run"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(schema run) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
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
		t.Fatalf("stdout de schema run não é JSON válido: %v\n%s", err, stdout.String())
	}

	var found bool
	for _, f := range cmd.Flags {
		if f.Name == "semantic-gate" {
			found = true
			if f.Type != "bool" {
				t.Errorf("flag semantic-gate type = %q, esperado %q", f.Type, "bool")
			}
			if f.Default != false {
				t.Errorf("flag semantic-gate default = %v (%T), esperado false", f.Default, f.Default)
			}
			break
		}
	}
	if !found {
		t.Errorf("flag 'semantic-gate' não encontrada no schema do comando 'run': %+v", cmd.Flags)
	}
}

func TestCLIVulnFlagSchema(t *testing.T) {
	for _, cmdName := range []string{"sensor", "run"} {
		t.Run("schema "+cmdName+" expoe flag vuln", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run([]string{"schema", cmdName}, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(schema %s) exitCode = %d, esperado 0; stderr:\n%s", cmdName, exitCode, stderr.String())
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
				t.Fatalf("stdout de schema %s não é JSON válido: %v\n%s", cmdName, err, stdout.String())
			}

			var found bool
			for _, f := range cmd.Flags {
				if f.Name == "vuln" {
					found = true
					if f.Type != "bool" {
						t.Errorf("flag vuln em %s: type = %q, esperado %q", cmdName, f.Type, "bool")
					}
					if f.Default != false && f.Default != "false" {
						t.Errorf("flag vuln em %s: default = %v (%T), esperado false", cmdName, f.Default, f.Default)
					}
					break
				}
			}
			if !found {
				t.Errorf("flag 'vuln' não encontrada no schema do comando %q: %+v", cmdName, cmd.Flags)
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

	t.Run("init -dry-run -json nao cria arquivos", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"init", "-name", "app-dry", "-dir", tmpDir, "-no-git", "-dry-run", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(init -dry-run -json) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var res planJSON
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout de init -dry-run -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if !res.OK {
			t.Errorf("res.OK = false, esperado true")
		}
		if !res.DryRun {
			t.Errorf("res.DryRun = false, esperado true")
		}
		if res.Total <= 0 || len(res.Entries) == 0 {
			t.Errorf("esperava total > 0 e entries não vazio; obteve total=%d, len(entries)=%d", res.Total, len(res.Entries))
		}

		dirEntries, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatalf("os.ReadDir(%s) falhou: %v", tmpDir, err)
		}
		if len(dirEntries) != 0 {
			t.Errorf("init -dry-run criou %d itens em %s, esperado 0", len(dirEntries), tmpDir)
		}
	})

	t.Run("sync -dry-run -json nao cria arquivos", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"sync", "-dir", tmpDir, "-dry-run", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(sync -dry-run -json) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var res planJSON
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout de sync -dry-run -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if !res.OK {
			t.Errorf("res.OK = false, esperado true")
		}
		if !res.DryRun {
			t.Errorf("res.DryRun = false, esperado true")
		}
		if res.Total <= 0 || len(res.Entries) == 0 {
			t.Errorf("esperava total > 0 e entries não vazio; obteve total=%d, len(entries)=%d", res.Total, len(res.Entries))
		}

		dirEntries, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatalf("os.ReadDir(%s) falhou: %v", tmpDir, err)
		}
		if len(dirEntries) != 0 {
			t.Errorf("sync -dry-run criou %d itens em %s, esperado 0", len(dirEntries), tmpDir)
		}
	})

	t.Run("plugin install -dry-run -json nao cria diretorio destino", func(t *testing.T) {
		targetDir := filepath.Join(t.TempDir(), "plugin-target")
		srcDir := filepath.Join("..", "..", "plugin")
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"plugin", "install", "-src", srcDir, "-target", targetDir, "-dry-run", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(plugin install -dry-run -json) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var res planJSON
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout de plugin install -dry-run -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if !res.OK {
			t.Errorf("res.OK = false, esperado true")
		}
		if !res.DryRun {
			t.Errorf("res.DryRun = false, esperado true")
		}
		if res.Total <= 0 || len(res.Entries) == 0 {
			t.Errorf("esperava total > 0 e entries não vazio; obteve total=%d, len(entries)=%d", res.Total, len(res.Entries))
		}

		if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
			t.Errorf("plugin install -dry-run criou targetDir %s no disco (err = %v), esperado não existir", targetDir, err)
		}
	})

	for _, cmdName := range []string{"init", "sync", "plugin"} {
		t.Run("schema "+cmdName+" expoe flag dry-run", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := run([]string{"schema", cmdName}, &stdout, &stderr)
			if exitCode != 0 {
				t.Fatalf("run(schema %s) exitCode = %d, esperado 0; stderr:\n%s", cmdName, exitCode, stderr.String())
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
				t.Fatalf("stdout de schema %s não é JSON válido: %v\n%s", cmdName, err, stdout.String())
			}

			var found bool
			for _, f := range cmd.Flags {
				if f.Name == "dry-run" {
					found = true
					if f.Type != "bool" {
						t.Errorf("flag dry-run em %s: type = %q, esperado %q", cmdName, f.Type, "bool")
					}
					if f.Default != false && f.Default != "false" {
						t.Errorf("flag dry-run em %s: default = %v (%T), esperado false", cmdName, f.Default, f.Default)
					}
					break
				}
			}
			if !found {
				t.Errorf("flag 'dry-run' não encontrada no schema do comando %q: %+v", cmdName, cmd.Flags)
			}
		})
	}
}

func TestCLITriageClassify(t *testing.T) {
	t.Run("triage classify com text paths e json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"triage", "classify",
			"-text", "corrigir bug de auth em internal/auth/jwt.go",
			"-paths", "internal/auth/jwt.go",
			"-json",
		}
		exitCode := run(args, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(%v) exitCode = %d, esperado 0; stderr:\n%s", args, exitCode, stderr.String())
		}

		var res struct {
			Type            string `json:"type"`
			RequireSecurity bool   `json:"require_security"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("stdout de triage classify -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if res.Type != "fix" {
			t.Errorf("res.Type = %q, esperado %q", res.Type, "fix")
		}
		if !res.RequireSecurity {
			t.Errorf("res.RequireSecurity = false, esperado true")
		}
	})

	t.Run("triage classify sem argumentos falha com erro útil", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"triage", "classify"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("run(triage classify) exitCode = %d, esperado 1; stdout:\n%s", exitCode, stdout.String())
		}
		if strings.TrimSpace(stderr.String()) == "" {
			t.Errorf("stderr vazio ao chamar triage classify sem flags, esperado mensagem de erro útil")
		}
	})

	t.Run("schema triage retorna comando triage", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "triage"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema triage) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout de schema triage não é JSON válido: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "triage" {
			t.Errorf("schema triage: name = %q, esperado %q", cmd.Name, "triage")
		}
	})
}

func TestCLIPRSchemaAndUsage(t *testing.T) {
	t.Run("schema pr retorna comando pr", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "pr"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema pr) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout de schema pr não é JSON válido: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "pr" {
			t.Errorf("schema pr: name = %q, esperado %q", cmd.Name, "pr")
		}
	})

	t.Run("pr sem subcomando falha com mensagem util", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"pr"}, &stdout, &stderr)
		if exitCode != 1 {
			t.Errorf("run(pr) exitCode = %d, esperado 1; stdout:\n%s", exitCode, stdout.String())
		}
		if strings.TrimSpace(stderr.String()) == "" {
			t.Errorf("stderr vazio ao chamar pr sem subcomando, esperado mensagem útil")
		}
	})
}

func TestCLIDeliveryWorktreeSchema(t *testing.T) {
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"schema", "delivery"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run(schema delivery) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
	}

	out := stdout.String()
	if !strings.Contains(out, `"worktree"`) {
		t.Errorf("schema delivery não lista a flag worktree:\n%s", out)
	}
	if !strings.Contains(out, `"remove-worktree"`) {
		t.Errorf("schema delivery não lista a flag remove-worktree:\n%s", out)
	}
}

func TestCLIQueue(t *testing.T) {
	t.Run("fluxo add -> next -claim -json -> done -json -> list -json", func(t *testing.T) {
		tmpDir := t.TempDir()
		var stdout, stderr bytes.Buffer

		// 1. queue add
		exitCode := run([]string{"queue", "add", "-dir", tmpDir, "-id", "DEL-056-T1", "-title", "Implementar fila", "-kind", "implement"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue add) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		// 2. queue next -claim -json
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"queue", "next", "-dir", tmpDir, "-claim", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue next -claim -json) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}
		var nextTask struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &nextTask); err != nil {
			t.Fatalf("stdout de queue next -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if nextTask.ID != "DEL-056-T1" || nextTask.Status != "in_progress" {
			t.Errorf("nextTask = %+v, esperado id=DEL-056-T1 status=in_progress", nextTask)
		}

		// 3. queue done -json
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"queue", "done", "-dir", tmpDir, "-id", "DEL-056-T1", "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue done -json) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}
		var doneTask struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doneTask); err != nil {
			t.Fatalf("stdout de queue done -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if doneTask.ID != "DEL-056-T1" || doneTask.Status != "done" {
			t.Errorf("doneTask = %+v, esperado id=DEL-056-T1 status=done", doneTask)
		}

		// 4. queue list -json
		stdout.Reset()
		stderr.Reset()
		exitCode = run([]string{"queue", "list", "-dir", tmpDir, "-json"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(queue list -json) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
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
			t.Fatalf("stdout de queue list -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if listOut.Stats.Total != 1 || listOut.Stats.Done != 1 || len(listOut.Tasks) != 1 {
			t.Errorf("listOut inesperado: %+v", listOut)
		}
	})

	t.Run("schema queue retorna comando queue", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "queue"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema queue) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}

		var cmd struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &cmd); err != nil {
			t.Fatalf("stdout de schema queue não é JSON válido: %v\n%s", err, stdout.String())
		}
		if cmd.Name != "queue" {
			t.Errorf("schema queue: name = %q, esperado %q", cmd.Name, "queue")
		}
	})
}

func TestCLIEvalPresetsBatch(t *testing.T) {
	t.Run("eval -presets yagni,minimalism com provider kronk", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/decide" {
				t.Errorf("esperava path /v1/decide, recebeu %q", r.URL.Path)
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
			"-state", "cache simples em mapa",
			"-json",
		}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(eval -presets) exitCode = %d, esperado 0; stdout:\n%s\nstderr:\n%s", exitCode, stdout.String(), stderr.String())
		}

		var out struct {
			Approved bool                       `json:"approved"`
			Results  map[string]json.RawMessage `json:"results"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("stdout de eval -presets -json não é JSON válido: %v\n%s", err, stdout.String())
		}
		if !out.Approved {
			t.Errorf("approved = false, esperado true; stdout:\n%s", stdout.String())
		}
		if _, ok := out.Results["yagni"]; !ok {
			t.Errorf("results não contém 'yagni': %s", stdout.String())
		}
		if _, ok := out.Results["minimalism"]; !ok {
			t.Errorf("results não contém 'minimalism': %s", stdout.String())
		}
	})

	t.Run("schema eval lista a flag presets", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		exitCode := run([]string{"schema", "eval"}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("run(schema eval) exitCode = %d, esperado 0; stderr:\n%s", exitCode, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"presets"`) {
			t.Errorf("schema eval não lista a flag \"presets\":\n%s", stdout.String())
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
			name: "SEC-03 eval single json com -api-key sobrescrito redige KRONK_API_KEY",
			extraArgs: []string{
				"-provider", "kronk",
				"-api-key", overrideKey,
				"-state", "func ok() {}",
				"-question", "is valid?",
				"-json",
			},
		},
		{
			name: "SEC-03 eval single texto com -api-key sobrescrito redige KRONK_API_KEY",
			extraArgs: []string{
				"-provider", "kronk",
				"-api-key", overrideKey,
				"-state", "func ok() {}",
				"-question", "is valid?",
			},
		},
		{
			name: "SEC-03 eval batch presets com -api-key sobrescrito redige KRONK_API_KEY",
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
				t.Fatalf("esperava exitCode != 0 para erro de transporte upstream, obteve 0; stdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
			}

			combined := stdout.String() + stderr.String()
			if strings.Contains(combined, envKronkSecret) {
				t.Errorf("SEC-03 violação: KRONK_API_KEY vazou na saída do CLI:\n%s", combined)
			}
			if strings.Contains(combined, overrideKey) {
				t.Errorf("SEC-03 violação: -api-key vazou na saída do CLI:\n%s", combined)
			}
			if !strings.Contains(combined, "[REDACTED]") {
				t.Errorf("esperava marcador [REDACTED] na saída de erro sanitizada, obteve:\n%s", combined)
			}
		})
	}
}
