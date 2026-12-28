# New Project Pattern Decisions

> Record of the architectural decisions that define this pattern, along with the rationale for each one.
> Every decision documented here was made explicitly. Nothing was inferred.
>
> **Status:** Phase 1 (folder-based content buildout)
> **Last updated:** 2026-09-16

---

## 1. Context

This pattern originated from the `pipeline-agents` kit, which was tailored to a
specific project (RIS Hardening) rather than a neutral template. The goal is to
extract a reusable standard for bootstrapping new projects, with Go as the
default backend language.

The pattern incorporates principles from the article *Why Go is an ideal language
for AI-assisted software engineering* (Google Developers Blog). Its central
thesis is that, with AI, the software development bottleneck shifts from
**generation** to **verification**. Accordingly, this pattern invests in
deterministic verification gates rather than trying to make agents write code
faster.

The article also notes that iterative agent refactoring **without external
validation degrades rapidly**, with errors compounding on each pass. That is the
direct justification for the gates described in Section 5.

---

## 2. Stack and Environment Decisions

### D-01 — Go is the default backend language
Every new project uses Go on the backend.

**Rationale:** a single canonical format enforced by `gofmt`, a language design
that deliberately limits complex abstractions, and a broad standard library that
shrinks the external dependency surface.

---

### D-02 — React + TypeScript frontend
Retained conventions: functional components with hooks, Zustand for shared
state, Tailwind CSS with no inline styles.

---

### D-03 — Two supported project formats
- **Desktop:** Go + Wails + React packaged in a single binary.
- **Web/API:** Separate Go API + React UI consuming that API.

**Consequence:** the module quick map and directory structure require two
variants. The pattern does not assume a single format.

---

### D-04 — .NET is removed completely from the pattern
No example sections, no residual mentions.

---

### D-05 — Wails v3
**Recorded caveat:** v3 is **not yet GA**. The 2026-08-02 announcement states
that it is in beta, that the desktop API is stable, and that teams already run
v3 in production, but testing before deployment is required. v2 remains the
stable release and continues receiving fixes.

**Why we chose it anyway:**
1. Cross-compilation from WSL2 is solved in v3 — it supports building for
   Windows, macOS, and Linux from any host OS, and the Windows target does not
   require CGO by default.
2. The Taskfile-based build system is easier to turn into deterministic gates.
3. Adopting v2 now would create a guaranteed mid-stream migration later.

**Mandatory mitigation:** pin the exact `wails3` version in every project
instead of relying on whatever is installed on the host machine. Nightly betas
change frequently, and builds must not vary across projects because of it.

---

### D-06 — Avoid CGO in desktop projects
**Rationale:** this is the condition that keeps WSL2-to-Windows
cross-compilation working without Docker. If the app requires CGO, building from
Linux requires Docker.

**Consequence:** the `architecture-guardrails` agent must block dependencies
that force CGO in desktop projects.

---

### D-07 — Environment: WSL2, repositories under `~/workspace`
Repositories live on the WSL2 filesystem, not under `/mnt/c/...`.

**Rationale:** avoids execute-bit (`chmod +x`) issues on mounted Windows drives,
which would break hooks.

**Consequence:** builds and tooling run inside WSL2. Running the generated
`.exe` binary still happens on the Windows side.

---

### D-08 — GitHub + GitHub Actions
Replaces GitLab. `glab` → `gh`, MR → PR, `.gitlab-ci.yml` → GitHub Actions
workflow.

---

### D-09 — Database varies per project: PostgreSQL, MongoDB, or DynamoDB
One database per project.

**Consequence:** persistence-related agents cannot be hardcoded to a single
database. They become optional modules with database-specific guidance (see
D-15).

---

### D-10 — Usage scope: personal and consulting (solo LLC)
Single approver. Approval and escalation fields continue pointing to Rodrigo.

---

## 3. Pipeline Governance Decisions

### D-11 — Direct-edit blocking uses three layers

**Revised.** The original version of this decision placed deny rules as the
enforcement layer and the hook as a pedagogical layer. That was wrong, and
reading the permissions reference showed why: **permission rules do not
distinguish the main session from a subagent**. An `Edit(/internal/**)` deny
rule would also block `dev-implementation`. `Agent(...)` rules control which
subagents can be invoked, not what each one can edit.

Moreover, the reference shows that the hook is real enforcement: a `PreToolUse`
hook exiting with code 2 halts the tool call **before** permission rules are
evaluated, and the block holds even when an allow rule would otherwise permit
the operation. The official documentation recommends this exact setup for
selective blocking: permit the tool in the allow list and register a
`PreToolUse` hook that rejects disallowed cases.

**Adopted design:**

| Layer | Mechanism | Role |
|---|---|---|
| 1 | `PreToolUse` hook, exit 2 | Agent-aware blocking. Primary enforcement layer |
| 2 | `tools:` in each agent's frontmatter | An agent without `Edit` in its list cannot edit, regardless of the hook |
| 3 | Deny rules | Strictly for paths nobody may touch: `.env`, secrets, credentials |

Layer 2 is per-agent and native: `pm-triage` without `Edit` in `tools:` cannot
edit anything, without relying on external config or hooks.

**Recorded pitfall:** the reference confirms that path rules are only evaluated
for `Edit(...)` and `Read(...)`. Writing `Write(...)`, `NotebookEdit(...)`, or
`MultiEdit(...)` is accepted syntactically but never evaluated, and emits a
startup warning. Always use `Edit(...)`.

**Robustness note:** there are open reports of `Edit` deny rules not being
enforced in certain versions — another reason never to rely on a single layer.

**Mandatory fixes relative to the legacy kit:**
- Read `tool_input.file_path` from stdin JSON — **not** `file_path` at the root.
  The legacy kit reads the wrong field and therefore **blocks nothing today**.
- Identify the agent via the `agent_type` field in JSON, which is populated when
  the session uses `--agent` or when the hook fires inside a subagent.
  Do **not** use `CLAUDE_FILE_PATH` or `CLAUDE_AGENT` — those environment
  variables do not exist in the reference and were used by the legacy guide.

**Agents authorized to edit code:**
`dev-implementation`, `test-writer`, `code-reviewer`, `query-performance`,
`docs-update`.

---

### D-21 — Hooks live in `settings.json` during Phase 1

A separate `hooks/hooks.json` file only exists in a plugin. During Phase 1,
hooks live under the `hooks` key in `.claude/settings.json`. `hooks.json` is
introduced in Phase 2 (D-20).

---

### D-22 — Directory structure for both formats

**`desktop`** (Wails v3 generates `build/`, `frontend/`, `main.go`,
`Taskfile.yml`, `go.mod`, `go.sum`; output in `bin/`):

```text
.claude/  .pipeline-ai.json  docs-ai/  bin/  build/
frontend/src/
internal/{app,domain,storage,config}/
main.go  Taskfile.yml  go.mod  go.sum
```

**`api`:**

```text
.claude/  .pipeline-ai.json  docs-ai/
cmd/api/main.go
internal/{http,domain,storage,config}/
frontend/src/
migrations/        (relational databases only)
Taskfile.yml  go.mod  go.sum
```

**`frontend/` in both formats**, rather than `web/` or `ui/` in the second:
Wails fixes `frontend/` on desktop, so aligning both formats lets
`protected_paths`, agent contracts, and documentation apply uniformly without
branching.

**Deliberate choices:**
- `.github/workflows/` is a security surface: editing CI can disable the gates
  themselves.
- `Taskfile.yml` is a protected path: it is where the D-18 gates live.
- `build/` is a security surface on desktop: it contains Windows manifests that
  define execution privileges.
- `docs-ai/` stays **outside** `protected_paths`: the delivery flow writes
  reports continuously.

---

### D-12 — Git convention (Option A)
- **Branch:** `task/{code}`
- **Commit:** `{type}({scope}): {summary} [{task_code}]`

The divergent format previously present in the `git-delivery` skill is retired.

---

### D-13 — Bidirectional Security: PRE Requirements and POST Audit (Security Shift-Left)

Security operates as a bidirectional model split into two complementary stages:

1. **In PRE (`architecture-guardrails` and `test-writer`):**
   When a request touches a sensitive surface (`SECURITY: yes`), `architecture-guardrails` performs threat modeling and formalizes the `SECURITY_REQUIREMENTS` section in the handoff contract. This guides `test-writer` to write adversarial and negative tests before any production code is written. Early security modeling in PRE drastically reduces development rework by preventing architectural vulnerabilities from being coded only to be discarded later.

2. **In POST (`security-review`):**
   `security-review` runs after `code-reviewer` and before `qa-validation`. It cross-audits the diff against the `SECURITY_REQUIREMENTS` defined in PRE and runs static analysis and vulnerability scanning (`govulncheck ./...`). Keeping the POST diff audit ensures that implementation drift or accidental vulnerabilities never slip into QA or final delivery.

- **Security runs before QA:** a security finding changes the implementation, and re-running QA afterward is more expensive.
- **Release/Ops routes to Docs** (not the other way around).

Consolidated execution order:

```text
pm-triage
  → architecture-guardrails [with SECURITY_REQUIREMENTS when SECURITY: yes]
  → [data-model]
  → test-writer
  → dev-implementation
  → code-reviewer
  → [migration-reviewer] [query-performance]
  → security-review        (diff audit against PRE requirements)
  → supply-chain-review    (when go.mod/go.sum change)
  → qa-validation
  → [release-ops]
  → docs-update
  → git-delivery
```

Brackets indicate optional modules.

---

### D-14 — `require_security` defaults to `false`
Triage enables the flag whenever a security surface is touched.

**Mandatory safeguard:** the flag **must not rely solely on triage memory**.
The validator automatically enforces it whenever the diff touches sensitive
surface paths (auth, crypto, secrets, `go.mod`). Forgetting during triage
cannot let a delivery bypass security review.

---

### D-15 — Mandatory core + optional modules

| Core (always active) | Optional modules (project enables) |
|---|---|
| pm-triage | data-model |
| architecture-guardrails | migration-reviewer |
| test-writer | query-performance |
| dev-implementation | release-ops |
| code-reviewer | agent-auditor |
| qa-validation | context-loader |
| security-review | |
| supply-chain-review (new) | |
| docs-update | |
| git-delivery | |

