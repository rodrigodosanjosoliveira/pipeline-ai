# Security Policy

## Supported Versions

We maintain security fixes for the latest stable release in the `v0.x` line and for the `main` branch:

| Version | Supported |
| --- | --- |
| `v0.18.x` / `main` | :white_check_mark: Yes |
| `< v0.18.0` | :x: No |

## Reporting a Vulnerability

**Please do not open public issues to report security vulnerabilities.**

If you discover a security flaw in `pipeline-ai` (for example: credential leaks in logs/CLI/MCP, `PreToolUse` hook bypasses, validation flaws in `pipeline-validate`, or CI workflow vulnerabilities):

1. Use the **Report a vulnerability** feature under the **Security → Advisories** tab of this GitHub repository:
   `https://github.com/rodrigodosanjosoliveira/pipeline-ai/security/advisories/new`
2. Include in your description:
   - Clear steps to reproduce the issue;
   - `pipeline-ai` version and environment (OS / Go version);
   - Estimated impact and, if possible, a suggested mitigation.

### Response Timeline

- **Acknowledgment:** within 72 hours.
- **Triage and assessment:** within 7 calendar days.
- **Fix and coordinated disclosure:** as soon as the fix is validated and published in a release.

## Native Project Security Controls

`pipeline-ai` enforces defensive practices that are continuously verified:

- **Zero external dependencies in `go.mod`:** 100% Go stdlib to minimize the supply-chain attack surface.
- **`govulncheck` sensor (`pipeline-ai sensor -vuln`):** audits reachable vulnerabilities in the call graph.
- **Mandatory secret redaction (`SEC-03`):** keys (`GEMINI_API_KEY`, `JEV_API_KEY`, `KRONK_API_KEY`, `PIPELINE_SEMANTIC_API_KEY`) are sent exclusively via HTTP headers (never in URLs) and redacted with `[REDACTED]` in error messages.
- **Security surface (`security_surface_paths`):** changes to `go.mod`, `go.sum`, or `.github/workflows/` require a formal security audit (`require_security: true`) in `pipeline-validate`.
- **Per-agent file-pattern RBAC & PreToolUse hardening (`agent_permissions`, `immutable_paths`):** protects `.pipeline-ai.json`, `.agents/hooks.json`, and `.pipeline-state/active-delivery.json` by default across root, scaffold templates, and examples; covers all 14 edit tools with multi-key path extraction and destructive ancestor guards; enforces explicit `deny`-over-`allow` glob rules with asymmetric Unicode case-sensitivity (`deny` case-folded, `allow` strictly case-sensitive), POSIX left-to-right symlink resolution with a 40-hop fail-closed loop limit, target-path/symlink-target config discovery, and `pipeline-ai doctor` Governance Hardening diagnostics.
- **Tamper-evident SHA-256 hook audit log (`hook_audit` + `pipeline-ai metrics audit`):** records append-only hash-chained `PreToolUse` decisions coordinated across concurrent processes via pure Go OS file locking (`flock` on Unix, `LockFileEx` on Windows), hardened with `O_NOFOLLOW|O_NONBLOCK` and post-open `IsRegular()` TOCTOU/FIFO checks, intrinsic self-tampering protection, root-contained parent/intermediate directory symlink refusal, and case-insensitive bounded rotated backup verification (`.1..N`).
- **MCP Server Root-Containment & Fail-Closed Hardening (`DEL-075`):** enforces `resolveContainedDir` (NUL-byte, UNC `//`, non-absolute Windows drive, and 40-hop symlink containment), root-bounded `loadContainedConfig` (`os.Lstat` pre-I/O symlink/non-regular `.pipeline-ai.json` refusal), `checkQueuePathSafety` on `.pipeline-state` and `queue.json`, 20-second subprocess timeouts with `GH_TOKEN`/`GITHUB_TOKEN`/`GH_ENTERPRISE_TOKEN` redaction, bounded typed argument parsing (`strings.Count` pre-split cap), root-contained `pipeline_metrics_audit` via `audit.SummarizeFileInRoot` with zero side-effect files, and continuous fuzzing via `FuzzMCPParityTools`.
