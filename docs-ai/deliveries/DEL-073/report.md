---
delivery_id: DEL-073
task_code: TASK-073
title: Audit Log Cross-Process Resilience, Rotated Backup Verification & Dashboard HookAudit Panel
type: feat
status: in review
require_security: true
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-21
---

# Context

Following the introduction of the append-only SHA-256 hash-chained `PreToolUse` audit log (`DEL-070`), three resilience and observability gaps remained:

1. **In-process-only locking limitation:** `internal/audit` previously relied on an in-process mutex (`// shortcut: in-process mutex only | upgrade: add cross-process file lock if concurrent hook invocations contend`), leaving concurrent OS hook processes vulnerable to hash-chain forks, interleaved JSONL writes, or torn rotations—and leaving readers (`SummarizeFile`) uncoordinated with concurrent writers/rotators.
2. **Active-only verification and TOCTOU/symlink surface:** `SummarizeFile` previously verified only the active log file, ignoring rotated numeric backups (`.1..N`), missing-active-with-backups tampering scenarios, case-variant backup filenames, FIFO lockfile blocking, and parent/intermediate symlinked directories during read/summarize operations.
3. **Dashboard observability gap:** Although `DORAMetrics.HookAudit` collected audit summaries, the interactive HTML dashboard (`pipeline-ai dashboard`) did not render a visual `PreToolUse Hook Audit Log` panel for chain integrity, files verified, denial breakdowns, or false-positive candidates.

# Scope

- **Cross-process OS file locking & TOCTOU hardening (`SEC-01`, `SEC-02`):** Implement pure Go stdlib cross-process locking (`CGO_ENABLED=0`, zero external dependencies) using `<logPath>.lock` (`0600`) across Unix (`lock_unix.go` via `syscall.Flock` `LOCK_EX`/`LOCK_SH`), Windows (`lock_windows.go` via `kernel32.dll` `LockFileEx`/`UnlockFileEx` with explicit `proc.Find()` checks), and fallback platforms (`lock_other.go`). Harden all opens with `O_NOFOLLOW|O_NONBLOCK` and post-open `IsRegular()` checks to prevent TOCTOU symlink swaps and FIFO hangs, acquire shared read locks in `SummarizeFile`/`SummarizeFileInRoot` with zero side effects when `.lock` does not exist, and eliminate the tracked Debt Ledger shortcut in `internal/audit/audit.go`.
- **Root-contained symlink refusal & full rotated backup verification (`SEC-03`, `SEC-04`):** Add `HasAuditFiles`, `HasAuditFilesInRoot`, `SummarizeFileInRoot`, and `verifyPathUnderRoot`/`rejectSymlinkParentDir` to refuse parent and intermediate symlinked directories on read/summarize paths. Discover active + rotated numeric backup files (`.1..N`) case-insensitively (`strings.EqualFold`), bound scans at `maxScannedBackups = 100`, flag missing-active-with-backups and corrupted/tampered backups as chain failures, and surface `FilesVerified` (active + rotated) in `internal/metrics` and `pipeline-ai metrics audit` / `metrics summary`.
- **Interactive Dashboard `PreToolUse Hook Audit Log` panel (`SEC-05`):** Add a dedicated `PreToolUse Hook Audit Log` section in Tab 1 (`#tab-dora`) of `internal/dashboard/dashboard.go` displaying chain integrity badge (`VALID`/`TAMPERED`), `ChainError` banner, `FilesVerified`/`RotatedFiles`, total/denied/allowed counters, agent/path/reason breakdowns via `sortedBreakdown` (with percentage clamping), and the false-positive candidates table, rendered XSS-safely via Go `html/template` and hardened with `FuzzRenderHTML`.
- **Tests, fuzzing & documentation:** Cover cross-process concurrency, symlink/FIFO lockfile refusal, rotated backup aggregation/tampering/case-variants/scan-limit, concurrent summarize+rotate races, CLI `Files Verified` output, dashboard rendering/clamping, and continuous fuzzing (`FuzzAuditVerifyAndParse`, `FuzzRenderHTML`); update `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs/interactive/index.html`, and delivery index/report.