**Why security and supply-chain belong in the core:** in Go, both have a
deterministic command (`govulncheck`), making the cost of keeping them always
active low and the return high.

**Why persistence modules are optional:** they depend on the database, which
varies per project (D-09).

---

### D-16 — New agent: `supply-chain-review`
Triggered whenever `go.mod` or `go.sum` change.

**Rationale (directly from the article):** LLMs tend to suggest outdated,
unmaintained, or even malicious dependencies. Go's standard library steers
models toward officially maintained packages. `govulncheck` flags code that
**actually calls** vulnerable symbols, not merely listed dependencies.

---

## 4. Testing and Verification Decisions

### D-17 — Stdlib `testing` with table-driven tests
`testify` is **opt-in per project**, not the default.

**Rationale:** every dependency added to the base pattern is inherited by every
future project. The standard library steers models toward officially maintained
packages.

**Recorded counter-argument:** `testify` is ubiquitous and models generate
`assert.Equal` fluently; pure stdlib assertions are more verbose. Evaluated and
accepted because models already produce idiomatic table-driven Go tests reliably.

---

### D-18 — Go toolchain gates

| Tool | Where it runs | Rationale |
|---|---|---|
| `gofmt -l` | `PostToolUse` hook, on every edit | Cheap and deterministic; fixes formatting without spending agent turns |
| `go build ./...` | dev | First real verification gate |
| `go vet ./...` | dev + CI | Standard static analysis |
| `go test ./...` | dev + QA + CI | Full test suite execution |
| `govulncheck ./...` | supply-chain-review + CI | Flags code that actually calls vulnerable symbols |
| `go test -fuzz` | test-writer, on trigger | Only for parsing, validation, and deserialization |
| `go fix` (modernizers) | technical-improvement deliveries | Deterministic modernization; not a gate on every delivery |
| PGO | release-ops (optional) | Only when a production profile exists |

**Caveat 1 — fuzz budget.** A fuzz target runs indefinitely until interrupted.
The gate **must** set a time bound (e.g., `-fuzztime=30s`), otherwise the agent
hangs.

**Caveat 2 — free regression testing.** Corpus seeds already execute as regular
tests during standard `go test ./...`, even without fuzz mode active.

**Caveat 3 — external linter.** `golangci-lint` is **not** in the default
pattern: `gofmt` + `go vet` cover most needs without adding an external
dependency. It remains an optional module.

---

### D-19 — Automation scripts rewritten in Go
The blocking hook and delivery validator are no longer bash scripts.

**Decisive rationale:** the hook must parse JSON from stdin. In bash, that
requires `jq` or `python3` to be installed — the exact fragility that broke the
previous version. In Go, it becomes a static binary with zero host dependencies.

**Desired side effect:** the pattern is now written in the same language it
standardizes, serving as the first customer of its own rules.

**Accepted cost:** the binary needs compilation. Solved via a setup `Taskfile`
that integrates cleanly with Wails v3's build system.

**Consequence:** `install-claude-hooks.sh` is obsolete and removed.

---

## 5. Distribution Decision

### D-20 — Phased path (C)

**Phase 1 — folders.** Build the corrected, neutral version in the folder layout
(`.claude/`, `docs-ai/`, Go binaries). Validate it on a real project.

**Phase 2 — plugin.** Package it as a Claude Code plugin.

**Rationale:** validate the content before investing in packaging. Phase 1 work
is not wasted — agent, command, and skill files stay the same across both
formats; only the packaging changes.

**What Phase 2 solves:** with folder copying, improving an agent requires
manually replicating the change across every existing project. As a plugin,
updates are centralized.

**Planned Phase 2 split:**

| Moves into the plugin | Stays in the project |
|---|---|
| Agents (core + optional) | `CLAUDE.md` |
| Commands | `docs-ai/01-GLOBAL-INVARIANTS.md` |
| Skills | `docs-ai/03-MODULE-QUICK-MAP.md` |
| `hooks/hooks.json` + binaries | `docs-ai/deliveries/` |
| Generic contracts | Permission deny rules |

**Technical notes for Phase 2:**
- Only `plugin.json` lives inside `.claude-plugin/`. Components belong at the
  plugin root. If placed inside `.claude-plugin/`, the plugin loads but the
  components vanish.
- Plugin hooks use `${CLAUDE_PLUGIN_ROOT}` to reference scripts.
- Commands shift from `/triage` to `/plugin:triage`.
- Private marketplace via `.claude-plugin/marketplace.json` in its own repository.

---

## 6. Inherited Fix Backlog

Divergences found in the original kit that Phase 1 needed to resolve.

| # | Issue | Status |
|---|---|---|
| 1 | Hook blocks nothing (reads wrong JSON field) | Resolved by D-11 and D-19 |
| 2 | Two divergent versions of `validate-delivery.sh` | Resolved during rewrite (D-19) |
| 3 | `require_security: true` in template | Resolved by D-14 |
| 4 | Handoff contract diverges across doc, skill, and command | Resolved by D-24 and D-25 (`.agents/rules/handoff-contract.md`) |
| 5 | Conflicting git conventions | Resolved by D-12 |
| 6 | Conflicting execution flow order | Resolved by D-13 |
| 7 | Missing contracts for 6 agents | Resolved (all 16 skills have structured contracts) |
| 8 | `agent-auditor` duplicates `agent-audit` skill; `delivery-check` duplicates `validate-delivery` | Resolved (unified into the native `agent-auditor` skill) |
| 9 | `INDEX.md` lists non-existent delivery; wrong paths in prompt | Resolved (`INDEX.md` cleaned up) |
| 10 | Allowlist more permissive than agent rules (`git add *`, `make *`) | Resolved by D-11 and pre-push hook |
| 11 | Go section of the guide does not cover the toolchain | Resolved by D-18 |

---

## 7. Resolved Phase 1 Open Items

1. **Routing fallback when `release-ops` is disabled:**
   Resolved: `qa-validation` handles routing and directs straight to `docs-update` when `release-ops` is not enabled in `.pipeline-ai.json`.

2. **Validator safeguard (strict D-14):**
   Resolved: failure to compute `git diff` fails fatally with `ERROR`. To skip it intentionally, passing `-no-git` is mandatory.

3. **Write permission for `code-reviewer`:**
   Resolved: edit permission removed from `editor_agents` in `.pipeline-ai.json` and explicitly prohibited in the `code-reviewer` skill (D-04 / D-11).

---

## 8. Migration to Antigravity / Gemini (Option 1B) and Stable Release v0.3.0

### D-20 — Full migration to the Antigravity ecosystem

- **Native structure:** `.claude` and `CLAUDE.md` replaced by `.agents/` (`hooks.json`, `rules/`, `skills/`) and root guidelines `AGENTS.md` and `GEMINI.md`.
- **Native skills:** 16 Antigravity skills implemented (`SKILL.md` with YAML frontmatter `name` and `description`):
  - *Core (10):* `pm-triage`, `architecture-guardrails`, `test-writer`, `dev-implementation`, `code-reviewer`, `security-review`, `supply-chain-review`, `qa-validation`, `docs-update`, `git-delivery`.
  - *Optional modules (6):* `release-ops`, `data-model` (Postgres, Mongo, DynamoDB), `migration-reviewer`, `query-performance`, `context-loader`, `agent-auditor`.
- **`PreToolUse` hook in Go:** `cmd/pipeline-hook` adapted to Antigravity's lifecycle protocol, processing `toolCall` and emitting JSON on `stdout` (`{"decision": "allow" | "deny", "reason": "..."}`) with backward compatibility.
- **Optional modules in Go (D-15):** `.pipeline-ai.json` schema updated with `enabled_modules ([]string)`, `c.IsModuleEnabled(name)`, and the `AllowedModules` catalog.
- **Project Scaffolding (`cmd/pipeline-init`):** One-command project bootstrapping with embedded templates via `//go:embed all:templates`.
- **Automation & CI:** Standardized with `Taskfile.yml` and a GitHub Actions workflow (`.github/workflows/ci.yml`).
- **Protected surface:** `go.mod` and `go.sum` included in `protected_paths` across all configuration templates.
- **Local branch protection:** `.githooks/pre-push` script configured to prevent direct pushes to `main` in private repositories, ensuring 100% delivery via Pull Request.

---

## 9. Architectural Consolidation of v0.6.0 (Technical Counter-Review)

### D-21 — Hybrid Authorization Model and Active Delivery (C3 / DEL-010)

Workspace edit governance adopts a resilient hybrid model:
1. **Hybrid Authorization:** Writing to protected paths is allowed if the caller is a named `editor_agent` OR if a valid active delivery exists (`state.IsActive`), eliminating fragility from lost agent identity in ephemeral runtimes (such as Antigravity and pair-programming sessions).
2. **TTL Lifecycle:** Every delivery has an explicit time-to-live (default 7 days) persisted in `.pipeline-state/active-delivery.json`. Expired deliveries are blocked deterministically (`ErrExpired`).
3. **Immutable Paths (`immutable_paths`):** Critical governance, CI/CD, or architectural integrity files can be marked unconditionally immutable, blocking any automated edit regardless of agent or active delivery status.

---

### D-22 — Bidirectional Security Shift-Left with PRE Modeling and POST Audit (C8 / DEL-011)

Security is treated as a continuous, bidirectional process across two mandatory pipeline stages:
1. **In PRE (`architecture-guardrails` and `test-writer`):** When `SECURITY: yes`, guardrails performs formal threat modeling and emits `SECURITY_REQUIREMENTS` in the handoff contract, guiding `test-writer` to write adversarial and edge-case tests before any production code is written.
2. **In POST (`security-review`):** Post-implementation diff cross-audit against the PRE contractual requirements, plus static analysis and symbol vulnerability checks via `govulncheck ./...`.

This eliminates rework where vulnerabilities were only discovered at the end of the cycle.

---

### D-23 — Flexible Delivery Governance, Regexes, and Custom Reports (C10/C11 / DEL-012)

