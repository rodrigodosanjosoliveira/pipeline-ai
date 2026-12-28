---
delivery_id: DEL-075
task_code: TASK-075
title: CLI-to-MCP Parity Tools (pipeline_triage_classify, pipeline_pr_comments, pipeline_queue, pipeline_metrics_audit) with Root-Containment & Fail-Closed Security Hardening
type: feat
status: in review
require_security: true
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-28
---

# Context

Four high-value governance workflows introduced in recent deliveries were previously accessible only via CLI subcommands (`pipeline-ai triage classify`, `pipeline-ai pr comments`, `pipeline-ai queue`, and `pipeline-ai metrics audit`), leaving MCP clients (Antigravity, Gemini, Claude) without native structured access over JSON-RPC 2.0 stdio:

1. **CLI-to-MCP parity gap:** Autonomous agents connected over MCP had to shell out to the CLI binary instead of invoking typed MCP tools for zero-token deterministic triage classification, PR review comment/check collection, prioritized local task queue management, and tamper-evident `PreToolUse` hook audit verification.
2. **Untrusted MCP tool argument surface:** Exposing directory-scoped, subprocess-invoking, and filesystem-mutating capabilities over JSON-RPC requires strict root containment, symlink/non-regular file refusal (for `.pipeline-ai.json`, `.pipeline-state`, `queue.json`, and audit logs), bounded input validation, subprocess timeout enforcement, and credential redaction so untrusted arguments cannot escape `Server.RootDir`, exhaust memory, or leak tokens.

# Scope

- **4 new native MCP parity tools (`tools/list` expanded from 13 to 17):**
  - `pipeline_triage_classify` (`text`, `paths`, `labels`, `dir`): wraps `triage.Classify` with bounded input lengths/item counts and root-contained `.pipeline-ai.json` loading.
  - `pipeline_pr_comments` (`pr`, `dir`, `max_body_chars`): wraps `pr.Collect` with a 20-second timeout, bounded `max_body_chars` (`<= 4000`), unexported `prRunner pr.CmdRunner` testability seam (preserving `NewServer(rootDir string) *Server` signature), and token redaction (`GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN`).
  - `pipeline_queue` (`action`: `add`/`next`/`done`/`fail`/`list`, `dir`, `id`, `title`, `kind`, `max_attempts`, `claim`, `reason`): wraps `internal/queue` with strict input validation and `os.Lstat` safety checks on `.pipeline-state` and `queue.json`.
  - `pipeline_metrics_audit` (`dir`): wraps `audit.SummarizeFileInRoot` using root-contained config discovery, zero side-effect files, and `IsError: !sum.ChainValid`.
- **Fail-closed security hardening (`SEC-01`..`SEC-05`):**
  - `resolveContainedDir` with NUL-byte rejection, UNC `//` and non-absolute Windows drive rejection, `config.ResolvePath` 40-hop symlink resolution, and `isPathWithinRoot` containment verification.
  - `loadContainedConfig` with root-bounded ancestor walk and `os.Lstat` pre-I/O refusal of symlinked or non-regular `.pipeline-ai.json` files.
  - `checkQueuePathSafety` `os.Lstat` symlink/non-directory/non-regular-file refusal for `.pipeline-state` and `.pipeline-state/queue.json`.
  - Strict argument parsers (`parseStringArg`, `parseIntArg`, `parseBoolArg`, `parseStringSliceArg` with pre-split `strings.Count` cap, `parseQueueIDArg` rejecting control characters and oversized IDs).
- **Tests, fuzzing, and documentation:** Comprehensive table-driven unit tests, 17-tool schema parity assertions, adversarial security tests (`SEC-01`..`SEC-05`), continuous fuzz target (`FuzzMCPParityTools`), and updates to `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs/interactive/index.html`, and `docs-ai/deliveries/INDEX.md`.

