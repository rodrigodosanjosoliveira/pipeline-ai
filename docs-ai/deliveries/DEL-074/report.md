---
delivery_id: DEL-074
task_code: TASK-074
title: "Release v0.17.0 — PreToolUse Hook Hardening, Cross-Process Audit Resilience, Rotated Backup Verification & Dashboard HookAudit Panel"
type: chore
status: in review
require_security: false
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-23
---

# Context

Consolidates the **v0.17.0** release of `pipeline-ai`, bringing together the two major hardening and observability deliveries completed since `v0.16.0` (`DEL-072` and `DEL-073`): `PreToolUse` hook hardening and bypass closure (`DEL-072`, covering default `immutable_paths` across root/templates/examples, dual lexical and symlink-resolved matching, destructive ancestor guards, asymmetric Unicode case-sensitivity, POSIX left-to-right `<symlink>/..` resolution with a 40-hop fail-closed loop limit, target-path and symlink-target `.pipeline-ai.json` discovery, expanded 14-tool edit surface with multi-key extraction and legacy `ToolInput == nil` fail-closed handling, byte-for-byte `hooks.json` parity, and `CheckGovernanceHardening` in `pipeline-ai doctor`); and audit log cross-process resilience, rotated backup verification, and the interactive Dashboard `PreToolUse Hook Audit Log` panel (`DEL-073`, covering pure Go stdlib OS file locking via `flock`/`LockFileEx`, `O_NOFOLLOW|O_NONBLOCK` + post-open `IsRegular()` TOCTOU/FIFO hardening, shared read locks in `SummarizeFile`/`SummarizeFileInRoot`, root-contained parent/intermediate directory symlink refusal, case-insensitive bounded rotated backup verification `.1..N` with `maxScannedBackups = 100` and `Files Verified` reporting, XSS-safe `html/template` Dashboard rendering with `FuzzRenderHTML`, and elimination of the tracked in-process mutex Debt Ledger shortcut). This delivery unifies the version bump to `v0.17.0`, updates the release documentation (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`), updates the Interactive Guide (`docs/interactive/index.html`) validation example, and reconciles `docs-ai/deliveries/INDEX.md`.

# Scope

- **Unified version bump (`v0.17.0`):**
  - `cmd/pipeline-ai/main.go` and `cmd/pipeline-ai/main_test.go`: update `const version = "v0.17.0"` and `TestCLIRouting/version_command` expectation to `"pipeline-ai v0.17.0"`.
  - `internal/mcp/server.go` and `internal/mcp/server_test.go`: update `serverInfo["version"] = "v0.17.0"` and `TestMCPInitializeAndPing` expectation.
  - `plugin/plugin.json` and `internal/plugin/plugin_test.go`: update `"version": "0.17.0"` and `TestOfficialPluginBundleVersion` expectation.
- **Release documentation (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`):**
  - Add `## [0.17.0] - 2026-12-23` above `## [0.16.0] - 2026-12-17` in `CHANGELOG.md`, consolidating `DEL-073` under `Added`, `DEL-072` under `Fixed`, and `DEL-074` under `Documentation` without altering historical entries.
  - Update Supported Versions in `SECURITY.md` (`v0.17.x` / `main` and `< v0.17.0`) and expand `Native Project Security Controls` to reflect `DEL-072` and `DEL-073` safeguards.
  - Update all active `v0.16.0` version references in `README.md` and `.github/ISSUE_TEMPLATE/bug_report.md` to `v0.17.0`.
- **Interactive Guide (`docs/interactive/index.html`, Rule D-46):**
  - Surgically update the `pipeline-validate` delivery report example in module `01-governance` (`DEL-071` -> `DEL-074`), preserving 100% of layout, CSS, sidebar, SVG diagrams, `document.title`, and `LESSON_ARTICLES` (`DEL-072` and `DEL-073` already synchronized modules `01-governance` and `05-supply-chain-dora`).
- **Governance & Delivery Registry:**
  - Mark merged deliveries `DEL-071`, `DEL-072`, and `DEL-073` as `completed` and register `DEL-074` (`in review`) at the top of `docs-ai/deliveries/INDEX.md`.
  - Publish and validate `docs-ai/deliveries/DEL-074/report.md` via `go tool pipeline-validate`.

