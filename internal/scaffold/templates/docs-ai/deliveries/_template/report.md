---
delivery_id: {{DEL-NNN}}
task_code: {{TASK-NNN}}
title: {{one-line imperative summary}}
status: draft
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Context

{{Why this delivery exists. Describe the problem, not the solution.}}

# Scope

{{What is in scope. Copied from the pm-triage handoff.}}

**Out of scope:**
{{What is deliberately excluded. Copied from the same handoff.}}

# Implementation

{{The approach taken and why. If it diverged from what architecture defined,
explain it here.}}

**Modified files:**
- `{{path}}` — {{what changed}}

# Tests

**Gates:**

```
$ gofmt -l .
{{actual output}}

$ go build ./...
{{actual output}}

$ go vet ./...
{{actual output}}

$ go test ./...
{{actual output}}
```

**Scope coverage:**

| Scope item | Covering test |
|---|---|
| {{item}} | `{{TestX}}` in `{{file}}` |

# Code Review

**Blockers:** {{none, or list with [file:line]}}

**Accepted suggestions:** {{what was adjusted}}

**Declined suggestions:** {{what was not changed, and why}}

# Rollback Plan

{{Required if require_rollback=true or mandated by project policy. Describe rollback steps, operational commands, and impact.}}

# Final Checklist

- [ ] `gofmt -l .` produces no output
- [ ] `go build ./...` clean
- [ ] `go vet ./...` clean
- [ ] `go test ./...` passing
- [ ] Scope covered by tests
- [ ] Nothing from out-of-scope was implemented
- [ ] Documentation for touched modules updated
- [ ] Delivery registered in INDEX.md
