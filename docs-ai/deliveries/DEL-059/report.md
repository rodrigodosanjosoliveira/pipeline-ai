---
delivery_id: DEL-059
task_code: TASK-059
title: "Release v0.14.0 — Triage Classifier, PR Resolver, Git Worktree, JSON Queue & Gemini 4 Neon"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Consolidação da release **v0.14.0** do `pipeline-ai`, reunindo as entregas concluídas desde a `v0.13.0` (`DEL-053` a `DEL-058`): classificador híbrido determinístico de triage (`internal/triage` e `pipeline-ai triage classify`) com Clarity Gate, PR Review Resolver (`internal/pr`, `pipeline-ai pr comments -json` e skill `pr-resolver`), isolamento via `git worktree` em `delivery open`/`delivery close`, fila leve em JSON (`internal/queue` e `pipeline-ai queue`) com priorização fixa e circuit breaker automático, suporte a Gemini 4 Neon & Carbon na Thinking Tier Matrix (`routing_profile` e `ModelRoutingForProfile`) e atualização do Guia Interativo (`docs/interactive/index.html`) conforme regra D-46.

# Escopo

- **Changelog (`CHANGELOG.md`):**
  - Adição da seção `## [0.14.0] - 2026-12-10` consolidando as entregas `DEL-053` a `DEL-058`.
- **Documentação principal (`README.md`):**
  - Atualização das referências de versão estável de `v0.13.0` para `v0.14.0`.
- **Política de Segurança (`SECURITY.md`):**
  - Atualização da tabela de versões suportadas para `v0.14.x` / `main` e `< v0.14.0`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-059/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-059` com status `concluida`.

**Fora de escopo:**
- Alteração de código Go ou dependências em `go.mod`/`go.sum`.
- Alteração de superfície de segurança (`security_surface_paths`).
- Criação de tag Git ou publicação de release no GitHub (responsabilidade de `git-delivery`).

# Implementação

1. **`CHANGELOG.md`:** Adicionada a seção `## [0.14.0] - 2026-12-10` no topo do changelog seguindo o padrão Keep a Changelog e o estilo da `0.13.0`, agrupando os itens em `Adicionado` e `Documentação`.
2. **`README.md`:** Atualizadas as referências da versão atual de `v0.13.0` para `v0.14.0` (estado atual, comandos `go get -tool` / legados e título da seção de gestão de entregas).
3. **`SECURITY.md`:** Atualizada a tabela de versões suportadas para `v0.14.x` / `main` (suportada) e `< v0.14.0` (não suportada).
4. **`docs-ai/deliveries/DEL-059/report.md` e `docs-ai/deliveries/INDEX.md`:** Criado o relatório da delivery e registrada a `DEL-059` no índice.

**Arquivos alterados:**
- `CHANGELOG.md` — Adição da seção `## [0.14.0] - 2026-12-10`
- `README.md` — Atualização das referências de versão `v0.13.0` → `v0.14.0`
- `SECURITY.md` — Atualização da tabela de versões suportadas para `v0.14.x` / `< v0.14.0`
- `docs-ai/deliveries/DEL-059/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-059`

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
$ go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-059/report.md
(exit 0 — aprovado)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| `CHANGELOG.md` atualizado com seção `0.14.0` | Revisão manual do diff |
| `README.md` atualizado para `v0.14.0` | Revisão manual do diff |
| `SECURITY.md` atualizado para `v0.14.x` / `< v0.14.0` | Revisão manual do diff |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-059/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Consolidação fiel das entregas desde `v0.13.0` mantendo consistência com `CHANGELOG.md`, `README.md`, `SECURITY.md` e `INDEX.md`.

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
