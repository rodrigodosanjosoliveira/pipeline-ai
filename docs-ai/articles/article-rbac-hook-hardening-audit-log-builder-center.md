# Building Zero-Trust Governance for Multi-Agent AI Coding Pipelines in Pure Go

> **Technical Walkthrough (Skills Builder / AWS Builder Center Edition)** — Implementing deterministic `O(P*N)` per-agent RBAC, cross-platform `PreToolUse` hook hardening, and tamper-evident SHA-256 hash-chained audit logs in pure Go 1.24 (`CGO_ENABLED=0`, zero runtime third-party dependencies), based on **`pipeline-ai` `v0.16.0`–`v0.17.0` (`DEL-069`, `DEL-070`, `DEL-072`, `DEL-073`, and `DEL-075`)**.

---

## Overview & Learning Objectives

Prompt-only boundaries (*"do not modify `*_test.go` while implementing"* or *"only edit documentation"*) degrade across long autonomous coding sessions. When `test-writer`, `dev-implementation`, `code-reviewer`, and `docs-update` collaborate inside the same repository, enforcement must happen **deterministically before disk writes**, fail closed on OS edge cases, and leave a **tamper-evident audit trail**.

By the end of this walkthrough, you will understand how to configure, verify, and operate:

1. **Per-agent file-pattern RBAC (`agent_permissions`)** backed by an `O(P*N)` dynamic programming glob matcher immune to ReDoS.
2. **Cross-platform `PreToolUse` hook hardening** closing six real-world bypass classes across macOS (APFS), Linux (ext4), and Windows (NTFS): governance self-immutability, destructive ancestor guards, asymmetric Unicode case-sensitivity, POSIX left-to-right `<symlink>/..` resolution (`maxSymlinkHops = 40`), target-path config discovery, and 14-tool multi-key extraction.
3. **Tamper-evident SHA-256 hash-chained JSONL audit logs** with pure-Go stdlib cross-process OS locks (`syscall.Flock` on Unix, `kernel32.dll` `LockFileEx`/`UnlockFileEx` on Windows), TOCTOU/FIFO refusal (`O_NOFOLLOW|O_NONBLOCK`), and bounded rotated backup verification.
4. **End-to-end verification and observability** across CLI (`pipeline-ai doctor`, `pipeline-ai metrics audit -json`), the 17-tool native MCP server (`pipeline_metrics_audit`), and the XSS-safe HTML Dashboard (`pipeline-ai dashboard`).

---

## Prerequisites

- **Go 1.24+** installed (`go version`) — required for `go.mod` `tool` directives and pure stdlib compilation (`CGO_ENABLED=0`).
- **Git** and a local clone of `pipeline-ai` (or a Go repository initialized with `pipeline-ai init`):

```bash
git clone https://github.com/rodrigodosanjosoliveira/pipeline-ai.git
cd pipeline-ai
go build -o ./bin/pipeline-ai ./cmd/pipeline-ai
```

- Familiarity with IDE/agent `PreToolUse` lifecycle hooks (`.agents/hooks.json` / `plugin/hooks.json`) and JSONL logs.

---

## Architecture Overview

Every file-mutation tool invocation from an IDE or autonomous agent flows through a single fail-closed evaluation funnel in `internal/hook/hook.go` before any file is created, edited, deleted, or moved:

```mermaid
flowchart TD
    IN["IDE / Agent PreToolUse JSON<br/>(14 edit tools, 28 Antigravity / 9 legacy keys)"] --> PARSE["Validate JSON, filePaths(), resolveAgent<br/>+ filepath.Abs(startDir)"]
    PARSE --> DISC["loadApplicableConfigs<br/>(cwd + lexical + POSIX 40-hop symlink target)"]
    DISC --> LOOP{"ValidatePathResolution<br/>(maxSymlinkHops = 40)"}
    LOOP -- "loop / error" --> DENY["Fail-Closed Deny<br/>+ recordAudit"]
    LOOP -- "safe" --> T1{"1. IsAuditLogPath /<br/>IsAuditLogAncestor?"}
    T1 -- "match" --> DENY
    T1 -- "no" --> T2{"2. IsImmutable /<br/>IsImmutableAncestor?"}
    T2 -- "match" --> DENY
    T2 -- "no" --> T3{"3. RBAC deny (foldCase)<br/>or allow (case-sensitive)?"}
    T3 -- "denied" --> DENY
    T3 -- "ok" --> T4{"4. Protected Path?<br/>editor_agents or main active TTL"}
    T4 -- "denied" --> DENY
    T4 -- "allowed" --> ALLOW["Allow Write<br/>(log only if log_allow: true)"]

    DENY --> LOCK["OS Exclusive Lock (flock / LockFileEx)<br/>O_NOFOLLOW|O_NONBLOCK + IsRegular()"]
    LOCK --> CHAIN["Append SHA-256 Hash-Chained JSONL<br/>+ Bounded Rotation (.1..N)"]
    CHAIN --> VERIFY["Shared Read Lock Verification<br/>(SummarizeFileInRoot, max 100 backups)"]
    VERIFY --> OBS["CLI metrics audit · MCP pipeline_metrics_audit<br/>· HTML Dashboard (html/template)"]
```

---

## Step 1: Enforce Per-Agent RBAC (`agent_permissions`)

### 1.1 Define Least-Privilege Agent Boundaries in `.pipeline-ai.json`

Introduced in `DEL-069`, `agent_permissions` replaces coarse binary write access (`editor_agents`) with per-agent `allow` and `deny` file-pattern policies while remaining 100% backward-compatible when omitted:

```json
{
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json"
  ],
  "editor_agents": [
    "dev-implementation",
    "test-writer",
    "docs-update"
  ],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["**/*_test.go"]
    },
    "test-writer": {
      "allow": ["**/*_test.go", "**/testdata/**"]
    },
    "docs-update": {
      "allow": ["docs-ai/**", "docs/**", "**/*.md", "CHANGELOG.md"]
    }
  }
}
```

### 1.2 Understand the Non-Bypassable Precedence Chain

After `resolveAgent` rejects conflicting identity fields (`subagentId` vs `agent_type`) or NUL bytes fail-closed, `internal/hook/hook.go` evaluates rules in strict Zero-Trust order:

1. **Audit-log self-protection (`IsAuditLogPath` / `IsAuditLogAncestor`):** Unconditionally blocks any edit, delete, or move targeting the audit log, its `.lock` file, or rotated backups.
2. **Immutable governance paths (`IsImmutable` / `IsImmutableAncestor`):** Blocked for every agent and every session, including a main session with an active delivery.
3. **Explicit RBAC `deny` (`agent_permissions.<agent>.deny`):** Explicit deny always overrides allow.
4. **Explicit RBAC `allow` (`agent_permissions.<agent>.allow`):** When non-empty, enforces default-deny for every unmatched path.
5. **`protected_paths` / `editor_agents`:** Named non-editor agents (such as `code-reviewer` or `pm-triage`) cannot modify protected paths even if listed in `agent_permissions`.
6. **Active delivery TTL (`state.IsActive`):** Applies strictly to the main session (`agent == ""`) and never bypasses RBAC or elevates named non-editor agents.

### 1.3 Inspect the `O(P*N)` Dynamic Programming Glob Engine

Instead of compiling user patterns into regular expressions (which exposes hooks to ReDoS backtracking), `internal/config/rbac.go` evaluates globs over slash-normalized segments using `O(P*N)` dynamic programming (`P` pattern segments, `N` path segments):

```go
// internal/config/rbac.go (excerpt)
prev := make([]bool, n+1)
curr := make([]bool, n+1)
prev[0] = true

for _, pat := range patSegs {
	clear(curr)
	if pat == "**" {
		curr[0] = prev[0]
		for j := 1; j <= n; j++ {
			curr[j] = prev[j] || curr[j-1]
		}
	} else {
		for j := 1; j <= n; j++ {
			if prev[j-1] {
				matched, err := path.Match(pat, pathSegs[j-1])
				if err != nil {
					if failClosedOnErr {
						return true
					}
					continue
				}
				if matched {
					curr[j] = true
				}
			}
		}
	}
	prev, curr = curr, prev
}
return prev[n]
```

