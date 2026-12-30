# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.18.0] - 2026-12-29

### Added
- **CLI-to-MCP Parity Tools & Fail-Closed Security Hardening (`DEL-075`):**
  - Expanded the native JSON-RPC 2.0 MCP server (`internal/mcp`) from 13 to 17 tools with full CLI ↔ MCP parity: `pipeline_triage_classify` (wrapping `triage.Classify`), `pipeline_pr_comments` (wrapping `pr.Collect` with an unexported `prRunner` testability seam preserving `NewServer(rootDir string) *Server`), `pipeline_queue` (`add`/`next`/`done`/`fail`/`list` wrapping `internal/queue`), and `pipeline_metrics_audit` (wrapping `audit.SummarizeFileInRoot` with zero side-effect files and `IsError: !sum.ChainValid`).
  - Enforced strict root-containment and fail-closed hardening across all parity tools (`SEC-01`–`SEC-05`): `resolveContainedDir` (NUL-byte, UNC `//`, and non-absolute Windows drive rejection plus 40-hop symlink resolution via `config.ResolvePath` and `isPathWithinRoot`), root-bounded `loadContainedConfig` (`os.Lstat` pre-I/O refusal of symlinked or non-regular `.pipeline-ai.json`), `checkQueuePathSafety` (`os.Lstat` symlink/non-directory/non-regular refusal for `.pipeline-state` and `queue.json`), 20-second subprocess timeout with `GH_TOKEN`/`GITHUB_TOKEN`/`GH_ENTERPRISE_TOKEN` redaction, bounded typed argument parsing (`strings.Count` pre-split cap before `strings.Split`, control-character rejection on queue IDs), and continuous fuzzing via `FuzzMCPParityTools`.

### Documentation
- **8th Technical Article & Multi-Channel Publication Package (`DEL-076`, `DEL-079`):** Published the canonical English Dev.to edition (`article-rbac-hook-hardening-audit-log-go-devto.md`) and full companion package covering Zero-Trust RBAC, `PreToolUse` hook hardening, SHA-256 audit logs, and MCP parity: PT-BR Markdown edition, LinkedIn Feed post, ProseMirror-safe LinkedIn Articles / Substack HTML, canonical English AWS Builder Center / Skills Builder walkthrough, and 16:9 architectural infographic.
- **Architectural Decision Log Catch-Up (`DEL-077`):** Added Sections 22–26 (`D-48` through `D-61`) to `docs-ai/DECISIONS.md` capturing architectural decisions from `v0.13.0` through `v0.17.0` and `DEL-075`.
- **GitHub Project v2 Roadmap Integration (`DEL-078`):** Documented the hybrid planning model linking the public GitHub Project v2 Roadmap & Delivery board in `README.md` and added issue/delivery linkage to `.github/PULL_REQUEST_TEMPLATE.md`.
- **Release `v0.18.0` Consolidation (`DEL-080`):** Unified version bump across CLI (`cmd/pipeline-ai`), MCP server (`internal/mcp`), and official plugin bundle (`plugin/plugin.json` to `0.18.0`), updated `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`, and the Interactive Guide (`docs/interactive/index.html`) validation example, and reconciled `docs-ai/deliveries/INDEX.md` for `DEL-079`.

## [0.17.0] - 2026-12-23

### Added
- **Cross-Process Audit Resilience, Rotated Backup Verification & Dashboard HookAudit Panel (`DEL-073`):**
  - Implemented pure Go stdlib (`CGO_ENABLED=0`) cross-process OS file locking on `<logPath>.lock` (`0600`) via `syscall.Flock` (`LOCK_EX`/`LOCK_SH`) on Unix and Win32 `LockFileEx`/`UnlockFileEx` on Windows, eliminating the tracked in-process-only mutex Debt Ledger shortcut (`pipeline-ai debt` now reports `0` shortcuts).
  - Hardened file opens with `O_NOFOLLOW|O_NONBLOCK` and post-open `IsRegular()` checks to refuse symlinks, FIFOs, and TOCTOU swaps, and acquired shared read locks in `SummarizeFile`/`SummarizeFileInRoot` without creating `.lock` files as a side effect when absent.
  - Added root-contained parent and intermediate directory symlink refusal (`HasAuditFilesInRoot`, `SummarizeFileInRoot`, `verifyPathUnderRoot`, `rejectSymlinkParentDir`) and case-insensitive, bounded rotated backup verification (`.1..N`, `maxScannedBackups = 100`) flagging missing-active-with-backups or corrupted backups as chain failures, surfacing `Files Verified (active + rotated)` in `pipeline-ai metrics audit` and `pipeline-ai metrics summary`.
  - Added an interactive `PreToolUse Hook Audit Log` panel in Tab 1 (`#tab-dora`) of `pipeline-ai dashboard` with `VALID`/`TAMPERED` chain badge, `Files Verified` count, denial breakdowns (clamped percentages), false-positive candidates table, XSS-safe Go `html/template` rendering, and continuous fuzz testing via `FuzzRenderHTML`.