**Out of scope:**
- Changes to Go business logic beyond the `v0.17.0` version constants and matching unit test assertions.
- Modifications to `go.mod`, `go.sum`, `.goreleaser.yaml`, or `.github/workflows/*`.
- Creating the Git tag `v0.17.0` or publishing the GitHub Release before the PR is merged to `main` (post-merge responsibility that triggers `.github/workflows/release.yml`).

# Implementation

1. **Unified version bump (`v0.17.0`):** Updated version constants in `cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, and `plugin/plugin.json` alongside their unit tests (`cmd/pipeline-ai/main_test.go`, `internal/mcp/server_test.go`, `internal/plugin/plugin_test.go`), keeping CLI, MCP server, and official plugin bundle versions synchronized.
2. **`CHANGELOG.md`:** Added `## [0.17.0] - 2026-12-23` directly above `## [0.16.0] - 2026-12-17` without modifying historical entries, consolidating `DEL-073` (cross-process OS file locking, `O_NOFOLLOW|O_NONBLOCK` + `IsRegular()`, shared read locks, root-contained symlink refusal, rotated backup verification `.1..N`, `Files Verified`, Dashboard `PreToolUse Hook Audit Log` panel, and Debt Ledger shortcut elimination) under `Added`, `DEL-072` (default `immutable_paths`, dual lexical + symlink-resolved matching, destructive ancestor guards, asymmetric Unicode case-sensitivity, POSIX `<symlink>/..` 40-hop resolution, target-path config discovery, 14 edit tools with multi-key extraction and legacy `ToolInput == nil` fail-closed, `hooks.json` parity, and `doctor` Governance Hardening) under `Fixed`, and `DEL-074` under `Documentation`.
3. **`SECURITY.md`, `README.md`, and `.github/ISSUE_TEMPLATE/bug_report.md`:** Updated Supported Versions to `v0.17.x` / `main` and `< v0.17.0`, updated `Native Project Security Controls` in `SECURITY.md` to reflect `DEL-072` and `DEL-073`, and updated all active version references from `v0.16.0` to `v0.17.0` (verified zero remaining `0.16.0` occurrences across `cmd`, `internal`, `plugin`, `README.md`, `SECURITY.md`, and `.github/ISSUE_TEMPLATE`).
4. **`docs/interactive/index.html` (Rule D-46):** Surgically updated line 1304 (`pipeline-validate docs-ai/deliveries/DEL-071/report.md -> PASSED` to `DEL-074`), preserving all layout, CSS, sidebar, SVG diagrams, `document.title`, and `LESSON_ARTICLES`. Verified inline JavaScript syntax using JavaScriptCore (`jsc` via `new Function(code)`, since `node` is not installed in the local PATH).
5. **`docs-ai/deliveries/INDEX.md` and `docs-ai/deliveries/DEL-074/report.md`:** Reconciled `DEL-071`, `DEL-072`, and `DEL-073` statuses to `completed`, registered `DEL-074` (`in review`) at the top of the index, and created this canonical English delivery report.

**Modified files:**
- `cmd/pipeline-ai/main.go` — Bumped `const version = "v0.17.0"`.
- `cmd/pipeline-ai/main_test.go` — Updated `TestCLIRouting/version_command` expectation to `"pipeline-ai v0.17.0"`.
- `internal/mcp/server.go` — Bumped `serverInfo["version"] = "v0.17.0"`.
- `internal/mcp/server_test.go` — Updated `TestMCPInitializeAndPing` expectation to `"v0.17.0"`.
- `plugin/plugin.json` — Bumped `"version": "0.17.0"`.
- `internal/plugin/plugin_test.go` — Updated `TestOfficialPluginBundleVersion` expectation to `"0.17.0"`.
- `CHANGELOG.md` — Added `## [0.17.0] - 2026-12-23` consolidating `DEL-072`, `DEL-073`, and `DEL-074`.
- `SECURITY.md` — Updated Supported Versions (`v0.17.x` / `main`, `< v0.17.0`) and expanded `Native Project Security Controls` for `DEL-072` and `DEL-073`.
- `README.md` — Updated all active `v0.16.0` version references to `v0.17.0`.
- `.github/ISSUE_TEMPLATE/bug_report.md` — Updated example version to `v0.17.0`.
- `docs/interactive/index.html` — Surgically updated `pipeline-validate` example in module `01-governance` (`DEL-071` -> `DEL-074`) per rule D-46.
- `docs-ai/deliveries/INDEX.md` — Reconciled `DEL-071`, `DEL-072`, and `DEL-073` to `completed` and registered `DEL-074`.
- `docs-ai/deliveries/DEL-074/report.md` — Complete delivery report for `DEL-074`.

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

