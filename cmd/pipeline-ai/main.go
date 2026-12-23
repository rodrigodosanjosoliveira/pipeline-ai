// Command pipeline-ai is the unified CLI for the pipeline-ai agent governance toolkit.
//
// Supported subcommands:
//   - init: initialize a new project using the pipeline-ai pattern (desktop, api, or cli)
//   - hook: run the PreToolUse hook that blocks direct edits to protected paths
//   - validate: validate delivery reports and git safeguards
//   - sync: sync/update skills and rules (.agents/) in existing projects
//   - delivery: manage the active delivery lifecycle (open, close, status)
//   - sensor: run structured project quality sensors (-json supported)
//   - module: manage optional modules (list, enable, disable)
//   - doctor: diagnose the local environment and project configuration
//   - version: display the installed version
//   - help: display help message
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/hook"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/mcp"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/plugin"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate"
)

const version = "v0.17.0"

func main() {
	os.Exit(runWithStdin(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithStdin(args, os.Stdin, stdout, stderr)
}

func isTTY(v any) bool {
	f, ok := v.(*os.File)
	if !ok || f == nil {
		return false
	}
	stat, err := f.Stat()
	return err == nil && (stat.Mode()&os.ModeCharDevice) != 0
}

func extractAgentMode(args []string) (bool, []string) {
	hasExplicitFlag := false
	flagAgent := false
	var filtered []string

	for _, arg := range args {
		switch arg {
		case "-agent", "--agent":
			hasExplicitFlag = true
			flagAgent = true
		case "-no-agent", "--no-agent":
			hasExplicitFlag = true
			flagAgent = false
		default:
			filtered = append(filtered, arg)
		}
	}

	if hasExplicitFlag {
		return flagAgent, filtered
	}

	parseEnvBool := func(v string) (bool, bool) {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true":
			return true, true
		case "0", "false":
			return false, true
		default:
			return false, false
		}
	}

	if val := os.Getenv("PIPELINE_AGENT_MODE"); val != "" {
		if b, ok := parseEnvBool(val); ok {
			return b, filtered
		}
	}

	if val := os.Getenv("AI_AGENT"); val != "" {
		if b, ok := parseEnvBool(val); ok {
			return b, filtered
		}
	}

	return false, filtered
}

func extractSchemaFlag(args []string) (bool, []string) {
	schemaMode := false
	var filtered []string

	for _, arg := range args {
		switch arg {
		case "-schema", "--schema":
			schemaMode = true
		default:
			filtered = append(filtered, arg)
		}
	}

	return schemaMode, filtered
}

func runVersion(args []string, agentMode bool, stdout io.Writer) int {
	asJSON := false
	for _, a := range args {
		if a == "-json" || a == "--json" {
			asJSON = true
			break
		}
	}

	if asJSON || agentMode {
		enc := json.NewEncoder(stdout)
		_ = enc.Encode(struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}{
			Name:    "pipeline-ai",
			Version: version,
		})
		return 0
	}

	fmt.Fprintf(stdout, "pipeline-ai %s\n", version)
	return 0
}

func runWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	agentMode, args := extractAgentMode(args)
	schemaMode, args := extractSchemaFlag(args)
	if schemaMode {
		return runSchema(args, stdout, stderr)
	}

	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	cmdArgs := args[1:]

	switch cmd {
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0

	case "version", "-v", "--version":
		return runVersion(cmdArgs, agentMode, stdout)

	case "hook":
		return hook.Run(stdin, stdout, stderr)

	case "validate":
		return runValidate(cmdArgs, agentMode, stdout, stderr)

	case "handoff":
		return runHandoff(cmdArgs, agentMode, stdout, stderr)

	case "run":
		return runRun(cmdArgs, agentMode, stdout, stderr)

	case "init":
		return runInit(cmdArgs, stdin, agentMode, stdout, stderr)

	case "sync":
		return runSync(cmdArgs, agentMode, stdout, stderr)

	case "delivery":
		return runDelivery(cmdArgs, agentMode, stdout, stderr)

	case "doctor":
		return runDoctor(cmdArgs, agentMode, stdout, stderr)

	case "module":
		return runModule(cmdArgs, agentMode, stdout, stderr)

	case "sensor":
		return runSensor(cmdArgs, agentMode, stdout, stderr)

	case "metrics":
		return runMetrics(cmdArgs, agentMode, stdout, stderr)

	case "dashboard":
		return runDashboard(cmdArgs, agentMode, stdout, stderr)

	case "mcp":
		return runMCP(cmdArgs, stdin, stdout, stderr)

	case "plugin":
		return runPlugin(cmdArgs, agentMode, stdout, stderr)

	case "eval":
		return runEval(cmdArgs, stdin, agentMode, stdout, stderr)

	case "debt":
		return runDebt(cmdArgs, agentMode, stdout, stderr)

	case "triage":
		return runTriage(cmdArgs, agentMode, stdout, stderr)

	case "pr":
		return runPR(cmdArgs, agentMode, stdout, stderr)

	case "queue":
		return runQueue(cmdArgs, agentMode, stdout, stderr)

	case "schema":
		return runSchema(cmdArgs, stdout, stderr)

	default:
		sug := suggestCommand(cmd)
		errMsg := fmt.Sprintf("pipeline-ai: unknown command: %q", cmd)
		cause := "The provided subcommand does not match any registered CLI command."
		hint := "Run 'pipeline-ai schema' or 'pipeline-ai help' to list available commands."
		fixCmd := "pipeline-ai schema"
		if sug != "" {
			hint = fmt.Sprintf("Did you mean '%s'? Run 'pipeline-ai schema' to list commands.", sug)
			fixCmd = fmt.Sprintf("pipeline-ai %s", sug)
		}
		return writeCLIError(stdout, stderr, agentMode, errMsg, cause, hint, fixCmd)
	}
}

var knownCommands = []string{
	"init", "doctor", "validate", "handoff", "run", "sync",
	"delivery", "module", "sensor", "metrics", "dashboard", "mcp",
	"plugin", "eval", "debt", "triage", "pr", "queue", "schema", "version", "help",
}

func suggestCommand(input string) string {
	norm := strings.ToLower(strings.TrimSpace(input))
	if norm == "" {
		return ""
	}

	bestCmd := ""
	bestDist := -1
	for _, cmd := range knownCommands {
		dist := levenshteinDistance(norm, cmd)
		maxDist := 2
		if len(cmd) >= 7 || len(norm) >= 7 {
			maxDist = 3
		}
		if len(norm) >= 3 && strings.HasPrefix(cmd, norm) && dist > maxDist {
			dist = maxDist
		}
		if dist <= maxDist && (bestDist == -1 || dist < bestDist) {
			bestDist = dist
			bestCmd = cmd
		}
	}
	return bestCmd
}

func levenshteinDistance(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func writeCLIError(stdout, stderr io.Writer, asJSON bool, errMsg, cause, hint, fixCmd string) int {
	if errMsg != "" {
		fmt.Fprintln(stderr, errMsg)
	}
	if cause != "" {
		fmt.Fprintf(stderr, "Cause: %s\n", cause)
	}
	if hint != "" {
		fmt.Fprintf(stderr, "Hint: %s\n", hint)
	}
	if fixCmd != "" {
		fmt.Fprintf(stderr, "Suggested command: %s\n", fixCmd)
	}
	if asJSON {
		payload := struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			Cause      string `json:"cause,omitempty"`
			Hint       string `json:"hint,omitempty"`
			FixCommand string `json:"fix_command,omitempty"`
		}{
			OK:         false,
			Error:      errMsg,
			Cause:      cause,
			Hint:       hint,
			FixCommand: fixCmd,
		}
		_ = json.NewEncoder(stdout).Encode(payload)
	}
	return 1
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: pipeline-ai <command> [arguments]")
	fmt.Fprintln(w, "       pipeline-ai [-agent|-no-agent] <command> [arguments]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags:")
	fmt.Fprintln(w, "  -agent, --agent          Enable agent mode (structured JSON output, disables interactive prompts)")
	fmt.Fprintln(w, "  -no-agent, --no-agent    Force interactive human mode (ignores environment variables)")
	fmt.Fprintln(w, "  -schema, --schema        Emit the JSON schema for the CLI or command without side effects")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Available commands:")
	fmt.Fprintln(w, "  init       Initialize a new project using the pipeline-ai pattern (supports -non-interactive, -json)")
	fmt.Fprintln(w, "  hook       Run the PreToolUse hook that blocks direct edits to protected paths")
	fmt.Fprintln(w, "  run        Run the integrated governance gate suite (doctor, sensor, validate)")
	fmt.Fprintln(w, "  validate   Validate the delivery report and security safeguards before opening a PR")
	fmt.Fprintln(w, "  handoff    Validate integrity and contracts of handoff blocks (validate [-json])")
	fmt.Fprintln(w, "  sync       Sync skills, rules, and hooks under .agents/ from templates (-json)")
	fmt.Fprintln(w, "  delivery   Manage the active delivery lifecycle (open, close, status [-json])")
	fmt.Fprintln(w, "  doctor     Diagnose the local environment (Go 1.24+, git, gh, hooks, and .pipeline-ai.json)")
	fmt.Fprintln(w, "  module     Manage optional pipeline modules (list [-json], enable, disable)")
	fmt.Fprintln(w, "  sensor     Run quality sensors (fmt, vet, test) with structured output")
	fmt.Fprintln(w, "  metrics    Display DORA engineering and governance metrics (summary, list, audit)")
	fmt.Fprintln(w, "  dashboard  Generate and render an interactive HTML engineering and metrics dashboard")
	fmt.Fprintln(w, "  mcp        Run the MCP server over stdio (JSON-RPC 2.0)")
	fmt.Fprintln(w, "  eval       Submit a calibrated semantic evaluation (System One / Jev)")
	fmt.Fprintln(w, "  debt       List deliberate shortcuts (// shortcut:) with limits and upgrade triggers")
	fmt.Fprintln(w, "  triage     Deterministically classify requests (classify [-text] [-paths] [-labels] [-json])")
	fmt.Fprintln(w, "  pr         Collect and classify Pull Request comments and checks (comments [-pr] [-dir] [-json])")
	fmt.Fprintln(w, "  queue      Manage the prioritized agent task queue (add, next, done, fail, list [-json])")
	fmt.Fprintln(w, "  plugin     Manage the Antigravity plugin bundle and installation (verify, install [-json])")
	fmt.Fprintln(w, "  schema     Emit the CLI introspection JSON schema for the CLI or a command [command]")
	fmt.Fprintln(w, "  version    Display the pipeline-ai version (-json)")
	fmt.Fprintln(w, "  help       Display this help message")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'pipeline-ai <command> --help' for details on command-specific options.")
}

