---
delivery_id: DEL-080
task_code: TASK-080
title: "Release v0.18.0 — CLI-to-MCP Parity Tools (17 MCP Tools), Root-Containment Hardening, 8th Technical Article Package, ADRs D-48–D-61 & Project v2 Roadmap"
type: chore
status: in review
require_security: false
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-29
---

# Context

Consolidates the **v0.18.0** release of `pipeline-ai`, bringing together all five feature, security-hardening, architecture, and documentation deliveries completed since `v0.17.0` (`DEL-075` through `DEL-079`): native CLI-to-MCP parity tools (`DEL-075`, expanding `internal/mcp` from 13 to 17 JSON-RPC 2.0 tools with `pipeline_triage_classify`, `pipeline_pr_comments`, `pipeline_queue`, and `pipeline_metrics_audit`, hardened by `resolveContainedDir` UNC/NUL/40-hop symlink containment, root-bounded `loadContainedConfig` `os.Lstat` pre-I/O symlink/non-regular `.pipeline-ai.json` refusal, `checkQueuePathSafety`, 20-second subprocess timeout with `GH_TOKEN`/`GITHUB_TOKEN`/`GH_ENTERPRISE_TOKEN` redaction, bounded typed argument parsing with `strings.Count` pre-split cap, root-contained `audit.SummarizeFileInRoot` with zero side-effect files, and continuous fuzzing via `FuzzMCPParityTools`); the 8th technical article and full multi-channel publication package (`DEL-076` and `DEL-079`, spanning the canonical English Dev.to article, PT-BR Markdown, LinkedIn Feed post, ProseMirror-safe LinkedIn Articles HTML, AWS Builder Center / Skills Builder guide, and 16:9 architectural infographic); the Architectural Decision Log catch-up (`DEL-077`, Sections 22–26 covering `D-48` through `D-61` in `docs-ai/DECISIONS.md`); and GitHub Project v2 Roadmap integration (`DEL-078`, linking the hybrid planning model in `README.md` and issue/delivery linkage in `.github/PULL_REQUEST_TEMPLATE.md`). This delivery unifies the version bump to `v0.18.0` / `0.18.0`, updates the release documentation (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`), updates the Interactive Guide (`docs/interactive/index.html`) validation example per rule D-46, and reconciles `docs-ai/deliveries/INDEX.md`.

# Scope

- **Unified version bump (`v0.18.0`):**
  - `cmd/pipeline-ai/main.go` and `cmd/pipeline-ai/main_test.go`: update `const version = "v0.18.0"` and `TestCLIRouting/version_command` expectation to `"pipeline-ai v0.18.0"`.
  - `internal/mcp/server.go` and `internal/mcp/server_test.go`: update `serverInfo["version"] = "v0.18.0"` and `TestMCPInitializeAndPing` expectation.
  - `plugin/plugin.json` and `internal/plugin/plugin_test.go`: update `"version": "0.18.0"` and `TestOfficialPluginBundleVersion` expectation.
- **Release documentation (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`):**
  - Prepend `## [0.18.0] - 2026-12-29` directly above `## [0.17.0] - 2026-12-23` in `CHANGELOG.md`, consolidating `DEL-075` under `Added` and `DEL-076`, `DEL-077`, `DEL-078`, `DEL-079`, and `DEL-080` under `Documentation` without modifying historical entries.
  - Update Supported Versions in `SECURITY.md` (`v0.18.x` / `main` and `< v0.18.0`) and append a concise `Native Project Security Controls` bullet covering `DEL-075` MCP Server Root-Containment & Fail-Closed Hardening.
  - Update all active `v0.17.0` references in `README.md` and `.github/ISSUE_TEMPLATE/bug_report.md` to `v0.18.0`.
- **Interactive Guide (`docs/interactive/index.html`, Rule D-46):**
  - Surgically update the `pipeline-validate` delivery report example in module `01-governance` (`DEL-075` -> `DEL-080`), preserving 100% of layout, CSS, sidebar, SVG diagrams, `document.title`, and `LESSON_ARTICLES`.
- **Governance & Delivery Registry:**
  - Reconcile `DEL-079` (`in review` -> `completed`) and register `DEL-080` (`TASK-080`, `chore`, `2026-12-29`, `in review`) at the top of `docs-ai/deliveries/INDEX.md`.
  - Publish and validate `docs-ai/deliveries/DEL-080/report.md` via `go tool pipeline-validate`.

**Out of scope:**
- Changes to Go business logic beyond the `v0.18.0` version constants and matching unit test assertions.
- Modifications to `go.mod`, `go.sum`, `.goreleaser.yaml`, or `.github/workflows/*`.
- Creating the Git tag `v0.18.0` or publishing the GitHub Release before the PR is merged to `main` (post-merge responsibility that triggers `.github/workflows/release.yml`).

# Implementation

