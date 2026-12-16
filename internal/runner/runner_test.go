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
		t.Fatalf("mkdir falhou para %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writeFile falhou para %s: %v", path, err)
	}
}

func setupBaseWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	// Configuração do pipeline-ai
	cfgContent := `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update"]
}`
	writeFile(t, filepath.Join(dir, ".pipeline-ai.json"), cfgContent)

	// Módulo Go com código válido formatado e teste que passa
	writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "sample.go"), "package sampleapp\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	writeFile(t, filepath.Join(dir, "sample_test.go"), "package sampleapp\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"soma incorreta\")\n\t}\n}\n")

	// Estrutura de hooks e skills para o doctor passar
	writeFile(t, filepath.Join(dir, ".githooks", "pre-push"), "#!/bin/sh\nexit 0\n")
	writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(dir, ".agents", "hooks.json"), "{}")
	writeFile(t, filepath.Join(dir, ".agents", "skills", "test-writer", "SKILL.md"), "# Test Writer")

	return dir
}

func setupValidDelivery(t *testing.T, dir, deliveryID, taskCode string) {
	t.Helper()
	if err := state.Open(dir, deliveryID, taskCode, 24*time.Hour); err != nil {
		t.Fatalf("state.Open falhou: %v", err)
	}

	reportContent := `---
delivery_id: ` + deliveryID + `
task_code: ` + taskCode + `
title: Delivery Teste
status: ready
require_security: false
require_migration: false
require_performance: false
---

# Contexto

Contexto da delivery de teste.

# Escopo

Escopo da delivery de teste.

# Implementação

Implementação da delivery de teste.

# Testes

=== RUN   TestAdd
--- PASS: TestAdd (0.00s)
PASS
ok  	sampleapp	0.002s

# Code Review

Aprovado sem ressalvas.

# Final Checklist

- [x] Testes passando
- [x] Formatação gofmt
- [x] Análise go vet
`
	writeFile(t, filepath.Join(dir, "docs-ai", "deliveries", deliveryID, "report.md"), reportContent)
	writeFile(t, filepath.Join(dir, "docs-ai", "deliveries", "INDEX.md"), "| "+deliveryID+" | "+taskCode+" | Delivery Teste | ready |\n")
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
		t.Fatalf("Run retornou erro inesperado: %v", err)
	}
	if res == nil {
		t.Fatal("res retornado é nil (Run não implementado)")
	}

	if res.Overall != StatusPass {
		t.Errorf("res.Overall = %q, esperado %q", res.Overall, StatusPass)
	}
	if !res.OK {
		t.Errorf("res.OK = false, esperado true")
	}

	stepsExpected := []string{"doctor", "sensor", "validate"}
	for _, stepName := range stepsExpected {
		step := findStep(res.Steps, stepName)
		if step == nil {
			t.Fatalf("step %q não encontrado em res.Steps: %+v", stepName, res.Steps)
		}
		if step.Status != StatusPass {
			t.Errorf("step %q status = %q, esperado %q (msg: %s)", stepName, step.Status, StatusPass, step.Message)
		}
	}
}

