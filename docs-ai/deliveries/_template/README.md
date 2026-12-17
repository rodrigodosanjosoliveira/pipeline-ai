# Delivery Report Template

Copy `report.md` to `docs-ai/deliveries/{DELIVERY_ID}/report.md` and fill it in.

## Conditional Sections

The template starts with all optional flags disabled. When a flag is enabled,
the corresponding section becomes mandatory and **must not** be filled with `N/A`:

| Flag | Section to Add |
|---|---|
| `require_security: true` | `# Security` |
| `require_migration: true` | `# Migration` |
| `require_performance: true` | `# Performance` |
| `require_rollback: true` | `# Rollback Plan` |

`require_security` does not rely on triage remembering to set it: the validator
enables the requirement automatically whenever the diff touches
`security_surface_paths` in `.pipeline-ai.json`.

## What the Validator Rejects

- Empty or missing required front matter fields
- Missing or empty required sections
- Conditional section marked as `N/A` while its flag is enabled
- Unchecked checklist items
- Delivery not registered in `INDEX.md`
- Uppercase markers: `TODO`, `TBD`, `FIXME`, `XXX`, `HACK`, `WIP`
- Placeholder phrases (e.g., "to be defined", "to be filled", "lorem ipsum")
- Diff touching the security surface with `require_security` disabled

Code markers match **uppercase whole words only**. Normal prose does not
trigger false positives.

## Usage

```bash
go tool pipeline-validate docs-ai/deliveries/{DELIVERY_ID}/report.md
```
