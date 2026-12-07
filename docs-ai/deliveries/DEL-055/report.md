---
delivery_id: DEL-055
task_code: TASK-055
title: "Isolamento via git worktree em delivery open e delivery close"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Durante entregas paralelas ou sessões autônomas de agentes, trabalhar diretamente no diretório principal do repositório pode gerar conflitos de arquivos não commitados e dificultar a limpeza do ambiente após o fechamento da delivery.

Esta delivery adiciona suporte opcional a isolamento de entregas em `git worktree` (100% Go stdlib, execução direta de `git` sem shell e com timeout de 15s), persistindo `worktree_path` e `branch` no estado da delivery ativa (`ActiveDelivery`) e expondo o fluxo no CLI via `pipeline-ai delivery open -worktree`, `pipeline-ai delivery close -remove-worktree`, `pipeline-ai delivery status` e `pipeline-ai schema delivery`.

# Escopo

- **Estado e Worktree (`internal/state/state.go`, `internal/state/worktree.go`, `internal/state/worktree_test.go`):**
  - Extensão de `ActiveDelivery` com os campos persistidos `worktree_path` e `branch`.
  - Implementação de `CreateWorktree`, `RemoveWorktree` e `OpenWithWorktree` em `internal/state`, utilizando 100% Go stdlib (`os/exec` direto no binário `git`, sem shell, com timeout de 15s).
  - Suíte de testes unitários cobrindo criação/remoção de worktree, persistência dos campos e tratamento de erro fora de repositório Git.
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/main_test.go`, `cmd/pipeline-ai/schema.go`):**
  - Flag `-worktree` em `pipeline-ai delivery open`.
  - Flag `-remove-worktree` em `pipeline-ai delivery close`.
  - Exibição de `worktree_path` e `branch` em `pipeline-ai delivery status`.
  - Atualização do catálogo de introspecção em `pipeline-ai schema delivery`.
  - Testes de CLI cobrindo o schema de delivery com worktree.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-055/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-055`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Alteração de superfície de segurança (`security_surface_paths`).
- Remoção forçada ou automática de worktrees sem a flag explícita `-remove-worktree`.

# Implementação

1. **Persistência de Worktree no Estado (`internal/state/state.go`):**
   - Adicionados os campos `worktree_path` e `branch` à estrutura `ActiveDelivery` para rastrear o worktree associado à delivery ativa.
2. **Gerenciamento de Git Worktree (`internal/state/worktree.go`):**
   - Implementadas `CreateWorktree`, `RemoveWorktree` e `OpenWithWorktree` com invocação direta do binário `git` (sem shell) e timeout de 15 segundos.
3. **Testes de Worktree (`internal/state/worktree_test.go`):**
   - Adicionados `TestCreateAndRemoveWorktree`, `TestOpenWithWorktreePersistsFields` e `TestCreateWorktreeOutsideGitRepoFails`.
4. **CLI e Introspecção (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`, `cmd/pipeline-ai/main_test.go`):**
   - Integradas as flags `-worktree` (`delivery open`) e `-remove-worktree` (`delivery close`), além da exibição em `delivery status`.
   - Atualizado `pipeline-ai schema delivery` e validado em `TestCLIDeliveryWorktreeSchema`.

**Arquivos alterados:**
- `internal/state/state.go` — Campos `worktree_path` e `branch` em `ActiveDelivery`
- `internal/state/worktree.go` — `CreateWorktree`, `RemoveWorktree` e `OpenWithWorktree` (Go stdlib, sem shell, timeout 15s)
- `internal/state/worktree_test.go` — Testes unitários de criação, remoção, persistência e erro fora de repositório Git
- `cmd/pipeline-ai/main.go` — Flags `-worktree` / `-remove-worktree` e saída em `delivery status`
- `cmd/pipeline-ai/main_test.go` — Teste `TestCLIDeliveryWorktreeSchema`
- `cmd/pipeline-ai/schema.go` — Atualização de `pipeline-ai schema delivery`
- `docs-ai/deliveries/DEL-055/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-055`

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
100% PASS (incluindo TestCreateAndRemoveWorktree, TestOpenWithWorktreePersistsFields, TestCreateWorktreeOutsideGitRepoFails e TestCLIDeliveryWorktreeSchema)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Criação e remoção de `git worktree` (stdlib, sem shell, timeout 15s) | `TestCreateAndRemoveWorktree` (`internal/state/worktree_test.go`) |
| Persistência de `worktree_path` e `branch` em `ActiveDelivery` via `OpenWithWorktree` | `TestOpenWithWorktreePersistsFields` (`internal/state/worktree_test.go`) |
| Falha controlada ao criar worktree fora de repositório Git | `TestCreateWorktreeOutsideGitRepoFails` (`internal/state/worktree_test.go`) |
| Flags `-worktree`, `-remove-worktree`, `delivery status` e `pipeline-ai schema delivery` | `TestCLIDeliveryWorktreeSchema` (`cmd/pipeline-ai/main_test.go`) |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-055/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Implementação 100% em Go stdlib sem shell, timeout de 15s nas chamadas ao `git`, persistência de `worktree_path` e `branch` em `ActiveDelivery` e cobertura de schema em `pipeline-ai schema delivery`.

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
