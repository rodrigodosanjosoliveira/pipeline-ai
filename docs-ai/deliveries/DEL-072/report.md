---
delivery_id: DEL-072
task_code: TASK-072
title: PreToolUse Hook Hardening & Bypass Closure (Immutable Defaults, Asymmetric Case-Sensitivity, Target-Path Config Discovery, POSIX Symlink Resolution & Expanded Edit Tool Surface)
type: fix
status: in review
require_security: true
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-21
---

# Context

Security hardening audit of the `PreToolUse` governance hook (`pipeline-ai hook`) and configuration matcher (`internal/config`) identified six classes of deterministic bypass risks across cross-platform filesystems, symlink layouts, multi-repository workspaces, and expanded IDE tool palettes:

1. **Governance self-modification risk:** Default root, template, and example configurations lacked complete `immutable_paths` protection across `.pipeline-ai.json`, `.agents/hooks.json`, and `.pipeline-state/active-delivery.json`, and `IsImmutable` only checked symlink-resolved paths rather than both lexical and resolved paths (leaving symlink replacement and destructive directory deletion exposed).
2. **Case-sensitivity mismatch:** Path protection guards and RBAC `deny` rules were case-sensitive, enabling bypasses on macOS/Windows case-insensitive filesystems (e.g., `INTERNAL/foo.go` or `foo_TEST.go`), while naive case-folding on RBAC `allow` rules would permit a test-only agent on Linux to write production-compiled files like `foo_TEST.go`.
3. **Working-directory vs. target-path blind spot and symlink traversal:** Discovering `.pipeline-ai.json` solely from `cwd` allowed edits targeting governed repositories from an external `cwd` or cross-repo symlinks to evade enforcement, while premature lexical `filepath.Clean`/`Abs`/`Join` collapsed `<symlink>/..` before resolving the symlink target and relative `startDir` (`cwd: "."`) was discarded and re-anchored to `cfg.Root()`.
4. **Symlink-loop fail-open:** Unbounded or error-swallowed symlink resolution allowed symlink loops to evade enforcement in sessions with an active delivery or ungoverned targets.
5. **Narrow edit tool surface and legacy fail-open:** The `PreToolUse` hook only matched a subset of edit tools, extracted only a single path key (missing `move_file` destinations and secondary Antigravity/legacy keys), failed open when legacy `ToolInput == nil`, and allowed destructive directory operations (`delete_file`, `move_file`) against ancestor directories of protected/immutable/audit files.
6. **Missing operational hardening signal:** `pipeline-ai doctor` did not warn when `agent_permissions` was configured without `.pipeline-ai.json` listed in `immutable_paths`.

# Scope