The pipeline supports enterprise customization without sacrificing validation rigor:
1. **Customizable Identifier Patterns:** Declarative regex support for `delivery_id_pattern` and `task_code_pattern` in `.pipeline-ai.json`, enabling Jira, Wrike, or proprietary patterns (`RIS-NNN`, `PLAT-NNN`).
2. **Custom Required Sections (`custom_sections`):** Projects can declare extra sections in `report.md` (such as `Tenant Isolation`, `Frontend Handoff`, `Checkpoints`) that become mandatory validation gates in `pipeline-validate`.
3. **Optional Central Index (`require_index`):** Support for disabling mandatory `INDEX.md` registration (`require_index: false`) in repositories with decentralized git workflows.

---

### D-24 — JSON-Structured Sensors and Negative Self-Test Against False Positives (C13/C15 / DEL-013)

Quality and test automation enforces strict safeguards against false approvals:
1. **Structured Sensors:** Implementation of `pipeline-ai sensor` and `-json` flags on `pipeline-validate`, exposing typed, structured results (`fmt`, `vet`, `test`) for AI agents, IDEs, and CI.
2. **False-Positive Safeguard (Negative Self-Test):** Runs with zero tests (`tests_run == 0` or packages lacking tests) are treated as deterministic fatal failures (`Overall: FAIL`), preventing accidental approval of uncovered code.
3. **Real Test Evidence:** The validator rejects reports whose `# Tests` section contains empty outputs, generic statements, or only `[no test files]`.

---

### D-25 — Invariants, Reversibility/Rollback Criteria, and Dynamic Module Management (C14/C16 / DEL-014)

Operational readiness and module integrity are formalized:
1. **Mandatory Reversibility/Rollback (`require_rollback`):** Critical deliveries formally require a `# Rollback Plan` section detailing contingency and rollback procedures before merge. Evasion attempts (`N/A`, `not applicable`) are deterministically rejected.
2. **Safe Optional Module Management:** The CLI (`pipeline-ai module list|enable|disable`) and the MCP tool `pipeline_manage_modules` manage the module catalog with schema validation, preventing manual corruption of `.pipeline-ai.json`.
3. **Diagnostic Integrity Checkpoints:** `doctor` validates and audits active module state and compliance with project directives.

---

## 10. Architectural Consolidation of v0.7.0 (Autonomous Orchestration, Runner, and Observability)

### D-26 — Non-Interruption Principle and Continuous Autonomous Orchestration (DEL-016)

Eliminating confirmation fatigue in agent pipelines via **Orchestration Rule 7**:
1. **Continuous Flow:** Once a request starts in `pm-triage`, transitions between skills happen without manual pauses as long as gate status is `ok`.
2. **Strict Human Intervention:** Reserved solely for:
   - Critical business ambiguity during triage.
   - Unrecoverable technical blockers (`STATUS: blocked`).
   - Final review of the generated Pull Request.
3. **Separation of Concerns:** The orchestrator in the main session coordinates transitions and never edits business code directly, ensuring all code passes through TDD and Code Review gates.

---

### D-27 — Deterministic Cascading Pipeline Runner (DEL-017)

Consolidating multi-stage verification into a single high-performance command:
1. **Deterministic Triad:** `pipeline-ai run` atomically executes `Doctor` → `Sensor` → `Validate`.
2. **Delivery Auto-Discovery:** The runner identifies the active delivery in the repository (`state.Get` or `report.md` inspection), removing repetitive manual arguments.
3. **Native MCP Integration:** Exposes `pipeline_run_pipeline` so agents can invoke the full pipeline with structured JSON-RPC output.

---

### D-28 — Handoff Contract Parser and Validator with Fuzz Testing (DEL-018)

Formalizing the inter-agent communication protocol to mitigate hallucinations and context loss:
1. **Structured Contract:** Standard header (`FROM`, `TO`, `DELIVERY_ID`, `TASK_CODE`, `STATUS`, `SCOPE`, `CONFIRMED`) required on every skill transition.
2. **Deterministic Validator:** `pipeline-ai handoff validate` verifies completeness, canonical values, and block integrity.
3. **Fuzzing Robustness:** The handoff parser is continuously fuzz-tested with Go's standard library fuzzing, guaranteeing panic immunity against malformed LLM outputs.

---

### D-29 — Transparent Detection and Injection of Desktop Wails v3 Cross-Compilation (DEL-019)

Native support for heterogeneous development environments:
1. **No-CGO Desktop Invariant:** Projects with `project_type: "desktop"` (Wails v3) require Windows cross-compilation from Linux/WSL2 hosts without CGO dependencies (`pkg-config` / GTK).
2. **Transparent Sensor Injection:** The sensor engine in `internal/sensor/sensor.go` automatically detects desktop projects and injects `CGO_ENABLED=0 GOOS=windows GOARCH=amd64` into `go build` and `go test` invocations, keeping agents running in Linux containers 100% green.

---

### D-30 — Telemetry Engine and DORA Metrics for AI Agents (DEL-020)

Quantitative performance and reliability management for the autonomous pipeline:
1. **The Four DORA Metrics at Machine Speed:**
   - *Deployment Frequency:* daily volume of validated micro-deliveries.
   - *Lead Time for Changes:* latency from issue to PR in minutes.
   - *Change Failure Rate:* actual failure/blocker rate across deterministic gates.
   - *Time to Restore Service (MTTR):* self-recovery time of the pipeline.
2. **Zero External Dependencies:** Pure Go 1.24 (stdlib) implementation with atomic fail-safe persistence in `.pipeline-state/metrics.json`.
3. **Fuzz Testing & MCP Protocol:** Parser hardened with over 1.1 million fuzz iterations without failure, plus the `pipeline_get_metrics` MCP tool for continuous agent self-evaluation.

---

## 11. Architectural Consolidation of v0.8.0 (Generative UI and Native Antigravity Plugin)

### D-31 — Self-Contained Responsive Generative UI Dashboard (DEL-022)

Unified visual observability with no external server or framework dependencies:
1. **Strict Generative UI Compliance:** The HTML generator (`internal/dashboard`) strictly adopts the official Antigravity runtime Tailwind CSS (`https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js`), a 12px minimum font floor (`text-xs`), and host CSS semantic tokens.
2. **Autonomy and Portability:** The dashboard compiles into a self-contained HTML5 document (with embedded Vanilla JS), removing the need for background daemon processes and enabling both inline `<agent-embed>` rendering and local browser viewing (`pipeline-ai dashboard -output`).
3. **Holistic 4-Tab View:** Integrates DORA metrics, the 16-skill visual pipeline stepper, the tabular delivery history from `INDEX.md`, and governance pillars in one view.

---

### D-32 — Official Packaging and Distribution as an Antigravity Plugin (DEL-023)

Turning the toolkit into a first-class native extension in the Antigravity ecosystem:
1. **Unified Declarative Bundle:** Official distribution in `plugin/` containing `plugin.json` (Antigravity schema), integrated MCP server (`mcp_config.json`), lifecycle hooks (`hooks.json`), consolidated rules (`rules/AGENTS.md`), and the full catalog of 16 specialized skills.
2. **One-Command Deterministic Install:** CLI subcommand `pipeline-ai plugin install` for automated, idempotent installation into the user plugins directory (`~/.gemini/config/plugins/pipeline-ai`).
3. **Structural Validation and Fuzzing:** `pipeline-ai plugin verify` utility and manifest parser hardened with continuous fuzz testing.

---

## 12. Architectural Consolidation of v0.9.0 and v0.10.0 (Semantic Sensing and Calibrated Decisions with Jev)

### D-33 — Semantic Sensing and Calibrated Decisions with Jev (DEL-025)

Integrating deterministic semantic sensing into the pipeline via `internal/sensor/semantic`:
1. **"System One" Models and Typed Calibrated Decisions:** Uses "System One" models (Jev) for typed, calibrated classification (`NoulDecision`, `ChoiceDecision`, `ScoreDecision`), replacing stochastic free-text generation with fast inferences backed by calibrated confidence scores and configurable thresholds.
2. **Strict Preservation of Architectural Invariants:**
   - Pure Go 1.24+ implementation using only the standard library (`net/http`, `encoding/json`, `context`, etc.).
   - Zero external dependencies added to `go.mod`.
   - Graceful fail-closed policy: unconfigured clients, unavailable endpoints, or inferences below threshold fail safely (`ErrInsufficientConfidence`, `ErrUnauthorized`, `ErrServerFailure`).
3. **Security Hardening and Resilience:**
   - Credential protection (SEC-01): automatic sanitization and redaction of API keys in error messages (`[REDACTED]`).
   - DoS and memory-exhaustion mitigation (SEC-02): strict HTTP payload read limit via `io.LimitReader` with `MaxBodyBytes` (default 10MB), returning `ErrResponseTooLarge`.
   - Continuous fuzz testing (`FuzzParseNoulResponse`): guarantees panic immunity against malformed payloads or random JSON inputs.

---

### D-34 — Operational Integration of Jev via CLI and MCP Protocol (DEL-026)

Exposing calibrated semantic sensing both to human developers via CLI and to autonomous agents via MCP:
1. **CLI Subcommand `pipeline-ai eval`:**
   - Runs semantic queries via declarative flags (`-state`, `-question`, `-threshold`, `-endpoint`, `-api-key`, `-timeout`, `-json`).
   - Polymorphic state input: accepts an existing file path on disk, an inline string, or transparent piping/redirection via `stdin`.
   - Compact human-readable output by default (`Decision: PASSED/FAILED`, `Confidence: X%`, `Reason`) or structured JSON (`-json`).
2. **MCP Tool `pipeline_eval_semantic`:**
   - Registered on the native MCP server (`internal/mcp/server.go`) with a typed schema (`state`, `question`, `threshold`, `endpoint`, `api_key`, `timeout_seconds`).
   - Allows agents (Antigravity, Claude Desktop, Cursor) to delegate calibrated binary decisions directly to the semantic sensor over JSON-RPC 2.0.
   - Graceful fail-closed resilience: if the sensor is unconfigured, returns an instructive message without breaking the agent orchestration loop.
