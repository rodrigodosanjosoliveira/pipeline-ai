---
delivery_id: DEL-069
task_code: TASK-069
title: Deterministic Per-Agent File-Pattern RBAC (agent_permissions) in PreToolUse Hook
type: feat
status: in review
require_security: true
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-17
---

# Context

Resolves GitHub Issue [#96](https://github.com/rodrigodosanjosoliveira/pipeline-ai/issues/96). Previously, `pipeline-ai hook` (`PreToolUse`) enforced binary write access: any agent listed in `editor_agents` (`dev-implementation`, `test-writer`, `docs-update`) could edit any non-immutable path in the repository. Role boundaries—such as preventing `dev-implementation` from altering tests written during TDD, restricting `test-writer` to test files and fixtures, or confining `docs-update` to documentation—relied purely on prompt discipline rather than a deterministic runtime gate. Adding deterministic per-agent file-pattern RBAC (`agent_permissions`) enforces least-privilege write boundaries directly inside the `PreToolUse` hook with fail-closed path and symlink resolution.

# Scope

- Add optional `agent_permissions` (`map[string]AgentPermission{Allow, Deny}`) schema support and validation to `.pipeline-ai.json` in `internal/config`, preserving 100% backward compatibility when omitted or for unlisted agents.
- Implement a pure Go standard library glob validation and `O(P*N)` dynamic programming matcher (`matchGlob`) supporting `path.Match` segment wildcards, trailing `/` directory expansion (`/**`), and recursive `**` immune to catastrophic backtracking (ReDoS).
- Harden canonical path and symlink resolution (`resolveSymlinkAncestors` and `relToRoot`) in `internal/config/config.go` to expand dangling symlinks, resolve canonical parent directories before relative `..` collapse, bound symlink hop depth (`maxSymlinkHops = 40`), normalize backslashes, reject empty/NUL/Windows-drive paths on Unix, and anchor relative paths to `c.root`.
- Enforce strict Zero-Trust precedence in `internal/hook/hook.go` across both Antigravity and legacy hook protocols: `immutable_paths` > `agent_permissions.deny` > `agent_permissions.allow` > `protected_paths`/`editor_agents` > active delivery (strictly restricted to the `agent == ""` main session), with fail-closed conflict detection between `subagentId` and `agent_type` and relative target path anchoring against `startDir`/`cfg.Root()`.
- Surface configured RBAC rule counts in `internal/doctor/doctor.go` (`1 agent RBAC rule` / `N agent RBAC rules`).
- Populate default `agent_permissions` in embedded scaffold templates (`internal/scaffold/templates/pipeline-ai.{api,cli,desktop}.json`) and the repository's own `.pipeline-ai.json`.
- Cover all normal, adversarial, security, and fuzzing scenarios with stdlib table-driven tests and `FuzzCheckAgentWrite`.

**Out of scope:**
- Changing CLI subcommands, MCP tool contracts, or adding external dependencies (`go.mod`/`go.sum` remain untouched).
- Read-access or shell-command RBAC outside the `PreToolUse` file-editing tool surface.
- Retroactively migrating existing consumer `.pipeline-ai.json` files (existing configurations without `agent_permissions` retain legacy behavior).

# Implementation

1. **`internal/config/rbac.go` & `internal/config/config.go`:** Added `AgentPermission` (`allow`, `deny`) and `Config.AgentPermissions` (`json:"agent_permissions,omitempty"`). Implemented `validateAgentPermissions` (sorted key iteration, NUL/empty/duplicate Unicode case-folded agent key checks via `normalizeAgentName`, non-empty rule enforcement) and `validateGlobPattern` (rejecting empty/whitespace, NUL bytes, Unix absolute paths, Windows drive prefixes, `..` traversal segments, degenerate dot-only patterns, and malformed `path.Match` syntax). Implemented `CheckAgentWrite` and `matchGlob` using `O(P*N)` DP over slash-normalized segments where trailing `/` expands to `/**`. Hardened `resolveSymlinkAncestors` and `relToRoot` to iteratively resolve existing and dangling symlinks with `os.Lstat`/`os.Readlink`, canonicalize symlink parent directories via `filepath.EvalSymlinks(filepath.Dir(current))`, fail closed on symlink loops beyond `maxSymlinkHops = 40`, reject empty/whitespace/NUL/Windows-drive targets, normalize backslashes, and anchor relative paths to `c.root`.
2. **`internal/hook/hook.go`:** Enforced fail-closed agent identity resolution (`resolveAgent` rejects NUL bytes and conflicting `subagentId` vs `agent_type`), anchored relative target paths (`resolveTargetPath`) to `startDir`/`cfg.Root()` before policy evaluation, and enforced exact Zero-Trust precedence (`IsImmutable` → `CheckAgentWrite` → `IsProtected`/`IsEditorAgent` → `state.IsActive` restricted strictly to `agent == ""`).
3. **`internal/doctor/doctor.go`:** Extended `CheckConfig` to report `1 agent RBAC rule` / `N agent RBAC rules` when `agent_permissions` is configured, while omitting the suffix when empty and failing cleanly on invalid RBAC config.
4. **Scaffold templates & root config:** Added role-appropriate `agent_permissions` defaults (`dev-implementation`, `test-writer`, `docs-update`) to `internal/scaffold/templates/pipeline-ai.{api,cli,desktop}.json` (including frontend `*.test.ts(x)` / `*.spec.ts(x)` patterns for `api` and `desktop`) and `.pipeline-ai.json`.
5. **Documentation:** Documented `agent_permissions` RBAC precedence, glob semantics (`docs-ai/` vs `docs-ai`), and the `.pipeline-ai.json` `immutable_paths` recommendation in `README.md`, and registered `internal/config` and `internal/hook` in `docs-ai/03-MODULE-QUICK-MAP.md`.

**Modified files:**
- `internal/config/config.go` — Added `AgentPermission` / `AgentPermissions` fields and hardened `resolveSymlinkAncestors` and `relToRoot` for dangling symlinks, symlink parent canonicalization, symlink loops, backslashes, empty/NUL/Windows-drive paths, and root anchoring.
- `internal/config/rbac.go` — Added RBAC schema validation, `normalizeAgentName`, `validateGlobPattern`, `CheckAgentWrite`, and `O(P*N)` DP `matchGlob`.
- `internal/hook/hook.go` — Enforced Zero-Trust RBAC precedence, `resolveAgent` conflict/NUL rejection, `resolveTargetPath` anchoring, and `agent == ""` guard on active delivery bypass.
- `internal/doctor/doctor.go` — Reported singular/plural agent RBAC rule count in `CheckConfig`.
- `internal/scaffold/templates/pipeline-ai.api.json` — Added default `agent_permissions` rules for Go and frontend tests/docs.
- `internal/scaffold/templates/pipeline-ai.cli.json` — Added default `agent_permissions` rules for Go tests/docs.
- `internal/scaffold/templates/pipeline-ai.desktop.json` — Added default `agent_permissions` rules for Go and frontend tests/docs.
- `.pipeline-ai.json` — Added project `agent_permissions` for `dev-implementation`, `test-writer`, and `docs-update`.
- `internal/config/rbac_test.go` — Unit and adversarial tests for validation, glob matching, symlinks, dangling symlinks/loops, relative parent dangling symlinks inside symlinked directories, empty/NUL paths, backslashes, and pathological ReDoS patterns.
- `internal/config/rbac_fuzz_test.go` — Fuzz target `FuzzCheckAgentWrite` verifying panic freedom, `SEC-01`, `SEC-03`, and `SEC-04` invariants.
- `cmd/pipeline-hook/rbac_test.go` — End-to-end Antigravity and legacy hook integration tests covering RBAC precedence, symlinks, dangling symlinks/loops, shifted OS CWD, active delivery isolation, backslashes, malformed configs, and conflicting agent identity fields.
- `internal/doctor/rbac_test.go` — Unit tests for `CheckConfig` RBAC rule reporting and invalid config failure.
- `internal/scaffold/rbac_test.go` — Unit tests validating embedded API, CLI, and Desktop templates against `config.Load` and `CheckAgentWrite`.
- `README.md` — Documented `agent_permissions` RBAC configuration, Zero-Trust precedence, trailing-slash glob semantics, and `immutable_paths` hardening guidance.
- `docs-ai/03-MODULE-QUICK-MAP.md` — Added `internal/config` and `internal/hook` entries to the internal governance modules table.
- `docs-ai/deliveries/DEL-069/report.md` — Delivery report for `DEL-069`.
- `docs-ai/deliveries/INDEX.md` — Registered `DEL-069` (`in review`).

# Security

- **Security surface touched:** `PreToolUse` authorization engine (`internal/hook/hook.go`), canonical path/symlink resolution and RBAC matcher (`internal/config/config.go`, `internal/config/rbac.go`), and project/scaffold governance configs (`.pipeline-ai.json`, `internal/scaffold/templates/pipeline-ai.{api,cli,desktop}.json`).
- **PRE `SECURITY_REQUIREMENTS` cross-audit (all verified PASS by `security-review`):**
  - **`SEC-01` (Path traversal & root confinement):** `relToRoot` normalizes separators, rejects empty/whitespace/NUL/Windows-drive paths, anchors relative targets to `c.root`, and denies any path escaping `c.root` fail-closed.
  - **`SEC-02` (Symlink escape & dangling symlink hardening):** `resolveSymlinkAncestors` iteratively resolves both existing and dangling symlinks via `os.Lstat`/`os.Readlink`, canonicalizes parent directories via `filepath.EvalSymlinks(filepath.Dir(current))`, and fails closed when hop count exceeds `maxSymlinkHops = 40`.
  - **`SEC-03` (Zero-Trust precedence & deny-wins):** Enforced strictly in `hook.Run` and `CheckAgentWrite`: `immutable_paths` > `agent_permissions.deny` > `agent_permissions.allow` > `protected_paths`/`editor_agents` > active delivery (`agent == ""` only). Active delivery cannot bypass RBAC or elevate named non-editor agents.
  - **`SEC-04` (Agent identity canonicalization & conflict rejection):** `normalizeAgentName` performs Unicode case-folding (`ToLower(ToUpper(TrimSpace))`), rejects NUL bytes and case-insensitive duplicate keys at load time, and `hookInput.resolveAgent` fails closed on mismatched `subagentId` vs `agent_type`.
  - **`SEC-05` (Glob syntax validation & ReDoS immunity):** `validateGlobPattern` rejects traversal (`..`), absolute/drive paths, NUL bytes, degenerate dot-only patterns, and invalid `path.Match` syntax; `matchGlob` executes in `O(P*N)` time via dynamic programming with zero exponential backtracking.
  - **`SEC-06` (No privilege escalation for non-editor agents):** Agents listed in `agent_permissions` but absent from `editor_agents` remain blocked from writing to `protected_paths`, even when an active delivery exists.
- **Audit findings remediated and verified across 2 security review rounds (0 remaining blockers):**
  - `FINDING-01` (HIGH): Dangling symlinks and circular symlink loops failed to resolve target or fail closed — fixed via iterative `os.Lstat`/`os.Readlink` expansion and `maxSymlinkHops = 40`.
  - `FINDING-01b` (HIGH, Round 2): Relative `..` dangling symlink inside an existing symlinked directory collapsed lexically before parent symlink expansion — fixed via `filepath.EvalSymlinks(filepath.Dir(current))` and covered by adversarial regression tests in both `internal/config` and `cmd/pipeline-hook`.
  - `FINDING-02` (HIGH): Relative `target_path` depended on process OS CWD and empty `absPath` could resolve to `.` — fixed via `resolveTargetPath` anchoring to `startDir`/`cfg.Root()` and explicit empty-path rejection in `relToRoot`.
  - `FINDING-03` (HIGH): `state.IsActive` bypassed `editor_agents` for named non-editor agents — fixed by restricting active-delivery bypass strictly to `agent == ""`.
  - `FINDING-04` (MEDIUM): Backslash target paths bypassed glob checks on Unix — fixed by normalizing `\` to `/` in `resolveTargetPath` and `relToRoot`.
  - `FINDING-05` (MEDIUM): Conflicting `subagentId` and `agent_type` allowed identity spoofing — fixed fail-closed in `resolveAgent`.
  - `FINDING-06` (LOW/HARDENING): Degenerate dot-only patterns (`.`, `./`, `.//`), NUL bytes, nondeterministic map error ordering, and asymmetric Unicode case folding — fixed in `validateAgentPermissions`, `validateGlobPattern`, and `normalizeAgentName`.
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
(all 21 tested packages PASS, exit 0)

$ go test -fuzz=FuzzCheckAgentWrite -fuzztime=30s ./internal/config
fuzz: elapsed: 30s, execs: 685997, new interesting: 79 (total: 584)
PASS (30.716s)

$ go run ./cmd/pipeline-ai doctor
[✓] Configuration (.pipeline-ai.json) : type=api, 5 protected paths, 3 editor agents, 3 agent RBAC rules, 1 enabled modules (release-ops)
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| Schema validation, duplicate/empty/NUL agent keys, traversal/absolute/dot/invalid glob rejection | `TestLoadAgentPermissionsValidation` in `internal/config/rbac_test.go` |
| Allow/deny precedence, `**`, trailing `/`, segment wildcards, backward compatibility, `SEC-01`, `SEC-04` | `TestCheckAgentWrite` in `internal/config/rbac_test.go` |
| Existing symlinks, dangling symlinks, circular loops, and relative `..` dangling symlinks in symlinked dirs (`SEC-02`, `FINDING-01`, `FINDING-01b`) | `TestCheckAgentWriteSymlinks`, `TestCheckAgentWriteDanglingSymlinksAndLoops`, `TestCheckAgentWriteRelativeParentDanglingInSymlinkDir` in `internal/config/rbac_test.go` |
| Empty/NUL/backslash targets and `O(P*N)` pathological glob immunity (`SEC-05`, `FINDING-02`, `FINDING-04`, `FINDING-06`) | `TestCheckAgentWriteEmptyAndNullPaths`, `TestCheckAgentWriteBackslashPaths`, `TestCheckAgentWritePathologicalGlobComplexity` in `internal/config/rbac_test.go` |
| Continuous fuzzing of RBAC validation and runtime invariants | `FuzzCheckAgentWrite` in `internal/config/rbac_fuzz_test.go` |
| End-to-end Antigravity & legacy `PreToolUse` enforcement, Zero-Trust precedence, shifted CWD, active delivery isolation, conflicting identity fields, malformed configs | `TestAgentRBACHookEnforcement`, `TestAgentRBACHookTraversalAndSymlinks`, `TestAgentRBACHookMalformedConfigFailsClosed`, `TestAgentRBACHookDanglingSymlinksAndLoops`, `TestAgentRBACHookRelativePathsUnderShiftedCWD`, `TestAgentRBACHookActiveDeliveryNamedNonEditorBlocked`, `TestAgentRBACHookBackslashPaths`, `TestAgentRBACHookConflictingAgentFields`, `TestAgentRBACHookRelativeParentDanglingInSymlinkDir` in `cmd/pipeline-hook/rbac_test.go` |
| Doctor RBAC rule count reporting and malformed RBAC config failure | `TestCheckConfigAgentRBAC` in `internal/doctor/rbac_test.go` |
| Embedded API, CLI, and Desktop scaffold template RBAC defaults | `TestScaffoldTemplatesDefaultAgentPermissions` in `internal/scaffold/rbac_test.go` |

# Code Review

**Blockers:** None (all Round 1 blockers `FINDING-01`..`FINDING-03` and Round 2 residual blocker `FINDING-01b` were remediated, covered by adversarial regression tests, and verified PASS in final re-audit).

**Accepted suggestions:**
- Normalized backslash paths on Unix (`FINDING-04`), rejected conflicting `subagentId`/`agent_type` identity fields fail-closed (`FINDING-05`), and rejected degenerate dot-only patterns and NUL bytes with deterministic sorted validation order and Unicode case-folding via `normalizeAgentName` (`FINDING-06`).
- Documented trailing-slash directory glob semantics (`docs-ai/` vs bare `docs-ai`) and recommended adding `.pipeline-ai.json` to `immutable_paths` when using deny-only RBAC rules in `README.md`.

**Declined suggestions:** None.

# Release Ops

- **Suggested SemVer bump:** `minor` (backward-compatible new governance feature).
- **Operational impact:** Zero new environment variables, zero new external dependencies (`go.mod` unchanged), `CGO_ENABLED=0` cross-compilation preserved. Existing `.pipeline-ai.json` files omitting `agent_permissions` retain legacy behavior; newly scaffolded projects receive default RBAC rules out of the box.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test -race ./...` passing across all 21 tested packages and `FuzzCheckAgentWrite` (30s / 685,997 execs) passing
- [x] Scope covered by unit, integration, adversarial security, and fuzz tests
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