func TestRunner_NoActiveDelivery_SensorsAndDoctorOnly(t *testing.T) {
	dir := setupBaseWorkspace(t)
	// Sem active delivery e sem relatório configurado

	opts := Options{
		Dir:   dir,
		NoGit: true,
	}

	res, err := Run(opts)
	if err != nil {
		t.Fatalf("Run retornou erro inesperado: %v", err)
	}
	if res == nil {
		t.Fatal("res retornado é nil (Run não implementado)")
	}

	if res.Overall != StatusPass {
		t.Errorf("res.Overall = %q, esperado %q", res.Overall, StatusPass)
	}
	if !res.OK {
		t.Errorf("res.OK = false, esperado true")
	}

	doctorStep := findStep(res.Steps, "doctor")
	if doctorStep == nil || doctorStep.Status != StatusPass {
		t.Errorf("doctorStep = %+v, esperado StatusPass", doctorStep)
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil || sensorStep.Status != StatusPass {
		t.Errorf("sensorStep = %+v, esperado StatusPass", sensorStep)
	}

	validateStep := findStep(res.Steps, "validate")
	if validateStep == nil {
		t.Fatal("validateStep não encontrado em res.Steps")
	}
	if validateStep.Status != StatusSkip {
		t.Errorf("validateStep status = %q, esperado %q quando não há delivery ativa", validateStep.Status, StatusSkip)
	}
}

func TestRunner_SensorFailure(t *testing.T) {
	tests := []struct {
		name         string
		setupCorrupt func(t *testing.T, dir string)
	}{
		{
			name: "falha_gofmt",
			setupCorrupt: func(t *testing.T, dir string) {
				// Arquivo Go com formatação fora do padrão gofmt
				badGo := "package sampleapp\n\nfunc Unformatted(  a int  )   int{\nreturn a\n}\n"
				writeFile(t, filepath.Join(dir, "badfmt.go"), badGo)
			},
		},
		{
			name: "falha_teste_quebrando",
			setupCorrupt: func(t *testing.T, dir string) {
				failingTest := "package sampleapp\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) {\n\tt.Fatal(\"falha intencional de teste\")\n}\n"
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
				t.Fatalf("Run retornou erro inesperado: %v", err)
			}
			if res == nil {
				t.Fatal("res retornado é nil (Run não implementado)")
			}

			if res.Overall != StatusFail {
				t.Errorf("res.Overall = %q, esperado %q", res.Overall, StatusFail)
			}
			if res.OK {
				t.Errorf("res.OK = true, esperado false em caso de falha de sensor")
			}

			sensorStep := findStep(res.Steps, "sensor")
			if sensorStep == nil {
				t.Fatal("sensorStep ausente em res.Steps")
			}
			if sensorStep.Status != StatusFail {
				t.Errorf("sensorStep status = %q, esperado %q", sensorStep.Status, StatusFail)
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
			name: "checklist_incompleto",
			setupInvalid: func(t *testing.T, dir string) {
				setupValidDelivery(t, dir, "DEL-001", "TASK-001")
				reportPath := filepath.Join(dir, "docs-ai", "deliveries", "DEL-001", "report.md")
				content, err := os.ReadFile(reportPath)
				if err != nil {
					t.Fatalf("leitura do report falhou: %v", err)
				}
				// Substitui um item marcado por desmarcado
				corrupted := string(content) + "\n- [ ] Checklist pendente obrigatório\n"
				writeFile(t, reportPath, corrupted)
			},
		},
		{
			name: "sem_evidencia_de_testes",
			setupInvalid: func(t *testing.T, dir string) {
				setupValidDelivery(t, dir, "DEL-001", "TASK-001")
				reportPath := filepath.Join(dir, "docs-ai", "deliveries", "DEL-001", "report.md")
				badReport := `---
delivery_id: DEL-001
task_code: TASK-001
title: Delivery Teste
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
go test ./... foram executados com sucesso mas sem log real.

# Code Review
Aprovado sem ressalvas.

# Final Checklist
- [x] Item 1
`
				writeFile(t, reportPath, badReport)
			},
		},
		{
			name: "relatorio_inexistente_com_delivery_ativa",
			setupInvalid: func(t *testing.T, dir string) {
				if err := state.Open(dir, "DEL-404", "TASK-404", 24*time.Hour); err != nil {
					t.Fatalf("state.Open falhou: %v", err)
				}
				// Não cria docs-ai/deliveries/DEL-404/report.md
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
				t.Fatalf("Run retornou erro inesperado: %v", err)
			}
			if res == nil {
				t.Fatal("res retornado é nil (Run não implementado)")
			}

			if res.Overall != StatusFail {
				t.Errorf("res.Overall = %q, esperado %q", res.Overall, StatusFail)
			}
			if res.OK {
				t.Errorf("res.OK = true, esperado false quando validate falha")
			}

			validateStep := findStep(res.Steps, "validate")
			if validateStep == nil {
				t.Fatal("validateStep ausente em res.Steps")
			}
			if validateStep.Status != StatusFail {
				t.Errorf("validateStep status = %q, esperado %q", validateStep.Status, StatusFail)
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
		t.Fatalf("Run retornou erro inesperado: %v", err)
	}
	if res == nil {
		t.Fatal("res retornado é nil")
	}
	if !res.OK || res.Overall != StatusPass {
		t.Fatalf("res.Overall = %q, res.OK = %v, esperado PASS/true", res.Overall, res.OK)
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil {
		t.Fatal("sensorStep ausente em res.Steps")
	}

	sensorRes, ok := sensorStep.Details.(*sensor.Result)
	if !ok || sensorRes == nil {
		t.Fatalf("sensorStep.Details não é *sensor.Result válido: %T", sensorStep.Details)
	}

	var testCheck *sensor.CheckResult
	for i := range sensorRes.Sensors {
		if sensorRes.Sensors[i].Name == "test" {
			testCheck = &sensorRes.Sensors[i]
			break
		}
	}
	if testCheck == nil {
		t.Fatal("sensor 'test' não encontrado em sensorRes.Sensors")
	}
	if !testCheck.Truncated {
		t.Errorf("testCheck.Truncated = false, esperado true com MaxOutputBytes=128 e VerboseOutput=false")
	}
	if testCheck.OmittedBytes <= 0 {
		t.Errorf("testCheck.OmittedBytes = %d, esperado > 0", testCheck.OmittedBytes)
	}
}

func TestRunnerSemanticGate(t *testing.T) {
	t.Run("SemanticGate=true sem credenciais faz skip do step semantic", func(t *testing.T) {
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
			t.Fatalf("Run retornou erro inesperado: %v", err)
		}
		if res == nil {
			t.Fatal("res retornado é nil")
		}

		semStep := findStep(res.Steps, "semantic")
		if semStep == nil {
			t.Fatalf("step 'semantic' não encontrado em res.Steps: %+v", res.Steps)
		}
		if semStep.Status != StatusSkip {
			t.Errorf("semStep.Status = %q, esperado %q", semStep.Status, StatusSkip)
		}
	})

	t.Run("SemanticGate=true com mock Gemini aprova e retorna StatusPass", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.95,\"reasoning\":\"aprovado\"}"}]}}]}`))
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
			t.Fatalf("Run retornou erro inesperado: %v", err)
		}
		if res == nil {
			t.Fatal("res retornado é nil")
		}

		semStep := findStep(res.Steps, "semantic")
		if semStep == nil {
			t.Fatalf("step 'semantic' não encontrado em res.Steps: %+v", res.Steps)
		}
		if semStep.Status != StatusPass {
			t.Errorf("semStep.Status = %q, esperado %q (msg: %s)", semStep.Status, StatusPass, semStep.Message)
		}
	})

	t.Run("SEC-03 erro 500 com segredo no body retorna StatusWarn e nao vaza API key", func(t *testing.T) {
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
			t.Fatalf("Run retornou erro inesperado: %v", err)
		}
		if res == nil {
			t.Fatal("res retornado é nil")
		}
		if !res.OK {
			t.Errorf("res.OK = false, esperado true (gate semântico em falha de API não deve quebrar build determinístico)")
		}

		semStep := findStep(res.Steps, "semantic")
		if semStep == nil {
			t.Fatalf("step 'semantic' não encontrado em res.Steps: %+v", res.Steps)
		}
		if semStep.Status != StatusWarn {
			t.Errorf("semStep.Status = %q, esperado %q (msg: %s)", semStep.Status, StatusWarn, semStep.Message)
		}
		if strings.Contains(semStep.Message, "gem-runner-secret") {
			t.Errorf("semStep.Message vazou API key: %q", semStep.Message)
		}
	})

	t.Run("SEC-03 erro upstream nao vaza KRONK_API_KEY mesmo quando SemanticAPIKey sobrescreve apiKey", func(t *testing.T) {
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
					t.Fatalf("Run retornou erro inesperado: %v", err)
				}
				if res == nil {
					t.Fatal("res retornado é nil")
				}
				if !res.OK {
					t.Errorf("res.OK = false, esperado true (gate semântico em falha de API é advisory)")
				}

				semStep := findStep(res.Steps, "semantic")
				if semStep == nil {
					t.Fatalf("step 'semantic' não encontrado em res.Steps: %+v", res.Steps)
				}
				if semStep.Status != StatusWarn {
					t.Errorf("semStep.Status = %q, esperado %q (msg: %s)", semStep.Status, StatusWarn, semStep.Message)
				}
				if strings.Contains(semStep.Message, envKronkSecret) {
					t.Errorf("SEC-03 violação: semStep.Message vazou KRONK_API_KEY: %q", semStep.Message)
				}
				if strings.Contains(semStep.Message, overrideKey) {
					t.Errorf("SEC-03 violação: semStep.Message vazou SemanticAPIKey: %q", semStep.Message)
				}
				if !strings.Contains(semStep.Message, "[REDACTED]") {
					t.Errorf("esperava marcador [REDACTED] em semStep.Message, obteve: %q", semStep.Message)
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
		t.Fatalf("Run retornou erro inesperado: %v", err)
	}
	if res == nil {
		t.Fatal("res retornado é nil")
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil {
		t.Fatal("sensorStep ausente em res.Steps")
	}

	sensorRes, ok := sensorStep.Details.(*sensor.Result)
	if !ok || sensorRes == nil {
		t.Fatalf("sensorStep.Details não é *sensor.Result válido: %T", sensorStep.Details)
	}

	var foundVuln bool
	for _, chk := range sensorRes.Sensors {
		if chk.Name == "vuln" {
			foundVuln = true
			break
		}
	}
	if !foundVuln {
		t.Errorf("check 'vuln' não encontrado no detalhe do step 'sensor': %+v", sensorRes.Sensors)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v falhou em %s: %v\n%s", args, dir, err, string(out))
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
			name: "diretorio_sem_git",
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "go.mod"), "module sampleapp\n\ngo 1.24\n")
			},
			want: false,
		},
		{
			name: "repo_git_limpo",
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
			name: "apenas_main_go_modificado",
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
			name: "go_mod_modificado_unstaged",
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
			name: "go_sum_criado_staged",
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
			name: "branch_feat_dep_com_commit_alterando_go_mod",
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
				t.Errorf("hasGoModChanges(%q) = %v, esperado %v", dir, got, tt.want)
			}
		})
	}
}

func TestRunnerAutoVulnOnGoModChange(t *testing.T) {
	tmpDir := setupBaseWorkspace(t)
	// Remove o .git falso criado por setupBaseWorkspace para inicializar um repo git real.
	if err := os.RemoveAll(filepath.Join(tmpDir, ".git")); err != nil {
		t.Fatalf("falha ao remover .git inicial: %v", err)
	}
	initGitRepo(t, tmpDir)
	runGit(t, tmpDir, "add", ".")
	runGit(t, tmpDir, "commit", "-m", "initial commit")

	// Altera go.mod para acionar govulncheck automaticamente mesmo com IncludeVuln=false.
	writeFile(t, filepath.Join(tmpDir, "go.mod"), "module sampleapp\n\ngo 1.24\n\n// auto-vuln trigger\n")

	res, err := Run(Options{
		Dir:         tmpDir,
		IncludeVuln: false,
	})
	if err != nil {
		t.Fatalf("Run retornou erro inesperado: %v", err)
	}
	if res == nil {
		t.Fatal("res retornado é nil")
	}

	sensorStep := findStep(res.Steps, "sensor")
	if sensorStep == nil {
		t.Fatal("sensorStep ausente em res.Steps")
	}

	sensorRes, ok := sensorStep.Details.(*sensor.Result)
	if !ok || sensorRes == nil {
		t.Fatalf("sensorStep.Details não é *sensor.Result válido: %T", sensorStep.Details)
	}

	var foundVuln bool
	for _, chk := range sensorRes.Sensors {
		if chk.Name == "vuln" {
			foundVuln = true
			break
		}
	}
	if !foundVuln {
		t.Errorf("check 'vuln' não encontrado no detalhe do step 'sensor' mesmo com go.mod alterado: %+v", sensorRes.Sensors)
	}

	if !strings.Contains(sensorStep.Message, "go.mod") {
		t.Errorf("sensorStep.Message = %q, esperado mencionar acionamento automático por alteração em go.mod/go.sum", sensorStep.Message)
	}
}
