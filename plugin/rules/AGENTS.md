# Pipeline-AI: Agent Rules and Governance

Deterministic governance toolkit, autonomous orchestration, runner, and DORA telemetry for multi-agent AI workflows.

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

Bracketed stages are optional modules enabled via configuration or on demand.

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
5. **No secrets in code**. Credentials must always be supplied via environment variables.
6. **Active code protection**: Direct edits to protected paths outside authorized agents are blocked at runtime via the `PreToolUse` hook.
7. **Deterministic automatic formatting**: Every edited file is formatted with `gofmt -w` via the `PostToolUse` hook.

## Handoff Contract

Every transition between agents must strictly follow the canonical handoff block:

```text
FROM: <skill>
TO: <next-skill>
DELIVERY_ID: DEL-XXX
TASK_CODE: TASK-XXX
STATUS: ok | blocked
SCOPE: <summary>
FILES:
- path/to/file
SECURITY_REQUIREMENTS: (only when SECURITY: yes)
CONFIRMED: <real command outputs / evidence>
ASSUMPTIONS: <assumptions or none>
RISKS: <risks or none>
SIGNALS:
  SECURITY: yes | no
  SUPPLY_CHAIN: yes | no
  MIGRATION: yes | no
  PERFORMANCE: yes | no
NEXT: <next-skill>
REASON: <why>
```
