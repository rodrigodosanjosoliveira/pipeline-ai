---
delivery_id: DEL-064
task_code: TASK-064
title: "Workflow Seguro de Publicação Automática de Releases com GoReleaser (.github/workflows/release.yml)"
status: concluida
require_security: true
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

A `DEL-063` introduziu a configuração `.goreleaser.yaml` para distribuição multiplataforma de binários estáticos (`CGO_ENABLED=0`) do `pipeline-ai` para `linux`, `darwin` e `windows` (`amd64` e `arm64`), mas a compilação e a publicação de releases ainda dependiam de execução manual. Para automatizar a publicação no GitHub Releases a partir de tags SemVer (`vX.Y.Z`) sem expor a superfície crítica de CI/CD (`security_surface_paths`) a escalação de privilégios, vazamento de credenciais ou script injection, esta delivery cria `.github/workflows/release.yml` acompanhado de validação estática adversarial e fuzzing em Go stdlib (`cmd/pipeline-ai/release_workflow_test.go`).

# Escopo

- **CI/CD — Workflow de Release (`.github/workflows/release.yml`):**
  - Gatilho exclusivo em `push.tags` para o padrão SemVer `'v[0-9]+.[0-9]+.[0-9]+'`.
  - Permissões fail-closed no nível raiz (`permissions: contents: read`) e escalação restrita ao job `release` (`permissions: contents: write`).
  - Controle de concorrência por tag (`group: "release-${{ github.ref }}"`, `cancel-in-progress: false`).
  - Job `verify`: `actions/checkout@v4` com `persist-credentials: false`, `actions/setup-go@v5` (`go-version: '1.24'`, `cache: true`) e gates obrigatórios (`gofmt -l .`, `go mod verify`, `go vet ./...`, `go test -race ./...`).
  - Job `release`: `needs: verify`, `permissions: contents: write`, `actions/checkout@v4` (`fetch-depth: 0`, `persist-credentials: false`), `actions/setup-go@v5` (`go-version: '1.24'`, `cache: true`) e `goreleaser/goreleaser-action@v6` (`distribution: goreleaser`, `version: '~> v2'`, `args: release --clean`) com `GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}` escopado exclusivamente no step.
- **Testes Adversariais e Contrato (`cmd/pipeline-ai/release_workflow_test.go`):**
  - Parser e validador estático em Go 1.24 stdlib (`parseReleaseWorkflow`, `validateReleaseWorkflow`) sem dependências externas.
  - Suíte table-driven `TestReleaseWorkflowValidationAdversarial` com 32 casos adversariais cobrindo `SEC-CI-01`, `SEC-CI-02`, `SEC-CI-03` e `SEC-CI-04`.
  - Validação do contrato real de `.github/workflows/release.yml` (`TestReleaseWorkflowContract`) e coerência com `.goreleaser.yaml` (`TestReleaseWorkflowCoherenceWithGoReleaser`, 4 subtestes).
  - Alvo de fuzzing `FuzzValidateReleaseWorkflow`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-064/report.md`: Relatório completo desta delivery com `require_security: true` e auditoria `SEC-CI-01`..`SEC-CI-04`.
  - `docs-ai/deliveries/INDEX.md`: Registro de `DEL-064` no topo da tabela com tipo `ci` e status `concluida`.

**Fora de escopo:**
- Alteração de lógica de produção (`cmd/pipeline-ai/main.go`, `internal/`).
- Alteração de `.goreleaser.yaml`, `go.mod` ou `go.sum`.
- Alteração de `docs/interactive/index.html`.
- Criação ou push de tags Git e publicação efetiva de release.

# Implementação

1. **Workflow de Release Seguro (`.github/workflows/release.yml`):**
   - Estruturado em dois jobs sequenciais (`verify` → `release` via `needs: verify`) para garantir que nenhum artefato seja publicado sem aprovação integral dos gates de formatação, integridade de módulos, análise estática e testes com `-race`.
   - Adotado princípio do menor privilégio fail-closed (`contents: read` no topo, `contents: write` apenas no job `release`), `persist-credentials: false` em todos os checkouts, `fetch-depth: 0` no checkout do job `release` (requisito do GoReleaser para changelog e resolução de tags) e `GITHUB_TOKEN` injetado exclusivamente no `env:` do step `goreleaser/goreleaser-action@v6`.
2. **Suíte de Validação Estática, Coerência e Fuzzing (`cmd/pipeline-ai/release_workflow_test.go`):**
   - Implementado parser YAML dedicado e validador determinístico usando apenas a biblioteca padrão Go 1.24, evitando qualquer alteração em `go.mod`/`go.sum`.
   - Cobertos 32 cenários adversariais negativos contra escalação de permissões, vazamento ou hardcode de credenciais, script injection, gatilhos inseguros (`pull_request_target`, `workflow_dispatch`), actions não autorizadas, ausência de `concurrency` e omissão de gates pré-release, além de teste de contrato no arquivo real, 4 verificações de coerência com `.goreleaser.yaml` e alvo `FuzzValidateReleaseWorkflow`.
3. **Prontidão de Release (`release-ops`) e Documentação:**
   - Versionamento SemVer avaliado como `patch` isoladamente (automação CI/CD sem mudança de contrato da CLI/MCP; quando agrupada à futura release com `DEL-061..063`, integra a próxima `minor` `v0.15.0`).
   - Zero novos secrets ou variáveis de ambiente exigidos (utiliza exclusivamente `GITHUB_TOKEN` nativo do GitHub Actions); manifests `.goreleaser.yaml` e `.github/workflows/release.yml` coerentes; `README.md`, `LICENSE` e `CHANGELOG.md` presentes no repositório.
   - Relatório formalizado em `docs-ai/deliveries/DEL-064/report.md` e registrado em `docs-ai/deliveries/INDEX.md`.

**Arquivos alterados:**
- `.github/workflows/release.yml` — Workflow de publicação automática de releases com GoReleaser v2, gates pré-release e salvaguardas `SEC-CI-01`..`SEC-CI-04`
- `cmd/pipeline-ai/release_workflow_test.go` — Validador estático em Go stdlib, 32 testes adversariais, teste de contrato, coerência com `.goreleaser.yaml` e fuzz target `FuzzValidateReleaseWorkflow`
- `docs-ai/deliveries/DEL-064/report.md` — Relatório completo desta delivery com seção `# Security`
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-064` no topo da tabela com tipo `ci` e status `concluida`

# Testes

**Gates:**

```text
$ gofmt -l .
(sem saída — exit 0)

