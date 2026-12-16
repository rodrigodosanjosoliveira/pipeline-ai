package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// workflowSpec representa a estrutura relevante de um workflow GitHub Actions
// para validação determinística de segurança e contrato de release sem dependências externas.
type workflowSpec struct {
	HasName         bool
	HasOn           bool
	Triggers        map[string]bool
	PushTags        []string
	PushBranches    []string
	HasRootPerms    bool
	RootPermsScalar string
	RootPerms       map[string]string
	HasConcurrency  bool
	ConcurrencyGrp  string
	CancelInProg    string
	RootEnv         map[string]string
	Jobs            map[string]*workflowJob
	JobOrder        []string
}

type workflowJob struct {
	Name           string
	Needs          []string
	HasTimeout     bool
	TimeoutMinutes string
	HasPerms       bool
	PermsScalar    string
	Perms          map[string]string
	Env            map[string]string
	Steps          []*workflowStep
}

type workflowStep struct {
	Name     string
	Uses     string
	With     map[string]string
	Env      map[string]string
	RunRaw   string
	runLines []string
}

var (
	reUnsafeRunExpr        = regexp.MustCompile(`\$\{\{\s*(github\.event\.|github\.head_ref\b|github\.base_ref\b|github\.actor\b|inputs\.)`)
	reSecretExpr           = regexp.MustCompile(`\$\{\{\s*secrets\.([A-Za-z0-9_]+)\s*\}\}`)
	reSecretsGitHubToken   = regexp.MustCompile(`^\$\{\{\s*secrets\.GITHUB_TOKEN\s*\}\}$`)
	reHardcodedGitHubToken = regexp.MustCompile(`\b(ghp_[A-Za-z0-9]{10,}|gho_[A-Za-z0-9]{10,}|ghu_[A-Za-z0-9]{10,}|ghs_[A-Za-z0-9]{10,}|ghr_[A-Za-z0-9]{10,}|github_pat_[A-Za-z0-9_]{10,})\b`)
	reGo124Version         = regexp.MustCompile(`^1\.24(\.\d+)?$`)
	reGateGofmt            = regexp.MustCompile(`\bgofmt\b[^\n]*-l\b`)
	reGateGoModVerify      = regexp.MustCompile(`\bgo\s+mod\s+verify\b`)
	reGateGoVet            = regexp.MustCompile(`\bgo\s+vet\b[^\n]*\./\.\.\.`)
	reGateGoTestRace       = regexp.MustCompile(`\bgo\s+test\b[^\n]*-race\b[^\n]*\./\.\.\.`)
)

const expectedSemVerTagPattern = "v[0-9]+.[0-9]+.[0-9]+"

var allowedReleaseActions = map[string]bool{
	"actions/checkout@v7":             true,
	"actions/setup-go@v7":             true,
	"goreleaser/goreleaser-action@v7": true,
}

