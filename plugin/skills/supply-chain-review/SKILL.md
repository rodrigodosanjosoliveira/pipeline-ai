---
name: supply-chain-review
description: >-
  Audits changes to go.mod and go.sum. Triggered whenever dependencies change.
  Evaluates whether each dependency is necessary, maintained, and secure.
---

# Supply Chain Review

## Mission

Evaluate every incoming dependency. Language models tend to suggest outdated, unmaintained, or unnecessary packages, whereas the Go standard library covers most needs with officially maintained packages.

## Input

Handoff with `SUPPLY_CHAIN: yes`, or a diff touching `go.mod` / `go.sum`.

## Procedure

1. Run `git diff origin/main...HEAD -- go.mod go.sum` to see exactly what was added.
2. For **each** new dependency, answer four questions:
   - Does the standard library solve this? If so, the dependency is unjustified.
   - Is it maintained? Check latest release, open issues, and recent activity.
   - How many transitive dependencies does it pull in?
   - Is its license compatible?
3. Run `go mod verify` and paste the output.
4. Run `govulncheck ./...` and paste the output.
5. Check that versions are explicit (no `latest`, no unjustified commit pseudo-versions).
6. Check whether any dependency requires CGO. In desktop projects, this is a **BLOCKER**: it breaks WSL2 -> Windows cross-compilation without Docker.

## Blocking Criteria

- Vulnerability flagged by `govulncheck` as called
- Dependency with no release in over 2 years without strong justification
- Dependency adequately covered by the standard library
- CGO in a desktop project
- Incompatible license

## What NOT to Do

- Do not approve based on superficial popularity.
- Do not run `go get` to fix issues: report findings and return to `dev-implementation`.
- Do not edit code or dependency files directly.

## Routing

`qa-validation`. With any blocker: `dev-implementation`.

## Mandatory Output

The handoff contract block, with `NEW_DEPENDENCIES` (name, version, justification, verdict) and the real output of `go mod verify` and `govulncheck`.