Key load-time safeguards in `internal/config/rbac.go`:
- **`splitPatternSegments`:** Expands trailing-slash directory patterns (`docs-ai/`) into recursive directory globs (`docs-ai/**`) while keeping bare paths (`docs-ai`) exact.
- **`validateGlobPattern`:** Rejects empty/whitespace patterns, NUL bytes, Unix absolute paths, Windows drive prefixes, `..` traversal segments, degenerate dot-only patterns (`.`, `./`, `.//`), duplicate case-folded agent keys (`normalizeAgentName`), and malformed `path.Match` syntax.

---

## Step 2: Harden `PreToolUse` Against Cross-Platform Bypass Vectors

In `DEL-072`, the `PreToolUse` boundary was hardened against six real-world multi-OS attack classes:

### 2.1 Governance Self-Immutability & Destructive Ancestor Guards
- Root `.pipeline-ai.json`, embedded `api`/`cli`/`desktop` scaffold templates, and `examples/` default-protect `.pipeline-ai.json`, `.agents/hooks.json`, and `.pipeline-state/active-delivery.json`.
- `Config.IsImmutable` evaluates **both** the lexical path and the symlink-resolved path to defeat symlink-replacement attacks.
- Destructive tree tools (`delete_file`, `move_file`) additionally invoke `IsAuditLogAncestor`, `IsImmutableAncestor`, and `IsProtectedAncestor` so deleting or moving `.agents`, `.pipeline-state`, or `internal` cannot bypass file-level locks.

### 2.2 Asymmetric Unicode Case-Sensitivity
- **Why symmetry breaks:** Case-sensitive deny rules fail on case-insensitive **macOS (APFS)** and **Windows (NTFS)** (`INTERNAL/auth.go`, `service_TEST.go`). Conversely, case-folded allow rules break on **Linux (ext4)** because Go compiles `backdoor_TEST.go` as **production code** (only lowercase `*_test.go` is excluded from builds).
- **The fix:** Security denials and guards (`IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath`, and RBAC `deny` via `matchGlobFold`) use Unicode case-folding (`foldCase`: `strings.ToLower(strings.ToUpper(s))`) with fail-closed error handling, while RBAC `allow` (`matchGlob`) remains **strictly case-sensitive**.
- **Inverted range guard (`validateFoldedGlobPattern` + `validateSegmentSyntax`):** Rejects character-class ranges such as `[A-_]` whose folded form `[a-_]` (`'a'` = 97 > `'_'` = 95) would otherwise be silently ignored by `path.Match`.

### 2.3 POSIX Left-to-Right `<symlink>/..` Resolution & Target Config Discovery
- **`joinRawAbs` + `resolveSymlinkAncestors` (`internal/config/config.go`):** Walks components left-to-right, expanding symlinks *before* resolving `..`, capped at **`maxSymlinkHops = 40`**. `ValidatePathResolution` fails closed on symlink loops across all sessions.
- **`loadApplicableConfigs`:** Discovers `.pipeline-ai.json` from the normalized session `startDir` (`filepath.Abs(start)` once), the lexical target path, *and* the POSIX symlink-resolved target path—closing blind spots caused by external working directories or cross-repository symlinks.

### 2.4 Expanded 14-Tool Surface, Multi-Key Extraction & `doctor` Advisory
- `editTools` matches all 14 edit tools case-insensitively (`write_to_file`, `replace_file_content`, `multi_replace_file_content`, `write_file`, `edit_file`, `create_file`, `patch_file`, `apply_patch`, `delete_file`, `move_file`, `edit`, `write`, `multiedit`, `notebookedit`) with parity across `.agents/hooks.json`, `plugin/hooks.json`, and embedded templates.
- `filePaths()` extracts **every** non-empty path across 28 Antigravity `ToolCall.Args` keys and 9 legacy `ToolInput` fields (blocking `move_file` destination and multi-key shadowing bypasses), and legacy `ToolInput == nil` fails closed.
- Run `pipeline-ai doctor` to execute `CheckGovernanceHardening` (`internal/doctor/doctor.go`), which warns whenever `agent_permissions` is active without `.pipeline-ai.json` in `immutable_paths`.

