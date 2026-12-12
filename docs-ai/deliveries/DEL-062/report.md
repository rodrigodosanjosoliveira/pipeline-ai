---
delivery_id: DEL-062
task_code: TASK-062
title: "Batch de Múltiplos Presets (-presets) em pipeline-ai eval e EvalBatchNoul"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Adição de avaliação semântica em lote (`EvalBatchNoul`) no pacote `internal/sensor/semantic` e exposição da flag `-presets` (ex.: `-presets yagni,minimalism`) no subcomando `pipeline-ai eval` e no schema de introspecção (`pipeline-ai schema eval`). No `ProviderKronk`, múltiplas `questions` sobre o mesmo `state` são enviadas em um único request HTTP para `/v1/decide`, reduzindo latência e overhead de rede; para `ProviderGemini` e `ProviderJev`, o método executa fallback sequencial ordenado preservando a ordem das perguntas. A entrega também contempla o refactor de `if/else if` para tagged `switch provider` (`QF1003`) em `cmd/pipeline-ai/main.go` e `internal/mcp/server.go`.

# Escopo

- **Sensor Semântico (`internal/sensor/semantic/client.go`, `internal/sensor/semantic/semantic_test.go`):**
  - Implementação de `(*Client).EvalBatchNoul(ctx, state, questions, threshold)` com envio em 1 único request HTTP no `ProviderKronk` (`/v1/decide` com múltiplas `questions` sobre o mesmo `state`).
  - Fallback sequencial ordenado para `ProviderGemini` e `ProviderJev`.
  - Cobertura de testes unitários com `httptest.Server` (`TestEvalBatchNoul_KronkSingleRequest`).
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/main_test.go`, `cmd/pipeline-ai/schema.go`):**
  - Exposição da flag `-presets` (ex.: `-presets yagni,minimalism`) no subcomando `pipeline-ai eval`.
  - Atualização da introspecção de schema em `cmd/pipeline-ai/schema.go` (`pipeline-ai schema eval`) para documentar `-presets`.
  - Cobertura de testes de CLI em `cmd/pipeline-ai/main_test.go` (`TestCLIEvalPresetsBatch`).
  - Refactor de `if/else if` para tagged `switch provider` (`QF1003`) em `cmd/pipeline-ai/main.go`.
- **Servidor MCP (`internal/mcp/server.go`):**
  - Refactor de `if/else if` para tagged `switch provider` (`QF1003`) em `internal/mcp/server.go`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-062/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-062` com status `concluida`.

**Fora de escopo:**
- Adição de dependências externas em `go.mod`/`go.sum`.
- Alteração de superfície de segurança (`security_surface_paths`).
- Batching nativo para modos `choice` e `score`.

# Implementação

1. **`internal/sensor/semantic/client.go`:** Implementado `(*Client).EvalBatchNoul(ctx, state, questions, threshold)` consolidando múltiplas `questions` sobre o mesmo `state` em um único request HTTP para `/v1/decide` no `ProviderKronk`, com fallback sequencial ordenado para `ProviderGemini` e `ProviderJev`.
2. **`internal/sensor/semantic/semantic_test.go`:** Adicionado teste unitário `TestEvalBatchNoul_KronkSingleRequest` validando o envio em 1 único request HTTP no `ProviderKronk` e o comportamento esperado de resposta em lote.
3. **`cmd/pipeline-ai/main.go` e `cmd/pipeline-ai/schema.go`:** Exposta a flag `-presets` (ex.: `-presets yagni,minimalism`) em `pipeline-ai eval` e documentada em `pipeline-ai schema eval`. Aplicado refactor de `if/else if` para tagged `switch provider` (`QF1003`) em `cmd/pipeline-ai/main.go`.
4. **`cmd/pipeline-ai/main_test.go`:** Adicionado teste `TestCLIEvalPresetsBatch` cobrindo a execução de `pipeline-ai eval -presets` em lote.
5. **`internal/mcp/server.go`:** Aplicado refactor de `if/else if` para tagged `switch provider` (`QF1003`).
6. **`docs-ai/deliveries/DEL-062/report.md` e `docs-ai/deliveries/INDEX.md`:** Criado o relatório da delivery e registrada a `DEL-062` no índice.

**Arquivos alterados:**
- `internal/sensor/semantic/client.go` — Implementação de `EvalBatchNoul` (single request no Kronk, fallback sequencial ordenado para Gemini/Jev)
- `internal/sensor/semantic/semantic_test.go` — Teste unitário `TestEvalBatchNoul_KronkSingleRequest`
- `cmd/pipeline-ai/main.go` — Flag `-presets` em `pipeline-ai eval` e refactor `switch provider` (`QF1003`)
- `cmd/pipeline-ai/main_test.go` — Teste `TestCLIEvalPresetsBatch`
- `cmd/pipeline-ai/schema.go` — Atualização do schema de `eval` com a flag `-presets`
- `internal/mcp/server.go` — Refactor `switch provider` (`QF1003`)
- `docs-ai/deliveries/DEL-062/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-062`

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
100% PASS (incluindo TestEvalBatchNoul_KronkSingleRequest e TestCLIEvalPresetsBatch)
$ go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-062/report.md
(exit 0 — aprovado)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| `EvalBatchNoul` em 1 request HTTP no `ProviderKronk` e fallback sequencial | `go test ./internal/sensor/semantic/...` (`TestEvalBatchNoul_KronkSingleRequest`) |
| CLI `pipeline-ai eval -presets` e `schema.go` | `go test ./cmd/pipeline-ai/...` (`TestCLIEvalPresetsBatch`) |
| Refactor tagged `switch provider` (`QF1003`) em CLI e MCP | `go vet ./...` e `go test ./...` |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-062/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Refactor de `if/else if` para tagged `switch provider` (`QF1003`) em `cmd/pipeline-ai/main.go` e `internal/mcp/server.go`, mantendo 100% de aderência à stdlib sem dependências externas.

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