3. **Security Safeguards and Operational Resilience:**
   - **SEC-01 (Token Redaction):** Mandatory redaction of tokens and API keys (`api_key` or `PIPELINE_AI_SEMANTIC_API_KEY`) in CLI errors, logs, stdout/stderr, and MCP error responses (`[REDACTED]`).
   - **SEC-02 (DoS Mitigation / 512KB Cap):** Maximum `state` size (file, inline string, or `stdin`) is capped at 512KB (524,288 bytes). Larger inputs are deterministically rejected with an explicit error before any network transmission.
   - **SEC-03 (Mandatory Timeout):** Requests enforce a strict deadline via `context.WithTimeout` (configurable, 10s default), canceling sockets and preventing hung processes or agents.

---

### D-35 — Multiple-Choice Decisions (`EvalChoice`), Continuous Scoring (`EvalScore`), and Semantic Telemetry (DEL-029)

Expanding the semantic sensor (`internal/sensor/semantic`), CLI (`pipeline-ai eval`), MCP server (`pipeline_eval_semantic`), and telemetry engine (`internal/metrics`):
1. **Multiple-Choice Routing (`EvalChoice` — `/v1/choice`):**
   - Validates that input contains at least 2 non-empty options (`choices`) and a `threshold` in `[0.0, 1.0]`.
   - **SEC-01 (Anti-Hallucination):** Strictly verifies that the returned choice (`ChoiceDecision.Choice`) belongs to the exact provided `choices` set; otherwise fails closed with `ErrInvalidChoice`.
   - Verifies `Confidence >= threshold`, returning `ErrInsufficientConfidence` when below threshold.
2. **Calibrated Continuous Scoring (`EvalScore` — `/v1/score`):**
   - Supports configurable `max_score` (default `1.0`) and normalized `threshold` in `[0.0, 1.0]`.
   - **SEC-02 (Bounds and Normalized Calibration):** Rejects `NaN`, `+Inf`, `-Inf`, and values outside `[0.0, max_score]` with `ErrInvalidScore`. Validates BOTH `Confidence >= threshold` AND normalized score `(Score / MaxScore) >= threshold`, returning `ErrInsufficientConfidence` if either misses the threshold.
3. **CLI and MCP Unification:**
   - `pipeline-ai eval` extended with `-mode noul|choice|score` (default `"noul"`), `-choices "a,b,c"`, and `-max-score 10.0`.
   - `pipeline_eval_semantic` extended with `mode`, `choices` (`[]string`), and `max_score` (`float64`), preserving full backward compatibility.
4. **Semantic Telemetry (`internal/metrics`):**
   - Added `SemanticEvalEvent` to `TelemetryStore` and `SemanticSummary` aggregation to `DORAMetrics` (total evaluations, approval rate, average confidence, and count per mode) while keeping all 4 DORA metrics intact.

---

### D-36 — Jev Semantic Telemetry Panel in Generative UI Dashboard and CLI Metrics (DEL-032)

Visual and analytical integration of semantic telemetry (`SemanticSummary`) into the interactive HTML cockpit (`internal/dashboard`) and CLI (`pipeline-ai metrics summary`):
1. **Unified Aggregation in `DORAMetrics` (`internal/metrics`):**
   - The `Semantic SemanticSummary` (`json:"semantic"`) field in `DORAMetrics` consolidates `TotalEvals`, `ApprovedRate` (`0.0..1.0`), `AvgConfidence` (`0.0..1.0`), and `ByMode` (`map[string]int`) deterministically computed in `CalculateDORA` over the `EventSemanticEval` event window.
   - In `MetricsData` (persisted state), `SemanticEvals []SemanticEvalEvent` coexists transparently with `Events []Event`, preserving compatibility with all existing clients.
2. **Visual Panel on Tab 1 of the Generative UI Dashboard (`internal/dashboard`):**
   - Added the **"Calibrated Semantic Sensor (System 1 / Jev)"** section to Tab 1 (`tab-dora`) with 4 responsive cards:
     - **Total Evaluations (`total_evals`)**: volume of calibrated Jev inferences in the window.
     - **Approval Rate (`approved_rate`)**: formatted percentage (`mul100`) of decisions exceeding the threshold.
     - **Average Confidence (`avg_confidence`)**: mean response calibration percentage.
     - **Mode Breakdown (`by_mode`)**: split across `noul`, `choice`, and `score` via the safe `modeCount` helper.
   - Rendered exclusively with stdlib `html/template` with native XSS auto-escaping.
3. **CLI Output (`pipeline-ai metrics summary`):**
   - Automatically renders the `Semantic Sensor (Jev):` block in text mode when `TotalEvals > 0` and includes the `"semantic"` object in structured `-json` output.

---

### D-37 — Automatic Pipeline Runner (`EventGate`), Delivery Close, and Inferred MTTR in DORA Metrics (DEL-033)

Closing the passive observability loop across all 4 DORA metrics (`internal/metrics` and `cmd/pipeline-ai`):
1. **Automatic Recording on Delivery Close (`RecordDeliveryClose`):**
   - When running `pipeline-ai delivery close`, the CLI reads the active delivery (`.pipeline-state/active-delivery.json`) before deleting it and calls `metrics.RecordDeliveryClose(rootDir, active.DeliveryID, active.CreatedAt, time.Now().UTC(), true)`.
   - If prior `pipeline-ai run` executions logged `EventGate` events with `Success: false` for the same delivery, `FailedGateCount` is populated automatically on `DeliveryMetric`.
2. **Automatic Fallback via `EventGate` in `CalculateDORA`:**
   - For deliveries validated through `pipeline-ai run` without an explicit `data.Deliveries` record, `CalculateDORA` groups `EventGate` events by `DeliveryID` (within the time window) and synthesizes virtual `DeliveryMetric` records with `LeadTime`, `Success`, and `FailedGateCount`, ensuring `DeploymentFrequency`, `LeadTimeForChanges`, and `ChangeFailureRate` reflect 100% of actual pipeline activity.
3. **Automatic MTTR Calculation (`TimeToRestore` and `RestoresTotal`) from Gate Recoveries:**
   - Beyond explicit `EventRestore` events, `CalculateDORA` chronologically inspects each delivery's `EventGate` sequence: when a gate fails (`Success: false`) and later passes (`Success: true`), the interval `e.Timestamp.Sub(failStart)` is automatically counted toward MTTR (`TimeToRestore` and `RestoresTotal`).

---

## 13. Architectural Consolidation of v0.11.0 (Anti-Overengineering Governance: Decision Ladder, Debt Ledger, and YAGNI Preset)

### D-38 — Decision Ladder, Deterministic Debt Ledger (`internal/debt`), and YAGNI Semantic Preset (DEL-034 / DEL-035)

Preventing accidental complexity (over-engineering) and deterministically tracking deliberate engineering shortcuts:
1. **Decision Ladder in Core Skills:**
   - Embedded in `architecture-guardrails`, `dev-implementation`, and `code-reviewer` (`.agents/skills/`, `scaffold` templates, and `plugin/skills/`): `1. YAGNI → 2. Reuse in repo → 3. Stdlib → 4. Existing dependency → 5. Minimal new code`.
2. **Deterministic Deliberate Shortcut Tracker (`internal/debt`):**
   - Standardized annotation `// shortcut: <limit> | upgrade: <trigger>` parsed by `debt.ParseComment` (pure Go with no ReDoS-prone regexes, validated by `FuzzParseComment`) and inventoried by `debt.ScanDir`.
   - Exposed via CLI subcommand `pipeline-ai debt [-dir] [-json]`, MCP tool `pipeline_list_debt`, and rendered automatically in the "Deliberate Shortcuts (Debt Ledger)" section of the Generative UI Dashboard (`internal/dashboard`).
3. **YAGNI Semantic Preset in Jev Sensor (`internal/sensor/semantic`):**
   - `semantic.ResolvePreset` supports `-preset yagni` (plus aliases `minimalism` and `ponytail`) in `pipeline-ai eval` and the `preset` parameter of `pipeline_eval_semantic`.

---

## 14. Dual-Audience CLI Design: Bounded Output and Context Efficiency

### D-39 — Bounded Output, Smart Test Filtering, and Partial-Result Metadata in Sensor and Runner (DEL-037)

Optimizing dual-audience ergonomics (human developers and AI agents) in quality sensors and the runner:
1. **Dual-Audience Motivation (Humans and AI Agents):**
   - In projects with hundreds of tests, `go test -v ./...` emits tens of kilobytes of `=== RUN` / `--- PASS` logs, polluting LLM context windows and overflowing tool buffers.
2. **Smart Test Filtering and Partial-Result Metadata (`internal/sensor`):**
   - `BoundTestOutput` automatically filters passing test blocks (`--- PASS` / `--- SKIP`) when `VerboseOutput: false`, preserving full failure blocks (`--- FAIL`), package summaries, and compile errors while extracting the deterministic `failed_tests` list and populating `truncated`, `total_bytes`, and `omitted_bytes` on `CheckResult`.
3. **UTF-8-Safe Truncation and Fuzz Testing:**
   - `BoundOutput` and `BoundTestOutput` enforce `DefaultMaxOutputBytes = 8192` (8 KB, configurable via `-max-output-bytes` on CLI `sensor`/`run` and `max_output_bytes` on MCP tools `pipeline_run_sensors`/`pipeline_run_pipeline`), stepping back to a valid rune boundary (`utf8.RuneStart`), verified by `FuzzBoundTestOutput` across 789k+ executions.

---

### D-40 — Agent Mode, TTY Detection, Non-Interactive Hardening, and Full JSON Coverage (DEL-038)

Standardizing non-interactive, structured behavior for AI orchestrators and subagents without hurting human ergonomics:
1. **Context:**
   - Modern dual-audience CLIs (humans and AI agents) risk hanging autonomous agent processes when waiting for interactive `stdin` without an attached TTY, or forcing fragile string parsing when subcommands lack `-json` output.
