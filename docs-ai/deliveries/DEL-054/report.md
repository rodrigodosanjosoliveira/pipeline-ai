---
delivery_id: DEL-054
task_code: TASK-054
title: "PR Review Resolver — pipeline-ai pr comments e Skill pr-resolver"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Após a abertura de um Pull Request, o ciclo de revisão frequentemente acumula comentários distribuídos em threads e falhas em checks de CI. Sem uma coleta estruturada e classificação determinística de severidade, agentes e desenvolvedores perdem tempo navegando manualmente no GitHub para priorizar bloqueios, sugestões e nitpicks.

Esta delivery implementa o pacote `internal/pr` (100% Go stdlib), o subcomando CLI `pipeline-ai pr comments` (com suporte a `-pr` e `-json`), o registro de introspecção `pipeline-ai schema pr` e a skill `pr-resolver` (em `.agents/skills/pr-resolver/SKILL.md` e `plugin/skills/pr-resolver/SKILL.md`).

# Escopo

- **Pacote `internal/pr` (`internal/pr/pr.go`, `internal/pr/pr_test.go`):**
  - Coleta de comentários não resolvidos e status de checks de Pull Requests via GitHub CLI (`gh`).
  - Classificação determinística de severidade (`blocker`, `suggestion`, `nitpick`) e contagem de `failing_checks`.
  - Suíte de testes unitários table-driven cobrindo parsing, classificação e formatação.
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/main_test.go`, `cmd/pipeline-ai/schema.go`):**
  - Subcomando `pipeline-ai pr comments` com suporte às flags `-pr` e `-json`.
  - Registro do schema `pr` em `cmd/pipeline-ai/schema.go` (`pipeline-ai schema pr`).
  - Testes de integração do CLI em `cmd/pipeline-ai/main_test.go`.
- **Skill `pr-resolver` (`.agents/skills/pr-resolver/SKILL.md`, `plugin/skills/pr-resolver/SKILL.md`):**
  - Skill dedicada para coletar comentários/checks via `pipeline-ai pr comments -json`, priorizar `failing_checks > 0` e `severity: "blocker"`, aplicar correções respeitando os gates obrigatórios, commitar/pushar e responder aos revisores emitindo o `HANDOFF CONTRACT`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-054/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-054`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Alteração de superfície de segurança (`security_surface_paths`).
- Resolução automática de threads diretamente na API do GitHub sem validação humana/gates.

# Implementação

1. **Coletor e Classificador de PR (`internal/pr/pr.go`):**
   - Implementado o pacote `internal/pr` para consultar comentários não resolvidos e checks de um Pull Request, classificando cada apontamento por severidade (`blocker`, `suggestion`, `nitpick`) e consolidando `failing_checks`.
2. **Testes Unitários (`internal/pr/pr_test.go`):**
   - Adicionados testes table-driven validando parsing de comentários, detecção de checks falhos e classificação de severidade.
3. **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`, `cmd/pipeline-ai/main_test.go`):**
   - Exposto o subcomando `pipeline-ai pr comments` com flags `-pr` e `-json`.
   - Registrado o comando no catálogo de introspecção (`pipeline-ai schema pr`).
   - Adicionados testes do subcomando em `cmd/pipeline-ai/main_test.go`.
4. **Skill `pr-resolver` (`.agents/skills/pr-resolver/SKILL.md` e `plugin/skills/pr-resolver/SKILL.md`):**
   - Criada a skill `pr-resolver` de forma idêntica no workspace e no pacote de plugin, seguindo o padrão YAML e de procedimento das skills do `pipeline-ai`.

**Arquivos alterados:**
- `internal/pr/pr.go` — Coleta e classificação de comentários não resolvidos e checks de Pull Requests
- `internal/pr/pr_test.go` — Suíte de testes unitários do pacote `internal/pr`
- `cmd/pipeline-ai/main.go` — Subcomando `pipeline-ai pr comments` (`-pr`, `-json`)
- `cmd/pipeline-ai/main_test.go` — Testes de CLI para `pipeline-ai pr comments`
- `cmd/pipeline-ai/schema.go` — Registro de schema `pr` (`pipeline-ai schema pr`)
- `.agents/skills/pr-resolver/SKILL.md` — Skill `pr-resolver` no workspace
- `plugin/skills/pr-resolver/SKILL.md` — Skill `pr-resolver` no plugin
- `docs-ai/deliveries/DEL-054/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-054`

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
100% PASS (incluindo internal/pr e cmd/pipeline-ai)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Coleta de comentários não resolvidos, checks falhos e classificação de severidade (`blocker`, `suggestion`, `nitpick`) | `internal/pr/pr_test.go` |
| Subcomando `pipeline-ai pr comments` (`-pr`, `-json`) e schema `pipeline-ai schema pr` | `cmd/pipeline-ai/main_test.go` |
| Skill `pr-resolver` idêntica em `.agents/skills/pr-resolver/SKILL.md` e `plugin/skills/pr-resolver/SKILL.md` | Revisão estrutural e diff |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-054/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Implementação 100% em Go stdlib sem dependências externas, saída JSON estruturada via `-json`, exposição de schema em `pipeline-ai schema pr` e sincronização da skill `pr-resolver` entre `.agents/skills/` e `plugin/skills/`.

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
