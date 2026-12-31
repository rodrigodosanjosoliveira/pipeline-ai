# pipeline-ai

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go)](go.mod)
[![CI](https://github.com/rodrigodosanjosoliveira/pipeline-ai/actions/workflows/ci.yml/badge.svg)](https://github.com/rodrigodosanjosoliveira/pipeline-ai/actions/workflows/ci.yml)

Reusable toolkit and engineering pattern for AI-agent-assisted software development, natively integrating Go on the backend and the **Antigravity** ecosystem.

> **Step-by-Step Interactive Guide:** Explore the 5 pillars of `pipeline-ai` (Deterministic Governance, Bounded Output, Dual-Audience CLI, Gemini 4 Hydrogen Tiers, and Supply Chain + DORA) with animated diagrams and step-by-step walkthroughs on [GitHub Pages](https://rodrigodosanjosoliveira.github.io/pipeline-ai/) or locally at [`docs/interactive/index.html`](docs/interactive/index.html).

The core tool is the unified **`pipeline-ai`** CLI, statically compiled in pure Go with zero external dependencies:

| Command | Purpose |
|---|---|
| `pipeline-ai init` | Scaffolding utility that initializes complete new projects in 1 command using embedded templates, with `-non-interactive`, `-dry-run`, and `-json` support (D-40, D-47). |
| `pipeline-ai run` | Deterministic Pipeline Runner that executes `doctor` → `sensor` → `validate` in batch with active delivery auto-detection, *Bounded Output* (`-max-output-bytes`, `-verbose-output`), and telemetry (D-27, D-39). |
| `pipeline-ai plugin` | Official Antigravity plugin validator and installer (`verify`, `install`, `-dry-run`, `-json`) (DEL-023, D-40, D-47). |
| `pipeline-ai dashboard` | Generates an interactive, responsive HTML dashboard (Generative UI) with DORA metrics, semantic breakdown, `PreToolUse Hook Audit Log` panel, pipeline state, and deliveries (DEL-022, DEL-073). |
| `pipeline-ai metrics` | Telemetry and observability engine with deterministic calculation of the four DORA metrics and PreToolUse audit log verification across active and rotated files (`summary`, `list`, `audit`, `-json`) (DEL-020, DEL-070, DEL-073). |
| `pipeline-ai handoff` | Automated parser and validator for inter-skill handoff contracts (`validate`) hardened with fuzz testing (C12). |
| `pipeline-ai hook` | Fail-closed `PreToolUse` hook covering 14 edit tools with default immutable governance files, asymmetric case-sensitivity, target-path config discovery, POSIX symlink resolution, per-agent RBAC (`agent_permissions`), and SHA-256 hash-chained decision auditing (`hook_audit`) (D-11, DEL-069, DEL-070, DEL-072). |
| `pipeline-ai validate` | Validates the delivery report before committing and opening a PR, enforcing strict Git safeguards (D-14). Supports `-json`. |
| `pipeline-ai sync` | Synchronizes and updates skills (`.agents/skills`), rules, and hooks in existing projects without touching business code (`-dry-run`, `-json`) (D-40, D-47). |
| `pipeline-ai delivery` | Manages the active delivery lifecycle (`open`, `close`, `status`, `-json`), with TTL support and temporal governance (D-21, D-40). |
| `pipeline-ai sensor` | Runs quality sensors (`fmt`, `vet`, `test`) with structured output, *Bounded Output*, *Smart Test Filtering*, partial-result metadata (`truncated`, `omitted_bytes`, `failed_tests`), and false-positive safeguards (`-json`, `-max-output-bytes`, `-verbose-output`) (D-24, D-39). |
| `pipeline-ai module` | Dynamically manages optional modules (`list`, `enable`, `disable`, `-json`) in `.pipeline-ai.json` (D-25, D-40). |
| `pipeline-ai doctor` | Diagnoses local environment integrity (Go 1.24+, git, gh, pre-push hook, `.pipeline-ai.json`, and Governance Hardening for `immutable_paths`). Supports `--json` for automation and CI. |
| `pipeline-ai debt` | Lists and audits the deterministic inventory of deliberate shortcuts (`// shortcut: <limit> \| upgrade: <trigger>`) in Go code (`-dir`, `-json`) (D-38). |
| `pipeline-ai eval` | Runs calibrated semantic evaluation (`Jev`, `Gemini`, and `Kronk` providers) in `noul`, `choice`, and `score` modes, via `-preset` or in batch via `-presets` (D-34, D-35, D-38, D-41). |
| `pipeline-ai triage` | Zero-token deterministic hybrid triage classifier (`classify`) with security surface detection, skill recommendations, and **Clarity Gate** (`-text`, `-paths`, `-labels`, `-json`) (DEL-053). |
| `pipeline-ai pr` | Collects unresolved PR review comments and failing checks via `gh` (`comments`) with deterministic `blocker`/`suggestion`/`question`/`nitpick` classification and *Bounded Output* (`-pr`, `-json`) (DEL-054). |
| `pipeline-ai queue` | Lightweight JSON task queue (`add`, `next`, `done`, `fail`, `list`) with fixed priority (`resolve_pr > finalize > implement`) and automatic circuit breaker (`blocked` at `max_attempts`) (DEL-056). |
| `pipeline-ai schema` | Declarative JSON introspection catalog (`pipeline-ai schema [command]` / `--schema`) listing all 20 commands, global flags, and environment variables with zero side effects (D-42). |
| `pipeline-ai version` | Displays the installed CLI version in plain text or structured JSON (`-json`) (D-40). |
| `pipeline-ai mcp` | Native MCP server (JSON-RPC 2.0 over stdio) exposing 17 governance tools and 5 `pipeline://` resources to Antigravity, Gemini, and Claude (DEL-075). |

> [!TIP]
> **Dual-Audience CLI & Agent Mode (D-40):** The CLI operates natively for both humans and AI agents. Passing `-agent` or setting `PIPELINE_AGENT_MODE=1` (or `AI_AGENT=1`) automatically enables strict non-interactive mode and structured JSON output across 100% of subcommands (`version`, `delivery`, `module`, `plugin`, `sync`, `init`, `run`, `sensor`, `doctor`, `validate`, `handoff`, `debt`, `eval`, `metrics`, `triage`, `pr`, `queue`, `schema`). Blocking `stdin` reads are prevented via terminal detection (`isTTY`).

*(The standalone binaries `pipeline-hook`, `pipeline-validate`, and `pipeline-init` remain available for backward compatibility with existing `tool` directives).*

---

## Execution Flow

```mermaid
flowchart LR
    subgraph S1["📐 1. Scope & Design (PRE)"]
        direction TB
        T["pm-triage<br/>(Scope, Signals & DEL-ID)"]
        AG["architecture-guardrails<br/>(Invariants & SECURITY_REQUIREMENTS)"]
        DM["[data-model]<br/>(PostgreSQL / Mongo / Dynamo)"]
        T --> AG
        AG -. "persistence" .-> DM
    end

    subgraph S2["🧪 2. TDD & Implementation"]
        direction TB
        TW["test-writer<br/>(TDD, Adversarial Tests & Fuzzing)"]
        HOOK{{"🛡️ PreToolUse Hook<br/>(Active Delivery TTL +<br/>editor_agents + immutable_paths)"}}
        DEV["dev-implementation<br/>(Code strictly scoped to tests +<br/>gofmt PostToolUse)"]
        TW --> HOOK --> DEV
    end

    subgraph S3["🔍 3. Review & Security (POST)"]
        direction TB
        CR["code-reviewer<br/>(Blockers vs Suggestions — Read-only)"]
        MQ["[migration-reviewer] &<br/>[query-performance]"]
        SR["security-review<br/>(Diff Audit vs PRE)"]
        SC["supply-chain-review<br/>(govulncheck on go.mod/go.sum)"]
        CR --> MQ --> SR --> SC
    end

    subgraph S4["🚀 4. Validation, Observability & Delivery"]
        direction TB
        QA["qa-validation<br/>(Full -race test suite)"]
        RO["[release-ops]<br/>(SemVer & Manifests)"]
        DU["docs-update<br/>(report.md & INDEX.md)"]
        RUN{{"⚡ pipeline-ai run<br/>(doctor → sensor → validate)<br/>+ Jev Semantic Eval (noul/choice/score)"}}
        DORA[("📊 Passive Telemetry<br/>DORA Metrics & Dashboard")]
        GD["git-delivery<br/>(Branch task/*, Commit & PR)"]
        QA --> RO --> DU --> RUN --> GD
        RUN -. "records events" .-> DORA
    end

    S1 -- "handoff validate" --> S2
    S2 -- "handoff validate" --> S3
    S3 -- "handoff validate" --> S4
```

---

## Status

- Built and tested with **100% pass rate on Go 1.24+** (pure stdlib, compatible with the `-race` detector).
- Natively integrated with the **Antigravity**, **Gemini**, and **Claude** ecosystems via `.agents/hooks.json`, rules (`AGENTS.md`, `GEMINI.md`, `CLAUDE.md`), and **17 modular skills**.
- Automated with **`Taskfile.yml`**, multi-platform distribution via **GoReleaser v2** (`.goreleaser.yaml`), and **GitHub Actions** workflows (`.github/workflows/ci.yml` and `.github/workflows/release.yml`).
- Public roadmap and pre-merge backlog tracked on the **[GitHub Project v2 Roadmap & Delivery board](https://github.com/users/rodrigodosanjosoliveira/projects/2)** under a hybrid model: pre-merge backlog, milestones, and roadmap live in GitHub Projects v2, while `docs-ai/deliveries/` and `.pipeline-state/` remain the local-first, offline-verifiable audit source of truth.
- Current stable version: **`v0.18.0`**.

---

## Creating a New Project (1 Command)

Create the project directory and run `pipeline-ai init` (or `pipeline-init`) via `go run`:

```bash
mkdir ~/workspace/my-new-app && cd ~/workspace/my-new-app

go run github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai@latest init
```

The utility walks you through setup interactively (or via `-name`, `-type`, `-db`, `-module`, `-dir`, `-non-interactive`, `-json`) and delivers a ready-to-use project:
- `git init` and `.githooks/pre-push` hook installed (blocking direct pushes to `main`).
- `go.mod` initialized with `tool` directives pointing to the stable version of `pipeline-ai`.
- `.agents/` configured with `hooks.json`, rules, and all 17 standard skills.
- `AGENTS.md`, `GEMINI.md`, and `CLAUDE.md` with placeholders interpolated.
- Full documentation and delivery reporting layout under `docs-ai/`.

For CI pipelines and autonomous AI agents, use non-interactive mode with structured JSON output (and `-dry-run` to preview `create`/`overwrite` actions without writing to disk, D-47):

```bash
pipeline-ai init -name my-new-app -type desktop -db postgres -non-interactive -json
pipeline-ai init -name my-new-app -type desktop -db postgres -non-interactive -dry-run -json
```

See the [Project Creation Guide](docs-ai/PROJECT-CREATION-GUIDE.md) for details.

---

## Installing in an Existing Project

Requires Go 1.24 or later (the `tool` directive in `go.mod` is required):

```bash
go get -tool github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai@v0.18.0
```

*(The legacy commands `cmd/pipeline-hook@v0.18.0` and `cmd/pipeline-validate@v0.18.0` also remain available).*

*(If the repository is private, configure `go env -w GOPRIVATE="github.com/rodrigodosanjosoliveira/*"` and authenticate Git via SSH)*.

---

## Native Skills Catalog (17 Skills)

The Antigravity workflow is orchestrated by specialized skills in `.agents/skills/`:

### Mandatory Core (10)
| Skill | Responsibility | Routing |
|---|---|---|
| `pm-triage` | Entry point for every request. Classifies scope, assigns `DEL-NNN`, and routes work. | `architecture-guardrails` |
| `architecture-guardrails` | Defines technical approach and implementation boundaries, blocks invariant violations, and emits `SECURITY_REQUIREMENTS` in PRE when `SECURITY: yes` (D-22). | `data-model` or `test-writer` |
| `test-writer` | Writes tests before implementation (TDD), adversarial security tests, and deterministic fuzz targets. | `dev-implementation` |
| `dev-implementation` | Implements code strictly within the approved scope until all 4 gates pass. | `code-reviewer` |
| `code-reviewer` | Reviews the diff against invariants and scope. Has no direct edit permissions (D-04). | `migration-reviewer` / `query-performance` / `security-review` / `qa-validation` |
| `security-review` | Audits the post-implementation diff against the `SECURITY_REQUIREMENTS` defined in PRE (D-22) and sensitive surfaces. | `supply-chain-review` or `qa-validation` |
| `supply-chain-review` | Audits changes in `go.mod` and `go.sum` using `govulncheck` and `go mod verify`. | `qa-validation` |
| `qa-validation` | Validates delivered behavior against the initial scope with the full test suite (`-race`). | `release-ops` or `docs-update` |
| `docs-update` | Updates affected documentation and assembles the report under `docs-ai/deliveries/`. | `git-delivery` |
| `git-delivery` | Creates the `task/*` branch, standardized commit, and opens the Pull Request (`gh pr create`). | Completion |

### Optional & Operational Modules (7)
| Skill | Activation | Responsibility |
|---|---|---|
| `release-ops` | `"release-ops"` | SemVer versioning, manifest checklists, and release notes. |
| `data-model` | `"data-model"` | Data modeling for PostgreSQL (SQL), MongoDB (BSON), or DynamoDB (PK/SK). |
| `migration-reviewer` | `"migration-reviewer"` | DDL script auditing under `migrations/` (idempotency, rollback, zero-downtime). |
| `query-performance` | `"query-performance"` | Execution plan analysis (`EXPLAIN`), index validation, and N+1 elimination. |
| `context-loader` | `"context-loader"` | On-demand selective loading of external documentation and API contracts. |
| `agent-auditor` | `"agent-auditor"` | Integrity audit against hallucinations, drift, and scope creep. |
| `pr-resolver` | On demand (PR review) | Collects unresolved PR comments and failing checks via `pipeline-ai pr comments -json`, classifies blockers/suggestions/nitpicks, and guides fixes and reviewer replies (DEL-054). |

---

## Configuration (`.pipeline-ai.json`)

Example configuration for a desktop project (`examples/desktop/.pipeline-ai.json`):

```json
{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": [
    "internal/",
    "frontend/src/",
    "main.go",
    "go.mod",
    "go.sum",
    "Taskfile.yml"
  ],
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json"
  ],
  "editor_agents": [
    "dev-implementation",
    "test-writer",
    "docs-update"
  ],
  "agent_permissions": {
    "dev-implementation": {
      "deny": [
        "**/*_test.go",
        "**/*.test.*",
        "**/*.spec.*",
        "**/__tests__/**"
      ]
    },
    "test-writer": {
      "allow": [
        "**/*_test.go",
        "**/testdata/**",
        "**/*.test.*",
        "**/*.spec.*",
        "**/__tests__/**"
      ]
    },
    "docs-update": {
      "allow": [
        "docs-ai/**",
        "docs/**",
        "**/*.md",
        "CHANGELOG.md"
      ]
    }
  },
  "enabled_modules": [
    "release-ops"
  ],
  "security_surface_paths": [
    "internal/auth/",
    "internal/crypto/",
    "internal/storage/",
    "go.mod",
    "go.sum",
    "build/",
    ".github/workflows/"
  ],
  "deliveries_dir": "docs-ai/deliveries",
  "index_file": "docs-ai/deliveries/INDEX.md",
  "base_ref": "origin/main"
}
```

### Per-Agent File-Pattern RBAC (`agent_permissions`)

`agent_permissions` is an optional map of agent names to `{ "allow": [...], "deny": [...] }` glob rules enforced deterministically by `pipeline-ai hook` (`PreToolUse`). Omitting `agent_permissions`—or leaving an agent unlisted—preserves 100% legacy behavior.

- **Zero-Trust Precedence:**
  1. `immutable_paths` (always blocked for every agent and session)
  2. `agent_permissions.<agent>.deny` (explicit deny always overrides allow)
  3. `agent_permissions.<agent>.allow` (when non-empty, enforces default-deny on unmatched paths)
  4. `protected_paths` / `editor_agents` (named non-editor agents cannot write to protected paths even when listed in `agent_permissions`)
  5. Active delivery TTL (allows writes to non-immutable `protected_paths` strictly for the main session, never bypassing RBAC or `editor_agents`)
- **Glob Semantics & Asymmetric Case-Sensitivity:** Patterns are relative to the project root, validated against traversal (`..`), absolute paths, NUL bytes, malformed syntax, and inverted character-class ranges after case folding (e.g., `[A-_]` → `[a-_]`), and matched in `O(P*N)` time (immune to ReDoS) with standard `path.Match` wildcards (`*`, `?`, `[...]`) plus recursive `**` (zero or more directory segments). A trailing slash (`docs-ai/`) is treated as a recursive directory glob (`docs-ai/**`) matching everything beneath `docs-ai`, whereas a bare path without a trailing slash (`docs-ai`) matches only that exact path segment. To prevent bypasses on both case-insensitive (macOS/Windows) and case-sensitive (Linux) filesystems, security denials (`immutable_paths`, `protected_paths`, `security_surface_paths`, `hook_audit`, and RBAC `deny` with fail-closed runtime error handling) use Unicode case-folding, whereas RBAC `allow` remains strictly case-sensitive so a test agent cannot create production-compiled files such as `foo_TEST.go` on Linux.
- **Hardening & Target-Path Enforcement (DEL-072):** By default, root, scaffold templates, and examples protect `.pipeline-ai.json`, `.agents/hooks.json`, and `.pipeline-state/active-delivery.json` in `immutable_paths` (evaluated both lexically and after POSIX left-to-right symlink resolution with a strict 40-hop limit that fails closed on loops across all sessions). The `PreToolUse` hook covers all 14 edit tools case-insensitively (`write_to_file`, `replace_file_content`, `multi_replace_file_content`, `write_file`, `edit_file`, `create_file`, `patch_file`, `apply_patch`, `delete_file`, `move_file`, `edit`, `write`, `multiedit`, `notebookedit`), extracts all path keys (including `move_file` source and destination), enforces destructive directory/ancestor guards on `delete_file`/`move_file`, discovers `.pipeline-ai.json` from both the working directory and each target/symlink-target path, and fails closed when legacy `ToolInput` is `nil`.
- **Diagnostics:** `pipeline-ai doctor` validates `agent_permissions` (reporting the configured rule count, e.g., `3 agent RBAC rules`) and runs the **Governance Hardening** check, emitting a warning whenever `agent_permissions` is configured without `.pipeline-ai.json` in `immutable_paths`.

### PreToolUse Hook Audit Log (`hook_audit`)

`hook_audit` is an optional configuration block in `.pipeline-ai.json` that controls the append-only, tamper-evident JSONL audit log recorded by `pipeline-ai hook` (`PreToolUse`):

```json
"hook_audit": {
  "enabled": true,
  "path": ".pipeline-state/hook-audit.jsonl",
  "log_allow": false,
  "max_bytes": 1048576,
  "max_backups": 3
}
```

- **Deny-Only by Default:** Enabled out of the box (`enabled: true`) at `.pipeline-state/hook-audit.jsonl` (gitignored under `.pipeline-state/`), logging every `deny` decision while omitting `allow` decisions unless `log_allow: true` is opted in.
- **Tamper-Evident SHA-256 Hash Chain:** Each JSONL record stores `ts`, `agent_type`, `tool`, `target_path`, `decision`, `reason`, `delivery_id`, `prev_hash`, and `hash` (linking back to the previous record's SHA-256 digest from a 64-zero genesis hash), written with `0600` permissions and zero file-content or secret leakage.
- **Bounded Rotation & Full Backup Verification (DEL-073):** When the active file reaches `max_bytes` (default `1 MiB`), it rotates up to `max_backups` generations (default `3`, e.g., `.1`, `.2`, `.3`), with each rotated file maintaining its own self-contained hash chain. Verification and aggregation (`pipeline-ai metrics audit`, `pipeline-ai metrics summary`, and the HTML dashboard) discover active and numeric rotated backups case-insensitively (bounded at `maxScannedBackups = 100`), detect missing-active-with-backups tampering, and report total `Files Verified` (active + rotated).
- **Cross-Process OS File Locking & TOCTOU Hardening (DEL-073):** Concurrent hook processes coordinate writes and rotations via pure Go stdlib OS locks (`flock` on Unix, Win32 `LockFileEx`/`UnlockFileEx` on Windows, `CGO_ENABLED=0`) on `<logPath>.lock` (`0600`), while `SummarizeFile` / `SummarizeFileInRoot` acquire shared read locks without creating side-effect lockfiles when absent. Opens enforce `O_NOFOLLOW|O_NONBLOCK`, post-open `IsRegular()` checks (refusing symlinks and FIFOs), and parent/intermediate directory symlink refusal (`HasAuditFilesInRoot` / `SummarizeFileInRoot`).
- **Intrinsic Self-Tampering Protection:** `pipeline-ai hook` unconditionally denies and logs any edit targeting the configured audit log, its `.lock` file, or its rotated backups, even for authorized `editor_agents` or during an active delivery. Path validation fails closed on traversal (`..`), absolute paths, control characters, and symlink escapes.

---

## Automation and Gates (`Taskfile.yml`)

The repository includes deterministic task shortcuts:

```bash
task check      # Run format check, go vet, and the full test suite
task test:race  # Run tests with the race detector enabled
task vuln       # Run vulnerability audit with govulncheck
task build      # Build all packages and binaries
```

---

## Delivery Validation (`pipeline-validate`)

Before opening a Pull Request, every delivery is validated by the Go binary:

```bash
go tool pipeline-validate docs-ai/deliveries/DEL-001/report.md
```

Or with structured JSON output for automation, bots, and CI pipelines:

```bash
go tool pipeline-validate -json docs-ai/deliveries/DEL-001/report.md
```

- **Exit code 0:** Passed.
- **Exit code 1:** Failed (blocks the commit/PR if `TODO` markers remain, checklist items are incomplete, or a security safeguard is violated).

---

## Delivery Management, Sensors, and Modules (v0.6.0 – v0.18.0)

The unified CLI expands autonomous, deterministic governance capabilities:

### Delivery Lifecycle & Worktree Isolation (`pipeline-ai delivery`)
Manages the active state, TTL governance, and optional isolated `git worktree` per delivery (D-21, D-40, DEL-055):
```bash
pipeline-ai delivery open DEL-068 -task TASK-068 -ttl 168h           # Open delivery with a 7-day TTL
pipeline-ai delivery open DEL-068 -task TASK-068 -ttl 4h -worktree   # Open delivery in an isolated git worktree
pipeline-ai delivery status -json                                    # Structured JSON output for automation
pipeline-ai delivery close -remove-worktree                          # Close active delivery, clean worktree, and record DORA metrics
```

### Deterministic Hybrid Triage (`pipeline-ai triage`)
Zero-token classifier that determines request type (`feat`, `fix`, `hotfix`, `refactor`, `docs`, `chore`), detects security surfaces, recommends modules/skills, and runs the **Clarity Gate** before invoking an LLM (DEL-053):
```bash
pipeline-ai triage classify -text "Fix JWT token validation on login" -paths "internal/auth/jwt.go" -json
```

### PR Review Comments Resolver (`pipeline-ai pr`)
Collects unresolved PR comments and failing checks via `gh`, classifies severity deterministically (`blocker`, `suggestion`, `question`, `nitpick`), and bounds body output for agents (`pr-resolver` skill, DEL-054):
```bash
pipeline-ai pr comments -json                 # Collect comments for the current branch's PR
pipeline-ai pr comments -pr 93 -json          # Target a specific PR number
```

### Lightweight JSON Task Queue (`pipeline-ai queue`)
File-backed task queue (`.pipeline-state/queue.json`, zero SQLite) with fixed priority ordering (`resolve_pr > finalize > implement`), automatic circuit breaker (`blocked` when `max_attempts` is reached, DEL-056), pure-Go stdlib cross-process OS file locking (`.pipeline-state/queue.json.lock`, `flock`/`LockFileEx`, `0600`), `O_NOFOLLOW|O_NONBLOCK` symlink/FIFO TOCTOU refusal, crash-durable `Sync()` + atomic rename persistence, 10 MiB bounded strict JSON parsing, and zero side-effect reads/no-ops (DEL-081, Issue #109):
```bash
pipeline-ai queue add -kind implement -title "Add metrics endpoint" -max-attempts 3
pipeline-ai queue next -claim -json
pipeline-ai queue done -id <task-id>
pipeline-ai queue list -json
```

### Deliberate Shortcut Inventory (`pipeline-ai debt`)
Tracks conscious simplifications annotated with `// shortcut: <limit> | upgrade: <trigger>` in Go code, without relying on vague comments (D-38):
```bash
pipeline-ai debt                # List deliberate shortcuts with file:line, limit, and trigger
pipeline-ai debt -dir . -json   # Emit structured JSON inventory
```

### Quality Sensors (`pipeline-ai sensor`)
Runs format, vet, tests, and (optionally) supply-chain auditing (`govulncheck ./...`) with false-positive protection, *Smart Test Filtering* (suppressing `--- PASS` / `--- SKIP` blocks by default), *Bounded Output* with UTF-8-safe truncation (8 KB default), and explicit partial-result metadata (`truncated`, `total_bytes`, `omitted_bytes`, `failed_tests`) (D-24, D-39, D-45):
```bash
pipeline-ai sensor                              # Default run with Smart Test Filtering and 8 KB cap
pipeline-ai sensor -json                        # Structured JSON output with failed_tests and truncation metadata
pipeline-ai sensor -vuln                        # Include govulncheck ./... supply-chain audit with Bounded Output (StatusSkip if absent)
pipeline-ai sensor -max-output-bytes 16384      # Customize max output bytes per sensor (0 = unlimited)
pipeline-ai sensor -verbose-output              # Preserve full logs of passing tests (--- PASS)
```

### Dynamic Module Management (`pipeline-ai module`)
Safely inspects and toggles optional modules in `.pipeline-ai.json` (D-25, D-40):
```bash
pipeline-ai module list                # List optional modules and activation status
pipeline-ai module list -json          # List modules in structured JSON format
pipeline-ai module enable release-ops  # Enable an optional module with schema validation
pipeline-ai module disable release-ops # Disable an optional module
```

### Skill and Hook Synchronization (`pipeline-ai sync`)
Synchronizes and updates Antigravity `.agents/skills`, rules, and hooks from embedded templates without touching business code (D-40, D-47):
```bash
pipeline-ai sync                # Update skills and hooks with a human-readable summary
pipeline-ai sync -json          # Emit synchronization result as structured JSON
pipeline-ai sync -dry-run -json # Preview files (create/overwrite) without writing to disk
```

### Agent Mode & TTY Detection (`-agent` / `PIPELINE_AGENT_MODE=1`)
The unified CLI automatically detects interactive terminals (`isTTY`) and standardizes structured non-interactive operation for AI agents and CI pipelines (D-40):
```bash
# Explicit Agent Mode execution (enables structured JSON and non-interactive mode):
pipeline-ai -agent version
pipeline-ai -agent delivery status
pipeline-ai -agent module list
pipeline-ai -agent plugin verify -dir plugin
pipeline-ai -agent sync

# Environment variable alternative (ideal for subagents and orchestrators):
export PIPELINE_AGENT_MODE=1   # or AI_AGENT=1
pipeline-ai version            # Returns {"name":"pipeline-ai","version":"..."}

# Force human-readable output even inside an agent environment:
pipeline-ai module list -no-agent
```

### Introspection and Discovery (`pipeline-ai schema` / `--schema`)
The CLI exposes a declarative JSON introspection catalog (`global_flags`, `env_vars`, `commands`, `flags` with type, default, required, enum, and `output_schema`) with zero side effects (D-42):
```bash
# Return the complete CLI schema (all commands, global flags, and environment variables):
pipeline-ai schema
pipeline-ai --schema
pipeline-ai -schema

# Return the schema for a specific subcommand (e.g., eval, init, run):
pipeline-ai schema eval
pipeline-ai eval --schema
```

### Helpful Errors & Guided Recovery
Both the CLI and MCP server emit structured errors with root-cause diagnostics (`cause`), actionable guidance (`hint`), and the exact recovery command (`fix_command`), plus automatic subcommand suggestions via Levenshtein distance (D-43):
```bash
# Mistyped command suggests the closest valid command:
pipeline-ai sensro
# → Did you mean: pipeline-ai sensor?

# In JSON / -agent mode, errors return structured cause, hint, and fix_command fields:
pipeline-ai -agent validate
```

### Calibrated Semantic Evaluation (`pipeline-ai eval`)
Submits calibrated semantic evaluations (System One / Jev, native Gemini, or local native Kronk provider via `/v1/decide`) in binary (`noul`), multiple-choice (`choice`), or continuous scoring (`score`) modes, as well as batch evaluation via `-presets` (D-34, D-35, D-41):
```bash
# Binary evaluation (default -mode noul) with native Gemini Hydrogen provider (low Thinking Tier):
export GEMINI_API_KEY="AIzaSy..."
pipeline-ai eval -provider gemini -model gemini-4-hydrogen-low -thinking-level low -state "func foo() {}" -question "is the code complete?" -threshold 0.8

# Binary evaluation from an inline string (default jev provider):
pipeline-ai eval -state "func foo() {}" -question "is the code complete?" -threshold 0.8

# Multiple-choice evaluation (-mode choice) with Gemini for routing or classification:
pipeline-ai eval -provider gemini -mode choice -state "SQL syntax error" -question "which skill should handle this?" -choices "data-model,migration-reviewer,dev-implementation"

# Continuous score evaluation (-mode score) with a custom scale:
pipeline-ai eval -mode score -state main.go -question "error handling quality" -max-score 10 -threshold 0.7

# Evaluate from stdin with structured JSON output using the Gemini provider:
cat main.go | pipeline-ai eval -provider gemini -question "is the package main?" -json

# Anti-overengineering audit using the calibrated YAGNI semantic preset:
git diff | pipeline-ai eval -preset yagni -threshold 0.8

# Batch evaluation of multiple presets with the local native Kronk provider (/v1/decide):
git diff | pipeline-ai eval -provider kronk -presets yagni,minimalism -threshold 0.8
```
Protected by mandatory safeguards: secure authentication via the `x-goog-api-key` header (SEC-01), anti-hallucination validation on choices (SEC-01), bounds and normalized calibration on scores (SEC-02), token redaction (`[REDACTED]`), a 512 KB state payload limit, and strict timeouts (SEC-03).

---

## Deterministic Pipeline Runner (`pipeline-ai run`)

Consolidates batch execution of the validation pipeline into a single high-performance command:

```bash
pipeline-ai run
```

The Runner automatically executes a 3-stage cascade (plus an optional 4th stage):
1. **`Doctor`:** Validates the runtime (Go 1.24+), hook integrity, immutability (`immutable_paths`), and configuration.
2. **`Sensor`:** Runs the toolchain (`gofmt`, `go vet`, `go test ./...`, with automatic `CGO_ENABLED=0` injection for desktop projects).
3. **`Validate`:** Locates the active delivery (or uses `-delivery` / `-report`) and audits `report.md` against the real `git diff`.
4. **`Semantic Gate` (optional via `-semantic-gate`):** Advisory 4th stage using the `yagni` preset with Gemini Hydrogen / Jev (`StatusSkip` without credentials, `StatusPass`/`StatusWarn` with secret redaction on errors) (D-44).

Supports `-json` for emitting a structured payload with duration and status per stage, `-vuln` to include supply-chain auditing (`govulncheck ./...`) with *Bounded Output* and graceful `StatusSkip` in the `Sensor` stage (D-45), `-max-output-bytes` and `-verbose-output` to control *Bounded Output* and *Smart Test Filtering* in sensors (D-39), and `-semantic-gate` to enable the advisory semantic gate (D-44).

---

## Official Google Antigravity Plugin (`pipeline-ai plugin`)

`pipeline-ai` is officially distributed as a native Antigravity plugin (`plugin/`), bundling the 17 specialized skills, orchestration rules (`rules/AGENTS.md`), lifecycle hooks (`hooks.json`), and MCP server into a single package:

### 1-Command Installation in Antigravity:
```bash
# Install the official plugin into user configuration (~/.gemini/config/plugins/pipeline-ai):
pipeline-ai plugin install

# Or specify custom source and target paths (with -dry-run and -json support):
pipeline-ai plugin install -src plugin -target ~/.gemini/config/plugins/pipeline-ai
pipeline-ai plugin install -target ~/.gemini/config/plugins/pipeline-ai -dry-run -json
pipeline-ai plugin install -target ~/.gemini/config/plugins/pipeline-ai -json
```

### Bundle Validation:
```bash
# Verify plugin.json manifest integrity and the presence of all skills and configs:
pipeline-ai plugin verify -dir plugin

# Structured JSON output for automation:
pipeline-ai plugin verify -dir plugin -json
```

---

## DORA Metrics & Agent Telemetry (`pipeline-ai metrics`)

To accurately measure the performance and stability of multiple AI agents without external SaaS or third-party libraries, `pipeline-ai` includes a deterministic telemetry engine in pure Go (DEL-020).

The four DORA metrics are computed and adapted for machine-speed delivery:

| DORA Metric | Meaning for AI Agents |
|---|---|
| **Deployment Frequency (DF)** | Rate of daily micro-deliveries completed successfully. |
| **Lead Time for Changes (LT)** | Mean and median elapsed time from opening an issue in `pm-triage` to a validated PR in `git-delivery` (measured in minutes). |
| **Change Failure Rate (CFR)** | Percentage of failures and blocks across deterministic AI gates (*doctor*, *sensor*, *validate*). |
| **Time to Restore Service (MTTR)** | Average time for the pipeline to self-recover from a technical block (`STATUS: blocked`). |

### CLI Usage:

```bash
# Human-readable summary of the 4 DORA metrics (includes Hook Audit summary when present):
pipeline-ai metrics summary

# Structured JSON output for integrations or dashboards:
pipeline-ai metrics summary -json

# Detailed list of deliveries and per-stage durations:
pipeline-ai metrics list

# Verify PreToolUse audit log SHA-256 hash chain and inspect denial breakdowns:
pipeline-ai metrics audit
pipeline-ai metrics audit -dir . -json
```

`pipeline-ai metrics audit` verifies the SHA-256 hash chain across every canonical JSONL entry in both the active log and all rotated numeric backup files (`.1..N`, case-insensitive discovery bounded at 100 files, flagging missing-active-with-backups as tampering), displays `Files Verified (active + rotated)`, surfaces denial counts by agent, target path, reason, and repeated-denial false-positive candidates, and exits with code `0` when all chains are valid or `1` if tampering or corruption is detected.

The interactive HTML dashboard (`pipeline-ai dashboard`, Tab 1 `#tab-dora`) renders the same verified audit data in a dedicated **PreToolUse Hook Audit Log** panel featuring the `VALID`/`TAMPERED` chain badge, `Files Verified` count, total/denied/allowed counters, agent/path/reason breakdowns, and false-positive candidates table (XSS-safe via Go `html/template`).

Atomic, fail-safe persistence in `.pipeline-state/metrics.json` (including `SemanticSummary` aggregation for Jev evaluations across `noul`, `choice`, and `score` modes and `HookAudit` summaries), backed by parsers hardened with **continuous Fuzz Testing**.

---

## Technical Article Series (`docs-ai/articles/`)

1. **Deterministic AI Governance in Go:** [article-ai-governance-go-devto.md](docs-ai/articles/article-ai-governance-go-devto.md)
2. **Autonomous Continuous Orchestration & Pipeline Runner:** [article-autonomous-orchestration-runner-devto.md](docs-ai/articles/article-autonomous-orchestration-runner-devto.md)
3. **DORA Metrics & Passive Telemetry for AI Agents:** [article-dora-metrics-ai-agents-devto.md](docs-ai/articles/article-dora-metrics-ai-agents-devto.md)
4. **System 1 vs. System 2: Calibrated Semantic Sensing with Jev:** [article-semantic-sensing-jev-go-devto.md](docs-ai/articles/article-semantic-sensing-jev-go-devto.md)
5. **Anti-Overengineering Governance: Decision Ladder, Debt Ledger & YAGNI Sensors:** [article-anti-overengineering-yagni-go-devto.md](docs-ai/articles/article-anti-overengineering-yagni-go-devto.md)
6. **Gemini 4 Hydrogen in Practice (Thinking Tiers & Semantic Sensor in Go):** [article-gemini-4-hydrogen-pipeline-ai-devto.md](docs-ai/articles/article-gemini-4-hydrogen-pipeline-ai-devto.md)
7. **Step-by-Step Interactive Guide on GitHub Pages (Buildless Living Docs):** [article-interactive-guide-pipeline-ai-devto.md](docs-ai/articles/article-interactive-guide-pipeline-ai-devto.md)
8. **Zero-Trust Governance for AI Coding Agents (Per-Agent RBAC, PreToolUse Hook Hardening & Tamper-Evident SHA-256 Audit Logs):** [article-rbac-hook-hardening-audit-log-go-devto.md](docs-ai/articles/article-rbac-hook-hardening-audit-log-go-devto.md)

---

## Handoff Contract Validation (`pipeline-ai handoff`)

Ensures the integrity of skill-to-skill handoffs under the autonomous model (Non-Interruption Principle), preventing hallucinations and context loss:

```bash
# Validate a handoff contract file:
pipeline-ai handoff validate handoff.txt

# Validate with structured JSON output:
pipeline-ai handoff validate -json handoff.txt
```

---

## Native MCP Server (`pipeline-ai mcp`)

`pipeline-ai` includes a **Model Context Protocol (MCP)** compliant server over `stdio` transport (JSON-RPC 2.0), enabling IDEs and assistants (such as **Antigravity**) to invoke governance tools directly:

```json
{
  "mcpServers": {
    "pipeline-ai": {
      "command": "pipeline-ai",
      "args": ["mcp"]
    }
  }
}
```

### MCP Resources
- **`pipeline://invariants`**: Provides project architectural and governance invariants.
- **`pipeline://active-delivery`**: Returns the active delivery status and the `INDEX.md` table.
- **`pipeline://catalog`**: Lists native skills, available modules, and per-skill model routing mappings (`model_routing`) (D-41).
- **`pipeline://routing`**: Returns the resolved Thinking Tier Matrix (`model_routing`) as JSON (D-44).
- **`pipeline://delivery/active`**: Metadata, status, and expiration of the currently active delivery as JSON (D-21).

### MCP Tools
- **`pipeline_doctor`**: Runs full environment and configuration diagnostics (`dir`).
- **`pipeline_validate`**: Validates delivery reports (`report_path`, `no_git`, `base_ref`) and Git safeguards.
- **`pipeline_run_pipeline`**: Runs the complete deterministic pipeline in batch (`doctor` → `sensor` → `validate`, and optionally `semantic_gate`) with automatic telemetry, *Bounded Output*, and `govulncheck` auditing (`delivery_id`, `report_path`, `dir`, `max_output_bytes`, `verbose_output`, `include_vuln`, `semantic_gate`).
- **`pipeline_get_dashboard_html`**: Generates the self-contained, responsive interactive HTML dashboard with DORA metrics, pipeline status, and history (`dir`).
- **`pipeline_get_metrics`**: Returns DORA metrics and agent telemetry history as JSON (`dir`, `window_days`).
- **`pipeline_validate_handoff`**: Validates syntax and completeness of Handoff Contract blocks (`content`, `file`).
- **`pipeline_scaffold_delivery`**: Scaffolds the next delivery (`title`, `type`, `task_code`), generates `report.md` with required sections, and registers it in `INDEX.md`.
- **`pipeline_sync_skills`**: Synchronizes and updates `.agents/skills` and rules from embedded templates (`dir`).
- **`pipeline_close_delivery`**: Closes the active delivery in the repository.
- **`pipeline_run_sensors`**: Runs quality sensors (`fmt`, `vet`, `test`, and optionally `vuln` via `govulncheck ./...`) with structured output, *Smart Test Filtering*, *Bounded Output* (`truncated`, `omitted_bytes`, `failed_tests`), and false-positive safeguards (`dir`, `max_output_bytes`, `verbose_output`, `include_vuln`).
- **`pipeline_list_debt`**: Scans the directory and returns the JSON inventory of deliberate shortcuts (`// shortcut: <limit> | upgrade: <trigger>`) (`dir`).
- **`pipeline_eval_semantic`**: Submits a calibrated semantic evaluation (Jev, Gemini, or Kronk) in `noul`, `choice`, or `score` mode, or via `preset` (`yagni`, `minimalism`, `ponytail`) (`state`, `question`, `preset`, `mode`, `choices`, `max_score`, `threshold`, `provider`, `model`, `thinking_level`, `endpoint`, `api_key`, `timeout_seconds`) (D-34, D-35, D-41).
- **`pipeline_manage_modules`**: Manages optional modules (`action`: list, enable, disable; `module`, `dir`).
- **`pipeline_triage_classify`**: Classifies a request deterministically (zero-token) by work type, security surface, suggested modules/skills, and Clarity Gate (`text`, `paths`, `labels`, `dir`) with root containment and bounded inputs (DEL-075).
- **`pipeline_pr_comments`**: Collects and deterministically classifies Pull Request comments (issue, review, inline) and CI status checks via `gh` (`pr`, `dir`, `max_body_chars`) with a 20s timeout and token redaction (DEL-075).
- **`pipeline_queue`**: Manages the local prioritized agent task queue (`.pipeline-state/queue.json`) (`action`: `add`, `next`, `done`, `fail`, `list`; `dir`, `id`, `title`, `kind`, `max_attempts`, `claim`, `reason`) with symlink and regular-file path safety guards (DEL-075).
- **`pipeline_metrics_audit`**: Verifies the tamper-evident SHA-256 hash chain across active and rotated `PreToolUse` hook audit logs and summarizes denials and false-positive candidates (`dir`) via root-contained verification with zero side-effect files (`IsError: !sum.ChainValid`) (DEL-075).

---

## How to Contribute

Contributions are very welcome! If you would like to contribute new features, skill improvements, or bug fixes:

1. Check the [Contributing Guide](CONTRIBUTING.md) for architectural invariants, branching workflow, and code style guidelines, and browse the public [Roadmap & Delivery Project](https://github.com/users/rodrigodosanjosoliveira/projects/2) to see planned milestones and open backlog items.
2. Open an [Issue](https://github.com/rodrigodosanjosoliveira/pipeline-ai/issues) to discuss proposals before submitting large changes.
3. Make sure `task check` passes cleanly before opening your Pull Request.

---

## License

This project is distributed under the **MIT** license. See [LICENSE](LICENSE) for details.