**Out of scope:**
- External dependencies or changes to `go.mod` / `go.sum` (pure Go 1.24 stdlib preserved).
- Remote SIEM shipping, new environment variables, or breaking changes to `.pipeline-ai.json` / CLI / JSON schemas.
- Modifying `PreToolUse` hook decision logic or RBAC rules (hardened in `DEL-072`).

# Implementation

1. **`internal/audit/lock_unix.go`, `lock_windows.go`, `lock_other.go`:** Implemented `openNoFollow` (`O_NOFOLLOW|O_NONBLOCK` + post-open `Stat().Mode().IsRegular()`), `acquireCrossProcessLock`, and `acquireCrossProcessReadLock` using `syscall.Flock` (`LOCK_EX`/`LOCK_SH`) on Unix and `kernel32.dll` `LockFileEx`/`UnlockFileEx` (with `proc.Find()` validation) on Windows, preserving `CGO_ENABLED=0` cross-compilation. Read locks return a no-op release when `<logPath>.lock` does not exist so read-only calls never create lockfiles as a side effect.
2. **`internal/audit/audit.go`:** Integrated cross-process exclusive locking around `Append` + `rotateFiles` (removing the tracked in-process-only mutex shortcut) and shared read locking around `summarizeFileWithRoot`. Implemented `discoverRotatedBackups` (case-insensitive `strings.EqualFold` prefix match, numeric `.1..N` parsing, `maxScannedBackups = 100` bound), `HasAuditFiles`, `HasAuditFilesInRoot`, `SummarizeFileInRoot`, `verifyPathUnderRoot`, and `rejectSymlinkParentDir`. Verified every active and rotated file's SHA-256 hash chain, flagging missing-active-with-backups, scan-limit overflow, or any tampered backup with `ChainValid = false`.
3. **`internal/metrics/metrics.go` & `cmd/pipeline-ai/main.go`:** Updated `loadHookAuditSummary` (`internal/metrics/metrics.go:758-785`) and `pipeline-ai metrics audit` (`cmd/pipeline-ai/main.go:1404`) to use `audit.HasAuditFilesInRoot` and `audit.SummarizeFileInRoot`, surfacing `Files Verified: N (active: A, rotated: R)` in both `metrics summary` (`cmd/pipeline-ai/main.go:1337`) and `metrics audit` (`cmd/pipeline-ai/main.go:1435`).
4. **`internal/dashboard/dashboard.go`:** Added the `PreToolUse Hook Audit Log` panel in Tab 1 (`#tab-dora`, `internal/dashboard/dashboard.go:506-685`) using Go `html/template` auto-escaping, clamped percentages in `sortedBreakdown` (`internal/dashboard/dashboard.go:56`), and added `FuzzRenderHTML` in `internal/dashboard/dashboard_fuzz_test.go`.
5. **Documentation:** Updated `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, and `docs/interactive/index.html` (Module 05 `DORA & Tiers` step per D-46), created `docs-ai/deliveries/DEL-073/report.md`, and registered `DEL-073` in `docs-ai/deliveries/INDEX.md`.

**Modified files:**
- `internal/audit/audit.go` — Cross-process lock coordination on write/rotate and shared read lock on summarize, `HasAuditFiles`, `HasAuditFilesInRoot`, `SummarizeFileInRoot`, `verifyPathUnderRoot`, `rejectSymlinkParentDir`, case-insensitive bounded rotated backup verification (`maxScannedBackups = 100`), removed in-process-only mutex Debt Ledger shortcut.
- `internal/audit/lock_unix.go` — Unix `openNoFollow` (`O_NOFOLLOW|O_NONBLOCK` + `IsRegular()`), `syscall.Flock` exclusive and shared cross-process locks.
- `internal/audit/lock_windows.go` — Windows `openNoFollow` + `kernel32.dll` `LockFileEx`/`UnlockFileEx` exclusive and shared locks with `proc.Find()` validation (`CGO_ENABLED=0`).
- `internal/audit/lock_other.go` — Fallback platform `openNoFollow` and lock stubs.
- `internal/metrics/metrics.go` — Updated `loadHookAuditSummary` to call `audit.HasAuditFilesInRoot` and `audit.SummarizeFileInRoot`.
- `cmd/pipeline-ai/main.go` — Switched `metrics audit` to `audit.SummarizeFileInRoot` and added `Files Verified (active + rotated)` output in `metrics audit` and `metrics summary`.
- `internal/dashboard/dashboard.go` — Added `PreToolUse Hook Audit Log` panel in Tab 1 (`#tab-dora`) via `html/template` and clamped breakdown percentages in `sortedBreakdown`.
- `internal/audit/resilience_test.go` & `internal/audit/resilience_unix_test.go` — Cross-process concurrency, symlink/FIFO lockfile refusal, `openNoFollow`, rotated backup aggregation/tampering/case-variants/scan-limit, parent/intermediate symlink refusal, and concurrent summarize+rotate tests.
- `internal/config/audit_config_test.go` — Verified `.lock` and rotated backup self-protection coverage in `IsAuditLogPath`.
- `internal/metrics/audit_metrics_test.go` — Updated DORA hook audit tests for rotated backups and root symlink refusal.
- `cmd/pipeline-ai/audit_cli_test.go` — CLI tests for `Files Verified` output, rotated backup tampering exit code `1`, and `metrics summary` hook audit stats.
- `internal/dashboard/dashboard_test.go` & `internal/dashboard/dashboard_fuzz_test.go` — Tests for `PreToolUse Hook Audit Log` HTML rendering, XSS escaping, breakdown percentage clamping, and `FuzzRenderHTML`.
- `README.md` — Documented cross-process OS locking, TOCTOU/symlink hardening, rotated backup verification, `Files Verified`, and the Dashboard `PreToolUse Hook Audit Log` panel.
- `docs-ai/03-MODULE-QUICK-MAP.md` — Updated `internal/audit`, `internal/metrics`, `internal/dashboard`, and `cmd/pipeline-ai` entries.
- `docs/interactive/index.html` — Updated Module 05 (`DORA & Tiers`) with cross-process audit locking, rotated backup verification, and the Dashboard `PreToolUse Hook Audit Log` panel (D-46).
- `docs-ai/deliveries/DEL-073/report.md` — Delivery report for `DEL-073`.
- `docs-ai/deliveries/INDEX.md` — Registered `DEL-073` (`in review`).

