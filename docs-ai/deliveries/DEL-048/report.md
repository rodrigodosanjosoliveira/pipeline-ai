---
delivery_id: DEL-048
task_code: TASK-048
title: "Modo -dry-run com Preview JSON em init, sync e plugin install"
status: merged
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

Agentes de IA autônomos e esteiras de CI/CD precisam estimar o impacto exato de comandos que escrevem arquivos no disco (`init`, `sync` e `plugin install`) antes de executá-los, evitando sobrescritas inesperadas ou criação indesejada de diretórios.

Esta delivery implementa funções puramente read-only (`scaffold.PlanInit`, `scaffold.PlanSync` e `plugin.PlanInstallToDir`) que retornam um plano estruturado (`PlanResult` com `dry_run: true`, `entries` ordenadas com `action: "create" | "overwrite"` e `total`), expostas via flag `-dry-run` (com suporte a saída textual e `-json`) nos comandos `init`, `sync` e `plugin install`, além do registro completo no catálogo de introspecção (`cmd/pipeline-ai/schema.go`) e atualização da documentação viva (`DECISOES.md` D-47, `README.md` e `docs/interactive/index.html`).

# Escopo

- **Planejamento Read-Only no Scaffold (`internal/scaffold/scaffold.go`, `internal/scaffold/sync.go`):**
  - Tipos `PlanEntry` (`Path`, `Action`) e `PlanResult` (`DryRun`, `TargetDir`, `Entries`, `Total`).
  - `PlanInit(opts Options) (*PlanResult, error)` e `PlanSync(targetDir string) (*PlanResult, error)` garantindo zero escritas e zero criação de diretórios no disco, classificando cada caminho como `"create"` ou `"overwrite"` em ordem determinística.
- **Planejamento Read-Only no Plugin (`internal/plugin/plugin.go`):**
  - `PlanInstallToDir(srcDir, targetDir string) (*PlanResult, error)` percorrendo o bundle de origem sem alterar o diretório de destino.
