---
delivery_id: DEL-053
task_code: TASK-053
title: "Classificador Híbrido Determinístico (pipeline-ai triage classify)"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

A triagem inicial de demandas (`pm-triage`) dependia exclusivamente de inferência via LLM para classificar o tipo da entrega, identificar superfície de segurança, sugerir módulos opcionais, montar o fluxo de skills e avaliar a clareza da descrição. Isso introduzia custo de tokens e não-determinismo em classificações que podem ser resolvidas de forma imediata e reproduzível por regras locais.

Esta delivery implementa um classificador híbrido determinístico em Go (`internal/triage`, 100% Go stdlib, zero tokens) e o expõe via CLI (`pipeline-ai triage classify`) e via introspecção de schema (`pipeline-ai schema triage`).

# Escopo

- **Classificador Determinístico (`internal/triage/triage.go`):**
  - Novo pacote `internal/triage` (100% Go stdlib, zero tokens) com `Classify(in Input, cfg *config.Config) Result`.
  - Classificação de tipo (`hotfix`, `fix`, `feat`, `refactor`, `docs`, `chore`, `unknown`).
  - Detecção de superfície de segurança (`RequireSecurity`, `SecurityReasons`) com base nos caminhos configurados e padrões da demanda.
  - Sugestão de módulos opcionais (`security-review`, `supply-chain-review`, `migration-reviewer`, `query-performance`, `release-ops`) e composição do fluxo de skills.
  - Avaliação de `ClarityGate` e sinalização de `NeedsLLM` para casos ambíguos ou que exigem refinamento semântico.
- **Testes do Classificador (`internal/triage/triage_test.go`):**
  - Suíte table-driven cobrindo classificação de tipos, detecção de superfície de segurança, sugestão de módulos, fluxo de skills, `ClarityGate` e `NeedsLLM`.
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/main_test.go`, `cmd/pipeline-ai/schema.go`):**
  - Subcomando `pipeline-ai triage classify` com flags `-text`, `-paths`, `-labels`, `-dir` e `-json`.
  - Registro do schema `triage` em `cmd/pipeline-ai/schema.go` (`pipeline-ai schema triage`).
  - Testes de integração do CLI (`TestCLITriageClassify`) em `cmd/pipeline-ai/main_test.go`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-053/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-053`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Chamadas externas a APIs de LLM (o classificador apenas sinaliza `NeedsLLM`).
- Alteração de superfície de segurança (`security_surface_paths`).

# Implementação

1. **Classificador (`internal/triage/triage.go`):**
   - Implementada a função `Classify(in Input, cfg *config.Config) Result` utilizando exclusivamente a Go stdlib.
   - Classifica o tipo da demanda (`hotfix`, `fix`, `feat`, `refactor`, `docs`, `chore`, `unknown`), avalia `RequireSecurity` e `SecurityReasons`, sugere módulos (`security-review`, `supply-chain-review`, `migration-reviewer`, `query-performance`, `release-ops`), monta o fluxo de skills e calcula `ClarityGate` e `NeedsLLM`.
2. **Testes Unitários (`internal/triage/triage_test.go`):**
   - Adicionados testes table-driven validando todos os tipos, regras de segurança, módulos sugeridos, fluxo de skills e critérios de `ClarityGate`/`NeedsLLM`.
3. **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`, `cmd/pipeline-ai/main_test.go`):**
   - Exposto o subcomando `pipeline-ai triage classify` suportando `-text`, `-paths`, `-labels`, `-dir` e `-json`.
   - Registrado o comando no catálogo de introspecção em `cmd/pipeline-ai/schema.go` (`pipeline-ai schema triage`).
   - Adicionado `TestCLITriageClassify` em `cmd/pipeline-ai/main_test.go`.

**Arquivos alterados:**
- `internal/triage/triage.go` — Classificador híbrido determinístico `Classify(in Input, cfg *config.Config) Result`
- `internal/triage/triage_test.go` — Suíte de testes unitários do pacote `internal/triage`
- `cmd/pipeline-ai/main.go` — Subcomando `pipeline-ai triage classify` (`-text`, `-paths`, `-labels`, `-dir`, `-json`)
- `cmd/pipeline-ai/main_test.go` — Teste de CLI `TestCLITriageClassify`
- `cmd/pipeline-ai/schema.go` — Registro de schema `triage` (`pipeline-ai schema triage`)
- `docs-ai/deliveries/DEL-053/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-053`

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
100% PASS (incluindo internal/triage e TestCLITriageClassify)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Classificação determinística (`hotfix`, `fix`, `feat`, `refactor`, `docs`, `chore`, `unknown`), `RequireSecurity`, `SecurityReasons`, módulos, fluxo, `ClarityGate` e `NeedsLLM` | `internal/triage/triage_test.go` |
| Subcomando `pipeline-ai triage classify` (`-text`, `-paths`, `-labels`, `-dir`, `-json`) e schema `pipeline-ai schema triage` | `cmd/pipeline-ai/main_test.go` (`TestCLITriageClassify`) |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-053/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Implementação 100% em Go stdlib sem dependências externas, saída estruturada via `-json` e exposição de schema em `pipeline-ai schema triage`.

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
