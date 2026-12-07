---
delivery_id: DEL-056
task_code: TASK-056
title: "Fila Leve em JSON (pipeline-ai queue) com Priorização e Circuit Breaker"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Em fluxos autônomos e entregas contínuas, múltiplos agentes e tarefas precisam de um mecanismo leve e determinístico de coordenação local sem depender de bancos externos ou serviços de mensageria.

Esta delivery introduz o pacote `internal/queue` (100% Go stdlib, com persistência atômica em `.pipeline-state/queue.json`), implementando priorização fixa (`resolve_pr > finalize > implement`, com desempate FIFO por `CreatedAt`) e circuit breaker automático (marcando itens como `blocked` ao atingir `max_attempts`, padrão 3). O recurso é exposto no CLI via `pipeline-ai queue <add|next|done|fail|list>` (`-dir`, `-json`, `-claim`, `-max-attempts`, `-reason`) e registrado em `pipeline-ai schema queue`.

# Escopo

- **Pacote de Fila (`internal/queue/queue.go`, `internal/queue/queue_test.go`):**
  - Implementação de fila leve em JSON (100% Go stdlib) com persistência atômica em `.pipeline-state/queue.json`.
  - Priorização fixa (`resolve_pr > finalize > implement`) e ordenação FIFO por `CreatedAt`.
  - Circuit breaker automático que transiciona itens para `blocked` ao atingir `max_attempts` (default `3`).
  - Suíte de testes unitários cobrindo 5 cenários (priorização, FIFO, claim, conclusão, falha e circuit breaker).
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/main_test.go`, `cmd/pipeline-ai/schema.go`):**
  - Subcomando `pipeline-ai queue <add|next|done|fail|list>` com suporte às flags `-dir`, `-json`, `-claim`, `-max-attempts` e `-reason`.
  - Registro do subcomando no catálogo de introspecção em `pipeline-ai schema queue`.
  - Teste de integração CLI `TestCLIQueue`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-056/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-056`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Alteração de superfície de segurança (`security_surface_paths`).
- Persistência em banco de dados externo ou broker distribuído.

# Implementação

1. **Fila Atômica com Priorização e Circuit Breaker (`internal/queue/queue.go`):**
   - Implementada a estrutura de fila persistida atomicamente em `.pipeline-state/queue.json` usando apenas a stdlib do Go.
   - Adicionada seleção determinística por prioridade fixa (`resolve_pr > finalize > implement`) com desempate FIFO por `CreatedAt`.
   - Implementado circuit breaker que marca o item como `blocked` ao atingir `max_attempts` (padrão `3`).
2. **Testes Unitários da Fila (`internal/queue/queue_test.go`):**
   - Cobertura completa dos 5 testes unitários validando adição, priorização, FIFO, claim, conclusão, falha e bloqueio automático pelo circuit breaker.
3. **CLI e Introspecção (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`, `cmd/pipeline-ai/main_test.go`):**
   - Exposto `pipeline-ai queue <add|next|done|fail|list>` com as flags `-dir`, `-json`, `-claim`, `-max-attempts` e `-reason`.
   - Registrado `queue` em `pipeline-ai schema queue` e validado via `TestCLIQueue`.

**Arquivos alterados:**
- `internal/queue/queue.go` — Fila leve em JSON (stdlib, persistência atômica em `.pipeline-state/queue.json`, priorização fixa, FIFO e circuit breaker)
- `internal/queue/queue_test.go` — Suíte de testes unitários da fila (5/5 PASS)
- `cmd/pipeline-ai/main.go` — Subcomando `pipeline-ai queue <add|next|done|fail|list>` e flags `-dir`, `-json`, `-claim`, `-max-attempts`, `-reason`
- `cmd/pipeline-ai/main_test.go` — Teste de CLI `TestCLIQueue`
- `cmd/pipeline-ai/schema.go` — Registro de `pipeline-ai schema queue`
- `docs-ai/deliveries/DEL-056/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-056`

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
100% PASS (incluindo internal/queue 5/5 PASS e TestCLIQueue)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Persistência atômica em `.pipeline-state/queue.json`, priorização fixa e FIFO | `internal/queue/queue_test.go` (5/5 PASS) |
| Circuit breaker automático (`blocked` ao atingir `max_attempts`, default 3) | `internal/queue/queue_test.go` (5/5 PASS) |
| Subcomando `pipeline-ai queue <add\|next\|done\|fail\|list>` e `pipeline-ai schema queue` | `TestCLIQueue` (`cmd/pipeline-ai/main_test.go`) |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-056/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Implementação 100% em Go stdlib com escrita atômica em `.pipeline-state/queue.json`, priorização determinística (`resolve_pr > finalize > implement`, FIFO por `CreatedAt`), circuit breaker configurável (`max_attempts` padrão 3) e cobertura de CLI/schema.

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
