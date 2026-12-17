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

// workflowSpec represents the relevant structure of a GitHub Actions workflow
// for deterministic security and release contract validation without external dependencies.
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

		// Collect literal/folded block under run: (preserving shell comments for injection auditing).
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

		// Root level (indent == 0)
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
					// Inline push is not expected; kept for diagnostic purposes.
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

			// New job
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

			// Direct job property (outside steps list or closing subsection)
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
		// Preserve raw value (after "run:") so injection inside inline comments is not masked.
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

// validateReleaseWorkflow deterministically validates all security requirements
// (SEC-CI-01 through SEC-CI-04) and the operational contract of .github/workflows/release.yml.
func validateReleaseWorkflow(content string) []string {
	return validateReleaseWorkflowWithOptions(content, false)
}

func validateReleaseWorkflowWithOptions(content string, hasGoSum bool) []string {
	var errs []string
	addErr := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}

	if strings.TrimSpace(content) == "" {
		return []string{"empty workflow"}
	}

	wf := parseReleaseWorkflow(content)

	// --- SEC-CI-03: Safe triggers and script injection prevention ---
	if !wf.HasOn {
		addErr("SEC-CI-03: missing 'on:' section")
	}
	if wf.Triggers["pull_request_target"] {
		addErr("SEC-CI-03: unsafe trigger 'pull_request_target' is forbidden")
	}
	if wf.Triggers["workflow_run"] {
		addErr("SEC-CI-03: unsafe trigger 'workflow_run' is forbidden")
	}
	for _, trig := range slices.Sorted(maps.Keys(wf.Triggers)) {
		if trig != "push" && trig != "pull_request_target" && trig != "workflow_run" {
			addErr("SEC-CI-03: trigger %q is not allowed; release workflow must be restricted to SemVer push.tags", trig)
		}
	}
	if !wf.Triggers["push"] {
		addErr("SEC-CI-03: missing 'on.push.tags' trigger")
	}
	if len(wf.PushBranches) > 0 {
		addErr("SEC-CI-03: 'on.push.branches' is not allowed; trigger must be restricted to SemVer tags")
	}
	if len(wf.PushTags) == 0 {
		addErr("SEC-CI-03: 'on.push.tags' must define the SemVer pattern %q", expectedSemVerTagPattern)
	} else {
		for _, tag := range wf.PushTags {
			if tag != expectedSemVerTagPattern {
				addErr("SEC-CI-03: invalid tag pattern %q in 'on.push.tags'; expected %q", tag, expectedSemVerTagPattern)
			}
		}
	}

	// --- SEC-CI-01: Fail-Closed Least Privilege ---
	if !wf.HasRootPerms {
		addErr("SEC-CI-01: root 'permissions:' section is required with 'contents: read'")
	} else {
		if wf.RootPermsScalar != "" {
			addErr("SEC-CI-01: root-level 'permissions: %s' is forbidden; restrict to 'contents: read'", wf.RootPermsScalar)
		}
		if wf.RootPerms["contents"] != "read" {
			addErr("SEC-CI-01: root 'contents' permission must be 'read' (got %q)", wf.RootPerms["contents"])
		}
		for _, scope := range slices.Sorted(maps.Keys(wf.RootPerms)) {
			level := wf.RootPerms[scope]
			if scope != "contents" {
				addErr("SEC-CI-01: extra root permission %q (%s) is forbidden; only 'contents: read' is allowed", scope, level)
			}
		}
	}

	// --- SEC-CI-04: Concurrency with cancel-in-progress: false ---
	if !wf.HasConcurrency {
		addErr("SEC-CI-04: 'concurrency:' section is required with 'cancel-in-progress: false'")
	} else {
		if strings.TrimSpace(wf.ConcurrencyGrp) == "" {
			addErr("SEC-CI-04: 'concurrency.group' must be non-empty")
		}
		if !strings.EqualFold(strings.TrimSpace(wf.CancelInProg), "false") {
			addErr("SEC-CI-04: 'concurrency.cancel-in-progress' must be 'false' (got %q)", wf.CancelInProg)
		}
	}

	// --- SEC-CI-02: Credential and token isolation (global audit) ---
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		cleaned := stripYAMLComment(line)
		if reHardcodedGitHubToken.MatchString(cleaned) {
			addErr("SEC-CI-02: possible hardcoded GitHub token detected in workflow")
			break
		}
	}
	for _, m := range reSecretExpr.FindAllStringSubmatch(content, -1) {
		if len(m) > 1 && m[1] != "GITHUB_TOKEN" {
			addErr("SEC-CI-02: unauthorized secret 'secrets.%s'; only 'secrets.GITHUB_TOKEN' is allowed", m[1])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(wf.RootEnv)) {
		v := wf.RootEnv[k]
		if k == "GITHUB_TOKEN" || isSensitiveEnvKey(k) {
			addErr("SEC-CI-02: sensitive variable %q (%q) is forbidden in root 'env:'", k, v)
		}
	}

	// --- Global validation of all jobs (SEC-CI-01, SEC-CI-02, SEC-CI-03, SEC-CI-04) ---
	forbiddenWriteScopes := map[string]bool{
		"packages": true,
		"actions":  true,
		"id-token": true,
	}

	for _, jobName := range wf.JobOrder {
		job := wf.Jobs[jobName]

		// SEC-CI-04: explicit timeout-minutes (> 0 and <= 60) required in every job
		if !job.HasTimeout {
			addErr("SEC-CI-04: job %q must define explicit 'timeout-minutes' (1..60)", jobName)
		} else {
			mins, err := strconv.Atoi(strings.TrimSpace(job.TimeoutMinutes))
			if err != nil || mins <= 0 || mins > 60 {
				addErr("SEC-CI-04: job %q has invalid 'timeout-minutes' (%q); expected integer between 1 and 60", jobName, job.TimeoutMinutes)
			}
		}

		// Per-job permissions (SEC-CI-01)
		if job.PermsScalar != "" {
			addErr("SEC-CI-01: job %q uses forbidden 'permissions: %s'", jobName, job.PermsScalar)
		}
		for _, scope := range slices.Sorted(maps.Keys(job.Perms)) {
			level := job.Perms[scope]
			if strings.EqualFold(level, "write") {
				if forbiddenWriteScopes[scope] {
					addErr("SEC-CI-01: forbidden permission '%s: write' in job %q", scope, jobName)
				} else if !(jobName == "release" && scope == "contents") {
					addErr("SEC-CI-01: only the 'release' job may have 'contents: write' (found '%s: write' in job %q)", scope, jobName)
				}
			}
		}

		// Job-level env must not expose GITHUB_TOKEN or secrets (SEC-CI-02)
		for _, k := range slices.Sorted(maps.Keys(job.Env)) {
			v := job.Env[k]
			if k == "GITHUB_TOKEN" || isSensitiveEnvKey(k) {
				addErr("SEC-CI-02: sensitive variable %q (%q) is forbidden in job %q 'env:'; GITHUB_TOKEN must be injected only in the goreleaser step", k, v, jobName)
			}
		}

		for idx, step := range job.Steps {
			stepLabel := step.Name
			if stepLabel == "" {
				stepLabel = fmt.Sprintf("#%d", idx+1)
			}

			// SEC-CI-04: Strict allowlist of official Node 24 actions
			if step.Uses != "" && !allowedReleaseActions[step.Uses] {
				addErr("SEC-CI-04: disallowed action %q in job %q (step %s)", step.Uses, jobName, stepLabel)
			}

			// SEC-CI-02: persist-credentials: false on every actions/checkout
			if strings.HasPrefix(step.Uses, "actions/checkout@") {
				if !strings.EqualFold(strings.TrimSpace(step.With["persist-credentials"]), "false") {
					addErr("SEC-CI-02: step %s (%s) in job %q must set 'persist-credentials: false'", stepLabel, step.Uses, jobName)
				}
			}

			// SEC-CI-04: setup-go cache coherence when go.sum does not exist
			if !hasGoSum && strings.HasPrefix(step.Uses, "actions/setup-go@") {
				if strings.EqualFold(strings.TrimSpace(step.With["cache"]), "true") {
					addErr("SEC-CI-04: step %s (%s) in job %q sets 'cache: true' without go.sum in the repository; use 'cache: false'", stepLabel, step.Uses, jobName)
				}
			}

			// SEC-CI-02: Per-step env audit
			for _, k := range slices.Sorted(maps.Keys(step.Env)) {
				v := step.Env[k]
				if k == "GITHUB_TOKEN" {
					if !strings.HasPrefix(step.Uses, "goreleaser/goreleaser-action@") {
						addErr("SEC-CI-02: GITHUB_TOKEN injected in unauthorized step %s of job %q", stepLabel, jobName)
					}
					if !reSecretsGitHubToken.MatchString(strings.TrimSpace(v)) {
						addErr("SEC-CI-02: GITHUB_TOKEN in job %q (step %s) must use '${{ secrets.GITHUB_TOKEN }}' exclusively (got %q)", jobName, stepLabel, v)
					}
				} else if isSensitiveEnvKey(k) {
					addErr("SEC-CI-02: extra sensitive variable %q is forbidden in job %q (step %s)", k, jobName, stepLabel)
				}
			}

			// SEC-CI-03: Script injection prevention in run: blocks
			if step.RunRaw != "" && reUnsafeRunExpr.MatchString(step.RunRaw) {
				addErr("SEC-CI-03: unsafe interpolation detected in 'run:' in job %q (step %s)", jobName, stepLabel)
			}
			if step.RunRaw != "" && reHardcodedGitHubToken.MatchString(step.RunRaw) {
				addErr("SEC-CI-02: possible hardcoded GitHub token detected in 'run:' in job %q (step %s)", jobName, stepLabel)
			}
		}
	}

	// --- SEC-CI-04: verify job validation ---
	verifyJob, hasVerify := wf.Jobs["verify"]
	if !hasVerify {
		addErr("SEC-CI-04: required 'verify' job is missing")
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
			addErr("SEC-CI-04: 'verify' job must use 'actions/checkout@v7'")
		}
		if !hasGo124 {
			addErr("SEC-CI-04: 'verify' job must configure Go 1.24 with 'actions/setup-go@v7'")
		}
		combinedVerify := strings.Join(verifyScripts, "\n")
		if !reGateGofmt.MatchString(combinedVerify) {
			addErr("SEC-CI-04: 'verify' job must run 'gofmt -l' gate")
		}
		if !reGateGoModVerify.MatchString(combinedVerify) {
			addErr("SEC-CI-04: 'verify' job must run 'go mod verify' gate")
		}
		if !reGateGoVet.MatchString(combinedVerify) {
			addErr("SEC-CI-04: 'verify' job must run 'go vet ./...' gate")
		}
		if !reGateGoTestRace.MatchString(combinedVerify) {
			addErr("SEC-CI-04: 'verify' job must run 'go test -race ./...' gate")
		}
	}

	// --- SEC-CI-01 / SEC-CI-02 / SEC-CI-04: release job validation ---
	releaseJob, hasRelease := wf.Jobs["release"]
	if !hasRelease {
		addErr("SEC-CI-04: required 'release' job is missing")
	} else {
		needsVerify := false
		for _, n := range releaseJob.Needs {
			if n == "verify" {
				needsVerify = true
				break
			}
		}
		if !needsVerify {
			addErr("SEC-CI-04: 'release' job must declare 'needs: verify'")
		}

		if !releaseJob.HasPerms || releaseJob.Perms["contents"] != "write" {
			addErr("SEC-CI-01: 'release' job must declare 'permissions: contents: write'")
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
					addErr("SEC-CI-04: goreleaser step must set 'distribution: goreleaser' (got %q)", step.With["distribution"])
				}
				if strings.TrimSpace(step.With["version"]) != "~> v2" {
					addErr("SEC-CI-04: goreleaser step must set 'version: ~> v2' (got %q)", step.With["version"])
				}
				if strings.TrimSpace(step.With["args"]) != "release --clean" {
					addErr("SEC-CI-04: goreleaser step must set 'args: release --clean' (got %q)", step.With["args"])
				}
				if !reSecretsGitHubToken.MatchString(strings.TrimSpace(step.Env["GITHUB_TOKEN"])) {
					addErr("SEC-CI-02: goreleaser step must inject 'GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}' in env:")
				}
			}
		}

		if !hasCheckoutWithFullHistory {
			addErr("'release' job must use 'actions/checkout@v7' with 'fetch-depth: 0' for GoReleaser changelog")
		}
		if !hasSetupGo {
			addErr("SEC-CI-04: 'release' job must use 'actions/setup-go@v7' with Go 1.24")
		}
		if !hasGoReleaser {
			addErr("SEC-CI-04: 'release' job must use 'goreleaser/goreleaser-action@v7'")
		}
	}

	return errs
}

