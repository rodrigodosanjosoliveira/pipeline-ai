---
delivery_id: DEL-076
task_code: TASK-076
title: 8th Technical Article: Zero-Trust Governance for AI Coding Agents (Per-Agent RBAC, PreToolUse Hook Hardening & Tamper-Evident SHA-256 Audit Logs)
type: docs
status: in review
require_security: false
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-28
---

# Context

Across `v0.16.0` and `v0.17.0` (`DEL-069`, `DEL-070`, `DEL-072`, `DEL-073`, and `DEL-075`), `pipeline-ai` replaced prompt-only agent boundaries with a complete pure-Go Zero-Trust governance and tamper-evident audit stack: `O(P*N)` per-agent file-pattern RBAC (`agent_permissions`), `PreToolUse` hook bypass closure (default governance `immutable_paths`, asymmetric Unicode case-sensitivity, POSIX left-to-right 40-hop symlink resolution, target-path config discovery, 14 edit tools with multi-key extraction, and `pipeline-ai doctor` `CheckGovernanceHardening`), SHA-256 hash-chained JSONL decision auditing, cross-process OS file locking (`flock`/`LockFileEx`, `CGO_ENABLED=0`) with bounded rotated backup verification, an XSS-safe `html/template` Dashboard panel, and native MCP exposure (`pipeline_metrics_audit`). Although each delivery updated reference docs individually, the Technical Article Series (`docs-ai/articles/`) had no unified deep-dive article synthesizing this architecture, and `DEL-075` remained marked `in review` in `docs-ai/deliveries/INDEX.md`.

# Scope

- Write the 8th canonical English technical article (`docs-ai/articles/article-rbac-hook-hardening-audit-log-go-devto.md`) documenting the `v0.16.0`–`v0.17.0` security and audit architecture (`DEL-069`, `DEL-070`, `DEL-072`, `DEL-073`, and `DEL-075` MCP exposure via `pipeline_metrics_audit`), including verified code/config snippets, a Mermaid evaluation/audit flowchart, and a continuous fuzzing summary table.
- Register the 8th article in `README.md` under `## Technical Article Series (docs-ai/articles/)`.
- Link the 8th article in `docs/interactive/index.html` (`LESSON_ARTICLES["01-governance"]` and `LESSON_ARTICLES["05-supply-chain-dora"]`) per Rule D-46 and validate inline `<script>` syntax with JavaScriptCore (`jsc`).
- Reconcile `DEL-075` (`in review` -> `completed`) and register `DEL-076` (`docs`, `2026-12-28`, `in review`) in `docs-ai/deliveries/INDEX.md`.
- Produce and validate `docs-ai/deliveries/DEL-076/report.md` via `go tool pipeline-validate`.

**Out of scope:**
- Editing any Go source code, test files, `.pipeline-ai.json`, or CI workflows.
- Creating PT-BR translations, LinkedIn posts, or image assets (canonical English Dev.to Markdown per `DEL-067`).
- Updating `docs-ai/DECISIONS.md` (scheduled separately as `DEL-077`).

# Implementation

1. **Verified Technical Facts Against Source & Delivery Reports:** Cross-checked `docs-ai/deliveries/DEL-069/report.md`, `DEL-070/report.md`, `DEL-072/report.md`, `DEL-073/report.md`, `DEL-075/report.md`, `.pipeline-ai.json`, `internal/config/rbac.go`, `internal/hook/hook.go`, and `internal/audit/{audit.go,lock_unix.go,lock_windows.go}` before authoring so every package path, symbol name, constant, algorithm complexity, fuzz target, and execution count matches the codebase verbatim.
2. **Authored 8th Technical Article (`docs-ai/articles/article-rbac-hook-hardening-audit-log-go-devto.md`, 231 lines):** Structured in Dev.to canonical English style matching the series across 5 sections (Per-Agent RBAC `O(P*N)` DP globbing, `DEL-072` `PreToolUse` bypass closure & asymmetric Unicode case-sensitivity, `DEL-070` SHA-256 hash-chained canonical JSONL audit log, `DEL-073`/`DEL-075` pure-Go `CGO_ENABLED=0` OS locking + rotated backups + Dashboard/MCP observability with a quoted-label Mermaid flowchart, and continuous fuzzing verification table covering `FuzzCheckAgentWrite`, `FuzzCaseFoldedRBAC`, `FuzzAuditVerifyAndParse`, and `FuzzRenderHTML`).
3. **Updated `README.md` & Living Interactive Guide (`docs/interactive/index.html`, Rule D-46):** Added item `8.` under `## Technical Article Series (docs-ai/articles/)` in `README.md` and added the 8th article to `LESSON_ARTICLES["01-governance"]` and `LESSON_ARTICLES["05-supply-chain-dora"]` in `docs/interactive/index.html` without altering layout, CSS, SVG, or sidebar behavior. Verified inline `<script>` syntax via macOS JavaScriptCore (`jsc`).
4. **Updated Delivery Index & Report:** Reconciled `DEL-075` to `completed` and registered `DEL-076` (`in review`) at the top of `docs-ai/deliveries/INDEX.md`, then generated and validated `docs-ai/deliveries/DEL-076/report.md`.

