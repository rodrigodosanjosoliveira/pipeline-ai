---
delivery_id: DEL-077
task_code: TASK-077
title: Architectural Decision Log Catch-Up (DECISIONS.md Sections 22–26, ADRs D-48 through D-61 covering v0.13.0–v0.17.0 & DEL-075)
type: docs
status: in review
require_security: false
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-28
---

# Context

`docs-ai/DECISIONS.md` stopped at Section 21 (`D-47` from `DEL-048`, Safe Read-Only Preview `-dry-run`), leaving a four-release architectural decision gap across `v0.13.0` through `v0.17.0` plus `DEL-075`. Fourteen major architectural capabilities—including automatic supply-chain `govulncheck` triggering, deterministic zero-token hybrid triage, PR review resolution with `stderr` isolation, per-delivery `git worktree` isolation, the file-backed JSON task queue with circuit breaker, multi-profile Thinking Tier Matrix (`hydrogen`/`neon`/`carbon`), native local Kronk inference with multi-preset batch evaluation, GoReleaser v2 multi-platform distribution with hardened CI, full canonical English migration with backward-compatible PT-BR parsers and automated skill parity, `O(P*N)` DP per-agent RBAC, SHA-256 hash-chained `PreToolUse` audit logging, `PreToolUse` bypass closure, pure-Go cross-process OS locking (`flock`/`LockFileEx`) with rotated backup verification and Dashboard panel, and CLI-to-MCP parity tools with root-containment hardening—had no numbered ADRs recording their context, rationale, and rejected alternatives. Additionally, `DEL-076` remained marked `in review` in `docs-ai/deliveries/INDEX.md`.

# Scope

- Update `docs-ai/DECISIONS.md` (currently ending at Section 21 / `D-47` from `DEL-048`) to record all architectural decisions introduced across `v0.13.0`–`v0.17.0` and `DEL-075` as numbered canonical English ADRs (`D-48` through `D-61`), grouped cleanly into Sections 22–26 without modifying historical ADRs `D-01` through `D-47`.
- Reconcile `DEL-076` (`in review` -> `completed`) and register `DEL-077` (`docs`, `2026-12-28`, `in review`) at the top of `docs-ai/deliveries/INDEX.md`.
- Create and validate the delivery report at `docs-ai/deliveries/DEL-077/report.md` via `go tool pipeline-validate`.

**Out of scope:**
- Editing any Go source code, tests, `.pipeline-ai.json`, or CI workflows.
- Modifying historical ADRs `D-01` through `D-47` in `docs-ai/DECISIONS.md`.
- Creating new articles or release version bumps.

# Implementation

1. **Source & Delivery Report Verification:** Cross-checked `CHANGELOG.md`, delivery reports (`DEL-050`, `DEL-051`, `DEL-053`–`DEL-057`, `DEL-060`–`DEL-064`, `DEL-067`–`DEL-070`, `DEL-072`, `DEL-073`, `DEL-075`), and live Go source files (`internal/triage/triage.go`, `internal/pr/pr.go`, `internal/queue/queue.go`, `internal/sensor/semantic/types.go`, `internal/config/config.go`) to verify every package path, symbol name, config key, CLI flag, MCP tool, constant, and security safeguard verbatim before writing.
2. **Appended Sections 22–26 (`D-48` through `D-61`) to `docs-ai/DECISIONS.md`:** Preserved `D-01` through `D-47` verbatim (lines 1–815) and appended 222 lines matching the exact canonical English `1. Context` / `2. Decision` / `3. Rejected alternatives` structure:
   - **Section 22 (v0.13.0):** `D-48` (Runner auto-`govulncheck` trigger via `hasGoModChanges` & Dashboard `BreakdownItem`/`sortedBreakdown` semantic distribution cards).
   - **Section 23 (v0.14.0–v0.14.1):** `D-49` (`internal/triage` zero-token hybrid classifier & `ClarityGate`), `D-50` (`internal/pr`, `pr-resolver` skill & `defaultCmdRunner` `stdout`/`stderr` isolation), `D-51` (`git worktree` isolation in `internal/state`), `D-52` (`internal/queue` atomic `.pipeline-state/queue.json` with fixed priority & circuit breaker), `D-53` (`routing_profile`: `hydrogen`/`neon`/`carbon` & `ModelRoutingForProfile`).
   - **Section 24 (v0.15.0):** `D-54` (`ProviderKronk` `/v1/decide` & `EvalBatchNoul`/`-presets`), `D-55` (`.goreleaser.yaml` v2, hardened `.github/workflows/release.yml` `SEC-CI-01..04`, and `CLAUDE.md` compatibility).
   - **Section 25 (v0.16.0):** `D-56` (full canonical English migration with backward-compatible PT-BR parsers & `TestTemplatesAgentsSkillsParity`), `D-57` (`agent_permissions` RBAC with `O(P*N)` DP glob engine), `D-58` (`internal/audit` & `hook_audit` SHA-256 hash-chained JSONL audit log with unconditional self-protection).
   - **Section 26 (v0.17.0 & DEL-075):** `D-59` (`PreToolUse` bypass closure: immutable defaults, asymmetric Unicode `foldCase`, POSIX `<symlink>/..`, target-path config discovery, 14-tool surface & `CheckGovernanceHardening`), `D-60` (pure-Go `CGO_ENABLED=0` `flock`/`LockFileEx` locking, `O_NOFOLLOW|O_NONBLOCK`, bounded rotated backup verification & XSS-safe Dashboard `PreToolUse Hook Audit Log` panel), `D-61` (4 CLI-to-MCP parity tools expanding `tools/list` from 13 to 17 with `resolveContainedDir`, `loadContainedConfig`, `checkQueuePathSafety`, and `FuzzMCPParityTools`).
