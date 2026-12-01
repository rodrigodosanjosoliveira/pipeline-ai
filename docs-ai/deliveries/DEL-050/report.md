---
delivery_id: DEL-050
task_code: TASK-050
title: "Dashboard Generative UI — Breakdown Semântico por Provider e Modelo"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

O painel de telemetria semântica do Dashboard Generative UI já exibia métricas agregadas de avaliações semânticas (`DORA.Semantic`), mas não detalhava a distribuição por provedor (`ByProvider`) nem por modelo (`ByModel`). Sem esse detalhamento, dificultava-se a análise de uso entre providers e modelos configurados na esteira.

Esta delivery adiciona a visualização estruturada de breakdown semântico por provider e por modelo diretamente no template HTML do dashboard, mantendo renderização determinística, zero dependências externas e proteção nativa contra XSS via `html/template`.

# Escopo

- **Template e Helpers do Dashboard (`internal/dashboard/dashboard.go`):**
  - Struct `BreakdownItem` representando item de distribuição com rótulo, contagem e percentual proporcional.
  - Helper determinístico `sortedBreakdown` ordenando itens por contagem decrescente com desempate alfabético por nome.
  - Renderização dos cards **Distribuição por Provider** (`DORA.Semantic.ByProvider`) e **Distribuição por Modelo** (`DORA.Semantic.ByModel`) com barras proporcionais, percentuais, mensagem de fallback quando vazios e auto-escaping nativo via `html/template`.
- **Testes (`internal/dashboard/dashboard_test.go`):**
  - `TestRenderHTMLSemanticBreakdown` com 4 subtestes cobrindo renderização com dados, ordenação determinística (contagem decrescente + desempate alfabético), fallback para mapas vazios e proteção contra XSS via auto-escaping.
  - Cobertura de fuzzing com `FuzzRenderHTML`.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-050/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-050`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Alteração de superfície de segurança (`security_surface_paths`).
- Mudanças no formato de coleta ou persistência de telemetria semântica.

# Implementação

1. **Dashboard (`internal/dashboard/dashboard.go`):**
   - Adicionada a estrutura `BreakdownItem` e a função auxiliar `sortedBreakdown` para transformar mapas `map[string]int` em slices ordenados de forma determinística (maior contagem primeiro; em caso de empate, ordem alfabética crescente).
   - Atualizado o template HTML (`html/template`) para exibir os cards **Distribuição por Provider** (`DORA.Semantic.ByProvider`) e **Distribuição por Modelo** (`DORA.Semantic.ByModel`) com barras proporcionais, percentuais calculados, estado de fallback quando não há dados e escaping automático de HTML.
2. **Testes (`internal/dashboard/dashboard_test.go`):**
   - Adicionado `TestRenderHTMLSemanticBreakdown` com 4 subtestes validando ordenação, percentuais, fallback vazio e auto-escaping, além da execução de `FuzzRenderHTML`.

**Arquivos alterados:**
- `internal/dashboard/dashboard.go` — `BreakdownItem`, `sortedBreakdown` e cards de breakdown semântico por provider e modelo no template HTML
- `internal/dashboard/dashboard_test.go` — `TestRenderHTMLSemanticBreakdown` (4 subtestes) e `FuzzRenderHTML`
- `docs-ai/deliveries/DEL-050/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-050`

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
100% PASS (incluindo TestRenderHTMLSemanticBreakdown com 4 subtestes e FuzzRenderHTML)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| `BreakdownItem` e `sortedBreakdown` (ordenação decrescente + desempate alfabético) | `internal/dashboard/dashboard_test.go` (`TestRenderHTMLSemanticBreakdown`) |
| Cards **Distribuição por Provider** e **Distribuição por Modelo** com barras, percentuais e fallback vazio | `internal/dashboard/dashboard_test.go` (`TestRenderHTMLSemanticBreakdown`) |
| Auto-escaping nativo via `html/template` e robustez de renderização | `internal/dashboard/dashboard_test.go` (`TestRenderHTMLSemanticBreakdown`, `FuzzRenderHTML`) |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-050/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Ordenação determinística com desempate alfabético no `sortedBreakdown`, fallback explícito para mapas vazios e uso estrito de `html/template` para auto-escaping nativo.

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