func parseReleaseWorkflow(content string) *workflowSpec {
	wf := &workflowSpec{
		Triggers:  make(map[string]bool),
		RootPerms: make(map[string]string),
		RootEnv:   make(map[string]string),
		Jobs:      make(map[string]*workflowJob),
	}

	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	topSection := ""
	onTrigger := ""
	onTriggerIndent := -1
	onSubList := ""
	onSubIndent := -1

	jobIndent := -1
	var curJob *workflowJob
	jobPropIndent := -1
	jobSub := ""
	jobSubIndent := -1

	stepDashIndent := -1
	var curStep *workflowStep
	stepSub := ""
	stepSubIndent := -1

	inRunBlock := false
	runBlockKeyIndent := -1

	for i := 0; i < len(lines); i++ {
		rawLine := lines[i]
		indent := countLeadingSpaces(rawLine)
		trimmedRaw := strings.TrimSpace(rawLine)

		// Coleta de bloco literal/dobrado em run: (preservando comentários shell para auditoria de injeção).
		if inRunBlock {
			if trimmedRaw == "" {
				if curStep != nil {
					curStep.runLines = append(curStep.runLines, "")
				}
				continue
			}
			if indent > runBlockKeyIndent {
				if curStep != nil {
					curStep.runLines = append(curStep.runLines, rawLine)
				}
				continue
			}
			inRunBlock = false
			runBlockKeyIndent = -1
		}

		cleaned := stripYAMLComment(rawLine)
		trimmed := strings.TrimSpace(cleaned)
		if trimmed == "" || trimmed == "---" || trimmed == "..." {
			continue
		}

		// Nível raiz (indent == 0)
		if indent == 0 {
			topSection = ""
			onTrigger = ""
			onTriggerIndent = -1
			onSubList = ""
			onSubIndent = -1
			curJob = nil
			jobSub = ""
			curStep = nil
			stepDashIndent = -1
			stepSub = ""

			key, val, ok := splitYAMLKeyValue(trimmed)
			if !ok {
				continue
			}
			switch key {
			case "name":
				if unquoteYAML(val) != "" {
					wf.HasName = true
				}
			case "on":
				wf.HasOn = true
				topSection = "on"
				if val != "" {
					for _, trig := range parseYAMLInlineList(val) {
						wf.Triggers[trig] = true
					}
				}
			case "permissions":
				wf.HasRootPerms = true
				topSection = "permissions"
				if val != "" {
					wf.RootPermsScalar = unquoteYAML(val)
				}
			case "concurrency":
				wf.HasConcurrency = true
				topSection = "concurrency"
			case "env":
				topSection = "env"
			case "jobs":
				topSection = "jobs"
				jobIndent = -1
			}
			continue
		}

		switch topSection {
		case "on":
			if onTriggerIndent == -1 || indent <= onTriggerIndent {
				onSubList = ""
				onSubIndent = -1
				if strings.HasPrefix(trimmed, "- ") {
					trig := unquoteYAML(strings.TrimPrefix(trimmed, "- "))
					if trig != "" {
						wf.Triggers[trig] = true
					}
					continue
				}
				key, val, ok := splitYAMLKeyValue(trimmed)
				if !ok {
					continue
				}
				onTrigger = key
				onTriggerIndent = indent
				wf.Triggers[key] = true
				if key == "push" && val != "" {
					// push inline não esperado; mantido para diagnóstico.
					continue
				}
				continue
			}

			if onTrigger == "push" {
				if onSubList != "" && indent >= onSubIndent && strings.HasPrefix(trimmed, "- ") {
					item := unquoteYAML(strings.TrimPrefix(trimmed, "- "))
					if item != "" {
						switch onSubList {
						case "tags":
							wf.PushTags = append(wf.PushTags, item)
						case "branches":
							wf.PushBranches = append(wf.PushBranches, item)
						}
					}
					continue
				}
				key, val, ok := splitYAMLKeyValue(trimmed)
				if !ok {
					continue
				}
				onSubList = ""
				onSubIndent = -1
				switch key {
				case "tags":
					onSubList = "tags"
					onSubIndent = indent
					if val != "" {
						wf.PushTags = append(wf.PushTags, parseYAMLInlineList(val)...)
					}
				case "branches":
					onSubList = "branches"
					onSubIndent = indent
					if val != "" {
						wf.PushBranches = append(wf.PushBranches, parseYAMLInlineList(val)...)
					}
				}
			}

		case "permissions":
			if key, val, ok := splitYAMLKeyValue(trimmed); ok {
				wf.RootPerms[key] = unquoteYAML(val)
			}

		case "concurrency":
			if key, val, ok := splitYAMLKeyValue(trimmed); ok {
				switch key {
				case "group":
					wf.ConcurrencyGrp = unquoteYAML(val)
				case "cancel-in-progress":
					wf.CancelInProg = unquoteYAML(val)
				}
			}

		case "env":
			if key, val, ok := splitYAMLKeyValue(trimmed); ok {
				wf.RootEnv[key] = unquoteYAML(val)
			}

		case "jobs":
			if jobIndent == -1 {
				jobIndent = indent
			}

			// Novo job
			if indent == jobIndent {
				key, _, ok := splitYAMLKeyValue(trimmed)
				if !ok {
					continue
				}
				job := &workflowJob{
					Name:  key,
					Perms: make(map[string]string),
					Env:   make(map[string]string),
				}
				if _, exists := wf.Jobs[key]; !exists {
					wf.JobOrder = append(wf.JobOrder, key)
				}
				wf.Jobs[key] = job
				curJob = job
				jobPropIndent = -1
				jobSub = ""
				jobSubIndent = -1
				curStep = nil
				stepDashIndent = -1
				stepSub = ""
				stepSubIndent = -1
				continue
			}

			if curJob == nil {
				continue
			}

			if jobPropIndent == -1 {
				jobPropIndent = indent
			}

			// Propriedade direta do job (fora de lista de steps ou fechando subseção)
			if indent == jobPropIndent && !(jobSub == "steps" && (trimmed == "-" || strings.HasPrefix(trimmed, "- "))) {
				jobSub = ""
				jobSubIndent = -1
				curStep = nil
				stepDashIndent = -1
				stepSub = ""
				stepSubIndent = -1

				key, val, ok := splitYAMLKeyValue(trimmed)
				if !ok {
					continue
				}
				switch key {
				case "needs":
					jobSub = "needs"
					jobSubIndent = indent
					if val != "" {
						curJob.Needs = append(curJob.Needs, parseYAMLInlineList(val)...)
					}
				case "timeout-minutes":
					curJob.HasTimeout = true
					curJob.TimeoutMinutes = unquoteYAML(val)
				case "permissions":
					curJob.HasPerms = true
					jobSub = "permissions"
					jobSubIndent = indent
					if val != "" {
						curJob.PermsScalar = unquoteYAML(val)
					}
				case "env":
					jobSub = "env"
					jobSubIndent = indent
				case "steps":
					jobSub = "steps"
					jobSubIndent = indent
				}
				continue
			}

			switch jobSub {
			case "needs":
				if indent >= jobSubIndent && strings.HasPrefix(trimmed, "- ") {
					item := unquoteYAML(strings.TrimPrefix(trimmed, "- "))
					if item != "" {
						curJob.Needs = append(curJob.Needs, item)
					}
				}

			case "permissions":
				if indent > jobSubIndent {
					if key, val, ok := splitYAMLKeyValue(trimmed); ok {
						curJob.Perms[key] = unquoteYAML(val)
					}
				}

			case "env":
				if indent > jobSubIndent {
					if key, val, ok := splitYAMLKeyValue(trimmed); ok {
						curJob.Env[key] = unquoteYAML(val)
					}
				}

			case "steps":
				isDash := trimmed == "-" || strings.HasPrefix(trimmed, "- ")
				if isDash && (stepDashIndent == -1 || indent == stepDashIndent) {
					stepDashIndent = indent
					step := &workflowStep{
						With: make(map[string]string),
						Env:  make(map[string]string),
					}
					curJob.Steps = append(curJob.Steps, step)
					curStep = step
					stepSub = ""
					stepSubIndent = -1

					afterDash := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
					if afterDash != "" {
						rawAfterDash := strings.TrimSpace(strings.TrimPrefix(trimmedRaw, "-"))
						stepKeyIndent := indent + 2
						applyStepKeyValue(curStep, afterDash, rawAfterDash, stepKeyIndent, &stepSub, &stepSubIndent, &inRunBlock, &runBlockKeyIndent)
					}
					continue
				}

				if curStep == nil {
					continue
				}

				if stepSub != "" && indent > stepSubIndent {
					if key, val, ok := splitYAMLKeyValue(trimmed); ok {
						switch stepSub {
						case "with":
							curStep.With[key] = unquoteYAML(val)
						case "env":
							curStep.Env[key] = unquoteYAML(val)
						}
					}
					continue
				}

				stepSub = ""
				stepSubIndent = -1
				applyStepKeyValue(curStep, trimmed, trimmedRaw, indent, &stepSub, &stepSubIndent, &inRunBlock, &runBlockKeyIndent)
			}
		}
	}

	for _, jobName := range wf.JobOrder {
		job := wf.Jobs[jobName]
		for _, step := range job.Steps {
			if len(step.runLines) > 0 {
				step.RunRaw = strings.Join(step.runLines, "\n")
			}
		}
	}

	return wf
}

