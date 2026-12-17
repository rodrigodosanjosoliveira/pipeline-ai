---
delivery_id: DEL-067
task_code: TASK-067
title: Full Repository Migration to Canonical English (CLI, Contracts, Skills, Templates, Docs & Interactive Guide)
type: chore
status: completed
require_security: true
require_migration: false
require_performance: false
date: 2026-12-16
---

# Context

`pipeline-ai` was originally authored in Brazilian Portuguese across its CLI usage/help text, Go runtime/error messages, handoff/report parsers, agent skills, embedded scaffold templates, plugin bundle, documentation, HTML dashboard, and interactive guide. Although all 20 CLI subcommand names, flag names, 13 MCP tool names, 5 MCP resource URIs, and `.pipeline-ai.json` config keys were already in English, international adoption required migrating the entire active repository surface to idiomatic English while preserving backward compatibility for legacy Portuguese delivery reports (`DEL-001`..`DEL-066`) and existing consumer projects.

# Scope

- **Core contracts & parsers (English canonical + legacy PT-BR compatibility):**
  - `internal/handoff`: canonical English keys (`FROM`, `TO`, `SCOPE`, `FILES`, `SECURITY_REQUIREMENTS`, `CONFIRMED`, `ASSUMPTIONS`, `RISKS`, `SIGNALS`, `NEXT`, `REASON`), `STATUS: ok | blocked`, English JSON struct tags, and English evasive-evidence detection while accepting legacy PT keys and `STATUS: bloqueado`.
  - `internal/report`, `internal/validate`, `internal/runner`, `cmd/pipeline-validate`: canonical English sections (`# Context`, `# Scope`, `# Implementation`, `# Tests`, `# Code Review`, `# Final Checklist`), `ERROR`/`WARNING` finding levels, `PASSED`/`FAILED` verdicts, and backward-compatible Portuguese section aliases.
  - `internal/triage`, `internal/sensor`, `internal/sensor/semantic`: full English keyword sets (retaining PT fallbacks in triage), translated `yagni` semantic preset prompt, and English runtime/safeguard messages.
- **CLI, schema, MCP server, and remaining Go packages:**
  - `cmd/pipeline-ai` (`main.go`, `schema.go`, tests), `cmd/pipeline-hook`, `cmd/pipeline-init`, `internal/{config,dashboard,debt,doctor,hook,mcp,metrics,plugin,pr,queue,scaffold,state}`: full translation of help text, schema descriptions, MCP tool/resource copy, HTML dashboard (`<html lang="en">`), error strings, comments, and unit/fuzz tests.
  - `pipeline://invariants` MCP resource prefers `docs-ai/01-GLOBAL-INVARIANTS.md` with legacy fallback to `docs-ai/01-INVARIANTES-GLOBAIS.md`.
- **Agent skills, rules, scaffold templates, and plugin bundle:**
  - Translated all 17 skills and 3 rules across `.agents/`, `plugin/`, and `internal/scaffold/templates/agents/`, fixing prior skill drift (adding `pr-resolver` to embedded templates) and adding `TestTemplatesAgentsSkillsParity` to enforce byte-for-byte parity.
  - Updated scaffold placeholders (`{{PROJECT_NAME}}`, `{{PROJECT_SUMMARY}}`, `{{DIRECTORY_TREE}}`) and dynamic skill count in `sync.go`.