### Fixed
- **PreToolUse Hook Hardening & Bypass Closure (`DEL-072`):**
  - Protected `.pipeline-ai.json`, `.agents/hooks.json`, and `.pipeline-state/active-delivery.json` by default in `immutable_paths` across root, scaffold templates (`api`, `cli`, `desktop`), and examples, enforcing dual lexical + symlink-resolved matching in `IsImmutable` and destructive ancestor guards (`IsImmutableAncestor`, `IsProtectedAncestor`, `IsAuditLogAncestor`).
  - Unified asymmetric Unicode case-sensitivity (`foldCase`) across path guards (`IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath`) and RBAC `deny` (fail-closed on runtime error) while keeping RBAC `allow` strictly case-sensitive and rejecting inverted folded character-class ranges (e.g., `[A-_]`).
  - Implemented POSIX left-to-right `<symlink>/..` resolution (`resolveSymlinkAncestors` with a strict `maxSymlinkHops = 40` fail-closed loop limit across all sessions) and target-path / symlink-target `.pipeline-ai.json` discovery without cross-repository policy leakage.
  - Expanded `PreToolUse` edit tool coverage to all 14 case-insensitive edit tools with multi-key `filePaths()` extraction (including `move_file` source and destination), fail-closed handling when legacy `ToolInput == nil`, byte-for-byte `hooks.json` parity across `.agents/`, `plugin/`, and scaffold templates, and `CheckGovernanceHardening` in `pipeline-ai doctor`.

### Documentation
- **Release `v0.17.0` Consolidation (`DEL-074`):** Unified version bump to `v0.17.0` across CLI (`cmd/pipeline-ai`), MCP server (`internal/mcp`), and official plugin bundle (`plugin/plugin.json`), updated `SECURITY.md`, `README.md`, `.github/ISSUE_TEMPLATE/bug_report.md`, and the Interactive Guide (`docs/interactive/index.html`) validation example, and reconciled `docs-ai/deliveries/INDEX.md` for `DEL-071`–`DEL-073`.

## [0.16.0] - 2026-12-17