// validReleaseWorkflowBaseline is a reference workflow compliant with all requirements.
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
			name:      "happy path full baseline",
			workflow:  validReleaseWorkflowBaseline,
			wantValid: true,
		},
		{
			name: "happy path valid YAML variation with list needs and multiline run",
			workflow: strings.NewReplacer(
				"needs: verify", "needs:\n      - verify",
				"run: test -z \"$(gofmt -l .)\"", "run: |\n          unformatted=\"$(gofmt -l .)\"\n          test -z \"$unformatted\"",
				"run: go test -race ./...", "run: go test -race -v ./...",
				"version: '~> v2'", `version: "~> v2"`,
			).Replace(validReleaseWorkflowBaseline),
			wantValid: true,
		},
		{
			name:           "edge case empty workflow",
			workflow:       "   \n\t  ",
			wantValid:      false,
			wantErrContain: []string{"empty workflow"},
		},
		{
			name: "SEC-CI-03 rejects pull_request_target",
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
			name: "SEC-CI-03 rejects workflow_run",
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
			name: "SEC-CI-03 rejects broad non-SemVer tag pattern",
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
			name: "SEC-CI-03 rejects push.branches in release workflow",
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
			name: "SEC-CI-01 rejects root-level permissions write-all",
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
			name: "SEC-CI-01 rejects root-level contents write",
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
			name: "SEC-CI-01 rejects missing root permissions",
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
			name: "SEC-CI-01 rejects packages write in release job",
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
			name: "SEC-CI-01 rejects actions write in release job",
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
			name: "SEC-CI-01 rejects id-token write in release job",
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
			name: "SEC-CI-01 rejects contents write in verify job",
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
			name: "SEC-CI-03 rejects github.event interpolation in inline run block",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"run: go vet ./...",
				"run: echo \"${{ github.event.head_commit.message }}\" && go vet ./...",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "unsafe interpolation"},
		},
		{
			name: "SEC-CI-03 rejects github.head_ref interpolation in multiline run block even inside shell comment",
			workflow: strings.Replace(
				validReleaseWorkflowBaseline,
				"run: go vet ./...",
				"run: |\n          # branch ${{ github.head_ref }}\n          go vet ./...",
				1,
			),
			wantValid:      false,
			wantErrContain: []string{"SEC-CI-03", "unsafe interpolation"},
		},
		{
			name: "SEC-CI-02 rejects actions/checkout without persist-credentials false in verify job",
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
			name: "SEC-CI-02 rejects actions/checkout without persist-credentials false in release job",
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
			name: "SEC-CI-02 rejects hardcoded GITHUB_TOKEN",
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
			name: "SEC-CI-02 rejects secret other than secrets.GITHUB_TOKEN",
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
			name: "SEC-CI-02 rejects GITHUB_TOKEN leaked in root env",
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
			name: "rejects release job without fetch-depth 0",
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
			name: "SEC-CI-04 rejects release job without needs verify",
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
			name: "SEC-CI-04 rejects missing gofmt gate",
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
			name: "SEC-CI-04 rejects missing go mod verify gate",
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
			name: "SEC-CI-04 rejects missing go vet gate",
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
			name: "SEC-CI-04 rejects go test without -race flag",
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
			name: "SEC-CI-04 rejects shell-commented gate",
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
			name: "SEC-CI-04 rejects concurrency with cancel-in-progress true",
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
			name: "SEC-CI-04 rejects missing concurrency section",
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
			name: "SEC-CI-04 rejects unofficial action",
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
			name: "SEC-CI-04 rejects missing goreleaser-action v7",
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
			name: "SEC-CI-04 rejects legacy Node 20 actions/checkout@v4",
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
			name: "SEC-CI-04 rejects legacy Node 20 actions/setup-go@v5",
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
			name: "SEC-CI-04 rejects missing timeout-minutes in verify job",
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
			name: "SEC-CI-04 rejects missing timeout-minutes in release job",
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
			name: "SEC-CI-04 rejects zero timeout-minutes",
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
			name: "SEC-CI-04 rejects excessive timeout-minutes above 60",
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
			name: "SEC-CI-04 rejects non-numeric timeout-minutes",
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
			name: "SEC-CI-04 rejects cache true in setup-go without go.sum",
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
					t.Fatalf("expected valid workflow (0 errors), got %d error(s):\n- %s", len(errs), strings.Join(errs, "\n- "))
				}
				return
			}

			if len(errs) == 0 {
				t.Fatalf("expected workflow rejection with errors containing %v, but got 0 errors", tt.wantErrContain)
			}

			joined := strings.Join(errs, "\n")
			for _, want := range tt.wantErrContain {
				if !strings.Contains(joined, want) {
					t.Errorf("returned errors do not contain %q;\ngot errors:\n%s", want, joined)
				}
			}
		})
	}
}

