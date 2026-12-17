# Continuous Orchestration and the Non-Interruption Principle

This document establishes the operational execution model of **pipeline-ai** in the Antigravity ecosystem.

---

## 1. Non-Interruption Principle

With AI, development efficiency depends on deterministic gates and automated verification—without overloading the human user with ceremonial confirmation pauses at every stage transition.

- **The main session acts as the Orchestrator:** Once a technical request starts (via `pm-triage` or an initial user command), the orchestrator drives the flow end-to-end by invoking subagents (`test-writer`, `dev-implementation`, etc.), passing context through the handoff contract, and verifying every toolchain gate.
- **Automatic Transition:** When a stage finishes with `STATUS: ok`, the orchestrator **MUST NOT** pause to ask for permission or check whether to proceed. It must immediately invoke the next stage specified in `NEXT`.
- **Human intervention happens by exception, never by routine.**

---

## 2. Exclusive Interruption Conditions

The orchestrator only pauses the autonomous pipeline and returns control to the user in three strict situations:

1. **Requirements Ambiguity or Design Decision:**
   - During `pm-triage` or `architecture-guardrails`, if there is serious scope ambiguity, conflicting business rules, or architectural trade-offs that require explicit human sign-off.
2. **`STATUS: blocked` at Any Gate:**
   - An invariant violation that the subagent cannot resolve.
   - Rejection or blocking findings in `code-reviewer` or `security-review`.
   - Unrecoverable compilation or test failure in `qa-validation`.
   - In this case, the orchestrator reports the blocking evidence and asks the user for intervention or a decision.
3. **Pull Request Created (`git-delivery`):**
   - The technical workflow completed successfully, artifacts passed `pipeline-validate`, and the Pull Request was opened on GitHub (`gh pr create`). Control returns to the user for review and merge.

---

## 3. Subagent Dispatch Protocol

1. The main session does not directly edit production files in `protected_paths`.
2. For each technical code stage:
   - Invoke the corresponding subagent (`invoke_subagent`).
   - Wait for completion notifications via platform reactive messaging (no manual polling).
   - Inspect the handoff block and `CONFIRMED` evidence.
   - If `STATUS: ok`, immediately dispatch the next skill.