2. **Decision:**
   - **Global Agent Mode (`-agent` / `-no-agent` and Environment Variables):**
     - Added global flags `-agent` and `-no-agent` plus explicit environment variables `PIPELINE_AGENT_MODE=1` and `AI_AGENT=1` in `cmd/pipeline-ai/main.go`. When active, Agent Mode automatically enables structured JSON output and strictly non-interactive mode across all CLI subcommands.
   - **Terminal Detection via `isTTY` (`os.ModeCharDevice`):**
     - Implemented `isTTY` checking whether the file descriptor has `ModeCharDevice`. When `stdin` is not a TTY and the CLI is not explicitly interactive, blocking prompts are disarmed.
   - **Non-Interactive Hardening in `init`:**
     - Added `-non-interactive` and `-json` flags to `pipeline-ai init`. In non-interactive or `-json` mode, if required `-name` is missing, the command fails immediately (exit code 1) with structured JSON containing an actionable `"hint"` (explaining `-name <name>`) instead of hanging on `stdin`. When `-name` is provided in non-interactive/agent mode, safe defaults (`desktop`, `PostgreSQL`) are applied automatically without blocking.
   - **Full JSON Coverage (100% of Subcommands):**
     - Extended `-json` support to all remaining subcommands: `version`, `delivery status`, `module list`, `plugin verify`, `plugin install`, `sync`, and `init`.
3. **Rejected alternatives:**
   - Detecting generic IDE environment variables (like `TERM_PROGRAM=vscode`) to auto-enable JSON: rejected because human developers use VS Code/Cursor integrated terminals and expect readable text by default, and it would break CLI integration tests asserting human-formatted output.

---

## 15. Multi-Tier Orchestration and Native Gemini Semantic Provider (v0.12.0)

### D-41 — Thinking Tier Matrix (`model_routing`) and Native Gemini Hydrogen Semantic Provider (DEL-039)

1. **Context:**
   - Running every pipeline skill on a single reasoning tier wastes quota and latency on mechanical stages (`docs-update`, `git-delivery`), while relying exclusively on an external proprietary endpoint (`JEV_ENDPOINT`) for `pipeline-ai eval` prevents direct use of native models with `responseSchema` and `thinkingConfig`.

2. **Decision:**
   - **Thinking Tier Matrix (`model_routing` in `.pipeline-ai.json` and MCP `pipeline://catalog`):**
     - Added `model_routing` to `config.Config` (`.pipeline-ai.json`) with `DefaultModelRouting()` and `ResolveSkillModel(skill)`, distributing skills across `gemini-4-hydrogen-low` (mechanical: `docs-update`, `git-delivery`, `release-ops`), `gemini-4-hydrogen-medium` (execution/triage: `pm-triage`, `test-writer`, `dev-implementation`, `data-model`, `context-loader`, `qa-validation`), and `gemini-4-hydrogen-high` (review/architecture/security: `architecture-guardrails`, `code-reviewer`, `migration-reviewer`, `query-performance`, `security-review`, `supply-chain-review`, `agent-auditor`).
     - Exposed deterministic per-skill routing in the MCP `pipeline://catalog` resource.
   - **Native `"gemini"` Provider in `internal/sensor/semantic`:**
     - Implemented the native `"gemini"` provider in `internal/sensor/semantic` (100% Go stdlib `net/http`) using `generateContent` with `responseMimeType: "application/json"`, strict per-mode `responseSchema` (`noul`, `choice`, `score`), `thinkingConfig.thinkingLevel` (default `"low"`), and authentication exclusively via the `x-goog-api-key` header (never in the URL), preserving SEC-01, SEC-02, and SEC-03.
     - Added `-provider gemini`, `-model gemini-4-hydrogen-low`, `-thinking-level low`, and `GEMINI_API_KEY` support to `pipeline-ai eval`.
     - Added `provider`, `model`, and `thinking_level` parameters to MCP tool `pipeline_eval_semantic`.

3. **Rejected alternatives:**
   - Adding the external official SDK (`google.golang.org/genai`) to `go.mod`: rejected under the zero-external-dependencies CLI invariant, keeping pure stdlib `net/http`.
   - Passing the API key as a `?key=` URL query parameter: rejected due to leakage risk in `net/url` errors and logs.

---

## 16. Runtime Schema Discovery and Introspection

### D-42 — Declarative Catalog and Introspection via `schema` / `--schema` (DEL-040)

1. **Context:**
   - AI agents invoking unfamiliar or updated CLIs frequently waste turns doing trial-and-error against free-text `--help` output.

2. **Decision:**
   - Expose a pure-Go declarative catalog (`cmd/pipeline-ai/schema.go`) via the `pipeline-ai schema [command]` subcommand or global `-schema` / `--schema` flag (intercepted before execution to guarantee zero side effects), returning JSON with `global_flags`, `env_vars`, `commands`, `flags` (type, default, required, enum), and `output_schema`.

3. **Rejected alternatives:**
   - Generating schemas via runtime reflection over scattered `flag.FlagSet` instances: rejected because it omits enums, environment variables, and JSON `output_schema`.

---

## 17. Helpful Errors with Actionable Hints & Guided Recovery

### D-43 — Structured Errors with `cause`, `hint`, `fix_command`, and Command Suggestions (DEL-041)

1. **Context:**
   - Generic errors without context or recovery guidance force humans and AI agents into repeated retries or manual documentation lookups.

2. **Decision:**
   - Standardize error responses in the CLI (`writeCLIError` + Levenshtein-based `suggestCommand`) and MCP server (`sendToolError`) with diagnostic `cause`, actionable `hint`, and exact `fix_command`, preserving backward-compatible prefixes and fields (`ERROR:`, `configured: false`).

3. **Rejected alternatives:**
   - Changing legacy error string formats without backward compatibility: rejected to avoid breaking existing scripts and tests.

---

## 18. End-to-End Integration of the Gemini 4 Hydrogen Cycle

### D-44 — Per-Tier Telemetry, Advisory Semantic Gate in Runner, and `pipeline://routing` (DEL-043)

1. **Context:**
   - Keeping the Gemini Hydrogen provider and `ModelRouting` isolated inside `eval` does not close the continuous governance loop or provide cost/latency visibility per tier or structured routing queries for the orchestrator.

2. **Decision:**
   - **(1) Per-Provider and Per-Model Telemetry (`internal/metrics`):** Extended `internal/metrics` with `RecordSemanticEvalWithProvider` and `SemanticSummary.ByProvider`/`ByModel` (with `omitempty` for full backward compatibility with existing history).
   - **(2) Advisory Semantic Gate in Runner (`internal/runner`):** Integrated the optional 4th stage `-semantic-gate` in `internal/runner` as an advisory gate using the `yagni` preset (`StatusSkip` when credentials are not configured, `StatusPass`/`StatusWarn` on execution, applying `redactSecrets` to error messages).
   - **(3) MCP Resource `pipeline://routing` (`internal/mcp`):** Exposed the `pipeline://routing` MCP resource in JSON with the resolved Thinking Tier Matrix (`model_routing`).

3. **Rejected alternatives:**
   - Making the semantic gate blocking (`StatusFail`) by default in `runner`: rejected to preserve pipeline determinism during network/API flakiness or when no API key is configured.

---

## 19. Native Supply Chain Sensor (`govulncheck`)

### D-45 — Native Supply Chain Sensor (`govulncheck`) with `StatusSkip` and `Bounded Output` (DEL-045)

1. **Context:**
   - `govulncheck ./...` was previously a mandatory gate only in `Taskfile.yml` / CI, lacking structured integration in sensors (`pipeline-ai sensor`), `runner` (`pipeline-ai run`), and MCP tools.

2. **Decision:**
   - Integrate the 4th sensor `"vuln"` in `internal/sensor` (opt-in via `-vuln` in CLI and `include_vuln` in MCP) with `BoundOutput` applied to output, graceful `StatusSkip` when `govulncheck` is not installed locally, and injectable `VulnBinary` for deterministic offline testing in 100% Go stdlib.

3. **Rejected alternatives:**
   - Making `govulncheck` blocking without opt-in in offline environments: rejected to avoid breaking local runs without Go vulnerability database access or the installed binary.

---

## 20. Interactive Guide as Living Documentation

### D-46 — Mandatory Interactive Guide Updates (`docs/interactive/index.html`) for Features and Articles

1. **Context:**
   - The Interactive Guide published on GitHub Pages (`docs/interactive/index.html`) translates real pain points and `pipeline-ai`'s architecture into visual step-by-step lessons linked to technical articles in `docs-ai/articles/`. Without an explicit pipeline rule, new features and articles drift out of sync with the guide over time.

2. **Decision:**
   - Mandate in the `docs-update` skill procedure (`.agents/skills/docs-update/SKILL.md` and `plugin/skills/docs-update/SKILL.md`) that every delivery introducing a notable user/agent-facing feature (article- or demo-worthy) or publishing a new article in `docs-ai/articles/` must update `docs/interactive/index.html` (`LESSONS` and `LESSON_ARTICLES`).

3. **Rejected alternatives:**
   - Leaving interactive guide updates as ad-hoc manual tasks: rejected because it causes drift between code/articles and the public GitHub Pages experience.

---

## 21. Safe Read-Only Preview (`-dry-run`)

### D-47 — Read-Only `-dry-run` Mode with JSON Preview (`init`, `sync`, `plugin install`) (DEL-048)

1. **Context:**
   - AI agents and CI pipelines need to estimate the filesystem impact of write-heavy commands before running them, avoiding unexpected overwrites or unwanted directory creation.

2. **Decision:**
   - Implement purely read-only `scaffold.PlanInit`, `scaffold.PlanSync`, and `plugin.PlanInstallToDir` functions returning `PlanResult` (`dry_run: true`, sorted `entries` with `action: "create" | "overwrite"`, `total`), exposed via `-dry-run` on `init`, `sync`, and `plugin install` (and registered in `cmd/pipeline-ai/schema.go`), guaranteeing zero writes and zero directory creation on disk.

3. **Rejected alternatives:**
   - Writing to a temporary directory and diffing: rejected as slower and unnecessary when templates are already known in memory/fs.

---

## 22. Supply-Chain Automation & Semantic Telemetry Breakdown (v0.13.0)

### D-48 — Automatic Supply-Chain Vulnerability Trigger in Runner & Provider/Model Semantic Breakdown (DEL-050 / DEL-051)

1. **Context:**
   - After introducing the native `govulncheck` sensor (D-45) and per-provider/per-model semantic telemetry (D-44), two governance gaps remained: (a) `runner` only ran `govulncheck` when callers explicitly passed `-vuln` / `IncludeVuln: true`, allowing dependency changes in `go.mod`/`go.sum` to slip through standard `pipeline-ai run` invocations unverified; and (b) the Generative UI Dashboard rendered only aggregate `DORA.Semantic` counters without breaking down usage across providers (`ByProvider`) and models (`ByModel`).

