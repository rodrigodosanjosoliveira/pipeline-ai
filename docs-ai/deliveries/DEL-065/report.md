---
delivery_id: DEL-065
task_code: TASK-065
title: "Release v0.15.0 — Kronk Provider, Batch Presets, GoReleaser CI/CD, CLAUDE.md Scaffold & Guia Interativo"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Consolidação da release **v0.15.0** do `pipeline-ai`, reunindo as 4 entregas retrocompatíveis concluídas desde a `v0.14.1` (`DEL-061` a `DEL-064`): provider nativo local **Kronk** (`/v1/decide`) no sensor semântico, CLI e MCP (`DEL-061`), avaliação em batch de múltiplos presets via `-presets` em `pipeline-ai eval` e `EvalBatchNoul` (`DEL-062`), configuração de distribuição multiplataforma GoReleaser v2 (`.goreleaser.yaml`) e geração automática de `CLAUDE.md` no scaffold (`DEL-063`), workflow seguro de publicação automática de releases `.github/workflows/release.yml` com controles `SEC-CI-01..04` (`DEL-064`), além do bump unificado de versão para `v0.15.0` e da atualização do Guia Interativo (`docs/interactive/index.html`) conforme regra D-46.

# Escopo

- **Bump de versão (`v0.15.0`):**
  - `cmd/pipeline-ai/main.go` e `cmd/pipeline-ai/main_test.go`: atualização de `const version = "v0.15.0"` e asserção em `TestCLIRouting/comando_version`.
  - `internal/mcp/server.go` e `internal/mcp/server_test.go`: atualização de `serverInfo["version"] = "v0.15.0"` e asserção em `TestMCPInitializeAndPing`.
  - `plugin/plugin.json` e `internal/plugin/plugin_test.go`: atualização de `"version": "0.15.0"` e asserção em `TestOfficialPluginBundleVersion`.
- **Changelog (`CHANGELOG.md`):**
  - Adição da seção `## [0.15.0] - 2026-12-16` consolidando `DEL-061` a `DEL-065`.
- **Política de Segurança (`SECURITY.md`):**
  - Atualização da tabela de versões suportadas para `v0.15.x` / `main` e `< v0.15.0`, com inclusão de `KRONK_API_KEY` na redação `SEC-03`.
- **Documentação principal (`README.md`):**
  - Atualização das referências de versão para `v0.15.0`, documentação de `CLAUDE.md` no scaffold, provider local `kronk`, flag `-presets` em `pipeline-ai eval`, `.goreleaser.yaml` e `.github/workflows/release.yml`.