1. **Unified version bump (`v0.18.0`):** Updated version constants in `cmd/pipeline-ai/main.go`, `internal/mcp/server.go`, and `plugin/plugin.json` alongside their matching unit tests (`cmd/pipeline-ai/main_test.go`, `internal/mcp/server_test.go`, `internal/plugin/plugin_test.go`), keeping CLI, MCP server, and official plugin bundle versions synchronized.
2. **`CHANGELOG.md`:** Prepended `## [0.18.0] - 2026-12-29` directly above `## [0.17.0] - 2026-12-23` without altering any historical entries, consolidating `DEL-075` under `Added` and `DEL-076`, `DEL-077`, `DEL-078`, `DEL-079`, and `DEL-080` under `Documentation`.
3. **`SECURITY.md`, `README.md`, and `.github/ISSUE_TEMPLATE/bug_report.md`:** Updated Supported Versions to `v0.18.x` / `main` and `< v0.18.0`, appended the `DEL-075` MCP Server Root-Containment & Fail-Closed Hardening bullet under `Native Project Security Controls` in `SECURITY.md`, and updated all active `v0.17.0` version references in `README.md` and `.github/ISSUE_TEMPLATE/bug_report.md` to `v0.18.0` (verified zero remaining `0.17.0` matches across `cmd`, `internal`, `plugin`, `README.md`, `SECURITY.md`, and `.github/ISSUE_TEMPLATE`).
4. **`docs/interactive/index.html` (Rule D-46):** Surgically updated line 1312 (`pipeline-validate docs-ai/deliveries/DEL-075/report.md -> PASSED` to `DEL-080`), preserving 100% of layout, CSS, sidebar, SVG diagrams, `document.title`, and `LESSON_ARTICLES`. Verified inline `<script>` syntax via JavaScriptCore (`jsc` using `new Function(code)`).
5. **`docs-ai/deliveries/INDEX.md` and `docs-ai/deliveries/DEL-080/report.md`:** Reconciled `DEL-079` (`in review` -> `completed`), registered `DEL-080` (`in review`) at the top of the index, and created this canonical English delivery report.

**Modified files:**
- `cmd/pipeline-ai/main.go` — Bumped `const version = "v0.18.0"`.
- `cmd/pipeline-ai/main_test.go` — Updated `TestCLIRouting/version_command` expectation to `"pipeline-ai v0.18.0"`.
- `internal/mcp/server.go` — Bumped `serverInfo["version"] = "v0.18.0"`.
- `internal/mcp/server_test.go` — Updated `TestMCPInitializeAndPing` expectation to `"v0.18.0"`.
- `plugin/plugin.json` — Bumped `"version": "0.18.0"`.
- `internal/plugin/plugin_test.go` — Updated `TestOfficialPluginBundleVersion` expectation to `"0.18.0"`.
- `CHANGELOG.md` — Prepended `## [0.18.0] - 2026-12-29` consolidating `DEL-075`, `DEL-076`, `DEL-077`, `DEL-078`, `DEL-079`, and `DEL-080`.
- `SECURITY.md` — Updated Supported Versions (`v0.18.x` / `main`, `< v0.18.0`) and appended `DEL-075` MCP Server Root-Containment & Fail-Closed Hardening under `Native Project Security Controls`.
- `README.md` — Updated all active `v0.17.0` references to `v0.18.0`.
- `.github/ISSUE_TEMPLATE/bug_report.md` — Updated example version to `[e.g., v0.18.0]`.
- `docs/interactive/index.html` — Surgically updated `pipeline-validate` example in module `01-governance` (`DEL-075` -> `DEL-080`) per rule D-46.
- `docs-ai/deliveries/INDEX.md` — Reconciled `DEL-079` to `completed` and registered `DEL-080`.
- `docs-ai/deliveries/DEL-080/report.md` — Complete delivery report for `DEL-080`.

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
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	3.497s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook	2.024s
?   	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init	[no test files]
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate	1.837s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit	3.722s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config	1.453s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard	1.305s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt	1.247s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor	1.512s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff	1.253s
?   	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/hook	[no test files]
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp	2.580s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics	1.276s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	1.272s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr	1.219s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue	1.191s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report	1.241s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner	8.861s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	1.358s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor	5.601s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic	1.484s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state	1.337s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage	1.181s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate	1.341s

$ go run ./cmd/pipeline-ai version
pipeline-ai v0.18.0

$ go run ./cmd/pipeline-ai plugin verify -dir plugin
Plugin bundle in "plugin" is valid [OK].

$ go run ./cmd/pipeline-ai debt -dir .
Tracked deliberate shortcuts (total: 0):
  (no shortcuts recorded)

