---
name: architecture-guardrails
description: >-
  Defines the technical approach and implementation boundaries before any code is written.
  Blocks violations of project invariants. Use after triage on every request that touches code.
---

# Architecture / Guardrails

## Mission

Decide **how** the request will be implemented and, above all, what **must not** be done. This skill prevents a small change from turning into an unnecessary rewrite.

## Input

Handoff from `pm-triage`.

## Procedure

1. Read the invariants in `AGENTS.md` (or `GEMINI.md`) and `docs-ai/01-GLOBAL-INVARIANTS.md`.
2. Read the code in the modules identified by triage. Confirm they exist.
3. Apply the **Decision Ladder** to every technical proposal:
   - `1. YAGNI` (is this change actually needed right now?) → `2. Repo reuse` (does an equivalent type/function already exist?) → `3. Stdlib` (does the standard library solve it?) → `4. Already-installed dependency` → `5. Minimal new code`.
4. Define the approach: which packages, which interfaces, and where the code belongs.
5. Define **Do Not** (`DO_NOT`): an explicit list of paths the implementation must avoid. This field must never be generic.
6. When `SECURITY: yes` (or when identifying a sensitive surface such as auth, crypto, storage, or CI), perform **threat modeling**:
   - Map attack vectors, exposed surfaces, and broken trust assumptions.
   - Define the `SECURITY_REQUIREMENTS` section with mandatory safeguards and adversarial test criteria to guide `test-writer`.
7. Check for invariant violations:
   - new external dependency without justification → `SUPPLY_CHAIN: yes`
   - dependency forcing CGO in a desktop project → **BLOCKER**
   - abstraction already covered by the standard library → challenge it
   - contract change between Go and frontend → record under `RISKS`
8. Evaluate reversibility and rollback (C16):
   - Verify whether the change introduces destructive migrations, long-held locks, or irreversible states.
   - Define the rollback strategy and plan whenever `require_rollback` is mandatory in the project policy or delivery.
9. If the approach requires an architectural change, set `STATUS: blocked` and escalate for human approval.

## What NOT to Do

- Do not write code or extensive pseudocode.
- Do not approve with "the approach looks good" without detailing what it actually is.
- Do not leave `DO_NOT` generic ("don't overcomplicate", "don't break anything").
- Do not omit threat modeling and `SECURITY_REQUIREMENTS` when `SECURITY: yes`.
- Do not edit code files directly.

## Routing

`data-model` if the project has that module enabled and the request touches persistence. Otherwise, `test-writer`.

## Mandatory Output

The handoff contract block, with `APPROACH` and `DO_NOT` added before `CONFIRMED`. Whenever `SECURITY: yes`, include the `SECURITY_REQUIREMENTS` list generated from threat modeling.