func applyStepKeyValue(
	step *workflowStep,
	trimmed string,
	trimmedRaw string,
	keyIndent int,
	stepSub *string,
	stepSubIndent *int,
	inRunBlock *bool,
	runBlockKeyIndent *int,
) {
	key, val, ok := splitYAMLKeyValue(trimmed)
	if !ok {
		return
	}
	switch key {
	case "name":
		step.Name = unquoteYAML(val)
	case "uses":
		step.Uses = unquoteYAML(val)
	case "with":
		*stepSub = "with"
		*stepSubIndent = keyIndent
	case "env":
		*stepSub = "env"
		*stepSubIndent = keyIndent
	case "run":
		if isYAMLBlockScalar(val) {
			*inRunBlock = true
			*runBlockKeyIndent = keyIndent
			return
		}
		// Preserva valor bruto (após "run:") para não mascarar injeção em comentários inline.
		_, rawVal, _ := splitYAMLKeyValue(trimmedRaw)
		step.runLines = append(step.runLines, unquoteYAML(rawVal))
	}
}

func isYAMLBlockScalar(val string) bool {
	v := strings.TrimSpace(val)
	if v == "" {
		return false
	}
	if v[0] != '|' && v[0] != '>' {
		return false
	}
	rest := v[1:]
	for _, r := range rest {
		if r != '-' && r != '+' && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func countLeadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 2
		} else {
			break
		}
	}
	return n
}

func stripYAMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '"' && !inSingle {
			if i == 0 || line[i-1] != '\\' {
				inDouble = !inDouble
			}
		} else if c == '#' && !inSingle && !inDouble {
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return line[:i]
			}
		}
	}
	return line
}

func splitYAMLKeyValue(line string) (string, string, bool) {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '"' && !inSingle {
			if i == 0 || line[i-1] != '\\' {
				inDouble = !inDouble
			}
		} else if c == ':' && !inSingle && !inDouble {
			if i == len(line)-1 || line[i+1] == ' ' || line[i+1] == '\t' {
				key := strings.TrimSpace(line[:i])
				val := strings.TrimSpace(line[i+1:])
				return unquoteYAML(key), val, key != ""
			}
		}
	}
	return "", "", false
}

func unquoteYAML(s string) string {
	v := strings.TrimSpace(s)
	if len(v) >= 2 {
		if v[0] == '\'' && v[len(v)-1] == '\'' {
			return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		}
		if v[0] == '"' && v[len(v)-1] == '"' {
			return v[1 : len(v)-1]
		}
	}
	return v
}

func parseYAMLInlineList(val string) []string {
	v := strings.TrimSpace(val)
	if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		inner := strings.TrimSpace(v[1 : len(v)-1])
		if inner == "" {
			return nil
		}
		parts := strings.Split(inner, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			item := unquoteYAML(p)
			if item != "" {
				out = append(out, item)
			}
		}
		return out
	}
	item := unquoteYAML(v)
	if item == "" {
		return nil
	}
	return []string{item}
}