- **Documentation, governance, GitHub templates/workflows, and Interactive Guide:**
  - Translated root docs (`README.md`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `CHANGELOG.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `ACCESSIBILITY.md`), `Taskfile.yml`, `.githooks/pre-push`, `.github/` templates, and human-readable step `name:` labels in `.github/workflows/{ci,release}.yml`.
  - Renamed and translated core `docs-ai/` files (`DECISIONS.md`, `01-GLOBAL-INVARIANTS.md`, `03-MODULE-QUICK-MAP.md`, `PROJECT-CREATION-GUIDE.md`, `pipeline-flow.mmd`), reorganized `docs-ai/artigos/` into `docs-ai/articles/` (with legacy PT-BR content archived under `docs-ai/articles/pt-br/`), and translated `docs/interactive/index.html` (`<html lang="en">`).

**Out of scope:**
- Historical delivery reports `docs-ai/deliveries/DEL-001` through `DEL-066` (preserved as immutable historical records; remain valid via backward-compatible aliases in `internal/report`).
- Re-rendering binary image assets (`docs-ai/pipeline-ai.png` and archived PT-BR covers in `docs-ai/articles/pt-br/`).
- Version bump / release tag (kept at `v0.15.0` with changes recorded under `[Unreleased]` in `CHANGELOG.md`).

# Implementation

1. Migrated protocol parsers (`internal/handoff`, `internal/report`, `internal/validate`, `internal/runner`, `internal/triage`, `internal/sensor`, `internal/sensor/semantic`) to canonical English with backward-compatible PT-BR parsing aliases and updated unit/fuzz tests.
2. Migrated all remaining internal packages (`config`, `dashboard`, `debt`, `doctor`, `hook`, `mcp`, `metrics`, `plugin`, `pr`, `queue`, `scaffold`, `state`) and all 4 binaries (`cmd/pipeline-ai`, `cmd/pipeline-hook`, `cmd/pipeline-init`, `cmd/pipeline-validate`).
3. Translated all 17 skills and 3 rules, synchronized `.agents/`, `plugin/`, and `internal/scaffold/templates/agents/` byte-for-byte, and added `TestTemplatesAgentsSkillsParity` in `internal/scaffold/sync_test.go`.
4. Renamed and translated core `docs-ai/` documentation (`DECISIONS.md`, `01-GLOBAL-INVARIANTS.md`, `03-MODULE-QUICK-MAP.md`, `PROJECT-CREATION-GUIDE.md`, `pipeline-flow.mmd`), moved English Dev.to articles to `docs-ai/articles/` and PT-BR articles/assets to `docs-ai/articles/pt-br/`, and updated cross-references across root docs, `CHANGELOG.md`, and `docs/interactive/index.html`.
5. Translated human-readable step/job `name:` strings in `.github/workflows/ci.yml` and `.github/workflows/release.yml` without modifying any trigger, permission, pinned action version, or execution command.

# Security

- **Security surface touched:** `.github/workflows/ci.yml` and `.github/workflows/release.yml`.
- **Audit verification:** Diff review confirmed that ONLY human-readable `name:` labels were translated; `on:`, `permissions:`, `concurrency:`, `runs-on:`, `timeout-minutes:`, `uses:`, `with:`, `run:`, `env:`, and `needs:` remain identical to `origin/main`.
- **Hardening gates preserved:** `TestReleaseWorkflowContract`, `TestCIWorkflowsHardening`, `TestReleaseWorkflowValidationAdversarial`, and `FuzzValidateReleaseWorkflow` in `cmd/pipeline-ai/release_workflow_test.go` all pass with `-race`, verifying `SEC-CI-01..04`, `persist-credentials: false`, least-privilege `permissions`, and secret redaction.
- **No new external dependencies:** `go.mod` was untouched; 100% Go standard library preserved.

# Tests

**Gates:**

```text
$ test -z "$(gofmt -l .)"
GOFMT: OK

$ go build ./...
BUILD: OK

$ go vet ./...
VET: OK

$ go test -race ./...
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	4.480s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook	1.053s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate	1.430s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config	1.133s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard	1.055s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor	1.166s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff	1.038s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp	2.647s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics	1.056s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report	1.187s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner	11.795s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	1.229s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor	5.865s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate	1.175s
TEST_RACE: OK

$ go run ./cmd/pipeline-ai doctor
Result: Environment validated successfully!

$ go run ./cmd/pipeline-ai plugin verify
Plugin bundle in "plugin" is valid [OK].

$ go run ./cmd/pipeline-validate --no-git docs-ai/deliveries/DEL-066/report.md
pipeline-validate: report.md
PASSED: no issues found.
```

# Code Review

**Blockers:** None.

**Accepted suggestions:**
- Added `TestTemplatesAgentsSkillsParity` in `internal/scaffold/sync_test.go` to prevent future drift across `.agents/skills/`, `plugin/skills/`, and `internal/scaffold/templates/agents/skills/`.
- Kept backward-compatible Portuguese aliases in `internal/handoff`, `internal/report`, `internal/triage`, and `internal/mcp` (`pipeline://invariants`) so legacy deliveries (`DEL-001`..`DEL-066`) and existing consumer repositories continue to validate cleanly.
- Updated `docs/interactive/index.html` article links from `docs-ai/artigos/` to `docs-ai/articles/` and aligned validator badge labels to `PASSED`.

**Rejected suggestions:** None.

# Final Checklist

- [x] `gofmt -l .` produced no output
- [x] `go build ./...` passed cleanly
- [x] `go vet ./...` passed cleanly
- [x] `go test -race ./...` passed across all packages
- [x] Scope covered by tests (including backward-compatibility and skill-parity tests)
- [x] Out-of-scope items were respected (historical `DEL-001`..`DEL-066` untouched)
- [x] Documentation and interactive guide updated across all touched modules
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
