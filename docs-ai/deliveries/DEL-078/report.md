---
delivery_id: DEL-078
task_code: TASK-078
title: GitHub Project v2 Roadmap Link in README & PR Template Issue/Delivery Linkage
type: docs
status: in review
require_security: false
require_migration: false
require_performance: false
require_rollback: false
date: 2026-12-28
---

# Context

`pipeline-ai` adopts a hybrid planning and governance model in which pre-merge backlog items, milestones, and public roadmap tracking live in the GitHub Project v2 board (`https://github.com/users/rodrigodosanjosoliveira/projects/2`), while `docs-ai/deliveries/` and `.pipeline-state/` remain the local-first, offline-verifiable audit source of truth. However, `README.md` did not link to the public GitHub Project v2 Roadmap & Delivery board in either `## Status` or `## How to Contribute`, `.github/PULL_REQUEST_TEMPLATE.md` lacked structured fields to link Pull Requests to GitHub Issues and delivery reports (as well as a checklist item for `go tool pipeline-validate`), and `DEL-076` (merged via PR #104) was still marked `in review` in `docs-ai/deliveries/INDEX.md`.

# Scope

- Update `.github/PULL_REQUEST_TEMPLATE.md`:
  - Add a concise `## Linked Issue & Delivery` section directly after `## Description` with an optional issue-closing reference (`Closes #<issue-number>`) and a `Delivery ID` field pointing to the corresponding delivery report path under `docs-ai/deliveries/`.
  - Add a verification checklist item for `go tool pipeline-validate` passing (`PASSED: no issues found.`) against the delivery report.
  - Keep existing `## Description`, `## Type of Change`, and existing checklist items intact.
- Update `README.md`:
  - Add a concise bullet in `## Status` linking to the public GitHub Project v2 Roadmap & Delivery board (`https://github.com/users/rodrigodosanjosoliveira/projects/2`) explaining the hybrid model (pre-merge backlog, milestones, and roadmap in GitHub Projects v2; `docs-ai/deliveries/` and `.pipeline-state/` as local-first, offline-verifiable audit source of truth).
  - Update `## How to Contribute` to reference the public Roadmap & Delivery Project alongside `CONTRIBUTING.md` and GitHub Issues.
- Update `docs-ai/deliveries/INDEX.md`:
  - Reconcile `DEL-076` (`in review` -> `completed`, merged via PR #104).
  - Register `DEL-078` at the top of the table (`2026-12-28`, `docs`, `in review`).
- Create and validate `docs-ai/deliveries/DEL-078/report.md` with `go tool pipeline-validate`.

**Out of scope:**
- Editing any Go source code, Go test files, `.pipeline-ai.json`, CI/CD workflows (`.github/workflows/`), or `docs/interactive/index.html`.
- Adding or reconciling `DEL-077` (still open in PR #105).

# Implementation

1. **Updated `.github/PULL_REQUEST_TEMPLATE.md`:** Inserted the `## Linked Issue & Delivery` section immediately after `## Description` with the optional issue-closing line and the canonical `Delivery ID` reference, and added the `pipeline-validate` verification checkbox under `## Verification Checklist` while preserving all existing headings and items.
2. **Updated `README.md`:** Added the hybrid-model Roadmap & Delivery board bullet under `## Status` and integrated the public [Roadmap & Delivery Project](https://github.com/users/rodrigodosanjosoliveira/projects/2) link into item `1.` of `## How to Contribute` alongside `CONTRIBUTING.md` and GitHub Issues.
3. **Updated `docs-ai/deliveries/INDEX.md`:** Updated `DEL-076` from `in review` to `completed`, kept `DEL-077` excluded (open in PR #105), and prepended `DEL-078` (`TASK-078`, `docs`, `2026-12-28`, `in review`).
4. **Authored & Validated Delivery Report:** Built `docs-ai/deliveries/DEL-078/report.md` in canonical English and verified all documentation gates (`gofmt -l .`, `git diff --stat`, and `go tool pipeline-validate docs-ai/deliveries/DEL-078/report.md`).

**Modified files:**
- `.github/PULL_REQUEST_TEMPLATE.md` — Added `## Linked Issue & Delivery` section and `pipeline-validate` verification checkbox.
- `README.md` — Linked the public GitHub Project v2 Roadmap & Delivery board in `## Status` (hybrid governance model) and `## How to Contribute`.
- `docs-ai/deliveries/INDEX.md` — Marked `DEL-076` as `completed` and registered `DEL-078` as `in review`.
- `docs-ai/deliveries/DEL-078/report.md` — Created validated delivery report for `DEL-078`.

# Tests

Pure `docs` delivery with zero Go source or test files modified (`cmd/`, `internal/`, `go.mod`, `go.sum`, and `.github/workflows/` untouched). Verification executed formatting hygiene, diff boundary inspection, and the deterministic delivery validator gate.

**Gates:**

```text
$ gofmt -l .
(no output, exit 0)

$ git diff --stat
 .github/PULL_REQUEST_TEMPLATE.md | 6 ++++++
 README.md                        | 3 ++-
 docs-ai/deliveries/INDEX.md      | 3 ++-
 3 files changed, 10 insertions(+), 2 deletions(-)

$ go tool pipeline-validate docs-ai/deliveries/DEL-078/report.md
pipeline-validate: report.md
PASSED: no issues found.
```

**Scope coverage:**

| Scope item | Verification method |
|---|---|
| `.github/PULL_REQUEST_TEMPLATE.md` linkage section and `pipeline-validate` checklist item | Direct file inspection and `git diff --stat` (+6/-0 lines; all existing sections preserved) |
| `README.md` GitHub Project v2 Roadmap links in `## Status` and `## How to Contribute` | Direct file inspection confirming exact URL `https://github.com/users/rodrigodosanjosoliveira/projects/2` and hybrid model description |
| `docs-ai/deliveries/INDEX.md` reconciliation (`DEL-076` -> `completed`, `DEL-078` added, `DEL-077` omitted) | Direct file inspection and `go tool pipeline-validate docs-ai/deliveries/DEL-078/report.md` index lookup |
| Pure `docs` boundary enforcement & report completeness | Verified zero `.go`/workflow changes in `git diff --stat`, clean `gofmt -l .`, and `PASSED: no issues found.` from `pipeline-validate` |

# Code Review

Pure `docs` delivery routed directly from `pm-triage` to `docs-update` (zero Go source, test, config, or workflow files modified). Manual diff and link review confirmed exact adherence to the approved scope and canonical English conventions.

**Blockers:** None.

**Accepted suggestions:**
- Preserved all existing `.github/PULL_REQUEST_TEMPLATE.md` sections (`## Description`, `## Type of Change`, and existing checklist items) verbatim while inserting `## Linked Issue & Delivery` and the `pipeline-validate` checkbox.
- Verified `DEL-077` remained untouched in `docs-ai/deliveries/INDEX.md` while reconciling `DEL-076` to `completed`.

**Declined suggestions:** None.

# Final Checklist

- [x] `gofmt -l .` produces no output (exit 0)
- [x] `git diff --stat` confirms only approved documentation files were modified (zero Go code, test, or workflow changes)
- [x] `go tool pipeline-validate docs-ai/deliveries/DEL-078/report.md` passed (`PASSED: no issues found.`)
- [x] Scope covered by direct file inspection, diff verification, and `pipeline-validate`
- [x] Nothing from out-of-scope was implemented (zero `.go` files, `.github/workflows/`, `docs/interactive/index.html`, or `DEL-077` touched)
- [x] Documentation for touched files updated (`.github/PULL_REQUEST_TEMPLATE.md`, `README.md`, `docs-ai/deliveries/INDEX.md`)
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md` (with `DEL-076` reconciled to `completed`)
