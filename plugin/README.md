# Pipeline-AI Plugin for Antigravity

Official **Pipeline-AI** plugin for native integration with the Antigravity / Gemini CLI ecosystem.

## What's Included

- **Antigravity Manifest**: Formal configuration and suggested prompts in `plugin.json`.
- **MCP Server**: Stdio MCP integration (`pipeline-ai mcp`) exposed via `mcp_config.json`.
- **Lifecycle Hooks**: `hooks.json` with `PreToolUse` (deterministic block on direct edits) and `PostToolUse` (`gofmt`).
- **17 Specialized Skills**: Complete catalog with specialized instructions covering triage, architecture, tests, implementation, code review, security, PR resolution, and delivery.
- **Consolidated Rules**: Invariants, governance, and handoff contracts in `rules/AGENTS.md`.

## How to Install

### Via the Pipeline-AI CLI

```bash
pipeline-ai plugin install
```

By default, plugin files are installed into the user's plugins directory (`~/.gemini/config/plugins/pipeline-ai` or the target specified via `-target`).

### Integrity Verification

To validate bundle integrity before installation:

```bash
pipeline-ai plugin verify -dir ./plugin
```

## Bundle Structure

```text
plugin/
├── plugin.json       # Official plugin manifest
├── mcp_config.json   # MCP server configuration
├── hooks.json        # PreToolUse and PostToolUse hooks
├── rules/
│   └── AGENTS.md     # Governance and consolidated rules
├── skills/           # 17 specialized skills
├── assets/
│   └── logo.svg      # Vector project logo
└── README.md         # This documentation
```