func nonCommentShellLines(script string) string {
	lines := strings.Split(script, "\n")
	var kept []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func isSensitiveEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	for _, marker := range []string{"TOKEN", "SECRET", "PASSWORD", "API_KEY", "PRIVATE_KEY"} {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

// validateReleaseWorkflow valida de forma determinística todos os requisitos de segurança
// (SEC-CI-01 a SEC-CI-04) e o contrato operacional do workflow .github/workflows/release.yml.
func validateReleaseWorkflow(content string) []string {
	return validateReleaseWorkflowWithOptions(content, false)
}

func validateReleaseWorkflowWithOptions(content string, hasGoSum bool) []string {
	var errs []string
	addErr := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}

	if strings.TrimSpace(content) == "" {
		return []string{"workflow vazio"}
	}

	wf := parseReleaseWorkflow(content)

	// --- SEC-CI-03: Gatilhos seguros e prevenção de script injection ---
	if !wf.HasOn {
		addErr("SEC-CI-03: seção 'on:' ausente")
	}
	if wf.Triggers["pull_request_target"] {
		addErr("SEC-CI-03: gatilho inseguro 'pull_request_target' proibido")
	}
	if wf.Triggers["workflow_run"] {
		addErr("SEC-CI-03: gatilho inseguro 'workflow_run' proibido")
	}
	for _, trig := range slices.Sorted(maps.Keys(wf.Triggers)) {
		if trig != "push" && trig != "pull_request_target" && trig != "workflow_run" {
			addErr("SEC-CI-03: gatilho %q não permitido; workflow de release deve ser restrito a push.tags SemVer", trig)
		}
	}
	if !wf.Triggers["push"] {
		addErr("SEC-CI-03: gatilho 'on.push.tags' ausente")
	}
	if len(wf.PushBranches) > 0 {
		addErr("SEC-CI-03: 'on.push.branches' não permitido; gatilho deve ser restrito a tags SemVer")
	}
	if len(wf.PushTags) == 0 {
		addErr("SEC-CI-03: 'on.push.tags' deve definir o padrão SemVer %q", expectedSemVerTagPattern)
	} else {
		for _, tag := range wf.PushTags {
			if tag != expectedSemVerTagPattern {
				addErr("SEC-CI-03: padrão de tag %q inválido em 'on.push.tags'; esperado %q", tag, expectedSemVerTagPattern)
			}
		}
	}

	// --- SEC-CI-01: Menor Privilégio Fail-Closed ---
	if !wf.HasRootPerms {
		addErr("SEC-CI-01: seção raiz 'permissions:' obrigatória com 'contents: read'")
	} else {
		if wf.RootPermsScalar != "" {
			addErr("SEC-CI-01: 'permissions: %s' no nível raiz proibido; restrinja a 'contents: read'", wf.RootPermsScalar)
		}
		if wf.RootPerms["contents"] != "read" {
			addErr("SEC-CI-01: permissão raiz 'contents' deve ser 'read' (obtido %q)", wf.RootPerms["contents"])
		}
		for _, scope := range slices.Sorted(maps.Keys(wf.RootPerms)) {
			level := wf.RootPerms[scope]
			if scope != "contents" {
				addErr("SEC-CI-01: permissão raiz extra %q (%s) proibida; apenas 'contents: read' é permitido", scope, level)
			}
		}
	}

	// --- SEC-CI-04: Concurrency com cancel-in-progress: false ---
	if !wf.HasConcurrency {
		addErr("SEC-CI-04: seção 'concurrency:' obrigatória com 'cancel-in-progress: false'")
	} else {
		if strings.TrimSpace(wf.ConcurrencyGrp) == "" {
			addErr("SEC-CI-04: 'concurrency.group' deve ser não vazio")
		}
		if !strings.EqualFold(strings.TrimSpace(wf.CancelInProg), "false") {
			addErr("SEC-CI-04: 'concurrency.cancel-in-progress' deve ser 'false' (obtido %q)", wf.CancelInProg)
		}
	}

	// --- SEC-CI-02: Isolamento de credenciais e tokens (auditoria global) ---
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		cleaned := stripYAMLComment(line)
		if reHardcodedGitHubToken.MatchString(cleaned) {
			addErr("SEC-CI-02: possível token GitHub hardcoded detectado no workflow")
			break
		}
	}
	for _, m := range reSecretExpr.FindAllStringSubmatch(content, -1) {
		if len(m) > 1 && m[1] != "GITHUB_TOKEN" {
			addErr("SEC-CI-02: secret não autorizado 'secrets.%s'; apenas 'secrets.GITHUB_TOKEN' é permitido", m[1])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(wf.RootEnv)) {
		v := wf.RootEnv[k]
		if k == "GITHUB_TOKEN" || isSensitiveEnvKey(k) {
			addErr("SEC-CI-02: variável sensível %q (%q) proibida no 'env:' raiz", k, v)
		}
	}

	// --- Validação global de todos os jobs (SEC-CI-01, SEC-CI-02, SEC-CI-03, SEC-CI-04) ---
	forbiddenWriteScopes := map[string]bool{
		"packages": true,
		"actions":  true,
		"id-token": true,
	}

	for _, jobName := range wf.JobOrder {
		job := wf.Jobs[jobName]

		// SEC-CI-04: timeout-minutes explícito (> 0 e <= 60) obrigatório em cada job
		if !job.HasTimeout {
			addErr("SEC-CI-04: job %q deve definir 'timeout-minutes' explícito (1..60)", jobName)
		} else {
			mins, err := strconv.Atoi(strings.TrimSpace(job.TimeoutMinutes))
			if err != nil || mins <= 0 || mins > 60 {
				addErr("SEC-CI-04: job %q possui 'timeout-minutes' inválido (%q); esperado inteiro entre 1 e 60", jobName, job.TimeoutMinutes)
			}
		}

		// Permissões por job (SEC-CI-01)
		if job.PermsScalar != "" {
			addErr("SEC-CI-01: job %q usa 'permissions: %s' proibido", jobName, job.PermsScalar)
		}
		for _, scope := range slices.Sorted(maps.Keys(job.Perms)) {
			level := job.Perms[scope]
			if strings.EqualFold(level, "write") {
				if forbiddenWriteScopes[scope] {
					addErr("SEC-CI-01: permissão proibida '%s: write' no job %q", scope, jobName)
				} else if !(jobName == "release" && scope == "contents") {
					addErr("SEC-CI-01: apenas o job 'release' pode ter 'contents: write' (encontrado '%s: write' no job %q)", scope, jobName)
				}
			}
		}

		// Env no nível de job não pode expor GITHUB_TOKEN ou segredos (SEC-CI-02)
		for _, k := range slices.Sorted(maps.Keys(job.Env)) {
			v := job.Env[k]
			if k == "GITHUB_TOKEN" || isSensitiveEnvKey(k) {
				addErr("SEC-CI-02: variável sensível %q (%q) proibida no 'env:' do job %q; GITHUB_TOKEN deve ser injetado apenas no step goreleaser", k, v, jobName)
			}
		}

		for idx, step := range job.Steps {
			stepLabel := step.Name
			if stepLabel == "" {
				stepLabel = fmt.Sprintf("#%d", idx+1)
			}

			// SEC-CI-04: Allowlist estrita de actions oficiais Node 24
			if step.Uses != "" && !allowedReleaseActions[step.Uses] {
				addErr("SEC-CI-04: action não permitida %q no job %q (step %s)", step.Uses, jobName, stepLabel)
			}

			// SEC-CI-02: persist-credentials: false em todo actions/checkout
			if strings.HasPrefix(step.Uses, "actions/checkout@") {
				if !strings.EqualFold(strings.TrimSpace(step.With["persist-credentials"]), "false") {
					addErr("SEC-CI-02: step %s (%s) no job %q deve definir 'persist-credentials: false'", stepLabel, step.Uses, jobName)
				}
			}

			// SEC-CI-04: coerência de cache no setup-go quando go.sum não existe
			if !hasGoSum && strings.HasPrefix(step.Uses, "actions/setup-go@") {
				if strings.EqualFold(strings.TrimSpace(step.With["cache"]), "true") {
					addErr("SEC-CI-04: step %s (%s) no job %q define 'cache: true' sem go.sum no repositório; use 'cache: false'", stepLabel, step.Uses, jobName)
				}
			}

			// SEC-CI-02: Auditoria de env por step
			for _, k := range slices.Sorted(maps.Keys(step.Env)) {
				v := step.Env[k]
				if k == "GITHUB_TOKEN" {
					if !strings.HasPrefix(step.Uses, "goreleaser/goreleaser-action@") {
						addErr("SEC-CI-02: GITHUB_TOKEN injetado em step não autorizado %s do job %q", stepLabel, jobName)
					}
					if !reSecretsGitHubToken.MatchString(strings.TrimSpace(v)) {
						addErr("SEC-CI-02: GITHUB_TOKEN no job %q (step %s) deve usar exclusivamente '${{ secrets.GITHUB_TOKEN }}' (obtido %q)", jobName, stepLabel, v)
					}
				} else if isSensitiveEnvKey(k) {
					addErr("SEC-CI-02: variável sensível extra %q proibida no job %q (step %s)", k, jobName, stepLabel)
				}
			}

			// SEC-CI-03: Prevenção de script injection em blocos run:
			if step.RunRaw != "" && reUnsafeRunExpr.MatchString(step.RunRaw) {
				addErr("SEC-CI-03: interpolação insegura detectada em 'run:' no job %q (step %s)", jobName, stepLabel)
			}
			if step.RunRaw != "" && reHardcodedGitHubToken.MatchString(step.RunRaw) {
				addErr("SEC-CI-02: possível token GitHub hardcoded detectado em 'run:' no job %q (step %s)", jobName, stepLabel)
			}
		}
	}

	// --- SEC-CI-04: Validação do job verify ---
	verifyJob, hasVerify := wf.Jobs["verify"]
	if !hasVerify {
		addErr("SEC-CI-04: job 'verify' obrigatório ausente")
	} else {
		hasCheckout := false
		hasGo124 := false
		var verifyScripts []string
		for _, step := range verifyJob.Steps {
			if step.Uses == "actions/checkout@v7" {
				hasCheckout = true
			}
			if step.Uses == "actions/setup-go@v7" && reGo124Version.MatchString(strings.TrimSpace(step.With["go-version"])) {
				hasGo124 = true
			}
			if step.RunRaw != "" {
				verifyScripts = append(verifyScripts, nonCommentShellLines(step.RunRaw))
			}
		}
		if !hasCheckout {
			addErr("SEC-CI-04: job 'verify' deve usar 'actions/checkout@v7'")
		}
		if !hasGo124 {
			addErr("SEC-CI-04: job 'verify' deve configurar Go 1.24 com 'actions/setup-go@v7'")
		}
		combinedVerify := strings.Join(verifyScripts, "\n")
		if !reGateGofmt.MatchString(combinedVerify) {
			addErr("SEC-CI-04: job 'verify' deve executar gate 'gofmt -l'")
		}
		if !reGateGoModVerify.MatchString(combinedVerify) {
			addErr("SEC-CI-04: job 'verify' deve executar gate 'go mod verify'")
		}
		if !reGateGoVet.MatchString(combinedVerify) {
			addErr("SEC-CI-04: job 'verify' deve executar gate 'go vet ./...'")
		}
		if !reGateGoTestRace.MatchString(combinedVerify) {
			addErr("SEC-CI-04: job 'verify' deve executar gate 'go test -race ./...'")
		}
	}

	// --- SEC-CI-01 / SEC-CI-02 / SEC-CI-04: Validação do job release ---
	releaseJob, hasRelease := wf.Jobs["release"]
	if !hasRelease {
		addErr("SEC-CI-04: job 'release' obrigatório ausente")
	} else {
		needsVerify := false
		for _, n := range releaseJob.Needs {
			if n == "verify" {
				needsVerify = true
				break
			}
		}
		if !needsVerify {
			addErr("SEC-CI-04: job 'release' deve declarar 'needs: verify'")
		}

		if !releaseJob.HasPerms || releaseJob.Perms["contents"] != "write" {
			addErr("SEC-CI-01: job 'release' deve declarar 'permissions: contents: write'")
		}

		hasCheckoutWithFullHistory := false
		hasSetupGo := false
		hasGoReleaser := false

		for _, step := range releaseJob.Steps {
			if step.Uses == "actions/checkout@v7" {
				if strings.TrimSpace(step.With["fetch-depth"]) == "0" {
					hasCheckoutWithFullHistory = true
				}
			}
			if step.Uses == "actions/setup-go@v7" {
				goVer := strings.TrimSpace(step.With["go-version"])
				goVerFile := strings.TrimSpace(step.With["go-version-file"])
				if reGo124Version.MatchString(goVer) || goVerFile == "go.mod" {
					hasSetupGo = true
				}
			}
			if step.Uses == "goreleaser/goreleaser-action@v7" {
				hasGoReleaser = true
				if strings.TrimSpace(step.With["distribution"]) != "goreleaser" {
					addErr("SEC-CI-04: step goreleaser deve definir 'distribution: goreleaser' (obtido %q)", step.With["distribution"])
				}
				if strings.TrimSpace(step.With["version"]) != "~> v2" {
					addErr("SEC-CI-04: step goreleaser deve definir 'version: ~> v2' (obtido %q)", step.With["version"])
				}
				if strings.TrimSpace(step.With["args"]) != "release --clean" {
					addErr("SEC-CI-04: step goreleaser deve definir 'args: release --clean' (obtido %q)", step.With["args"])
				}
				if !reSecretsGitHubToken.MatchString(strings.TrimSpace(step.Env["GITHUB_TOKEN"])) {
					addErr("SEC-CI-02: step goreleaser deve injetar 'GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}' no env:")
				}
			}
		}

		if !hasCheckoutWithFullHistory {
			addErr("job 'release' deve usar 'actions/checkout@v7' com 'fetch-depth: 0' para changelog do GoReleaser")
		}
		if !hasSetupGo {
			addErr("SEC-CI-04: job 'release' deve usar 'actions/setup-go@v7' com Go 1.24")
		}
		if !hasGoReleaser {
			addErr("SEC-CI-04: job 'release' deve usar 'goreleaser/goreleaser-action@v7'")
		}
	}

	return errs
}

// validReleaseWorkflowBaseline é um workflow de referência em conformidade com todos os requisitos.
const validReleaseWorkflowBaseline = `name: Release

on:
  push:
    tags:
      - 'v[0-9]+.[0-9]+.[0-9]+'

permissions:
  contents: read

concurrency:
  group: release-${{ github.ref }}
  cancel-in-progress: false

jobs:
  verify:
    name: Verify Pre-Release Gates
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - name: Checkout
        uses: actions/checkout@v7
        with:
          persist-credentials: false

      - name: Setup Go 1.24
        uses: actions/setup-go@v7
        with:
          go-version: '1.24'
          cache: false

      - name: Check formatting (gofmt)
        run: test -z "$(gofmt -l .)"

      - name: Verify Go modules
        run: go mod verify

      - name: Static analysis (go vet)
        run: go vet ./...

      - name: Run tests with race detector
        run: go test -race ./...

  release:
    name: Build & Publish Release
    needs: verify
    runs-on: ubuntu-latest
    timeout-minutes: 20
    permissions:
      contents: write
    steps:
      - name: Checkout full history
        uses: actions/checkout@v7
        with:
          fetch-depth: 0
          persist-credentials: false

      - name: Setup Go 1.24
        uses: actions/setup-go@v7
        with:
          go-version: '1.24'
          cache: false

      - name: Run GoReleaser
        uses: goreleaser/goreleaser-action@v7
        with:
          distribution: goreleaser
          version: '~> v2'
          args: release --clean
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
`

func TestReleaseWorkflowValidationAdversarial(t *testing.T) {
	tests := []struct {
		name           string
		workflow       string
		wantValid      bool
		wantErrContain []string
	}{
		{
			name:      "caminho feliz baseline completo",
			workflow:  validReleaseWorkflowBaseline,
			wantValid: true,
		},
		{
			name: "caminho feliz variacao YAML valida com needs lista e run multilinha",
			workflow: strings.NewReplacer(
				"needs: verify", "needs:\n      - verify",
				"run: test -z \"$(gofmt -l .)\"", "run: |\n          unformatted=\"$(gofmt -l .)\"\n          test -z \"$unformatted\"",
				"run: go test -race ./...", "run: go test -race -v ./...",
				"version: '~> v2'", `version: "~> v2"`,
			).Replace(validReleaseWorkflowBaseline),
			wantValid: true,
		},
		{
			name:           "borda workflow vazio",
			workflow:       "   \n\t  ",
			wantValid:      false,
			wantErrContain: []string{"workflow vazio"},
		},
		{
			name: "SEC-CI-03 rejeita pull_request_target",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"on:\n  push:",
				"on:\n  pull_request_target:\n    types: [opened]\n  push:",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "pull_request_target"},
		},
		{
			name: "SEC-CI-03 rejeita workflow_run",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"on:\n  push:",
				"on:\n  workflow_run:\n    workflows: [CI]\n  push:",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "workflow_run"},
		},
		{
			name: "SEC-CI-03 rejeita padrao de tag amplo nao SemVer",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"- 'v[0-9]+.[0-9]+.[0-9]+'",
				"- 'v*'",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "on.push.tags"},
		},
		{
			name: "SEC-CI-03 rejeita push.branches no workflow de release",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"  push:\n    tags:",
				"  push:\n    branches:\n      - main\n    tags:",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "on.push.branches"},
		},
		{
			name: "SEC-CI-01 rejeita permissions write-all no nivel raiz",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"permissions:\n  contents: read",
				"permissions: write-all",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "write-all"},
		},
		{
			name: "SEC-CI-01 rejeita contents write no nivel raiz",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"permissions:\n  contents: read",
				"permissions:\n  contents: write",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "contents"},
		},
		{
			name: "SEC-CI-01 rejeita ausencia de permissions raiz",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"permissions:\n  contents: read\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "permissions:"},
		},
		{
			name: "SEC-CI-01 rejeita packages write no job release",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"    permissions:\n      contents: write",
				"    permissions:\n      contents: write\n      packages: write",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "packages: write"},
		},
		{
			name: "SEC-CI-01 rejeita actions write no job release",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"    permissions:\n      contents: write",
				"    permissions:\n      contents: write\n      actions: write",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "actions: write"},
		},
		{
			name: "SEC-CI-01 rejeita id-token write no job release",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"    permissions:\n      contents: write",
				"    permissions:\n      contents: write\n      id-token: write",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "id-token: write"},
		},
		{
			name: "SEC-CI-01 rejeita contents write no job verify",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"  verify:\n    name: Verify Pre-Release Gates",
				"  verify:\n    name: Verify Pre-Release Gates\n    permissions:\n      contents: write",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-01", "verify"},
		},
		{
			name: "SEC-CI-03 rejeita interpolacao github.event em bloco run inline",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"run: go vet ./...",
				"run: echo \"${{ github.event.head_commit.message }}\" && go vet ./...",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "interpolação insegura"},
		},
		{
			name: "SEC-CI-03 rejeita interpolacao github.head_ref em bloco run multilinha mesmo em comentario shell",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"run: go vet ./...",
				"run: |\n          # branch ${{ github.head_ref }}\n          go vet ./...",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "interpolação insegura"},
		},
		{
			name: "SEC-CI-02 rejeita actions/checkout sem persist-credentials false no job verify",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"      - name: Checkout\n        uses: actions/checkout@v7\n        with:\n          persist-credentials: false",
				"      - name: Checkout\n        uses: actions/checkout@v7",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-02", "persist-credentials: false"},
		},
		{
			name: "SEC-CI-02 rejeita actions/checkout sem persist-credentials false no job release",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"          fetch-depth: 0\n          persist-credentials: false",
				"          fetch-depth: 0",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-02", "persist-credentials: false"},
		},
		{
			name: "SEC-CI-02 rejeita GITHUB_TOKEN hardcoded",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}",
				"GITHUB_TOKEN: "+"ghp_"+"1234567890abcdef1234567890abcdef",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-02"},
		},
		{
			name: "SEC-CI-02 rejeita secret diferente de secrets.GITHUB_TOKEN",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}",
				"GITHUB_TOKEN: ${{ secrets.RELEASE_PAT }}",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-02", "secrets.RELEASE_PAT"},
		},
		{
			name: "SEC-CI-02 rejeita GITHUB_TOKEN vazado em env raiz",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"concurrency:",
				"env:\n  GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}\n\nconcurrency:",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-02", "GITHUB_TOKEN"},
		},
		{
			name: "rejeita job release sem fetch-depth 0",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"          fetch-depth: 0\n          persist-credentials: false",
				"          persist-credentials: false",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"fetch-depth: 0"},
		},
		{
			name: "SEC-CI-04 rejeita job release sem needs verify",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"    needs: verify\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "needs: verify"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia do gate gofmt",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"      - name: Check formatting (gofmt)\n        run: test -z \"$(gofmt -l .)\"\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "gofmt"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia do gate go mod verify",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"      - name: Verify Go modules\n        run: go mod verify\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "go mod verify"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia do gate go vet",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"      - name: Static analysis (go vet)\n        run: go vet ./...\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "go vet"},
		},
		{
			name: "SEC-CI-04 rejeita go test sem flag -race",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"run: go test -race ./...",
				"run: go test ./...",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "go test -race"},
		},
		{
			name: "SEC-CI-04 rejeita gate comentado em shell",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"run: go test -race ./...",
				"run: |\n          # go test -race ./...\n          echo skip",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "go test -race"},
		},
		{
			name: "SEC-CI-04 rejeita concurrency com cancel-in-progress true",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"cancel-in-progress: false",
				"cancel-in-progress: true",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "cancel-in-progress"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia da secao concurrency",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"concurrency:\n  group: release-${{ github.ref }}\n  cancel-in-progress: false\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "concurrency:"},
		},
		{
			name: "SEC-CI-04 rejeita action nao oficial",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"      - name: Run tests with race detector\n        run: go test -race ./...",
				"      - name: Run tests with race detector\n        run: go test -race ./...\n\n      - name: Third party helper\n        uses: untrusted-org/helper@v1",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "untrusted-org/helper@v1"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia de goreleaser-action v7",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"uses: goreleaser/goreleaser-action@v7",
				"uses: goreleaser/goreleaser-action@v6",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "goreleaser/goreleaser-action@v7"},
		},
		{
			name: "SEC-CI-04 rejeita actions/checkout@v4 legado Node 20",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"uses: actions/checkout@v7",
				"uses: actions/checkout@v4",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "actions/checkout@v4"},
		},
		{
			name: "SEC-CI-04 rejeita actions/setup-go@v5 legado Node 20",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"uses: actions/setup-go@v7",
				"uses: actions/setup-go@v5",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "actions/setup-go@v5"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia de timeout-minutes no job verify",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"    timeout-minutes: 15\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "timeout-minutes"},
		},
		{
			name: "SEC-CI-04 rejeita ausencia de timeout-minutes no job release",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"    timeout-minutes: 20\n",
				"",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "timeout-minutes"},
		},
		{
			name: "SEC-CI-04 rejeita timeout-minutes zero",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"timeout-minutes: 15",
				"timeout-minutes: 0",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "timeout-minutes"},
		},
		{
			name: "SEC-CI-04 rejeita timeout-minutes excessivo acima de 60",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"timeout-minutes: 20",
				"timeout-minutes: 120",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "timeout-minutes"},
		},
		{
			name: "SEC-CI-04 rejeita timeout-minutes nao numerico",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"timeout-minutes: 15",
				"timeout-minutes: abc",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "timeout-minutes"},
		},
		{
			name: "SEC-CI-04 rejeita cache true em setup-go sem go.sum",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"cache: false",
				"cache: true",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-04", "cache: true"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := validateReleaseWorkflow(tt.workflow)
			if tt.wantValid {
				if len(errs) != 0 {
					t.Fatalf("esperava workflow válido (0 erros), obteve %d erro(s):\n- %s", len(errs), strings.Join(errs, "\n- "))
				}
				return
			}

			if len(errs) == 0 {
				t.Fatalf("esperava rejeição do workflow com erros contendo %v, mas obteve 0 erros", tt.wantErrContain)
			}

			joined := strings.Join(errs, "\n")
			for _, want := range tt.wantErrContain {
				if !strings.Contains(joined, want) {
					t.Errorf("erros retornados não contêm %q;\nerros obtidos:\n%s", want, joined)
				}
			}
		})
	}
}