2. **Decision:**
   - **Automatic `govulncheck` Trigger in `internal/runner` (`DEL-051`):**
     - Added pure-Go stdlib helper `hasGoModChanges(rootDir string) bool` using `exec.CommandContext` with a 5-second timeout, checking `git status --porcelain -- go.mod go.sum` first and falling back to `git diff --name-only main...HEAD -- go.mod go.sum`.
     - Whenever `opts.IncludeVuln` is `false` and `hasGoModChanges` detects dependency changes, `runner` automatically enables `IncludeVuln: true` in `sensor.RunWithOptions` and appends an explanatory note to the `sensor` step message, failing safely (`false`) outside Git repositories or on command timeout.
   - **Deterministic Provider & Model Breakdown Cards in `internal/dashboard` (`DEL-050`):**
     - Added `BreakdownItem` and deterministic `sortedBreakdown` (descending count with ascending alphabetical tie-breaker) in `internal/dashboard/dashboard.go` to render **Provider Distribution** (`DORA.Semantic.ByProvider`) and **Model Distribution** (`DORA.Semantic.ByModel`) cards with proportional bars, percentages, empty-map fallbacks, and native `html/template` XSS auto-escaping (verified by `TestRenderHTMLSemanticBreakdown` and `FuzzRenderHTML`).

3. **Rejected alternatives:**
   - Running `govulncheck` unconditionally on every `pipeline-ai run`: rejected because querying the Go vulnerability database on deliveries with zero dependency changes adds unnecessary latency and breaks offline local loops when `go.mod`/`go.sum` are untouched.
   - Iterating Go `map[string]int` directly inside dashboard templates: rejected because Go map iteration order is randomized, which would produce non-deterministic HTML snapshots and flaky visual diffs.

---

## 23. Autonomous Workflow Primitives & Multi-Profile Thinking Tiers (v0.14.0–v0.14.1)

### D-49 — Zero-Token Deterministic Hybrid Triage Classifier & Clarity Gate (DEL-053)

1. **Context:**
   - Relying solely on LLM inference inside `pm-triage` to classify request types, detect security-surface paths, recommend optional modules, assemble skill flows, and flag underspecified requests spent tokens and introduced variance on rules that can be evaluated deterministically in microseconds.

2. **Decision:**
   - Created pure Go stdlib package `internal/triage` (`Classify(in Input, cfg *config.Config) Result`) and exposed it via `pipeline-ai triage classify` (`-text`, `-paths`, `-labels`, `-dir`, `-json`) and `pipeline-ai schema triage`.
   - Deterministically classifies work type (`hotfix`, `fix`, `feat`, `refactor`, `docs`, `chore`, `unknown`), detects `RequireSecurity` and `SecurityReasons` against configured `security_surface_paths` and security keywords, recommends optional modules (`security-review`, `supply-chain-review`, `migration-reviewer`, `query-performance`, `release-ops`), builds `SuggestedSkills`, evaluates `ClarityGate` (`Clear`, `Warnings` flagging vague or underspecified requests), and sets `NeedsLLM = (Type == "unknown" || !ClarityGate.Clear)` so LLM escalation occurs only when genuine ambiguity exists.

3. **Rejected alternatives:**
   - Embedding an ML classifier or external NLP library in the binary: rejected to preserve the zero-external-dependencies invariant and keep triage instant, deterministic, and offline-capable.

---

### D-50 — PR Review Comments Resolver (`pipeline-ai pr comments`, `pr-resolver` Skill & stderr Isolation) (DEL-054 / DEL-060)

1. **Context:**
   - Post-PR review cycles scatter actionable feedback across issue comments, inline review threads, review summaries, and CI status checks, causing agents and developers to spend turns scraping GitHub manually. Furthermore, combining `stdout` and `stderr` when invoking `gh` CLI risked corrupting structured JSON payloads whenever `gh` emitted warnings or hints to `stderr`.

2. **Decision:**
   - **PR Collector & Deterministic Severity Classifier (`DEL-054`):** Implemented pure Go stdlib package `internal/pr` (`Collect`, injectable `CmdRunner`, `DefaultMaxBodyChars = 500`) backed by `gh` CLI, classifying feedback into `blocker`, `suggestion`, `question`, and `nitpick` while aggregating `failing_checks` and bounding comment bodies. Exposed via `pipeline-ai pr comments` (`-pr`, `-json`), `pipeline-ai schema pr`, and the dedicated `pr-resolver` skill (prioritizing `failing_checks > 0` and `blocker` items before suggestions/nitpicks).
   - **Strict `stdout`/`stderr` Isolation (`DEL-060`):** Refactored `defaultCmdRunner` in `internal/pr/pr.go` to separate `cmd.Stdout` and `cmd.Stderr` into distinct `bytes.Buffer` instances via `cmd.Run()`, returning only clean `stdout` on success while preserving `stderr` diagnostics on command failure.

3. **Rejected alternatives:**
   - Adding a GitHub REST/GraphQL Go SDK (`google/go-github`) and managing separate OAuth credentials: rejected because `gh` is already authenticated in developer and CI environments and shelling out directly via `os/exec` preserves zero external dependencies.
   - Auto-resolving GitHub review threads before local verification gates pass: rejected so every fix remains verified by `gofmt`/`go vet`/`go test` prior to replying to reviewers.

---

### D-51 — Per-Delivery `git worktree` Isolation (`delivery open -worktree` / `delivery close -remove-worktree`) (DEL-055)

1. **Context:**
   - Running parallel deliveries or autonomous agent sessions directly inside the primary repository checkout risks mixing uncommitted edits across tasks and complicates workspace cleanup once a delivery completes.

2. **Decision:**
   - Extended `state.ActiveDelivery` in `internal/state/state.go` with persisted `worktree_path` and `branch` fields and implemented `CreateWorktree`, `RemoveWorktree`, and `OpenWithWorktree` in `internal/state/worktree.go` invoking the `git` binary directly via `os/exec` (no shell, 15-second timeout, 100% Go stdlib).
   - Exposed opt-in isolation through `pipeline-ai delivery open -worktree`, explicit cleanup through `pipeline-ai delivery close -remove-worktree`, status reporting in `pipeline-ai delivery status`, and introspection in `pipeline-ai schema delivery`.

3. **Rejected alternatives:**
   - Automatically deleting worktrees on `delivery close` without an explicit flag: rejected to prevent accidental loss of unpushed commits or untracked artifacts.
   - Cloning separate full copies of the repository per delivery: rejected as slower and unnecessarily disk-heavy compared to native `git worktree` sharing the object store.

---

### D-52 — Lightweight File-Backed JSON Task Queue with Priority & Circuit Breaker (`internal/queue`) (DEL-056)

1. **Context:**
   - Autonomous multi-delivery workflows need a deterministic local backlog to coordinate pending tasks across sessions and prevent infinite retry loops on persistently failing tasks, without introducing a database daemon or CGO driver.

2. **Decision:**
   - Implemented pure Go stdlib package `internal/queue` persisting tasks atomically in `.pipeline-state/queue.json` (zero SQLite, zero external dependencies), with fixed kind priority (`resolve_pr > finalize > implement`) and FIFO tie-breaking by `CreatedAt`.
   - Added an automatic circuit breaker that transitions tasks from `pending`/`in_progress` to `blocked` once `Attempts` reaches `MaxAttempts` (`DefaultMaxAttempts = 3`), exposed via `pipeline-ai queue <add|next|done|fail|list>` (`-dir`, `-json`, `-claim`, `-max-attempts`, `-reason`) and registered in `pipeline-ai schema queue`.

3. **Rejected alternatives:**
   - Backing the queue with SQLite or an external message broker: rejected because a single-file atomic JSON store satisfies local agent throughput with zero CGO, zero external dependencies, and human-inspectable state.

---

### D-53 — Multi-Profile Thinking Tier Matrix (`routing_profile`: `hydrogen` / `neon` / `carbon`) (DEL-057)

1. **Context:**
   - The initial Thinking Tier Matrix (D-41) hardcoded a single model generation (`gemini-4-hydrogen-*`), preventing teams from switching between cost-optimized, balanced, and peak-reasoning Gemini 4 profiles without manually overriding every skill entry in `.pipeline-ai.json`.

2. **Decision:**
   - Added `RoutingProfile` (`routing_profile`, supporting `"hydrogen"`, `"neon"`, and `"carbon"`) and `ModelRoutingForProfile(profile)` in `internal/config/config.go`, keeping `"hydrogen"` as the backward-compatible default while allowing per-skill overrides in `model_routing` to take precedence inside `ResolveSkillModel(skill)`.
   - Added `pr-resolver` to the skill routing matrix across all profiles and exposed both `routing_profile` and the resolved routing table in the MCP `pipeline://routing` resource.

3. **Rejected alternatives:**
   - Replacing `hydrogen` defaults with `neon` or `carbon` as a breaking change: rejected so existing `.pipeline-ai.json` configurations keep deterministic routing behavior until explicitly opting into another profile.

---

## 24. Local Semantic Inference, Batch Evaluation & Multi-Platform Distribution (v0.15.0)

### D-54 — Native Local Kronk Provider (`/v1/decide`) & Multi-Preset Batch Semantic Evaluation (`EvalBatchNoul` / `-presets`) (DEL-061 / DEL-062)

1. **Context:**
   - Teams operating offline, under strict data-residency policies, or inside high-frequency CI loops need zero-cloud-egress semantic evaluation alongside `jev` and `gemini`. Additionally, running multiple boolean semantic presets (e.g., `yagni` and `minimalism`) against the same diff or state incurred redundant HTTP round-trips.

