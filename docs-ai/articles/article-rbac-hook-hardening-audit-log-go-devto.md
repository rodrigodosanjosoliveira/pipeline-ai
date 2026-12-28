---
title: "Zero-Trust Governance for AI Coding Agents in Pure Go: Per-Agent RBAC, PreToolUse Hook Hardening, and Tamper-Evident SHA-256 Audit Logs"
published: false
description: How pipeline-ai v0.16.0–v0.17.0 replaced prompt-based agent boundaries with O(P*N) per-agent RBAC, POSIX symlink & asymmetric case-folding PreToolUse hardening, cross-process OS-locked SHA-256 hash-chained audit logs, and Dashboard/MCP verification in pure Go 1.24 stdlib.
tags: go, security, ai, architecture
---

When you run a single AI coding assistant in a side project, telling it *"please do not edit tests while implementing"* or *"only touch files under `docs/`"* feels good enough.

When you run a multi-agent engineering pipeline at scale—where `test-writer`, `dev-implementation`, `code-reviewer`, and `docs-update` operate autonomously across long context windows—**prompt discipline fails silently and predictably**. An implementation agent tweaks an inconvenient assertion in `*_test.go` to make a build green. A documentation agent drifts into `internal/`. A tool invocation passes a mixed-case path on macOS (`INTERNAL/auth.go`), a symlinked directory with `..`, or a `move_file` destination pointing at `.pipeline-ai.json`. And when something goes wrong, nobody has a tamper-evident record of what was blocked, why it was blocked, or whether an agent edited its own log file.

In this 8th technical article on the architecture of **`pipeline-ai`**—covering the security and observability leap across **`v0.16.0` and `v0.17.0` (`DEL-069`, `DEL-070`, `DEL-072`, `DEL-073`, and `DEL-075`)**—we walk through how we turned multi-agent boundaries into deterministic, fail-closed, pure Go 1.24 runtime enforcement with zero external dependencies (`CGO_ENABLED=0`).

---

## 1. Zero-Trust Per-Agent File-Pattern RBAC (`agent_permissions`, `DEL-069`)

Previously, `pipeline-ai hook` (`PreToolUse`) enforced binary write access: any agent listed in `editor_agents` could write to any non-immutable path in the repository. Separating TDD test authoring from production implementation still depended on prompts.

`DEL-069` introduced optional per-agent file-pattern RBAC (`agent_permissions`) inside `.pipeline-ai.json` while preserving 100% backward compatibility when omitted or for unlisted agents:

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

### Strict Zero-Trust Precedence

In `internal/hook/hook.go`, every edit call passes through an explicit, non-bypassable evaluation chain after validating path resolution (`ValidatePathResolution`):

1. **Audit-log self-protection (`IsAuditLogPath` / `IsAuditLogAncestor`):** Unconditionally blocks and logs any write or destructive directory operation targeting the audit log, its `.lock` file, or rotated backups—before any other check runs.
2. **Immutable governance paths (`IsImmutable` / `IsImmutableAncestor`):** Always blocked for every agent and every session, including the main session with an active delivery.
3. **RBAC explicit `deny` (`agent_permissions.<agent>.deny`):** Explicit deny always overrides allow.
4. **RBAC `allow` (`agent_permissions.<agent>.allow`):** When non-empty, enforces default-deny for every unmatched path.
5. **`protected_paths` / `editor_agents`:** Named non-editor agents (such as `code-reviewer` or `pm-triage`) cannot write to protected paths even if listed in `agent_permissions`.
6. **Active delivery TTL (`state.IsActive`):** Restricted strictly to the main session (`agent == ""`). An active delivery never bypasses RBAC or elevates named non-editor agents.

Conflicting identity fields (`subagentId` vs `agent_type`) and NUL bytes are rejected fail-closed in `resolveAgent` before policy evaluation.

### `O(P*N)` Dynamic Programming Glob Engine (ReDoS-Immune)

Rather than converting globs into regular expressions—which invites catastrophic backtracking (ReDoS) on adversarial inputs—`internal/config/rbac.go` implements `matchGlob` using **`O(P*N)` dynamic programming** over slash-normalized path segments (`P` pattern segments, `N` path segments):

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

