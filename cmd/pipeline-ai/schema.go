package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// FlagSchema describes a command-line flag for agent introspection.
type FlagSchema struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Default     any      `json:"default"`
	Required    bool     `json:"required"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
}

// EnvVarSchema describes an environment variable recognized by the CLI.
type EnvVarSchema struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Default     string `json:"default"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// CommandSchema describes a CLI subcommand, its flags, and its output contract.
type CommandSchema struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Usage        string         `json:"usage"`
	SupportsJSON bool           `json:"supports_json"`
	Flags        []FlagSchema   `json:"flags"`
	OutputSchema map[string]any `json:"output_schema"`
}

// CLISchema describes the full CLI catalog for deterministic discovery by agents.
type CLISchema struct {
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	GlobalFlags []FlagSchema    `json:"global_flags"`
	EnvVars     []EnvVarSchema  `json:"env_vars"`
	Commands    []CommandSchema `json:"commands"`
}

func buildCLISchema() CLISchema {
	return CLISchema{
		Name:        "pipeline-ai",
		Version:     version,
		Description: "Deterministic governance toolkit, autonomous orchestration, runner, and DORA telemetry for multi-agent AI workflows.",
		GlobalFlags: []FlagSchema{
			{
				Name:        "-agent",
				Type:        "bool",
				Default:     false,
				Required:    false,
				Description: "Enable agent mode (structured JSON output, disables interactive prompts)",
			},
			{
				Name:        "-no-agent",
				Type:        "bool",
				Default:     false,
				Required:    false,
				Description: "Force interactive human mode (ignores environment variables)",
			},
			{
				Name:        "-schema",
				Type:        "bool",
				Default:     false,
				Required:    false,
				Description: "Emit the JSON schema for the CLI or specified command without side effects",
			},
		},
		EnvVars: []EnvVarSchema{
			{
				Name:        "PIPELINE_AGENT_MODE",
				Type:        "bool",
				Default:     "false",
				Required:    false,
				Description: "Enable or disable agent mode via environment (1/true/0/false)",
			},
			{
				Name:        "AI_AGENT",
				Type:        "bool",
				Default:     "false",
				Required:    false,
				Description: "Alternative environment variable to detect AI agent execution",
			},
			{
				Name:        "GEMINI_API_KEY",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "API key for semantic evaluation with the Gemini provider",
			},
			{
				Name:        "PIPELINE_SEMANTIC_PROVIDER",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Default provider for semantic evaluation ('jev', 'gemini', or 'kronk')",
			},
			{
				Name:        "PIPELINE_SEMANTIC_ENDPOINT",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Default HTTP endpoint for the semantic sensor",
			},
			{
				Name:        "PIPELINE_SEMANTIC_API_KEY",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Default API key for the semantic sensor",
			},
			{
				Name:        "JEV_ENDPOINT",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Legacy HTTP endpoint for the Jev semantic server",
			},
			{
				Name:        "JEV_API_KEY",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Legacy API key for the Jev semantic server",
			},
			{
				Name:        "KRONK_ENDPOINT",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "HTTP endpoint for the local Kronk semantic server",
			},
			{
				Name:        "KRONK_MODEL",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Default model for semantic evaluation via Kronk",
			},
			{
				Name:        "KRONK_API_KEY",
				Type:        "string",
				Default:     "",
				Required:    false,
				Description: "Optional API key (Bearer) for the Kronk server",
			},
		},
		Commands: []CommandSchema{
			{
				Name:         "version",
				Description:  "Display the installed pipeline-ai version",
				Usage:        "pipeline-ai version [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "json", Type: "bool", Default: false, Description: "Output the version in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":    map[string]any{"type": "string"},
						"version": map[string]any{"type": "string"},
					},
				},
			},
			{
				Name:         "init",
				Description:  "Initialize a new project using the pipeline-ai pattern",
				Usage:        "pipeline-ai init [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "name", Type: "string", Default: "", Required: true, Description: "Project name (required)"},
					{Name: "type", Type: "string", Default: "", Description: "Project format", Enum: []string{"desktop", "api", "cli"}},
					{Name: "db", Type: "string", Default: "postgres", Description: "Database", Enum: []string{"postgres", "mongo", "dynamo"}},
					{Name: "module", Type: "string", Default: "", Description: "Go module path (e.g., github.com/user/repo)"},
					{Name: "dir", Type: "string", Default: ".", Description: "Target directory"},
					{Name: "summary", Type: "string", Default: "", Description: "One-sentence description of the project"},
					{Name: "no-git", Type: "bool", Default: false, Description: "Skip Git repository initialization"},
					{Name: "non-interactive", Type: "bool", Default: false, Description: "Disable interactive prompts"},
					{Name: "dry-run", Type: "bool", Default: false, Description: "Simulate the operation and list affected files without writing to disk"},
					{Name: "json", Type: "bool", Default: false, Description: "Output result in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"dir":           map[string]any{"type": "string"},
						"created_files": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "doctor",
				Description:  "Diagnose local environment and project configuration",
				Usage:        "pipeline-ai doctor [-dir <path>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Root directory of the project to check"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured diagnostic report in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":     map[string]any{"type": "boolean"},
						"checks": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "validate",
				Description:  "Validate the delivery report and security safeguards before opening a PR",
				Usage:        "pipeline-ai validate [-base <ref>] [-no-git] [-json] <report-path.md>",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "base", Type: "string", Default: "", Description: "Git reference for the diff"},
					{Name: "no-git", Type: "bool", Default: false, Description: "Skip git-dependent checks"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured result in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":     map[string]any{"type": "boolean"},
						"errors": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "handoff",
				Description:  "Validate integrity and contracts of handoff blocks",
				Usage:        "pipeline-ai handoff validate [-json] <file-or-string>",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "json", Type: "bool", Default: false, Description: "Output structured result in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":     map[string]any{"type": "boolean"},
						"errors": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "run",
				Description:  "Run the integrated governance gate suite (doctor, sensor, validate)",
				Usage:        "pipeline-ai run [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
					{Name: "delivery", Type: "string", Default: "", Description: "Delivery ID to validate (e.g., DEL-001)"},
					{Name: "report", Type: "string", Default: "", Description: "Path to the delivery report"},
					{Name: "no-git", Type: "bool", Default: false, Description: "Skip git-dependent checks"},
					{Name: "base", Type: "string", Default: "", Description: "Git reference for the diff"},
					{Name: "max-output-bytes", Type: "int", Default: 65536, Description: "Maximum output byte limit for sensors"},
					{Name: "vuln", Type: "bool", Default: false, Description: "Include govulncheck audit in the sensor stage"},
					{Name: "semantic-gate", Type: "bool", Default: false, Description: "Run optional semantic gate (YAGNI) after validation"},
					{Name: "json", Type: "bool", Default: false, Description: "Output consolidated results in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":          map[string]any{"type": "boolean"},
						"delivery_id": map[string]any{"type": "string"},
						"overall":     map[string]any{"type": "string"},
						"steps":       map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "sync",
				Description:  "Sync skills, rules, and hooks under .agents/ from embedded templates",
				Usage:        "pipeline-ai sync [-dir <path>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Root directory of the project to sync"},
					{Name: "dry-run", Type: "bool", Default: false, Description: "Simulate the operation and list affected files without writing to disk"},
					{Name: "json", Type: "bool", Default: false, Description: "Output result in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":            map[string]any{"type": "boolean"},
						"updated_files": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "delivery",
				Description:  "Manage the active delivery lifecycle (open, close, status)",
				Usage:        "pipeline-ai delivery <open|close|status> [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
					{Name: "task", Type: "string", Default: "", Description: "Task code (open subcommand)"},
					{Name: "ttl", Type: "string", Default: "168h", Description: "Time-to-live duration (open subcommand)"},
					{Name: "worktree", Type: "bool", Default: false, Description: "Create an isolated git worktree for the delivery (open subcommand)"},
					{Name: "remove-worktree", Type: "bool", Default: false, Description: "Remove the git worktree associated with the active delivery (close subcommand)"},
					{Name: "json", Type: "bool", Default: false, Description: "Output status in JSON format (status subcommand)"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"delivery_id":   map[string]any{"type": "string"},
						"task":          map[string]any{"type": "string"},
						"status":        map[string]any{"type": "string"},
						"worktree_path": map[string]any{"type": "string"},
						"branch":        map[string]any{"type": "string"},
					},
				},
			},
			{
				Name:         "module",
				Description:  "Manage optional pipeline modules (list, enable, disable)",
				Usage:        "pipeline-ai module <list|enable|disable> [name] [-dir <path>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
					{Name: "json", Type: "bool", Default: false, Description: "Output module list in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"modules": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "sensor",
				Description:  "Run quality sensors (fmt, vet, test) with structured output",
				Usage:        "pipeline-ai sensor [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Root directory of the project to analyze"},
					{Name: "max-output-bytes", Type: "int", Default: 65536, Description: "Maximum output byte limit per sensor"},
					{Name: "verbose-output", Type: "bool", Default: false, Description: "Preserve verbose logs from passing tests up to the byte limit"},
					{Name: "vuln", Type: "bool", Default: false, Description: "Run vulnerability audit (govulncheck ./...)"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured results in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":      map[string]any{"type": "boolean"},
						"sensors": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "metrics",
				Description:  "Display DORA engineering, governance, and hook audit metrics (summary, list, audit)",
				Usage:        "pipeline-ai metrics <summary|list|audit> [-dir <path>] [-window <days>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
					{Name: "window", Type: "float64", Default: 0.0, Description: "Calculation window in days (optional)"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured results in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"summary":    map[string]any{"type": "object"},
						"events":     map[string]any{"type": "array"},
						"hook_audit": map[string]any{"type": "object"},
					},
				},
			},
			{
				Name:         "dashboard",
				Description:  "Generate and render an interactive HTML engineering and metrics dashboard",
				Usage:        "pipeline-ai dashboard [-dir <path>] [-output <file.html>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
					{Name: "output", Type: "string", Default: "", Description: "File path to write the HTML dashboard"},
					{Name: "json", Type: "bool", Default: false, Description: "Output dashboard data in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"generated_at": map[string]any{"type": "string"},
						"metrics":      map[string]any{"type": "object"},
					},
				},
			},
			{
				Name:         "mcp",
				Description:  "Run the MCP server over stdio (JSON-RPC 2.0)",
				Usage:        "pipeline-ai mcp [-dir <path>]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"jsonrpc": map[string]any{"type": "string"},
						"result":  map[string]any{"type": "object"},
					},
				},
			},
			{
				Name:         "plugin",
				Description:  "Manage the Antigravity plugin bundle and installation (verify, install)",
				Usage:        "pipeline-ai plugin <verify|install> [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: "plugin", Description: "Plugin bundle directory"},
					{Name: "src", Type: "string", Default: "plugin", Description: "Source directory of the bundle (install subcommand)"},
					{Name: "target", Type: "string", Default: "", Description: "Installation target directory (install subcommand)"},
					{Name: "dry-run", Type: "bool", Default: false, Description: "Simulate the operation and list affected files without writing to disk"},
					{Name: "json", Type: "bool", Default: false, Description: "Output result in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":    map[string]any{"type": "boolean"},
						"files": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "eval",
				Description:  "Submit a calibrated semantic evaluation (System One / Jev / Gemini)",
				Usage:        "pipeline-ai eval [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "state", Type: "string", Default: "", Description: "File path or state string to evaluate"},
					{Name: "question", Type: "string", Default: "", Description: "Semantic question or criterion to evaluate"},
					{Name: "preset", Type: "string", Default: "", Description: "Calibrated semantic preset (e.g., yagni, minimalism, ponytail)"},
					{Name: "presets", Type: "string", Default: "", Description: "Comma-separated list of semantic presets for batch evaluation (e.g., yagni,minimalism)"},
					{Name: "threshold", Type: "float64", Default: 0.8, Description: "Minimum required confidence score (0.0 to 1.0)"},
					{Name: "mode", Type: "string", Default: "noul", Description: "Evaluation mode", Enum: []string{"noul", "choice", "score"}},
					{Name: "choices", Type: "string", Default: "", Description: "Comma-separated options for -mode choice"},
					{Name: "max-score", Type: "float64", Default: 10.0, Description: "Maximum score for -mode score"},
					{Name: "dir", Type: "string", Default: ".", Description: "Root directory for recording telemetry"},
					{Name: "json", Type: "bool", Default: false, Description: "Output in structured JSON format"},
					{Name: "endpoint", Type: "string", Default: "", Description: "HTTP endpoint for the semantic sensor (Jev)"},
					{Name: "api-key", Type: "string", Default: "", Description: "API key for the semantic sensor"},
					{Name: "timeout", Type: "duration", Default: "10s", Description: "Timeout for the evaluation request"},
					{Name: "provider", Type: "string", Default: "", Description: "Semantic provider", Enum: []string{"jev", "gemini", "kronk"}},
					{Name: "model", Type: "string", Default: "", Description: "Model for semantic evaluation"},
					{Name: "thinking-level", Type: "string", Default: "", Description: "Thinking level for Gemini", Enum: []string{"low", "medium", "high"}},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ok":         map[string]any{"type": "boolean"},
						"answer":     map[string]any{"type": "string"},
						"confidence": map[string]any{"type": "number"},
						"provider":   map[string]any{"type": "string"},
					},
				},
			},
			{
				Name:         "debt",
				Description:  "List deliberate shortcuts (// shortcut:) with limits and upgrade triggers",
				Usage:        "pipeline-ai debt [-dir <path>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "dir", Type: "string", Default: ".", Description: "Root directory of the project to analyze"},
					{Name: "json", Type: "bool", Default: false, Description: "Output shortcut inventory in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"count":     map[string]any{"type": "integer"},
						"shortcuts": map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "triage",
				Description:  "Deterministically classify requests (zero-token) for type, security, modules, and clarity",
				Usage:        "pipeline-ai triage classify [-text <desc>] [-paths <a,b>] [-labels <x,y>] [-dir <path>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "text", Type: "string", Default: "", Description: "Textual description of the request"},
					{Name: "paths", Type: "string", Default: "", Description: "Comma-separated list of affected paths"},
					{Name: "labels", Type: "string", Default: "", Description: "Comma-separated list of labels"},
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory for loading .pipeline-ai.json"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured classification in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"type":              map[string]any{"type": "string"},
						"require_security":  map[string]any{"type": "boolean"},
						"security_reasons":  map[string]any{"type": "array"},
						"suggested_modules": map[string]any{"type": "array"},
						"suggested_skills":  map[string]any{"type": "array"},
						"clarity_gate":      map[string]any{"type": "object"},
						"needs_llm":         map[string]any{"type": "boolean"},
						"matched_rules":     map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "pr",
				Description:  "Collect and classify Pull Request comments and status checks via gh CLI",
				Usage:        "pipeline-ai pr comments [-pr <num>] [-dir <path>] [-max-body-chars <n>] [-json]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "pr", Type: "int", Default: 0, Description: "Pull Request number (optional; defaults to current branch's PR)"},
					{Name: "dir", Type: "string", Default: ".", Description: "Repository root directory"},
					{Name: "max-body-chars", Type: "int", Default: 500, Description: "Maximum character limit per comment body"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured report in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pr_number":      map[string]any{"type": "integer"},
						"title":          map[string]any{"type": "string"},
						"url":            map[string]any{"type": "string"},
						"total_comments": map[string]any{"type": "integer"},
						"blockers":       map[string]any{"type": "integer"},
						"suggestions":    map[string]any{"type": "integer"},
						"questions":      map[string]any{"type": "integer"},
						"nitpicks":       map[string]any{"type": "integer"},
						"failing_checks": map[string]any{"type": "integer"},
						"truncated":      map[string]any{"type": "boolean"},
						"comments":       map[string]any{"type": "array"},
						"checks":         map[string]any{"type": "array"},
					},
				},
			},
			{
				Name:         "queue",
				Description:  "Manage the prioritized agent task queue with circuit breaker (add, next, done, fail, list)",
				Usage:        "pipeline-ai queue <add|next|done|fail|list> [flags]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "id", Type: "string", Default: "", Description: "Unique task identifier (add, done, fail)"},
					{Name: "title", Type: "string", Default: "", Description: "Descriptive task title (add)"},
					{Name: "kind", Type: "string", Default: "implement", Description: "Task priority kind (add)", Enum: []string{"resolve_pr", "finalize", "implement"}},
					{Name: "max-attempts", Type: "int", Default: 3, Description: "Maximum attempts before circuit breaker marks task as blocked (add)"},
					{Name: "claim", Type: "bool", Default: false, Description: "Mark the next selected task as in_progress (next)"},
					{Name: "reason", Type: "string", Default: "", Description: "Failure reason recorded for the task (fail)"},
					{Name: "dir", Type: "string", Default: ".", Description: "Project root directory"},
					{Name: "json", Type: "bool", Default: false, Description: "Output structured result in JSON format"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":           map[string]any{"type": "string"},
						"title":        map[string]any{"type": "string"},
						"kind":         map[string]any{"type": "string"},
						"status":       map[string]any{"type": "string"},
						"attempts":     map[string]any{"type": "integer"},
						"max_attempts": map[string]any{"type": "integer"},
						"last_error":   map[string]any{"type": "string"},
						"tasks":        map[string]any{"type": "array"},
						"stats":        map[string]any{"type": "object"},
					},
				},
			},
			{
				Name:         "schema",
				Description:  "Emit the CLI introspection JSON schema for the whole CLI or a specific command",
				Usage:        "pipeline-ai schema [command]",
				SupportsJSON: true,
				Flags: []FlagSchema{
					{Name: "json", Type: "bool", Default: false, Description: "Output the schema in JSON format (default behavior)"},
				},
				OutputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":         map[string]any{"type": "string"},
						"version":      map[string]any{"type": "string"},
						"global_flags": map[string]any{"type": "array"},
						"env_vars":     map[string]any{"type": "array"},
						"commands":     map[string]any{"type": "array"},
					},
				},
			},
		},
	}
}

func runSchema(args []string, stdout, stderr io.Writer) int {
	var target string
	for _, a := range args {
		if a == "-json" || a == "--json" {
			continue
		}
		if target == "" {
			target = strings.ToLower(strings.TrimSpace(a))
		}
	}

	schema := buildCLISchema()

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")

	if target == "" {
		if err := enc.Encode(schema); err != nil {
			fmt.Fprintf(stderr, "pipeline-ai schema: failed to encode JSON: %v\n", err)
			return 1
		}
		return 0
	}

	for _, cmd := range schema.Commands {
		if cmd.Name == target {
			if err := enc.Encode(cmd); err != nil {
				fmt.Fprintf(stderr, "pipeline-ai schema: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}
	}

	errMsg := fmt.Sprintf("unknown command for schema: %q", target)
	hint := "Run 'pipeline-ai schema' to list all available commands."
	_ = enc.Encode(map[string]any{
		"ok":    false,
		"error": errMsg,
		"hint":  hint,
	})
	fmt.Fprintf(stderr, "pipeline-ai schema: %s\n%s\n", errMsg, hint)
	return 1
}
