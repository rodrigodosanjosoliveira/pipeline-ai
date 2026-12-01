---
delivery_id: DEL-051
task_code: TASK-051
title: "Runner — Auto-trigger de govulncheck quando go.mod/go.sum mudarem"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

O sensor nativo de supply chain (`govulncheck`) só era executado pelo runner quando a flag `opts.IncludeVuln` era explicitamente habilitada pelo chamador. Caso `go.mod` ou `go.sum` fossem alterados sem que o operador ativasse a opção manualmente, a verificação de vulnerabilidades em dependências poderia ser omitida durante a execução do pipeline.

Esta delivery implementa o auto-trigger de `govulncheck` no runner sempre que alterações em `go.mod` ou `go.sum` forem detectadas no repositório Git, mantendo 100% uso da Go stdlib e comportamento fail-safe fora de repositórios Git.

# Escopo

- **Runner (`internal/runner/runner.go`):**
  - Função auxiliar `hasGoModChanges(rootDir string) bool` implementada 100% com Go stdlib e `exec.CommandContext` com timeout de 5s.
  - Verificação primária via `git status --porcelain -- go.mod go.sum` e fallback via `git diff --name-only main...HEAD -- go.mod go.sum`.
  - Comportamento fail-safe quando executado fora de repositórios Git ou em caso de erro/timeout do comando `git`.
  - Ativação automática de `IncludeVuln: true` no `sensor.RunWithOptions` quando `opts.IncludeVuln` for `false` e houver mudanças em `go.mod`/`go.sum`, registrando nota explicativa na mensagem do step `sensor`.
- **Testes (`internal/runner/runner_test.go`):**
  - `TestHasGoModChanges` com 6 subtestes cobrindo cenários de alteração em `go.mod`/`go.sum`, working tree limpo, branch diff e diretório fora de repositório Git.
  - `TestRunnerAutoVulnOnGoModChange` validando a ativação automática de `IncludeVuln` e o registro da nota na mensagem do step `sensor`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-051/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-051`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Alteração de superfície de segurança (`security_surface_paths`).
- Mudanças na implementação interna do sensor `govulncheck`.

# Implementação

1. **Runner (`internal/runner/runner.go`):**
   - Adicionada a função `hasGoModChanges(rootDir string) bool` utilizando `context.WithTimeout` (5s) e `exec.CommandContext` para checar alterações em `go.mod` e `go.sum` primeiro via `git status --porcelain -- go.mod go.sum` e, como fallback, via `git diff --name-only main...HEAD -- go.mod go.sum`, retornando `false` de forma segura fora de repositórios Git.
   - Integrada a detecção no fluxo do runner: quando `opts.IncludeVuln` é `false` e `hasGoModChanges` retorna `true`, o runner força `IncludeVuln: true` em `sensor.RunWithOptions` e anexa a nota correspondente à mensagem do step `sensor`.
2. **Testes (`internal/runner/runner_test.go`):**
   - Adicionado `TestHasGoModChanges` com 6 subtestes cobrindo os caminhos de detecção e fail-safe.
   - Adicionado `TestRunnerAutoVulnOnGoModChange` validando o disparo automático de `govulncheck` e a mensagem do step `sensor`.

**Arquivos alterados:**
- `internal/runner/runner.go` — `hasGoModChanges` (stdlib, timeout 5s, fail-safe) e auto-trigger de `IncludeVuln` no `sensor.RunWithOptions`
- `internal/runner/runner_test.go` — `TestHasGoModChanges` (6 subtestes) e `TestRunnerAutoVulnOnGoModChange`
- `docs-ai/deliveries/DEL-051/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-051`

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
100% PASS (incluindo TestHasGoModChanges com 6 subtestes e TestRunnerAutoVulnOnGoModChange)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| `hasGoModChanges` (`git status --porcelain`, fallback `git diff --name-only main...HEAD`, timeout 5s, fail-safe) | `internal/runner/runner_test.go` (`TestHasGoModChanges` — 6 subtestes) |
| Auto-trigger de `IncludeVuln: true` e nota na mensagem do step `sensor` | `internal/runner/runner_test.go` (`TestRunnerAutoVulnOnGoModChange`) |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-051/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Uso de `exec.CommandContext` com timeout de 5s para evitar bloqueios, fallback para diff contra `main...HEAD` e tratamento fail-safe fora de repositórios Git.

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