func TestReleaseWorkflowContract(t *testing.T) {
	workflowPath := filepath.Join("..", "..", ".github", "workflows", "release.yml")
	data, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatalf("workflow de release ausente ou ilegível em %s: %v", workflowPath, err)
	}

	_, goSumErr := os.Stat(filepath.Join("..", "..", "go.sum"))
	hasGoSum := goSumErr == nil

	content := string(data)
	if errs := validateReleaseWorkflowWithOptions(content, hasGoSum); len(errs) > 0 {
		t.Fatalf("workflow %s falhou na validação de segurança/contrato (%d erro(s)):\n- %s",
			workflowPath, len(errs), strings.Join(errs, "\n- "))
	}

	wf := parseReleaseWorkflow(content)

	// Verificações explícitas de contrato estrutural.
	if len(wf.PushTags) != 1 || wf.PushTags[0] != expectedSemVerTagPattern {
		t.Errorf("on.push.tags = %v, esperado [%q]", wf.PushTags, expectedSemVerTagPattern)
	}

	verifyJob, ok := wf.Jobs["verify"]
	if !ok {
		t.Fatalf("job 'verify' ausente em %s", workflowPath)
	}
	if len(verifyJob.Steps) == 0 {
		t.Errorf("job 'verify' não possui steps")
	}

	releaseJob, ok := wf.Jobs["release"]
	if !ok {
		t.Fatalf("job 'release' ausente em %s", workflowPath)
	}
	if releaseJob.Perms["contents"] != "write" {
		t.Errorf("job 'release' permissions.contents = %q, esperado \"write\"", releaseJob.Perms["contents"])
	}

	foundGoReleaser := false
	for _, step := range releaseJob.Steps {
		if step.Uses == "goreleaser/goreleaser-action@v7" {
			foundGoReleaser = true
			if step.With["distribution"] != "goreleaser" {
				t.Errorf("goreleaser with.distribution = %q, esperado \"goreleaser\"", step.With["distribution"])
			}
			if step.With["version"] != "~> v2" {
				t.Errorf("goreleaser with.version = %q, esperado \"~> v2\"", step.With["version"])
			}
			if step.With["args"] != "release --clean" {
				t.Errorf("goreleaser with.args = %q, esperado \"release --clean\"", step.With["args"])
			}
			if !reSecretsGitHubToken.MatchString(strings.TrimSpace(step.Env["GITHUB_TOKEN"])) {
				t.Errorf("goreleaser env.GITHUB_TOKEN = %q, esperado \"${{ secrets.GITHUB_TOKEN }}\"", step.Env["GITHUB_TOKEN"])
			}
		}
	}
	if !foundGoReleaser {
		t.Errorf("job 'release' não contém step 'goreleaser/goreleaser-action@v7'")
	}
}

