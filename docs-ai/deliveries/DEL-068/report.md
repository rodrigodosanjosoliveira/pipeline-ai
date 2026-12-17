---
delivery_id: DEL-068
task_code: TASK-068
title: English Pipeline Diagram (pipeline-ai.png), GitHub About Metadata & Full Documentation Freshness Sync
type: docs
status: completed
require_security: false
require_migration: false
require_performance: false
date: 2026-12-17
---

# Context

Following the full English migration (`DEL-067`), a post-merge documentation audit identified three remaining gaps:
1. GitHub repository metadata (About description and homepage URL) was still in Portuguese and lacked the GitHub Pages Interactive Guide URL.
2. `docs-ai/pipeline-ai.png` still displayed Portuguese labels while its source diagram (`docs-ai/pipeline-flow.mmd`) was already in English.
3. Several core documentation files had accumulated drift relative to `v0.14.0`–`v0.15.0` capabilities: `README.md` omitted `triage`, `pr`, `queue`, and `schema` from its top CLI table, still referenced 16 skills instead of 17 (`pr-resolver` missing), had an outdated `delivery open` positional example and an incorrect `pipeline_validate_handoff` parameter name (`contract` instead of `content`); root `AGENTS.md` still had uninterpolated template placeholders; `docs-ai/03-MODULE-QUICK-MAP.md` mapped only 5 of the 23 packages/commands; `docs-ai/PROJECT-CREATION-GUIDE.md` omitted 5 skills and `CLAUDE.md`; and `docs-ai/articles/article-gemini-4-hydrogen-pipeline-ai-devto.md` had a broken relative image link after archiving PT-BR assets under `pt-br/`.

# Scope

- Update GitHub repository About description (in English), set `homepageUrl` to `https://rodrigodosanjosoliveira.github.io/pipeline-ai/`, and add `mcp-server` and `dora-metrics` topics via `gh repo edit`.
- Regenerate `docs-ai/pipeline-ai.png` as a crisp 2x Retina English diagram faithfully reflecting `docs-ai/pipeline-flow.mmd`.
- Synchronize `README.md` with all 20 CLI subcommands, all 17 skills (adding `pr-resolver`), accurate `delivery open -worktree`, `triage classify`, `pr comments`, and `queue` usage examples, and the exact `pipeline_validate_handoff` parameters (`content`, `file`).
- Replace template placeholders in root `AGENTS.md` with `pipeline-ai`'s real project metadata.
- Expand Section 4 of `docs-ai/03-MODULE-QUICK-MAP.md` to document all 4 `cmd/` binaries and all 19 `internal/` packages.
- Update `docs-ai/PROJECT-CREATION-GUIDE.md` to standardize on `pipeline-ai init` (with `-non-interactive`, `-dry-run`, `-json`), list all 17 scaffolded skills, and include `CLAUDE.md`.
- Fix the broken relative infographic path in `docs-ai/articles/article-gemini-4-hydrogen-pipeline-ai-devto.md`.
- Register `DEL-068` in `docs-ai/deliveries/INDEX.md`.

**Out of scope:**
- Version bump / release tag (`v0.16.0` or `v1.0.0`) — deferred to a dedicated release delivery.
- Go production or test code changes (`cmd/` and `internal/` untouched).

# Implementation

1. Updated repository metadata via `gh repo edit` (`description`, `homepage`, and topics `mcp-server`, `dora-metrics`).
2. Rendered a 2x Retina SVG-to-PNG diagram at `docs-ai/pipeline-ai.png` via headless Chromium/Playwright matching `docs-ai/pipeline-flow.mmd` and visually verified typography and layout.
3. Updated `README.md`, `AGENTS.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs-ai/PROJECT-CREATION-GUIDE.md`, and `docs-ai/articles/article-gemini-4-hydrogen-pipeline-ai-devto.md`.
4. Audited all active markdown/template/HTML files across the repository, confirming `0` broken relative links and `0` stale `16 skills` references.

# Tests

**Gates:**

```text
$ test -z "$(gofmt -l .)" && go build ./... && go vet ./... && go test -race ./...
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai	5.515s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config	1.107s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp	3.150s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin	1.095s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold	1.230s
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage	(cached)
ok  	github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate	(cached)

$ python3 docs link & stale-count audit
BROKEN_LINKS: 0 []
STALE_16_SKILLS: 0 []
```

# Code Review

**Blockers:** None.

**Accepted suggestions:**
- Verified CLI flags in `cmd/pipeline-ai/main.go` and MCP parameter names in `internal/mcp/server.go` directly before updating `README.md` examples (`delivery open -task ... -ttl ... -worktree`, `pipeline_validate_handoff` `content` parameter).
- Visually inspected the regenerated `docs-ai/pipeline-ai.png` to confirm zero overlaps or typos.

**Rejected suggestions:** None.

# Final Checklist

- [x] `gofmt -l .` produced no output
- [x] `go build ./...` passed cleanly
- [x] `go vet ./...` passed cleanly
- [x] `go test -race ./...` passed across all packages
- [x] Scope covered by automated link/count checks and visual inspection
- [x] Out-of-scope items were respected (no version bump or Go code changes)
- [x] Documentation updated and verified across all touched files
- [x] Delivery registered in `docs-ai/deliveries/INDEX.md`
