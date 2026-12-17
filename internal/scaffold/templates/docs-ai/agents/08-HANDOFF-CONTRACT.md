# Handoff Contract

Every agent ends its turn with this block. Without it, the next agent has no
starting point and `agent-auditor` flags `SHALLOW_HANDOFF`.

Resolves backlog divergence #4: this is the sole valid version. Variants that
previously existed across skills, commands, and guides are retired.

## Format

```text
FROM: {agent-name}
TO: {next-agent}
DELIVERY_ID: {DEL-000}
TASK_CODE: {TASK-000}
STATUS: ok | blocked

SCOPE:
  - {bounded scope item for this stage}

SECURITY_REQUIREMENTS:
  - {explicit security requirements when SECURITY: yes; omit or leave empty otherwise}

CONFIRMED:
  - {what was verified in code, with file path or command output}

ASSUMPTIONS:
  - {what was assumed and not confirmed — empty only if nothing was assumed}

FILES:
  - {path} — {what changed}

RISKS:
  - {specific residual risk, not boilerplate}

SIGNALS:
  SECURITY: yes|no — {reason}
  SUPPLY_CHAIN: yes|no — {reason}
  MIGRATION: yes|no — {reason}
  PERFORMANCE: yes|no — {reason}

NEXT: {agent}
REASON: {why this agent and not another}
```

## Rules

1. **`CONFIRMED` requires evidence.** A file path, executed command, or actual
   output. "Checked and looks good" is not evidence.
2. **An empty `ASSUMPTIONS` block must be true.** If ambiguity existed and the
   field is left empty, it is flagged as `DRIFT`.
3. **`SIGNALS` drive routing.** `SECURITY: yes` mandates running
   `security-review` before QA (and requires `SECURITY_REQUIREMENTS` from
   `architecture-guardrails`). `SUPPLY_CHAIN: yes` mandates
   `supply-chain-review`. The other two activate optional modules when enabled
   in the project.
4. **`STATUS: blocked` halts the flow.** `NEXT` becomes whoever can unblock the
   issue, and `REASON` states what is missing.
5. **A handoff does not repeat the previous one.** It carries what the receiver
   needs, not the entire history.
