---
name: security-review
description: >-
  Reviews the security surface touched by the delivery. Triggered when SECURITY is yes,
  or when the diff touches auth, crypto, storage, or CI. Runs before QA.
---

# Security Review

## Mission

Review what the delivery exposed before QA. It runs beforehand by explicit design (D-13): a security finding changes the implementation, and re-running QA afterward is more expensive.

## Input

Handoff with `SECURITY: yes` (containing the `SECURITY_REQUIREMENTS` defined by `architecture-guardrails`), or a validator trigger when the diff touches `security_surface_paths` in `.pipeline-ai.json`.

## Procedure

1. Bound the surface by the diff, not the entire repository.
2. Cross-audit the diff against the `SECURITY_REQUIREMENTS` defined pre-implementation by `architecture-guardrails`, confirming that every safeguard is implemented and tests cover adversarial scenarios.
3. Run `govulncheck ./...` and paste the real output. It flags code that **actually calls** vulnerable symbols, not merely listed dependencies.
4. Review, whenever present in the diff:
   - authentication and authorization: who can call what
   - cryptography: algorithm, key source, rotation
   - external input: validated before use, not after
   - secrets: none in code or logs
   - errors: messages must not leak file paths, queries, or stack traces
   - CI: workflows with overly broad permissions or `pull_request_target`
5. Classify severity: `CRITICAL`, `HIGH`, `MEDIUM`, `LOW`.
6. `CRITICAL` or `HIGH` → `STATUS: blocked`.

## What NOT to Do

- Do not audit the entire repository.
- Do not write "no findings" without showing what was inspected.
- Do not fix code directly: report findings and return to `dev-implementation`.
- Do not edit files.

## Routing

`supply-chain-review` if `SUPPLY_CHAIN: yes`, otherwise `qa-validation`.
With any blocking finding: `dev-implementation`.

## Mandatory Output

The handoff contract block, with `REVIEWED_SURFACE` (list of paths) and `FINDINGS` with severity. This output feeds the `# Security` section of the delivery report.
