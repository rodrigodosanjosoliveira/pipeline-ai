---
name: docs-update
description: >-
  Updates affected documentation and builds the delivery report for validation.
  Use after qa-validation or release-ops, before git-delivery.
---

# Docs Update

## Mission

Keep documentation consistent with what changed and build the delivery report that `pipeline-validate` will verify before the task is completed.

## Input

All handoffs from the delivery.

## Procedure

1. Update only the documentation for modules touched by the diff:
   - `AGENTS.md` (or `GEMINI.md`): only if the structure or an invariant changed
   - `docs-ai/03-MODULE-QUICK-MAP.md`: if a module was added, removed, or changed responsibility
   - `docs/interactive/index.html`: **mandatory** whenever the delivery adds a user/agent-facing feature (suitable for an article/demo) or publishes a new article in `docs-ai/articles/`, updating `LESSONS` and `LESSON_ARTICLES` (see D-46)
   - docstrings of modified exported symbols
2. Build `docs-ai/deliveries/{DELIVERY_ID}/report.md` from the template (`docs-ai/deliveries/_template/report.md`).
3. Fill in the front matter. `require_security` reflects the delivery's actual signal: if `security-review` ran, set it to `true`.
4. Fill in all mandatory sections: `# Context`, `# Scope`, `# Implementation`, `# Tests`, `# Code Review`, `# Final Checklist` (plus conditional `# Security`, `# Migration`, `# Performance`, `# Rollback Plan` when applicable).
5. Check off `# Final Checklist` items **only** with verified evidence from the handoffs.
6. Register the delivery in `docs-ai/deliveries/INDEX.md`.
7. Run the validator and paste its output:
   ```bash
   go tool pipeline-validate docs-ai/deliveries/{DELIVERY_ID}/report.md
   ```
8. If validation fails → fix the report and run again. Do not proceed with a failing validation.

## What NOT to Do

- Do not document modules that were not touched.
- Do not leave `TODO`, `TBD`, `pending`, or `N/A` in any mandatory field: the validator will reject it.
- Do not check a checkbox without evidence in the handoffs.
- Do not edit business logic code files.

## Routing

`git-delivery`.

## Mandatory Output

The handoff contract block, with the real output of `pipeline-validate` in `CONFIRMED`.
