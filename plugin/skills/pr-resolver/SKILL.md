---
name: pr-resolver
description: >-
  Collects unresolved review comments and failing checks from a Pull Request via
  pipeline-ai pr comments -json, classifies blockers/suggestions/nitpicks, and guides
  fixes and reviewer replies.
---

# PR Resolver

## Mission

Collect unresolved comments and failing checks from an open Pull Request, prioritize blockers and CI failures, apply fixes within mandatory gates, and reply to reviewers while preserving delivery traceability.

## Input

Branch of an open Pull Request (or explicit PR number) with pending review comments or failing checks.

## Procedure

1. **Collect PR comments and checks:**
   - Run `pipeline-ai pr comments -json` (for the current branch's PR) or `pipeline-ai pr comments -pr <num> -json` (for a specific PR).
2. **Prioritize resolution:**
   - Address `failing_checks > 0` first (CI and mandatory check failures).
   - Next, prioritize comments with `severity: "blocker"` (bugs, security vulnerabilities, or CI bot findings).
   - Finally, evaluate `suggestion` and `nitpick` items, applying what fits within scope and explaining any declined suggestions.
3. **Apply fixes and run mandatory gates:**
   - Implement the required fixes without drifting outside the PR scope.
   - Run all mandatory gates before committing:
     - `gofmt -l .` (empty output)
     - `go build ./...`
     - `go vet ./...`
     - `go test ./...`
4. **Commit, push, and reply to reviewers:**
   - Commit following project standards with prefix `fix(<scope>): <summary> [<task_code>]`.
   - Push to the PR branch (`git push`).
   - Reply to each addressed PR comment with the commit hash or technical rationale.
5. **Emit the handoff contract:**
   - Finish by emitting the standard handoff block summarizing resolved comments, fixed checks, and gate evidence.

## What NOT to Do

- Do not ignore `failing_checks > 0` or comments with `severity: "blocker"`.
- Do not force push to the PR branch.
- Do not commit unless `gofmt`, `go build ./...`, `go vet ./...`, and `go test ./...` are green.
- Do not introduce changes outside the Pull Request scope.

## Mandatory Output

The canonical handoff contract block:

```text
FROM: pr-resolver
TO: <next-skill-or-none>
DELIVERY_ID: DEL-XXX
TASK_CODE: TASK-XXX
STATUS: ok | blocked
SCOPE: <summary>
FILES:
- path/to/file
CONFIRMED: <gate outputs, commit hashes, and resolved review comments>
ASSUMPTIONS: <assumptions or none>
RISKS: <risks or none>
SIGNALS:
  SECURITY: yes | no
  SUPPLY_CHAIN: yes | no
  MIGRATION: yes | no
  PERFORMANCE: yes | no
NEXT: <next-skill-or-none>
REASON: <why>
```