Two subtle details eliminate classic glob footguns:
- **Trailing-slash directory semantics (`splitPatternSegments`):** A trailing slash (`docs-ai/`) expands to a recursive directory glob (`docs-ai/**`) matching everything beneath `docs-ai`, whereas a bare path (`docs-ai`) matches only that exact segment.
- **Load-time syntax & safety validation (`validateGlobPattern`):** Rejects empty/whitespace patterns, NUL bytes, Unix absolute paths, Windows drive prefixes, `..` traversal segments, degenerate dot-only patterns (`.`, `./`, `.//`), duplicate case-folded agent keys (`normalizeAgentName`), and malformed `path.Match` syntax.

---

## 2. Closing Real-World `PreToolUse` Bypass Vectors (`DEL-072`)

Having an RBAC engine is only half the battle. In a security hardening audit (`DEL-072`), we systematically attacked our own `PreToolUse` hook across macOS, Linux, and Windows edge cases—and closed six concrete bypass classes.

### Governance Self-Immutability & Destructive Ancestor Guards

If a deny-only agent (like `dev-implementation`) can edit `.pipeline-ai.json` or `.agents/hooks.json`, it can disable its own guardrails. All default configs (root `.pipeline-ai.json`, embedded `api`/`cli`/`desktop` scaffold templates, and `examples/`) now protect:
- `.pipeline-ai.json`
- `.agents/hooks.json`
- `.pipeline-state/active-delivery.json`

`Config.IsImmutable` evaluates **both** the lexical path and the symlink-resolved path, preventing symlink replacement attacks. For destructive tree tools (`delete_file` and `move_file`), the hook also runs `IsAuditLogAncestor`, `IsImmutableAncestor`, and `IsProtectedAncestor` so an agent cannot bypass file-level locks by deleting or renaming `.agents`, `.pipeline-state`, or `internal`.

### Asymmetric Unicode Case-Sensitivity

Cross-platform case sensitivity hides a nasty trap:
- On **macOS (APFS)** and **Windows (NTFS)**, case-sensitive deny rules let an agent bypass `internal/` or `**/*_test.go` using `INTERNAL/auth.go` or `service_TEST.go`.
- On **Linux (ext4)**, Go's toolchain treats `foo_TEST.go` as **production code** (only lowercase `*_test.go` is excluded from production builds). If RBAC `allow` rules were naively case-folded, `test-writer` (allowed `**/*_test.go`) could create `internal/auth/backdoor_TEST.go` and compile it into the production binary!

`DEL-072` solves both sides with **asymmetric Unicode case-sensitivity**:
- **Security denials and guards** (`IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath`, and RBAC `deny` via `matchGlobFold`) use Unicode case-folding (`foldCase`: `strings.ToLower(strings.ToUpper(s))`) with fail-closed runtime error handling.
- **RBAC `allow`** (`matchGlob`) stays **strictly case-sensitive**, so `test-writer` can only write lowercase `*_test.go`.
- **Inverted character-class range rejection (`validateFoldedGlobPattern` + `validateSegmentSyntax`):** Go's `path.Match` silently treats inverted ranges (`lo > hi`) as empty matches instead of errors. Because folding `[A-_]` produces `[a-_]` (where `'a'` = 97 > `'_'` = 95), a folded deny pattern could silently stop matching! `validateSegmentSyntax` parses `[...]` ranges explicitly and rejects inverted ranges at config load time.

### POSIX Left-to-Right `<symlink>/..` Resolution & Expanded Tool Surface

Real OS kernels resolve `<symlink>/..` left-to-right—expanding `<symlink>` *before* popping `..`. Calling `filepath.Clean`, `filepath.Abs`, or `filepath.Join` too early collapses `<symlink>/..` lexically and evaluates the wrong directory!