# Security

- **Security surface touched:** Tamper-evident append-only audit persistence and OS file locking (`internal/audit/audit.go`, `lock_unix.go`, `lock_windows.go`, `lock_other.go`), root-contained audit aggregation (`internal/metrics/metrics.go`, `cmd/pipeline-ai/main.go`), and HTML rendering of untrusted path/reason audit telemetry (`internal/dashboard/dashboard.go`).
- **PRE `SECURITY_REQUIREMENTS` cross-audit (all verified PASS in Round 2 by `security-review` — 0 CRITICAL/HIGH/MEDIUM findings, 2 LOW informational notes):**
  - **`SEC-01` (Cross-process integrity & safe OS locking):** Exclusive write/rotate locks (`internal/audit/lock_unix.go:36-62`, `internal/audit/lock_windows.go:45-86`) and shared read locks (`internal/audit/lock_unix.go:64-103`, `internal/audit/lock_windows.go:88-140`) coordinate concurrent processes via `<logPath>.lock` (`0600`) with zero CGO and zero lockfile creation on read-only paths when absent; `IsAuditLogPath` continues to protect `.lock` and rotated files from agent tampering.
  - **`SEC-02` (Symlink & FIFO TOCTOU refusal):** `openNoFollow` (`internal/audit/lock_unix.go:15-30`, `internal/audit/lock_windows.go:23-42`) opens files with `O_NOFOLLOW|O_NONBLOCK` and verifies `fi.Mode().IsRegular()` post-open, refusing symlinks, FIFOs (preventing blocking DoS), and special files before acquiring locks or reading/appending bytes.
  - **`SEC-03` (Parent & intermediate directory symlink containment):** `HasAuditFilesInRoot` (`internal/audit/audit.go:557`), `SummarizeFileInRoot` (`internal/audit/audit.go:590`), `verifyPathUnderRoot` (`internal/audit/audit.go:766`), and `rejectSymlinkParentDir` (`internal/audit/audit.go:842`) walk and reject symlinked parent/intermediate directories across both `internal/metrics/metrics.go:774-777` and `cmd/pipeline-ai/main.go:1404`.
  - **`SEC-04` (Complete, bounded, case-insensitive rotated backup verification):** `discoverRotatedBackups` (`internal/audit/audit.go:485-535`) matches numeric backup suffixes case-insensitively (`strings.EqualFold` at `internal/audit/audit.go:505`), enforces `maxScannedBackups = 100` (`internal/audit/audit.go:35,526,685`), detects missing-active-with-backups tampering, and marks `ChainValid = false` on any corrupted or tampered backup.
  - **`SEC-05` (XSS-safe Dashboard rendering & bounded breakdowns):** `internal/dashboard/dashboard.go:8,506-685` uses Go `html/template` context-aware auto-escaping for all audit fields (`AgentType`, `TargetPath`, `ChainError`, breakdown labels), clamps breakdown percentages to `[0, 100]` in `sortedBreakdown` (`internal/dashboard/dashboard.go:56`), and is continuously fuzzed via `FuzzRenderHTML`.
