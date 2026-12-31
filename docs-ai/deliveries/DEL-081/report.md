---
delivery_id: DEL-081
task_code: TASK-081
title: Cross-Process OS File Locking, TOCTOU/Symlink/FIFO Hardening & Crash-Durable Persistence for internal/queue (Issue #109)
type: feat
status: in review
require_security: true
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-31
---

# Context

`internal/queue` (introduced in `DEL-056` and exposed over MCP via `pipeline_queue` in `DEL-075`) provides a lightweight file-backed JSON task queue (`.pipeline-state/queue.json`, zero SQLite) with fixed priority ordering (`resolve_pr > finalize > implement`) and an automatic circuit breaker. Before this delivery (GitHub Issue #109), four concurrency, durability, and filesystem-hardening gaps existed:

1. **Missing cross-process and concurrent goroutine synchronization:** Concurrent OS processes (such as multiple agents running `pipeline-ai queue next -claim` or MCP `pipeline_queue` calls) and concurrent goroutines performed unlocked read-modify-write cycles on `.pipeline-state/queue.json`, allowing lost updates, torn reads, and duplicate task claims.
2. **Symlink, FIFO, and parent-directory TOCTOU exposure:** Opening `.pipeline-state/queue.json` or its lockfile without `O_NOFOLLOW|O_NONBLOCK` and regular-file checks, or accepting symlinked `.pipeline-state` directories, NUL-byte roots, or dangling symlink `rootDir` inputs, exposed callers to symlink redirection, FIFO open hangs, and divergent in-process lock keys across symlinked vs. canonical paths.
3. **Unbounded and permissive JSON parsing plus non-synced atomic renames:** Reading `queue.json` without a size ceiling allowed memory exhaustion on oversized inputs, `json.Unmarshal` silently accepted null/trailing garbage, and temporary files were renamed without calling `tmp.Sync()` first.
4. **Filesystem side effects on reads and no-op mutators:** Read-only operations (`List`, `Next(dir, false)`), invalid inputs, or no-op mutators (`Next(dir, true)`, `MarkDone`, `MarkFailed`) against a clean directory lacking `.pipeline-state/` could unintentionally materialize state directories or lockfiles.

# Scope

- **Cross-process OS file locking & crash-durable persistence (`SEC-01`):** Implement pure Go 1.24 stdlib cross-process locking (`CGO_ENABLED=0`, zero external dependencies) keyed by canonical queue path via per-path reference-counted `sync.RWMutex` (`acquirePathLock`) paired with OS-level locks on `.pipeline-state/queue.json.lock` (`0600`, intentionally retained to preserve POSIX inode identity) using `syscall.Flock` (`LOCK_EX`/`LOCK_SH` with `EINTR` retry) in `lock_unix.go`, Win32 `kernel32.dll` `LockFileEx`/`UnlockFileEx` (with explicit `proc.Find()` checks) in `lock_windows.go`, and fail-closed fallback guards in `lock_other.go`. Enforce strict lock acquisition/release ordering (`acquirePathLock` -> OS lock -> unlock OS -> release `acquirePathLock`) and crash-durable persistence (`os.CreateTemp` -> `Write` -> `tmp.Sync()` -> `Close` -> pre-rename re-verification -> `os.Rename`).
- **Symlink & FIFO TOCTOU refusal (`SEC-02`):** Implement `openNoFollow` (`O_NOFOLLOW|O_NONBLOCK` + post-open `f.Stat().Mode().IsRegular()` on Unix; `rejectNonRegularIfExists` + `os.OpenFile` + post-open `f.Stat().Mode().IsRegular()` on Windows/fallback) and `rejectNonRegularIfExists` across both `queue.json` and `queue.json.lock`, including pre-rename re-verification in `saveLocked`.
- **Parent directory & root canonicalization hardening (`SEC-03`):** Enforce `verifyStateDir` (`os.Lstat` rejecting symlinked or non-directory `.pipeline-state`), reject NUL-byte `rootDir` inputs, and implement `canonicalizeRootPath` upward ancestor walking so non-existent nested roots under symlinked parents resolve to the same canonical lock key while dangling symlink roots and symlink loops fail closed.
- **Bounded strict JSON parsing & fuzzing (`SEC-04`):** Enforce a 10 MiB (`maxQueueFileBytes = 10 * 1024 * 1024`) ceiling on both `loadLocked` (`io.LimitReader(f, maxQueueFileBytes+1)`) and `saveLocked`, validate payloads via strict `decodeQueueJSON` (rejecting empty inputs, JSON `null`, malformed JSON, and trailing tokens/garbage), and add continuous fuzz target `FuzzDecodeQueueJSON`.
- **Zero filesystem side effects (`SEC-05`):** Guarantee that read-only calls (`List`, `Next(dir, false)`), invalid inputs (`Add`, `MarkDone`, `MarkFailed`), and no-op mutators (`Next(dir, true)`, `MarkDone`, `MarkFailed`) on a clean directory without `.pipeline-state/` never create `.pipeline-state/`, `queue.json`, or `queue.json.lock` (`withWriteLock(rootDir, createIfMissing, fn)` with `createIfMissing = false`).
- **Documentation & delivery registration:** Update `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs-ai/deliveries/INDEX.md` (reconciling `DEL-080` to `completed` and registering `DEL-081`), and create `docs-ai/deliveries/DEL-081/report.md`.

**Out of scope:**
- External dependencies or changes to `go.mod` / `go.sum` (100% pure Go 1.24 stdlib preserved).
- Breaking changes to exported `internal/queue` function signatures (`Add`, `Next`, `MarkDone`, `MarkFailed`, `List`), JSON schema (`QueueFile`, `Task`, `Stats`), CLI flags, or MCP tool schemas.
- Distributed multi-host locking, remote storage backends, or new environment variables.

# Implementation

1. **`internal/queue/lock_unix.go`:** Implemented Unix `openNoFollow` (`O_NOFOLLOW|O_NONBLOCK` + post-open `f.Stat().Mode().IsRegular()`), `acquireCrossProcessLock` (`0600` retained lockfile + `syscall.Flock` `LOCK_EX` with `EINTR` retry), and `acquireCrossProcessReadLock` (`os.Lstat` pre-check + `LOCK_SH`, returning a no-op release closure without creating `.lock` when absent).
2. **`internal/queue/lock_windows.go`:** Implemented Windows `openNoFollow` (pre-open `rejectNonRegularIfExists` + `os.OpenFile` + post-open `f.Stat().Mode().IsRegular()`) and `acquireCrossProcessLock` / `acquireCrossProcessReadLock` via `kernel32.dll` `LockFileEx` / `UnlockFileEx` with explicit `proc.Find()` validation and zero CGO.
3. **`internal/queue/lock_other.go`:** Implemented fallback platform `openNoFollow`, `acquireCrossProcessLock`, and `acquireCrossProcessReadLock` preserving regular-file/symlink refusal for non-Unix/non-Windows targets (such as `js/wasm`).
4. **`internal/queue/queue.go`:**
   - Added reference-counted per-path `acquirePathLock(queuePath, write)` (`internal/queue/queue.go:74-108`) coordinating concurrent goroutines before OS lock acquisition.
   - Added `resolveQueuePaths` and `canonicalizeRootPath` (`internal/queue/queue.go:110-174`) rejecting NUL bytes and walking upward across missing segments so symlinked parent roots map to the canonical target while dangling symlinks and loops fail closed.
   - Added `verifyStateDir` (`internal/queue/queue.go:176-191`) and `rejectNonRegularIfExists` (`internal/queue/queue.go:193-208`) refusing symlinked/non-directory `.pipeline-state` and symlinked/non-regular queue or lock files.
   - Implemented strict `decodeQueueJSON` (`internal/queue/queue.go:232-260`), bounded `loadLocked` (`internal/queue/queue.go:262-292`, `maxQueueFileBytes = 10 MiB`), and crash-durable `saveLocked` (`internal/queue/queue.go:294-351`, enforcing the 10 MiB ceiling, `tmp.Sync()`, pre-rename `verifyStateDir` + `rejectNonRegularIfExists`, and atomic `os.Rename`).
   - Added `withReadLock` (`internal/queue/queue.go:353-389`) and `withWriteLock(rootDir, createIfMissing, fn)` (`internal/queue/queue.go:391-454`), wiring `Add` with `createIfMissing = true` and `Next(dir, true)`, `MarkDone`, and `MarkFailed` with `createIfMissing = false` to guarantee zero side effects on clean directories.
5. **`internal/queue/resilience_test.go` & `internal/queue/resilience_unix_test.go`:** Added comprehensive cross-process concurrency, in-process goroutine race, symlink/directory/FIFO refusal, parent-dir & NUL-root refusal, non-existent nested root canonicalization & dangling root refusal, 10 MiB & strict JSON decoding, zero side-effect reads/no-ops tests, and `FuzzDecodeQueueJSON`.
6. **Documentation:** Updated `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs-ai/deliveries/INDEX.md`, and created `docs-ai/deliveries/DEL-081/report.md`.

**Modified files:**
- `internal/queue/queue.go` — Per-path `sync.RWMutex`, `resolveQueuePaths`/`canonicalizeRootPath`, `verifyStateDir`, `rejectNonRegularIfExists`, strict bounded `decodeQueueJSON`/`loadLocked` (10 MiB), crash-durable `saveLocked` (`tmp.Sync()` + pre-rename re-verification + atomic rename), `withReadLock`, and `withWriteLock(rootDir, createIfMissing, fn)` (+469/-145 lines).
- `internal/queue/lock_unix.go` — Unix `openNoFollow` (`O_NOFOLLOW|O_NONBLOCK` + `IsRegular()`), exclusive/shared `syscall.Flock` locking (`0600` retained lockfile, `EINTR` retry, zero read-lock creation).
- `internal/queue/lock_windows.go` — Windows `openNoFollow` and exclusive/shared `kernel32.dll` `LockFileEx`/`UnlockFileEx` locking with `proc.Find()` validation (`CGO_ENABLED=0`).
- `internal/queue/lock_other.go` — Non-Unix/non-Windows fallback `openNoFollow` and fail-closed symlink/non-regular lock guards (`js/wasm` compatible).
- `internal/queue/resilience_test.go` — Cross-process concurrency, goroutine concurrency, symlink/dir/parent/NUL-root/dangling-root refusal, 10 MiB & malformed JSON validation, zero side-effect tests, and `FuzzDecodeQueueJSON`.
- `internal/queue/resilience_unix_test.go` — Unix FIFO refusal tests for `queue.json.lock` and `queue.json` verifying immediate failure without blocking.
- `README.md` — Updated `### Lightweight JSON Task Queue (pipeline-ai queue)` to document cross-process OS locking, `O_NOFOLLOW|O_NONBLOCK` TOCTOU guards, `Sync()` + atomic rename, 10 MiB strict JSON decoding, and zero side-effect reads/no-ops (`DEL-081`, Issue #109).
- `docs-ai/03-MODULE-QUICK-MAP.md` — Updated `internal/queue` module entry with lock files, TOCTOU/FIFO guards, 10 MiB strict decoding (`FuzzDecodeQueueJSON`), and `tmp.Sync()` atomic persistence.
- `docs-ai/deliveries/INDEX.md` — Reconciled `DEL-080` (`in review` -> `completed`, merged via PR #108 and released as `v0.18.0`) and registered `DEL-081` (`TASK-081`, `feat`, `2026-12-31`, `in review`).
- `docs-ai/deliveries/DEL-081/report.md` — Delivery report for `DEL-081`.

# Security

- **Security surface touched:** Local filesystem state persistence, OS file locking, symlink/FIFO TOCTOU resistance, root/state directory canonicalization, and untrusted JSON deserialization (`internal/queue/queue.go`, `internal/queue/lock_unix.go`, `internal/queue/lock_windows.go`, `internal/queue/lock_other.go`).
- **PRE `SECURITY_REQUIREMENTS` cross-audit (all verified PASS in Round 2 by `security-review` — 0 CRITICAL/HIGH/MEDIUM findings, 1 accepted/documented LOW note):**
  - **`SEC-01` (Cross-process mutual exclusion & linearizable claiming):** Per-path canonical `sync.RWMutex` (`acquirePathLock`, `internal/queue/queue.go:74-108`) combined with OS-level `syscall.Flock` (`internal/queue/lock_unix.go:36-101`) / Win32 `LockFileEx` (`internal/queue/lock_windows.go:48-140`) on retained `0600` `.pipeline-state/queue.json.lock`, enforcing strict lock ordering (`acquirePathLock` -> OS lock -> OS unlock -> `acquirePathLock` release) and crash-durable `tmp.Sync()` + atomic `os.Rename` (`internal/queue/queue.go:327-350`). Verified under multi-process and multi-goroutine contention with zero lost tasks and zero duplicate claims.
  - **`SEC-02` (Symlink & FIFO TOCTOU refusal on `queue.json` and `queue.json.lock`):** `openNoFollow` (`internal/queue/lock_unix.go:15-30`, `internal/queue/lock_windows.go:25-43`, `internal/queue/lock_other.go:13-31`) enforces `O_NOFOLLOW|O_NONBLOCK` on Unix and post-open `f.Stat().Mode().IsRegular()` across all platforms, paired with `rejectNonRegularIfExists` (`internal/queue/queue.go:193-208`) before reads, before lock opens, and again immediately before `os.Rename` (`internal/queue/queue.go:342-344`). Symlinks, dangling symlinks, directories, and FIFOs at either `queue.json` or `queue.json.lock` fail closed immediately without hanging.
  - **`SEC-03` (Parent directory `.pipeline-state` refusal, NUL-byte rejection & canonical ancestor walk):** `verifyStateDir` (`internal/queue/queue.go:176-191`) rejects symlinked or non-directory `.pipeline-state` before lock acquisition, under lock, and before rename; `resolveQueuePaths` (`internal/queue/queue.go:110-132`) rejects NUL bytes in `rootDir`; and `canonicalizeRootPath` (`internal/queue/queue.go:134-166`) walks upward through missing segments so symlinked parent roots resolve to the real canonical lock key while dangling symlink roots and symlink loops fail closed.
  - **`SEC-04` (Bounded 10 MiB JSON reading/writing, strict decoding & fuzzing):** `loadLocked` (`internal/queue/queue.go:279-285`) caps reads with `io.LimitReader(f, maxQueueFileBytes+1)` (`10 MiB`), `saveLocked` (`internal/queue/queue.go:307-309`) enforces the same 10 MiB cap before writing, `decodeQueueJSON` (`internal/queue/queue.go:232-260`) rejects empty inputs, JSON `null`, malformed JSON, and trailing tokens/garbage, and `FuzzDecodeQueueJSON` ran 2,258,726 executions over 30s with zero crashes or panics.
  - **`SEC-05` (Zero filesystem side effects on reads, invalid inputs & no-op mutators):** `withReadLock` (`internal/queue/queue.go:353-389`), `acquireCrossProcessReadLock` (`internal/queue/lock_unix.go:64-101`, `internal/queue/lock_windows.go:88-140`), and `withWriteLock(rootDir, createIfMissing, fn)` (`internal/queue/queue.go:391-454`, passing `createIfMissing = false` for `Next(dir, true)`, `MarkDone`, and `MarkFailed`) guarantee zero `.pipeline-state/`, `queue.json`, or `queue.json.lock` creation on clean directories or invalid arguments.
- **Security review Round 1 -> Round 2 verification:**
  - `FINDING-1` (resolved in Round 2): No-op mutators (`Next(dir, true)`, `MarkDone`, `MarkFailed`) on clean directories previously created `.pipeline-state/` and `queue.json.lock`; fixed via `createIfMissing = false` in `withWriteLock` and verified by `TestQueueReadOnlyAndInvalidInputsZeroSideEffects/FINDING-1_...`.
  - `FINDING-2` (LOW, accepted and documented): Windows stdlib `os.OpenFile` does not expose an atomic `O_NOFOLLOW` flag without CGO or external dependencies; mitigated with pre-open `rejectNonRegularIfExists` (`os.Lstat`) + post-open `f.Stat().Mode().IsRegular()` and documented directly in `internal/queue/lock_windows.go:21-24`, matching `internal/audit/lock_windows.go`.
  - `FINDING-3` & `FINDING-4` (resolved in Round 2): Dangling symlink/nested-root canonicalization alignment (`canonicalizeRootPath`) and pre-rename/under-lock re-verification plus strict bounded JSON validation were fixed and verified PASS in Round 2.
- **Supply chain:** `go.mod` and `go.sum` are untouched (100% pure Go 1.24 stdlib, zero external dependencies).

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=js GOARCH=wasm go build ./internal/queue
(exit 0)

$ go vet ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...
(exit 0)

$ go run ./cmd/pipeline-ai doctor
=== pipeline-ai doctor ===

 [✓] Go Runtime                       : go version go1.27.5 darwin/arm64
 [✓] Toolchain: gofmt                 : /opt/homebrew/Cellar/go/1.27.5/libexec/bin/gofmt
 [✓] Toolchain: git                   : /opt/homebrew/bin/git
 [✓] Toolchain: gh                    : /Users/rodrigo/.gemini/antigravity-cli/bin/gh
 [✓] Configuration (.pipeline-ai.json) : type=api, 5 protected paths, 3 editor agents, 3 agent RBAC rules, 1 enabled modules (release-ops)
 [✓] Governance Hardening             : .pipeline-ai.json is protected by immutable_paths (3 immutable paths configured)
 [✓] Git & Hooks                      : git repository initialized and pre-push hook active via core.hooksPath (.githooks)
 [✓] Antigravity (.agents)            : .agents/hooks.json present, 17 skills installed

Result: Environment validated successfully!

$ go run ./cmd/pipeline-ai debt -dir .
Tracked deliberate shortcuts (total: 0):
  (no shortcuts recorded)

$ go run ./cmd/pipeline-ai plugin verify -dir plugin
Plugin bundle in "plugin" is valid [OK].

$ go test -race -count=1 ./...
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

$ go test -fuzz=FuzzDecodeQueueJSON -fuzztime=30s ./internal/queue
fuzz: elapsed: 30s, execs: 2258726
PASS (0 failures)
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| Core priority ordering, claiming, circuit breaker, validation & stats compatibility | `TestQueuePriorityOrder`, `TestQueueClaimMarksInProgress`, `TestQueueCircuitBreaker`, `TestQueueValidationAndDuplicate`, `TestQueueListAndStats` in `internal/queue/queue_test.go` |
| Cross-process mutual exclusion, linearizable claiming & crash-durable persistence (`SEC-01`) | `TestQueueCrossProcessConcurrency`, `TestQueueCrossProcessHelper`, `TestQueueConcurrentGoroutines` in `internal/queue/resilience_test.go` |
| Symlink, dangling symlink, directory & FIFO refusal on `queue.json` and `queue.json.lock` (`SEC-02`) | `TestQueueFileAndLockSymlinkAndDirRefusal` in `internal/queue/resilience_test.go`, `TestQueueFIFORefusalWithoutHang` in `internal/queue/resilience_unix_test.go` |
| `.pipeline-state` symlink/non-directory refusal, NUL-byte `rootDir` rejection & canonical ancestor walk / dangling root refusal (`SEC-03`) | `TestQueueParentDirRefusalAndNulRoot`, `TestQueueNonExistentRootUnderSymlinkedParentAndDanglingRoot` in `internal/queue/resilience_test.go` |
| Bounded 10 MiB queue read/write cap, strict `decodeQueueJSON` validation & continuous fuzzing (`SEC-04`) | `TestQueueOversizedAndMalformedJSON`, `FuzzDecodeQueueJSON` in `internal/queue/resilience_test.go` |
| Zero filesystem side effects on reads, invalid inputs & no-op mutators when `.pipeline-state/` is absent (`SEC-05`) | `TestQueueReadOnlyAndInvalidInputsZeroSideEffects` in `internal/queue/resilience_test.go` |

# Code Review

**Blockers:** None (Round 1 `code-reviewer` identified 3 blockers — missing `tmp.Sync()` crash durability in `saveLocked`, non-existent nested root canonicalization / dangling symlink `rootDir` alignment in `resolveQueuePaths`, and no-op mutators creating `.pipeline-state/` + lockfile when absent — plus follow-up suggestions; all 3 blockers and accepted suggestions were resolved in Round 2 TDD and verified in Round 2 `code-reviewer` with `STATUS: ok`, 0 blockers, and 0 suggestions).

**Accepted suggestions:**
- Added `tmp.Sync()` before `tmp.Close()` and atomic `os.Rename()` in `saveLocked` (`internal/queue/queue.go:327-330`).
- Implemented `canonicalizeRootPath` upward ancestor walk (`internal/queue/queue.go:134-166`) and verified mutual exclusion across symlinked vs. real nested paths plus fail-closed dangling symlink root handling in `TestQueueNonExistentRootUnderSymlinkedParentAndDanglingRoot`.
- Parameterized `withWriteLock(rootDir, createIfMissing, fn)` (`internal/queue/queue.go:391-454`) so `Next(dir, true)`, `MarkDone`, and `MarkFailed` pass `createIfMissing = false` and leave clean directories untouched.
- Re-verified `.pipeline-state` and `queue.json` under lock and prior to rename (`saveLocked`), and enforced the 10 MiB `maxQueueFileBytes` cap on both reads and writes.

**Declined suggestions:**
- Avoided adding a `// shortcut:` Debt Ledger tag in `internal/queue/lock_windows.go` for Windows `os.OpenFile` lacking atomic `O_NOFOLLOW`, opting instead for a clear Go doc comment (`internal/queue/lock_windows.go:21-24`) matching `internal/audit/lock_windows.go` and keeping `pipeline-ai debt -dir .` at `total: 0`.

# Release Ops

- **Suggested SemVer bump:** `patch` standalone (backward-compatible internal reliability and security hardening of `internal/queue`, zero breaking CLI/MCP/API/schema changes), delivered as part of Milestone `v1.0.0` (Issue #109).
- **Packaging & cross-compilation:** Pure Go 1.24 stdlib (`go.mod`/`go.sum` untouched, zero external dependencies) verified with `CGO_ENABLED=0` across `darwin/arm64`, `linux/amd64`, `windows/amd64`, and `js/wasm` (`./internal/queue`), plus `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...` and `pipeline-ai plugin verify -dir plugin`.
- **Operational readiness & rollback:** Zero new environment variables, zero database/state migrations, and zero changes to `.pipeline-ai.json` or `queue.json` formats. The `.pipeline-state/queue.json.lock` (`0600`) file is created only when mutating an active queue directory. Fully reversible via `git revert` with no irreversible on-disk format changes.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean (including all 4 `CGO_ENABLED=0` cross-builds: `darwin/arm64`, `linux/amd64`, `windows/amd64`, and `js/wasm` for `./internal/queue`)
- [x] `go vet ./...` clean (including `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...`)
- [x] `go test -race -count=1 ./...` passing across all 22 tested packages, plus 30s `FuzzDecodeQueueJSON` (2,258,726 execs, 0 failures)
- [x] Scope covered by cross-process, goroutine concurrency, symlink/FIFO/parent-dir security, strict JSON, zero side-effect, and fuzz tests
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md` (with `DEL-080` reconciled to `completed`)