**Out of scope:**
- Breaking changes to `NewServer(rootDir string) *Server` or existing 13 MCP tools and 5 `pipeline://` resources.
- External dependencies or changes to `go.mod` / `go.sum` (100% pure Go 1.24 stdlib preserved).
- Changes to CLI subcommands, `.pipeline-ai.json` schema, or persistence formats.

# Implementation

1. **`internal/mcp/server.go`:**
   - Added unexported `prRunner pr.CmdRunner` field on `Server` (`internal/mcp/server.go:37-40`) so tests can inject deterministic `gh` runners without altering `NewServer(rootDir string) *Server` (`internal/mcp/server.go:43`).
   - Registered the 4 new tools in `handleToolsList` (expanding `tools/list` from 13 to 17) and routed them in `handleToolsCall` (`internal/mcp/server.go:1767-1778`) to `handleTriageClassify` (`internal/mcp/server.go:1796`), `handlePRComments` (`internal/mcp/server.go:1875`), `handleQueue` (`internal/mcp/server.go:1941`), and `handleMetricsAudit` (`internal/mcp/server.go:2160`).
   - Implemented root-containment and path-safety helpers: `resolveContainedDir` (`internal/mcp/server.go:2209`, returning `(canonicalRoot, targetDir, err)` to avoid duplicate root resolution), `isPathWithinRoot` (`internal/mcp/server.go:2262`), `loadContainedConfig` (`internal/mcp/server.go:2282`, walking upward strictly within `canonicalRoot` and refusing symlinked/non-regular `.pipeline-ai.json` via `os.Lstat` before `config.Load`), and `checkQueuePathSafety` (`internal/mcp/server.go:2328`).
   - Implemented strict typed argument validators: `parseStringArg` (`internal/mcp/server.go:2361`), `parseIntArg` (`internal/mcp/server.go:2373`), `parseBoolArg` (`internal/mcp/server.go:2402`), `parseStringSliceArg` (`internal/mcp/server.go:2414`, with `strings.Count(v, ",") >= maxItems` pre-check before `strings.Split`), and `parseQueueIDArg` (`internal/mcp/server.go:2475`).
   - Enforced `prCollectTimeout = 20 * time.Second` and `redactSecrets` (`internal/mcp/server.go:2545`) covering `GH_TOKEN`, `GITHUB_TOKEN`, and `GH_ENTERPRISE_TOKEN` on `pipeline_pr_comments` error paths.
   - Wired `handleMetricsAudit` to `audit.SummarizeFileInRoot(baseDir, logPath)` with zero side-effect files and `IsError: !sum.ChainValid`.
2. **`internal/mcp/parity_test.go` & `internal/mcp/parity_fuzz_test.go`:**
   - Added 1,618 lines of table-driven functional, schema-parity, and adversarial security tests covering all 4 new tools and `SEC-01`..`SEC-05`, including `TestMCPParityContainedConfigSymlinkAndNonRegularRefusal` (8 subtests).
   - Added `FuzzMCPParityTools` (137 lines) exercising all 4 parity handlers with arbitrary JSON-RPC inputs, `os.RemoveAll` temporary directory cleanup, and `scanner.Err()` checking.
