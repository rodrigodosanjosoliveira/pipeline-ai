---
delivery_id: DEL-071
task_code: TASK-071
title: "Release v0.16.0 — Canonical English Migration, Per-Agent RBAC, SHA-256 Hook Audit Log & Interactive Guide"
type: chore
status: in review
require_security: false
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-17
---

# Context

Consolidates the **v0.16.0** release of `pipeline-ai`, bringing together all five deliveries completed since `v0.15.0` (`DEL-066` through `DEL-070`): doctor `core.hooksPath` validation, `KRONK_API_KEY` redaction hardening (`SEC-03`), and Node 24 CI updates (`DEL-066`); full repository migration to canonical English across CLI, runtime, contracts, MCP, dashboard, interactive guide, skills, templates, and core documentation (`DEL-067`); regenerated English `docs-ai/pipeline-ai.png` diagram and documentation freshness sync (`DEL-068`); deterministic per-agent file-pattern RBAC (`agent_permissions`) in `PreToolUse` (`DEL-069`, Issue #96); and append-only SHA-256 hash-chained `PreToolUse` hook audit logging (`hook_audit`) with `pipeline-ai metrics audit` (`DEL-070`, Issue #97). This delivery unifies the version bump to `v0.16.0`, updates the release documentation (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`), synchronizes the Interactive Guide (`docs/interactive/index.html`) per rule D-46, and reconciles `docs-ai/deliveries/INDEX.md`.

# Scope

- **Unified version bump (`v0.16.0`):**
  - `cmd/pipeline-ai/main.go` and `cmd/pipeline-ai/main_test.go`: update `const version = "v0.16.0"` and `TestCLIRouting/version_command` expectation to `"pipeline-ai v0.16.0"`.
  - `internal/mcp/server.go` and `internal/mcp/server_test.go`: update `serverInfo["version"] = "v0.16.0"` and `TestMCPInitializeAndPing` expectation.
  - `plugin/plugin.json` and `internal/plugin/plugin_test.go`: update `"version": "0.16.0"` and `TestOfficialPluginBundleVersion` expectation.
- **Release documentation (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`):**
  - Promote `## [Unreleased]` to `## [0.16.0] - 2026-12-17` in `CHANGELOG.md`, consolidating `DEL-066` through `DEL-071` under `Added`, `Changed`, `Fixed`, and `Documentation`.
  - Update Supported Versions in `SECURITY.md` (`v0.16.x` / `main` and `< v0.16.0`) and add native security controls for per-agent file-pattern RBAC (`agent_permissions`) and tamper-evident SHA-256 hook audit logging (`hook_audit` + `pipeline-ai metrics audit`).
  - Update all `v0.15.0` version references in `README.md` and `.github/ISSUE_TEMPLATE/bug_report.md` to `v0.16.0`.
- **Interactive Guide (`docs/interactive/index.html`, Rule D-46):**
  - Surgically update `LESSONS` text in modules `01-governance` (`DEL-069` per-agent RBAC and `DEL-071` `pipeline-validate` example) and `05-supply-chain-dora` (`DEL-070` SHA-256 hash-chained `hook_audit` log and `pipeline-ai metrics audit`), preserving 100% of layout, CSS, sidebar, SVG diagrams, `document.title`, and `LESSON_ARTICLES`.
- **Governance & Delivery Registry:**
  - Mark merged deliveries `DEL-069` and `DEL-070` as `completed` and register `DEL-071` at the top of `docs-ai/deliveries/INDEX.md`.
  - Publish and validate `docs-ai/deliveries/DEL-071/report.md` via `go tool pipeline-validate`.

**Out of scope:**
- Changes to Go business logic beyond the `v0.16.0` version constants and matching unit test assertions.
- Modifications to `go.mod`, `go.sum`, `.goreleaser.yaml`, or `.github/workflows/*`.
- Creating the Git tag `v0.16.0` or publishing the GitHub Release before the PR is merged to `main` (post-merge responsibility that triggers `.github/workflows/release.yml`).

# Implementation

1. **Unified version bump (`v0.16.0`):** Updated version constants in `cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, and `plugin/plugin.json` alongside their unit tests (`cmd/pipeline-ai/main_test.go`, `internal/mcp/server_test.go`, `internal/plugin/plugin_test.go`), keeping CLI, MCP server, and official plugin bundle versions synchronized.
2. **`CHANGELOG.md`:** Promoted `## [Unreleased]` to `## [0.16.0] - 2026-12-17`, consolidating `DEL-069` (per-agent file-pattern RBAC) and `DEL-070` (append-only SHA-256 hash-chained hook audit log) under `Added`, preserving the full `DEL-067` canonical English migration and breaking JSON schema notes under `Changed`, adding `DEL-066` under `Fixed`, and documenting `DEL-068` and `DEL-071` under `Documentation`.
3. **`SECURITY.md`, `README.md`, and `.github/ISSUE_TEMPLATE/bug_report.md`:** Updated Supported Versions to `v0.16.x` / `main` and `< v0.16.0`, documented `agent_permissions` RBAC and `hook_audit` SHA-256 audit controls in `SECURITY.md`, and updated all active version references from `v0.15.0` to `v0.16.0` (verified zero remaining `0.15.0` occurrences across `cmd`, `internal`, `plugin`, `README.md`, `SECURITY.md`, and `.github/ISSUE_TEMPLATE`).
4. **`docs/interactive/index.html` (Rule D-46):** Updated `LESSONS` strings in module `01-governance` (checklist, `PreToolUse` step `body`/`diff`/`metrics` covering `DEL-069`, and `Pipeline` step `DEL-071` validation example) and module `05-supply-chain-dora` (checklist and `DORA & Tiers` step `body`/`diff`/`metrics` covering `DEL-070`), preserving all layout, CSS, sidebar, SVG diagrams, `document.title`, and `LESSON_ARTICLES`. Verified inline JavaScript syntax using JavaScriptCore (`jsc` via `new Function(code)`, since `node` is not installed in the local PATH).
5. **`docs-ai/deliveries/INDEX.md` and `docs-ai/deliveries/DEL-071/report.md`:** Updated `DEL-069` and `DEL-070` statuses to `completed`, registered `DEL-071` (`in review`) at the top of the index, and created this canonical English delivery report.

**Modified files:**
- `cmd/pipeline-ai/main.go` — Bumped `const version = "v0.16.0"`.
- `cmd/pipeline-ai/main_test.go` — Updated `TestCLIRouting/version_command` expectation to `"pipeline-ai v0.16.0"`.
- `internal/mcp/server.go` — Bumped `serverInfo["version"] = "v0.16.0"`.
- `internal/mcp/server_test.go` — Updated `TestMCPInitializeAndPing` expectation to `"v0.16.0"`.
- `plugin/plugin.json` — Bumped `"version": "0.16.0"`.
- `internal/plugin/plugin_test.go` — Updated `TestOfficialPluginBundleVersion` expectation to `"0.16.0"`.
- `CHANGELOG.md` — Promoted `[Unreleased]` to `## [0.16.0] - 2026-12-17` consolidating `DEL-066` through `DEL-071`.
- `SECURITY.md` — Updated Supported Versions (`v0.16.x` / `main`, `< v0.16.0`) and added `agent_permissions` RBAC and `hook_audit` SHA-256 audit security controls.
- `README.md` — Updated all `v0.15.0` version references to `v0.16.0`.
- `.github/ISSUE_TEMPLATE/bug_report.md` — Updated example version to `v0.16.0`.
- `docs/interactive/index.html` — Surgically updated `LESSONS` in `01-governance` and `05-supply-chain-dora` for `DEL-069`, `DEL-070`, and `DEL-071` per rule D-46.
- `docs-ai/deliveries/INDEX.md` — Updated `DEL-069` and `DEL-070` to `completed` and registered `DEL-071`.
- `docs-ai/deliveries/DEL-071/report.md` — Complete delivery report for `DEL-071`.

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ go mod verify
all modules verified

$ CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
(exit 0)

$ go test -race ./...
(all 22 tested packages PASS, exit 0)

$ go run ./cmd/pipeline-ai version
pipeline-ai v0.16.0

$ go run ./cmd/pipeline-ai plugin verify -dir plugin
Plugin bundle in "plugin" is valid [OK].

$ grep -rn "0\.15\.0" cmd internal plugin README.md SECURITY.md .github/ISSUE_TEMPLATE
(zero matches, exit 0)

$ jsc -e (inline <script> syntax validation of docs/interactive/index.html via new Function; node unavailable in local PATH)
Script block 0 syntax OK (len=68076)

$ go tool pipeline-validate docs-ai/deliveries/DEL-071/report.md
pipeline-validate: report.md
PASSED: no issues found.
```

**Scope coverage:**

| Scope item | Covering test / verification |
|---|---|
| CLI version bump (`v0.16.0`) | `TestCLIRouting/version_command` in `cmd/pipeline-ai/main_test.go` and `go run ./cmd/pipeline-ai version` |
| MCP server version bump (`v0.16.0`) | `TestMCPInitializeAndPing` in `internal/mcp/server_test.go` |
| Official plugin bundle version bump (`0.16.0`) | `TestOfficialPluginBundleVersion` in `internal/plugin/plugin_test.go` and `go run ./cmd/pipeline-ai plugin verify -dir plugin` |
| Pure Go `CGO_ENABLED=0` cross-compilation & module integrity | `CGO_ENABLED=0` builds (`linux/amd64`, `darwin/arm64`, `windows/amd64`) and `go mod verify` |
| Zero stale `0.15.0` references in code/docs/templates | `grep -rn "0\.15\.0" cmd internal plugin README.md SECURITY.md .github/ISSUE_TEMPLATE` (zero matches) |
| Interactive Guide (`docs/interactive/index.html`, Rule D-46) | Inline `<script>` syntax verification via JavaScriptCore `new Function(code)` (`Script block 0 syntax OK (len=68076)`) and diff review |
| Release report integrity and registry compliance | `go tool pipeline-validate docs-ai/deliveries/DEL-071/report.md` (`PASSED: no issues found.`) |

# Code Review

**Blockers:** None (`code-reviewer` returned `STATUS: ok` with zero blockers).

**Accepted suggestions:** Verified synchronized `v0.16.0` bump across CLI, MCP server, and plugin manifest, zero stale `0.15.0` references outside historical changelog/delivery records, and surgical `LESSONS`-only diff in `docs/interactive/index.html`.

**Declined suggestions:** None.

# Release Ops

- **Target SemVer release:** `v0.16.0` (minor bump from `v0.15.0`, pre-1.0 series; includes `DEL-067` canonical English JSON schema note for `pipeline-ai handoff validate -json` consumers).
- **Packaging & cross-compilation:** `CGO_ENABLED=0` builds verified across `linux/amd64`, `darwin/arm64`, and `windows/amd64`; `go mod verify` reports `all modules verified` with zero external dependencies in `go.mod`; `plugin verify` passes (`Plugin bundle in "plugin" is valid [OK].`).
- **Operational readiness:** Security surface files (`go.mod`, `go.sum`, `.github/workflows/*`) are untouched (`require_security: false`). Tagging `v0.16.0` after merging the PR to `main` will trigger `.github/workflows/release.yml` and GoReleaser v2 automatically.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test -race ./...` passing across all 22 tested packages
- [x] Scope covered by tests and release verification gates
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