func runRun(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "project root directory")
	delivery := fs.String("delivery", "", "delivery ID to validate (e.g., DEL-001)")
	report := fs.String("report", "", "path to the delivery report")
	noGit := fs.Bool("no-git", false, "skip git-dependent checks")
	baseRef := fs.String("base", "", "git reference for the diff")
	maxOutputBytes := fs.Int("max-output-bytes", sensor.DefaultMaxOutputBytes, "maximum output byte limit for sensors")
	vulnFlag := fs.Bool("vuln", false, "include govulncheck audit in the sensor stage")
	semanticGateFlag := fs.Bool("semantic-gate", false, "run optional semantic gate (YAGNI) after validation")
	asJSON := fs.Bool("json", false, "output consolidated results in JSON format")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	opts := runner.Options{
		Dir:            *dir,
		DeliveryID:     *delivery,
		ReportPath:     *report,
		BaseRef:        *baseRef,
		NoGit:          *noGit,
		MaxOutputBytes: *maxOutputBytes,
		IncludeVuln:    *vulnFlag,
		SemanticGate:   *semanticGateFlag,
	}

	res, err := runner.Run(opts)
	if err != nil {
		fmt.Fprintf(stderr, "pipeline-ai run: error: %v\n", err)
		return 1
	}

	if *asJSON || agentMode {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(stderr, "failed to encode JSON: %v\n", err)
			return 1
		}
	} else {
		fmt.Fprintln(stdout, "=== pipeline-ai runner ===")
		if res.DeliveryID != "" {
			fmt.Fprintf(stdout, "Delivery: %s\n", res.DeliveryID)
		}
		fmt.Fprintln(stdout)
		for _, step := range res.Steps {
			fmt.Fprintf(stdout, " [%s] %-10s : %s\n", step.Status, step.Name, step.Message)
		}
		fmt.Fprintln(stdout)
		fmt.Fprintf(stdout, "Overall status: %s\n", res.Overall)
	}

	if !res.OK {
		return 1
	}
	return 0
}

func runValidate(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)

	baseRef := fs.String("base", "", "git reference for the diff (default: base_ref from config)")
	noGit := fs.Bool("no-git", false, "skip git-dependent checks")
	asJSON := fs.Bool("json", false, "output structured result in JSON format")

	if err := fs.Parse(args); err != nil {
		return validate.ExitBadUsage
	}

	if fs.NArg() != 1 {
		return writeCLIError(
			stdout,
			stderr,
			*asJSON || agentMode,
			"delivery report not specified and no active delivery found",
			"The validate command requires a .md report path or an active delivery in the current directory.",
			"Pass the report path as an argument or open a delivery before validating.",
			"pipeline-ai delivery open DEL-001 -task TASK-001",
		)
	}

	if *asJSON || agentMode {
		return validate.RunJSON(fs.Arg(0), *baseRef, *noGit, stdout, stderr)
	}
	return validate.Run(fs.Arg(0), *baseRef, *noGit, stdout, stderr)
}

