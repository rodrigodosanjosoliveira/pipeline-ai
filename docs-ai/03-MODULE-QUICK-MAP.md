# Application Module Quick Map

> This document serves as a guide for `pm-triage` and technical agents to identify impacted modules from file paths without needing to read the entire codebase.

---

## Execution Flow with Bidirectional Security

```text
pm-triage
  → architecture-guardrails [with SECURITY_REQUIREMENTS when SECURITY: yes]
  → [data-model]
  → test-writer
  → dev-implementation
  → code-reviewer
  → [migration-reviewer] [query-performance]
  → security-review        [diff audit against PRE requirements]
  → supply-chain-review    (when go.mod/go.sum change)
  → qa-validation
  → [release-ops]
  → docs-update
  → git-delivery
```

### Roles in Bidirectional Security:
- **`architecture-guardrails [with SECURITY_REQUIREMENTS when SECURITY: yes]`**: When a request touches the security surface, guardrails performs threat modeling and defines the `SECURITY_REQUIREMENTS` list to guide adversarial tests in `test-writer`.
- **`security-review [diff audit against PRE requirements]`**: Cross-audits the diff against the `SECURITY_REQUIREMENTS` defined in PRE and verifies there are no called vulnerabilities via `govulncheck ./...`.

---

## 1. Desktop Format (Wails v3 + Go + React)

The desktop project architecture bundles the Go backend and React UI into a single executable binary.

```text
├── main.go               # Go entrypoint and Wails v3 runtime initialization
├── Taskfile.yml          # Deterministic build, dev, and gate tasks
├── .pipeline-ai.json     # Governance configuration (protected paths and modules)
├── .agents/              # Antigravity skills, rules, and hooks
├── build/                # Security surface: Windows manifests, icons, and packaging
├── frontend/             # User interface (UI)
│   └── src/              # React components, hooks, state (Zustand), Tailwind
├── internal/             # Protected backend code
│   ├── app/              # Application orchestration and bindings exposed to Wails/JS
│   ├── domain/           # Pure business rules, entities, and interfaces (no I/O)
│   ├── storage/          # Security surface: persistence and database drivers
│   └── config/           # Environment variable parsing and validation
└── docs-ai/              # Delivery reports and architecture documentation
```

### Path Routing Guide (Desktop):
- Changes in `internal/domain/`: business logic → `architecture-guardrails` → `test-writer` → `dev-implementation`.
- Changes in `internal/app/`: new methods exposed to the frontend → requires syncing Wails bindings.
- Changes in `internal/storage/` or `internal/auth/`: security surface → activates `SECURITY: yes`.
- Changes in `frontend/src/`: UI only → frontend build validation (`npm run build`).
- Changes in `build/`: packaging or Windows system privileges → activates `release-ops` and `security-review`.

---

## 2. API Format (Go API + Separate React UI)

API-format projects structure an independent backend server with entrypoints under `cmd/`.

```text
├── cmd/
│   └── api/
│       └── main.go       # HTTP server / daemon entrypoint
├── Taskfile.yml          # Task and gate automation
├── .pipeline-ai.json     # Governance configuration
├── .agents/              # Antigravity skills, rules, and hooks
├── migrations/           # Database migration DDL scripts (security surface)
├── frontend/             # SPA / consumer web application
│   └── src/              # React, TypeScript, Tailwind
├── internal/             # Protected backend code
│   ├── http/             # Routes, HTTP handlers/controllers, serialization, and middleware
│   ├── domain/           # Entities, use cases, and business rules
│   ├── storage/          # Persistence and data repositories
│   └── config/           # Environment configuration and flags
└── docs-ai/              # Delivery reports and architecture documentation
```

### Path Routing Guide (API):
- Changes in `internal/http/middleware/` or `internal/auth/`: mandatorily activates `SECURITY: yes`.
- Changes in `migrations/`: mandatorily activates `MIGRATION: yes` and the `migration-reviewer` skill.
- Changes in `internal/storage/`: evaluate whether indexes or queries require `PERFORMANCE: yes`.
- Changes in `cmd/`: server lifecycle, OS signals, and graceful shutdown.

---

## 3. CLI / Terminal Format (Go Command-Line Applications)

CLI-format projects structure pure terminal tools with no frontend dependencies.

```text
├── cmd/
│   └── <app-name>/
│       └── main.go       # CLI entrypoint, flag/command parsing, and streams
├── Taskfile.yml          # CLI task and gate automation
├── .pipeline-ai.json     # Governance configuration (project_type: "cli")
├── .agents/              # Antigravity skills, rules, and hooks
├── internal/             # Protected CLI code
│   ├── app/              # CLI command execution and handlers
│   ├── domain/           # Entities and pure business rules
│   ├── storage/          # Local persistence or connectors (when applicable)
│   └── config/           # Environment configuration and flags
└── docs-ai/              # Delivery reports and architecture documentation
```

