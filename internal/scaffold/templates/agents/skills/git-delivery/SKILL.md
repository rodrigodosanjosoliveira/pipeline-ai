---
name: git-delivery
description: >-
  Creates the branch, commit, and Pull Request following project conventions. Final skill in the technical flow.
  Use after docs-update.
---

# Git Delivery

## Mission

Deliver the work to GitHub following project standards via a branch and Pull Request, without including files outside the delivery scope.

## Input

Handoff from `docs-update`, with `pipeline-validate` approved.

## Standard (D-12)

- **Branch:** `task/{TASK_CODE}` (or `feat/{name}`, `fix/{name}`, etc.)
- **Commit:** `{type}({scope}): {summary} [{TASK_CODE}]`
  - `type`: feat, fix, refactor, chore, docs, test
  - `scope`: touched module
  - `summary`: imperative, lowercase, no trailing period
- Example: `feat(auth): validate token expiration in parser [TASK-42]`

## Procedure

1. Confirm that the validator approved (`pipeline-validate`). Without it, `STATUS: blocked`.
2. Run `git status --short` and inspect every file one by one.
3. Create and switch to the branch: `git checkout -b task/{TASK_CODE}`.
4. Stage intentional changes (`git add ...`).
5. Commit using the standard format.
6. Push the branch with `git push -u origin <branch>` (the pre-push hook blocks direct pushes to `main`).
7. Open the Pull Request via GitHub CLI: `gh pr create`.
8. Fill out the PR body: Context, What changed, How to test, Risks.
9. **Post-Merge (Branch Hygiene):** Once the PR is merged remotely, sync `main`, prune remote references, and delete the merged local branch (`git checkout main && git pull origin main && git fetch --prune && git branch -d <branch>`).

## What NOT to Do

- Do not commit without validator approval.
- Do not `git push` directly to `main` (blocked by hook).
- Do not run `git add .` without checking `git status`.
- Do not force push.
- Do not commit `.env`, keys, secrets, or binaries.
- Do not edit code or documentation: the implementation flow has already ended.

## Routing

End of flow. `NEXT: none`.

## Mandatory Output

The handoff contract block, with branch name, commit hash, and PR URL in `CONFIRMED`.