2. **Decision:**
   - **Native Local Kronk Provider (`DEL-061`):** Added `ProviderKronk = "kronk"` in `internal/sensor/semantic` (pure Go stdlib `net/http`) targeting `/v1/decide` (defaults: `http://localhost:11435/v1/decide`, model `chaoliangUNSW/Jev-Style-0.8B-Decision-v3-Q8_0`), supporting all three modes (`noul`, `choice`, `score`), optional `Authorization: Bearer` authentication, and env vars `KRONK_ENDPOINT`, `KRONK_MODEL`, and `KRONK_API_KEY` (hardened under `SEC-03` redaction in `DEL-066`). Exposed in `pipeline-ai eval -provider kronk`, `cmd/pipeline-ai/schema.go`, and MCP tool `pipeline_eval_semantic`.
   - **Multi-Preset Batch Evaluation (`DEL-062`):** Implemented `(*Client).EvalBatchNoul(ctx, state, questions, threshold)` sending all `questions` over the same `state` in a single HTTP request to `/v1/decide` when using `ProviderKronk`, with an ordered sequential fallback for `ProviderGemini` and `ProviderJev`, exposed via `-presets` (e.g., `-presets yagni,minimalism`) in `pipeline-ai eval` and `pipeline-ai schema eval`.

3. **Rejected alternatives:**
   - Requiring an external Ollama/OpenAI client SDK or spawning Python inference wrappers: rejected to preserve the pure-Go stdlib binary invariant and direct `/v1/decide` calibrated decision semantics.

---

### D-55 — Multi-Platform GoReleaser v2 Distribution, Hardened Release Workflow & Native `CLAUDE.md` Compatibility (DEL-063 / DEL-064)

1. **Context:**
   - Distributing `pipeline-ai` only via `go install` created friction for cross-platform users and CI consumers without a local Go toolchain, while automating GitHub Releases touches `.github/workflows/` (`security_surface_paths`) and requires fail-closed CI supply-chain controls. In parallel, Claude Code users expect a root `CLAUDE.md` entrypoint pointing to repository conventions.

2. **Decision:**
   - **GoReleaser v2 Multi-Platform Distribution & `CLAUDE.md` (`DEL-063`):** Added `.goreleaser.yaml` (`version: 2`, `CGO_ENABLED=0`, `linux`/`darwin`/`windows` × `amd64`/`arm64`, `-s -w` ldflags, `tar.gz` with `zip` override on Windows, `checksums.txt`). Added root `CLAUDE.md` and `internal/scaffold/templates/CLAUDE.md.tmpl` (referencing `[AGENTS.md](./AGENTS.md)` as the single source of truth) generated automatically by `pipeline-ai init`.
   - **Hardened Automated Release Workflow (`DEL-064`):** Added `.github/workflows/release.yml` triggered exclusively by stable SemVer tags (`v[0-9]+.[0-9]+.[0-9]+`) with two sequential jobs (`verify` running `gofmt`, `go mod verify`, `go vet`, `go test -race` → `release` via `needs: verify` running `goreleaser/goreleaser-action@v6`), enforcing `SEC-CI-01..04`: root `permissions: contents: read` with `contents: write` scoped solely to `release`, `persist-credentials: false`, `GITHUB_TOKEN` scoped strictly to the GoReleaser step, `concurrency` with `cancel-in-progress: false`, and zero untrusted `${{ ... }}` interpolation in `run:` blocks. Backed by a pure-Go stdlib static validator, 32 adversarial tests, GoReleaser coherence checks, and `FuzzValidateReleaseWorkflow` in `cmd/pipeline-ai/release_workflow_test.go`.

3. **Rejected alternatives:**
   - Triggering releases on `workflow_dispatch` or branch pushes with repo-wide `write-all` permissions: rejected due to credential-escalation and supply-chain compromise risks.
   - Duplicating full pipeline instructions inside `CLAUDE.md` and `GEMINI.md`: rejected to avoid drift; both delegate to `AGENTS.md`.

---

## 25. Canonical English Governance, Per-Agent RBAC & Tamper-Evident Audit Logging (v0.16.0)

### D-56 — Full Canonical English Migration with Backward-Compatible PT-BR Parsers & Automated Skill Parity (DEL-067 / DEL-068)

1. **Context:**
   - Although CLI subcommands, flags, MCP tool names, and `.pipeline-ai.json` keys were already in English, runtime diagnostics, protocol parsers, 17 skills, embedded scaffold templates, docs, diagrams, and the interactive guide were originally written in Brazilian Portuguese, limiting international adoption while accumulated drift had left `pr-resolver` missing from embedded templates and stale counts in documentation.