- **Governance self-immutability (`SEC-01`):** Add default `immutable_paths` (`.pipeline-ai.json`, `.agents/hooks.json`, `.pipeline-state/active-delivery.json`) across root `.pipeline-ai.json`, all scaffold templates (`api`, `cli`, `desktop`), and examples (`api`, `desktop`), aligning example `agent_permissions`. Enforce dual lexical + symlink-resolved matching in `Config.IsImmutable` and destructive ancestor guards (`IsImmutableAncestor`, `IsProtectedAncestor`, `IsAuditLogAncestor`).
- **Asymmetric case-sensitivity (`SEC-02`):** Unify Unicode case-folding (`foldCase` via `strings.ToLower(strings.ToUpper(...))`) across `IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath`, and RBAC `deny` (with fail-closed runtime error handling), while keeping RBAC `allow` strictly case-sensitive. Validate folded deny glob segments (`validateFoldedGlobPattern` + `validateSegmentSyntax`) to reject inverted character-class ranges such as `[A-_]` → `[a-_]`, and add nil-receiver guards on `IsProtected` and `IsSecuritySurface`.
- **Target-path config discovery & POSIX symlink resolution (`SEC-03`):** Implement POSIX left-to-right `resolveSymlinkAncestors` (avoiding premature lexical `Clean`/`Abs`/`Join` via `joinRawAbs`), expose `ResolvePath` and `ValidatePathResolution`, normalize `startDir` once via `filepath.Abs(start)`, and discover all applicable `.pipeline-ai.json` configs from `cwd`, target paths, and symlink targets without leaking rules across repositories.
- **Symlink-loop fail-closed (`SEC-04`):** Enforce a strict `maxSymlinkHops = 40` limit during component-by-component symlink expansion and run `ValidatePathResolution` fail-closed across all sessions (including main sessions with an active delivery and ungoverned targets).
- **Expanded edit tool surface, multi-key extraction, legacy fail-closed & hook parity (`SEC-05`):** Expand `editTools` to all 14 case-insensitive edit tools (`write_to_file`, `replace_file_content`, `multi_replace_file_content`, `write_file`, `edit_file`, `create_file`, `patch_file`, `apply_patch`, `delete_file`, `move_file`, `edit`, `write`, `multiedit`, `notebookedit`), remove legacy `ToolInput == nil` fail-open, implement multi-key `filePaths()` extraction across 28 Antigravity `ToolCall.Args` keys and 9 legacy `ToolInput` fields, enforce destructive directory/ancestor guards for `delete_file`/`move_file` (plus normalized trailing-slash directory matching in `matchesAny`), and synchronize `.agents/hooks.json`, `plugin/hooks.json`, and `internal/scaffold/templates/agents/hooks.json` byte-for-byte.
- **Doctor hardening advisory (`SEC-06`):** Add `CheckGovernanceHardening` in `internal/doctor/doctor.go` wired into `doctor.Collect`, emitting `StatusWarn` when `agent_permissions` is configured without `.pipeline-ai.json` in `immutable_paths` and `StatusPass` when protected.
- **Adversarial & fuzz test coverage:** Add comprehensive unit, integration, regression, parity, and fuzz (`FuzzCaseFoldedRBAC`) tests covering all six security requirements and review findings.

**Out of scope:**
- External dependencies or changes to `go.mod` / `go.sum` (100% pure Go 1.24 stdlib preserved).
- Changes to MCP tool contracts, CLI subcommand topology, DORA telemetry schema, or delivery report validation rules.
- Modifying `PostToolUse` `gofmt` matchers (harmless/idempotent for `delete_file`/`move_file`, and `.agents/hooks.json` is protected by `SEC-01` `immutable_paths`).

# Implementation

