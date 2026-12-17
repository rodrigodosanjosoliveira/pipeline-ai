---
delivery_id: DEL-070
task_code: TASK-070
title: Append-Only SHA-256 Hash-Chained JSONL Audit Log for PreToolUse Hook Decisions
type: feat
status: in review
require_security: true
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-17
---

# Context

Resolves GitHub Issue [#97](https://github.com/rodrigodosanjosoliveira/pipeline-ai/issues/97). Previously, `pipeline-ai hook` (`PreToolUse`) enforced `immutable_paths`, per-agent file-pattern RBAC (`agent_permissions`), and `protected_paths`/`editor_agents` synchronously and emitted a block message to stderr, leaving no persistent audit trail of governance decisions. Without a tamper-evident decision log, teams could not inspect which agents repeatedly attempted unauthorized edits, detect overly broad RBAC or path protection rules (false-positive candidates), or verify that an agent had not altered its own audit trail. Adding an append-only, SHA-256 hash-chained JSONL audit log with intrinsic self-tampering protection and CLI verification (`pipeline-ai metrics audit`) closes this observability and compliance gap using pure Go standard library primitives.

# Scope

- Add optional `hook_audit` configuration block to `.pipeline-ai.json` in `internal/config` (`enabled` default `true`, `path` default `.pipeline-state/hook-audit.jsonl`, `log_allow` default `false`, `max_bytes` default `1 MiB`, `max_backups` default `3`), with fail-closed validation (`SEC-05`) and case-insensitive, lexical and symlink-resolved `IsAuditLogPath` self-protection matching (`SEC-01`).
- Implement pure Go stdlib package `internal/audit` providing append-only JSONL logging with all Issue #97 fields (`ts`, `agent_type`, `tool`, `target_path`, `decision`, `reason`, `delivery_id`) plus tamper-evident SHA-256 hash chaining (`prev_hash`, `hash`), `0600`/`0750` permissions, ref-counted per-path locking, intermediate ancestor symlink refusal (`Options.RootDir` walk), bounded size rotation (`MaxBytes`/`MaxBackups`) with independent per-file chains, strict canonical byte-exact JSONL verification (`ReadEntries` with 64 KiB line cap, symlink/non-regular file refusal, blank-line/CR rejection, `DisallowUnknownFields`, and `json.Marshal` byte equality), UTF-8-safe control-character stripping/truncation, and `SummarizeFile` aggregation (`ByAgent`, `ByPath`, `ByReason`, `FalsePositiveCandidates`).
- Integrate intrinsic self-tampering protection (`cfg.IsAuditLogPath`) unconditionally at the top of `internal/hook/hook.go:Run` (denying and logging tampering attempts even for authorized `editor_agents` or active deliveries), recording every post-config `deny` by default and `allow` only on opt-in `log_allow: true`, with zero file-content or secret leakage.
- Integrate `HookAudit *audit.Summary` into `internal/metrics.DORAMetrics` (`os.Lstat` check and config-error surfacing), add `pipeline-ai metrics audit [-dir] [-json]` (exit `0` when valid, exit `1` when tampered), extend `pipeline-ai metrics summary` text output, add `--dir`/`--window` flag parsing, and update `cmd/pipeline-ai/schema.go`.
- Cover all functional, adversarial security, concurrent, rotation, CLI, and fuzzing scenarios with stdlib table-driven tests and `FuzzAuditVerifyAndParse`.

**Out of scope:**
- External dependencies or third-party logging/crypto libraries (`go.mod` and `go.sum` remain untouched).
- Cross-process OS file locking (`flock`/`LockFileEx`), explicitly tracked as a deliberate shortcut (`// shortcut: in-process mutex only | upgrade: add cross-process file lock if concurrent hook invocations contend` at `internal/audit/audit.go:82`).
- Remote log shipping, SIEM integrations, or HTML dashboard UI layout changes.
- Changing MCP tool contracts or adding new top-level CLI commands outside `pipeline-ai metrics`.

# Implementation

1. **`internal/config/audit_config.go` & `internal/config/config.go`:** Added `HookAuditConfig` and `Config.HookAudit` (`json:"hook_audit,omitempty"`). Enforced fail-closed validation in `validateHookAudit` and `validateAuditLogPath` (rejecting negative `max_bytes`/`max_backups`, NUL bytes, control characters, whitespace-only paths, Unix absolute and Windows drive paths, `..` traversal segments, trailing `/`, trailing `/.`, and degenerate dot-only paths). Implemented `IsAuditLogPath` matching both lexical and symlink-resolved target paths case-insensitively against the configured audit log and its rotated backup suffixes (`.1`, `.2`, ...).
2. **`internal/audit/audit.go`:** Implemented `ComputeHash`, `Append`, `ReadEntries`, `VerifyChain`, and `SummarizeFile` using pure Go stdlib (`crypto/sha256`, `encoding/json`, `os`, `path/filepath`). Hardened `Append` with `0750` directory creation, `0600` file permissions, ref-counted per-path mutexes (`acquirePathLock`), `Options.RootDir` intermediate ancestor symlink walk (`rejectSymlinkAncestors`) plus final target `os.Lstat` refusal, bounded rotation (`MaxBytes`/`MaxBackups`) starting a fresh `GenesisHash` chain per rotated file, and UTF-8-safe control-character stripping/truncation (`MaxReasonBytes = 512`, `maxTargetPathBytes = 1024`, `maxMetadataBytes = 128`). Hardened `ReadEntries` with symlink/non-regular file refusal, 64 KiB line cap, blank-line and `\r` rejection, `DisallowUnknownFields`, and canonical `json.Marshal` byte-equality checks so injected whitespace, duplicate keys, or unknown fields cannot evade tamper detection.
3. **`internal/hook/hook.go`:** Placed intrinsic audit-log self-protection (`cfg.IsAuditLogPath`) unconditionally ahead of `IsImmutable`, RBAC, `protected_paths`, and active-delivery checks so any attempt to edit the audit log or its rotated backups is both blocked (`ExitBlock`) and recorded in the audit log. Recorded every post-config `deny` decision by default and `allow` decisions only when `cfg.HookAuditLogAllow()` is `true`, passing `Options.RootDir = cfg.Root()` and logging strictly metadata (never file contents, diffs, or secrets).
4. **`internal/metrics/metrics.go`, `cmd/pipeline-ai/main.go`, & `cmd/pipeline-ai/schema.go`:** Added `HookAudit *audit.Summary` to `DORAMetrics` (checking file existence via `os.Lstat` and surfacing invalid config errors cleanly), implemented `pipeline-ai metrics audit [-dir] [-json]` returning exit `0` for valid chains and exit `1` for tampered/corrupted logs, rendered hook audit totals and chain status in `pipeline-ai metrics summary`, supported `--dir` and `--window` flags, and updated the declarative CLI schema in `cmd/pipeline-ai/schema.go`.
5. **Documentation:** Documented `hook_audit` configuration, deny-only defaults, SHA-256 hash chaining, bounded rotation, intrinsic self-tampering protection, and `pipeline-ai metrics audit` in `README.md`, and registered `internal/audit` (plus updated `internal/config`, `internal/hook`, and `internal/metrics`) in `docs-ai/03-MODULE-QUICK-MAP.md`.

**Modified files:**
- `internal/config/config.go` — Added `HookAudit` config field and wired `validateHookAudit` during `config.Load`.
- `internal/config/audit_config.go` — Added `HookAuditConfig`, defaults, `validateAuditLogPath` (`SEC-05`), accessors, and case-insensitive lexical/symlink-resolved `IsAuditLogPath` (`SEC-01`).
- `internal/audit/audit.go` — Implemented append-only SHA-256 hash-chained JSONL writer, symlink containment walk, bounded rotation, strict canonical reader/verifier, and summary aggregator.
- `internal/hook/hook.go` — Added unconditional self-tampering guard (`IsAuditLogPath`) and append-only decision audit recording (`deny` by default, opt-in `log_allow`).
- `internal/metrics/metrics.go` — Added `HookAudit *audit.Summary` to `DORAMetrics` with `os.Lstat` inspection and config-error surfacing.
- `cmd/pipeline-ai/main.go` — Added `pipeline-ai metrics audit [-dir] [-json]`, extended `metrics summary` text output, and added `--dir`/`--window` flag parsing.
- `cmd/pipeline-ai/schema.go` — Added `audit` subcommand and audit output schema metadata for `pipeline-ai schema metrics`.
- `internal/config/audit_config_test.go` — Unit and adversarial tests for `hook_audit` defaults, validation, and `IsAuditLogPath` (case-insensitivity, backups, symlinks).
- `internal/audit/audit_test.go` — Unit, tamper-detection, sanitization, symlink refusal, rotation, summary, concurrency, and canonical strictness tests.
- `internal/audit/audit_fuzz_test.go` — Fuzz target `FuzzAuditVerifyAndParse` verifying panic freedom and tamper-detection invariants.
- `cmd/pipeline-hook/audit_test.go` — End-to-end hook integration tests for deny/allow logging, self-tampering protection, zero secret leakage, malformed configs, and intermediate ancestor symlink refusal.
- `internal/metrics/audit_metrics_test.go` — Unit tests for `GetDORA` `HookAudit` integration, missing log handling, tampering detection, and config error propagation.
- `cmd/pipeline-ai/audit_cli_test.go` — CLI tests for `pipeline-ai metrics audit`, `pipeline-ai metrics summary`, exit codes, `--dir`/`--window`, and `schema metrics`.
- `README.md` — Documented `hook_audit` configuration and `pipeline-ai metrics audit [-dir] [-json]`.
- `docs-ai/03-MODULE-QUICK-MAP.md` — Added `internal/audit` module entry and updated `internal/config`, `internal/hook`, and `internal/metrics` descriptions.
- `docs-ai/deliveries/DEL-070/report.md` — Delivery report for `DEL-070`.
- `docs-ai/deliveries/INDEX.md` — Registered `DEL-070` (`in review`).

# Security

- **Security surface touched:** `PreToolUse` authorization and audit guard (`internal/hook/hook.go`), configuration validation and audit path matcher (`internal/config/config.go`, `internal/config/audit_config.go`), tamper-evident append-only audit persistence (`internal/audit/audit.go`), and telemetry/CLI audit verification (`internal/metrics/metrics.go`, `cmd/pipeline-ai/main.go`).
- **PRE `SECURITY_REQUIREMENTS` cross-audit (all verified PASS by `security-review`):**
  - **`SEC-01` (Intrinsic self-tampering protection):** `IsAuditLogPath` matches both lexical and symlink-resolved target paths case-insensitively against the configured audit log and all rotated backup suffixes (`.1`, `.2`, ...), enforced unconditionally at the top of `hook.Run` ahead of `editor_agents` and active-delivery checks.
  - **`SEC-02` (Symlink escape & clobbering refusal):** `audit.Append` walks every intermediate ancestor beneath `Options.RootDir` via `os.Lstat`, refusing symlinked directories or symlink/non-regular target files before creating directories (`0750`) or appending (`0600`).
  - **`SEC-03` (Tamper-evident hash chain & strict canonical verification):** Every JSONL entry chains `prev_hash` → `hash` via SHA-256 from `GenesisHash`; `ReadEntries` refuses symlinks/non-regular files, bounds line reads at 64 KiB, rejects blank lines and `\r`, uses `DisallowUnknownFields`, and asserts byte-exact canonical `json.Marshal` equality.
  - **`SEC-04` (Log injection & bounded metadata without secret leakage):** `Append` strips ASCII control characters and newlines, truncates fields safely on UTF-8 rune boundaries (`MaxReasonBytes = 512`, `maxTargetPathBytes = 1024`, `maxMetadataBytes = 128`), and `hook.Run` never logs file contents, patches, or secrets.
  - **`SEC-05` (Fail-closed configuration validation):** `validateHookAudit` and `validateAuditLogPath` reject negative limits, NUL bytes, control characters, whitespace-only values, absolute/Windows-drive paths, `..` traversal, trailing `/` or `/.`, and degenerate dot-only paths at load time.
  - **`SEC-06` (Safe telemetry & tamper exit semantics):** `loadHookAuditSummary` checks file presence via `os.Lstat` without following symlinks, surfaces configuration errors instead of swallowing them, and `pipeline-ai metrics audit` exits with code `1` whenever chain integrity fails.
- **Audit findings remediated and verified in final re-audit (0 remaining blockers):**
  - `SEC-01` blocker (HIGH): Case-insensitive filesystem bypass and lexical symlink replacement in `IsAuditLogPath` — fixed via case-folded comparison and simultaneous lexical + canonical symlink target checking.
  - `SEC-02` blocker (HIGH): Intermediate ancestor directory symlink escape in `audit.Append` and `hook.recordAudit` — fixed via `Options.RootDir` ancestor walk with `os.Lstat` before directory creation and open.
  - `SEC-03` blocker (HIGH): Blank-line/non-canonical JSON bypass, unbounded `ReadBytes`, and symlink open in `ReadEntries` — fixed with 64 KiB cap, symlink/non-regular file refusal, blank-line/CR rejection, `DisallowUnknownFields`, and canonical `json.Marshal` byte equality.
  - Additional hardening verified: `/.` and control-character rejection in `validateAuditLogPath`, `os.Lstat` and config-error surfacing in `loadHookAuditSummary`, ref-counted `pathLocks` map preventing unbounded memory growth, field length bounds, empty `TargetPath` guard, and `--dir`/`--window` flag parsing.
- **Supply chain:** `go.mod` and `go.sum` are untouched (100% Go 1.24 stdlib, zero external dependencies). `govulncheck` is enforced in CI (not installed in local PATH).

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ go test -race ./...
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate
(all 22 tested packages PASS, exit 0)

$ go test -fuzz=FuzzAuditVerifyAndParse -fuzztime=30s ./internal/audit
fuzz: elapsed: 30s, execs: 85909, new interesting: 51 (total: 248)
PASS (31.300s)

$ go run ./cmd/pipeline-ai metrics audit -json
{"total_entries":0,"deny_total":0,"allow_total":0,"by_agent":{},"by_path":{},"by_reason":{},"chain_valid":true}

$ go run ./cmd/pipeline-ai doctor
Result: Environment validated successfully!

$ go run ./cmd/pipeline-ai debt -dir .
Tracked deliberate shortcuts (total: 1): internal/audit/audit.go:82 | Limit: in-process mutex only | Upgrade: add cross-process file lock if concurrent hook invocations contend
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| `hook_audit` defaults, overrides, and fail-closed path/limit validation (`SEC-05`) | `TestHookAuditDefaultsAndOverrides`, `TestHookAuditConfigValidation` in `internal/config/audit_config_test.go` |
| Case-insensitive lexical & symlink-resolved audit path and backup matching (`SEC-01`) | `TestIsAuditLogPath` in `internal/config/audit_config_test.go` |
| Deterministic SHA-256 hashing, append/read round-trip, and chain verification (`SEC-03`) | `TestComputeHashDeterminismAndSensitivity`, `TestAppendAndReadEntriesAndChainVerification`, `TestVerifyChainTamperingDetection` in `internal/audit/audit_test.go` |
| Control-character sanitization, UTF-8 truncation, and log-injection protection (`SEC-04`) | `TestAppendSanitizationAndLogInjectionProtection` in `internal/audit/audit_test.go` |
| Symlink clobbering & intermediate ancestor symlink refusal (`SEC-02`) | `TestAppendSymlinkClobberingRefusal` in `internal/audit/audit_test.go` |
| Bounded size rotation with independent per-file chains and concurrent append safety | `TestAppendBoundedRotationAndChainIntegrity`, `TestAppendConcurrentSafety` in `internal/audit/audit_test.go` |
| Strict canonical JSONL verification (blank lines, CR, unknown fields, 64 KiB cap, symlink reads) and summary aggregation | `TestReadEntriesAndSummarizeStrictTamperHardening`, `TestSummarizeFile` in `internal/audit/audit_test.go` |
| Continuous fuzzing of JSONL parsing and hash-chain verification | `FuzzAuditVerifyAndParse` in `internal/audit/audit_fuzz_test.go` |
| End-to-end hook deny/allow logging, self-tampering block+log, zero secret leakage, malformed config fail-closed, ancestor symlink refusal | `TestHookAuditLogsEveryDenyAndRespectsLogAllow`, `TestHookAuditSelfTamperingProtection`, `TestHookAuditZeroSecretsAndNoContentLeakage`, `TestHookAuditMalformedConfigFailsClosed`, `TestHookAuditIntermediateAncestorSymlinkWarningAndNoEscape` in `cmd/pipeline-hook/audit_test.go` |
| DORA `HookAudit` integration, missing file handling, tampering detection, and config error propagation (`SEC-06`) | `TestGetDORAHookAudit` in `internal/metrics/audit_metrics_test.go` |
| CLI `pipeline-ai metrics audit`, `metrics summary`, exit codes, `--dir`/`--window`, and `schema metrics` | `TestCLIMetricsAudit`, `TestCLIMetricsSummaryIncludesHookAudit`, `TestCLISchemaMetricsIncludesAudit` in `cmd/pipeline-ai/audit_cli_test.go` |

# Code Review

**Blockers:** None (all 3 HIGH security blockers identified during review — `SEC-01` case-insensitive/symlink `IsAuditLogPath` bypass, `SEC-02` intermediate ancestor symlink escape, and `SEC-03` blank-line/non-canonical JSON and unbounded/symlink `ReadEntries` — were remediated, covered by adversarial tests, and verified PASS with 0 blockers in final `code-reviewer` and `security-review` re-audits).

**Accepted suggestions:**
- Rejected trailing `/.` and control characters in `validateAuditLogPath`, switched `loadHookAuditSummary` to `os.Lstat` with explicit config-error surfacing, made `pathLocks` ref-counted to avoid unbounded map retention, bounded field lengths, guarded empty `TargetPath`, and added `--dir`/`--window` CLI flag support.
- Annotated the in-process mutex limitation at `internal/audit/audit.go:82` using the standard Debt Ledger marker (`// shortcut: in-process mutex only | upgrade: add cross-process file lock if concurrent hook invocations contend`), verified via `pipeline-ai debt -dir .`.

**Declined suggestions:** None.

# Release Ops

- **Suggested SemVer bump:** `minor` (backward-compatible new governance observability feature).
- **Operational impact:** Zero new environment variables, zero new external dependencies (`go.mod` unchanged), `CGO_ENABLED=0` cross-compilation preserved. Default audit log path `.pipeline-state/hook-audit.jsonl` is already covered by `.gitignore` (`.pipeline-state/`), requiring zero migration steps for existing projects.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test -race ./...` passing across all 22 tested packages and `FuzzAuditVerifyAndParse` (30s / 85,909 execs) passing
- [x] Scope covered by unit, integration, adversarial security, CLI, and fuzz tests
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