- **Review findings remediated in Round 2 (0 remaining blockers):**
  - Round 1 `security-review` HIGH blocker 1: Parent/intermediate symlinked directories in read/summarize path — fixed via `HasAuditFilesInRoot`, `SummarizeFileInRoot`, `verifyPathUnderRoot`, and `rejectSymlinkParentDir`.
  - Round 1 `security-review` HIGH blocker 2: Case-sensitive rotated backup discovery — fixed via `strings.EqualFold` in `discoverRotatedBackups`.
  - Round 1 `security-review` MEDIUM/LOW suggestions: Added `O_NONBLOCK` FIFO refusal in `openNoFollow`, shared read locking in `SummarizeFile`, and percentage clamping in `sortedBreakdown`.
- **Supply chain:** `go.mod` and `go.sum` are untouched (100% Go 1.24 stdlib, zero external dependencies). `govulncheck` is not installed in local PATH (`command -v govulncheck` absent) and runs automatically via `govulncheck ./...` in CI.

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...
(exit 0)

$ go run ./cmd/pipeline-ai doctor
(all checks pass; 1 advisory warning on local core.hooksPath; exit 0)

$ go run ./cmd/pipeline-ai debt -dir .
Tracked deliberate shortcuts (total: 0)

$ go test -race -count=1 ./...
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	4.443s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook	3.270s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate	1.949s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit	4.113s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config	1.571s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard	1.324s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt	1.228s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor	1.470s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff	1.188s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp	2.566s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics	1.284s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	1.215s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr	1.201s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue	1.203s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report	1.254s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner	9.320s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	1.583s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor	5.767s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic	1.486s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state	1.374s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage	1.172s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate	1.400s
(all 22 tested packages PASS, exit 0)

$ go test -fuzz=FuzzAuditVerifyAndParse -fuzztime=30s ./internal/audit
fuzz: elapsed: 30s, execs: 92489, new interesting: 34 (total: 321)
PASS (31.457s)

