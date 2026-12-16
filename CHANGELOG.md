# Changelog

Todas as mudanças notáveis neste projeto são documentadas neste arquivo, seguindo o padrão [Keep a Changelog](https://keepachangelog.com/pt-BR/1.0.0/) e [Semantic Versioning](https://semver.org/lang/pt-BR/).

## [0.15.0] - 2026-12-16

### Adicionado
- **Provider Nativo Kronk (`DEL-061`):** 3º provider nativo `ProviderKronk = "kronk"` em `internal/sensor/semantic` (100% Go stdlib `net/http`) integrando o endpoint local `/v1/decide` (`KRONK_ENDPOINT`, `KRONK_MODEL`, `KRONK_API_KEY`) nos modos `noul`, `choice` e `score`, exposto na CLI (`pipeline-ai eval -provider kronk`), no schema e na tool MCP `pipeline_eval_semantic`.
- **Batch de Múltiplos Presets (`DEL-062`):** Método `EvalBatchNoul` em `internal/sensor/semantic` (envio consolidado em 1 único request HTTP no `ProviderKronk` e fallback sequencial ordenado para `gemini`/`jev`) e flag `-presets` (ex.: `-presets yagni,minimalism`) em `pipeline-ai eval` e `pipeline-ai schema eval`.
- **Distribuição Multiplataforma & Compatibilidade `CLAUDE.md` (`DEL-063`):** Configuração GoReleaser v2 (`.goreleaser.yaml`, `CGO_ENABLED=0`, `linux`/`darwin`/`windows` × `amd64`/`arm64`, `checksums.txt`) e suporte nativo a `CLAUDE.md` na raiz do repositório e no scaffold (`pipeline-ai init` via `CLAUDE.md.tmpl`).
- **Workflow Seguro de Release Automática (`DEL-064`):** Novo workflow `.github/workflows/release.yml` acionado por tags SemVer estáveis (`v[0-9]+.[0-9]+.[0-9]+`), com gates pré-release obrigatórios (`verify`: `gofmt`, `go mod verify`, `go vet`, `go test -race`), publicação via `goreleaser/goreleaser-action@v6`, endurecimento `SEC-CI-01..04` e suíte de testes adversariais/fuzz em `cmd/pipeline-ai/release_workflow_test.go`.

### Documentação
- **Guia Interativo Atualizado (`DEL-065`):** `docs/interactive/index.html` sincronizado com `DEL-061` a `DEL-064` conforme regra D-46, acompanhado de atualização de `README.md`, `SECURITY.md` e bump para `v0.15.0`.

## [0.14.1] - 2026-12-11

### Corrigido
- **Correção (`DEL-060`):** `defaultCmdRunner` em `internal/pr/pr.go` agora separa `stdout` e `stderr` com `bytes.Buffer` via `cmd.Run()`, evitando que avisos do `gh` CLI no `stderr` (ex.: `hint: ...`) contaminem o JSON retornado em `pipeline-ai pr comments -json`.

## [0.14.0] - 2026-12-10

### Adicionado
- **Classificador Híbrido Determinístico (`DEL-053`):** Novo pacote `internal/triage` (zero tokens) e subcomando `pipeline-ai triage classify` (`-text`, `-paths`, `-labels`, `-dir`, `-json`) com classificação de tipo, detecção de superfície de segurança, sugestão de módulos/skills e **Clarity Gate**.
- **PR Review Resolver (`DEL-054`):** Novo pacote `internal/pr`, subcomando `pipeline-ai pr comments -json` (coleta via `gh` com classificação determinística `blocker`/`suggestion`/`question`/`nitpick` e Bounded Output) e nova skill `pr-resolver`.
- **Isolamento via `git worktree` (`DEL-055`):** Flags `-worktree` em `pipeline-ai delivery open` e `-remove-worktree` em `delivery close`, persistindo `worktree_path` e `branch` em `ActiveDelivery`.
- **Fila Leve em JSON (`DEL-056`):** Novo pacote `internal/queue` (`.pipeline-state/queue.json`, zero SQLite) e subcomando `pipeline-ai queue <add|next|done|fail|list>` com priorização fixa (`resolve_pr > finalize > implement`) e circuit breaker automático (`blocked` ao atingir `max_attempts`).
- **Gemini 4 Neon & Carbon na Thinking Tier Matrix (`DEL-057`):** Campo `routing_profile` (`hydrogen` / `neon` / `carbon`) em `internal/config`, `ModelRoutingForProfile`, mapeamento de `pr-resolver` e exposição em `pipeline://routing`.

### Documentação
- **Guia Interativo Atualizado (`DEL-058`):** `docs/interactive/index.html` sincronizado com todas as entregas `DEL-050` a `DEL-057` (regra D-46).

## [0.13.0] - 2026-12-01

### Adicionado
- **Ciclo Gemini 4 Hydrogen & Telemetria por Provider/Modelo (`DEL-043`, `DEL-050`):** `RecordSemanticEvalWithProvider`, agregação `ByProvider`/`ByModel`, gate semântico advisory (`-semantic-gate`), resource MCP `pipeline://routing` e cards de breakdown determinístico por Provider e Modelo no Dashboard Generative UI.
- **Supply Chain Security (`DEL-045`, `DEL-051`):** Sensor nativo `govulncheck` (`-vuln` / `include_vuln`, `StatusSkip` gracioso, `BoundOutput`) e auto-trigger automático no `runner` quando `go.mod` ou `go.sum` mudarem no working tree ou no diff contra `main`.
- **Modo Read-Only `-dry-run` (`DEL-048`, D-47):** Preview JSON não-destrutivo em `init`, `sync` e `plugin install` (`PlanInit`, `PlanSync`, `PlanInstallToDir`).
- **Community Standards:** Adicionados `CODE_OF_CONDUCT.md`, `SECURITY.md` e `ACCESSIBILITY.md`.

### Documentação
- **Guia Interativo & Documentação Viva (`DEL-046`, `DEL-047`, `DEL-044`, `DEL-049`):** Guia passo a passo autocontido em `docs/interactive/index.html` publicado em GitHub Pages (`deploy-pages.yml`), regra D-46 em `docs-update`, e artigos técnicos/infográficos (Gemini 4 Hydrogen e Guia Interativo).

## [0.12.0] - 2026-11-26

### Adicionado
- **Bounded Output, Smart Test Filtering & Partial Results (`DEL-037`, D-39):** Teto padrão de 8 KB por sensor (`-max-output-bytes`, `-verbose-output`), supressão de blocos `--- PASS`/`--- SKIP` em testes aprovados, preservação integral de `--- FAIL` e metadados explícitos (`truncated`, `total_bytes`, `omitted_bytes`, `failed_tests`) na CLI e MCP (`pipeline_run_sensors`, `pipeline_run_pipeline`).
- **Agent Mode, Detecção de TTY & Cobertura JSON Integral (`DEL-038`, D-40):** Flags globais `-agent` / `-no-agent` e variáveis `PIPELINE_AGENT_MODE` / `AI_AGENT`, detecção de terminal via `isTTY` (`os.ModeCharDevice`), hardening não-interativo no `init` (`-non-interactive`, `-json`) e saída JSON estruturada em 100% dos subcomandos (`version`, `delivery status`, `module list`, `plugin verify`, `plugin install`, `sync`, `init`).
- **Gemini 4 Hydrogen Routing & Native Semantic Provider (`DEL-039`, D-41):** Matriz `model_routing` em `.pipeline-ai.json` (`DefaultModelRouting` e `ResolveSkillModel`) exposta em `pipeline://catalog`, e provider nativo `"gemini"` em `internal/sensor/semantic`, `pipeline-ai eval` e `pipeline_eval_semantic` usando `generateContent`, `responseSchema`, `thinkingConfig.thinkingLevel` e header `x-goog-api-key` em 100% Go stdlib.
- **Discovery & Schema Introspection (`DEL-040`, D-42):** Subcomando `pipeline-ai schema [comando]` e flag global `-schema` / `--schema` com catálogo declarativo (`cmd/pipeline-ai/schema.go`) de flags globais, variáveis de ambiente e todos os 17 comandos sem efeitos colaterais.
- **Helpful Errors & Guided Recovery (`DEL-041`, D-43):** Sugestão automática de comandos por distância de Levenshtein (`suggestCommand`), respostas estruturadas (`cause`, `hint`, `fix_command`) na CLI (`writeCLIError`) e no servidor MCP (`sendToolError`).

### Documentação
- **Ajustes no 5º Artigo Técnico (`DEL-036`):** Ajustes de formatação e legibilidade no pacote do 5º artigo técnico (`post-feed-linkedin-yagni.txt`).

## [0.11.0] - 2026-11-09

### Adicionado
- **Decision Ladder Anti-Overengineering (`DEL-034`):** Escada de decisão de 5 degraus (`1. YAGNI → 2. Reuso no repo → 3. Stdlib → 4. Dependência já instalada → 5. Código novo mínimo`) incorporada nas skills `architecture-guardrails`, `dev-implementation` e `code-reviewer` (em `.agents/skills/`, templates embutidos de `scaffold` e `plugin/skills/`).
- **Debt Ledger Determinístico (`internal/debt` — `DEL-034`):** Novo pacote em Go 1.24 puro (`ParseComment` e `ScanDir`) para rastrear atalhos deliberados de engenharia anotados com `// shortcut: <limite> | upgrade: <gatilho>`, blindado por `FuzzParseComment`.
- **Subcomando CLI `pipeline-ai debt` e Tool MCP `pipeline_list_debt` (`DEL-034`):** Listagem determinística do inventário de atalhos deliberados em formato legível ou JSON (`-json`), ignorando arquivos `*_test.go` e diretórios ocultos/`vendor`/`node_modules`.
- **Preset Semântico YAGNI (`pipeline-ai eval -preset yagni` — `DEL-034`):** Função `semantic.ResolvePreset` (`yagni`, `minimalism`, `ponytail`) integrada à CLI (`-preset`) e à tool MCP `pipeline_eval_semantic` (`preset`).
- **Seção Debt Ledger e Painel Jev no Dashboard Generative UI (`DEL-032`, `DEL-034`):** Painel de telemetria semântica Jev (`SemanticSummary`) na Aba 1 e seção "Atalhos Deliberados (Debt Ledger)" no HTML e Markdown do `pipeline-ai dashboard`.
- **Integração Automática de `EventGate`, `delivery close` e MTTR Inferido nas Métricas DORA (`DEL-033`):** Síntese automática de métricas DORA a partir de eventos do `pipeline-ai run`, registro automático em `pipeline-ai delivery close` (`RecordDeliveryClose`) e cálculo automático de `TimeToRestore` (MTTR) em transições `EventGate(fail → pass)`.
- **5º Artigo Técnico Oficial (`DEL-035`):** Pacote completo em `docs-ai/artigos/artigo-governanca-anti-overengineering-yagni.*` (PT-BR Markdown, LinkedIn HTML sem tabelas, Dev.to EN e post de feed).

## [0.10.0] - 2026-11-05

### Adicionado
- Primitivas semânticas calibradas `EvalChoice` (`/v1/choice` com trava anti-alucinação `SEC-01`) e `EvalScore` (`/v1/score` com dupla trava `SEC-02`) em `internal/sensor/semantic` (`DEL-029`).
- Telemetria semântica (`SemanticEvalEvent` e `SemanticSummary`) acoplada às métricas DORA e 4º artigo técnico oficial (`DEL-029`, `DEL-030`).

### Corrigido
- Resolução recursiva de symlinks ancestrais no macOS (`resolveSymlinkAncestors`) em `internal/config` (`DEL-028`).