3. **Updated `docs-ai/deliveries/INDEX.md` and Built `docs-ai/deliveries/DEL-077/report.md`:** Reconciled `DEL-076` from `in review` to `completed`, registered `DEL-077` (`docs`, `2026-12-28`, `in review`) at the top of the index, and validated `docs-ai/deliveries/DEL-077/report.md` with `go tool pipeline-validate`.

**Modified files:**
- `docs-ai/DECISIONS.md` — Appended Sections 22–26 recording ADRs `D-48` through `D-61` (+222/-0 lines, historical `D-01`–`D-47` untouched).
- `docs-ai/deliveries/INDEX.md` — Reconciled `DEL-076` (`in review` -> `completed`) and registered `DEL-077` (`docs`, `2026-12-28`, `in review`).
- `docs-ai/deliveries/DEL-077/report.md` — Created validated delivery report for `DEL-077`.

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
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	2.388s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook	(cached)
?   	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init	[no test files]
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate	0.882s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor	0.548s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff	(cached)
?   	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/hook	[no test files]
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp	1.586s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr	0.249s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner	8.524s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	0.565s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor	5.107s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state	0.434s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate	0.468s
```

**Scope coverage:**

| Scope item | Verification method |
|---|---|
| ADRs `D-48`–`D-61` accuracy against v0.13.0–v0.17.0 & `DEL-075` | Cross-checked against `CHANGELOG.md`, `DEL-050`..`DEL-075` reports, and Go source in `internal/{triage,pr,queue,config,sensor/semantic}` |
| Historical ADRs `D-01`–`D-47` preserved untouched | `git diff docs-ai/DECISIONS.md` verified strictly additive (+222/-0 lines after line 814) |
| `docs-ai/deliveries/INDEX.md` reconciliation & registration | Verified `DEL-076` marked `completed` and `DEL-077` registered at top of table |
| Delivery report validation & zero Go code regressions | `go tool pipeline-validate docs-ai/deliveries/DEL-077/report.md` and `go test ./...` (22/22 tested packages PASS) |

# Code Review

Pure `docs` delivery routed directly from `pm-triage` to `docs-update` per `pm-triage/SKILL.md` (zero `.go` source or test files modified). Every ADR (`D-48` through `D-61`) was cross-verified against `CHANGELOG.md`, individual delivery reports, and live source code symbols before inclusion.

**Blockers:** None.

**Accepted suggestions:**
- Grouped Sections 22–26 cleanly by release era (`v0.13.0`, `v0.14.0–v0.14.1`, `v0.15.0`, `v0.16.0`, and `v0.17.0 & DEL-075`) while maintaining exact `1. Context` / `2. Decision` / `3. Rejected alternatives` formatting parity with `D-40`–`D-47`.

**Declined suggestions:** None.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test ./...` passing across all 22 tested packages
- [x] Scope covered by source cross-checks, additive diff inspection, and `pipeline-validate`
- [x] Nothing from out-of-scope was implemented (zero `.go` files, `.pipeline-ai.json`, CI workflows, or historical ADRs `D-01`–`D-47` modified)
- [x] Documentation for touched modules updated (`docs-ai/DECISIONS.md`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md` (with `DEL-076` reconciled to `completed`)