$ go test -race -count=1 ./...
(all 22 tested packages PASS, exit 0)

$ go run ./cmd/pipeline-ai version
pipeline-ai v0.17.0

$ go run ./cmd/pipeline-ai plugin verify -dir plugin
Plugin bundle in "plugin" is valid [OK].

$ go run ./cmd/pipeline-ai debt -dir .
Tracked deliberate shortcuts (total: 0)

$ go run ./cmd/pipeline-ai doctor
(all 8 checks PASS, including Governance Hardening and Git & Hooks via core.hooksPath .githooks)

$ git grep -n "0\.16\.0" -- cmd internal plugin README.md SECURITY.md .github/ISSUE_TEMPLATE || echo "(zero matches)"
(zero matches)

$ jsc (inline <script> syntax validation of docs/interactive/index.html via new Function)
Found 1 script block(s)
Script block 0 syntax OK via jsc (len=68779)

$ go tool pipeline-validate docs-ai/deliveries/DEL-074/report.md
pipeline-validate: report.md
PASSED: no issues found.
```

**Scope coverage:**

| Scope item | Covering test / verification |
|---|---|
| CLI version bump (`v0.17.0`) | `TestCLIRouting/version_command` in `cmd/pipeline-ai/main_test.go` and `go run ./cmd/pipeline-ai version` |
| MCP server version bump (`v0.17.0`) | `TestMCPInitializeAndPing` in `internal/mcp/server_test.go` |
| Official plugin bundle version bump (`0.17.0`) | `TestOfficialPluginBundleVersion` in `internal/plugin/plugin_test.go` and `go run ./cmd/pipeline-ai plugin verify -dir plugin` |
| Pure Go `CGO_ENABLED=0` cross-compilation & module integrity | `CGO_ENABLED=0` builds (`linux/amd64`, `darwin/arm64`, `windows/amd64`) and `go mod verify` |
| Governance Hardening & Debt Ledger hygiene | `go run ./cmd/pipeline-ai doctor` (8/8 checks PASS) and `go run ./cmd/pipeline-ai debt -dir .` (`total: 0`) |
| Zero stale `0.16.0` references in code/docs/templates | `git grep -n "0\.16\.0" -- cmd internal plugin README.md SECURITY.md .github/ISSUE_TEMPLATE` (`(zero matches)`) |
| Interactive Guide (`docs/interactive/index.html`, Rule D-46) | Inline `<script>` syntax verification via JavaScriptCore `new Function(code)` (`Script block 0 syntax OK via jsc (len=68779)`) and surgical 1-line diff |
| Release report integrity and registry compliance | `go tool pipeline-validate docs-ai/deliveries/DEL-074/report.md` (`PASSED: no issues found.`) |

# Code Review

**Blockers:** None (`code-reviewer` returned `STATUS: ok` with zero blockers).

**Accepted suggestions:** Verified synchronized `v0.17.0` bump across CLI, MCP server, and plugin manifest, zero stale `0.16.0` references outside historical changelog/delivery records, and surgical 1-line diff in `docs/interactive/index.html`.

**Declined suggestions:** None — one informational YAGNI note observed that `serverInfo["version"]` and `const version` remain decoupled and individually verified by unit tests (retained as-is per YAGNI to avoid unnecessary cross-package coupling).

# Release Ops

- **Target SemVer release:** `v0.17.0` (minor bump from `v0.16.0`, consolidating `DEL-072` `PreToolUse` security hardening and `DEL-073` cross-process audit locking, rotated backup verification, and Dashboard `PreToolUse Hook Audit Log` panel).
- **Packaging & cross-compilation:** 100% Go 1.24 stdlib (zero external dependencies; `go.mod` and `go.sum` untouched); `CGO_ENABLED=0` builds verified across `linux/amd64`, `darwin/arm64`, and `windows/amd64`; `go mod verify` reports `all modules verified`; `plugin/plugin.json` validated at `0.17.0` (`Plugin bundle in "plugin" is valid [OK].`).
- **Operational readiness:** Zero new environment variables; security surface files (`go.mod`, `go.sum`, `.github/workflows/*`) are untouched (`require_security: false`). Tagging `v0.17.0` after merging the PR to `main` triggers `.github/workflows/release.yml` and GoReleaser v2 automatically.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test -race -count=1 ./...` passing across all 22 tested packages
- [x] Scope covered by tests and release verification gates
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
