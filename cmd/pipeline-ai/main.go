// Command pipeline-ai é a CLI unificada do toolkit de governança de agentes pipeline-ai.
//
// Suporta os subcomandos:
//   - init: inicializa novo projeto no padrão (desktop ou api)
//   - hook: executa o hook PreToolUse que bloqueia edição direta
//   - validate: valida relatório de delivery e salvaguardas de git
//   - sync: sincroniza/atualiza skills e regras (.agents/) em projetos existentes
//   - delivery: gerencia a delivery ativa (open, close, status)
//   - sensor: executa sensores estruturados do projeto (-json suportado)
//   - module: gerencia módulos opcionais (list, enable, disable)
//   - doctor: diagnostica o ambiente local e configurações do projeto
//   - version: exibe a versão instalada
//   - help: exibe mensagem de ajuda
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

const version = "v0.15.0"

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
		errMsg := fmt.Sprintf("pipeline-ai: comando desconhecido: %q", cmd)
		cause := "O subcomando informado não corresponde a nenhum comando registrado na CLI."
		hint := "Execute 'pipeline-ai schema' ou 'pipeline-ai help' para listar os comandos disponíveis."
		fixCmd := "pipeline-ai schema"
		if sug != "" {
			hint = fmt.Sprintf("Você quis dizer '%s'? Execute 'pipeline-ai schema' para listar comandos.", sug)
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
		fmt.Fprintf(stderr, "Causa: %s\n", cause)
	}
	if hint != "" {
		fmt.Fprintf(stderr, "Dica: %s\n", hint)
	}
	if fixCmd != "" {
		fmt.Fprintf(stderr, "Comando sugerido: %s\n", fixCmd)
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
	fmt.Fprintln(w, "Uso: pipeline-ai <comando> [argumentos]")
	fmt.Fprintln(w, "     pipeline-ai [-agent|-no-agent] <comando> [argumentos]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags globais:")
	fmt.Fprintln(w, "  -agent, --agent          Ativa modo agente (saída estruturada em JSON, desativa prompts interativos)")
	fmt.Fprintln(w, "  -no-agent, --no-agent    Força modo humano interativo (ignora variáveis de ambiente)")
	fmt.Fprintln(w, "  -schema, --schema        Emite o schema JSON da CLI ou do comando sem efeitos colaterais")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Comandos disponíveis:")
	fmt.Fprintln(w, "  init       Inicializa um novo projeto com o padrão pipeline-ai (suporta -non-interactive, -json)")
	fmt.Fprintln(w, "  hook       Executa o hook PreToolUse que impede edição direta em caminhos protegidos")
	fmt.Fprintln(w, "  run        Executa a suíte integrada de gates de governança (doctor, sensor, validate)")
	fmt.Fprintln(w, "  validate   Valida o relatório de delivery e salvaguardas de segurança antes do PR")
	fmt.Fprintln(w, "  handoff    Valida integridade e contratos de blocos de handoff (validate [-json])")
	fmt.Fprintln(w, "  sync       Sincroniza skills, regras e hooks em .agents/ a partir dos templates (-json)")
	fmt.Fprintln(w, "  delivery   Gerencia o ciclo de vida da delivery ativa (open, close, status [-json])")
	fmt.Fprintln(w, "  doctor     Diagnostica o ambiente local (Go 1.24+, git, gh, hooks e .pipeline-ai.json)")
	fmt.Fprintln(w, "  module     Gerencia módulos opcionais do pipeline (list [-json], enable, disable)")
	fmt.Fprintln(w, "  sensor     Executa os sensores de qualidade (fmt, vet, test) com saída estruturada")
	fmt.Fprintln(w, "  metrics    Exibe métricas de engenharia e governança DORA (summary, list)")
	fmt.Fprintln(w, "  dashboard  Gera e renderiza dashboard HTML interativo de engenharia e métricas")
	fmt.Fprintln(w, "  mcp        Executa o servidor MCP sobre stdio (JSON-RPC 2.0)")
	fmt.Fprintln(w, "  eval       Submete uma avaliação semântica calibrada (System One / Jev)")
	fmt.Fprintln(w, "  debt       Lista atalhos deliberados (// shortcut:) com limites e gatilhos de evolução")
	fmt.Fprintln(w, "  triage     Classifica demandas deterministicamente (classify [-text] [-paths] [-labels] [-json])")
	fmt.Fprintln(w, "  pr         Coleta e classifica comentários e checks de Pull Request (comments [-pr] [-dir] [-json])")
	fmt.Fprintln(w, "  queue      Gerencia a fila priorizada de tarefas de agentes (add, next, done, fail, list [-json])")
	fmt.Fprintln(w, "  plugin     Gerencia o bundle e instalação do plugin Antigravity (verify, install [-json])")
	fmt.Fprintln(w, "  schema     Emite o schema JSON de introspecção da CLI ou de um comando [comando]")
	fmt.Fprintln(w, "  version    Exibe a versão do pipeline-ai (-json)")
	fmt.Fprintln(w, "  help       Exibe esta mensagem de ajuda")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Execute 'pipeline-ai <comando> --help' para detalhes sobre opções específicas.")
}

func runRun(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto")
	delivery := fs.String("delivery", "", "ID da delivery a validar (ex: DEL-001)")
	report := fs.String("report", "", "caminho do relatório de delivery")
	noGit := fs.Bool("no-git", false, "pula verificações dependentes do git")
	baseRef := fs.String("base", "", "referência git para o diff")
	maxOutputBytes := fs.Int("max-output-bytes", sensor.DefaultMaxOutputBytes, "limite máximo de bytes na saída dos sensores")
	vulnFlag := fs.Bool("vuln", false, "Inclui auditoria govulncheck no estágio de sensores")
	semanticGateFlag := fs.Bool("semantic-gate", false, "Executa gate semântico opcional (YAGNI) após validação")
	asJSON := fs.Bool("json", false, "emite os resultados consolidados em JSON")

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
		fmt.Fprintf(stderr, "pipeline-ai run: erro: %v\n", err)
		return 1
	}

	if *asJSON || agentMode {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(stderr, "erro ao serializar JSON: %v\n", err)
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
		fmt.Fprintf(stdout, "Status geral: %s\n", res.Overall)
	}

	if !res.OK {
		return 1
	}
	return 0
}

