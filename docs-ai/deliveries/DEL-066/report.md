---
delivery_id: DEL-066
task_code: TASK-066
title: "Correção do doctor (core.hooksPath), Hardening SEC-03 (KRONK_API_KEY), Workflows Node 24 e Higiene de Deliveries"
status: concluida
require_security: true
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Após a consolidação da release `v0.15.0` (`DEL-065`), auditorias internas e verificações de ambiente identificaram quatro lacunas operacionais e de segurança que demandavam correção coordenada:

1. **Falso positivo no `pipeline-ai doctor` (`CheckGit`):** o diagnóstico reportava o hook `pre-push` como ativo apenas pela presença de `.githooks/pre-push` no disco, mesmo quando `core.hooksPath` não estava configurado no Git — permitindo que pushes diretos na `main` passassem sem execução do hook local.
2. **Redação defensiva incompleta (`SEC-03`):** embora `KRONK_API_KEY` já constasse na política de segurança (`SECURITY.md`), os pontos de redação de saída da CLI (`pipeline-ai eval`), do servidor MCP (`pipeline_eval_semantic`) e do Runner (`runSemanticGate`) não incluíam explicitamente `os.Getenv("KRONK_API_KEY")` na lista de segredos passados a `redactSecrets`, deixando risco de exposição caso a flag `-api-key` ou a configuração sobrescrevesse a chave efetiva enquanto a variável de ambiente permanecesse definida.
3. **Hardening e depreciação Node 20 nos workflows do GitHub Actions:** os três workflows (`.github/workflows/ci.yml`, `deploy-pages.yml` e `release.yml`) ainda utilizavam versões anteriores de actions (Node 20), sem `timeout-minutes` explícito em todos os jobs, sem `persist-credentials: false` uniforme em todos os checkouts e com `cache: true` em `setup-go` em um repositório stdlib-only sem `go.sum`.
4. **Inconsistências de documentação e higiene do histórico de deliveries:** pequenos desvios em `README.md` (resumo de `pipeline-ai eval` e `pipeline_eval_semantic`), marcação HTML não escapada em `docs/interactive/index.html` (`<add|next|done|fail|list>`) e duas deliveries antigas já mescladas na `main` (`DEL-007` e `DEL-049`) ainda com status `draft`.

# Escopo

- **Correção de `CheckGit` no `doctor` (`internal/doctor/doctor.go`, `internal/doctor/doctor_test.go`):**
  - Verificar o hook `pre-push` efetivamente ativo consultando `git -C <rootDir> config --get core.hooksPath` via `exec.Command` sem interpolação de shell (`SEC-DOC-01`), validando a existência e permissões do hook no caminho efetivo (`.git/hooks/pre-push` ou `<core.hooksPath>/pre-push`).
  - Cobrir o comportamento com 8 subtestes table-driven em `TestCheckGit`, incluindo cenário adversarial com espaços e metacaracteres de shell (`repo with spaces; echo injected`).