**Modified files:**
- `docs-ai/articles/article-rbac-hook-hardening-audit-log-go-devto.md` — Created 8th canonical English technical article (231 lines) covering `DEL-069`, `DEL-070`, `DEL-072`, `DEL-073`, and `DEL-075`.
- `README.md` — Registered entry `8.` under `## Technical Article Series (docs-ai/articles/)`.
- `docs/interactive/index.html` — Linked the 8th article in `LESSON_ARTICLES["01-governance"]` and `LESSON_ARTICLES["05-supply-chain-dora"]` per Rule D-46.
- `docs-ai/deliveries/INDEX.md` — Reconciled `DEL-075` (`in review` -> `completed`) and registered `DEL-076` (`docs`, `2026-12-28`, `in review`).
- `docs-ai/deliveries/DEL-076/report.md` — Created validated delivery report for `DEL-076`.

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ go test ./...
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	2.300s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook	(cached)
?   	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init	[no test files]
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate	0.826s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor	0.568s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff	(cached)
?   	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/hook	[no test files]
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp	1.493s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr	0.227s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner	8.227s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	0.532s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor	4.935s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state	0.421s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate	0.438s

$ /System/Library/Frameworks/JavaScriptCore.framework/Versions/A/Helpers/jsc -e 'new Function(read(".../del076-check.js")); print("JSC_SYNTAX_OK");'
JSC_SYNTAX_OK
```

**Scope coverage:**

| Scope item | Verification method |
|---|---|
| 8th canonical English technical article accuracy & structure (`article-rbac-hook-hardening-audit-log-go-devto.md`) | Cross-checked symbols, constants, paths, and fuzz counts against `DEL-069/070/072/073/075` reports and `internal/{config,hook,audit}`; `wc -l` verified 231 lines |
| `README.md` Technical Article Series registration (`8.`) | Verified relative link targets `docs-ai/articles/article-rbac-hook-hardening-audit-log-go-devto.md` |
| `docs/interactive/index.html` `LESSON_ARTICLES` sync (Rule D-46) | Verified entries in `01-governance` and `05-supply-chain-dora` and validated inline `<script>` syntax with JavaScriptCore (`JSC_SYNTAX_OK`) |
| `docs-ai/deliveries/INDEX.md` reconciliation & report gate | Verified via `go tool pipeline-validate docs-ai/deliveries/DEL-076/report.md` and full `go test ./...` suite (22/22 packages pass, zero `.go` files modified) |

# Code Review

Pure `docs` delivery routed directly from `pm-triage` to `docs-update` per `pm-triage/SKILL.md` (zero `.go` source or test files modified). Editorial and technical verification performed directly against `internal/config/rbac.go`, `internal/hook/hook.go`, `internal/audit/{audit.go,lock_unix.go,lock_windows.go}`, `.pipeline-ai.json`, and `DEL-069`/`DEL-070`/`DEL-072`/`DEL-073`/`DEL-075` delivery reports.

**Blockers:** None.

**Accepted suggestions:**
- Quoted every Mermaid node label containing parentheses/brackets to guarantee clean rendering across GitHub and Dev.to.
- Verified inline `<script>` syntax in `docs/interactive/index.html` using macOS JavaScriptCore (`jsc`) after updating `LESSON_ARTICLES`.

**Declined suggestions:** None.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test ./...` passing across all 22 tested packages
- [x] Scope covered by source cross-checks, JavaScriptCore syntax verification, and `pipeline-validate`
- [x] Nothing from out-of-scope was implemented (zero `.go` files, `.pipeline-ai.json`, CI workflows, or `DECISIONS.md` modified)
- [x] Documentation for touched modules updated (`docs-ai/articles/`, `README.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md` (with `DEL-075` reconciled to `completed`)