$ go test -fuzz=FuzzRenderHTML -fuzztime=30s ./internal/dashboard
fuzz: elapsed: 30s, execs: 969418, new interesting: 1 (total: 93)
PASS (31.283s)
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| Cross-process OS locking (`flock`/`LockFileEx`) under concurrent multi-process appends & rotations (`SEC-01`) | `TestAuditCrossProcessConcurrency`, `TestAuditCrossProcessHelper`, `TestConcurrentSummarizeAndRotatingAppend` in `internal/audit/resilience_test.go` |
| Lockfile symlink & FIFO refusal (`O_NOFOLLOW\|O_NONBLOCK` + `IsRegular()`) and zero read side effects (`SEC-02`) | `TestLockfileSymlinkRefusal`, `TestOpenNoFollowSymlinkAndNonRegularRefusal`, `TestSummarizeFileMissingLogNoSideEffects`, `TestSummarizeFileLockfileSymlinkRefusal` in `internal/audit/resilience_test.go`, `TestLockfileFIFORefusalWithoutHang` in `internal/audit/resilience_unix_test.go`, `TestIsAuditLogPath` in `internal/config/audit_config_test.go` |
| Parent & intermediate symlinked directory refusal during read/summarize (`SEC-03`) | `TestParentAndIntermediateDirSymlinkRefusal` in `internal/audit/resilience_test.go`, `TestGetDORAHookAudit` in `internal/metrics/audit_metrics_test.go` |
| Rotated backup aggregation, case-variant discovery, tampering/missing-active detection, and `maxScannedBackups = 100` cap (`SEC-04`) | `TestSummarizeFileRotatedBackupsAggregation`, `TestSummarizeFileRotatedBackupTampering`, `TestSummarizeFileBoundedScanLimit`, `TestCaseVariantRotatedBackups` in `internal/audit/resilience_test.go`, `FuzzAuditVerifyAndParse` in `internal/audit/audit_fuzz_test.go` |
| CLI `pipeline-ai metrics audit` and `metrics summary` `Files Verified` output and tamper exit code `1` | `TestCLIMetricsAudit`, `TestCLIMetricsSummaryIncludesHookAudit`, `TestCLISchemaMetricsIncludesAudit` in `cmd/pipeline-ai/audit_cli_test.go` |
| Interactive Dashboard `PreToolUse Hook Audit Log` panel, XSS safety, breakdown clamping, and HTML fuzzing (`SEC-05`) | `TestRenderHTMLHookAudit`, `TestRenderHTMLBreakdownPercentageClamping`, `TestRenderHTML` in `internal/dashboard/dashboard_test.go`, `FuzzRenderHTML` in `internal/dashboard/dashboard_fuzz_test.go` |

# Code Review

**Blockers:** None (Round 1 `code-reviewer` identified 1 concurrency blocker — `SummarizeFile` missing a shared read lock against concurrent `Append`+`rotateFiles` — and Round 1 `security-review` identified 2 HIGH blockers — parent/intermediate symlinked dirs in read/summarize path and case-sensitive rotated backup discovery; all 3 blockers were remediated in Round 2 TDD and verified PASS with 0 blockers and 0 suggestions by `code-reviewer` and 0 CRITICAL/HIGH/MEDIUM findings by `security-review`).

**Accepted suggestions:**
- Used `strings.EqualFold` for rotated backup discovery (`discoverRotatedBackups`).
- Added explicit `proc.Find()` validation for `LockFileEx` and `UnlockFileEx` in `internal/audit/lock_windows.go`.
- Clamped breakdown percentages to `[0, 100]` in `sortedBreakdown` (`internal/dashboard/dashboard.go`).
- Surfaced `Files Verified (active + rotated)` in `pipeline-ai metrics summary` alongside `pipeline-ai metrics audit`.
- Added `O_NONBLOCK` FIFO refusal in `openNoFollow` (`internal/audit/lock_unix.go`).

**Declined suggestions:** None (all Round 1 blockers and suggestions were accepted and verified in Round 2; the 2 LOW informational notes in Round 2 `security-review` required no code changes).

# Release Ops

- **Suggested SemVer bump:** `minor` (backward-compatible cross-process audit resilience, rotated backup verification, and new interactive Dashboard `PreToolUse Hook Audit Log` panel; zero breaking CLI, config, or JSON contract changes).
- **Packaging & cross-compilation:** Pure Go 1.24 stdlib (`go.mod`/`go.sum` untouched, zero external dependencies) with `CGO_ENABLED=0` verified on `darwin/arm64`, `windows/amd64`, and `linux/amd64`.
- **Operational readiness & rollback:** Zero new environment variables or required `.pipeline-ai.json` keys. The `<logPath>.lock` file (`0600`) is created exclusively on write operations and is already covered by `config.IsAuditLogPath` self-tampering protection. Fully reversible via `git revert` with no irreversible on-disk schema or file format migrations.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean (including `CGO_ENABLED=0` builds for `windows/amd64` and `linux/amd64`)
- [x] `go vet ./...` clean (including `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...`)
- [x] `go test -race -count=1 ./...` passing across all 22 tested packages, plus `FuzzAuditVerifyAndParse` (30s / 92,489 execs) and `FuzzRenderHTML` (30s / 969,418 execs) passing
- [x] Scope covered by cross-process, concurrency, symlink/FIFO security, CLI, dashboard, and fuzz tests
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