func TestReleaseWorkflowContract(t *testing.T) {
	workflowPath := filepath.Join("..", "..", ".github", "workflows", "release.yml")
	data, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatalf("release workflow missing or unreadable at %s: %v", workflowPath, err)
	}

	_, goSumErr := os.Stat(filepath.Join("..", "..", "go.sum"))
	hasGoSum := goSumErr == nil

	content := string(data)
	if errs := validateReleaseWorkflowWithOptions(content, hasGoSum); len(errs) > 0 {
		t.Fatalf("workflow %s failed security/contract validation (%d error(s)):\n- %s",
			workflowPath, len(errs), strings.Join(errs, "\n- "))
	}

	wf := parseReleaseWorkflow(content)

	// Explicit structural contract assertions.
	if len(wf.PushTags) != 1 || wf.PushTags[0] != expectedSemVerTagPattern {
		t.Errorf("on.push.tags = %v, want [%q]", wf.PushTags, expectedSemVerTagPattern)
	}

	verifyJob, ok := wf.Jobs["verify"]
	if !ok {
		t.Fatalf("'verify' job missing in %s", workflowPath)
	}
	if len(verifyJob.Steps) == 0 {
		t.Errorf("'verify' job has no steps")
	}

	releaseJob, ok := wf.Jobs["release"]
	if !ok {
		t.Fatalf("'release' job missing in %s", workflowPath)
	}
	if releaseJob.Perms["contents"] != "write" {
		t.Errorf("'release' job permissions.contents = %q, want \"write\"", releaseJob.Perms["contents"])
	}

	foundGoReleaser := false
	for _, step := range releaseJob.Steps {
		if step.Uses == "goreleaser/goreleaser-action@v7" {
			foundGoReleaser = true
			if step.With["distribution"] != "goreleaser" {
				t.Errorf("goreleaser with.distribution = %q, want \"goreleaser\"", step.With["distribution"])
			}
			if step.With["version"] != "~> v2" {
				t.Errorf("goreleaser with.version = %q, want \"~> v2\"", step.With["version"])
			}
			if step.With["args"] != "release --clean" {
				t.Errorf("goreleaser with.args = %q, want \"release --clean\"", step.With["args"])
			}
			if !reSecretsGitHubToken.MatchString(strings.TrimSpace(step.Env["GITHUB_TOKEN"])) {
				t.Errorf("goreleaser env.GITHUB_TOKEN = %q, want \"${{ secrets.GITHUB_TOKEN }}\"", step.Env["GITHUB_TOKEN"])
			}
		}
	}
	if !foundGoReleaser {
		t.Errorf("'release' job does not contain step 'goreleaser/goreleaser-action@v7'")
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
			name:         "ci.yml Node 24 hardening and timeout-minutes",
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
			name:         "deploy-pages.yml Node 24 hardening and timeout-minutes",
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
				t.Fatalf("failed to read workflow %s: %v", tt.relPath, err)
			}
			content := string(data)
			wf := parseReleaseWorkflow(content)

			if !wf.HasOn {
				t.Errorf("%s: missing 'on:' section", tt.relPath)
			}
			if wf.Triggers["pull_request_target"] {
				t.Errorf("%s: unsafe trigger 'pull_request_target' is forbidden", tt.relPath)
			}
			if wf.Triggers["workflow_run"] {
				t.Errorf("%s: unsafe trigger 'workflow_run' is forbidden", tt.relPath)
			}
			if !wf.HasRootPerms || wf.RootPermsScalar != "" {
				t.Errorf("%s: explicit root 'permissions:' section is required without scalar (%q)", tt.relPath, wf.RootPermsScalar)
			}

			for _, reqJob := range tt.expectedJobs {
				if _, ok := wf.Jobs[reqJob]; !ok {
					t.Errorf("%s: required job %q is missing", tt.relPath, reqJob)
				}
			}

			seenActions := make(map[string]bool)
			for _, jobName := range wf.JobOrder {
				job := wf.Jobs[jobName]
				if !job.HasTimeout {
					t.Errorf("%s: job %q must define explicit 'timeout-minutes' (1..60)", tt.relPath, jobName)
				} else {
					mins, convErr := strconv.Atoi(strings.TrimSpace(job.TimeoutMinutes))
					if convErr != nil || mins <= 0 || mins > 60 {
						t.Errorf("%s: job %q has invalid 'timeout-minutes' (%q); expected 1..60", tt.relPath, jobName, job.TimeoutMinutes)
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
							t.Errorf("%s: disallowed or legacy action %q in job %q (step %s)", tt.relPath, step.Uses, jobName, stepLabel)
						}
					}
					if strings.HasPrefix(step.Uses, "actions/checkout@") {
						if !strings.EqualFold(strings.TrimSpace(step.With["persist-credentials"]), "false") {
							t.Errorf("%s: step %s (%s) in job %q must set 'persist-credentials: false'", tt.relPath, stepLabel, step.Uses, jobName)
						}
					}
					if !hasGoSum && strings.HasPrefix(step.Uses, "actions/setup-go@") {
						if strings.EqualFold(strings.TrimSpace(step.With["cache"]), "true") {
							t.Errorf("%s: step %s (%s) in job %q sets 'cache: true' without go.sum in the repository", tt.relPath, stepLabel, step.Uses, jobName)
						}
					}
					if step.RunRaw != "" && reUnsafeRunExpr.MatchString(step.RunRaw) {
						t.Errorf("%s: unsafe interpolation in 'run:' in job %q (step %s)", tt.relPath, jobName, stepLabel)
					}
					if step.RunRaw != "" && reHardcodedGitHubToken.MatchString(step.RunRaw) {
						t.Errorf("%s: possible hardcoded token in 'run:' in job %q (step %s)", tt.relPath, jobName, stepLabel)
					}
				}
			}

			for _, reqAction := range tt.requiredActions {
				if !seenActions[reqAction] {
					t.Errorf("%s: required Node 24 action %q not found", tt.relPath, reqAction)
				}
			}
		})
	}
}

