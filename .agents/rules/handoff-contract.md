# Handoff Contract

Between any two pipeline stages, context handoff follows this block:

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

## Rules

1. **`CONFIRMED` requires evidence.** File path, executed command, or real output. "Checked and looks good" is not acceptable evidence.
2. **An empty `ASSUMPTIONS` field must be accurate.** If ambiguity existed and the field is left empty or marked `none`, it is classified as `DRIFT`.
3. **`SIGNALS` determine routing.** `SECURITY: yes` mandates running `security-review` before QA. `SUPPLY_CHAIN: yes` mandates `supply-chain-review`. The other two activate optional modules when enabled in the project.
4. **`SECURITY_REQUIREMENTS` is mandatory when `SECURITY: yes`.** Whenever a request touches the security surface (`SECURITY: yes`), `architecture-guardrails` must list numbered security safeguards and adversarial test criteria in the pre-implementation phase to guide negative tests in `test-writer` and cross-auditing in `security-review`.
5. **`STATUS: blocked` halts the flow.** `NEXT` becomes whoever can unblock the issue, and `REASON` explains what is missing.
6. **A handoff does not repeat previous ones.** It carries what the receiver needs, not the entire history.
7. **Continuous Transition when OK.** Whenever a handoff is emitted with `STATUS: ok`, the orchestrator advances directly to the next stage (`NEXT`) without asking the user for intermediate manual confirmation, running end-to-end until a Pull Request is opened or a legitimate block occurs.