3. **Documentation:** Updated `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, and `docs/interactive/index.html` (per D-46), created `docs-ai/deliveries/DEL-075/report.md`, reconciled `DEL-074` to `completed`, and registered `DEL-075` in `docs-ai/deliveries/INDEX.md`.

**Modified files:**
- `internal/mcp/server.go` — Added 4 native MCP parity tools (`pipeline_triage_classify`, `pipeline_pr_comments`, `pipeline_queue`, `pipeline_metrics_audit`), unexported `prRunner` seam, root-containment & symlink/non-regular refusal helpers, bounded typed argument parsers, timeout enforcement, and secret redaction (+840/-1 lines).
- `internal/mcp/parity_test.go` — Table-driven unit, 17-tool schema parity, and adversarial `SEC-01`..`SEC-05` security tests (1,618 lines).
- `internal/mcp/parity_fuzz_test.go` — Continuous fuzz target `FuzzMCPParityTools` with `os.RemoveAll` cleanup and `scanner.Err()` validation (137 lines).
- `README.md` — Updated MCP tool count (`13` → `17`) and documented all 4 new MCP parity tools under `### MCP Tools`.
- `docs-ai/03-MODULE-QUICK-MAP.md` — Updated `internal/mcp` entry to reflect 17 tools, 5 `pipeline://` resources, and root-containment hardening.
- `docs/interactive/index.html` — Updated Module 01 (`Pipeline`) and Module 05 (`DORA & Tiers`) with the 17 MCP tools and CLI ↔ MCP parity (`DEL-075`, per D-46).
- `docs-ai/deliveries/DEL-075/report.md` — Delivery report for `DEL-075`.
- `docs-ai/deliveries/INDEX.md` — Reconciled `DEL-074` to `completed` and registered `DEL-075` (`in review`).

# Security

- **Security surface touched:** MCP JSON-RPC tool boundary handling untrusted paths, directory traversal, symlinks, `.pipeline-ai.json` config discovery, subprocess invocation (`gh` CLI), local queue state mutation (`.pipeline-state/queue.json`), and tamper-evident audit log verification (`internal/mcp/server.go`).
- **PRE `SECURITY_REQUIREMENTS` cross-audit (all verified PASS in Round 2 by `security-review` — 0 CRITICAL/HIGH/MEDIUM/LOW findings):**
  - **`SEC-01` (Root Containment & Symlink-Escape/UNC Refusal on `dir` and `.pipeline-ai.json` `loadContainedConfig`):** `resolveContainedDir` (`internal/mcp/server.go:2209-2260`) and `isPathWithinRoot` (`internal/mcp/server.go:2262-2280`) reject NUL bytes, Windows UNC `//` paths, non-absolute Windows drive paths, traversal (`..`), and symlinks resolving outside `canonicalRoot` via `config.ResolvePath` (40-hop loop cap). `loadContainedConfig` (`internal/mcp/server.go:2282-2326`) walks strictly within `canonicalRoot` and uses `os.Lstat` to refuse symlinked or non-regular `.pipeline-ai.json` files prior to I/O.
  - **`SEC-02` (Fail-Closed Config & Root-Contained Tamper-Evident Audit Verification in `pipeline_metrics_audit`):** `handleMetricsAudit` (`internal/mcp/server.go:2160-2207`) discovers `.pipeline-ai.json` via `loadContainedConfig` (failing closed on malformed or unsafe `hook_audit.path`), invokes `audit.SummarizeFileInRoot(baseDir, logPath)` without creating side-effect files, and returns `IsError: !sum.ChainValid` whenever hash-chain tampering, missing-active-with-backups, or symlink escapes are detected.
  - **`SEC-03` (Pre-I/O Symlink & Non-Regular File Refusal in `pipeline_queue`):** `checkQueuePathSafety` (`internal/mcp/server.go:2328-2359`) verifies via `os.Lstat` that `.pipeline-state` (when present) is a real non-symlink directory and `.pipeline-state/queue.json` (when present) is a regular non-symlink file before every `pipeline_queue` operation.
  - **`SEC-04` (Subprocess Timeout, Strict Arg Validation, Bounded Untrusted Output & Secret Redaction in `pipeline_pr_comments`):** `handlePRComments` (`internal/mcp/server.go:1875-1939`) validates `pr` (`>= 0`) and `max_body_chars` (`<= 4000`), executes `pr.Collect` under `context.WithTimeout(..., 20*time.Second)` (`prCollectTimeout`), and sanitizes error outputs via `redactSecrets` (`internal/mcp/server.go:1912,2545`) across `GH_TOKEN`, `GITHUB_TOKEN`, and `GH_ENTERPRISE_TOKEN`.
  - **`SEC-05` (Strict Type Validation, Payload Bounds, `strings.Count` Pre-Check & Control-Character Rejection):** `handleTriageClassify` (`internal/mcp/server.go:1796-1873`), `handlePRComments` (`internal/mcp/server.go:1875-1939`), `handleQueue` (`internal/mcp/server.go:1941-2158`), and helpers (`parseStringArg`, `parseIntArg`, `parseBoolArg`, `parseStringSliceArg`, `parseQueueIDArg` at `internal/mcp/server.go:2361-2493`) enforce strict JSON types, reject NUL/control characters, cap payload sizes (`maxTriageTextBytes = 64 KiB`, `maxTriagePaths = 500`, `maxTriageLabels = 100`, `maxPRBodyChars = 4000`, `maxQueueIDBytes = 128`, `maxQueueTitleBytes = 512`, `maxQueueReasonBytes = 1024`, `maxQueueAttempts = 100`), and guard against `strings.Split` allocation amplification via `strings.Count(v, ",") >= maxItems` before splitting.