func runHandoff(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: pipeline-ai handoff <subcommand> [flags] [argument]")
		fmt.Fprintln(stderr, "Available subcommands: validate")
		return 1
	}

	sub := strings.ToLower(args[0])
	switch sub {
	case "validate":
		fs := flag.NewFlagSet("handoff validate", flag.ContinueOnError)
		fs.SetOutput(stderr)
		asJSON := fs.Bool("json", false, "output structured result in JSON format")
		if err := fs.Parse(args[1:]); err != nil {
			return 1
		}
		if fs.NArg() == 0 {
			fmt.Fprintln(stderr, "usage: pipeline-ai handoff validate [-json] <file-or-string>")
			return 1
		}

		target := fs.Arg(0)
		var content string

		fileInfo, statErr := os.Stat(target)
		if statErr == nil && !fileInfo.IsDir() {
			data, err := os.ReadFile(target)
			if err != nil {
				fmt.Fprintf(stderr, "failed to read file %s: %v\n", target, err)
				return 1
			}
			content = string(data)
		} else {
			isBlock := strings.Contains(target, "\n") || strings.Contains(target, "FROM:") || strings.Contains(target, "DE:")
			if !isBlock && (strings.Contains(target, "/") || strings.Contains(target, `\`) || strings.HasSuffix(target, ".txt") || strings.HasSuffix(target, ".md")) {
				fmt.Fprintf(stderr, "file not found: %s\n", target)
				return 1
			}
			content = target
		}

		res, err := handoff.ValidateContent(content)
		if res == nil {
			errMsg := "failed to validate handoff"
			if err != nil {
				errMsg = err.Error()
			}
			res = &handoff.ValidationResult{
				Valid:  false,
				Errors: []string{errMsg},
			}
		}

		if *asJSON || agentMode {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(res); err != nil {
				fmt.Fprintf(stderr, "failed to encode JSON: %v\n", err)
				return 1
			}
		} else {
			if res.Valid {
				fmt.Fprintln(stdout, "Valid Handoff: OK")
				if res.Handoff != nil {
					fmt.Fprintf(stdout, "  FROM:     %s\n", res.Handoff.From)
					fmt.Fprintf(stdout, "  TO:       %s\n", res.Handoff.To)
					fmt.Fprintf(stdout, "  DELIVERY: %s\n", res.Handoff.DeliveryID)
					fmt.Fprintf(stdout, "  STATUS:   %s\n", res.Handoff.Status)
					fmt.Fprintf(stdout, "  NEXT:     %s\n", res.Handoff.Next)
				}
			} else {
				fmt.Fprintln(stderr, "Invalid Handoff:")
				for _, e := range res.Errors {
					fmt.Fprintf(stderr, "  - [ERROR] %s\n", e)
				}
				for _, w := range res.Warnings {
					fmt.Fprintf(stderr, "  - [WARNING] %s\n", w)
				}
			}
		}

		if !res.Valid {
			return 1
		}
		return 0

	default:
		fmt.Fprintf(stderr, "pipeline-ai handoff: unknown subcommand: %q\n", sub)
		return 1
	}
}

func runSensor(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sensor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "root directory of the project to analyze")
	maxOutputBytes := fs.Int("max-output-bytes", sensor.DefaultMaxOutputBytes, "maximum output byte limit per sensor")
	verboseOutput := fs.Bool("verbose-output", false, "preserve verbose logs from passing tests up to the byte limit")
	vulnFlag := fs.Bool("vuln", false, "run vulnerability audit (govulncheck ./...)")
	asJSON := fs.Bool("json", false, "output structured results in JSON format")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	res, err := sensor.RunWithOptions(*dir, sensor.Options{
		MaxOutputBytes: *maxOutputBytes,
		VerboseOutput:  *verboseOutput,
		IncludeVuln:    *vulnFlag,
	})
	if err != nil {
		fmt.Fprintf(stderr, "sensor: execution error: %v\n", err)
		return 1
	}

	if *asJSON || agentMode {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(stderr, "sensor: failed to encode JSON: %v\n", err)
			return 1
		}
	} else {
		fmt.Fprintf(stdout, "Overall status: %s\n", res.Overall)
		fmt.Fprintf(stdout, "Tests run: %d\n", res.TestsRun)
		for _, s := range res.Sensors {
			line := fmt.Sprintf("- [%s] %s: %s", s.Status, s.Name, s.Message)
			if s.Truncated {
				line += fmt.Sprintf(" (partial output: %d bytes omitted)", s.OmittedBytes)
			}
			fmt.Fprintln(stdout, line)
			if len(s.FailedTests) > 0 {
				fmt.Fprintf(stdout, "  Failed tests: %s\n", strings.Join(s.FailedTests, ", "))
			}
		}
	}

	if !res.OK {
		return 1
	}
	return 0
}

func runSync(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "root directory of the project to sync")
	dryRunFlag := fs.Bool("dry-run", false, "simulate the operation and list affected files without writing to disk")
	asJSON := fs.Bool("json", false, "output result in JSON format")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	if *dryRunFlag {
		plan, err := scaffold.PlanSync(*dir)
		if err != nil {
			fmt.Fprintf(stderr, "ERROR: %v\n", err)
			if isJSON {
				_ = json.NewEncoder(stdout).Encode(map[string]any{
					"ok":    false,
					"dir":   *dir,
					"error": err.Error(),
				})
			}
			return 1
		}
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":      true,
				"dry_run": true,
				"dir":     plan.Dir,
				"entries": plan.Entries,
				"total":   plan.Total,
			})
			return 0
		}
		fmt.Fprintf(stdout, "Dry-run sync in %q (%d files):\n", plan.Dir, plan.Total)
		for _, e := range plan.Entries {
			fmt.Fprintf(stdout, "  [%s] %s\n", e.Action, e.Path)
		}
		return 0
	}
	syncStdout := stdout
	if isJSON {
		syncStdout = io.Discard
	}

	if err := scaffold.Sync(*dir, syncStdout, stderr); err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"dir":   *dir,
				"error": err.Error(),
			})
		}
		return 1
	}

	if isJSON {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"ok":      true,
			"dir":     *dir,
			"message": "Skills and rules synced successfully.",
		})
		return 0
	}

	return 0
}

func runDoctor(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "root directory of the project to check")
	asJSON := fs.Bool("json", false, "output structured diagnostic report in JSON format")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	if *asJSON || agentMode {
		return doctor.RunJSON(*dir, stdout)
	}
	return doctor.Run(*dir, stdout, stderr)
}

func runModule(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: pipeline-ai module <list|enable|disable> [name] [-dir <path>]")
		return 1
	}

	dir := "."
	asJSON := false
	var filtered []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-dir" && i+1 < len(args) {
			dir = args[i+1]
			i++
		} else if strings.HasPrefix(arg, "-dir=") {
			dir = strings.TrimPrefix(arg, "-dir=")
		} else if arg == "-json" || arg == "--json" {
			asJSON = true
		} else {
			filtered = append(filtered, arg)
		}
	}

	if len(filtered) == 0 {
		fmt.Fprintln(stderr, "usage: pipeline-ai module <list|enable|disable> [name] [-dir <path>]")
		return 1
	}

	isJSON := asJSON || agentMode
	subcmd := strings.ToLower(filtered[0])
	switch subcmd {
	case "list":
		cfg, err := config.Load(dir)
		if err != nil {
			if isJSON {
				_ = json.NewEncoder(stdout).Encode(map[string]any{
					"error": err.Error(),
				})
			}
			fmt.Fprintf(stderr, "module: failed to load configuration: %v\n", err)
			return 1
		}
		var mods []string
		for m := range config.AllowedModules {
			mods = append(mods, m)
		}
		sort.Strings(mods)

		if isJSON {
			type moduleItem struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			}
			type moduleListJSON struct {
				Modules []moduleItem `json:"modules"`
			}
			var list []moduleItem
			for _, m := range mods {
				list = append(list, moduleItem{
					Name:    m,
					Enabled: cfg.IsModuleEnabled(m),
				})
			}
			enc := json.NewEncoder(stdout)
			_ = enc.Encode(moduleListJSON{Modules: list})
			return 0
		}

		fmt.Fprintln(stdout, "Optional pipeline-ai modules:")
		for _, m := range mods {
			status := "[disabled]"
			if cfg.IsModuleEnabled(m) {
				status = "[enabled / active]"
			}
			fmt.Fprintf(stdout, "  - %-20s %s\n", m, status)
		}
		return 0

	case "enable":
		if len(filtered) < 2 {
			fmt.Fprintln(stderr, "module enable: module name not specified")
			return 1
		}
		modName := filtered[1]
		cfg, err := config.Load(dir)
		if err != nil {
			fmt.Fprintf(stderr, "module: failed to load configuration: %v\n", err)
			return 1
		}
		if err := cfg.EnableModule(modName); err != nil {
			fmt.Fprintf(stderr, "module enable: error: %v\n", err)
			return 1
		}
		if err := cfg.Save(); err != nil {
			fmt.Fprintf(stderr, "module enable: failed to save: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Module %q enabled successfully.\n", modName)
		return 0

	case "disable":
		if len(filtered) < 2 {
			fmt.Fprintln(stderr, "module disable: module name not specified")
			return 1
		}
		modName := filtered[1]
		cfg, err := config.Load(dir)
		if err != nil {
			fmt.Fprintf(stderr, "module: failed to load configuration: %v\n", err)
			return 1
		}
		if err := cfg.DisableModule(modName); err != nil {
			fmt.Fprintf(stderr, "module disable: error: %v\n", err)
			return 1
		}
		if err := cfg.Save(); err != nil {
			fmt.Fprintf(stderr, "module disable: failed to save: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Module %q disabled successfully.\n", modName)
		return 0

	default:
		fmt.Fprintf(stderr, "module: invalid or unknown subcommand: %q\n", subcmd)
		return 1
	}
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "project root directory")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	s := mcp.NewServer(*dir)
	if err := s.ServeStream(stdin, stdout, stderr); err != nil && err != io.EOF {
		fmt.Fprintf(stderr, "mcp: server error: %v\n", err)
		return 1
	}
	return 0
}

func runDelivery(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printDeliveryUsage(stderr)
		return 1
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	subArgs := args[1:]

	switch sub {
	case "open":
		return runDeliveryOpen(subArgs, stdout, stderr)
	case "close":
		return runDeliveryClose(subArgs, stdout, stderr)
	case "status":
		return runDeliveryStatus(subArgs, agentMode, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "pipeline-ai delivery: unknown subcommand %q (use open, close, or status)\n", sub)
		return 1
	}
}

func printDeliveryUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: pipeline-ai delivery <open|close|status> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  open <DEL-ID> [-task <TASK_CODE>] [-ttl <duration>] [-dir <dir>] [-worktree]")
	fmt.Fprintln(w, "  close [-dir <dir>] [-remove-worktree]")
	fmt.Fprintln(w, "  status [-dir <dir>] [-json]")
}

func runDeliveryOpen(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delivery open", flag.ContinueOnError)
	fs.SetOutput(stderr)

	task := fs.String("task", "", "task code (optional)")
	ttlStr := fs.String("ttl", "168h", "time-to-live (TTL), e.g., 2h, 48h, 168h")
	dir := fs.String("dir", ".", "project root directory")
	useWorktree := fs.Bool("worktree", false, "create an isolated git worktree for the delivery")

	boolFlags := map[string]bool{
		"-worktree":  true,
		"--worktree": true,
	}

	// Reorder arguments so flags can appear before or after delivery_id
	var flagArgs []string
	var posArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flagArgs = append(flagArgs, arg)
			if !boolFlags[arg] && !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else {
			posArgs = append(posArgs, arg)
		}
	}

	if err := fs.Parse(flagArgs); err != nil {
		return 1
	}

	if len(posArgs) == 0 || strings.TrimSpace(posArgs[0]) == "" {
		fmt.Fprintln(stderr, "ERROR: delivery_id is required. Example: pipeline-ai delivery open DEL-001")
		return 1
	}

	delivID := strings.TrimSpace(posArgs[0])

	ttl, err := time.ParseDuration(*ttlStr)
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: invalid ttl %q: %v\n", *ttlStr, err)
		return 1
	}

	if *useWorktree {
		wtPath, branch, err := state.CreateWorktree(*dir, delivID, *task)
		if err != nil {
			fmt.Fprintf(stderr, "ERROR creating worktree: %v\n", err)
			return 1
		}
		if _, err := state.OpenWithWorktree(*dir, delivID, *task, ttl, wtPath, branch); err != nil {
			fmt.Fprintf(stderr, "ERROR opening delivery: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Delivery %s opened successfully (TTL: %v).\n", delivID, ttl)
		fmt.Fprintf(stdout, "Worktree: %s\n", wtPath)
		fmt.Fprintf(stdout, "Branch:   %s\n", branch)
		return 0
	}

	if err := state.Open(*dir, delivID, *task, ttl); err != nil {
		fmt.Fprintf(stderr, "ERROR opening delivery: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Delivery %s opened successfully (TTL: %v).\n", delivID, ttl)
	return 0
}

func runDeliveryClose(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delivery close", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "project root directory")
	removeWorktree := fs.Bool("remove-worktree", false, "remove the git worktree associated with the active delivery")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	d, _ := state.Get(*dir)

	if *removeWorktree && d != nil && strings.TrimSpace(d.WorktreePath) != "" {
		if err := state.RemoveWorktree(*dir, d.WorktreePath); err != nil {
			fmt.Fprintf(stderr, "ERROR removing worktree: %v\n", err)
			return 1
		}
	}

	if err := state.Close(*dir); err != nil {
		fmt.Fprintf(stderr, "ERROR closing delivery: %v\n", err)
		return 1
	}

	if d != nil && strings.TrimSpace(d.DeliveryID) != "" {
		_ = metrics.RecordDeliveryClose(*dir, d.DeliveryID, d.TaskCode, d.OpenedAt, time.Now().UTC())
	}

	fmt.Fprintln(stdout, "Active delivery closed successfully.")
	return 0
}

func runDeliveryStatus(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delivery status", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "project root directory")
	asJSON := fs.Bool("json", false, "output status in JSON format")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode

	d, err := state.Get(*dir)
	if err != nil || d == nil {
		if isJSON {
			enc := json.NewEncoder(stdout)
			_ = enc.Encode(map[string]any{
				"active":      false,
				"expired":     false,
				"delivery_id": "",
				"task_code":   "",
			})
			return 0
		}
		fmt.Fprintln(stdout, "no active delivery")
		return 0
	}

	active, actErr := state.IsActive(*dir)
	expired := errors.Is(actErr, state.ErrExpired)
	isActive := active && !expired

	if isJSON {
		res := map[string]any{
			"active":      isActive,
			"expired":     expired,
			"delivery_id": d.DeliveryID,
			"task_code":   d.TaskCode,
			"opened_at":   d.OpenedAt,
			"expires_at":  d.ExpiresAt,
		}
		if d.WorktreePath != "" {
			res["worktree_path"] = d.WorktreePath
		}
		if d.Branch != "" {
			res["branch"] = d.Branch
		}
		enc := json.NewEncoder(stdout)
		_ = enc.Encode(res)
		return 0
	}

	if !active {
		if expired {
			fmt.Fprintf(stdout, "Active delivery: %s (EXPIRED at %s)\n", d.DeliveryID, d.ExpiresAt.Format(time.RFC3339))
			if d.TaskCode != "" {
				fmt.Fprintf(stdout, "Task:           %s\n", d.TaskCode)
			}
			if d.WorktreePath != "" {
				fmt.Fprintf(stdout, "Worktree:       %s\n", d.WorktreePath)
			}
			if d.Branch != "" {
				fmt.Fprintf(stdout, "Branch:         %s\n", d.Branch)
			}
			return 0
		}
		fmt.Fprintln(stdout, "no active delivery")
		return 0
	}

	fmt.Fprintf(stdout, "Active delivery: %s\n", d.DeliveryID)
	if d.TaskCode != "" {
		fmt.Fprintf(stdout, "Task:           %s\n", d.TaskCode)
	}
	if d.WorktreePath != "" {
		fmt.Fprintf(stdout, "Worktree:       %s\n", d.WorktreePath)
	}
	if d.Branch != "" {
		fmt.Fprintf(stdout, "Branch:         %s\n", d.Branch)
	}
	fmt.Fprintf(stdout, "Opened at:      %s\n", d.OpenedAt.Format(time.RFC3339))
	fmt.Fprintf(stdout, "Expires at:     %s\n", d.ExpiresAt.Format(time.RFC3339))
	return 0
}

func runInit(args []string, stdin io.Reader, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts scaffold.Options
	fs.StringVar(&opts.Name, "name", "", "Project name (required)")
	fs.StringVar(&opts.Type, "type", "", "Project format: desktop, api, or cli")
	fs.StringVar(&opts.Database, "db", "", "Database: postgres, mongo, or dynamo (default: postgres)")
	fs.StringVar(&opts.Module, "module", "", "Go module path (e.g., github.com/user/repo)")
	fs.StringVar(&opts.TargetDir, "dir", ".", "Target directory (default: current directory)")
	fs.StringVar(&opts.Summary, "summary", "", "One-sentence description of the project")
	noGit := fs.Bool("no-git", false, "Skip Git repository initialization")
	nonInteractiveFlag := fs.Bool("non-interactive", false, "Disable interactive prompts")
	dryRunFlag := fs.Bool("dry-run", false, "Simulate the operation and list affected files without writing to disk")
	asJSON := fs.Bool("json", false, "Output result in JSON format")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	nonInteractive := *nonInteractiveFlag || agentMode || !isTTY(stdin)

	// If run without interactive flags and name was not provided
	if opts.Name == "" {
		if nonInteractive {
			return writeCLIError(
				stdout,
				stderr,
				isJSON,
				"required parameter -name missing in non-interactive mode",
				"Without the -name flag in non-interactive mode (or without a TTY), it is not possible to prompt for the project name.",
				"Pass -name <name> when running non-interactive init (e.g., -name my-app).",
				"pipeline-ai init -name my-app -type desktop -db postgres -no-git",
			)
		}

		reader := bufio.NewReader(stdin)
		fmt.Print("Project name: ")
		text, _ := reader.ReadString('\n')
		opts.Name = strings.TrimSpace(text)
		if opts.Name == "" {
			fmt.Fprintln(stderr, "ERROR: project name cannot be empty.")
			return 1
		}
	}

	if opts.Type == "" {
		if nonInteractive {
			opts.Type = "desktop"
		} else {
			reader := bufio.NewReader(stdin)
			fmt.Println("\nChoose the project format:")
			fmt.Println("  1) desktop (Go + Wails v3 + React in a single binary)")
			fmt.Println("  2) api     (Go API server + React UI)")
			fmt.Println("  3) cli     (Go command-line or terminal application)")
			fmt.Print("Option [1/2/3, default: 1]: ")
			text, _ := reader.ReadString('\n')
			choice := strings.TrimSpace(text)
			switch choice {
			case "2", "api":
				opts.Type = "api"
			case "3", "cli", "tui":
				opts.Type = "cli"
			default:
				opts.Type = "desktop"
			}
		}
	}

	if opts.Database == "" {
		if nonInteractive {
			opts.Database = "PostgreSQL"
		} else {
			reader := bufio.NewReader(stdin)
			fmt.Println("\nChoose the database:")
			fmt.Println("  1) PostgreSQL (Relational)")
			fmt.Println("  2) MongoDB    (Document)")
			fmt.Println("  3) DynamoDB   (NoSQL Key-Value)")
			fmt.Print("Option [1/2/3, default: 1]: ")
			text, _ := reader.ReadString('\n')
			choice := strings.TrimSpace(text)
			switch choice {
			case "2", "mongo", "mongodb":
				opts.Database = "MongoDB"
			case "3", "dynamo", "dynamodb":
				opts.Database = "DynamoDB"
			default:
				opts.Database = "PostgreSQL"
			}
		}
	}

	if opts.Module == "" {
		opts.Module = opts.Name
	}

	opts.InitGit = !*noGit
	if *dryRunFlag {
		plan, err := scaffold.PlanInit(opts)
		if err != nil {
			fmt.Fprintf(stderr, "\nERROR simulating initialization: %v\n", err)
			if isJSON {
				_ = json.NewEncoder(stdout).Encode(map[string]any{
					"ok":    false,
					"error": err.Error(),
				})
			}
			return 1
		}
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":      true,
				"dry_run": true,
				"dir":     plan.Dir,
				"entries": plan.Entries,
				"total":   plan.Total,
			})
			return 0
		}
		fmt.Fprintf(stdout, "Dry-run init in %q (%d files):\n", plan.Dir, plan.Total)
		for _, e := range plan.Entries {
			fmt.Fprintf(stdout, "  [%s] %s\n", e.Action, e.Path)
		}
		return 0
	}

	if isJSON {
		opts.Stdout = io.Discard
		opts.Stderr = stderr
	} else {
		opts.Stdout = stdout
		opts.Stderr = stderr
		fmt.Fprintf(stdout, "\nInitializing project %q (%s, %s)...\n", opts.Name, opts.Type, opts.Database)
	}

	if err := scaffold.Scaffold(opts); err != nil {
		fmt.Fprintf(stderr, "\nERROR initializing project: %v\n", err)
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"error": err.Error(),
			})
		}
		return 1
	}

	if isJSON {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"ok":       true,
			"name":     opts.Name,
			"type":     opts.Type,
			"database": opts.Database,
			"dir":      opts.TargetDir,
		})
		return 0
	}

	fmt.Fprintln(stdout, "\nSuccess! Project configured with the pipeline-ai pattern.")
	fmt.Fprintf(stdout, "Directory: %s\n\n", opts.TargetDir)
	return 0
}

func runMetrics(args []string, agentMode bool, stdout, stderr io.Writer) int {
	var subcmd string
	var flagArgs []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flagArgs = append(flagArgs, arg)
			if (arg == "-dir" || arg == "--dir" || arg == "-window" || arg == "--window") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				flagArgs = append(flagArgs, args[i+1])
				i++
			}
		} else if subcmd == "" {
			subcmd = strings.ToLower(arg)
		} else {
			flagArgs = append(flagArgs, arg)
		}
	}

	if subcmd == "" {
		subcmd = "summary"
	}

	fs := flag.NewFlagSet("metrics "+subcmd, flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "project root directory")
	asJSON := fs.Bool("json", false, "output structured results in JSON format")
	windowDays := fs.Float64("window", 0, "calculation window in days (optional)")

	if err := fs.Parse(flagArgs); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "metrics: invalid directory: %v\n", err)
		return 1
	}

	switch subcmd {
	case "summary":
		var opts []metrics.DORAOptions
		if *windowDays > 0 {
			opts = append(opts, metrics.DORAOptions{
				Window: time.Duration(*windowDays * 24 * float64(time.Hour)),
			})
		}

		dora, err := metrics.GetDORA(absDir, opts...)
		if err != nil {
			fmt.Fprintf(stderr, "metrics summary: failed to compute DORA metrics: %v\n", err)
			return 1
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(dora); err != nil {
				fmt.Fprintf(stderr, "metrics summary: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintln(stdout, "Pipeline DORA Metrics:")
		fmt.Fprintf(stdout, "  Deployment Frequency:    %.2f deploys/day (total: %d)\n", dora.DeploymentFrequency, dora.DeploymentsTotal)
		fmt.Fprintf(stdout, "  Lead Time for Changes:   %s\n", dora.LeadTimeForChanges)
		fmt.Fprintf(stdout, "  Change Failure Rate:     %.1f%% (failures: %d)\n", dora.ChangeFailureRate, dora.FailedDeployments)
		fmt.Fprintf(stdout, "  Time to Restore Service: %s (restores: %d)\n", dora.TimeToRestore, dora.RestoresTotal)
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "Semantic Sensor (Jev):")
		fmt.Fprintf(stdout, "  Total Evaluations:       %d (approved: %d, rejected: %d)\n",
			dora.Semantic.TotalEvaluations, dora.Semantic.ApprovedTotal, dora.Semantic.RejectedTotal)
		fmt.Fprintf(stdout, "  Approval Rate:           %.1f%%\n", dora.Semantic.ApprovalRate)
		fmt.Fprintf(stdout, "  Average Confidence:      %.1f%% (average latency: %s)\n",
			dora.Semantic.AverageConfidence*100.0, dora.Semantic.AverageDuration)
		fmt.Fprintf(stdout, "  By Mode:                 noul=%d, choice=%d, score=%d\n",
			dora.Semantic.ByMode["noul"], dora.Semantic.ByMode["choice"], dora.Semantic.ByMode["score"])
		if dora.HookAudit != nil {
			fmt.Fprintln(stdout)
			fmt.Fprintln(stdout, "Hook Audit Log:")
			chainStatus := "VALID"
			if !dora.HookAudit.ChainValid {
				chainStatus = "TAMPERED"
			}
			fmt.Fprintf(stdout, "  Chain Integrity:         %s\n", chainStatus)
			if dora.HookAudit.ChainError != "" {
				fmt.Fprintf(stdout, "  Chain Error:             %s\n", dora.HookAudit.ChainError)
			}
			if dora.HookAudit.RotatedFiles > 0 {
				activeCount := dora.HookAudit.FilesVerified - dora.HookAudit.RotatedFiles
				fmt.Fprintf(stdout, "  Files Verified:          %d (active: %d, rotated: %d)\n",
					dora.HookAudit.FilesVerified, activeCount, dora.HookAudit.RotatedFiles)
			}
			fmt.Fprintf(stdout, "  Total Entries:           %d (deny: %d, allow: %d)\n",
				dora.HookAudit.TotalEntries, dora.HookAudit.DenyTotal, dora.HookAudit.AllowTotal)
			if len(dora.HookAudit.FalsePositiveCandidates) > 0 {
				fmt.Fprintf(stdout, "  False-Positive Alerts:   %d\n", len(dora.HookAudit.FalsePositiveCandidates))
			}
		}
		return 0

	case "list":
		data, err := metrics.Load(absDir)
		if err != nil {
			fmt.Fprintf(stderr, "metrics list: failed to load metrics: %v\n", err)
			return 1
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(data); err != nil {
				fmt.Fprintf(stderr, "metrics list: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintln(stdout, "Recorded deliveries:")
		if len(data.Deliveries) == 0 {
			fmt.Fprintln(stdout, "  (no deliveries recorded)")
		} else {
			for _, d := range data.Deliveries {
				status := "SUCCESS"
				if !d.Success {
					status = "FAILURE"
				}
				fmt.Fprintf(stdout, "  - [%s] %s (%s) - Lead time: %s\n", status, d.DeliveryID, d.TaskCode, d.LeadTime)
			}
		}

		fmt.Fprintln(stdout, "\nRecent events:")
		if len(data.Events) == 0 {
			fmt.Fprintln(stdout, "  (no events recorded)")
		} else {
			for _, e := range data.Events {
				status := "SUCCESS"
				if !e.Success {
					status = "FAILURE"
				}
				fmt.Fprintf(stdout, "  - [%s] %s %s (%s)\n", status, e.Type, e.DeliveryID, e.Timestamp.Format(time.RFC3339))
			}
		}
		return 0

	case "audit":
		auditRel := config.DefaultHookAuditPath
		baseDir := absDir
		if cfg, cfgErr := config.Load(absDir); cfgErr == nil && cfg != nil {
			auditRel = cfg.HookAuditPath()
			baseDir = cfg.Root()
		} else if cfgErr != nil && !errors.Is(cfgErr, config.ErrNotFound) {
			fmt.Fprintf(stderr, "metrics audit: failed to load configuration: %v\n", cfgErr)
			return 1
		}

		logPath := filepath.Join(baseDir, filepath.FromSlash(auditRel))
		sum, err := audit.SummarizeFileInRoot(baseDir, logPath)
		if err != nil {
			fmt.Fprintf(stderr, "metrics audit: failed to summarize audit log: %v\n", err)
			return 1
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(sum); err != nil {
				fmt.Fprintf(stderr, "metrics audit: failed to encode JSON: %v\n", err)
				return 1
			}
			if !sum.ChainValid {
				return 1
			}
			return 0
		}

		chainStatus := "VALID"
		if !sum.ChainValid {
			chainStatus = "TAMPERED"
		}
		fmt.Fprintln(stdout, "Hook Audit Log Summary:")
		fmt.Fprintf(stdout, "  Log Path:        %s\n", logPath)
		fmt.Fprintf(stdout, "  Chain Integrity: %s\n", chainStatus)
		if sum.ChainError != "" {
			fmt.Fprintf(stdout, "  Chain Error:     %s\n", sum.ChainError)
		}
		if sum.RotatedFiles > 0 {
			activeCount := sum.FilesVerified - sum.RotatedFiles
			fmt.Fprintf(stdout, "  Files Verified:  %d (active: %d, rotated: %d)\n",
				sum.FilesVerified, activeCount, sum.RotatedFiles)
		}
		fmt.Fprintf(stdout, "  Total Entries:   %d (deny: %d, allow: %d)\n",
			sum.TotalEntries, sum.DenyTotal, sum.AllowTotal)

		if len(sum.ByAgent) > 0 {
			fmt.Fprintln(stdout, "\nDenials by Agent:")
			for _, k := range sortedCountKeys(sum.ByAgent) {
				fmt.Fprintf(stdout, "  - %-24s %d\n", k, sum.ByAgent[k])
			}
		}
		if len(sum.ByPath) > 0 {
			fmt.Fprintln(stdout, "\nDenials by Path:")
			for _, k := range sortedCountKeys(sum.ByPath) {
				fmt.Fprintf(stdout, "  - %-40s %d\n", k, sum.ByPath[k])
			}
		}
		if len(sum.ByReason) > 0 {
			fmt.Fprintln(stdout, "\nDenials by Reason:")
			for _, k := range sortedCountKeys(sum.ByReason) {
				fmt.Fprintf(stdout, "  - %-40s %d\n", k, sum.ByReason[k])
			}
		}
		if len(sum.FalsePositiveCandidates) > 0 {
			fmt.Fprintln(stdout, "\nFalse-Positive Candidates (repeated denials >= 2):")
			for _, c := range sum.FalsePositiveCandidates {
				fmt.Fprintf(stdout, "  - agent=%s path=%s count=%d\n", c.AgentType, c.TargetPath, c.Count)
			}
		}

		if !sum.ChainValid {
			return 1
		}
		return 0

	default:
		fmt.Fprintf(stderr, "metrics: unknown subcommand: %q (use 'summary', 'list', or 'audit')\n", subcmd)
		return 1
	}
}

func sortedCountKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}

func runDashboard(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "project root directory")
	output := fs.String("output", "", "file path to write the HTML dashboard")
	asJSON := fs.Bool("json", false, "output dashboard data in JSON format")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "dashboard: invalid directory: %v\n", err)
		return 1
	}

	data, err := dashboard.CollectDashboardData(absDir)
	if err != nil {
		fmt.Fprintf(stderr, "dashboard: failed to collect data: %v\n", err)
		return 1
	}

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(data); err != nil {
			fmt.Fprintf(stderr, "dashboard: failed to encode JSON: %v\n", err)
			return 1
		}
		return 0
	}

	html, err := dashboard.RenderHTML(data)
	if err != nil {
		fmt.Fprintf(stderr, "dashboard: failed to render HTML: %v\n", err)
		return 1
	}

	if *output != "" {
		if err := os.WriteFile(*output, []byte(html), 0644); err != nil {
			fmt.Fprintf(stderr, "dashboard: failed to write file %s: %v\n", *output, err)
			return 1
		}
		return 0
	}

	fmt.Fprint(stdout, html)
	return 0
}

func runPlugin(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printPluginUsage(stderr)
		return 1
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	subArgs := args[1:]

	switch sub {
	case "verify":
		return runPluginVerify(subArgs, agentMode, stdout, stderr)
	case "install":
		return runPluginInstall(subArgs, agentMode, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "pipeline-ai plugin: unknown subcommand %q (use verify or install)\n", sub)
		return 1
	}
}

func printPluginUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: pipeline-ai plugin <verify|install> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  verify  [-dir <dir>] [-json]")
	fmt.Fprintln(w, "  install [-src <dir>] [-target <dir>] [-json]")
}

func resolvePluginDir(path string) string {
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if !filepath.IsAbs(path) {
		candidates := []string{
			filepath.Join("..", path),
			filepath.Join("..", "..", path),
		}
		for _, cand := range candidates {
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	return path
}

func runPluginVerify(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plugin verify", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", "plugin", "plugin bundle directory to verify")
	asJSON := fs.Bool("json", false, "output result in JSON format")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	targetDir := resolvePluginDir(*dir)
	if err := plugin.VerifyBundle(targetDir); err != nil {
		fmt.Fprintf(stderr, "plugin verify: verification failed: %v\n", err)
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"dir":   *dir,
				"error": err.Error(),
			})
		}
		return 1
	}

	if isJSON {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"ok":      true,
			"dir":     *dir,
			"message": fmt.Sprintf("Plugin bundle in %q is valid [OK].", *dir),
		})
		return 0
	}

	fmt.Fprintf(stdout, "Plugin bundle in %q is valid [OK].\n", *dir)
	return 0
}

func runPluginInstall(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plugin install", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var src string
	fs.StringVar(&src, "dir", "plugin", "source directory of the plugin bundle")
	fs.StringVar(&src, "src", "plugin", "source directory of the plugin bundle")
	target := fs.String("target", "", "installation target directory")
	dryRunFlag := fs.Bool("dry-run", false, "simulate the operation and list affected files without writing to disk")
	asJSON := fs.Bool("json", false, "output result in JSON format")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	targetDir := strings.TrimSpace(*target)
	if targetDir == "" {
		fmt.Fprintln(stderr, "plugin install: -target flag is required")
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"dir":   "",
				"error": "-target flag is required",
			})
		}
		return 1
	}

	if strings.HasPrefix(targetDir, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			targetDir = filepath.Join(home, targetDir[2:])
		}
	}

	sourceDir := resolvePluginDir(src)
	if *dryRunFlag {
		plan, err := plugin.PlanInstallToDir(sourceDir, targetDir)
		if err != nil {
			fmt.Fprintf(stderr, "plugin install: failed to simulate installation: %v\n", err)
			if isJSON {
				_ = json.NewEncoder(stdout).Encode(map[string]any{
					"ok":    false,
					"dir":   targetDir,
					"error": err.Error(),
				})
			}
			return 1
		}
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":      true,
				"dry_run": true,
				"dir":     targetDir,
				"entries": plan.Entries,
				"total":   plan.Total,
			})
			return 0
		}
		fmt.Fprintf(stdout, "Dry-run plugin install in %q (%d files):\n", targetDir, plan.Total)
		for _, e := range plan.Entries {
			fmt.Fprintf(stdout, "  [%s] %s\n", e.Action, e.Path)
		}
		return 0
	}

	if err := plugin.InstallToDir(sourceDir, targetDir); err != nil {
		fmt.Fprintf(stderr, "plugin install: failed to install plugin: %v\n", err)
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"dir":   targetDir,
				"error": err.Error(),
			})
		}
		return 1
	}

	if isJSON {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"ok":      true,
			"dir":     targetDir,
			"message": fmt.Sprintf("Plugin installed successfully in %q [OK].", targetDir),
		})
		return 0
	}

	fmt.Fprintf(stdout, "Plugin installed successfully in %q [OK].\n", targetDir)
	return 0
}

func runDebt(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("debt", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dirFlag := fs.String("dir", ".", "root directory of the project to analyze")
	jsonFlag := fs.Bool("json", false, "output shortcut inventory in JSON format")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *jsonFlag || agentMode
	summary, err := debt.ScanDir(*dirFlag)
	if err != nil {
		fmt.Fprintf(stderr, "debt: failed to scan directory %q: %v\n", *dirFlag, err)
		return 1
	}

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(summary); err != nil {
			fmt.Fprintf(stderr, "debt: failed to encode JSON: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(stdout, "Tracked deliberate shortcuts (total: %d):\n", summary.Total)
	if summary.Total == 0 {
		fmt.Fprintln(stdout, "  (no shortcuts recorded)")
		return 0
	}

	for _, item := range summary.Items {
		fmt.Fprintf(stdout, "  - %s:%d | Limit: %s | Upgrade: %s\n", item.File, item.Line, item.Limit, item.UpgradeTrigger)
	}
	return 0
}

func runEval(args []string, stdin io.Reader, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)

	stateFlag := fs.String("state", "", "file path or state string to evaluate")
	questionFlag := fs.String("question", "", "semantic question or criterion to evaluate")
	presetFlag := fs.String("preset", "", "calibrated semantic preset (e.g., yagni, minimalism, ponytail)")
	presetsFlag := fs.String("presets", "", "comma-separated list of semantic presets for batch evaluation (e.g., yagni,minimalism)")
	thresholdFlag := fs.Float64("threshold", 0.8, "minimum required confidence score (0.0 to 1.0)")
	modeFlag := fs.String("mode", "noul", "evaluation mode: noul, choice, or score")
	choicesFlag := fs.String("choices", "", "comma-separated options for -mode choice")
	maxScoreFlag := fs.Float64("max-score", 10.0, "maximum score for -mode score")
	dirFlag := fs.String("dir", ".", "root directory for recording telemetry")
	jsonFlag := fs.Bool("json", false, "output in structured JSON format")
	endpointFlag := fs.String("endpoint", "", "HTTP endpoint for the semantic sensor (Jev)")
	apiKeyFlag := fs.String("api-key", "", "API key for the semantic sensor")
	timeoutFlag := fs.Duration("timeout", 10*time.Second, "timeout for the evaluation request")
	providerFlag := fs.String("provider", "", "semantic provider: 'jev', 'gemini', or 'kronk'")
	modelFlag := fs.String("model", "", "model for semantic evaluation (default gemini-4-hydrogen-low when gemini)")
	thinkingLevelFlag := fs.String("thinking-level", "", "thinking level for gemini: low, medium, high (default low)")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *jsonFlag || agentMode

	modeExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "mode" {
			modeExplicit = true
		}
	})

	var presetMode, presetQuestion string
	if strings.TrimSpace(*presetFlag) != "" {
		var err error
		presetMode, presetQuestion, err = semantic.ResolvePreset(*presetFlag)
		if err != nil {
			if isJSON {
				res := map[string]any{"error": err.Error()}
				data, _ := json.MarshalIndent(res, "", "  ")
				fmt.Fprintln(stdout, string(data))
			} else {
				fmt.Fprintf(stderr, "eval: invalid preset %q: %v\n", *presetFlag, err)
			}
			return 1
		}
	}

	var batchQuestions map[string]string
	if strings.TrimSpace(*presetsFlag) != "" {
		batchQuestions = make(map[string]string)
		for _, part := range strings.Split(*presetsFlag, ",") {
			name := strings.TrimSpace(part)
			if name == "" {
				continue
			}
			_, q, err := semantic.ResolvePreset(name)
			if err != nil {
				if isJSON {
					res := map[string]any{"error": fmt.Sprintf("invalid preset %q: %v", name, err)}
					data, _ := json.MarshalIndent(res, "", "  ")
					fmt.Fprintln(stdout, string(data))
				} else {
					fmt.Fprintf(stderr, "eval: invalid preset %q: %v\n", name, err)
				}
				return 1
			}
			batchQuestions[name] = q
		}
		if len(batchQuestions) == 0 {
			fmt.Fprintln(stderr, "eval: -presets must contain at least one valid preset")
			return 1
		}
	}

	const maxStateBytes = 512 * 1024

	var stateContent string
	rawState := *stateFlag

	if rawState != "" {
		if fi, err := os.Stat(rawState); err == nil && !fi.IsDir() {
			if fi.Size() > maxStateBytes {
				fmt.Fprintf(stderr, "eval: state size exceeds the maximum allowed limit (512KB)\n")
				return 1
			}
			data, err := os.ReadFile(rawState)
			if err != nil {
				fmt.Fprintf(stderr, "eval: failed to read state file: %v\n", err)
				return 1
			}
			stateContent = string(data)
		} else {
			if len(rawState) > maxStateBytes {
				fmt.Fprintf(stderr, "eval: state size exceeds the maximum allowed limit (512KB)\n")
				return 1
			}
			stateContent = rawState
		}
	} else if stdin != nil {
		if f, ok := stdin.(*os.File); ok {
			stat, err := f.Stat()
			if err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
				data, err := io.ReadAll(io.LimitReader(f, maxStateBytes+1))
				if err == nil && len(data) > 0 {
					if len(data) > maxStateBytes {
						fmt.Fprintf(stderr, "eval: state size read from stdin exceeds the maximum allowed limit (512KB)\n")
						return 1
					}
					stateContent = string(data)
				}
			}
		} else {
			data, err := io.ReadAll(io.LimitReader(stdin, maxStateBytes+1))
			if err == nil && len(data) > 0 {
				if len(data) > maxStateBytes {
					fmt.Fprintf(stderr, "eval: state size exceeds the maximum allowed limit (512KB)\n")
					return 1
				}
				stateContent = string(data)
			}
		}
	}

	question := strings.TrimSpace(*questionFlag)
	if question == "" && presetQuestion != "" {
		question = presetQuestion
	}
	if strings.TrimSpace(stateContent) == "" || (question == "" && len(batchQuestions) == 0) {
		fmt.Fprintln(stderr, "eval: -state and -question (or -preset/-presets) parameters are required. Usage: pipeline-ai eval -state <string|file> -question <question> [options]")
		return 1
	}

	if *thresholdFlag < 0.0 || *thresholdFlag > 1.0 {
		fmt.Fprintf(stderr, "eval: invalid threshold (must be between 0.0 and 1.0): %f\n", *thresholdFlag)
		return 1
	}

	mode := strings.ToLower(strings.TrimSpace(*modeFlag))
	if !modeExplicit && presetMode != "" {
		mode = presetMode
	}
	if mode == "" {
		mode = "noul"
	}
	if mode != "noul" && mode != "choice" && mode != "score" {
		fmt.Fprintf(stderr, "eval: invalid mode %q (use noul, choice, or score)\n", mode)
		return 1
	}

	var choices []string
	if mode == "choice" {
		for _, part := range strings.Split(*choicesFlag, ",") {
			p := strings.TrimSpace(part)
			if p != "" {
				choices = append(choices, p)
			}
		}
		if len(choices) < 2 {
			fmt.Fprintln(stderr, "eval: 'choice' mode requires at least 2 options via -choices (e.g., -choices a,b)")
			return 1
		}
	}

	if mode == "score" && *maxScoreFlag <= 0 {
		fmt.Fprintln(stderr, "eval: -max-score must be greater than zero")
		return 1
	}

	provider := strings.ToLower(strings.TrimSpace(*providerFlag))
	if provider == "" {
		provider = strings.ToLower(strings.TrimSpace(os.Getenv("PIPELINE_SEMANTIC_PROVIDER")))
	}

	model := strings.TrimSpace(*modelFlag)
	if model == "" {
		if provider == semantic.ProviderGemini || strings.Contains(*endpointFlag, semantic.GeminiEndpointHost) {
			model = semantic.DefaultGeminiModel
		} else if provider == semantic.ProviderKronk {
			model = strings.TrimSpace(os.Getenv(semantic.EnvKronkModel))
			if model == "" {
				model = semantic.DefaultKronkModel
			}
		}
	}

	thinkingLevel := strings.ToLower(strings.TrimSpace(*thinkingLevelFlag))
	if thinkingLevel == "" && (provider == semantic.ProviderGemini || strings.Contains(*endpointFlag, semantic.GeminiEndpointHost)) {
		thinkingLevel = semantic.DefaultGeminiThinkingLevel
	}

	endpoint := strings.TrimSpace(*endpointFlag)
	if endpoint == "" {
		endpoint = strings.TrimSpace(os.Getenv(semantic.EnvSemanticEndpoint))
	}
	if endpoint == "" {
		switch provider {
		case semantic.ProviderGemini:
			gemModel := model
			if gemModel == "" {
				gemModel = semantic.DefaultGeminiModel
			}
			endpoint = fmt.Sprintf(semantic.GeminiGenerateContentEndpointFormat, gemModel)
		case semantic.ProviderKronk:
			endpoint = strings.TrimSpace(os.Getenv(semantic.EnvKronkEndpoint))
			if endpoint == "" {
				endpoint = semantic.DefaultKronkEndpoint
			}
		default:
			endpoint = strings.TrimSpace(os.Getenv(semantic.EnvJevEndpoint))
		}
	}
	if endpoint == "" && provider == "" && strings.TrimSpace(os.Getenv(semantic.EnvKronkEndpoint)) != "" {
		provider = semantic.ProviderKronk
		endpoint = strings.TrimSpace(os.Getenv(semantic.EnvKronkEndpoint))
		if model == "" {
			model = strings.TrimSpace(os.Getenv(semantic.EnvKronkModel))
			if model == "" {
				model = semantic.DefaultKronkModel
			}
		}
	}
	if endpoint == "" && provider == "" && strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) != "" {
		provider = semantic.ProviderGemini
		if model == "" {
			model = semantic.DefaultGeminiModel
		}
		if thinkingLevel == "" {
			thinkingLevel = semantic.DefaultGeminiThinkingLevel
		}
		endpoint = fmt.Sprintf(semantic.GeminiGenerateContentEndpointFormat, model)
	}

	apiKey := strings.TrimSpace(*apiKeyFlag)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("PIPELINE_SEMANTIC_API_KEY"))
	}
	if apiKey == "" {
		if provider == semantic.ProviderKronk {
			apiKey = strings.TrimSpace(os.Getenv(semantic.EnvKronkAPIKey))
		} else if provider == semantic.ProviderGemini || strings.Contains(endpoint, semantic.GeminiEndpointHost) {
			apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
			if apiKey == "" {
				apiKey = strings.TrimSpace(os.Getenv("JEV_API_KEY"))
			}
		} else {
			apiKey = strings.TrimSpace(os.Getenv("JEV_API_KEY"))
			if apiKey == "" {
				apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
			}
		}
	}

	if endpoint == "" || (apiKey == "" && provider != semantic.ProviderKronk) {
		errMsg := "semantic sensor not configured (missing GEMINI_API_KEY or JEV_ENDPOINT/JEV_API_KEY)"
		cause := "No semantic provider credentials or endpoint were found in flags or environment variables."
		hint := "Configure GEMINI_API_KEY (for Gemini) or JEV_ENDPOINT and JEV_API_KEY (for Jev)."
		fixCmd := "export GEMINI_API_KEY=your-token  # or: export JEV_ENDPOINT=https://... JEV_API_KEY=your-token"
		if provider == semantic.ProviderGemini {
			errMsg = "semantic sensor not configured (missing GEMINI_API_KEY)"
			cause = "The Gemini provider was selected, but GEMINI_API_KEY is not set."
			hint = "Set the GEMINI_API_KEY environment variable or pass -api-key."
			fixCmd = "export GEMINI_API_KEY=your-token"
		}
		fmt.Fprintln(stderr, errMsg)
		fmt.Fprintf(stderr, "Cause: %s\n", cause)
		fmt.Fprintf(stderr, "Hint: %s\n", hint)
		fmt.Fprintf(stderr, "Suggested command: %s\n", fixCmd)
		if isJSON {
			res := struct {
				OK         bool   `json:"ok"`
				Configured bool   `json:"configured"`
				Message    string `json:"message"`
				Error      string `json:"error"`
				Cause      string `json:"cause,omitempty"`
				Hint       string `json:"hint,omitempty"`
				FixCommand string `json:"fix_command,omitempty"`
			}{
				OK:         false,
				Configured: false,
				Message:    errMsg,
				Error:      errMsg,
				Cause:      cause,
				Hint:       hint,
				FixCommand: fixCmd,
			}
			data, _ := json.MarshalIndent(res, "", "  ")
			fmt.Fprintln(stdout, string(data))
		}
		return 1
	}

	timeout := *timeoutFlag
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	client := semantic.NewClient(semantic.ClientConfig{
		Endpoint:      endpoint,
		APIKey:        apiKey,
		Timeout:       timeout,
		MaxBodyBytes:  10 * 1024 * 1024,
		Provider:      provider,
		Model:         model,
		ThinkingLevel: thinkingLevel,
	})

	req := semantic.EvalRequest{
		Mode:      mode,
		State:     stateContent,
		Question:  question,
		Threshold: *thresholdFlag,
		Choices:   choices,
		MaxScore:  *maxScoreFlag,
	}

	var activeDelID string
	if del, err := state.Get(*dirFlag); err == nil && del != nil {
		activeDelID = del.DeliveryID
	}

	secrets := []string{apiKey, os.Getenv("JEV_API_KEY"), os.Getenv("PIPELINE_SEMANTIC_API_KEY"), os.Getenv("GEMINI_API_KEY"), os.Getenv("KRONK_API_KEY")}

	if len(batchQuestions) > 0 {
		start := time.Now()
		batchRes, batchErr := client.EvalBatchNoul(ctx, stateContent, batchQuestions, *thresholdFlag)
		elapsed := time.Since(start)

		if batchErr != nil {
			sanitizedMsg := redactSecrets(batchErr.Error(), secrets...)
			if isJSON {
				res := map[string]any{"error": sanitizedMsg}
				data, _ := json.MarshalIndent(res, "", "  ")
				fmt.Fprintln(stdout, string(data))
			} else {
				fmt.Fprintf(stderr, "eval: batch semantic evaluation error: %s\n", sanitizedMsg)
			}
			return 1
		}

		keys := make([]string, 0, len(batchRes))
		for k := range batchRes {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		approved := true
		for _, k := range keys {
			dec := batchRes[k]
			ok := dec != nil && dec.Decision
			if !ok {
				approved = false
			}
			conf := 0.0
			if dec != nil {
				conf = dec.Confidence
			}
			_ = metrics.RecordSemanticEvalWithProvider(*dirFlag, activeDelID, "noul:"+k, provider, model, elapsed, ok, conf)
		}

		if isJSON {
			out := map[string]any{
				"approved": approved,
				"provider": provider,
				"model":    model,
				"results":  batchRes,
			}
			data, err := json.MarshalIndent(out, "", "  ")
			if err != nil {
				fmt.Fprintf(stderr, "eval: failed to encode JSON output: %v\n", err)
				return 1
			}
			fmt.Fprintln(stdout, string(data))
			if !approved {
				return 1
			}
			return 0
		}

		for _, k := range keys {
			dec := batchRes[k]
			status := "FAILED"
			conf := 0.0
			if dec != nil {
				if dec.Decision {
					status = "PASSED"
				}
				conf = dec.Confidence
			}
			fmt.Fprintf(stdout, "- %s: %s (confidence: %.2f)\n", k, status, conf)
		}
		verdict := "PASSED"
		if !approved {
			verdict = "FAILED"
		}
		fmt.Fprintf(stdout, "Verdict: %s\n", verdict)
		if !approved {
			return 1
		}
		return 0
	}

	start := time.Now()
	var resultObj any
	var conf float64
	var evalErr error

	var noulDec *semantic.NoulDecision
	var choiceDec *semantic.ChoiceDecision
	var scoreDec *semantic.ScoreDecision

	switch mode {
	case "noul":
		noulDec, evalErr = client.EvalNoul(ctx, req)
		if noulDec != nil {
			resultObj = noulDec
			conf = noulDec.Confidence
		}
	case "choice":
		choiceDec, evalErr = client.EvalChoice(ctx, req)
		if choiceDec != nil {
			resultObj = choiceDec
			conf = choiceDec.Confidence
		}
	case "score":
		scoreDec, evalErr = client.EvalScore(ctx, req)
		if scoreDec != nil {
			resultObj = scoreDec
			if scoreDec.MaxScore > 0 {
				conf = scoreDec.Score / scoreDec.MaxScore
			}
		}
	}

	_ = metrics.RecordSemanticEvalWithProvider(*dirFlag, activeDelID, mode, provider, model, time.Since(start), evalErr == nil, conf)

	if evalErr != nil {
		sanitizedMsg := redactSecrets(evalErr.Error(), secrets...)
		if isJSON {
			res := map[string]any{
				"error": sanitizedMsg,
			}
			data, _ := json.MarshalIndent(res, "", "  ")
			fmt.Fprintln(stdout, string(data))
		} else {
			fmt.Fprintf(stderr, "eval: semantic evaluation error: %s\n", sanitizedMsg)
		}
		return 1
	}

	if isJSON {
		data, err := json.MarshalIndent(resultObj, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "eval: failed to encode JSON output: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
		return 0
	}

	switch mode {
	case "choice":
		fmt.Fprintf(stdout, "Selection: %s\nConfidence: %.2f\nReason: %s\nLatency: %dms\n",
			choiceDec.Selected, choiceDec.Confidence, choiceDec.Reason, choiceDec.LatencyMs)
	case "score":
		fmt.Fprintf(stdout, "Score: %.2f / %.2f\nReason: %s\nLatency: %dms\n",
			scoreDec.Score, scoreDec.MaxScore, scoreDec.Reason, scoreDec.LatencyMs)
	default:
		fmt.Fprintf(stdout, "Decision: %v\nConfidence: %.2f\nReason: %s\nLatency: %dms\n",
			noulDec.Decision, noulDec.Confidence, noulDec.Reason, noulDec.LatencyMs)
	}
	return 0
}

func redactSecrets(msg string, secrets ...string) string {
	out := msg
	for _, s := range secrets {
		s = strings.TrimSpace(s)
		if s != "" && strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, "[REDACTED]")
		}
	}
	return out
}

func runTriage(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return writeCLIError(
			stdout, stderr, agentMode,
			"triage: missing required subcommand",
			"The 'triage' command requires a subcommand (e.g., classify).",
			"Use 'pipeline-ai triage classify -text \"...\"' to classify a request.",
			"pipeline-ai triage classify -text \"add health endpoint\" -json",
		)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub != "classify" {
		return writeCLIError(
			stdout, stderr, agentMode,
			fmt.Sprintf("triage: unknown subcommand: %q", sub),
			"Only the 'classify' subcommand is currently supported.",
			"Use 'pipeline-ai triage classify' to classify a request.",
			"pipeline-ai triage classify -text \"...\" -json",
		)
	}

	fs := flag.NewFlagSet("triage classify", flag.ContinueOnError)
	fs.SetOutput(stderr)

	textFlag := fs.String("text", "", "textual description of the request")
	pathsFlag := fs.String("paths", "", "comma-separated list of affected paths")
	labelsFlag := fs.String("labels", "", "comma-separated list of labels")
	dirFlag := fs.String("dir", ".", "project root directory")
	asJSON := fs.Bool("json", false, "output structured result in JSON format")

	if err := fs.Parse(args[1:]); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	text := strings.TrimSpace(*textFlag)
	paths := splitCSV(*pathsFlag)
	labels := splitCSV(*labelsFlag)

	if text == "" && len(paths) == 0 && len(labels) == 0 {
		return writeCLIError(
			stdout, stderr, isJSON,
			"triage classify: provide at least -text, -paths, or -labels",
			"No input data was provided for deterministic classification.",
			"Pass the request description in -text, files in -paths, or labels in -labels.",
			"pipeline-ai triage classify -text \"fix parser bug\" -paths \"internal/parser/parser.go\" -json",
		)
	}

	cfg, err := config.Load(*dirFlag)
	if err != nil {
		cfg = nil
	}

	res := triage.Classify(triage.Input{
		Text:   text,
		Paths:  paths,
		Labels: labels,
	}, cfg)

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(stderr, "triage classify: failed to encode JSON: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(stdout, "Type: %s\n", res.Type)
	fmt.Fprintf(stdout, "Security required: %v\n", res.RequireSecurity)
	if len(res.SecurityReasons) > 0 {
		fmt.Fprintf(stdout, "Security reasons: %s\n", strings.Join(res.SecurityReasons, "; "))
	}
	if len(res.SuggestedModules) > 0 {
		fmt.Fprintf(stdout, "Suggested modules: %s\n", strings.Join(res.SuggestedModules, ", "))
	}
	fmt.Fprintf(stdout, "Suggested skills: %s\n", strings.Join(res.SuggestedSkills, " -> "))
	fmt.Fprintf(stdout, "Clarity OK: %v\n", res.ClarityGate.Clear)
	if len(res.ClarityGate.Warnings) > 0 {
		fmt.Fprintf(stdout, "Clarity warnings: %s\n", strings.Join(res.ClarityGate.Warnings, "; "))
	}
	fmt.Fprintf(stdout, "Needs LLM: %v\n", res.NeedsLLM)
	return 0
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func runPR(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return writeCLIError(
			stdout, stderr, agentMode,
			"pr: missing required subcommand",
			"The 'pr' command requires a subcommand (e.g., comments).",
			"Use 'pipeline-ai pr comments [-pr <num>] [-dir .] [-json]' to collect PR comments and checks.",
			"pipeline-ai pr comments -json",
		)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub != "comments" {
		return writeCLIError(
			stdout, stderr, agentMode,
			fmt.Sprintf("pr: unknown subcommand: %q", sub),
			"Only the 'comments' subcommand is currently supported.",
			"Use 'pipeline-ai pr comments' to collect and classify Pull Request comments.",
			"pipeline-ai pr comments -json",
		)
	}

	fs := flag.NewFlagSet("pr comments", flag.ContinueOnError)
	fs.SetOutput(stderr)

	prNumber := fs.Int("pr", 0, "Pull Request number (optional; defaults to current branch's PR)")
	dirFlag := fs.String("dir", ".", "repository root directory")
	maxBodyChars := fs.Int("max-body-chars", pr.DefaultMaxBodyChars, "maximum character limit per comment")
	asJSON := fs.Bool("json", false, "output structured report in JSON format")

	if err := fs.Parse(args[1:]); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	report, err := pr.Collect(context.Background(), pr.Options{
		Dir:          *dirFlag,
		PRNumber:     *prNumber,
		MaxBodyChars: *maxBodyChars,
	})
	if err != nil {
		return writeCLIError(
			stdout, stderr, isJSON,
			fmt.Sprintf("pr comments: %v", err),
			"Could not collect Pull Request data via gh CLI.",
			"Check that 'gh' is authenticated (gh auth status) and that an open PR exists for the branch or specified number.",
			"gh auth status",
		)
	}

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "pr comments: failed to encode JSON: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(stdout, "PR #%d: %s\n", report.PRNumber, report.Title)
	if report.URL != "" {
		fmt.Fprintf(stdout, "URL: %s\n", report.URL)
	}
	fmt.Fprintf(stdout, "Comments: %d (blockers=%d, suggestions=%d, questions=%d, nitpicks=%d)\n",
		report.TotalComments, report.Blockers, report.Suggestions, report.Questions, report.Nitpicks)
	fmt.Fprintf(stdout, "Failing checks: %d\n", report.FailingChecks)
	for _, c := range report.Comments {
		loc := ""
		if c.Path != "" {
			if c.Line > 0 {
				loc = fmt.Sprintf(" [%s:%d]", c.Path, c.Line)
			} else {
				loc = fmt.Sprintf(" [%s]", c.Path)
			}
		}
		fmt.Fprintf(stdout, "- (%s/%s) @%s%s: %s\n", c.Severity, c.Category, c.Author, loc, c.Body)
	}
	return 0
}

func runQueue(args []string, agentMode bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return writeCLIError(
			stdout, stderr, agentMode,
			"queue: missing required subcommand",
			"The 'queue' command requires a subcommand: add, next, done, fail, or list.",
			"Use 'pipeline-ai queue list [-dir .] [-json]' to inspect the queue.",
			"pipeline-ai queue list -json",
		)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	subArgs := args[1:]

	switch sub {
	case "add":
		fs := flag.NewFlagSet("queue add", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "project root directory")
		idFlag := fs.String("id", "", "unique task identifier (required)")
		titleFlag := fs.String("title", "", "task title (required)")
		kindFlag := fs.String("kind", queue.KindImplement, "task kind: resolve_pr, finalize, or implement")
		maxAttemptsFlag := fs.Int("max-attempts", queue.DefaultMaxAttempts, "attempt limit before circuit breaker trips")
		asJSON := fs.Bool("json", false, "output structured result in JSON format")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.Add(*dirFlag, *idFlag, *titleFlag, *kindFlag, *maxAttemptsFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Could not add the task to the queue.",
				"Provide -id, -title, and a valid -kind (resolve_pr, finalize, implement).",
				"pipeline-ai queue add -id TASK-1 -title \"Implement feature\" -kind implement -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue add: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Task added: %s (%s) [%s] - %s\n", task.ID, task.Kind, task.Status, task.Title)
		return 0

	case "next":
		fs := flag.NewFlagSet("queue next", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "project root directory")
		claimFlag := fs.Bool("claim", false, "mark the next selected task as in_progress")
		asJSON := fs.Bool("json", false, "output structured result in JSON format")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.Next(*dirFlag, *claimFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Could not query the next task in the queue.",
				"Check the integrity of .pipeline-state/queue.json.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue next: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		if task == nil {
			fmt.Fprintln(stdout, "No pending tasks in the queue.")
			return 0
		}

		fmt.Fprintf(stdout, "Next task: %s (%s) [%s] - %s\n", task.ID, task.Kind, task.Status, task.Title)
		return 0

	case "done":
		fs := flag.NewFlagSet("queue done", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "project root directory")
		idFlag := fs.String("id", "", "identifier of the completed task (required)")
		asJSON := fs.Bool("json", false, "output structured result in JSON format")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.MarkDone(*dirFlag, *idFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Could not mark the task as completed.",
				"Provide an existing -id in the queue.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue done: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Task completed: %s [%s]\n", task.ID, task.Status)
		return 0

	case "fail":
		fs := flag.NewFlagSet("queue fail", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "project root directory")
		idFlag := fs.String("id", "", "identifier of the failed task (required)")
		reasonFlag := fs.String("reason", "", "failure reason")
		asJSON := fs.Bool("json", false, "output structured result in JSON format")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.MarkFailed(*dirFlag, *idFlag, *reasonFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Could not record task failure.",
				"Provide an existing -id in the queue.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue fail: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Failure recorded: %s [%s] (attempts %d/%d)\n", task.ID, task.Status, task.Attempts, task.MaxAttempts)
		return 0

	case "list":
		fs := flag.NewFlagSet("queue list", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "project root directory")
		asJSON := fs.Bool("json", false, "output list and statistics in JSON format")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		tasks, stats, err := queue.List(*dirFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Could not list the task queue.",
				"Check the integrity of .pipeline-state/queue.json.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			payload := struct {
				Tasks []queue.Task `json:"tasks"`
				Stats queue.Stats  `json:"stats"`
			}{
				Tasks: tasks,
				Stats: stats,
			}
			if err := enc.Encode(payload); err != nil {
				fmt.Fprintf(stderr, "queue list: failed to encode JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Queue: total=%d (pending=%d, in_progress=%d, done=%d, blocked=%d)\n",
			stats.Total, stats.Pending, stats.InProgress, stats.Done, stats.Blocked)
		for _, t := range tasks {
			fmt.Fprintf(stdout, "- %s (%s) [%s] attempts=%d/%d: %s\n", t.ID, t.Kind, t.Status, t.Attempts, t.MaxAttempts, t.Title)
		}
		return 0

	default:
		return writeCLIError(
			stdout, stderr, agentMode,
			fmt.Sprintf("queue: unknown subcommand: %q", sub),
			"Supported subcommands: add, next, done, fail, list.",
			"Use 'pipeline-ai queue list -json' to inspect the queue.",
			"pipeline-ai queue list -json",
		)
	}
}