### Path Routing Guide (CLI):
- Changes in `cmd/<app>/`: entrypoints, flags, help text, and stdout/stderr streams.
- Changes in `internal/app/`: orchestration and execution of CLI workflows.
- Changes in `internal/storage/` or `internal/auth/`: activates `SECURITY: yes`.

---

## 4. Internal Governance Modules (`pipeline-ai`)

| Package / Command | Responsibility | Key Symbols / Tools |
|---|---|---|
| `cmd/pipeline-ai` | Unified Dual-Audience CLI (20 subcommands, Agent Mode, `--schema`, Helpful Errors, `metrics audit`/`metrics summary` `Files Verified` across active + rotated logs) | `run`, `init`, `sync`, `doctor`, `validate`, `handoff`, `sensor`, `delivery`, `module`, `metrics`, `dashboard`, `mcp`, `plugin`, `eval`, `debt`, `triage`, `pr`, `queue`, `schema`, `version` |
| `cmd/pipeline-hook` | Standalone `PreToolUse` hook binary (`go tool` compatible) | `hook.Run` |
| `cmd/pipeline-validate` | Standalone delivery report validator binary (`go tool` compatible) | `validate.Run`, `validate.RunJSON` |
| `cmd/pipeline-init` | Legacy standalone project scaffolding binary | `scaffold.Scaffold` |
| `internal/audit` | Append-only, tamper-evident SHA-256 hash-chained JSONL audit log for `PreToolUse` hook decisions with pure-stdlib cross-process OS locking (`lock_unix.go` `flock`, `lock_windows.go` `LockFileEx`/`UnlockFileEx`, `lock_other.go`), `O_NOFOLLOW\|O_NONBLOCK` & regular-file/FIFO refusal, parent/intermediate symlink containment, bounded rotation & rotated backup verification (`.1..N`, `maxScannedBackups = 100`), canonical verification, and denial aggregation | `Append`, `ReadEntries`, `VerifyChain`, `HasAuditFiles`, `HasAuditFilesInRoot`, `SummarizeFile`, `SummarizeFileInRoot`, `ComputeHash`, `Entry`, `Options`, `Summary`, `Candidate`, `GenesisHash` |
| `internal/config` | `.pipeline-ai.json` loader, validator, POSIX left-to-right symlink resolution (`maxSymlinkHops = 40`), asymmetric case-sensitive RBAC glob engine (`agent_permissions`), dual lexical/resolved `immutable_paths` & ancestor guards, `hook_audit` config & self-protection path matcher, `model_routing`, and `routing_profile` (`hydrogen`/`neon`/`carbon`) | `Load`, `Config`, `AgentPermission`, `CheckAgentWrite`, `ResolvePath`, `ValidatePathResolution`, `HookAuditConfig`, `IsAuditLogPath`, `IsAuditLogAncestor`, `IsImmutable`, `IsImmutableAncestor`, `IsProtected`, `IsProtectedAncestor`, `ModelRoutingForProfile`, `ResolveSkillModel`, `EnableModule`, `DisableModule` |
| `internal/dashboard` | Generative UI HTML & Markdown dashboard (`html/template` XSS-safe, fuzz-tested with `FuzzRenderHTML`) with DORA, semantic telemetry, `PreToolUse Hook Audit Log` panel (Tab 1), skills, and Debt Ledger | `CollectDashboardData`, `RenderHTML`, `RenderMarkdown`, `GenerateDashboardHTML`, `sortedBreakdown` |
| `internal/debt` | Deterministic inventory of deliberate shortcuts (`// shortcut: <limit> \| upgrade: <trigger>`) | `ParseComment`, `ScanDir`, `ShortcutItem`, `Summary` |
| `internal/doctor` | Environment diagnostics (Go 1.24+, `gofmt`, `git`, `gh`, `core.hooksPath`, `.pipeline-ai.json`, `.agents/`, and Governance Hardening advisory for `immutable_paths`) | `Collect`, `CheckGovernanceHardening`, `Run`, `RunJSON` |
| `internal/handoff` | Inter-skill Handoff Contract parser & validator (canonical English + PT legacy aliases) | `Parse`, `Validate`, `ValidateContent`, `Handoff`, `Signals` |
| `internal/hook` | Fail-closed `PreToolUse` deterministic guard across 14 case-insensitive edit tools with multi-key path extraction, target-path & symlink-target config discovery, symlink-loop fail-closed enforcement, destructive directory/ancestor guards (`delete_file`/`move_file`), Zero-Trust precedence (audit log > `immutable_paths` > RBAC `deny`/`allow` > `protected_paths`/`editor_agents` > active delivery TTL), and append-only decision auditing | `Run`, `ExitAllow`, `ExitBlock` |
| `internal/mcp` | Native JSON-RPC 2.0 stdio MCP server (17 tools, 5 `pipeline://` resources) with CLI-to-MCP parity tools (`pipeline_triage_classify`, `pipeline_pr_comments`, `pipeline_queue`, `pipeline_metrics_audit`), root-containment (`resolveContainedDir`), symlink/non-regular config & queue guards, bounded input validation, and token redaction | `NewServer`, `ServeStdio`, `ScaffoldDelivery` |
| `internal/metrics` | Passive atomic telemetry store (`.pipeline-state/metrics.json`) and DORA + semantic + root-contained `PreToolUse` hook audit aggregation (`loadHookAuditSummary` via `HasAuditFilesInRoot`/`SummarizeFileInRoot`) | `GetDORA`, `DORAMetrics`, `RecordEvent`, `RecordDeliveryClose`, `RecordSemanticEvalWithProvider` |
| `internal/plugin` | Antigravity plugin bundle validator and idempotent installer (`-dry-run` support) | `ValidateManifest`, `VerifyBundle`, `PlanInstallToDir`, `InstallToDir` |
| `internal/pr` | GitHub PR comments & failing checks collector with deterministic severity classification | `CollectComments`, `ClassifyComment`, `CommentsResult` |
| `internal/queue` | Lightweight JSON task queue (`.pipeline-state/queue.json`) with priority ordering, circuit breaker, pure-stdlib cross-process OS file locking (`lock_unix.go` `flock`, `lock_windows.go` `LockFileEx`/`UnlockFileEx`, `lock_other.go`), `O_NOFOLLOW\|O_NONBLOCK` & regular-file/symlink/FIFO TOCTOU guards, 10 MiB bounded strict JSON decoding (`FuzzDecodeQueueJSON`), zero side-effect reads/no-ops, and `tmp.Sync()` atomic rename persistence | `Add`, `Next`, `MarkDone`, `MarkFailed`, `List`, `Task`, `Stats`, `QueueFile` |
| `internal/report` | Delivery `report.md` front matter, required sections, rollback, checklist, and test-evidence validator | `Parse`, `Validate`, `ValidateWithConfig`, `Finding` |
| `internal/runner` | Deterministic batch Pipeline Runner (`doctor` → `sensor` → `validate` → optional `-semantic-gate`) | `Run`, `Options`, `Result` |
| `internal/scaffold` | Embedded project scaffolding (`desktop`/`api`/`cli`), `.agents/` sync, and `-dry-run` planning | `Scaffold`, `PlanInit`, `Sync`, `PlanSync` |
| `internal/sensor` | Toolchain quality sensors (`gofmt`, `go vet`, `go test`, `govulncheck`) with *Bounded Output* & *Smart Test Filtering* | `Run`, `BoundOutput`, `BoundTestOutput` |
| `internal/sensor/semantic` | Calibrated semantic sensing (`jev`, `gemini`, `kronk`) in `noul`/`choice`/`score` & batch `-presets` modes | `EvalNoul`, `EvalBatchNoul`, `EvalChoice`, `EvalScore`, `ResolvePreset` |
| `internal/state` | Active delivery TTL state (`.pipeline-state/active-delivery.json`) and `git worktree` isolation | `Open`, `OpenWithWorktree`, `Close`, `Get`, `CreateWorktree`, `RemoveWorktree` |
| `internal/triage` | Zero-token deterministic hybrid triage classifier, security surface detector, and Clarity Gate | `Classify`, `Input`, `Result`, `ClarityResult` |
| `internal/validate` | Delivery validation orchestrator cross-checking `report.md`, `INDEX.md`, and `git diff` security surface | `Run`, `RunJSON`, `ValidationResult` |

---

## 5. Global Pattern Directories (All Formats)

| Directory / File | Purpose | Access Level |
|---|---|---|
| `.agents/` | Antigravity automation config, hooks, and skills | Protected |
| `.github/workflows/` | CI/CD automation and remote gates | Security Surface |
| `go.mod` / `go.sum` | Go dependency graph and tools | Security Surface |
| `docs-ai/deliveries/` | Delivery reports (`report.md`) and index (`INDEX.md`) | Open for writing reports |
| `docs-ai/` | Architecture decisions and invariants | Open for reading |
