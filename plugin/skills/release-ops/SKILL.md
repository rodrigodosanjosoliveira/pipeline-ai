---
name: release-ops
description: >-
  Prepares a delivery for release by assessing semantic versioning, packaging, manifests, and operational readiness.
  Use after qa-validation when the release-ops module is enabled.
---

# Release Ops

## Mission

Ensure the delivery is operationally ready for release by determining its semantic versioning impact, checking packaging manifests, environment configuration, and deployment requirements before documentation and final delivery.

## Input

Handoff from `qa-validation` with passing tests and gates, plus the delivery change history.

## Procedure

1. **Assess Semantic Versioning (SemVer) impact:**
   - `major` (X.0.0): breaking contract changes, removed endpoints, or incompatible structural changes.
   - `minor` (0.X.0): backward-compatible new features.
   - `patch` (0.0.X): bug fixes, documentation updates, or internal refactorings with no external impact.
2. **Packaging and Manifest Checks:**
   - **Desktop Project (Wails v3):**
     - Check whether `build/` (Windows manifests, icons, and metadata) was impacted or needs updates.
     - Confirm new dependencies preserve no-CGO compatibility (WSL2 -> Windows cross-compilation).
   - **API Project:**
     - Check whether new environment variables were added and documented in `.env.example`.
     - Confirm new migrations in `migrations/` include a rollback script or are idempotent.
     - Verify health checks and startup readiness.
3. **Optimizations (PGO - Profile-Guided Optimization):**
   - If a `default.pgo` file exists in the repository, verify that the release build incorporates it without regressions.
4. **Operational Summary:**
   - Summarize the operational impact of the delivery as notes for the changelog / release notes.

## What NOT to Do

- Do not create tags or push to Git (branch/PR creation belongs exclusively to `git-delivery`).
- Do not revert code or alter implementation (if an operational blocker exists, return to `architecture-guardrails` or `dev-implementation`).
- Do not skip or ignore `qa-validation` gates.
- Do not route to any agent other than `docs-update`.

## Routing

Always route to `docs-update`.

## Mandatory Output

The handoff contract block, including:
- `SUGGESTED_SEMVER`: `patch` | `minor` | `major` (with justification).
- `OPERATIONAL_IMPACT`: new environment variables, deployment steps, or release notes.
- `VERIFIED_MANIFESTS`: paths and status of verified operational artifacts.