func TestCIWorkflowsHardening(t *testing.T) {
	_, goSumErr := os.Stat(filepath.Join("..", "..", "go.sum"))
	hasGoSum := goSumErr == nil

	tests := []struct {
		name            string
		relPath         string
		expectedJobs    []string
		allowedActions  map[string]bool
		requiredActions []string
	}{
		{
			name:         "ci.yml hardening Node 24 e timeout-minutes",
			relPath:      filepath.Join("..", "..", ".github", "workflows", "ci.yml"),
			expectedJobs: []string{"go-gates", "supply-chain"},
			allowedActions: map[string]bool{
				"actions/checkout@v7": true,
				"actions/setup-go@v7": true,
			},
			requiredActions: []string{
				"actions/checkout@v7",
				"actions/setup-go@v7",
			},
		},
		{
			name:         "deploy-pages.yml hardening Node 24 e timeout-minutes",
			relPath:      filepath.Join("..", "..", ".github", "workflows", "deploy-pages.yml"),
			expectedJobs: []string{"deploy"},
			allowedActions: map[string]bool{
				"actions/checkout@v7":              true,
				"actions/configure-pages@v6":       true,
				"actions/upload-pages-artifact@v5": true,
				"actions/deploy-pages@v5":          true,
			},
			requiredActions: []string{
				"actions/checkout@v7",
				"actions/configure-pages@v6",
				"actions/upload-pages-artifact@v5",
				"actions/deploy-pages@v5",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(tt.relPath)
			if err != nil {
				t.Fatalf("falha ao ler workflow %s: %v", tt.relPath, err)
			}
			content := string(data)
			wf := parseReleaseWorkflow(content)

			if !wf.HasOn {
				t.Errorf("%s: seção 'on:' ausente", tt.relPath)
			}
			if wf.Triggers["pull_request_target"] {
				t.Errorf("%s: gatilho inseguro 'pull_request_target' proibido", tt.relPath)
			}
			if wf.Triggers["workflow_run"] {
				t.Errorf("%s: gatilho inseguro 'workflow_run' proibido", tt.relPath)
			}
			if !wf.HasRootPerms || wf.RootPermsScalar != "" {
				t.Errorf("%s: seção raiz 'permissions:' explícita obrigatória sem scalar (%q)", tt.relPath, wf.RootPermsScalar)
			}

			for _, reqJob := range tt.expectedJobs {
				if _, ok := wf.Jobs[reqJob]; !ok {
					t.Errorf("%s: job obrigatório %q ausente", tt.relPath, reqJob)
				}
			}

			seenActions := make(map[string]bool)
			for _, jobName := range wf.JobOrder {
				job := wf.Jobs[jobName]
				if !job.HasTimeout {
					t.Errorf("%s: job %q deve definir 'timeout-minutes' explícito (1..60)", tt.relPath, jobName)
				} else {
					mins, convErr := strconv.Atoi(strings.TrimSpace(job.TimeoutMinutes))
					if convErr != nil || mins <= 0 || mins > 60 {
						t.Errorf("%s: job %q possui 'timeout-minutes' inválido (%q); esperado 1..60", tt.relPath, jobName, job.TimeoutMinutes)
					}
				}

				for idx, step := range job.Steps {
					stepLabel := step.Name
					if stepLabel == "" {
						stepLabel = fmt.Sprintf("#%d", idx+1)
					}
					if step.Uses != "" {
						seenActions[step.Uses] = true
						if !tt.allowedActions[step.Uses] {
							t.Errorf("%s: action não permitida/legada %q no job %q (step %s)", tt.relPath, step.Uses, jobName, stepLabel)
						}
					}
					if strings.HasPrefix(step.Uses, "actions/checkout@") {
						if !strings.EqualFold(strings.TrimSpace(step.With["persist-credentials"]), "false") {
							t.Errorf("%s: step %s (%s) no job %q deve definir 'persist-credentials: false'", tt.relPath, stepLabel, step.Uses, jobName)
						}
					}
					if !hasGoSum && strings.HasPrefix(step.Uses, "actions/setup-go@") {
						if strings.EqualFold(strings.TrimSpace(step.With["cache"]), "true") {
							t.Errorf("%s: step %s (%s) no job %q define 'cache: true' sem go.sum no repositório", tt.relPath, stepLabel, step.Uses, jobName)
						}
					}
					if step.RunRaw != "" && reUnsafeRunExpr.MatchString(step.RunRaw) {
						t.Errorf("%s: interpolação insegura em 'run:' no job %q (step %s)", tt.relPath, jobName, stepLabel)
					}
					if step.RunRaw != "" && reHardcodedGitHubToken.MatchString(step.RunRaw) {
						t.Errorf("%s: possível token hardcoded em 'run:' no job %q (step %s)", tt.relPath, jobName, stepLabel)
					}
				}
			}

			for _, reqAction := range tt.requiredActions {
				if !seenActions[reqAction] {
					t.Errorf("%s: action Node 24 obrigatória %q não encontrada", tt.relPath, reqAction)
				}
			}
		})
	}
}