- **Review findings remediated in Round 2 (0 remaining blockers or findings):**
  - Round 1 `code-reviewer` + `security-review` MEDIUM blocker: `loadContainedConfig` validated only `filepath.Dir(cfgPath)` and `cfg.Root()` without `os.Lstat(cfgPath)`, permitting symlinked or non-regular `.pipeline-ai.json` files to bypass containment — fixed with root-bounded upward walk and pre-I/O `os.Lstat` symlink/non-regular refusal (`internal/mcp/server.go:2282-2326`) plus 8 dedicated subtests in `TestMCPParityContainedConfigSymlinkAndNonRegularRefusal`.
  - Round 1 LOW finding 1: `strings.Split` allocation amplification before `maxItems` in `parseStringSliceArg` — fixed with `strings.Count(v, ",") >= maxItems` pre-check (`internal/mcp/server.go:2460-2462`).
  - Round 1 LOW finding 2: Windows UNC `//` path probing before `isPathWithinRoot` — fixed with explicit `strings.HasPrefix(norm, "//")` guard (`internal/mcp/server.go:2227-2229`).
  - Round 1 INFO finding: Added `GH_ENTERPRISE_TOKEN` alongside `GH_TOKEN` and `GITHUB_TOKEN` in `redactSecrets` (`internal/mcp/server.go:1912`).
- **Supply chain:** `go.mod` and `go.sum` are untouched (100% pure Go 1.24 stdlib, zero external dependencies). `go mod verify` passed (`all modules verified`). `govulncheck` is not installed in local PATH and runs automatically via `govulncheck ./...` in CI.

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...
(exit 0)

$ CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ go mod verify
all modules verified

$ go run ./cmd/pipeline-ai doctor
(8/8 checks PASS, exit 0)

$ go run ./cmd/pipeline-ai debt -dir .
Tracked deliberate shortcuts (total: 0)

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

