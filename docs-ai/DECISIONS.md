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
