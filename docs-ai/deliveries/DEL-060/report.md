---
delivery_id: DEL-060
task_code: TASK-060
title: "Fix pr comments stderr isolation + Release v0.14.1"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Correção de isolamento de `stderr` no `defaultCmdRunner` (`internal/pr/pr.go`) para evitar que avisos emitidos pelo `gh` CLI no `stderr` (ex.: `hint: ...`) contaminem a saída JSON de `pipeline-ai pr comments -json`, seguida do bump de versão e consolidação da release patch **v0.14.1**.

# Escopo

- **Correção em `internal/pr` (`internal/pr/pr.go`, `internal/pr/pr_test.go`):**
  - Separação explícita de `stdout` e `stderr` com `bytes.Buffer` via `cmd.Run()` no `defaultCmdRunner`, garantindo que apenas `stdout` seja retornado em sucesso e `stderr` seja preservado em caso de erro.
  - Cobertura de testes unitários para o comportamento de isolamento de `stderr`.
- **Bump de versão para `v0.14.1`:**
  - `cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/main_test.go`
  - `internal/mcp/server.go`, `internal/mcp/server_test.go`
  - `plugin/plugin.json`, `internal/plugin/plugin_test.go`
- **Documentação e Governança:**
  - `CHANGELOG.md`: Adição da seção `## [0.14.1] - 2026-12-11`.
  - `README.md`: Atualização das referências de versão estável `v0.14.0` → `v0.14.1`.
  - `docs-ai/deliveries/DEL-060/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-060` com status `concluida`.

**Fora de escopo:**
- Alteração de dependências em `go.mod`/`go.sum`.
- Alteração de superfície de segurança (`security_surface_paths`).
- Criação de tag Git ou publicação de release no GitHub (responsabilidade de `git-delivery`).

# Implementação

1. **`internal/pr/pr.go` e `internal/pr/pr_test.go`:** Refatorado `defaultCmdRunner` para usar `bytes.Buffer` separados para `cmd.Stdout` e `cmd.Stderr` com `cmd.Run()`, impedindo que avisos do `gh` CLI contaminem o JSON de `pipeline-ai pr comments -json`, com testes unitários correspondentes.
2. **Bump de versão `0.14.1`:** Atualizadas as referências de versão em `cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, `plugin/plugin.json` e seus respectivos testes (`cmd/pipeline-ai/main_test.go`, `internal/mcp/server_test.go`, `internal/plugin/plugin_test.go`).
3. **`CHANGELOG.md` e `README.md`:** Adicionada a seção `## [0.14.1] - 2026-12-11` no `CHANGELOG.md` e atualizadas as referências de `v0.14.0` para `v0.14.1` no `README.md`.
4. **`docs-ai/deliveries/DEL-060/report.md` e `docs-ai/deliveries/INDEX.md`:** Criado o relatório da delivery e registrada a `DEL-060` no índice.

**Arquivos alterados:**
- `internal/pr/pr.go` — Separação de `stdout` e `stderr` com `bytes.Buffer` via `cmd.Run()` em `defaultCmdRunner`
- `internal/pr/pr_test.go` — Testes de isolamento de `stderr` no runner
- `cmd/pipeline-ai/main.go` — Bump de versão para `0.14.1`
- `cmd/pipeline-ai/main_test.go` — Atualização de teste de versão para `0.14.1`
- `internal/mcp/server.go` — Bump de versão MCP para `0.14.1`
- `internal/mcp/server_test.go` — Atualização de teste de versão MCP para `0.14.1`
- `plugin/plugin.json` — Bump de versão do plugin para `0.14.1`
- `internal/plugin/plugin_test.go` — Atualização de teste de versão do plugin para `0.14.1`
- `CHANGELOG.md` — Adição da seção `## [0.14.1] - 2026-12-11`
- `README.md` — Atualização das referências de versão `v0.14.0` → `v0.14.1`
- `docs-ai/deliveries/DEL-060/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-060`

# Testes

**Gates:**

```text
$ gofmt -l .
(sem saída)
$ go build ./...
(exit 0)
$ go vet ./...
(exit 0)
$ go test ./...
100% PASS
$ go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-060/report.md
(exit 0 — aprovado)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Isolamento de `stdout`/`stderr` em `defaultCmdRunner` | `go test ./internal/pr/...` |
| Bump de versão `0.14.1` (CLI, MCP e Plugin) | `go test ./...` |
| `CHANGELOG.md` atualizado com seção `0.14.1` | Revisão manual do diff |
| `README.md` atualizado para `v0.14.1` | Revisão manual do diff |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-060/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Isolamento determinístico de `stderr` via `bytes.Buffer` em `cmd.Run()`, preservando a stdlib pura e mantendo a consistência das referências de versão `v0.14.1` em toda a base.

**Sugestões recusadas:** nenhuma

# Final Checklist

- [x] `gofmt -l .` sem saída
- [x] `go build ./...` limpo
- [x] `go vet ./...` limpo
- [x] `go test ./...` verde
- [x] Escopo coberto por teste
- [x] Nada do fora-de-escopo foi implementado
- [x] Documentação dos módulos tocados atualizada
- [x] Delivery registrada no INDEX.md