- **Hardening `SEC-03` para `KRONK_API_KEY` (`cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, `internal/runner/runner.go` + testes):**
  - Incluir `os.Getenv("KRONK_API_KEY")` na lista de segredos enviada a `redactSecrets` na CLI (modos single texto/JSON e batch `-presets`), na tool MCP `pipeline_eval_semantic` e no `runSemanticGate` do Runner.
  - Adicionar testes adversariais provando redação para `[REDACTED]` mesmo quando `-api-key`/`api_key`/`SemanticAPIKey` sobrescreve a chave efetiva.
- **Migração Node 24 e Hardening `SEC-CI-01..04` dos Workflows (`.github/workflows/ci.yml`, `deploy-pages.yml`, `release.yml` e `cmd/pipeline-ai/release_workflow_test.go`):**
  - Atualizar actions nos 3 workflows para versões Node 24 verificadas via GitHub API: `actions/checkout@v7`, `actions/setup-go@v7`, `goreleaser/goreleaser-action@v7`, `actions/configure-pages@v6`, `actions/upload-pages-artifact@v5`, `actions/deploy-pages@v5`.
  - Aplicar `persist-credentials: false` em todos os checkouts, `timeout-minutes` explícito (`15` e `30`) em todos os jobs e `cache: false` nos steps `actions/setup-go@v7` (repositório stdlib-only sem `go.sum`).
  - Montar a fixture sintética `ghp_...` por concatenação em `cmd/pipeline-ai/release_workflow_test.go` e expandir a suíte para 40 subtestes adversariais, `TestCIWorkflowsHardening` e `FuzzValidateReleaseWorkflow`.
- **Ajustes pontuais de documentação (`README.md`, `docs/interactive/index.html`):**
  - Alinhar resumo de `pipeline-ai eval` e `pipeline_eval_semantic` com `Kronk` e `-presets` em `README.md` (linhas 29 e 496).
  - Escapar marcação HTML `&lt;add|next|done|fail|list&gt;` em `docs/interactive/index.html` (linha 1311).
- **Higiene de deliveries e governança (`docs-ai/deliveries/`):**
  - Atualizar `status: draft` para `status: merged` em `docs-ai/deliveries/DEL-007/report.md`, `docs-ai/deliveries/DEL-049/report.md` e nas respectivas linhas de `docs-ai/deliveries/INDEX.md`.
  - Criar `docs-ai/deliveries/DEL-066/report.md` com `require_security: true` e registrar `DEL-066` no topo de `docs-ai/deliveries/INDEX.md` com status `concluida`.

**Fora de escopo:**
- Bump de versão da CLI/MCP/plugin (`v0.15.0` mantida intencionalmente; candidato a futura `v0.15.1` em release dedicada).
- Alteração de `go.mod`, `go.sum`, `.goreleaser.yaml` ou adição de dependências externas.
- Criação de tags Git ou publicação efetiva de release.
- Migração de tags major (`@v7`, `@v6`, `@v5`) para SHA pinning completo (registrado como evolução futura coordenada).

# Implementação

1. **Verificação efetiva do hook `pre-push` (`internal/doctor/doctor.go`):**
   - `CheckGit` passou a consultar `git -C <rootDir> config --get core.hooksPath` com `exec.Command` (argumentos separados, sem `sh -c`, atendendo `SEC-DOC-01`), resolvendo caminhos relativos contra `rootDir` e distinguindo explicitamente entre hook configurado via `core.hooksPath`, hook padrão em `.git/hooks/pre-push` e cenário onde `.githooks/pre-push` existe mas não está ativo no Git.
   - `internal/doctor/doctor_test.go` ganhou `TestCheckGit` com 8 cenários table-driven, incluindo diretório contendo espaços e metacaracteres (`repo with spaces; echo injected`) para provar ausência de command injection.
2. **Redação defensiva `SEC-03` de `KRONK_API_KEY` (`cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, `internal/runner/runner.go`):**
   - Adicionado `os.Getenv("KRONK_API_KEY")` à lista de segredos passada a `redactSecrets` na saída da CLI (`runEval` single texto/JSON e batch `-presets`), na resposta da tool MCP `pipeline_eval_semantic` e no `runSemanticGate` do Runner.
   - Coberto por testes adversariais em `cmd/pipeline-ai/main_test.go` (`TestCLIEvalKronkAPIKeyRedaction`), `internal/mcp/server_test.go` (`TestMCPKronkAPIKeyRedaction`) e `internal/runner/runner_test.go` (`TestRunnerSemanticGate`), validando a substituição por `[REDACTED]` mesmo quando a chave ativa é sobrescrita por `-api-key`, `api_key` ou `SemanticAPIKey`.
3. **Hardening e migração Node 24 nos Workflows (`.github/workflows/{ci,deploy-pages,release}.yml` e `cmd/pipeline-ai/release_workflow_test.go`):**
   - Atualizadas as actions nos três workflows para versões compatíveis com Node 24 (`actions/checkout@v7`, `actions/setup-go@v7`, `goreleaser/goreleaser-action@v7`, `actions/configure-pages@v6`, `actions/upload-pages-artifact@v5`, `actions/deploy-pages@v5`), todas confirmadas via GitHub API.
   - Aplicados `persist-credentials: false` em todos os checkouts, `timeout-minutes` explícito (`15` e `30`) em todos os jobs e `cache: false` em todos os `actions/setup-go@v7` (eliminando falha/aviso de cache por ausência de `go.sum`).
   - Em `cmd/pipeline-ai/release_workflow_test.go`, a fixture sintética `ghp_...` foi construída por concatenação para evitar falsos positivos de scanners de segredos, a suíte `TestReleaseWorkflowValidationAdversarial` foi expandida para 40 subtestes, foi adicionado `TestCIWorkflowsHardening` auditando `ci.yml` e `deploy-pages.yml`, e o alvo `FuzzValidateReleaseWorkflow` foi mantido verde.