---

## Step 3: Enable Tamper-Evident SHA-256 Audit Logging & Cross-Process Locking

### 3.1 Configure `hook_audit` in `.pipeline-ai.json`

Added in `DEL-070`, `internal/audit` records every post-config `deny` decision to an append-only, hash-chained JSONL log under `.pipeline-state/` (`0600` files, `0750` directories):

```json
"hook_audit": {
  "enabled": true,
  "path": ".pipeline-state/hook-audit.jsonl",
  "log_allow": false,
  "max_bytes": 1048576,
  "max_backups": 3
}
```

- **Chain format:** Each `Entry` stores `ts`, `agent_type`, `tool`, `target_path`, `decision`, `reason`, `delivery_id`, `prev_hash`, and `hash`, chained from a 64-zero `GenesisHash`. Each rotated backup (`.1..N`) begins a fresh genesis chain so bounded rotation (`max_bytes` = 1 MiB, `max_backups` = 3) preserves per-file cryptographic verifiability.
- **Canonical verification (`ReadEntries` / `VerifyChain`):** Refuses symlinks and non-regular files, enforces a `64 KiB` line cap (`maxLineBytes`), rejects blank lines and `\r`, decodes with `DisallowUnknownFields`, and asserts **byte-exact `json.Marshal` equality**.
- **Privacy & secret hygiene:** `recordAudit` logs only decision metadata—never file contents, patches, or environment secrets—stripping ASCII control characters and truncating cleanly on UTF-8 rune boundaries (`MaxReasonBytes = 512`, `maxTargetPathBytes = 1024`, `maxMetadataBytes = 128`).

### 3.2 Pure-Go Cross-Process Locking & TOCTOU Refusal (`DEL-073`)

`DEL-073` replaced the initial in-process mutex shortcut (retiring the Debt Ledger item so `pipeline-ai debt -dir .` returned to `0`) using pure Go stdlib primitives (`CGO_ENABLED=0`):

- **Unix (`internal/audit/lock_unix.go`):** `syscall.Flock` (`LOCK_EX` for `Append`/`rotateFiles`, `LOCK_SH` for `SummarizeFile`/`SummarizeFileInRoot`) on `<logPath>.lock` (`0600`).
- **Windows (`internal/audit/lock_windows.go`):** `kernel32.dll` `LockFileEx` / `UnlockFileEx` with explicit `proc.Find()` validation and zero CGO.
- **Zero read side effects:** `acquireCrossProcessReadLock` returns a no-op release when `<logPath>.lock` does not exist so verification commands never create lockfiles on disk.
- **FIFO & symlink TOCTOU defense (`openNoFollow`):** Opens audit and lock files with `O_NOFOLLOW|O_NONBLOCK` and verifies `f.Stat().Mode().IsRegular()` before any read/write.
- **Root-contained backup discovery:** `HasAuditFilesInRoot` and `SummarizeFileInRoot` walk and refuse symlinked parent/intermediate directories. `discoverRotatedBackups` discovers active and rotated numeric backups (`.1..N`) case-insensitively (`strings.EqualFold`) up to `maxScannedBackups = 100`, flags missing-active-with-backups tampering, and reports `Files Verified` (`active + rotated`).

---

## Step 4: Verify via CLI, MCP (`pipeline_metrics_audit`), and HTML Dashboard

### 4.1 Verify Governance & Audit Chains from the CLI

```bash
# 1. Validate RBAC rule count & Governance Hardening advisory
pipeline-ai doctor

# 2. Verify SHA-256 chains across active + rotated audit logs (exit 0 = valid, exit 1 = tampered)
pipeline-ai metrics audit -json

# 3. View aggregated DORA + Hook Audit summary
pipeline-ai metrics summary

# 4. Generate the self-contained HTML Dashboard (Tab 1 / #tab-dora -> PreToolUse Hook Audit Log)
pipeline-ai dashboard
```

