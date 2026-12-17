# New Project Pattern Decisions

> Record of the architectural decisions that define this pattern, along with the rationale for each one.
> Every decision documented here was made explicitly. Nothing was inferred.
>
> **Status:** Active template baseline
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
direct justification for the gates described in Section 4.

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

### D-03 — Supported project formats
- **Desktop:** Go + Wails + React packaged in a single binary.
- **Web/API:** Separate Go API + React UI consuming that API.
- **CLI:** Pure Go command-line application without frontend dependencies.

**Consequence:** the module quick map and directory structure provide dedicated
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

### D-10 — Usage scope: personal and consulting
Single approver by default. Approval and escalation fields can be customized per
repository.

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

**Agents authorized to edit code:**
`dev-implementation`, `test-writer`, `docs-update`.

---

### D-12 — Git convention (Option A)
- **Branch:** `task/{code}` (or `feat/{name}`)
- **Commit:** `{type}({scope}): {summary} [{task_code}]`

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
| security-review | pr-resolver |
| supply-chain-review | |
| docs-update | |
| git-delivery | |

**Why security and supply-chain belong in the core:** in Go, both have a
deterministic command (`govulncheck`), making the cost of keeping them always
active low and the return high.

**Why persistence modules are optional:** they depend on the database, which
varies per project (D-09).

---

### D-16 — `supply-chain-review` agent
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

### D-19 — Automation scripts written in Go
The blocking hook and delivery validator are written in Go rather than bash.

**Decisive rationale:** the hook must parse JSON from stdin. In bash, that
requires `jq` or `python3` to be installed. In Go, it becomes a static binary
with zero host dependencies.

**Desired side effect:** the pattern is written in the same language it
standardizes, serving as the first customer of its own rules.

---

## 5. Distribution and Ecosystem Decisions

### D-20 — Native Antigravity Ecosystem Structure

- **Native structure:** `.agents/` (`hooks.json`, `rules/`, `skills/`) and root guidelines `AGENTS.md`, `GEMINI.md`, and `CLAUDE.md`.
- **Native skills:** 17 Antigravity skills (`SKILL.md` with YAML frontmatter `name` and `description`):
  - *Core (10):* `pm-triage`, `architecture-guardrails`, `test-writer`, `dev-implementation`, `code-reviewer`, `security-review`, `supply-chain-review`, `qa-validation`, `docs-update`, `git-delivery`.
  - *Optional / auxiliary (7):* `release-ops`, `data-model` (PostgreSQL, MongoDB, DynamoDB), `migration-reviewer`, `query-performance`, `context-loader`, `agent-auditor`, `pr-resolver`.
- **`PreToolUse` hook in Go:** `cmd/pipeline-hook` enforces protected paths via JSON protocol (`{"decision": "allow" | "deny", "reason": "..."}`).
- **Optional modules in Go (D-15):** `.pipeline-ai.json` tracks `enabled_modules ([]string)` validated against the official module catalog.
- **Protected surface:** `go.mod` and `go.sum` are included in `protected_paths` across all configuration templates.
- **Local branch protection:** `.githooks/pre-push` blocks direct pushes to `main`, ensuring every delivery enters via Pull Request.

### D-22 — Directory structure across project formats

**`desktop`** (Wails v3 generates `build/`, `frontend/`, `main.go`, `Taskfile.yml`, `go.mod`, `go.sum`; output in `bin/`):

```text
.agents/  .pipeline-ai.json  docs-ai/  bin/  build/
frontend/src/
internal/{app,domain,storage,config}/
main.go  Taskfile.yml  go.mod  go.sum
```

**`api`:**

```text
.agents/  .pipeline-ai.json  docs-ai/
cmd/api/main.go
internal/{http,domain,storage,config}/
frontend/src/
migrations/        (relational databases only)
Taskfile.yml  go.mod  go.sum
```

**`cli`:**

```text
.agents/  .pipeline-ai.json  docs-ai/
cmd/<app-name>/main.go
internal/{app,domain,storage,config}/
Taskfile.yml  go.mod  go.sum
```

**Deliberate choices:**
- `.github/workflows/` is a security surface: editing CI can disable the gates themselves.
- `Taskfile.yml` is a protected path: it is where the D-18 gates live.
- `build/` is a security surface on desktop: it contains Windows manifests that define execution privileges.
- `docs-ai/` stays **outside** `protected_paths`: the delivery flow writes reports continuously.