4. **Ajustes de documentação e higiene de deliveries (`README.md`, `docs/interactive/index.html`, `docs-ai/deliveries/`):**
   - Alinhados os resumos de `pipeline-ai eval` e `pipeline_eval_semantic` em `README.md` (linhas 29 e 496) com `Kronk` e `-presets`, e corrigido o escape HTML `&lt;add|next|done|fail|list&gt;` em `docs/interactive/index.html` (linha 1311).
   - Atualizado o status de `DEL-007` e `DEL-049` de `draft` para `merged` em seus respectivos `report.md` e em `docs-ai/deliveries/INDEX.md`, e registrada `DEL-066` no topo do índice.
   - Avaliação de `release-ops`: impacto SemVer classificado como `patch` (candidato à futura `v0.15.1`), sem alteração de versão nesta delivery.

**Arquivos alterados:**
- `internal/doctor/doctor.go` — Verificação efetiva de `core.hooksPath` em `CheckGit` via `exec.Command` sem shell interpolation (`SEC-DOC-01`)
- `internal/doctor/doctor_test.go` — Suíte table-driven `TestCheckGit` com 8 subtestes (incluindo diretório adversarial com espaços e metacaracteres)
- `cmd/pipeline-ai/main.go` — Inclusão de `os.Getenv("KRONK_API_KEY")` em `redactSecrets` na CLI (`eval` single e `-presets`)
- `cmd/pipeline-ai/main_test.go` — Teste adversarial `TestCLIEvalKronkAPIKeyRedaction`
- `internal/mcp/server.go` — Inclusão de `os.Getenv("KRONK_API_KEY")` em `redactSecrets` na tool MCP `pipeline_eval_semantic`
- `internal/mcp/server_test.go` — Teste adversarial `TestMCPKronkAPIKeyRedaction`
- `internal/runner/runner.go` — Inclusão de `os.Getenv("KRONK_API_KEY")` em `redactSecrets` em `runSemanticGate`
- `internal/runner/runner_test.go` — Subteste adversarial de redação de `KRONK_API_KEY` em `TestRunnerSemanticGate`
- `.github/workflows/ci.yml` — Migração para Node 24 (`checkout@v7`, `setup-go@v7`), `persist-credentials: false`, `timeout-minutes` e `cache: false`
- `.github/workflows/deploy-pages.yml` — Migração para Node 24 (`checkout@v7`, `configure-pages@v6`, `upload-pages-artifact@v5`, `deploy-pages@v5`), `persist-credentials: false` e `timeout-minutes`
- `.github/workflows/release.yml` — Migração para Node 24 (`checkout@v7`, `setup-go@v7`, `goreleaser-action@v7`), `timeout-minutes` (`15`/`30`) e `cache: false`
- `cmd/pipeline-ai/release_workflow_test.go` — 40 subtestes adversariais, `TestCIWorkflowsHardening`, concatenação da fixture sintética `ghp_...` e `FuzzValidateReleaseWorkflow`
- `README.md` — Alinhamento das linhas 29 e 496 com `Kronk` e `-presets`
- `docs/interactive/index.html` — Escape HTML `&lt;add|next|done|fail|list&gt;` na linha 1311
- `docs-ai/deliveries/DEL-007/report.md` — Higiene de status: `draft` → `merged`
- `docs-ai/deliveries/DEL-049/report.md` — Higiene de status: `draft` → `merged`
- `docs-ai/deliveries/DEL-066/report.md` — Relatório completo desta delivery com seção `# Security`
- `docs-ai/deliveries/INDEX.md` — Registro de `DEL-066` no topo e atualização de `DEL-007` e `DEL-049` para `merged`

# Testes

**Gates:**