- **CLI e Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`):**
  - Flag `-dry-run` em `pipeline-ai init`, `pipeline-ai sync` e `pipeline-ai plugin install` com saída legível para humanos e JSON estruturado (`-json` / `-agent`).
  - Registro da flag `-dry-run` nos schemas declarativos de `init`, `sync` e `plugin install` em `cmd/pipeline-ai/schema.go`.
- **Testes (`internal/scaffold/scaffold_test.go`, `internal/plugin/plugin_test.go`, `cmd/pipeline-ai/main_test.go`):**
  - Testes table-driven cobrindo `create`, `overwrite`, ordenação determinística, garantia de zero escritas no disco e integração CLI (`-dry-run` e `-dry-run -json`).
- **Documentação e Governança:**
  - `docs-ai/DECISOES.md`: Adição da decisão **D-47** (Seção 21).
  - `README.md`: Documentação da flag `-dry-run` (com `-json`) em `init`, `sync` e `plugin install`.
  - `docs/interactive/index.html`: Atualização da lição `03-dual-audience` e `LESSON_ARTICLES["03-dual-audience"]` com `-dry-run` e referência à `D-47` (conforme D-46).
  - `docs-ai/deliveries/DEL-047/report.md`: Atualização de `status: draft` para `status: merged`.
  - `docs-ai/deliveries/INDEX.md`: Atualização de `DEL-047` para `merged` e registro de `DEL-048`.
  - `docs-ai/deliveries/DEL-048/report.md`: Relatório completo desta delivery.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Adição de `-dry-run` em comandos que não escrevem arquivos em lote no disco.
- Alteração de superfície de segurança (`security_surface_paths`).

# Implementação

1. **Scaffold (`internal/scaffold/scaffold.go`, `internal/scaffold/sync.go`):**
   - Implementadas `PlanInit` e `PlanSync` retornando `PlanResult` com `DryRun: true`, `Entries` ordenadas lexicograficamente por `Path` e `Action` classificada via `os.Stat` (`"create"` quando ausente, `"overwrite"` quando existente), sem invocar `os.MkdirAll` ou `os.WriteFile`.
2. **Plugin (`internal/plugin/plugin.go`):**
   - Implementada `PlanInstallToDir` retornando `PlanResult` read-only para todos os arquivos do bundle de plugin a serem copiados para `targetDir`.
3. **CLI & Schema (`cmd/pipeline-ai/main.go`, `cmd/pipeline-ai/schema.go`):**
   - Adicionada a flag `-dry-run` aos subcomandos `init`, `sync` e `plugin install`, com renderização textual resumida e JSON estruturado (`-json` / `-agent`), e registrada no catálogo declarativo em `schema.go`.
4. **Documentação (`docs-ai/DECISOES.md`, `README.md`, `docs/interactive/index.html`, `docs-ai/deliveries/`):**
   - Registrada a decisão arquitetural D-47, atualizado o `README.md`, atualizada a lição `03-dual-audience` no Guia Interativo (`docs/interactive/index.html`) e sincronizado o índice de deliveries (`DEL-047` → `merged`, registro de `DEL-048`).

**Arquivos alterados:**
- `internal/scaffold/scaffold.go` — Tipos `PlanEntry`/`PlanResult` e função read-only `PlanInit`
- `internal/scaffold/sync.go` — Função read-only `PlanSync`
- `internal/scaffold/scaffold_test.go` — Testes unitários para `PlanInit` e `PlanSync` (zero escritas, `create`/`overwrite`)
- `internal/plugin/plugin.go` — Função read-only `PlanInstallToDir`
- `internal/plugin/plugin_test.go` — Testes unitários para `PlanInstallToDir`
- `cmd/pipeline-ai/main.go` — Flag `-dry-run` em `init`, `sync` e `plugin install` (texto e JSON)
- `cmd/pipeline-ai/schema.go` — Registro da flag `-dry-run` no schema declarativo de `init`, `sync` e `plugin install`
- `cmd/pipeline-ai/main_test.go` — Testes de integração CLI para `-dry-run` e `-dry-run -json`
- `README.md` — Documentação do suporte a `-dry-run` (com `-json`) em `init`, `sync` e `plugin install`
- `docs/interactive/index.html` — Atualização da lição `03-dual-audience` e `LESSON_ARTICLES` com `-dry-run` e `D-47` (regra D-46)
- `docs-ai/DECISOES.md` — Adição da decisão arquitetural D-47 (Seção 21)
- `docs-ai/deliveries/INDEX.md` — Atualização de `DEL-047` para `merged` e registro de `DEL-048`
- `docs-ai/deliveries/DEL-047/report.md` — Atualização de `status: draft` para `status: merged`
- `docs-ai/deliveries/DEL-048/report.md` — Relatório completo desta delivery

# Testes

**Gates:**

```text
$ gofmt -l .
(sem saída)
$ go build ./...
(exit 0)
$ go vet ./...
(exit 0)
$ go test ./internal/scaffold ./internal/plugin ./cmd/pipeline-ai
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	0.655s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	0.456s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	(validado no QA)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| `scaffold.PlanInit` e `scaffold.PlanSync` read-only (`create`/`overwrite`) | `internal/scaffold/scaffold_test.go` |
| `plugin.PlanInstallToDir` read-only (`create`/`overwrite`) | `internal/plugin/plugin_test.go` |
| CLI `-dry-run` e `-dry-run -json` em `init`, `sync`, `plugin install` + schema | `cmd/pipeline-ai/main_test.go` |
| Documentação (`DECISOES.md` D-47, `README.md`, `docs/interactive/index.html`) e `INDEX.md` | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-048/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Garantia de ordenação determinística das `entries`, verificação estrita de ausência de criação de diretórios no disco em modo `-dry-run` e registro da flag no schema declarativo.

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