- **`joinRawAbs` + POSIX `resolveSymlinkAncestors` (`internal/config/config.go`):** Walks components strictly left-to-right, expanding symlinks before applying `..`, with a hard **`maxSymlinkHops = 40`** limit. `ValidatePathResolution` fails closed on symlink loops across *all* sessions (even main sessions with an active delivery).
- **Target-path & symlink-target config discovery (`loadApplicableConfigs`):** Discovers `.pipeline-ai.json` from the normalized session `startDir` (`filepath.Abs(start)` once), the lexical target path, *and* the POSIX symlink-resolved target path—closing the blind spot where an external `cwd` or cross-repo symlink evaded governance.
- **14 edit tools, multi-key extraction & legacy fail-closed:** `editTools` covers all 14 edit tools case-insensitively (`write_to_file`, `replace_file_content`, `multi_replace_file_content`, `write_file`, `edit_file`, `create_file`, `patch_file`, `apply_patch`, `delete_file`, `move_file`, `edit`, `write`, `multiedit`, `notebookedit`) with byte-for-byte parity across `.agents/hooks.json`, `plugin/hooks.json`, and embedded templates. `filePaths()` extracts **every** non-empty path across 28 Antigravity `ToolCall.Args` keys and 9 legacy `ToolInput` fields (preventing `move_file` destination or multi-key shadowing bypasses), and legacy `ToolInput == nil` now fails closed.
- **Operational signal (`pipeline-ai doctor`):** `CheckGovernanceHardening` in `internal/doctor/doctor.go` warns whenever `agent_permissions` is active without `.pipeline-ai.json` listed in `immutable_paths`.

---

## 3. Tamper-Evident SHA-256 Hash-Chained JSONL Audit Log (`DEL-070`)

Blocking unauthorized edits on `stderr` is ephemeral. `DEL-070` added `internal/audit` and the `hook_audit` configuration block to produce an append-only, tamper-evident audit trail:

```json
"hook_audit": {
  "enabled": true,
  "path": ".pipeline-state/hook-audit.jsonl",
  "log_allow": false,
  "max_bytes": 1048576,
  "max_backups": 3
}
```

- **Deny-only by default (`0600` / `0750`):** Every post-config `deny` is recorded out of the box under gitignored `.pipeline-state/hook-audit.jsonl`; `allow` decisions are omitted unless `log_allow: true` is opted in.
- **SHA-256 hash chaining:** Each `Entry` records `ts`, `agent_type`, `tool`, `target_path`, `decision`, `reason`, `delivery_id`, `prev_hash`, and `hash`, chained from a 64-zero `GenesisHash`. Each rotated file (`.1..N`) starts its own fresh genesis chain so bounded rotation (`max_bytes` = 1 MiB, `max_backups` = 3) preserves independent per-file integrity.
- **Canonical byte-exact verification (`ReadEntries` / `VerifyChain`):** Rejects symlinks and non-regular files, caps lines at `64 KiB` (`maxLineBytes`), rejects blank lines and `\r`, decodes with `DisallowUnknownFields`, and asserts **byte-exact `json.Marshal` equality** so injected whitespace, duplicate keys, or trailing garbage cannot slip past tamper detection.
- **Zero secret or content leakage:** `recordAudit` logs only decision metadata—never file contents, patches, or environment secrets—and strips ASCII control characters while truncating on valid UTF-8 rune boundaries (`MaxReasonBytes = 512`, `maxTargetPathBytes = 1024`, `maxMetadataBytes = 128`).

---

## 4. Cross-Process OS Locking, Rotated Backups & Dashboard/MCP Observability (`DEL-073` & `DEL-075`)

In `DEL-070`, we followed our own Decision Ladder and shipped an in-process mutex first—explicitly registering it in the Debt Ledger (`// shortcut: in-process mutex only | upgrade: add cross-process file lock if concurrent hook invocations contend`). `DEL-073` retired that shortcut cleanly (`pipeline-ai debt -dir .` returned to `0`) without adding a single external dependency:

- **Pure Go stdlib OS locks (`CGO_ENABLED=0`):**
  - Unix (`internal/audit/lock_unix.go`): `syscall.Flock` (`LOCK_EX` for `Append`/`rotateFiles`, `LOCK_SH` for `SummarizeFile`/`SummarizeFileInRoot`) on `<logPath>.lock` (`0600`).
  - Windows (`internal/audit/lock_windows.go`): `kernel32.dll` `LockFileEx` / `UnlockFileEx` with explicit `proc.Find()` checks and zero CGO.
  - **Zero read side effects:** `acquireCrossProcessReadLock` returns a no-op release when `<logPath>.lock` does not exist so read-only verification never creates lockfiles on disk.