```text
$ gofmt -l .
(sem saída — exit 0)

$ go build ./...
(exit 0)

$ CGO_ENABLED=0 go build ./...
(exit 0; cross-compile windows/amd64 e darwin/arm64 — exit 0)

$ go vet ./...
(exit 0)

$ go mod verify
all modules verified (exit 0)

$ go test -race ./...
100% PASS (todos os pacotes verdes, incluindo TestCheckGit 8/8, TestCLIEvalKronkAPIKeyRedaction, TestMCPKronkAPIKeyRedaction, TestRunnerSemanticGate, TestReleaseWorkflowValidationAdversarial 40/40, TestReleaseWorkflowContract, TestReleaseWorkflowCoherenceWithGoReleaser e TestCIWorkflowsHardening)

$ go test -run=^$ -fuzz=FuzzValidateReleaseWorkflow -fuzztime=10s ./cmd/pipeline-ai
PASS (8.532 execuções, zero panics)

$ go run ./cmd/pipeline-ai doctor
[✓] Git e Hooks : repositório git inicializado e hook pre-push ativo via core.hooksPath (.githooks) (exit 0)

$ node -e "<validação JS de docs/interactive/index.html>"
script[0]: syntax OK (68660 chars)

$ govulncheck ./...
0 vulnerabilidades introduzidas por DEL-066 (go.mod intocado, zero dependências externas; reportados exclusivamente avisos pré-existentes da stdlib do runtime go1.24.3 do sandbox)

$ go tool pipeline-validate docs-ai/deliveries/DEL-066/report.md
pipeline-validate: report.md
APROVADO: nenhum problema encontrado.
```

**Cobertura do escopo:**

| Item do escopo | Teste que cobre |
|---|---|
| Verificação efetiva de `core.hooksPath` sem falso positivo e sem shell injection (`SEC-DOC-01`) | `TestCheckGit` (8 subtestes, incluindo `repo with spaces; echo injected`) em `internal/doctor/doctor_test.go` e `go run ./cmd/pipeline-ai doctor` |
| Redação `SEC-03` de `KRONK_API_KEY` na CLI (`eval` single texto/JSON e `-presets`) | `TestCLIEvalKronkAPIKeyRedaction` em `cmd/pipeline-ai/main_test.go` |
| Redação `SEC-03` de `KRONK_API_KEY` no servidor MCP (`pipeline_eval_semantic`) | `TestMCPKronkAPIKeyRedaction` em `internal/mcp/server_test.go` |
| Redação `SEC-03` de `KRONK_API_KEY` no Runner (`runSemanticGate`) | `TestRunnerSemanticGate` em `internal/runner/runner_test.go` |
| Hardening `SEC-CI-01..04` e ações Node 24 em `release.yml`, `ci.yml` e `deploy-pages.yml` | `TestReleaseWorkflowValidationAdversarial` (40 subtestes), `TestReleaseWorkflowContract`, `TestReleaseWorkflowCoherenceWithGoReleaser` e `TestCIWorkflowsHardening` em `cmd/pipeline-ai/release_workflow_test.go` |
| Robustez do parser/validador de workflows contra entradas malformadas | `FuzzValidateReleaseWorkflow` (8.532 execuções) em `cmd/pipeline-ai/release_workflow_test.go` |
| Integridade sintática do JS em `docs/interactive/index.html` após escape HTML | Validação com `node` (`script[0]: syntax OK (68660 chars)`) |
| Integridade do relatório, `require_security: true` e registro no `INDEX.md` | `go tool pipeline-validate docs-ai/deliveries/DEL-066/report.md` |

# Security