1. **`internal/config/config.go`:** Implemented POSIX left-to-right `resolveSymlinkAncestors` with `maxSymlinkHops = 40` and `joinRawAbs` so `<symlink>/..` expands symlinks before resolving `..` components without premature lexical `filepath.Clean`/`Abs`/`Join`. Added `ResolvePath` and `ValidatePathResolution`, dual lexical + symlink-resolved `IsImmutable`, destructive ancestor checks (`IsImmutableAncestor`, `IsProtectedAncestor`), unified Unicode `foldCase` (`ToLower(ToUpper(...))`), trailing-slash directory normalization in `matchesAny`, and nil-receiver guards on `IsProtected` and `IsSecuritySurface`.
2. **`internal/config/audit_config.go`:** Unified `foldCase` in `matchesAuditRel` and added `IsAuditLogAncestor` to block destructive `delete_file`/`move_file` operations targeting ancestor directories of the audit log.
3. **`internal/config/rbac.go`:** Enforced asymmetric case-sensitivity (`matchGlobFold` case-insensitive with fail-closed runtime error handling for `Deny`; strict case-sensitive `matchGlob` for `Allow`) and added `validateFoldedGlobPattern` + `validateSegmentSyntax` to reject character-class ranges that invert upon case folding (such as `[A-_]` → `[a-_]`).
4. **`internal/hook/hook.go`:** Expanded `editTools` to all 14 case-insensitive edit tools, removed legacy `ToolInput == nil` fail-open, replaced single-key extraction with multi-key `filePaths()` covering 28 Antigravity `ToolCall.Args` keys and 9 legacy `ToolInput` fields, normalized `startDir` once via `filepath.Abs(start)`, added `loadApplicableConfigs` for target-path and symlink-target `.pipeline-ai.json` discovery, enforced fail-closed `ValidatePathResolution` across all sessions, and wired destructive directory/ancestor guards for `delete_file` and `move_file`.
5. **`internal/doctor/doctor.go`:** Added `CheckGovernanceHardening` and wired it into `doctor.Collect` so repositories configuring `agent_permissions` receive `StatusPass` when `.pipeline-ai.json` is listed in `immutable_paths` and `StatusWarn` otherwise.
6. **Configs & Hooks Parity:** Updated `.pipeline-ai.json`, `internal/scaffold/templates/pipeline-ai.{api,cli,desktop}.json`, and `examples/{api,desktop}/.pipeline-ai.json` with default `immutable_paths` (`.pipeline-ai.json`, `.agents/hooks.json`, `.pipeline-state/active-delivery.json`) and aligned example `agent_permissions`. Updated `.agents/hooks.json`, `plugin/hooks.json`, and `internal/scaffold/templates/agents/hooks.json` with all 14 edit tools in byte-for-byte parity.
7. **Documentation:** Updated `README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, and `docs/interactive/index.html` (Module 01 `PreToolUse` step per D-46), created `docs-ai/deliveries/DEL-072/report.md`, and registered `DEL-072` in `docs-ai/deliveries/INDEX.md`.

**Modified files:**
- `internal/config/config.go` — POSIX left-to-right `resolveSymlinkAncestors` (`maxSymlinkHops = 40`), `joinRawAbs`, `ResolvePath`, `ValidatePathResolution`, dual lexical+resolved `IsImmutable`, `IsImmutableAncestor`, `IsProtectedAncestor`, Unicode `foldCase`, trailing-slash directory match in `matchesAny`, nil-receiver guards on `IsProtected`/`IsSecuritySurface`.
- `internal/config/audit_config.go` — Unified `foldCase` in `matchesAuditRel` and added `IsAuditLogAncestor` for destructive directory operations.
- `internal/config/rbac.go` — Asymmetric case-sensitivity (`matchGlobFold` fail-closed for `Deny`, strict case-sensitive `matchGlob` for `Allow`), `validateFoldedGlobPattern` + `validateSegmentSyntax` rejecting inverted folded character-class ranges.
- `internal/hook/hook.go` — Expanded 14 case-insensitive `editTools`, removed legacy `ToolInput == nil` fail-open, multi-key `filePaths()` (28 Antigravity keys + 9 legacy fields), single `filepath.Abs(start)` normalization, `loadApplicableConfigs` target-path & symlink-target config discovery, fail-closed `ValidatePathResolution`, and destructive ancestor guards for `delete_file`/`move_file`.
- `internal/doctor/doctor.go` — Added `CheckGovernanceHardening` wired into `doctor.Collect`.
- `.pipeline-ai.json`, `internal/scaffold/templates/pipeline-ai.{api,cli,desktop}.json`, `examples/{api,desktop}/.pipeline-ai.json` — Default `immutable_paths` (`.pipeline-ai.json`, `.agents/hooks.json`, `.pipeline-state/active-delivery.json`) and aligned example `agent_permissions`.
- `.agents/hooks.json`, `plugin/hooks.json`, `internal/scaffold/templates/agents/hooks.json` — Expanded `PreToolUse` matcher to all 14 edit tools with byte-for-byte parity.
- `internal/config/hardening_test.go` — Unit, adversarial, and fuzz (`FuzzCaseFoldedRBAC`) tests for `SEC-01`..`SEC-04`, POSIX `<symlink>/..`, directory matching, inverted range validation, and nil-receiver safety.
- `cmd/pipeline-hook/hardening_test.go` — End-to-end hook integration tests for `SEC-01`..`SEC-05` and Round 1 blocker regressions (`BLOCKER-1`..`BLOCKER-4`).
- `cmd/pipeline-hook/main_test.go` — Updated `TestRootLevelFieldRegression` to assert fail-closed `exitBlock` when legacy `ToolInput == nil`.
- `internal/doctor/hardening_test.go` — Unit and real-repo tests for `CheckGovernanceHardening` and `doctor.Collect`.
- `internal/scaffold/rbac_test.go` & `internal/scaffold/sync_test.go` — Default `immutable_paths`, RBAC template/example alignment, and `hooks.json` parity verification.
- `README.md` — Documented default `immutable_paths`, asymmetric case-sensitivity, target-path config discovery, 14-tool surface, and `doctor` Governance Hardening check.
- `docs-ai/03-MODULE-QUICK-MAP.md` — Updated `internal/config`, `internal/doctor`, and `internal/hook` module responsibilities and key symbols.
- `docs/interactive/index.html` — Updated Module 01 (`01-governance`) checklist and `PreToolUse` step reflecting `DEL-072` hardening (D-46).
- `docs-ai/deliveries/DEL-072/report.md` — Delivery report for `DEL-072`.
- `docs-ai/deliveries/INDEX.md` — Registered `DEL-072` (`in review`).

# Security

- **Security surface touched:** `PreToolUse` authorization gate (`internal/hook/hook.go`, `.agents/hooks.json`, `plugin/hooks.json`, `internal/scaffold/templates/agents/hooks.json`), path/symlink resolution and RBAC/audit configuration matchers (`internal/config/config.go`, `internal/config/audit_config.go`, `internal/config/rbac.go`), governance defaults (`.pipeline-ai.json`, scaffold templates, examples), and operational hardening check (`internal/doctor/doctor.go`).
- **PRE `SECURITY_REQUIREMENTS` cross-audit (all verified PASS in Round 2 by `security-review` and `code-reviewer`):**
  - **`SEC-01` (Governance self-immutability):** Default `immutable_paths` (`.pipeline-ai.json`, `.agents/hooks.json`, `.pipeline-state/active-delivery.json`) enforced across root, templates, and examples; dual lexical + symlink-resolved `IsImmutable` blocks symlink replacement and destructive directory ancestor edits (`IsImmutableAncestor`, `IsProtectedAncestor`, `IsAuditLogAncestor`).
  - **`SEC-02` (Asymmetric case-sensitivity):** Unicode `foldCase` applied across `IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath`, and RBAC `deny` (fail-closed on runtime error), while RBAC `allow` remains strictly case-sensitive so test agents cannot create production-compiled `foo_TEST.go` on Linux; folded inverted character-class ranges (e.g., `[A-_]`) rejected at load time.
  - **`SEC-03` (Target-path config discovery & cross-repo isolation):** Single `filepath.Abs(start)` normalization, POSIX left-to-right `<symlink>/..` expansion before `..`, target and symlink-target `.pipeline-ai.json` discovery, and isolated multi-config/multi-path evaluation with zero cross-repo policy leakage.
  - **`SEC-04` (Symlink-loop fail-closed):** Strict component-by-component `maxSymlinkHops = 40` and fail-closed `ValidatePathResolution` across all sessions, including main sessions with an active delivery and ungoverned targets.
  - **`SEC-05` (Expanded tool surface, legacy fail-closed & parity):** All 14 case-insensitive `editTools`, multi-key `filePaths()` extraction across 28 Antigravity keys and 9 legacy fields, legacy `ToolInput == nil` fail-closed, and byte-for-byte `hooks.json` parity across `.agents/`, `plugin/`, and embedded scaffold templates.
  - **`SEC-06` (Doctor hardening advisory):** `CheckGovernanceHardening` integrated into `doctor.Collect`, alerting whenever `agent_permissions` is active without `.pipeline-ai.json` in `immutable_paths`.
- **Review findings remediated and verified in Round 2 (0 remaining blockers):**
  - `BLOCKER-1` (CRITICAL): Premature lexical `filepath.Clean`/`Abs`/`Join` collapsing `<symlink>/..` prior to symlink resolution — remediated via `joinRawAbs` and POSIX left-to-right `resolveSymlinkAncestors`.
  - `BLOCKER-2` (HIGH): Relative `startDir` (`cwd: "."`) discarded and re-anchored to `cfg.Root()` — remediated via single `filepath.Abs(start)` normalization in `hook.Run`.
  - `BLOCKER-3` (HIGH): `matchesAny` trailing-slash directory mismatch and destructive `delete_file`/`move_file` against ancestor directories (`.agents`, `.pipeline-state`, `.`, `internal`) — remediated via normalized directory matching and `IsAuditLogAncestor`/`IsImmutableAncestor`/`IsProtectedAncestor`.
  - `BLOCKER-4` (HIGH): Single-key `filePath()` ignoring `move_file` destination and secondary path keys — remediated via multi-key `filePaths()` covering all 28 Antigravity keys and 9 legacy `ToolInput` fields.
  - `SUGGESTION-1/2` (MEDIUM/LOW): Unified Unicode `foldCase`, inverted `[A-_]` range validation, fail-closed deny runtime error handling, and nil-receiver guards on `IsProtected`/`IsSecuritySurface`.
- **Supply chain:** `go.mod` and `go.sum` remain untouched (100% Go 1.24 stdlib, zero external dependencies). `govulncheck ./...` is enforced in CI (not installed in local PATH).

# Tests

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ go build ./...
(exit 0)

$ go vet ./...
(exit 0)

$ go test -race -count=1 ./...
(all 22 tested packages PASS, exit 0)

$ go test -fuzz=FuzzCaseFoldedRBAC -fuzztime=30s ./internal/config
fuzz: elapsed: 30s, execs: 680129
PASS

$ go test -fuzz=FuzzCheckAgentWrite -fuzztime=15s ./internal/config
fuzz: elapsed: 15s, execs: 638931
PASS

$ go run ./cmd/pipeline-ai doctor
[✓] Governance Hardening : .pipeline-ai.json is protected by immutable_paths (3 immutable paths configured)
Result: Environment validated successfully!
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| Dual lexical & symlink-resolved `IsImmutable` and default immutable governance configs (`SEC-01`) | `TestIsImmutableLexicalAndSymlinkHardening` in `internal/config/hardening_test.go`, `TestHardeningSEC01ImmutableDefaultsAndSymlinkReplacement` in `cmd/pipeline-hook/hardening_test.go`, `TestRepoAndExampleConfigsImmutableDefaultsAndRBAC` in `internal/scaffold/rbac_test.go` |
| Asymmetric case-sensitivity, Unicode `foldCase`, inverted `[A-_]` range validation, and nil-receiver safety (`SEC-02`) | `TestCaseInsensitivePathGuards`, `TestAsymmetricCaseSensitiveRBAC`, `TestDenyPatternCaseFoldValidationAndNilReceiver`, `FuzzCaseFoldedRBAC` in `internal/config/hardening_test.go`, `TestHardeningSEC02AsymmetricCaseSensitivityHook` in `cmd/pipeline-hook/hardening_test.go` |
| Target-path & symlink-target config discovery, POSIX `<symlink>/..`, and relative `startDir` anchoring (`SEC-03`, `BLOCKER-1`, `BLOCKER-2`) | `TestSymlinkDotDotResolutionHardening` in `internal/config/hardening_test.go`, `TestHardeningSEC03TargetPathConfigDiscovery`, `TestHardeningBlocker1SymlinkDotDotBypass`, `TestHardeningBlocker2RelativeStartDirReanchoring` in `cmd/pipeline-hook/hardening_test.go` |
| Symlink-loop `maxSymlinkHops = 40` fail-closed across all sessions (`SEC-04`) | `TestValidatePathResolution` in `internal/config/hardening_test.go`, `TestHardeningSEC04SymlinkLoopFailClosedAllSessions` in `cmd/pipeline-hook/hardening_test.go` |
| Expanded 14 edit tools, multi-key `filePaths()`, destructive directory/ancestor guards, legacy `ToolInput == nil` fail-closed, and `hooks.json` parity (`SEC-05`, `BLOCKER-3`, `BLOCKER-4`) | `TestMatchesAnyDirectoryAndTrailingSlashHardening` in `internal/config/hardening_test.go`, `TestHardeningSEC05ExpandedToolSurfaceAndFailClosedLegacy`, `TestHardeningBlocker3DestructiveDirectoryAndAncestorOps`, `TestHardeningBlocker4MoveDestinationAndMultiKeyShadowing` in `cmd/pipeline-hook/hardening_test.go`, `TestRootLevelFieldRegression` in `cmd/pipeline-hook/main_test.go`, `TestTemplatesAgentsSkillsParity` in `internal/scaffold/sync_test.go` |
| `pipeline-ai doctor` Governance Hardening advisory (`SEC-06`) | `TestCheckGovernanceHardening`, `TestCollectIncludesGovernanceHardening`, `TestCheckGovernanceHardeningRealRepoRoot` in `internal/doctor/hardening_test.go` |

# Code Review

**Blockers:** None (all 4 Round 1 blockers — `BLOCKER-1` CRITICAL POSIX `<symlink>/..` resolution, `BLOCKER-2` HIGH relative `startDir` re-anchoring, `BLOCKER-3` HIGH trailing-slash directory matching and destructive ancestor directory ops, and `BLOCKER-4` HIGH multi-key `filePaths()` extraction for `move_file` destinations and secondary keys — were remediated, covered by regression tests, and verified PASS with 0 blockers in Round 2 `code-reviewer` and `security-review` audits).

**Accepted suggestions:**
- Unified Unicode `foldCase` (`strings.ToLower(strings.ToUpper(...))`) across path guards, audit matching, and RBAC `deny`.
- Added `validateFoldedGlobPattern` + `validateSegmentSyntax` rejecting inverted character-class ranges (e.g., `[A-_]` → `[a-_]`), fail-closed runtime error handling on RBAC `deny`, and nil-receiver guards on `IsProtected`/`IsSecuritySurface`.

**Declined suggestions:**
- Removing `delete_file|move_file` from the `PostToolUse` `gofmt` matcher: deferred because `gofmt` is harmless/idempotent on those events and `.agents/hooks.json` is now live-protected by `SEC-01` `immutable_paths`.

# Release Ops

- **Suggested SemVer bump:** `patch` (backward-compatible security hardening and bypass closure).
- **Operational impact:** Zero new environment variables, zero new external dependencies (`go.mod`/`go.sum` unchanged), `CGO_ENABLED=0` cross-compilation preserved. Existing projects adopting `pipeline-ai sync` or `pipeline-ai doctor` gain immediate 14-tool `PreToolUse` hook parity and Governance Hardening visibility with zero breaking schema migrations.

# Final Checklist

- [x] `gofmt -l .` produces no output
- [x] `go build ./...` clean
- [x] `go vet ./...` clean
- [x] `go test -race -count=1 ./...` passing across all 22 tested packages, plus `FuzzCaseFoldedRBAC` (30s / 680,129 execs) and `FuzzCheckAgentWrite` (15s / 638,931 execs) passing
- [x] Scope covered by unit, integration, adversarial security, regression, parity, and fuzz tests
- [x] Nothing from out-of-scope was implemented
- [x] Documentation for touched modules updated (`README.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs/interactive/index.html`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
