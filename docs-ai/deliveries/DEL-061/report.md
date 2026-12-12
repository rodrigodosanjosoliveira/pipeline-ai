---
delivery_id: DEL-061
task_code: TASK-061
title: "Provider Nativo Kronk (/v1/decide) no Sensor Semântico, CLI e MCP"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Adição do 3º provider nativo `ProviderKronk = "kronk"` no pacote `internal/sensor/semantic` (100% Go stdlib `net/http`, zero dependências externas), integrando-se diretamente ao endpoint local `/v1/decide` do servidor Kronk (`http://localhost:11435/v1/decide`, modelo default `chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0`). O provider suporta os três modos de avaliação calibrada (`noul`, `choice` e `score`), autenticação opcional via header `Authorization: Bearer` e configuração pelas variáveis de ambiente `KRONK_ENDPOINT`, `KRONK_MODEL` e `KRONK_API_KEY`, sendo exposto na CLI (`pipeline-ai eval -provider kronk`), na introspecção de schema (`cmd/pipeline-ai/schema.go`) e na tool MCP (`pipeline_eval_semantic`).

# Escopo

- **Sensor Semântico (`internal/sensor/semantic/types.go`, `internal/sensor/semantic/client.go`, `internal/sensor/semantic/semantic_test.go`):**
  - Definição do provider `ProviderKronk = "kronk"` e defaults de endpoint (`http://localhost:11435/v1/decide`) e modelo (`chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0`).
  - Suporte aos 3 modos de decisão (`noul`, `choice`, `score`) via `net/http` da stdlib, com header opcional `Authorization: Bearer` quando `KRONK_API_KEY` (ou `APIKey`) estiver definido.
  - Resolução de configuração via env vars `KRONK_ENDPOINT`, `KRONK_MODEL` e `KRONK_API_KEY`.
  - Cobertura de testes unitários com `httptest.Server` (`TestKronkProvider_EvalModes`).
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`):**
  - Exposição de `-provider kronk` no subcomando `pipeline-ai eval`.
  - Atualização da documentação e enums de schema em `cmd/pipeline-ai/schema.go` para incluir `kronk`.
- **Servidor MCP (`internal/mcp/server.go`):**
  - Exposição do provider `kronk` na ferramenta `pipeline_eval_semantic`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-061/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-061` com status `concluida`.

**Fora de escopo:**
- Adição de dependências externas em `go.mod`/`go.sum`.
- Alteração de superfície de segurança (`security_surface_paths`).
- Modificações em outros providers existentes (`jev`, `gemini`).

# Implementação

1. **`internal/sensor/semantic/types.go`:** Registrada a constante `ProviderKronk = "kronk"` e tipos/campos auxiliares para configuração e comunicação com o endpoint `/v1/decide` do Kronk.
2. **`internal/sensor/semantic/client.go`:** Implementado o cliente HTTP nativo (stdlib `net/http`) para o provider `kronk` suportando os modos `noul`, `choice` e `score`, defaults `http://localhost:11435/v1/decide` e `chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0`, envio condicional de `Authorization: Bearer <key>` e leitura de `KRONK_ENDPOINT`, `KRONK_MODEL` e `KRONK_API_KEY`.
3. **`internal/sensor/semantic/semantic_test.go`:** Adicionados testes table-driven (`TestKronkProvider_EvalModes`) cobrindo os três modos de avaliação, headers de autenticação opcional e resolução de defaults/env vars.
4. **`cmd/pipeline-ai/main.go` e `cmd/pipeline-ai/schema.go`:** Exposto o provider `kronk` na flag `-provider` de `pipeline-ai eval` e atualizado o schema de introspecção correspondente.
5. **`internal/mcp/server.go`:** Atualizada a definição e dispatch da ferramenta MCP `pipeline_eval_semantic` para aceitar o provider `kronk`.
6. **`docs-ai/deliveries/DEL-061/report.md` e `docs-ai/deliveries/INDEX.md`:** Criado o relatório da delivery e registrada a `DEL-061` no índice.

**Arquivos alterados:**
- `internal/sensor/semantic/types.go` — Constante `ProviderKronk` e contratos do provider Kronk
- `internal/sensor/semantic/client.go` — Implementação HTTP stdlib para `/v1/decide` (`noul`, `choice`, `score`), env vars e Bearer token opcional
- `internal/sensor/semantic/semantic_test.go` — Testes unitários do provider Kronk (`TestKronkProvider_EvalModes`)
- `cmd/pipeline-ai/main.go` — Suporte a `-provider kronk` em `pipeline-ai eval`
- `cmd/pipeline-ai/schema.go` — Atualização do schema de `eval` com o provider `kronk`
- `internal/mcp/server.go` — Exposição do provider `kronk` em `pipeline_eval_semantic`
- `docs-ai/deliveries/DEL-061/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-061`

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
100% PASS (incluindo TestKronkProvider_EvalModes)
$ go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-061/report.md
(exit 0 — aprovado)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Provider `kronk` nos modos `noul`, `choice` e `score` | `go test ./internal/sensor/semantic/...` (`TestKronkProvider_EvalModes`) |
| Env vars (`KRONK_ENDPOINT`, `KRONK_MODEL`, `KRONK_API_KEY`) e Bearer opcional | `go test ./internal/sensor/semantic/...` |
| CLI `pipeline-ai eval -provider kronk` e `schema.go` | `go test ./cmd/pipeline-ai/...` |
| MCP `pipeline_eval_semantic` com provider `kronk` | `go test ./internal/mcp/...` |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-061/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Implementação 100% em Go stdlib (`net/http`) sem dependências externas, mantendo paridade de contrato com os providers existentes (`noul`, `choice`, `score`) na CLI, no schema e no servidor MCP.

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