Esta delivery toca `security_surface_paths` (`.github/workflows/ci.yml`, `.github/workflows/deploy-pages.yml`, `.github/workflows/release.yml`), além de execução de subprocesso local (`internal/doctor/doctor.go`), redação de segredos (`cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, `internal/runner/runner.go`) e saída HTML (`docs/interactive/index.html`). Portanto, `require_security: true` está habilitado e toda a superfície foi auditada no `security-review` contra os requisitos do PRE:

- **SEC-DOC-01 (Ausência de Command Injection em `CheckGit`):**
  - Consulta a `core.hooksPath` executada via `exec.Command("git", "-C", rootDir, "config", "--get", "core.hooksPath")` com argumentos isolados e sem invocação de shell (`sh -c`).
  - Validado pelo caso adversarial com espaços e metacaracteres (`repo with spaces; echo injected`) em `TestCheckGit`.
- **SEC-03 (Redação Defensiva de `KRONK_API_KEY`):**
  - `os.Getenv("KRONK_API_KEY")` incluído explicitamente em `secrets` nas camadas CLI (`cmd/pipeline-ai/main.go`), MCP (`internal/mcp/server.go`) e Runner (`internal/runner/runner.go`), impedindo vazamento de credencial em saídas texto/JSON ou mensagens de erro mesmo quando a chave efetiva é sobrescrita por parâmetro.
  - Validado por testes adversariais dedicados nas três camadas (`TestCLIEvalKronkAPIKeyRedaction`, `TestMCPKronkAPIKeyRedaction`, `TestRunnerSemanticGate`).
- **SEC-CI-01 (Menor Privilégio Fail-Closed nos Workflows):**
  - Permissões mínimas explícitas preservadas nos três workflows (`contents: read` no raiz de `ci.yml`, `deploy-pages.yml` e `release.yml`, escalando apenas o estritamente necessário nos jobs de deploy/release).
- **SEC-CI-02 (Isolamento de Credenciais e Tokens):**
  - `persist-credentials: false` aplicado uniformemente em todos os steps `actions/checkout@v7` de `ci.yml`, `deploy-pages.yml` e `release.yml`.
  - `GITHUB_TOKEN` mantido escopado exclusivamente no step do GoReleaser em `release.yml`.
  - Fixture sintética `ghp_...` em `cmd/pipeline-ai/release_workflow_test.go` montada por concatenação para evitar falsos positivos de secret scanners.
- **SEC-CI-03 (Prevenção de Script Injection e Gatilhos Inseguros):**
  - Nenhuma interpolação `${{ ... }}` não confiável em blocos `run:`; gatilhos restritos preservados em todos os workflows; escape HTML `&lt;add|next|done|fail|list&gt;` corrigido em `docs/interactive/index.html`.
- **SEC-CI-04 (Supply Chain Node 24, Limites de Execução e Gates):**
  - Allowlist atualizada para versões oficiais Node 24 verificadas via GitHub API (`actions/checkout@v7`, `actions/setup-go@v7`, `goreleaser/goreleaser-action@v7`, `actions/configure-pages@v6`, `actions/upload-pages-artifact@v5`, `actions/deploy-pages@v5`).
  - `timeout-minutes` explícito (`15` e `30`) adicionado em todos os jobs para mitigar travamentos e consumo indevido de runner; `cache: false` definido em todos os `setup-go` compatível com o módulo stdlib-only sem `go.sum`.
  - Coberto por `TestReleaseWorkflowValidationAdversarial` (40 subtestes), `TestReleaseWorkflowContract` e `TestCIWorkflowsHardening`.
- **Auditoria `govulncheck ./...`:**
  - `go.mod` não foi alterado (zero dependências externas adicionadas); zero vulnerabilidades introduzidas por esta delivery.
  - Os avisos reportados no scanner pertencem exclusivamente à stdlib do runtime `go1.24.3` do ambiente sandbox, sem relação com o diff da `DEL-066`.
- **Resumo de achados do `security-review`:**
  - **CRITICO:** 0
  - **ALTO:** 0
  - **MEDIO:** 0
  - **BAIXO (3, não bloqueantes):** (1) CVEs pré-existentes da stdlib do runtime `go1.24.3` do sandbox reportados pelo `govulncheck ./...` (zero vulnerabilidades introduzidas por `DEL-066`); (2) uso de tags major (`@v7`/`@v6`/`@v5`) frente a adoção futura coordenada de SHA pinning completo em todos os workflows; (3) uso de `exec.Command` sem timeout explícito na consulta local rápida a `.git/config` em `CheckGit`.

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Toda a implementação, hardening `SEC-DOC-01`/`SEC-03`/`SEC-CI-01..04` e suíte de testes foram aprovados sem bloqueios, atendendo integralmente aos invariantes do projeto e ao escopo definido.

**Sugestões recusadas:** Cinco sugestões não bloqueantes ficaram registradas como melhorias opcionais para deliveries futuras fora do escopo desta correção: (1) usar `exec.CommandContext` com timeout e `cmd.Dir` em `CheckGit`; (2) isolar `GIT_CONFIG_GLOBAL` e testar `core.hooksPath` com caminho absoluto em `TestCheckGit`; (3) endurecer a checagem de `cache: false` implícito em `setup-go` nos testes de workflow; (4) aplicar `strings.TrimSpace` em `runner.redactSecrets`; (5) suportar git worktrees sem `core.hooksPath` via `git rev-parse --git-path`.

# Final Checklist

- [x] `gofmt -l .` sem saída
- [x] `go build ./...` limpo
- [x] `go vet ./...` limpo
- [x] `go test ./...` verde
- [x] Escopo coberto por teste
- [x] Nada do fora-de-escopo foi implementado
- [x] Documentação dos módulos tocados atualizada
- [x] Delivery registrada no INDEX.md