2. **Decision:**
   - **Canonical English Contracts with Legacy PT-BR Compatibility (`DEL-067`):** Migrated CLI output, Go runtime errors, MCP copy, HTML dashboard, interactive guide, all 17 skills and 3 rules, and core `docs-ai/` filenames (`DECISIONS.md`, `01-GLOBAL-INVARIANTS.md`, `03-MODULE-QUICK-MAP.md`, `PROJECT-CREATION-GUIDE.md`, `pipeline-flow.mmd`, `docs-ai/articles/` with legacy PT-BR articles archived under `docs-ai/articles/pt-br/`) to canonical English. Switched `internal/handoff` keys/JSON tags (`FROM`, `TO`, `STATUS: ok | blocked`, etc.) and `internal/report`/`internal/validate` headings (`# Context`, `# Scope`, `PASSED`/`FAILED`) to English while preserving backward-compatible PT-BR input/section aliases (and `pipeline://invariants` fallback to `01-INVARIANTES-GLOBAIS.md`) so immutable historical reports `DEL-001`..`DEL-066` continue to pass validation.
   - **Automated Byte-for-Byte Skill Parity & Docs Freshness (`DEL-067` / `DEL-068`):** Synchronized all 17 skills across `.agents/skills/`, `plugin/skills/`, and `internal/scaffold/templates/agents/skills/`, enforced permanently by `TestTemplatesAgentsSkillsParity` in `internal/scaffold/sync_test.go`, regenerated the 2x Retina English diagram `docs-ai/pipeline-ai.png`, and synced `README.md`, `AGENTS.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, and `docs-ai/PROJECT-CREATION-GUIDE.md`.

3. **Rejected alternatives:**
   - Rewriting historical delivery reports `DEL-001`..`DEL-066` into English: rejected because completed delivery reports are immutable audit artifacts; parser-level aliases preserve historical integrity without mutating history.

---

### D-57 — Deterministic Per-Agent File-Pattern RBAC (`agent_permissions`) with `O(P*N)` DP Glob Engine (DEL-069)

1. **Context:**
   - Binary `editor_agents` membership allowed any editor subagent (`dev-implementation`, `test-writer`, `docs-update`) to modify any non-immutable file in the repository, relying on prompt instructions rather than deterministic runtime enforcement to prevent `dev-implementation` from weakening TDD tests or `docs-update` from modifying `.go` files.

2. **Decision:**
   - **Schema & `O(P*N)` DP Glob Matcher (`internal/config/rbac.go`):** Added optional `agent_permissions` (`map[string]AgentPermission{Allow, Deny}`) to `.pipeline-ai.json` (100% backward-compatible when omitted) with strict load-time validation (`validateAgentPermissions`, `validateGlobPattern` rejecting `..`, absolute/Windows-drive paths, NUL bytes, degenerate dot-only patterns, and malformed `path.Match` syntax). Implemented `matchGlob` via `O(P*N)` dynamic programming over slash-normalized segments (supporting `*`, `?`, `[...]`, recursive `**`, and trailing `/` directory expansion to `/**`) immune to catastrophic regex backtracking (ReDoS).
   - **Zero-Trust Precedence & Path Hardening (`internal/hook/hook.go`, `internal/config/config.go`):** Enforced strict evaluation order across Antigravity and legacy hook protocols: `immutable_paths` > `agent_permissions.deny` > `agent_permissions.allow` > `protected_paths`/`editor_agents` > active delivery (strictly restricted to the `agent == ""` main session so active deliveries cannot elevate named non-editor agents). Hardened `resolveAgent` to fail closed on NUL bytes or conflicting `subagentId`/`agent_type`, anchored relative target paths, resolved dangling symlinks and parent canonicalization with `maxSymlinkHops = 40`, added RBAC rule reporting to `pipeline-ai doctor`, seeded defaults in scaffold templates (`api`, `cli`, `desktop`), and verified continuously with `FuzzCheckAgentWrite`.

3. **Rejected alternatives:**
   - Compiling user globs into Go `regexp` patterns or adding a third-party glob dependency (`doublestar`): rejected to avoid regex translation edge cases, preserve zero external dependencies, and guarantee linear/polynomial `O(P*N)` worst-case runtime.

---

### D-58 — Append-Only SHA-256 Hash-Chained JSONL `PreToolUse` Audit Log (`internal/audit` & `hook_audit`) (DEL-070)

1. **Context:**
   - Synchronous stderr block messages from `pipeline-ai hook` left no persistent, tamper-evident trail of unauthorized edit attempts, blocking teams from auditing agent behavior, spotting overly broad RBAC rules (false-positive candidates), or detecting whether an agent tampered with its own audit history.

2. **Decision:**
   - **Optional `hook_audit` Configuration (`internal/config/audit_config.go`):** Added `hook_audit` (`enabled` default `true`, `path` default `.pipeline-state/hook-audit.jsonl`, `log_allow` default `false` for low-noise deny-only defaults, `max_bytes` default `1 MiB`, `max_backups` default `3`) with fail-closed validation (`validateAuditLogPath`) and case-insensitive lexical + symlink-resolved `IsAuditLogPath` matching (covering active logs and rotated backups).
   - **Tamper-Evident `internal/audit` & Unconditional Self-Protection:** Implemented pure Go stdlib SHA-256 hash-chained JSONL logging (`ComputeHash`, `Append`, `ReadEntries`, `VerifyChain`, `SummarizeFile`) with `0750`/`0600` permissions, intermediate ancestor symlink refusal, bounded size rotation (fresh `GenesisHash` per rotated file), UTF-8-safe control-character stripping/truncation with zero file-content or secret leakage, and strict canonical verification (64 KiB line cap, symlink/non-regular refusal, blank-line/CR rejection, `DisallowUnknownFields`, and byte-exact canonical `json.Marshal` equality, fuzzed via `FuzzAuditVerifyAndParse`). Wired `cfg.IsAuditLogPath` unconditionally ahead of `IsImmutable`, RBAC, and active delivery in `hook.Run`, integrated `DORAMetrics.HookAudit`, and added `pipeline-ai metrics audit [-dir] [-json]` (exiting `1` on tamper).

3. **Rejected alternatives:**
   - Logging allowed edits by default or storing raw file diffs in the audit log: rejected to prevent unbounded log churn and eliminate secret/source-code leakage into telemetry files.
   - Allowing non-canonical JSON whitespace or blank lines during `VerifyChain`: rejected because permissive JSON parsers allow hidden field injection or formatting tampering to bypass integrity checks.

---

## 26. Zero-Trust Hook Hardening, Cross-Process Audit Resilience & CLI-to-MCP Parity (v0.17.0 & DEL-075)

### D-59 — `PreToolUse` Hook Hardening & Bypass Closure (Immutable Defaults, Asymmetric Case-Sensitivity, POSIX `<symlink>/..`, Target-Path Config Discovery & 14-Tool Surface) (DEL-072)

1. **Context:**
   - Deep adversarial auditing of `pipeline-ai hook` and `internal/config` surfaced six cross-platform bypass vectors: missing default `immutable_paths` for governance files and symlink-only immutability checks; case-sensitivity mismatches between macOS/Windows and Linux; premature lexical `filepath.Clean`/`Abs`/`Join` collapsing `<symlink>/..` before symlink expansion and `cwd`-only config discovery; symlink-loop fail-open on ungoverned/active-delivery sessions; a narrow edit tool surface missing `move_file` destinations, destructive ancestor directory operations, and legacy `ToolInput == nil` fail-closed handling; and no `doctor` check alerting when RBAC ran without immutable `.pipeline-ai.json`.

2. **Decision:**
   - **Governance Self-Immutability & Destructive Ancestor Guards (`SEC-01`):** Protected `.pipeline-ai.json`, `.agents/hooks.json`, and `.pipeline-state/active-delivery.json` by default in `immutable_paths` across root, scaffold templates (`api`, `cli`, `desktop`), and examples, enforcing dual lexical + symlink-resolved `IsImmutable` and destructive ancestor guards (`IsImmutableAncestor`, `IsProtectedAncestor`, `IsAuditLogAncestor`) for `delete_file`/`move_file`.
   - **Asymmetric Unicode Case-Sensitivity (`SEC-02`):** Unified Unicode `foldCase` (`ToLower(ToUpper(...))`) across `IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath`, and RBAC `deny` (failing closed on runtime error and rejecting inverted folded ranges such as `[A-_]` at load time), while deliberately keeping RBAC `allow` strictly case-sensitive so a test-only agent cannot create production-compiled files like `foo_TEST.go` on Linux (fuzzed via `FuzzCaseFoldedRBAC`).
   - **POSIX `<symlink>/..`, Target-Path Config Discovery & Fail-Closed Loop Cap (`SEC-03` / `SEC-04`):** Implemented POSIX left-to-right `resolveSymlinkAncestors` with `joinRawAbs` and strict `maxSymlinkHops = 40`, normalized `startDir` once via `filepath.Abs(start)`, discovered all applicable `.pipeline-ai.json` configs from `cwd`, target paths, and symlink targets via `loadApplicableConfigs` without cross-repo leakage, and enforced `ValidatePathResolution` fail-closed across all sessions.
   - **14-Tool Surface, Multi-Key Extraction & `doctor` Check (`SEC-05` / `SEC-06`):** Expanded `editTools` to all 14 case-insensitive edit tools with multi-key `filePaths()` extraction (28 Antigravity keys + 9 legacy `ToolInput` fields), removed legacy `ToolInput == nil` fail-open, enforced byte-for-byte `hooks.json` parity across `.agents/`, `plugin/`, and embedded scaffold templates, and wired `CheckGovernanceHardening` into `doctor.Collect`.

3. **Rejected alternatives:**
   - Making RBAC `allow` case-insensitive alongside `deny`: rejected because on case-sensitive Linux toolchains (`go build`), allowing `*_test.go` case-insensitively would let `test-writer` create `foo_TEST.go`, which Go compiles into production binaries rather than test binaries.

---

### D-60 — Cross-Process OS File Locking (`flock`/`LockFileEx`), Bounded Rotated Backup Verification & Dashboard `HookAudit` Panel (DEL-073)

1. **Context:**
   - `DEL-070` deliberately tracked an in-process-only mutex shortcut in `internal/audit/audit.go` via the Debt Ledger (`// shortcut: in-process mutex only | upgrade: add cross-process file lock if concurrent hook invocations contend`), leaving concurrent OS hook processes vulnerable to hash-chain forks and torn rotations, while `SummarizeFile` verified only the active log (ignoring rotated backups `.1..N` and parent/intermediate directory symlinks) and the HTML dashboard lacked visual hook-audit telemetry.

2. **Decision:**
   - **Pure-Go Cross-Process OS Locking & TOCTOU Refusal (`SEC-01` / `SEC-02`):** Implemented cross-process locking (`CGO_ENABLED=0`, zero external dependencies) on `<logPath>.lock` (`0600`) via `syscall.Flock` (`LOCK_EX`/`LOCK_SH`) in `internal/audit/lock_unix.go`, Win32 `kernel32.dll` `LockFileEx`/`UnlockFileEx` (with explicit `proc.Find()` validation) in `internal/audit/lock_windows.go`, and fallback stubs in `lock_other.go`, eliminating the Debt Ledger shortcut (`pipeline-ai debt` back to `0`). Hardened opens via `openNoFollow` (`O_NOFOLLOW|O_NONBLOCK` + post-open `IsRegular()`) to refuse symlinks and FIFOs without hanging, acquiring shared read locks on `SummarizeFile`/`SummarizeFileInRoot` with zero side-effect lockfile creation when absent.
   - **Root-Contained Symlink Refusal & Bounded Rotated Backup Verification (`SEC-03` / `SEC-04`):** Added `HasAuditFilesInRoot`, `SummarizeFileInRoot`, `verifyPathUnderRoot`, and `rejectSymlinkParentDir`, plus case-insensitive (`strings.EqualFold`) rotated backup discovery capped at `maxScannedBackups = 100`, flagging missing-active-with-backups or any corrupted backup as `ChainValid = false` and surfacing `Files Verified (active + rotated)` in `pipeline-ai metrics audit` and `metrics summary`.
   - **XSS-Safe Dashboard `PreToolUse Hook Audit Log` Panel (`SEC-05`):** Added the audit panel in Tab 1 (`#tab-dora`) of `internal/dashboard/dashboard.go` showing `VALID`/`TAMPERED` status, `FilesVerified`, counters, clamped breakdown percentages in `sortedBreakdown`, and false-positive candidates via Go `html/template` auto-escaping, continuously fuzzed by `FuzzRenderHTML`.

3. **Rejected alternatives:**
   - Importing `golang.org/x/sys` or a third-party file-locking library (`gofrs/flock`): rejected because Go stdlib `syscall.Flock` on Unix and `syscall.NewLazyDLL("kernel32.dll")` on Windows provide full cross-platform `CGO_ENABLED=0` locking with zero external dependencies.

---

### D-61 — CLI-to-MCP Parity Tools (`pipeline_triage_classify`, `pipeline_pr_comments`, `pipeline_queue`, `pipeline_metrics_audit`) with Root-Containment & Fail-Closed Hardening (DEL-075)

1. **Context:**
   - Four core governance workflows (`triage classify`, `pr comments`, `queue`, and `metrics audit`) were previously accessible only via CLI subcommands, forcing MCP-connected AI agents to shell out to the binary rather than calling typed JSON-RPC tools. Exposing directory-scoped, subprocess-invoking, and state-mutating operations over MCP requires strict root containment, pre-I/O symlink refusal, bounded argument validation, and credential redaction.

2. **Decision:**
   - **4 Native MCP Parity Tools (`tools/list`: 13 → 17):** Extended `internal/mcp/server.go` (preserving the public `NewServer(rootDir string) *Server` signature via an unexported `prRunner pr.CmdRunner` testability seam) with:
     - `pipeline_triage_classify` (`text`, `paths`, `labels`, `dir`) wrapping `triage.Classify`;
     - `pipeline_pr_comments` (`pr`, `dir`, `max_body_chars <= 4000`) wrapping `pr.Collect` with a 20-second timeout (`prCollectTimeout`) and `redactSecrets` covering `GH_TOKEN`, `GITHUB_TOKEN`, and `GH_ENTERPRISE_TOKEN`;
     - `pipeline_queue` (`action`: `add`/`next`/`done`/`fail`/`list`, `dir`, `id`, `title`, `kind`, `max_attempts`, `claim`, `reason`) wrapping `internal/queue`;
     - `pipeline_metrics_audit` (`dir`) wrapping `audit.SummarizeFileInRoot` with zero side-effect files and `IsError: !sum.ChainValid`.
   - **Fail-Closed Root-Containment & Payload Hardening (`SEC-01`..`SEC-05`):** Added `resolveContainedDir` (rejecting NUL bytes, Windows UNC `//`, non-absolute Windows drives, and escapes outside `canonicalRoot` via 40-hop `config.ResolvePath`), `loadContainedConfig` (root-bounded upward walk with pre-I/O `os.Lstat` refusal of symlinked or non-regular `.pipeline-ai.json`), `checkQueuePathSafety` (`os.Lstat` verification of `.pipeline-state` and `queue.json`), and strict typed argument validators (`parseStringArg`, `parseIntArg`, `parseBoolArg`, `parseStringSliceArg` with `strings.Count(v, ",") >= maxItems` pre-split allocation guard, and `parseQueueIDArg`), verified by 1,618 lines of adversarial/parity tests and continuous fuzzing via `FuzzMCPParityTools`.

3. **Rejected alternatives:**
   - Invoking the `pipeline-ai` CLI binary as a subprocess from MCP tool handlers: rejected because in-process Go package calls preserve typed error semantics, strict root containment, deterministic unit/fuzz testability, and zero extra process-spawning overhead.
   - Letting `loadContainedConfig` delegate directly to `config.Load` without pre-I/O `os.Lstat`: rejected because an untrusted symlinked `.pipeline-ai.json` inside `Server.RootDir` could exfiltrate or load policy from outside the repository boundary.