- **Guia Interativo (`docs/interactive/index.html`):**
  - Atualização cirúrgica dos textos em `LESSONS` (módulos `01-governanca`, `04-gemini-hydrogen` e `05-supply-chain-dora`) cobrindo `DEL-061..064` conforme regra D-46, preservando 100% do layout, CSS, sidebar, SVG, `document.title` e `LESSON_ARTICLES`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-065/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-065` com status `concluida`.

**Fora de escopo:**
- Alteração de lógica de negócio Go além do bump de versão.
- Alteração em `go.mod`, `go.sum`, `.goreleaser.yaml` ou `.github/workflows/*`.
- Criação de tag Git ou publicação de release no GitHub antes do merge do PR na `main` (responsabilidade pós-merge para acionar `.github/workflows/release.yml`).

# Implementação

1. **Bump unificado de versão (`v0.15.0`):** Atualizados `cmd/pipeline-ai/main.go`, `internal/mcp/server.go` e `plugin/plugin.json` com seus respectivos testes unitários (`cmd/pipeline-ai/main_test.go`, `internal/mcp/server_test.go` e `internal/plugin/plugin_test.go`), mantendo alinhamento entre CLI, servidor MCP e bundle do plugin.
2. **`CHANGELOG.md`:** Adicionada a seção `## [0.15.0] - 2026-12-16` consolidando as entregas `DEL-061` (Provider Nativo Kronk `/v1/decide`), `DEL-062` (Batch de múltiplos presets `-presets` e `EvalBatchNoul`), `DEL-063` (`.goreleaser.yaml` GoReleaser v2 e compatibilidade `CLAUDE.md` no scaffold), `DEL-064` (Workflow seguro `.github/workflows/release.yml` com `SEC-CI-01..04`) e `DEL-065` (Guia Interativo atualizado conforme D-46 e bump `v0.15.0`).
3. **`SECURITY.md`:** Atualizada a tabela de versões suportadas para `v0.15.x` / `main` (suportada) e `< v0.15.0` (não suportada) e adicionada `KRONK_API_KEY` à redação de segredos `SEC-03`.
4. **`README.md`:** Atualizadas as referências da versão para `v0.15.0` e documentados `CLAUDE.md` no scaffold, provider local `kronk`, `-presets` em `pipeline-ai eval`, `.goreleaser.yaml` e `.github/workflows/release.yml`.
5. **`docs/interactive/index.html`:** Atualizados os textos das lições nos módulos `01-governanca`, `04-gemini-hydrogen` e `05-supply-chain-dora` em `LESSONS` para refletir `DEL-061..064` (regra D-46), sem alterar layout, CSS, sidebar, SVG, `document.title` ou `LESSON_ARTICLES`.
6. **`docs-ai/deliveries/DEL-065/report.md` e `docs-ai/deliveries/INDEX.md`:** Criado o relatório da delivery e registrada a `DEL-065` no topo do índice.

**Arquivos alterados:**
- `cmd/pipeline-ai/main.go` — Bump `const version = "v0.15.0"`
- `cmd/pipeline-ai/main_test.go` — Atualização da asserção de versão em `TestCLIRouting/comando_version`
- `internal/mcp/server.go` — Bump `serverInfo["version"] = "v0.15.0"`
- `internal/mcp/server_test.go` — Atualização da asserção de versão em `TestMCPInitializeAndPing`
- `plugin/plugin.json` — Bump `"version": "0.15.0"`
- `internal/plugin/plugin_test.go` — Atualização da asserção de versão em `TestOfficialPluginBundleVersion`
- `CHANGELOG.md` — Adição da seção `## [0.15.0] - 2026-12-16`
- `SECURITY.md` — Atualização das versões suportadas (`v0.15.x` / `main` e `< v0.15.0`) e inclusão de `KRONK_API_KEY` na redação `SEC-03`
- `README.md` — Atualização das referências para `v0.15.0` e documentação de `CLAUDE.md`, `kronk`, `-presets`, `.goreleaser.yaml` e `.github/workflows/release.yml`
- `docs/interactive/index.html` — Atualização cirúrgica de `LESSONS` (`01-governanca`, `04-gemini-hydrogen`, `05-supply-chain-dora`) conforme D-46
- `docs-ai/deliveries/DEL-065/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-065`

# Testes

**Gates:**

```text
$ gofmt -l .
(sem saída, exit 0)
$ go build ./...
(exit 0)
$ CGO_ENABLED=0 go build ./... (e cross-compilação linux/amd64, darwin/arm64, windows/amd64)
(exit 0)
$ go vet ./...
(exit 0)
$ go mod verify
all modules verified
$ go test -race ./...
100% PASS
$ go run ./cmd/pipeline-ai version
pipeline-ai v0.15.0
$ go run ./cmd/pipeline-ai plugin verify -dir plugin
Bundle do plugin em "plugin" é válido [OK].
$ node (validação sintática JS de docs/interactive/index.html)
Script block 0 syntax OK (len=68654)
$ go tool pipeline-validate docs-ai/deliveries/DEL-065/report.md
pipeline-validate: report.md
APROVADO: nenhum problema encontrado.
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Bump de versão CLI (`v0.15.0`) | `TestCLIRouting/comando_version` em `cmd/pipeline-ai/main_test.go` e `go run ./cmd/pipeline-ai version` |
| Bump de versão MCP (`v0.15.0`) | `TestMCPInitializeAndPing` em `internal/mcp/server_test.go` |
| Bump de versão Plugin (`0.15.0`) | `TestOfficialPluginBundleVersion` em `internal/plugin/plugin_test.go` e `go run ./cmd/pipeline-ai plugin verify -dir plugin` |
| Cross-compilação e integridade sem CGO | `CGO_ENABLED=0 go build ./...` (`linux/amd64`, `darwin/arm64`, `windows/amd64`) e `go mod verify` |
| Guia Interativo (`docs/interactive/index.html`) | Validação sintática JS via `node` (`Script block 0 syntax OK (len=68654)`) e revisão do diff |
| `CHANGELOG.md`, `SECURITY.md` e `README.md` | Revisão manual do diff no code-review e release-ops |
| Validação do relatório e registro no índice | `go tool pipeline-validate docs-ai/deliveries/DEL-065/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Validação da integridade do bump de versão entre CLI, MCP e plugin, preservação integral da estrutura de `docs/interactive/index.html` e prontidão SemVer (`minor`: `v0.14.1` → `v0.15.0`) com 0 dependências externas em `go.mod`.

**Sugestões recusadas:** Três melhorias não bloqueantes registradas para entregas futuras (fora do escopo estrito de release): alinhar o resumo da tabela do topo de `README.md` (L29/L496) com `kronk`/`-presets`; escapar `<add|next|done|fail|list>` pré-existente em `docs/interactive/index.html:1311`; e adicionar explicitamente `os.Getenv("KRONK_API_KEY")` ao slice `secrets` em hardening futuro.

# Final Checklist

- [x] `gofmt -l .` sem saída
- [x] `go build ./...` limpo
- [x] `go vet ./...` limpo
- [x] `go test ./...` verde
- [x] Escopo coberto por teste
- [x] Nada do fora-de-escopo foi implementado
- [x] Documentação dos módulos tocados atualizada
- [x] Delivery registrada no INDEX.md
