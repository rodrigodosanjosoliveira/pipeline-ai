---
delivery_id: DEL-063
task_code: TASK-063
title: "Distribuição Multiplataforma (.goreleaser.yaml) e Compatibilidade CLAUDE.md no Scaffold"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Adição de configuração GoReleaser v2 (`.goreleaser.yaml`) na raiz do repositório para distribuição multiplataforma de binários estáticos (`CGO_ENABLED=0`) para `linux`, `darwin` e `windows` em `amd64` e `arm64`, além de compatibilidade nativa com `CLAUDE.md` tanto na raiz do repositório quanto no scaffold (`pipeline-ai init`) por meio do template `internal/scaffold/templates/CLAUDE.md.tmpl` referenciando `[AGENTS.md](./AGENTS.md)` como fonte única da verdade.

# Escopo

- **Distribuição Multiplataforma (`.goreleaser.yaml`):**
  - Configuração GoReleaser v2 (`version: 2`, `project_name: pipeline-ai`) com build de `./cmd/pipeline-ai` (`CGO_ENABLED=0`, `goos: [linux, darwin, windows]`, `goarch: [amd64, arm64]`, `ldflags: [-s -w]`).
  - Empacotamento em `tar.gz` com override para `zip` no `windows`, incluindo `README.md`, `LICENSE` e `CHANGELOG.md`.
  - Checksums em `checksums.txt` e changelog ordenado (`sort: asc`) filtrando commits `^docs:`, `^test:` e `^chore:`.
- **Compatibilidade `CLAUDE.md` (`CLAUDE.md`, `internal/scaffold/`):**
  - Criação de `CLAUDE.md` na raiz do repositório no mesmo formato conciso de `GEMINI.md`, referenciando `[AGENTS.md](./AGENTS.md)`.
  - Criação do template `internal/scaffold/templates/CLAUDE.md.tmpl` e registro no `internal/scaffold/scaffold.go`.
  - Cobertura de testes em `internal/scaffold/scaffold_test.go` garantindo geração de `CLAUDE.md` pelo scaffold.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-063/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-063` com status `concluida`.

**Fora de escopo:**
- Adição de dependências externas em `go.mod`/`go.sum`.
- Alteração de superfície de segurança (`security_surface_paths`).
- Alteração de workflows de CI/CD ou publicação automática de release.

# Implementação

1. **`.goreleaser.yaml`:** Criada configuração GoReleaser v2 na raiz do repositório para cross-compilação sem CGO (`linux`, `darwin`, `windows` × `amd64`, `arm64`), empacotamento (`tar.gz` / `zip` no Windows), `checksums.txt` e filtro de changelog.
2. **`CLAUDE.md`:** Criado arquivo na raiz do repositório no formato conciso de `GEMINI.md`, apontando para `[AGENTS.md](./AGENTS.md)` como fonte única da verdade.
3. **`internal/scaffold/templates/CLAUDE.md.tmpl` e `internal/scaffold/scaffold.go`:** Adicionado template `CLAUDE.md.tmpl` e geração automática de `CLAUDE.md` durante o scaffold.
4. **`internal/scaffold/scaffold_test.go`:** Adicionados testes unitários validando a geração e o conteúdo de `CLAUDE.md` pelo scaffold.
5. **`docs-ai/deliveries/DEL-063/report.md` e `docs-ai/deliveries/INDEX.md`:** Criado o relatório da delivery e registrada a `DEL-063` no índice.

**Arquivos alterados:**
- `.goreleaser.yaml` — Configuração GoReleaser v2 para distribuição multiplataforma
- `CLAUDE.md` — Guia conciso para Claude Code referenciando `AGENTS.md`
- `internal/scaffold/templates/CLAUDE.md.tmpl` — Template de `CLAUDE.md` para o scaffold
- `internal/scaffold/scaffold.go` — Inclusão de `CLAUDE.md` nos arquivos gerados pelo scaffold
- `internal/scaffold/scaffold_test.go` — Testes unitários do scaffold para `CLAUDE.md`
- `docs-ai/deliveries/DEL-063/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-063`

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
100% PASS (incluindo internal/scaffold)
$ go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-063/report.md
(exit 0 — aprovado)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Configuração GoReleaser v2 (`.goreleaser.yaml`) | Estrutura validada conforme especificação GoReleaser v2 (`version: 2`, `CGO_ENABLED=0`, multi-OS/arch) |
| `CLAUDE.md` na raiz e template no scaffold | `go test ./internal/scaffold/...` |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-063/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** nenhuma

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