- **FIFO & TOCTOU symlink refusal (`openNoFollow`):** Opens audit and lock files with `O_NOFOLLOW|O_NONBLOCK` and immediately verifies `f.Stat().Mode().IsRegular()`, defeating both symlink-swap TOCTOU races and named-pipe (FIFO) blocking DoS.
- **Root-contained symlink refusal & bounded backup verification:** `HasAuditFilesInRoot` and `SummarizeFileInRoot` walk and refuse symlinked parent/intermediate directories. `discoverRotatedBackups` discovers active and rotated numeric backups (`.1..N`) case-insensitively (`strings.EqualFold`) up to `maxScannedBackups = 100`, detects missing-active-with-backups tampering, and reports `Files Verified` (`active + rotated`).
- **Three observability surfaces:**
  - **CLI:** `pipeline-ai metrics audit [-dir] [-json]` (exit `0` when all chains are valid, exit `1` on tampering) and `pipeline-ai metrics summary`.
  - **Native MCP (`DEL-075`):** `pipeline_metrics_audit` (part of the 17-tool MCP server in `internal/mcp/server.go`) runs `loadContainedConfig` + `audit.SummarizeFileInRoot` with zero side-effect files and returns `IsError: !sum.ChainValid`.
  - **Interactive HTML Dashboard (`pipeline-ai dashboard`):** Tab 1 (`#tab-dora`) renders the **PreToolUse Hook Audit Log** panel (`VALID`/`TAMPERED` badge, `Files Verified`, denial breakdowns with `[0, 100]` clamped percentages via `sortedBreakdown`, and false-positive candidates) using XSS-safe Go `html/template`.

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

## 5. Zero-Dependency Verification & Continuous Fuzzing

Every layer of this security stack is built strictly on the **Go 1.24 standard library** (`go.mod` carries zero third-party runtime dependencies, cross-compiled with `CGO_ENABLED=0` across `darwin/arm64`, `linux/amd64`, and `windows/amd64`) and continuously hardened with native Go fuzz testing:

| Fuzz Target | Package / File | Security Invariants Verified | Verified Runs |
|---|---|---|---|
| `FuzzCheckAgentWrite` | `internal/config/rbac_fuzz_test.go` | Glob validation, `O(P*N)` DP matching, traversal/NUL refusal, deny-wins precedence | `685,997` execs (30s) |
| `FuzzCaseFoldedRBAC` | `internal/config/hardening_test.go` | Asymmetric Unicode `foldCase` deny vs strict case-sensitive allow, inverted `[A-_]` ranges | `680,129` execs (30s) |
| `FuzzAuditVerifyAndParse` | `internal/audit/audit_fuzz_test.go` | Strict canonical JSONL parsing, 64 KiB cap, SHA-256 chain tamper detection | `92,489` execs (30s) |
| `FuzzRenderHTML` | `internal/dashboard/dashboard_fuzz_test.go` | XSS-safe `html/template` rendering and breakdown percentage clamping | `969,418` execs (30s) |

*(In `DEL-075`, the MCP boundary exposing `pipeline_metrics_audit` and its sibling parity tools added a fifth target, `FuzzMCPParityTools`, passing `729,115` execs in 30s.)*

---

## Try It Yourself

Run the full governance and audit stack in any Go repository:

```bash
# Inspect RBAC rule count & Governance Hardening advisory
pipeline-ai doctor

# Verify SHA-256 hash chains across active + rotated PreToolUse audit logs
pipeline-ai metrics audit -json

# Generate the self-contained HTML dashboard with the PreToolUse Hook Audit Log panel
pipeline-ai dashboard
```

- **Step-by-Step Interactive Guide (GitHub Pages):** [https://rodrigodosanjosoliveira.github.io/pipeline-ai/](https://rodrigodosanjosoliveira.github.io/pipeline-ai/)
- **Open-Source Repository (MIT License):** [https://github.com/rodrigodosanjosoliveira/pipeline-ai](https://github.com/rodrigodosanjosoliveira/pipeline-ai)