$ go run ./cmd/pipeline-ai doctor
=== pipeline-ai doctor ===

 [✓] Go Runtime                       : go version go1.27.5 darwin/arm64
 [✓] Toolchain: gofmt                 : /opt/homebrew/Cellar/go/1.27.5/libexec/bin/gofmt
 [✓] Toolchain: git                   : /opt/homebrew/Cellar/go/1.27.5/libexec/bin/git
 [✓] Toolchain: gh                    : /Users/rodrigo/.gemini/antigravity-cli/bin/gh
 [✓] Configuration (.pipeline-ai.json) : type=api, 5 protected paths, 3 editor agents, 3 agent RBAC rules, 1 enabled modules (release-ops)
 [✓] Governance Hardening             : .pipeline-ai.json is protected by immutable_paths (3 immutable paths configured)
 [✓] Git & Hooks                      : git repository initialized and pre-push hook active via core.hooksPath (.githooks)
 [✓] Antigravity (.agents)            : .agents/hooks.json present, 17 skills installed

Result: Environment validated successfully!

$ git grep -n "0\.17\.0" -- cmd internal plugin README.md SECURITY.md .github/ISSUE_TEMPLATE || echo "(zero matches)"
(zero matches)

$ /System/Library/Frameworks/JavaScriptCore.framework/Versions/A/Helpers/jsc (inline <script> check on docs/interactive/index.html)
Found 1 script block(s)
Script block 0 syntax OK via jsc (len=69760)

$ go tool pipeline-validate docs-ai/deliveries/DEL-080/report.md
pipeline-validate: report.md
PASSED: no issues found.
```

**Scope coverage:**

| Scope item | Covering test / verification |
|---|---|
| CLI version bump (`v0.18.0`) | `TestCLIRouting/version_command` in `cmd/pipeline-ai/main_test.go` and `go run ./cmd/pipeline-ai version` |
| MCP server version bump (`v0.18.0`) | `TestMCPInitializeAndPing` in `internal/mcp/server_test.go` |
| Official plugin bundle version bump (`0.18.0`) | `TestOfficialPluginBundleVersion` in `internal/plugin/plugin_test.go` and `go run ./cmd/pipeline-ai plugin verify -dir plugin` |
| Pure Go `CGO_ENABLED=0` cross-compilation & module integrity | `CGO_ENABLED=0` builds (`linux/amd64`, `darwin/arm64`, `windows/amd64`) and `go mod verify` |
| Governance Hardening & Debt Ledger hygiene | `go run ./cmd/pipeline-ai doctor` (8/8 checks PASS) and `go run ./cmd/pipeline-ai debt -dir .` (`total: 0`) |
| Zero stale `0.17.0` references in code/docs/templates | `git grep -n "0\.17\.0" -- cmd internal plugin README.md SECURITY.md .github/ISSUE_TEMPLATE` (`(zero matches)`) |
| Interactive Guide (`docs/interactive/index.html`, Rule D-46) | Inline `<script>` syntax verification via JavaScriptCore `new Function(code)` (`Script block 0 syntax OK via jsc (len=69760)`) and surgical 1-line diff |
| Release report integrity and registry compliance | `go tool pipeline-validate docs-ai/deliveries/DEL-080/report.md` (`PASSED: no issues found.`) |

# Code Review

**Blockers:** None (`code-reviewer` returned `STATUS: ok` with zero blockers).

**Accepted suggestions:** Verified synchronized `v0.18.0` / `0.18.0` bump across CLI, MCP server, and plugin manifest, zero stale `0.17.0` references outside historical changelog/delivery records, and surgical 1-line diff in `docs/interactive/index.html`.

**Declined suggestions:** None — `serverInfo["version"]` and `const version` remain decoupled and individually verified by unit tests per YAGNI, avoiding cross-package coupling.

# Release Ops

- **Target SemVer release:** `v0.18.0` (minor bump from `v0.17.0`, consolidating `DEL-075` 4 new CLI-to-MCP parity tools expanding `internal/mcp` from 13 to 17 tools with root-containment & fail-closed hardening, `DEL-076` & `DEL-079` 8th technical article multi-channel publication package, `DEL-077` ADRs `D-48`–`D-61`, and `DEL-078` GitHub Project v2 Roadmap integration).
- **Packaging & cross-compilation:** 100% Go 1.24+ stdlib (zero external dependencies; `go.mod` and `go.sum` untouched); `CGO_ENABLED=0` builds verified across `linux/amd64`, `darwin/arm64`, and `windows/amd64`; `go mod verify` reports `all modules verified`; `plugin/plugin.json` validated at `0.18.0` (`Plugin bundle in "plugin" is valid [OK].`).
- **Operational readiness:** Zero new environment variables; security surface files (`go.mod`, `go.sum`, `.github/workflows/*`) are untouched (`require_security: false`). Tagging `v0.18.0` after merging the PR to `main` triggers `.github/workflows/release.yml` and GoReleaser v2 automatically.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test -race -count=1 ./...` passing across all 22 tested packages
- [x] Scope covered by tests and release verification gates
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`CHANGELOG.md`, `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