In Tab 1 (`#tab-dora`), the HTML Dashboard renders the **PreToolUse Hook Audit Log** panel with a `VALID`/`TAMPERED` status badge, `Files Verified` count, denial breakdowns clamped to `[0, 100]` via `sortedBreakdown`, and false-positive candidates using XSS-safe Go `html/template`.

### 4.2 Query Audit Integrity Over Native MCP (`DEL-075`)

`pipeline-ai mcp` exposes a 17-tool native stdio MCP server (`internal/mcp/server.go`), including **`pipeline_metrics_audit`**:
- Executes `loadContainedConfig` + `audit.SummarizeFileInRoot` with zero side-effect lockfile creation.
- Returns structured JSON telemetry with `IsError: !sum.ChainValid`, allowing orchestrator agents or CI automation to fail closed immediately if log tampering is detected.

---

## Continuous Fuzzing & Verification Matrix

All governance, audit, dashboard, and MCP boundaries compile with `CGO_ENABLED=0` across `darwin/arm64`, `linux/amd64`, and `windows/amd64` and are continuously verified with Go's native fuzzer:

| Fuzz Target | Package / File | Security Invariants Verified | Verified Runs |
|---|---|---|---|
| `FuzzCheckAgentWrite` | `internal/config/rbac_fuzz_test.go` | Glob validation, `O(P*N)` DP matching, traversal/NUL refusal, deny-wins precedence | `685,997` execs (30s) |
| `FuzzCaseFoldedRBAC` | `internal/config/hardening_test.go` | Asymmetric Unicode `foldCase` deny vs strict case-sensitive allow, inverted `[A-_]` ranges | `680,129` execs (30s) |
| `FuzzAuditVerifyAndParse` | `internal/audit/audit_fuzz_test.go` | Strict canonical JSONL parsing, 64 KiB cap, SHA-256 chain tamper detection | `92,489` execs (30s) |
| `FuzzRenderHTML` | `internal/dashboard/dashboard_fuzz_test.go` | XSS-safe `html/template` rendering and `[0, 100]` breakdown percentage clamping | `969,418` execs (30s) |
| `FuzzMCPParityTools` | `internal/mcp/parity_fuzz_test.go` | Root-contained MCP parity boundary including `pipeline_metrics_audit` (`DEL-075`) | `729,115` execs (30s) |

Re-run any target locally with an explicit `-fuzztime`:

```bash
go test -fuzz=FuzzCheckAgentWrite -fuzztime=30s ./internal/config
go test -fuzz=FuzzCaseFoldedRBAC -fuzztime=30s ./internal/config
go test -fuzz=FuzzAuditVerifyAndParse -fuzztime=30s ./internal/audit
go test -fuzz=FuzzRenderHTML -fuzztime=30s ./internal/dashboard
go test -fuzz=FuzzMCPParityTools -fuzztime=30s ./internal/mcp
```

---

## Key Takeaways & Next Steps

- **Never rely on prompts for security boundaries:** Enforce least-privilege file-pattern RBAC at the `PreToolUse` runtime boundary with explicit deny-wins precedence and self-immutable governance configs.
- **Design for cross-OS filesystem semantics:** Pair Unicode case-folded deny rules (for APFS/NTFS) with strictly case-sensitive allow rules (for Linux Go builds) and left-to-right POSIX symlink resolution (`maxSymlinkHops = 40`).
- **Make every denial auditable and tamper-evident:** Use OS-locked (`flock`/`LockFileEx`), SHA-256 hash-chained JSONL logs verified canonically across CLI, MCP (`pipeline_metrics_audit`), and HTML Dashboard without third-party dependencies.

### Next Steps

- **Interactive Step-by-Step Architecture Guide (GitHub Pages):** [https://rodrigodosanjosoliveira.github.io/pipeline-ai/](https://rodrigodosanjosoliveira.github.io/pipeline-ai/)
- **Source Code & Documentation (MIT License):** [https://github.com/rodrigodosanjosoliveira/pipeline-ai](https://github.com/rodrigodosanjosoliveira/pipeline-ai)
- **Canonical Dev.to Technical Article:** `docs-ai/articles/article-rbac-hook-hardening-audit-log-go-devto.md`