func TestReleaseWorkflowCoherenceWithGoReleaser(t *testing.T) {
	goreleaserPath := filepath.Join("..", "..", ".goreleaser.yaml")
	data, err := os.ReadFile(goreleaserPath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", goreleaserPath, err)
	}
	content := string(data)

	tests := []struct {
		name    string
		pattern *regexp.Regexp
		desc    string
	}{
		{
			name:    "version 2 compatible with goreleaser-action ~> v2",
			pattern: regexp.MustCompile(`(?m)^version:\s*2\s*$`),
			desc:    "version: 2",
		},
		{
			name:    "CGO-disabled build preserving project invariant",
			pattern: regexp.MustCompile(`(?m)^\s*-\s*CGO_ENABLED=0\s*$`),
			desc:    "CGO_ENABLED=0",
		},
		{
			name:    "main entrypoint pointing to ./cmd/pipeline-ai",
			pattern: regexp.MustCompile(`(?m)^\s*main:\s*\.\/cmd\/pipeline-ai\s*$`),
			desc:    "main: ./cmd/pipeline-ai",
		},
		{
			name:    "standardized checksum file named checksums.txt",
			pattern: regexp.MustCompile(`(?m)^\s*name_template:\s*["']?checksums\.txt["']?\s*$`),
			desc:    "checksums.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.pattern.MatchString(content) {
				t.Errorf("%s does not contain expected configuration (%s)", goreleaserPath, tt.desc)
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
			t.Fatalf("validateReleaseWorkflow non-deterministic: %d vs %d", len(first), len(second))
		}
		for i := range first {
			if first[i] != second[i] {
				t.Fatalf("validateReleaseWorkflow diverged at index %d: %q vs %q", i, first[i], second[i])
			}
		}
	})
}
