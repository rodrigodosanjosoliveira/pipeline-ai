# pipeline-ai

Deterministic governance, multi-agent orchestration, MCP server, calibrated semantic sensing, and DORA telemetry toolkit in pure Go 1.24+.

**Format:** CLI / MCP Toolkit (Pure Go stdlib) · **State:** Local JSON (`.pipeline-state/`)

---

## How Work Happens Here

This project adopts the **pipeline-ai** pattern natively integrated with the **Antigravity** ecosystem. **In the main session, you act as the pipeline Orchestrator and do not edit code directly.** The `PreToolUse` lifecycle hook blocks edits to protected paths whenever the call does not originate from an authorized agent configured in `.pipeline-ai.json`.

With AI, the bottleneck in software development is not generating code—it is verifying it. Agents and skills exist so that every stage enforces a deterministic gate with verified evidence.

**Non-Interruption Principle:** Once a request starts, the orchestrator drives transitions between skills end-to-end without ceremonial confirmation pauses whenever the status is `ok`. Human intervention is only requested for critical business/design ambiguity, blocking failures (`STATUS: blocked`), or upon completion with an open Pull Request.

**Every technical request starts in the `pm-triage` skill.** Triage defines the scope and routes work to the next stages.

## Execution Flow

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

Bracketed stages are optional modules enabled via the `enabled_modules` field in `.pipeline-ai.json`.

## Mandatory Toolchain Gates

| Command | When | Purpose |
|---|---|---|
| `gofmt -l .` | every edit (automatic via `PostToolUse` hook) | Deterministic formatting without spending turns |
| `go build ./...` | dev | Project compilation check |
| `go vet ./...` | dev and CI | Standard library static analysis |
| `go test ./...` | dev, QA, and CI | Full test suite execution |
| `govulncheck ./...` | supply-chain-review and CI | Detection of called vulnerable symbols |
| `go test -fuzz=. -fuzztime=30s` | parsing, validation, and deserialization | Fuzzing always with an explicit `-fuzztime` |

## Invariants

1. **Go 1.24+**: The `tool` directive in `go.mod` is not supported by earlier versions.
2. **Tests with stdlib `testing`**, table-driven. Use `testify` only if the project explicitly opts in.
3. **No CGO** in desktop projects to preserve WSL2 -> Windows cross-compilation.
4. **External dependencies require justification**. The standard library covers most needs. Changes to `go.mod` trigger `supply-chain-review`.
5. **Pinned `wails3` version**. Betas change frequently; builds must remain reproducible across environments.
6. **No secrets in code**. Credentials must always be supplied via environment variables.

## Git & Pull Requests

- **Branch:** `task/{code}` (or `feat/{name}`)
- **Commit:** `{type}({scope}): {summary} [{task_code}]`
- **Submission:** Direct pushes to `main` are blocked by the local `pre-push` hook. Every delivery goes through a branch and Pull Request (`gh pr create`).
- **Post-Merge (Branch Hygiene):** Whenever a PR is merged remotely, sync `main`, prune remote references, and delete the merged local branch (`git checkout main && git pull origin main && git fetch --prune && git branch -d <branch>`).

## Delivery

Every delivery produces a report at `docs-ai/deliveries/{DELIVERY_ID}/report.md` and must be registered in `docs-ai/deliveries/INDEX.md`.

Before committing the delivery:

```bash
go tool pipeline-validate docs-ai/deliveries/{DELIVERY_ID}/report.md
```

The validator rejects the delivery if the diff touches the security surface (`security_surface_paths`) with `require_security` disabled, or if `git diff` fails (unless `--no-git` is passed).

## Antigravity Customizations Structure

```text
.agents/
├── hooks.json            # Lifecycle hooks (PreToolUse and PostToolUse)
├── rules/                # Contextual rules (invariants, handoff)
└── skills/               # Native pipeline skills (pm-triage, dev-implementation, etc.)
```

## Where Everything Else Lives

| File | Contents |
|---|---|
| `docs-ai/DECISIONS.md` | Why the pattern is designed the way it is |
| `docs-ai/01-GLOBAL-INVARIANTS.md` | Invariants specific to this project |
| `docs-ai/03-MODULE-QUICK-MAP.md` | Detailed map of modules |
| `.pipeline-ai.json` | Protected paths, editor agents, security surface, active modules |