$ go test -fuzz=FuzzMCPParityTools -fuzztime=30s ./internal/mcp
fuzz: elapsed: 30s, execs: 729115, new interesting: 165
PASS (0 failures)
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| MCP `tools/list` expansion from 13 to 17 tools & JSON Schema contract validation | `TestMCPParityToolsList` in `internal/mcp/parity_test.go` |
| `pipeline_triage_classify` deterministic classification, bounded inputs, array & CSV `strings.Count` pre-check, and contained config (`SEC-01`, `SEC-05`) | `TestMCPTriageClassify` in `internal/mcp/parity_test.go` |
| `pipeline_pr_comments` comment/check collection, `prRunner` injection, 20s timeout, `max_body_chars` bounds, and token redaction (`SEC-04`, `SEC-05`) | `TestMCPPRComments` in `internal/mcp/parity_test.go` |
| `pipeline_queue` lifecycle (`add`/`next`/`done`/`fail`/`list`), circuit breaker, input bounds, and pre-I/O symlink/non-regular path guards (`SEC-03`, `SEC-05`) | `TestMCPQueue` in `internal/mcp/parity_test.go` |
| `pipeline_metrics_audit` fail-closed config, root-contained SHA-256 chain verification, `IsError: !sum.ChainValid`, and zero side-effect files (`SEC-02`) | `TestMCPMetricsAudit` in `internal/mcp/parity_test.go` |
| Root containment, traversal, symlink escape, UNC `//`, and non-absolute Windows drive refusal across all 4 parity tools (`SEC-01`) | `TestMCPParityRootContainmentSEC01` in `internal/mcp/parity_test.go` |
| `loadContainedConfig` `os.Lstat` refusal of symlinked and non-regular `.pipeline-ai.json` across root & subdirectory walks (`SEC-01`, `SEC-02`) | `TestMCPParityContainedConfigSymlinkAndNonRegularRefusal` (8 subtests) in `internal/mcp/parity_test.go` |
| Fuzzing all 4 MCP parity handlers against malformed JSON-RPC arguments and adversarial paths (`SEC-01`..`SEC-05`) | `FuzzMCPParityTools` in `internal/mcp/parity_fuzz_test.go` |

# Code Review

**Blockers:** None (Round 1 `code-reviewer` and `security-review` identified 1 MEDIUM blocker — `loadContainedConfig` missing pre-I/O `os.Lstat` check on `.pipeline-ai.json` — plus 2 LOW security findings, 1 INFO finding, and 3 code-review suggestions; all findings were remediated in Round 2 TDD and verified PASS with 0 blockers and 0 suggestions by `code-reviewer` and 0 CRITICAL/HIGH/MEDIUM/LOW findings by `security-review`).

**Accepted suggestions:**
- Eliminated duplicate root resolution by returning `(canonicalRoot, targetDir, err)` from `resolveContainedDir` (`internal/mcp/server.go:2209`).
- Added `strings.Count(v, ",") >= maxItems` allocation pre-check before `strings.Split` in `parseStringSliceArg` (`internal/mcp/server.go:2460-2462`).
- Added Windows UNC `//` path rejection prior to `isPathWithinRoot` (`internal/mcp/server.go:2227-2229`).
- Added `GH_ENTERPRISE_TOKEN` to `redactSecrets` in `handlePRComments` (`internal/mcp/server.go:1912`).
- Added `os.RemoveAll` cleanup and `scanner.Err()` verification in `FuzzMCPParityTools` (`internal/mcp/parity_fuzz_test.go`).

**Declined suggestions:** None (every Round 1 blocker and suggestion was accepted, tested, and verified in Round 2).

# Release Ops

- **Suggested SemVer bump:** `minor` (backward-compatible addition of 4 native MCP tools expanding `tools/list` from 13 to 17; zero breaking changes to `NewServer`, existing MCP tools/resources, CLI flags, or `.pipeline-ai.json`).
- **Packaging & cross-compilation:** Pure Go 1.24 stdlib (`go.mod`/`go.sum` untouched, zero external dependencies) verified with `CGO_ENABLED=0` across `linux/amd64`, `darwin/arm64`, and `windows/amd64`, and plugin bundle verified via `pipeline-ai plugin verify -dir plugin`.
- **Operational readiness & rollback:** Zero new required environment variables or migrations. Existing token env vars (`GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN`) are automatically redacted from `pipeline_pr_comments` error outputs. Fully reversible via `git revert` with no irreversible on-disk format changes.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean (including `CGO_ENABLED=0` cross-builds for `linux/amd64`, `darwin/arm64`, and `windows/amd64`)
- [x] `go vet ./...` clean
- [x] `go test -race -count=1 ./...` passing across all 22 tested packages, plus `FuzzMCPParityTools` (30s / 729,115 execs, 0 failures) passing
- [x] Scope covered by table-driven unit, schema parity, adversarial security (`SEC-01`..`SEC-05`), and fuzz tests
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
