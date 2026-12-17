# Global Project Invariants

> This document establishes the non-negotiable rules for architecture, code, security, and workflow.
> No technical decision or implementation may violate these invariants without explicit architect approval.

---

## 1. Stack and Tooling

1. **Go 1.24+ required:**
   - The project uses the `tool` directive in `go.mod` to manage deterministic development tools (replacing the legacy `tools.go` pattern). Earlier Go versions are not supported.
2. **Tests with stdlib `testing`:**
   - **Table-driven tests** by default.
   - Assertions written with idiomatic standard library constructs (`t.Errorf`, `t.Fatalf`).
   - `testify` or other assertion frameworks are strictly *opt-in* and require formal justification.
3. **No CGO in Desktop projects:**
   - The desktop binary (Go + Wails v3 + React) must compile without CGO (`CGO_ENABLED=0`).
   - This ensures direct cross-compilation from WSL2 (Linux) producing a Windows `.exe` binary without Docker or external cross-compilation toolchains.
   - The `architecture-guardrails` agent must block any external dependency that requires CGO.
4. **Pinned Wails v3 version:**
   - In desktop projects, the exact `wails3` version must be pinned in `go.mod` and `Taskfile.yml`. Because it is still in development, *builds* must not drift across environments.
5. **React + TypeScript frontend:**
   - Functional components with Hooks.
   - Shared state management via **Zustand**.
   - Styling with **Tailwind CSS** (no inline styles or loose CSS files).

---

## 2. Dependencies and Supply Chain

1. **External dependencies require justification:**
   - The Go standard library covers most needs. Any addition of an external package to `go.mod` must be justified in the architecture handoff.
2. **Supply Chain trigger:**
   - Every change to `go.mod` or `go.sum` mandatorily triggers the `supply-chain-review` skill.
   - Running `govulncheck ./...` and `go mod verify` is mandatory.

---

## 3. Security and Secrets

1. **Zero credentials in code:**
   - No secret, private key, token, or password may be committed to Git.
   - All sensitive configuration is injected exclusively via environment variables (`.env`).
   - `.env*`, `.pem`, `.key` files and credential directories are blocked by `.gitignore` and the delivery validator.
2. **Security Safeguard (D-14):**
   - Changes touching the security surface (`security_surface_paths` in `.pipeline-ai.json`, including `internal/auth/`, `internal/crypto/`, `go.mod`, `.github/workflows/`) require `require_security: true` and formal review by the `security-review` skill.

---

## 4. Governance and Git

1. **The main session does not edit protected code:**
   - Antigravity's native `PreToolUse` hook blocks direct edit attempts from the main session on protected paths (`protected_paths`).
   - Production code is only modified by authorized skills (`dev-implementation`, `test-writer`, `docs-update`).
2. **Branch and Commit Convention:**
   - **Branch:** `task/{code}` or `feat/{name}`
   - **Commit:** `{type}({scope}): {summary} [{task_code}]`
3. **Direct pushes to `main` are blocked:**
   - The repository uses a local `.githooks/pre-push` hook. Direct pushes to `main` fail fatally.
   - Every delivery is submitted via Pull Request (`gh pr create`).
4. **Delivery Validation:**
   - Every task must produce a report at `docs-ai/deliveries/{DELIVERY_ID}/report.md` registered in `INDEX.md`.
   - `go tool pipeline-validate` must exit with code `0` before opening a PR.