$ go build ./...
(exit 0)

$ CGO_ENABLED=0 go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ go mod verify
all modules verified (exit 0)

$ go test -race ./...
100% PASS (todos os pacotes verdes, incluindo TestReleaseWorkflowValidationAdversarial 32/32, TestReleaseWorkflowContract e TestReleaseWorkflowCoherenceWithGoReleaser 4/4)

$ go test -run=^$ -fuzz=FuzzValidateReleaseWorkflow -fuzztime=10s ./cmd/pipeline-ai
PASS (13.098 execuções, zero panics)

$ govulncheck ./...
0 vulnerabilidades introduzidas por DEL-064 (go.mod intocado, zero dependências externas; reportados exclusivamente 49 avisos pré-existentes da stdlib do runtime go1.24.3 do devbox)

$ go tool pipeline-validate docs-ai/deliveries/DEL-064/report.md
pipeline-validate: report.md
APROVADO: nenhum problema encontrado.
```

**Cobertura do escopo:**

| Item do escopo | Teste que cobre |
|---|---|
| Contrato completo de `.github/workflows/release.yml` (gatilho SemVer, permissões, concurrency, jobs `verify` e `release`, GoReleaser v2) | `TestReleaseWorkflowContract` em `cmd/pipeline-ai/release_workflow_test.go` |
| Salvaguardas adversariais `SEC-CI-01`..`SEC-CI-04` (32 vetores de falha/ataque) | `TestReleaseWorkflowValidationAdversarial` (32/32) em `cmd/pipeline-ai/release_workflow_test.go` |
| Coerência entre `.github/workflows/release.yml` e `.goreleaser.yaml` (`version: 2`, `fetch-depth: 0`, artefatos e argumentos) | `TestReleaseWorkflowCoherenceWithGoReleaser` (4/4) em `cmd/pipeline-ai/release_workflow_test.go` |
| Robustez do parser/validador contra entradas malformadas | `FuzzValidateReleaseWorkflow` em `cmd/pipeline-ai/release_workflow_test.go` |
| Integridade do relatório, `require_security: true` e registro no `INDEX.md` | `go tool pipeline-validate docs-ai/deliveries/DEL-064/report.md` |

# Security

`.github/workflows/release.yml` pertence a `security_surface_paths` (`.github/workflows/`), portanto `require_security: true` está habilitado e a superfície completa (`.github/workflows/release.yml` e `cmd/pipeline-ai/release_workflow_test.go`) foi auditada no `security-review` contra os requisitos definidos no PRE:

- **SEC-CI-01 (Menor Privilégio Fail-Closed):**
  - Bloco `permissions:` declarado explicitamente no nível raiz com `contents: read`.
  - Job `verify` herda somente leitura (`contents: read`), sem escalação.
  - Escalação para `contents: write` confinada exclusivamente ao job `release`, sem permissões supérfluas (`packages`, `id-token`, `actions`, `write-all`).
  - Coberto pelos casos adversariais de permissões em `TestReleaseWorkflowValidationAdversarial` e `TestReleaseWorkflowContract`.
- **SEC-CI-02 (Isolamento de Credenciais e Tokens):**
  - `persist-credentials: false` configurado em ambos os steps `actions/checkout@v4` (`verify` e `release`), evitando persistência de token no `.git/config`.
  - `GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}` escopado exclusivamente no `env:` do step `goreleaser/goreleaser-action@v6`, ausente no nível raiz, no nível de job e em steps `run:`.
  - Zero segredos hardcoded, zero novos secrets customizados exigidos.
  - Coberto pelos casos adversariais de credenciais em `TestReleaseWorkflowValidationAdversarial`.
- **SEC-CI-03 (Prevenção de Script Injection e Gatilhos Inseguros):**
  - Gatilho restrito exclusivamente a `on.push.tags: ['v[0-9]+.[0-9]+.[0-9]+']`; sem `pull_request_target`, sem `workflow_dispatch` e sem gatilhos de branch.
  - Zero interpolações `${{ ... }}` não confiáveis (`github.event.*`, `github.head_ref`, `github.base_ref`, `github.actor`, `inputs.*`) em blocos `run:`.
  - Coberto pelos casos adversariais de injeção e gatilho em `TestReleaseWorkflowValidationAdversarial`.
- **SEC-CI-04 (Supply Chain, Concurrency e Gates Pré-Release):**
  - Allowlist estrita de actions: apenas `actions/checkout@v4`, `actions/setup-go@v5` e `goreleaser/goreleaser-action@v6` (`distribution: goreleaser`, `version: '~> v2'`, `args: release --clean`).
  - Controle de concorrência `group: "release-${{ github.ref }}"` com `cancel-in-progress: false` para impedir cancelamento no meio de uma publicação.
  - Job `release` condicionado a `needs: verify`, exigindo aprovação prévia de `gofmt -l .`, `go mod verify`, `go vet ./...` e `go test -race ./...` em Go `1.24`.
  - Coberto por `TestReleaseWorkflowValidationAdversarial`, `TestReleaseWorkflowContract` e `TestReleaseWorkflowCoherenceWithGoReleaser`.
- **Auditoria `govulncheck ./...`:**
  - `go.mod` e `go.sum` não foram alterados (zero dependências externas adicionadas); zero vulnerabilidades introduzidas por esta delivery.
  - O scanner reportou exclusivamente 49 avisos pré-existentes da stdlib do runtime `go1.24.3` instalado no ambiente devbox, não relacionados ao diff da `DEL-064`.
- **Resumo de achados do `security-review`:**
  - **CRITICO:** 0
  - **ALTO:** 0
  - **MEDIO (1, não bloqueante):** Uso de major tags (`@v4`, `@v5`, `@v6`) alinhado aos workflows existentes (`ci.yml` e `deploy-pages.yml`); recomenda-se adoção coordenada de SHA pinning completo em hardening futuro de todos os workflows.
  - **BAIXO (2, não bloqueantes):** (1) fixture sintética com prefixo `ghp_...` em `cmd/pipeline-ai/release_workflow_test.go` (recomendável montar por concatenação para evitar falsos positivos de scanners de segredos); (2) ausência de `timeout-minutes` nos jobs `verify` e `release` (recomendável adicionar em hardening futuro).

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Implementação e suíte de testes aprovadas integralmente sem necessidade de ajustes bloqueantes, com total aderência aos invariantes do projeto e a `SEC-CI-01`..`SEC-CI-04`.

**Sugestões recusadas:** Quatro sugestões não bloqueantes ficaram registradas como melhorias opcionais para hardening futuro fora do escopo desta delivery: (1) adicionar `timeout-minutes` nos jobs `verify` e `release`; (2) registrar/confirmar exclusão intencional de tags pré-release (`-rc`); (3) construir a fixture sintética `ghp_...` por concatenação em `cmd/pipeline-ai/release_workflow_test.go`; (4) simplificar verificações redundantes em `TestReleaseWorkflowContract`.

# Final Checklist

- [x] `gofmt -l .` sem saída
- [x] `go build ./...` limpo
- [x] `go vet ./...` limpo
- [x] `go test ./...` verde
- [x] Escopo coberto por teste
- [x] Nada do fora-de-escopo foi implementado
- [x] Documentação dos módulos tocados atualizada
- [x] Delivery registrada no INDEX.md