func TestReleaseWorkflowCoherenceWithGoReleaser(t *testing.T) {
	goreleaserPath := filepath.Join("..", "..", ".goreleaser.yaml")
	data, err := os.ReadFile(goreleaserPath)
	if err != nil {
		t.Fatalf("falha ao ler %s: %v", goreleaserPath, err)
	}
	content := string(data)

	tests := []struct {
		name    string
		pattern *regexp.Regexp
		desc    string
	}{
		{
			name:    "versao 2 compativel com goreleaser-action ~> v2",
			pattern: regexp.MustCompile(`(?m)^version:\s*2\s*$`),
			desc:    "version: 2",
		},
		{
			name:    "build sem CGO preservando invariante do projeto",
			pattern: regexp.MustCompile(`(?m)^\s*-\s*CGO_ENABLED=0\s*$`),
			desc:    "CGO_ENABLED=0",
		},
		{
			name:    "entrypoint principal apontando para ./cmd/pipeline-ai",
			pattern: regexp.MustCompile(`(?m)^\s*main:\s*\.\/cmd\/pipeline-ai\s*$`),
			desc:    "main: ./cmd/pipeline-ai",
		},
		{
			name:    "arquivo de checksum padronizado como checksums.txt",
			pattern: regexp.MustCompile(`(?m)^\s*name_template:\s*["']?checksums\.txt["']?\s*$`),
			desc:    "checksums.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.pattern.MatchString(content) {
				t.Errorf("%s não contém configuração esperada (%s)", goreleaserPath, tt.desc)
			}
		})
	}
}

func FuzzValidateReleaseWorkflow(f *testing.F) {
	f.Add(validReleaseWorkflowBaseline)
	f.Add("")
	f.Add("on:\n  pull_request_target:\npermissions: write-all\n")
	f.Add("jobs:\n  release:\n    timeout-minutes: -5\n    steps:\n      - run: |\n          echo ${{ github.event.issue.title }}\n")
	f.Add("jobs:\n\tverify:\n\t\ttimeout-minutes: 999\n\t\tsteps:\n\t\t- uses: 'unclosed\n")

	f.Fuzz(func(t *testing.T, input string) {
		first := validateReleaseWorkflow(input)
		second := validateReleaseWorkflow(input)
		if len(first) != len(second) {
			t.Fatalf("validateReleaseWorkflow não determinístico: %d vs %d", len(first), len(second))
		}
		for i := range first {
			if first[i] != second[i] {
				t.Fatalf("validateReleaseWorkflow divergiu no índice %d: %q vs %q", i, first[i], second[i])
			}
		}
	})
}
