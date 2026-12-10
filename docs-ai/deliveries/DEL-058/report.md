---
delivery_id: DEL-058
task_code: TASK-058
title: "Atualização do Guia Interativo (v0.14.0 — Triage, PR Resolver, Worktree, Queue & Gemini 4 Neon)"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Em cumprimento à regra de Documentação Viva (D-46), o guia interativo (`docs/interactive/index.html`) precisava ser atualizado para refletir as evoluções entregues entre as deliveries `DEL-050` e `DEL-057`, mantendo integralmente o layout, a sidebar desktop sempre visível, o SVG responsivo, o `document.title` dinâmico e todos os links de artigos existentes.

# Escopo

- **Guia Interativo (`docs/interactive/index.html`):**
  - **Módulo 01 (Governança — Triagem e Entrega/Orquestração):**
    - Inclusão de `pipeline-ai triage classify -text "..." -json` (classificador híbrido determinístico zero-token + Clarity Gate, `DEL-053`).
    - Inclusão de isolamento via worktree com `pipeline-ai delivery open -worktree` e `close -remove-worktree` (`DEL-055`).
    - Inclusão de `pipeline-ai pr comments -json` + skill `pr-resolver` (`DEL-054`) e orquestração em lote via `pipeline-ai queue <add|next|done|fail|list>` (`DEL-056`).
  - **Módulo 04 (Roteamento & Semântica — Família Gemini 4):**
    - Atualização da Thinking Tier Matrix para a família **Gemini 4 (Hydrogen → Neon → Carbon)** com `routing_profile` (`hydrogen` / `neon` / `carbon`) em `.pipeline-ai.json` e `pipeline://routing` (`DEL-057`).
  - **Módulo 05 (Supply Chain & Observabilidade — Sensores, Runner e Dashboard):**
    - Inclusão do auto-trigger de `govulncheck` no Runner quando `go.mod`/`go.sum` mudarem (`DEL-051`).
    - Atualização do passo de observabilidade destacando o breakdown semântico por Provider e Modelo no Dashboard Generative UI (`DEL-050`).
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-058/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-058` com status `concluida`.

**Fora de escopo:**
- Alteração de código Go (`internal/`, `cmd/`), `go.mod` ou `go.sum`.
- Alteração de superfície de segurança (`security_surface_paths`).
- Mudanças estruturais de CSS/layout, sidebar, SVG, `document.title` dinâmico ou links de artigos em `docs/interactive/index.html`.

# Implementação

1. **Atualização cirúrgica dos textos e diffs em `LESSONS` (`docs/interactive/index.html`):**
   - Módulo `01-governanca`: atualizados `checklist` e steps `Delivery TTL` e `Esteira` cobrindo `DEL-053`, `DEL-054`, `DEL-055` e `DEL-056`.
   - Módulo `04-gemini-hydrogen`: atualizados título, subtítulo, `checklist` e step `Tier Matrix` para refletir a família Gemini 4 (`hydrogen` / `neon` / `carbon`), `routing_profile` e `pipeline://routing` (`DEL-057`).
   - Módulo `05-supply-chain-dora`: atualizados os steps `Sensor -vuln` (auto-trigger de `govulncheck` em `go.mod`/`go.sum`, `DEL-051`) e `DORA & Tiers` (breakdown semântico por Provider e Modelo no Dashboard Generative UI, `DEL-050`).
2. **Registro da Delivery:**
   - Criado `docs-ai/deliveries/DEL-058/report.md` e registrada `DEL-058` em `docs-ai/deliveries/INDEX.md`.

**Arquivos alterados:**
- `docs/interactive/index.html` — Atualização dos passos do guia interativo cobrindo `DEL-050` a `DEL-057`
- `docs-ai/deliveries/DEL-058/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-058`

# Testes

**Gates:**

```text
$ go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-058/report.md
APROVADO
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| `DEL-053` (`triage classify`), `DEL-054` (`pr-resolver`), `DEL-055` (`worktree`), `DEL-056` (`queue`) no Módulo 01 | Edição verificada em `docs/interactive/index.html` |
| `DEL-057` (Gemini 4 Hydrogen → Neon → Carbon + `routing_profile` + `pipeline://routing`) no Módulo 04 | Edição verificada em `docs/interactive/index.html` |
| `DEL-051` (auto-trigger `govulncheck`) e `DEL-050` (breakdown semântico Provider/Modelo) no Módulo 05 | Edição verificada em `docs/interactive/index.html` |
| Validação determinística do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-058/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Alterações estritamente limitadas aos dados textuais de `LESSONS` em `docs/interactive/index.html`, preservando 100% do layout, sidebar, SVG, `document.title` dinâmico e links de artigos.

**Sugestões recusadas:** nenhuma

# Final Checklist

- [x] Layout, sidebar desktop, SVG responsivo, `document.title` e links preservados em `docs/interactive/index.html`
- [x] Conteúdo atualizado cobrindo `DEL-050` a `DEL-057`
- [x] Nada do fora-de-escopo foi implementado
- [x] `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-058/report.md` aprovado
- [x] Delivery registrada no INDEX.md