### Added
- **Deterministic Per-Agent File-Pattern RBAC (`DEL-069`, Issue #96):** Added optional `agent_permissions` (`allow`/`deny`) in `.pipeline-ai.json`, pure stdlib `O(P*N)` DP glob engine (`internal/config/rbac.go`), Zero-Trust `PreToolUse` precedence (`immutable_paths` > RBAC `deny` > RBAC `allow` > `protected_paths`/`editor_agents` > active delivery restricted to `agent == ""`), dangling-symlink/loop and relative-path CWD hardening, `doctor` RBAC rule reporting, and default RBAC rules in scaffold templates.
- **Append-Only SHA-256 Hash-Chained Hook Audit Log (`DEL-070`, Issue #97):** Added pure stdlib package `internal/audit` and optional `hook_audit` configuration (deny-only by default, `log_allow` opt-in, `.pipeline-state/hook-audit.jsonl`), intrinsic case-insensitive and lexical self-tampering protection in `PreToolUse`, intermediate-ancestor symlink refusal, bounded size rotation (`max_bytes`/`max_backups`), strict byte-exact canonical JSONL verification (`ReadEntries`/`VerifyChain`), `DORAMetrics.HookAudit`, and `pipeline-ai metrics audit [-dir] [-json]` (exits `1` on tamper).

### Changed
- **Full English Migration (`DEL-067`):** Migrated the entire repository—CLI help/usage/schema, Go runtime and error messages, MCP tool/resource descriptions, HTML dashboard, interactive GitHub Pages guide (`docs/interactive/index.html`), all 17 skills and 3 rules (`.agents/`, `plugin/`, and embedded scaffold templates with automated byte-for-byte parity testing), root/GitHub governance files, and core `docs-ai/` documentation—to canonical English.
- **Canonical English Contracts with Legacy PT-BR Compatibility (`DEL-067`):**
  - `internal/handoff`: Switched canonical handoff keys (`FROM`, `TO`, `SCOPE`, `FILES`, `SECURITY_REQUIREMENTS`, `CONFIRMED`, `ASSUMPTIONS`, `RISKS`, `SIGNALS`, `NEXT`, `REASON`), status (`ok` / `blocked`), and **JSON output struct tags** (`from`, `to`, `scope`, `files`, `security_requirements`, `confirmed`, `assumptions`, `risks`, `signals`, `next`, `reason`) to English. Legacy Portuguese input keys and `STATUS: bloqueado` remain accepted by the parser. *(Breaking JSON schema change for `pipeline-ai handoff validate -json` consumers.)*
  - `internal/report` & `internal/validate`: Switched canonical report sections (`# Context`, `# Scope`, `# Implementation`, `# Tests`, `# Code Review`, `# Final Checklist`), finding levels (`ERROR` / `WARNING`), and CLI verdicts (`PASSED` / `FAILED`) to English while keeping backward-compatible Portuguese section aliases so historical reports (`DEL-001`..`DEL-066`) continue to pass validation.
  - `docs-ai/` core filenames renamed to English (`DECISIONS.md`, `01-GLOBAL-INVARIANTS.md`, `03-MODULE-QUICK-MAP.md`, `PROJECT-CREATION-GUIDE.md`, `pipeline-flow.mmd`, and `docs-ai/articles/` with legacy PT-BR articles archived under `docs-ai/articles/pt-br/`). `pipeline://invariants` checks `01-GLOBAL-INVARIANTS.md` first with fallback to `01-INVARIANTES-GLOBAIS.md`.
- **Scaffold Template Parity Fix (`DEL-067`):** Synced all 17 skills (including `pr-resolver`) across `.agents/skills/`, `plugin/skills/`, and `internal/scaffold/templates/agents/skills/`, eliminating prior drift and enforcing parity via `TestTemplatesAgentsSkillsParity`.

### Fixed
- **Doctor `core.hooksPath`, `KRONK_API_KEY` Redaction & Node 24 CI (`DEL-066`):** Validated active `core.hooksPath` in `pipeline-ai doctor`, hardened `KRONK_API_KEY` redaction (`SEC-03`), updated GitHub Actions to Node 24, and cleaned up delivery reports.

### Documentation
- **English Diagram, Docs Freshness Sync & Interactive Guide (`DEL-068`, `DEL-071`):** Regenerated English `docs-ai/pipeline-ai.png`, synchronized repository documentation, updated `docs/interactive/index.html` with `DEL-069` and `DEL-070` per rule D-46, updated `SECURITY.md` and `README.md`, and bumped version to `v0.16.0`.

## [0.15.0] - 2026-12-16

### Added
- **Native Kronk Provider (`DEL-061`):** Third native provider `ProviderKronk = "kronk"` in `internal/sensor/semantic` (100% Go stdlib `net/http`) integrating the local `/v1/decide` endpoint (`KRONK_ENDPOINT`, `KRONK_MODEL`, `KRONK_API_KEY`) in `noul`, `choice`, and `score` modes, exposed via CLI (`pipeline-ai eval -provider kronk`), schema, and MCP tool `pipeline_eval_semantic`.
- **Multi-Preset Batch Evaluation (`DEL-062`):** `EvalBatchNoul` in `internal/sensor/semantic` (single consolidated HTTP request on `ProviderKronk` with ordered sequential fallback on `gemini`/`jev`) and `-presets` flag (e.g., `-presets yagni,minimalism`) in `pipeline-ai eval` and `pipeline-ai schema eval`.
- **Cross-Platform Distribution & `CLAUDE.md` Compatibility (`DEL-063`):** GoReleaser v2 configuration (`.goreleaser.yaml`, `CGO_ENABLED=0`, `linux`/`darwin`/`windows` × `amd64`/`arm64`, `checksums.txt`) and native `CLAUDE.md` support at repository root and in `pipeline-ai init` via `CLAUDE.md.tmpl`.
- **Hardened Automated Release Workflow (`DEL-064`):** New `.github/workflows/release.yml` triggered by stable SemVer tags (`v[0-9]+.[0-9]+.[0-9]+`), with mandatory pre-release `verify` gates (`gofmt`, `go mod verify`, `go vet`, `go test -race`), GoReleaser publishing, `SEC-CI-01..04` hardening, and adversarial/fuzz test suite in `cmd/pipeline-ai/release_workflow_test.go`.

### Documentation
- **Interactive Guide Updated (`DEL-065`):** Synchronized `docs/interactive/index.html` with `DEL-061` through `DEL-064` per rule D-46, alongside updates to `README.md`, `SECURITY.md`, and version bump to `v0.15.0`.

## [0.14.1] - 2026-12-11

### Fixed
- **PR Comments stderr Isolation (`DEL-060`):** `defaultCmdRunner` in `internal/pr/pr.go` now separates `stdout` and `stderr` with `bytes.Buffer` via `cmd.Run()`, preventing `gh` CLI stderr hints from corrupting JSON returned by `pipeline-ai pr comments -json`.

## [0.14.0] - 2026-12-10

### Added
- **Deterministic Hybrid Triage Classifier (`DEL-053`):** New `internal/triage` package (zero tokens) and `pipeline-ai triage classify` subcommand (`-text`, `-paths`, `-labels`, `-dir`, `-json`) with type classification, security-surface detection, module/skill recommendations, and **Clarity Gate**.
- **PR Review Resolver (`DEL-054`):** New `internal/pr` package, `pipeline-ai pr comments -json` subcommand (via `gh` with deterministic `blocker`/`suggestion`/`question`/`nitpick` classification and Bounded Output), and new `pr-resolver` skill.
- **Git Worktree Isolation (`DEL-055`):** `-worktree` flag on `pipeline-ai delivery open` and `-remove-worktree` on `delivery close`, persisting `worktree_path` and `branch` in `ActiveDelivery`.
- **Lightweight JSON Queue (`DEL-056`):** New `internal/queue` package (`.pipeline-state/queue.json`, zero SQLite) and `pipeline-ai queue <add|next|done|fail|list>` with fixed priority (`resolve_pr > finalize > implement`) and automatic circuit breaker (`blocked` upon reaching `max_attempts`).
- **Gemini 4 Neon & Carbon in Thinking Tier Matrix (`DEL-057`):** Added `routing_profile` (`hydrogen` / `neon` / `carbon`) in `internal/config`, `ModelRoutingForProfile`, `pr-resolver` mapping, and exposure via `pipeline://routing`.

### Documentation
- **Interactive Guide Updated (`DEL-058`):** Synchronized `docs/interactive/index.html` with all deliveries `DEL-050` through `DEL-057` (rule D-46).

## [0.13.0] - 2026-12-01

### Added
- **Gemini 4 Hydrogen Cycle & Provider/Model Telemetry (`DEL-043`, `DEL-050`):** `RecordSemanticEvalWithProvider`, `ByProvider`/`ByModel` aggregation, advisory semantic gate (`-semantic-gate`), MCP resource `pipeline://routing`, and deterministic Provider/Model breakdown cards in the Generative UI Dashboard.
- **Supply Chain Security (`DEL-045`, `DEL-051`):** Native `govulncheck` sensor (`-vuln` / `include_vuln`, graceful `StatusSkip`, `BoundOutput`) and automatic trigger in `runner` whenever `go.mod` or `go.sum` change in the working tree or diff against `main`.
- **Read-Only `-dry-run` Mode (`DEL-048`, D-47):** Non-destructive JSON preview in `init`, `sync`, and `plugin install` (`PlanInit`, `PlanSync`, `PlanInstallToDir`).
- **Community Standards:** Added `CODE_OF_CONDUCT.md`, `SECURITY.md`, and `ACCESSIBILITY.md`.

### Documentation
- **Interactive Guide & Living Documentation (`DEL-046`, `DEL-047`, `DEL-044`, `DEL-049`):** Self-contained step-by-step guide in `docs/interactive/index.html` published via GitHub Pages (`deploy-pages.yml`), rule D-46 in `docs-update`, and technical articles/infographics (Gemini 4 Hydrogen and Interactive Guide).

## [0.12.0] - 2026-11-26

### Added
- **Bounded Output, Smart Test Filtering & Partial Results (`DEL-037`, D-39):** Default 8 KB ceiling per sensor (`-max-output-bytes`, `-verbose-output`), suppression of `--- PASS`/`--- SKIP` blocks on passing tests, full preservation of `--- FAIL`, and explicit metadata (`truncated`, `total_bytes`, `omitted_bytes`, `failed_tests`) in CLI and MCP (`pipeline_run_sensors`, `pipeline_run_pipeline`).
- **Agent Mode, TTY Detection & Full JSON Coverage (`DEL-038`, D-40):** Global `-agent` / `-no-agent` flags and `PIPELINE_AGENT_MODE` / `AI_AGENT` env vars, TTY detection via `isTTY` (`os.ModeCharDevice`), non-interactive hardening on `init` (`-non-interactive`, `-json`), and structured JSON output across 100% of subcommands (`version`, `delivery status`, `module list`, `plugin verify`, `plugin install`, `sync`, `init`).
- **Gemini 4 Hydrogen Routing & Native Semantic Provider (`DEL-039`, D-41):** `model_routing` matrix in `.pipeline-ai.json` (`DefaultModelRouting` and `ResolveSkillModel`) exposed in `pipeline://catalog`, and native `"gemini"` provider in `internal/sensor/semantic`, `pipeline-ai eval`, and `pipeline_eval_semantic` using `generateContent`, `responseSchema`, `thinkingConfig.thinkingLevel`, and `x-goog-api-key` header in 100% Go stdlib.
- **Discovery & Schema Introspection (`DEL-040`, D-42):** `pipeline-ai schema [command]` subcommand and global `-schema` / `--schema` flag with declarative catalog (`cmd/pipeline-ai/schema.go`) of global flags, environment variables, and all commands without side effects.
- **Helpful Errors & Guided Recovery (`DEL-041`, D-43):** Automatic Levenshtein command suggestions (`suggestCommand`) and structured error guidance (`cause`, `hint`, `fix_command`) in CLI (`writeCLIError`) and MCP server (`sendToolError`).

### Documentation
- **5th Technical Article Polish (`DEL-036`):** Formatting and readability improvements for the 5th technical article package.

## [0.11.0] - 2026-11-09

### Added
- **Anti-Overengineering Decision Ladder (`DEL-034`):** 5-step decision ladder (`1. YAGNI → 2. Reuse in repo → 3. Stdlib → 4. Existing dependency → 5. Minimal new code`) embedded in `architecture-guardrails`, `dev-implementation`, and `code-reviewer` skills (across `.agents/skills/`, embedded scaffold templates, and `plugin/skills/`).
- **Deterministic Debt Ledger (`internal/debt` — `DEL-034`):** Pure Go 1.24 package (`ParseComment` and `ScanDir`) tracking deliberate engineering shortcuts annotated with `// shortcut: <limit> | upgrade: <trigger>`, hardened with `FuzzParseComment`.
- **CLI `pipeline-ai debt` & MCP `pipeline_list_debt` (`DEL-034`):** Deterministic inventory listing of deliberate shortcuts in human-readable or JSON (`-json`) format, ignoring `*_test.go` and hidden/`vendor`/`node_modules` directories.
- **YAGNI Semantic Preset (`pipeline-ai eval -preset yagni` — `DEL-034`):** `semantic.ResolvePreset` (`yagni`, `minimalism`, `ponytail`) integrated into CLI (`-preset`) and MCP tool `pipeline_eval_semantic` (`preset`).
- **Debt Ledger & Jev Panel in Generative UI Dashboard (`DEL-032`, `DEL-034`):** Jev semantic telemetry panel (`SemanticSummary`) in Tab 1 and "Deliberate Shortcuts (Debt Ledger)" section in `pipeline-ai dashboard` HTML and Markdown output.
- **Automatic `EventGate`, `delivery close` & Inferred MTTR in DORA Metrics (`DEL-033`):** Automatic DORA synthesis from `pipeline-ai run` events, automatic recording on `pipeline-ai delivery close` (`RecordDeliveryClose`), and automatic `TimeToRestore` (MTTR) calculation on `EventGate(fail → pass)` transitions.
- **5th Official Technical Article (`DEL-035`):** Full article package for anti-overengineering & YAGNI governance.

## [0.10.0] - 2026-11-05

### Added
- Calibrated semantic primitives `EvalChoice` (`/v1/choice` with anti-hallucination guard `SEC-01`) and `EvalScore` (`/v1/score` with dual guard `SEC-02`) in `internal/sensor/semantic` (`DEL-029`).
- Semantic telemetry (`SemanticEvalEvent` and `SemanticSummary`) coupled to DORA metrics and 4th official technical article (`DEL-029`, `DEL-030`).

### Fixed
- Recursive ancestor symlink resolution on macOS (`resolveSymlinkAncestors`) in `internal/config` (`DEL-028`).