func runValidate(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)

	baseRef := fs.String("base", "", "referência git para o diff (default: base_ref do config)")
	noGit := fs.Bool("no-git", false, "pula as checagens que dependem do git")
	asJSON := fs.Bool("json", false, "emite o resultado estruturado em JSON")

	if err := fs.Parse(args); err != nil {
		return validate.ExitBadUsage
	}

	if fs.NArg() != 1 {
		return writeCLIError(
			stdout,
			stderr,
			*asJSON || agentMode,
			"relatório de delivery não informado e nenhuma delivery ativa encontrada",
			"O comando validate exige o caminho do relatório .md ou uma delivery ativa no diretório atual.",
			"Informe o caminho do relatório como argumento ou abra uma delivery antes de validar.",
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
		fmt.Fprintln(stderr, "uso: pipeline-ai handoff <subcomando> [flags] [argumento]")
		fmt.Fprintln(stderr, "Subcomandos disponíveis: validate")
		return 1
	}

	sub := strings.ToLower(args[0])
	switch sub {
	case "validate":
		fs := flag.NewFlagSet("handoff validate", flag.ContinueOnError)
		fs.SetOutput(stderr)
		asJSON := fs.Bool("json", false, "emite resultado estruturado em JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return 1
		}
		if fs.NArg() == 0 {
			fmt.Fprintln(stderr, "uso: pipeline-ai handoff validate [-json] <arquivo-ou-string>")
			return 1
		}

		target := fs.Arg(0)
		var content string

		fileInfo, statErr := os.Stat(target)
		if statErr == nil && !fileInfo.IsDir() {
			data, err := os.ReadFile(target)
			if err != nil {
				fmt.Fprintf(stderr, "erro ao ler arquivo %s: %v\n", target, err)
				return 1
			}
			content = string(data)
		} else {
			isBlock := strings.Contains(target, "\n") || strings.Contains(target, "DE:")
			if !isBlock && (strings.Contains(target, "/") || strings.Contains(target, `\`) || strings.HasSuffix(target, ".txt") || strings.HasSuffix(target, ".md")) {
				fmt.Fprintf(stderr, "arquivo não encontrado: %s\n", target)
				return 1
			}
			content = target
		}

		res, err := handoff.ValidateContent(content)
		if res == nil {
			errMsg := "erro ao validar handoff"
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
				fmt.Fprintf(stderr, "erro ao serializar JSON: %v\n", err)
				return 1
			}
		} else {
			if res.Valid {
				fmt.Fprintln(stdout, "Handoff Válido: OK")
				if res.Handoff != nil {
					fmt.Fprintf(stdout, "  DE:       %s\n", res.Handoff.De)
					fmt.Fprintf(stdout, "  PARA:     %s\n", res.Handoff.Para)
					fmt.Fprintf(stdout, "  DELIVERY: %s\n", res.Handoff.DeliveryID)
					fmt.Fprintf(stdout, "  STATUS:   %s\n", res.Handoff.Status)
					fmt.Fprintf(stdout, "  PROXIMO:  %s\n", res.Handoff.Proximo)
				}
			} else {
				fmt.Fprintln(stderr, "Handoff Inválido:")
				for _, e := range res.Errors {
					fmt.Fprintf(stderr, "  - [ERRO] %s\n", e)
				}
				for _, w := range res.Warnings {
					fmt.Fprintf(stderr, "  - [AVISO] %s\n", w)
				}
			}
		}

		if !res.Valid {
			return 1
		}
		return 0

	default:
		fmt.Fprintf(stderr, "pipeline-ai handoff: subcomando desconhecido: %q\n", sub)
		return 1
	}
}

func runSensor(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sensor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto a ser analisado")
	maxOutputBytes := fs.Int("max-output-bytes", sensor.DefaultMaxOutputBytes, "limite máximo de bytes na saída de cada sensor")
	verboseOutput := fs.Bool("verbose-output", false, "preserva logs verbosos de testes que passaram até o limite de bytes")
	vulnFlag := fs.Bool("vuln", false, "Executa auditoria de vulnerabilidades (govulncheck ./...)")
	asJSON := fs.Bool("json", false, "emite os resultados estruturados em JSON")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	res, err := sensor.RunWithOptions(*dir, sensor.Options{
		MaxOutputBytes: *maxOutputBytes,
		VerboseOutput:  *verboseOutput,
		IncludeVuln:    *vulnFlag,
	})
	if err != nil {
		fmt.Fprintf(stderr, "sensor: erro na execução: %v\n", err)
		return 1
	}

	if *asJSON || agentMode {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(stderr, "sensor: erro ao serializar JSON: %v\n", err)
			return 1
		}
	} else {
		fmt.Fprintf(stdout, "Status geral: %s\n", res.Overall)
		fmt.Fprintf(stdout, "Testes executados: %d\n", res.TestsRun)
		for _, s := range res.Sensors {
			line := fmt.Sprintf("- [%s] %s: %s", s.Status, s.Name, s.Message)
			if s.Truncated {
				line += fmt.Sprintf(" (saída parcial: %d bytes omitidos)", s.OmittedBytes)
			}
			fmt.Fprintln(stdout, line)
			if len(s.FailedTests) > 0 {
				fmt.Fprintf(stdout, "  Testes falhos: %s\n", strings.Join(s.FailedTests, ", "))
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

	dir := fs.String("dir", ".", "diretório raiz do projeto a ser sincronizado")
	dryRunFlag := fs.Bool("dry-run", false, "Simula a operação e lista os arquivos afetados sem escrever no disco")
	asJSON := fs.Bool("json", false, "Exibe o resultado em formato JSON")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	if *dryRunFlag {
		plan, err := scaffold.PlanSync(*dir)
		if err != nil {
			fmt.Fprintf(stderr, "ERRO: %v\n", err)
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
		fmt.Fprintf(stdout, "Dry-run sync em %q (%d arquivos):\n", plan.Dir, plan.Total)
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
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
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
			"message": "Skills e regras sincronizadas com sucesso.",
		})
		return 0
	}

	return 0
}

func runDoctor(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto a ser verificado")
	asJSON := fs.Bool("json", false, "emite o diagnóstico estruturado em formato JSON")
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
		fmt.Fprintln(stderr, "uso: pipeline-ai module <list|enable|disable> [nome] [-dir <caminho>]")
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
		fmt.Fprintln(stderr, "uso: pipeline-ai module <list|enable|disable> [nome] [-dir <caminho>]")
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
			fmt.Fprintf(stderr, "module: erro ao carregar configuração: %v\n", err)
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

		fmt.Fprintln(stdout, "Módulos opcionais do pipeline-ai:")
		for _, m := range mods {
			status := "[desabilitado]"
			if cfg.IsModuleEnabled(m) {
				status = "[habilitado / ativo]"
			}
			fmt.Fprintf(stdout, "  - %-20s %s\n", m, status)
		}
		return 0

	case "enable":
		if len(filtered) < 2 {
			fmt.Fprintln(stderr, "module enable: nome do módulo não especificado")
			return 1
		}
		modName := filtered[1]
		cfg, err := config.Load(dir)
		if err != nil {
			fmt.Fprintf(stderr, "module: erro ao carregar configuração: %v\n", err)
			return 1
		}
		if err := cfg.EnableModule(modName); err != nil {
			fmt.Fprintf(stderr, "module enable: erro: %v\n", err)
			return 1
		}
		if err := cfg.Save(); err != nil {
			fmt.Fprintf(stderr, "module enable: erro ao salvar: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Módulo %q habilitado com sucesso.\n", modName)
		return 0

	case "disable":
		if len(filtered) < 2 {
			fmt.Fprintln(stderr, "module disable: nome do módulo não especificado")
			return 1
		}
		modName := filtered[1]
		cfg, err := config.Load(dir)
		if err != nil {
			fmt.Fprintf(stderr, "module: erro ao carregar configuração: %v\n", err)
			return 1
		}
		if err := cfg.DisableModule(modName); err != nil {
			fmt.Fprintf(stderr, "module disable: erro: %v\n", err)
			return 1
		}
		if err := cfg.Save(); err != nil {
			fmt.Fprintf(stderr, "module disable: erro ao salvar: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Módulo %q desabilitado com sucesso.\n", modName)
		return 0

	default:
		fmt.Fprintf(stderr, "module: subcomando inválido ou desconhecido: %q\n", subcmd)
		return 1
	}
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	s := mcp.NewServer(*dir)
	if err := s.ServeStream(stdin, stdout, stderr); err != nil && err != io.EOF {
		fmt.Fprintf(stderr, "mcp: erro no servidor: %v\n", err)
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
		fmt.Fprintf(stderr, "pipeline-ai delivery: subcomando desconhecido %q (use open, close ou status)\n", sub)
		return 1
	}
}

func printDeliveryUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso: pipeline-ai delivery <open|close|status> [opções]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcomandos:")
	fmt.Fprintln(w, "  open <DEL-ID> [-task <TASK_CODE>] [-ttl <duration>] [-dir <dir>] [-worktree]")
	fmt.Fprintln(w, "  close [-dir <dir>] [-remove-worktree]")
	fmt.Fprintln(w, "  status [-dir <dir>] [-json]")
}

func runDeliveryOpen(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delivery open", flag.ContinueOnError)
	fs.SetOutput(stderr)

	task := fs.String("task", "", "código da tarefa (opcional)")
	ttlStr := fs.String("ttl", "168h", "tempo de validade (TTL), ex: 2h, 48h, 7d")
	dir := fs.String("dir", ".", "diretório raiz do projeto")
	useWorktree := fs.Bool("worktree", false, "cria um git worktree isolado para a delivery")

	boolFlags := map[string]bool{
		"-worktree":  true,
		"--worktree": true,
	}

	// Reorganiza argumentos para permitir flags antes ou depois do delivery_id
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
		fmt.Fprintln(stderr, "ERRO: delivery_id é obrigatório. Exemplo: pipeline-ai delivery open DEL-001")
		return 1
	}

	delivID := strings.TrimSpace(posArgs[0])

	ttl, err := time.ParseDuration(*ttlStr)
	if err != nil {
		fmt.Fprintf(stderr, "ERRO: ttl %q inválido: %v\n", *ttlStr, err)
		return 1
	}

	if *useWorktree {
		wtPath, branch, err := state.CreateWorktree(*dir, delivID, *task)
		if err != nil {
			fmt.Fprintf(stderr, "ERRO ao criar worktree: %v\n", err)
			return 1
		}
		if _, err := state.OpenWithWorktree(*dir, delivID, *task, ttl, wtPath, branch); err != nil {
			fmt.Fprintf(stderr, "ERRO ao abrir delivery: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Delivery %s aberta com sucesso (TTL: %v).\n", delivID, ttl)
		fmt.Fprintf(stdout, "Worktree: %s\n", wtPath)
		fmt.Fprintf(stdout, "Branch:   %s\n", branch)
		return 0
	}

	if err := state.Open(*dir, delivID, *task, ttl); err != nil {
		fmt.Fprintf(stderr, "ERRO ao abrir delivery: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Delivery %s aberta com sucesso (TTL: %v).\n", delivID, ttl)
	return 0
}

func runDeliveryClose(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delivery close", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto")
	removeWorktree := fs.Bool("remove-worktree", false, "remove o git worktree associado à delivery ativa")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	d, _ := state.Get(*dir)

	if *removeWorktree && d != nil && strings.TrimSpace(d.WorktreePath) != "" {
		if err := state.RemoveWorktree(*dir, d.WorktreePath); err != nil {
			fmt.Fprintf(stderr, "ERRO ao remover worktree: %v\n", err)
			return 1
		}
	}

	if err := state.Close(*dir); err != nil {
		fmt.Fprintf(stderr, "ERRO ao fechar delivery: %v\n", err)
		return 1
	}

	if d != nil && strings.TrimSpace(d.DeliveryID) != "" {
		_ = metrics.RecordDeliveryClose(*dir, d.DeliveryID, d.TaskCode, d.OpenedAt, time.Now().UTC())
	}

	fmt.Fprintln(stdout, "Delivery ativa fechada com sucesso.")
	return 0
}

func runDeliveryStatus(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("delivery status", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto")
	asJSON := fs.Bool("json", false, "Exibe o status em formato JSON")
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
		fmt.Fprintln(stdout, "nenhuma delivery ativa")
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
			fmt.Fprintf(stdout, "Delivery ativa: %s (EXPIRADA em %s)\n", d.DeliveryID, d.ExpiresAt.Format(time.RFC3339))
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
		fmt.Fprintln(stdout, "nenhuma delivery ativa")
		return 0
	}

	fmt.Fprintf(stdout, "Delivery ativa: %s\n", d.DeliveryID)
	if d.TaskCode != "" {
		fmt.Fprintf(stdout, "Task:           %s\n", d.TaskCode)
	}
	if d.WorktreePath != "" {
		fmt.Fprintf(stdout, "Worktree:       %s\n", d.WorktreePath)
	}
	if d.Branch != "" {
		fmt.Fprintf(stdout, "Branch:         %s\n", d.Branch)
	}
	fmt.Fprintf(stdout, "Aberta em:      %s\n", d.OpenedAt.Format(time.RFC3339))
	fmt.Fprintf(stdout, "Expira em:      %s\n", d.ExpiresAt.Format(time.RFC3339))
	return 0
}

func runInit(args []string, stdin io.Reader, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts scaffold.Options
	fs.StringVar(&opts.Name, "name", "", "Nome do projeto (obrigatório)")
	fs.StringVar(&opts.Type, "type", "", "Formato do projeto: desktop, api ou cli")
	fs.StringVar(&opts.Database, "db", "", "Banco de dados: postgres, mongo ou dynamo (default: postgres)")
	fs.StringVar(&opts.Module, "module", "", "Caminho do módulo Go (ex: github.com/user/repo)")
	fs.StringVar(&opts.TargetDir, "dir", ".", "Diretório de destino (padrão: diretório atual)")
	fs.StringVar(&opts.Summary, "summary", "", "Uma frase descritiva sobre o projeto")
	noGit := fs.Bool("no-git", false, "Não inicializa repositório Git")
	nonInteractiveFlag := fs.Bool("non-interactive", false, "Desativa prompts interativos")
	dryRunFlag := fs.Bool("dry-run", false, "Simula a operação e lista os arquivos afetados sem escrever no disco")
	asJSON := fs.Bool("json", false, "Exibe o resultado em formato JSON")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	nonInteractive := *nonInteractiveFlag || agentMode || !isTTY(stdin)

	// Se executado sem flags interativas e name não foi fornecido
	if opts.Name == "" {
		if nonInteractive {
			return writeCLIError(
				stdout,
				stderr,
				isJSON,
				"parâmetro obrigatório -name ausente em modo não-interativo",
				"Sem a flag -name em modo não-interativo (ou sem TTY), não é possível solicitar o nome do projeto.",
				"Informe -name <nome> ao executar init não-interativo (ex: -name meu-app).",
				"pipeline-ai init -name meu-app -type desktop -db postgres -no-git",
			)
		}

		reader := bufio.NewReader(stdin)
		fmt.Print("Nome do projeto: ")
		text, _ := reader.ReadString('\n')
		opts.Name = strings.TrimSpace(text)
		if opts.Name == "" {
			fmt.Fprintln(stderr, "Erro: nome do projeto não pode ser vazio.")
			return 1
		}
	}

	if opts.Type == "" {
		if nonInteractive {
			opts.Type = "desktop"
		} else {
			reader := bufio.NewReader(stdin)
			fmt.Println("\nEscolha o formato do projeto:")
			fmt.Println("  1) desktop (Go + Wails v3 + React num binário único)")
			fmt.Println("  2) api     (Servidor Go API + UI React)")
			fmt.Println("  3) cli     (Aplicação de linha de comando ou terminal em Go)")
			fmt.Print("Opção [1/2/3, default: 1]: ")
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
			fmt.Println("\nEscolha o banco de dados:")
			fmt.Println("  1) PostgreSQL (Relacional)")
			fmt.Println("  2) MongoDB    (Documento)")
			fmt.Println("  3) DynamoDB   (NoSQL Key-Value)")
			fmt.Print("Opção [1/2/3, default: 1]: ")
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
			fmt.Fprintf(stderr, "\nERRO ao simular inicialização: %v\n", err)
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
		fmt.Fprintf(stdout, "Dry-run init em %q (%d arquivos):\n", plan.Dir, plan.Total)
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
		fmt.Fprintf(stdout, "\nInicializando projeto %q (%s, %s)...\n", opts.Name, opts.Type, opts.Database)
	}

	if err := scaffold.Scaffold(opts); err != nil {
		fmt.Fprintf(stderr, "\nERRO ao inicializar projeto: %v\n", err)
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

	fmt.Fprintln(stdout, "\nSucesso! Projeto configurado com o padrão pipeline-ai.")
	fmt.Fprintf(stdout, "Diretório: %s\n\n", opts.TargetDir)
	return 0
}

func runMetrics(args []string, agentMode bool, stdout, stderr io.Writer) int {
	var subcmd string
	var flagArgs []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flagArgs = append(flagArgs, arg)
			if (arg == "-dir" || arg == "-window") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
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

	dir := fs.String("dir", ".", "diretório raiz do projeto")
	asJSON := fs.Bool("json", false, "emite os resultados estruturados em JSON")
	windowDays := fs.Float64("window", 0, "janela de cálculo em dias (opcional)")

	if err := fs.Parse(flagArgs); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "metrics: diretório inválido: %v\n", err)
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
			fmt.Fprintf(stderr, "metrics summary: erro ao calcular métricas DORA: %v\n", err)
			return 1
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(dora); err != nil {
				fmt.Fprintf(stderr, "metrics summary: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintln(stdout, "Métricas DORA do Pipeline:")
		fmt.Fprintf(stdout, "  Deployment Frequency:    %.2f deploys/dia (total: %d)\n", dora.DeploymentFrequency, dora.DeploymentsTotal)
		fmt.Fprintf(stdout, "  Lead Time for Changes:   %s\n", dora.LeadTimeForChanges)
		fmt.Fprintf(stdout, "  Change Failure Rate:     %.1f%% (falhas: %d)\n", dora.ChangeFailureRate, dora.FailedDeployments)
		fmt.Fprintf(stdout, "  Time to Restore Service: %s (restaurações: %d)\n", dora.TimeToRestore, dora.RestoresTotal)
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "Sensor Semântico (Jev):")
		fmt.Fprintf(stdout, "  Total de Avaliações:     %d (aprovadas: %d, reprovadas: %d)\n",
			dora.Semantic.TotalEvaluations, dora.Semantic.ApprovedTotal, dora.Semantic.RejectedTotal)
		fmt.Fprintf(stdout, "  Taxa de Aprovação:       %.1f%%\n", dora.Semantic.ApprovalRate)
		fmt.Fprintf(stdout, "  Confiança Média:         %.1f%% (latência média: %s)\n",
			dora.Semantic.AverageConfidence*100.0, dora.Semantic.AverageDuration)
		fmt.Fprintf(stdout, "  Por Modo:                noul=%d, choice=%d, score=%d\n",
			dora.Semantic.ByMode["noul"], dora.Semantic.ByMode["choice"], dora.Semantic.ByMode["score"])
		return 0

	case "list":
		data, err := metrics.Load(absDir)
		if err != nil {
			fmt.Fprintf(stderr, "metrics list: erro ao carregar métricas: %v\n", err)
			return 1
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(data); err != nil {
				fmt.Fprintf(stderr, "metrics list: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintln(stdout, "Entregas registradas:")
		if len(data.Deliveries) == 0 {
			fmt.Fprintln(stdout, "  (nenhuma entrega registrada)")
		} else {
			for _, d := range data.Deliveries {
				status := "SUCESSO"
				if !d.Success {
					status = "FALHA"
				}
				fmt.Fprintf(stdout, "  - [%s] %s (%s) - Lead time: %s\n", status, d.DeliveryID, d.TaskCode, d.LeadTime)
			}
		}

		fmt.Fprintln(stdout, "\nEventos recentes:")
		if len(data.Events) == 0 {
			fmt.Fprintln(stdout, "  (nenhum evento registrado)")
		} else {
			for _, e := range data.Events {
				status := "SUCESSO"
				if !e.Success {
					status = "FALHA"
				}
				fmt.Fprintf(stdout, "  - [%s] %s %s (%s)\n", status, e.Type, e.DeliveryID, e.Timestamp.Format(time.RFC3339))
			}
		}
		return 0

	default:
		fmt.Fprintf(stderr, "metrics: subcomando desconhecido: %q (use 'summary' ou 'list')\n", subcmd)
		return 1
	}
}

func runDashboard(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dir := fs.String("dir", ".", "diretório raiz do projeto")
	output := fs.String("output", "", "caminho para gravar o arquivo HTML")
	asJSON := fs.Bool("json", false, "emite os dados do dashboard em JSON")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "dashboard: diretório inválido: %v\n", err)
		return 1
	}

	data, err := dashboard.CollectDashboardData(absDir)
	if err != nil {
		fmt.Fprintf(stderr, "dashboard: erro ao coletar dados: %v\n", err)
		return 1
	}

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(data); err != nil {
			fmt.Fprintf(stderr, "dashboard: erro ao serializar JSON: %v\n", err)
			return 1
		}
		return 0
	}

	html, err := dashboard.RenderHTML(data)
	if err != nil {
		fmt.Fprintf(stderr, "dashboard: erro ao renderizar HTML: %v\n", err)
		return 1
	}

	if *output != "" {
		if err := os.WriteFile(*output, []byte(html), 0644); err != nil {
			fmt.Fprintf(stderr, "dashboard: erro ao gravar arquivo %s: %v\n", *output, err)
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
		fmt.Fprintf(stderr, "pipeline-ai plugin: subcomando desconhecido %q (use verify ou install)\n", sub)
		return 1
	}
}

func printPluginUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso: pipeline-ai plugin <verify|install> [opções]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcomandos:")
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

	dir := fs.String("dir", "plugin", "diretório do bundle do plugin a verificar")
	asJSON := fs.Bool("json", false, "Exibe o resultado em formato JSON")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	targetDir := resolvePluginDir(*dir)
	if err := plugin.VerifyBundle(targetDir); err != nil {
		fmt.Fprintf(stderr, "plugin verify: falha na verificação: %v\n", err)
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
			"message": fmt.Sprintf("Bundle do plugin em %q é válido [OK].", *dir),
		})
		return 0
	}

	fmt.Fprintf(stdout, "Bundle do plugin em %q é válido [OK].\n", *dir)
	return 0
}

func runPluginInstall(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plugin install", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var src string
	fs.StringVar(&src, "dir", "plugin", "diretório de origem do bundle do plugin")
	fs.StringVar(&src, "src", "plugin", "diretório de origem do bundle do plugin")
	target := fs.String("target", "", "diretório de destino da instalação")
	dryRunFlag := fs.Bool("dry-run", false, "Simula a operação e lista os arquivos afetados sem escrever no disco")
	asJSON := fs.Bool("json", false, "Exibe o resultado em formato JSON")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *asJSON || agentMode
	targetDir := strings.TrimSpace(*target)
	if targetDir == "" {
		fmt.Fprintln(stderr, "plugin install: a flag -target é obrigatória")
		if isJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"dir":   "",
				"error": "a flag -target é obrigatória",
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
			fmt.Fprintf(stderr, "plugin install: erro ao simular instalação: %v\n", err)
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
		fmt.Fprintf(stdout, "Dry-run plugin install em %q (%d arquivos):\n", targetDir, plan.Total)
		for _, e := range plan.Entries {
			fmt.Fprintf(stdout, "  [%s] %s\n", e.Action, e.Path)
		}
		return 0
	}

	if err := plugin.InstallToDir(sourceDir, targetDir); err != nil {
		fmt.Fprintf(stderr, "plugin install: erro ao instalar plugin: %v\n", err)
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
			"message": fmt.Sprintf("Plugin instalado com sucesso em %q [OK].", targetDir),
		})
		return 0
	}

	fmt.Fprintf(stdout, "Plugin instalado com sucesso em %q [OK].\n", targetDir)
	return 0
}

func runDebt(args []string, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("debt", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dirFlag := fs.String("dir", ".", "diretório raiz do projeto a ser analisado")
	jsonFlag := fs.Bool("json", false, "emite o inventário de atalhos em formato JSON")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	isJSON := *jsonFlag || agentMode
	summary, err := debt.ScanDir(*dirFlag)
	if err != nil {
		fmt.Fprintf(stderr, "debt: erro ao escanear diretório %q: %v\n", *dirFlag, err)
		return 1
	}

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(summary); err != nil {
			fmt.Fprintf(stderr, "debt: erro ao serializar JSON: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(stdout, "Atalhos deliberados rastreados (total: %d):\n", summary.Total)
	if summary.Total == 0 {
		fmt.Fprintln(stdout, "  (nenhum atalho registrado)")
		return 0
	}

	for _, item := range summary.Items {
		fmt.Fprintf(stdout, "  - %s:%d | Limite: %s | Upgrade: %s\n", item.File, item.Line, item.Limit, item.UpgradeTrigger)
	}
	return 0
}

func runEval(args []string, stdin io.Reader, agentMode bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)

	stateFlag := fs.String("state", "", "caminho de arquivo ou string de estado para avaliação")
	questionFlag := fs.String("question", "", "pergunta ou critério semântico a ser avaliado")
	presetFlag := fs.String("preset", "", "preset semântico calibrado (ex: yagni, minimalism, ponytail)")
	presetsFlag := fs.String("presets", "", "lista de presets semânticos separados por vírgula para avaliação em lote (ex: yagni,minimalism)")
	thresholdFlag := fs.Float64("threshold", 0.8, "score mínimo de confiança requerido (0.0 a 1.0)")
	modeFlag := fs.String("mode", "noul", "modo de avaliação: noul, choice ou score")
	choicesFlag := fs.String("choices", "", "opções separadas por vírgula para -mode choice")
	maxScoreFlag := fs.Float64("max-score", 10.0, "pontuação máxima para -mode score")
	dirFlag := fs.String("dir", ".", "diretório raiz para registro de telemetria")
	jsonFlag := fs.Bool("json", false, "saída em formato JSON estruturado")
	endpointFlag := fs.String("endpoint", "", "endpoint HTTP do sensor semântico (Jev)")
	apiKeyFlag := fs.String("api-key", "", "chave de API do sensor semântico")
	timeoutFlag := fs.Duration("timeout", 10*time.Second, "tempo limite para a requisição de avaliação")
	providerFlag := fs.String("provider", "", "provider semântico: 'jev' ou 'gemini'")
	modelFlag := fs.String("model", "", "modelo para avaliação semântica (default gemini-4-hydrogen-low quando gemini)")
	thinkingLevelFlag := fs.String("thinking-level", "", "nível de thinking para gemini: low, medium, high (default low)")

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
				fmt.Fprintf(stderr, "eval: preset inválido %q: %v\n", *presetFlag, err)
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
					res := map[string]any{"error": fmt.Sprintf("preset inválido %q: %v", name, err)}
					data, _ := json.MarshalIndent(res, "", "  ")
					fmt.Fprintln(stdout, string(data))
				} else {
					fmt.Fprintf(stderr, "eval: preset inválido %q: %v\n", name, err)
				}
				return 1
			}
			batchQuestions[name] = q
		}
		if len(batchQuestions) == 0 {
			fmt.Fprintln(stderr, "eval: -presets deve conter ao menos um preset válido")
			return 1
		}
	}

	const maxStateBytes = 512 * 1024

	var stateContent string
	rawState := *stateFlag

	if rawState != "" {
		if fi, err := os.Stat(rawState); err == nil && !fi.IsDir() {
			if fi.Size() > maxStateBytes {
				fmt.Fprintf(stderr, "eval: tamanho do state excede o limite máximo permitido (512KB)\n")
				return 1
			}
			data, err := os.ReadFile(rawState)
			if err != nil {
				fmt.Fprintf(stderr, "eval: erro ao ler arquivo de state: %v\n", err)
				return 1
			}
			stateContent = string(data)
		} else {
			if len(rawState) > maxStateBytes {
				fmt.Fprintf(stderr, "eval: tamanho do state excede o limite máximo permitido (512KB)\n")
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
						fmt.Fprintf(stderr, "eval: tamanho do state lido do stdin excede o limite máximo permitido (512KB)\n")
						return 1
					}
					stateContent = string(data)
				}
			}
		} else {
			data, err := io.ReadAll(io.LimitReader(stdin, maxStateBytes+1))
			if err == nil && len(data) > 0 {
				if len(data) > maxStateBytes {
					fmt.Fprintf(stderr, "eval: tamanho do state excede o limite máximo permitido (512KB)\n")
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
		fmt.Fprintln(stderr, "eval: os parâmetros -state e -question (ou -preset/-presets) são obrigatórios. Uso: pipeline-ai eval -state <string|arquivo> -question <pergunta> [opções]")
		return 1
	}

	if *thresholdFlag < 0.0 || *thresholdFlag > 1.0 {
		fmt.Fprintf(stderr, "eval: threshold inválido (deve estar entre 0.0 e 1.0): %f\n", *thresholdFlag)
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
		fmt.Fprintf(stderr, "eval: modo inválido %q (use noul, choice ou score)\n", mode)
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
			fmt.Fprintln(stderr, "eval: o modo 'choice' exige pelo menos 2 opções via -choices (ex: -choices a,b)")
			return 1
		}
	}

	if mode == "score" && *maxScoreFlag <= 0 {
		fmt.Fprintln(stderr, "eval: -max-score deve ser maior que zero")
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
		errMsg := "sensor semântico não configurado (GEMINI_API_KEY ou JEV_ENDPOINT/JEV_API_KEY ausentes)"
		cause := "Nenhuma credencial ou endpoint de provedor semântico foi encontrado nas flags ou variáveis de ambiente."
		hint := "Configure GEMINI_API_KEY (para Gemini) ou JEV_ENDPOINT e JEV_API_KEY (para Jev)."
		fixCmd := "export GEMINI_API_KEY=seu-token  # ou: export JEV_ENDPOINT=https://... JEV_API_KEY=seu-token"
		if provider == semantic.ProviderGemini {
			errMsg = "sensor semântico não configurado (GEMINI_API_KEY ausente)"
			cause = "O provedor Gemini foi selecionado, mas GEMINI_API_KEY não está definida."
			hint = "Defina a variável de ambiente GEMINI_API_KEY ou passe -api-key."
			fixCmd = "export GEMINI_API_KEY=seu-token"
		}
		fmt.Fprintln(stderr, errMsg)
		fmt.Fprintf(stderr, "Causa: %s\n", cause)
		fmt.Fprintf(stderr, "Dica: %s\n", hint)
		fmt.Fprintf(stderr, "Comando sugerido: %s\n", fixCmd)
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
				fmt.Fprintf(stderr, "eval: erro na avaliação semântica em lote: %s\n", sanitizedMsg)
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
				fmt.Fprintf(stderr, "eval: erro ao serializar saída JSON: %v\n", err)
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
			status := "REPROVADO"
			conf := 0.0
			if dec != nil {
				if dec.Decision {
					status = "APROVADO"
				}
				conf = dec.Confidence
			}
			fmt.Fprintf(stdout, "- %s: %s (confiança: %.2f)\n", k, status, conf)
		}
		verdict := "APROVADO"
		if !approved {
			verdict = "REPROVADO"
		}
		fmt.Fprintf(stdout, "Veredito: %s\n", verdict)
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
			fmt.Fprintf(stderr, "eval: erro na avaliação semântica: %s\n", sanitizedMsg)
		}
		return 1
	}

	if isJSON {
		data, err := json.MarshalIndent(resultObj, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "eval: erro ao serializar saída JSON: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
		return 0
	}

	switch mode {
	case "choice":
		fmt.Fprintf(stdout, "Escolha: %s\nConfiança: %.2f\nRazão: %s\nLatência: %dms\n",
			choiceDec.Selected, choiceDec.Confidence, choiceDec.Reason, choiceDec.LatencyMs)
	case "score":
		fmt.Fprintf(stdout, "Pontuação: %.2f / %.2f\nRazão: %s\nLatência: %dms\n",
			scoreDec.Score, scoreDec.MaxScore, scoreDec.Reason, scoreDec.LatencyMs)
	default:
		fmt.Fprintf(stdout, "Decisão: %v\nConfiança: %.2f\nRazão: %s\nLatência: %dms\n",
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
			"triage: subcomando obrigatório ausente",
			"O comando 'triage' requer um subcomando (ex: classify).",
			"Use 'pipeline-ai triage classify -text \"...\"' para classificar uma demanda.",
			"pipeline-ai triage classify -text \"adicionar endpoint de saúde\" -json",
		)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub != "classify" {
		return writeCLIError(
			stdout, stderr, agentMode,
			fmt.Sprintf("triage: subcomando desconhecido: %q", sub),
			"Apenas o subcomando 'classify' é suportado atualmente.",
			"Use 'pipeline-ai triage classify' para classificar uma demanda.",
			"pipeline-ai triage classify -text \"...\" -json",
		)
	}

	fs := flag.NewFlagSet("triage classify", flag.ContinueOnError)
	fs.SetOutput(stderr)

	textFlag := fs.String("text", "", "descrição textual da demanda")
	pathsFlag := fs.String("paths", "", "lista de caminhos afetados separados por vírgula")
	labelsFlag := fs.String("labels", "", "lista de labels separados por vírgula")
	dirFlag := fs.String("dir", ".", "diretório raiz do projeto")
	asJSON := fs.Bool("json", false, "emite o resultado estruturado em JSON")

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
			"triage classify: informe ao menos -text, -paths ou -labels",
			"Nenhum dado de entrada foi fornecido para classificação determinística.",
			"Passe a descrição da demanda em -text, arquivos em -paths ou etiquetas em -labels.",
			"pipeline-ai triage classify -text \"corrigir bug no parser\" -paths \"internal/parser/parser.go\" -json",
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
			fmt.Fprintf(stderr, "triage classify: erro ao serializar JSON: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(stdout, "Tipo: %s\n", res.Type)
	fmt.Fprintf(stdout, "Segurança requerida: %v\n", res.RequireSecurity)
	if len(res.SecurityReasons) > 0 {
		fmt.Fprintf(stdout, "Motivos de segurança: %s\n", strings.Join(res.SecurityReasons, "; "))
	}
	if len(res.SuggestedModules) > 0 {
		fmt.Fprintf(stdout, "Módulos sugeridos: %s\n", strings.Join(res.SuggestedModules, ", "))
	}
	fmt.Fprintf(stdout, "Skills sugeridas: %s\n", strings.Join(res.SuggestedSkills, " -> "))
	fmt.Fprintf(stdout, "Clareza OK: %v\n", res.ClarityGate.Clear)
	if len(res.ClarityGate.Warnings) > 0 {
		fmt.Fprintf(stdout, "Avisos de clareza: %s\n", strings.Join(res.ClarityGate.Warnings, "; "))
	}
	fmt.Fprintf(stdout, "Necessita LLM: %v\n", res.NeedsLLM)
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
			"pr: subcomando obrigatório ausente",
			"O comando 'pr' requer um subcomando (ex: comments).",
			"Use 'pipeline-ai pr comments [-pr <num>] [-dir .] [-json]' para coletar comentários e checks do PR.",
			"pipeline-ai pr comments -json",
		)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub != "comments" {
		return writeCLIError(
			stdout, stderr, agentMode,
			fmt.Sprintf("pr: subcomando desconhecido: %q", sub),
			"Apenas o subcomando 'comments' é suportado atualmente.",
			"Use 'pipeline-ai pr comments' para coletar e classificar comentários do Pull Request.",
			"pipeline-ai pr comments -json",
		)
	}

	fs := flag.NewFlagSet("pr comments", flag.ContinueOnError)
	fs.SetOutput(stderr)

	prNumber := fs.Int("pr", 0, "número do Pull Request (opcional; padrão: PR da branch atual)")
	dirFlag := fs.String("dir", ".", "diretório raiz do repositório")
	maxBodyChars := fs.Int("max-body-chars", pr.DefaultMaxBodyChars, "limite máximo de caracteres por comentário")
	asJSON := fs.Bool("json", false, "emite o relatório estruturado em JSON")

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
			"Não foi possível coletar os dados do Pull Request via gh CLI.",
			"Verifique se o 'gh' está autenticado (gh auth status) e se há um PR aberto para a branch ou número informado.",
			"gh auth status",
		)
	}

	if isJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "pr comments: erro ao serializar JSON: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(stdout, "PR #%d: %s\n", report.PRNumber, report.Title)
	if report.URL != "" {
		fmt.Fprintf(stdout, "URL: %s\n", report.URL)
	}
	fmt.Fprintf(stdout, "Comentários: %d (blockers=%d, suggestions=%d, questions=%d, nitpicks=%d)\n",
		report.TotalComments, report.Blockers, report.Suggestions, report.Questions, report.Nitpicks)
	fmt.Fprintf(stdout, "Checks falhando: %d\n", report.FailingChecks)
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
			"queue: subcomando obrigatório ausente",
			"O comando 'queue' requer um subcomando: add, next, done, fail ou list.",
			"Use 'pipeline-ai queue list [-dir .] [-json]' para inspecionar a fila.",
			"pipeline-ai queue list -json",
		)
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	subArgs := args[1:]

	switch sub {
	case "add":
		fs := flag.NewFlagSet("queue add", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "diretório raiz do projeto")
		idFlag := fs.String("id", "", "identificador único da tarefa (obrigatório)")
		titleFlag := fs.String("title", "", "título da tarefa (obrigatório)")
		kindFlag := fs.String("kind", queue.KindImplement, "tipo da tarefa: resolve_pr, finalize ou implement")
		maxAttemptsFlag := fs.Int("max-attempts", queue.DefaultMaxAttempts, "limite de tentativas antes do circuit breaker")
		asJSON := fs.Bool("json", false, "emite o resultado estruturado em JSON")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.Add(*dirFlag, *idFlag, *titleFlag, *kindFlag, *maxAttemptsFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Não foi possível adicionar a tarefa à fila.",
				"Informe -id, -title e um -kind válido (resolve_pr, finalize, implement).",
				"pipeline-ai queue add -id TASK-1 -title \"Implementar feature\" -kind implement -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue add: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Tarefa adicionada: %s (%s) [%s] - %s\n", task.ID, task.Kind, task.Status, task.Title)
		return 0

	case "next":
		fs := flag.NewFlagSet("queue next", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "diretório raiz do projeto")
		claimFlag := fs.Bool("claim", false, "marca a próxima tarefa selecionada como in_progress")
		asJSON := fs.Bool("json", false, "emite o resultado estruturado em JSON")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.Next(*dirFlag, *claimFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Não foi possível consultar a próxima tarefa da fila.",
				"Verifique a integridade de .pipeline-state/queue.json.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue next: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		if task == nil {
			fmt.Fprintln(stdout, "Nenhuma tarefa pendente na fila.")
			return 0
		}

		fmt.Fprintf(stdout, "Próxima tarefa: %s (%s) [%s] - %s\n", task.ID, task.Kind, task.Status, task.Title)
		return 0

	case "done":
		fs := flag.NewFlagSet("queue done", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "diretório raiz do projeto")
		idFlag := fs.String("id", "", "identificador da tarefa concluída (obrigatório)")
		asJSON := fs.Bool("json", false, "emite o resultado estruturado em JSON")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.MarkDone(*dirFlag, *idFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Não foi possível marcar a tarefa como concluída.",
				"Informe um -id existente na fila.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue done: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Tarefa concluída: %s [%s]\n", task.ID, task.Status)
		return 0

	case "fail":
		fs := flag.NewFlagSet("queue fail", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "diretório raiz do projeto")
		idFlag := fs.String("id", "", "identificador da tarefa que falhou (obrigatório)")
		reasonFlag := fs.String("reason", "", "motivo da falha")
		asJSON := fs.Bool("json", false, "emite o resultado estruturado em JSON")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		task, err := queue.MarkFailed(*dirFlag, *idFlag, *reasonFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Não foi possível registrar a falha da tarefa.",
				"Informe um -id existente na fila.",
				"pipeline-ai queue list -json",
			)
		}

		if isJSON {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(task); err != nil {
				fmt.Fprintf(stderr, "queue fail: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Falha registrada: %s [%s] (tentativas %d/%d)\n", task.ID, task.Status, task.Attempts, task.MaxAttempts)
		return 0

	case "list":
		fs := flag.NewFlagSet("queue list", flag.ContinueOnError)
		fs.SetOutput(stderr)

		dirFlag := fs.String("dir", ".", "diretório raiz do projeto")
		asJSON := fs.Bool("json", false, "emite a lista e estatísticas em JSON")

		if err := fs.Parse(subArgs); err != nil {
			return 1
		}
		isJSON := *asJSON || agentMode

		tasks, stats, err := queue.List(*dirFlag)
		if err != nil {
			return writeCLIError(
				stdout, stderr, isJSON,
				err.Error(),
				"Não foi possível listar a fila de tarefas.",
				"Verifique a integridade de .pipeline-state/queue.json.",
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
				fmt.Fprintf(stderr, "queue list: erro ao serializar JSON: %v\n", err)
				return 1
			}
			return 0
		}

		fmt.Fprintf(stdout, "Fila: total=%d (pending=%d, in_progress=%d, done=%d, blocked=%d)\n",
			stats.Total, stats.Pending, stats.InProgress, stats.Done, stats.Blocked)
		for _, t := range tasks {
			fmt.Fprintf(stdout, "- %s (%s) [%s] tentativas=%d/%d: %s\n", t.ID, t.Kind, t.Status, t.Attempts, t.MaxAttempts, t.Title)
		}
		return 0

	default:
		return writeCLIError(
			stdout, stderr, agentMode,
			fmt.Sprintf("queue: subcomando desconhecido: %q", sub),
			"Subcomandos suportados: add, next, done, fail, list.",
			"Use 'pipeline-ai queue list -json' para consultar a fila.",
			"pipeline-ai queue list -json",
		)
	}
}
