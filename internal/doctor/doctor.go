package doctor

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

type CheckStatus string

const (
	StatusPass CheckStatus = "PASS"
	StatusWarn CheckStatus = "WARN"
	StatusFail CheckStatus = "FAIL"
)

type CheckResult struct {
	Name    string      `json:"name"`
	Status  CheckStatus `json:"status"`
	Message string      `json:"message"`
}

// Report represents the structured environment diagnostic for JSON serialization.
type Report struct {
	OK      bool          `json:"ok"`
	Results []CheckResult `json:"results"`
}

var goVersionRegex = regexp.MustCompile(`go version go(\d+)\.(\d+)`)

// ParseGoVersion extracts the major and minor versions from the output of "go version".
func ParseGoVersion(output string) (int, int, bool) {
	matches := goVersionRegex.FindStringSubmatch(output)
	if len(matches) < 3 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(matches[1])
	minor, err2 := strconv.Atoi(matches[2])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// CheckGo verifies that the installed Go version is >= 1.24.
func CheckGo() CheckResult {
	cmd := exec.Command("go", "version")
	out, err := cmd.Output()
	if err != nil {
		return CheckResult{
			Name:    "Go Runtime",
			Status:  StatusFail,
			Message: "'go' command not found in PATH",
		}
	}
	raw := strings.TrimSpace(string(out))
	major, minor, ok := ParseGoVersion(raw)
	if !ok {
		return CheckResult{
			Name:    "Go Runtime",
			Status:  StatusFail,
			Message: fmt.Sprintf("unrecognized Go version: %s", raw),
		}
	}
	if major < 1 || (major == 1 && minor < 24) {
		return CheckResult{
			Name:    "Go Runtime",
			Status:  StatusFail,
			Message: fmt.Sprintf("incompatible version %d.%d: requires Go 1.24+ for the tool directive (installed: %s)", major, minor, raw),
		}
	}
	return CheckResult{
		Name:    "Go Runtime",
		Status:  StatusPass,
		Message: raw,
	}
}

// CheckToolchain verifies essential toolchain utilities.
func CheckToolchain() []CheckResult {
	var results []CheckResult
	tools := []struct {
		bin      string
		required bool
		purpose  string
	}{
		{"gofmt", true, "deterministic formatting (PostToolUse hook)"},
		{"git", true, "version control and pre-push hook"},
		{"gh", false, "creating Pull Requests via CLI"},
	}

	for _, t := range tools {
		path, err := exec.LookPath(t.bin)
		if err != nil {
			status := StatusWarn
			if t.required {
				status = StatusFail
			}
			results = append(results, CheckResult{
				Name:    fmt.Sprintf("Toolchain: %s", t.bin),
				Status:  status,
				Message: fmt.Sprintf("not found in PATH (%s)", t.purpose),
			})
		} else {
			results = append(results, CheckResult{
				Name:    fmt.Sprintf("Toolchain: %s", t.bin),
				Status:  StatusPass,
				Message: path,
			})
		}
	}
	return results
}

// CheckConfig verifies the existence and integrity of .pipeline-ai.json.
func CheckConfig(rootDir string) CheckResult {
	cfg, err := config.Load(rootDir)
	if err != nil {
		return CheckResult{
			Name:    "Configuration (.pipeline-ai.json)",
			Status:  StatusFail,
			Message: err.Error(),
		}
	}

	details := fmt.Sprintf("type=%s, %d protected paths, %d editor agents",
		cfg.ProjectType, len(cfg.ProtectedPaths), len(cfg.EditorAgents))
	if len(cfg.AgentPermissions) > 0 {
		ruleWord := "rules"
		if len(cfg.AgentPermissions) == 1 {
			ruleWord = "rule"
		}
		details += fmt.Sprintf(", %d agent RBAC %s", len(cfg.AgentPermissions), ruleWord)
	}
	if len(cfg.EnabledModules) > 0 {
		details += fmt.Sprintf(", %d enabled modules (%s)", len(cfg.EnabledModules), strings.Join(cfg.EnabledModules, ", "))
	}
	if cfg.IsRollbackRequired() {
		details += ", mandatory rollback policy"
	}
	return CheckResult{
		Name:    "Configuration (.pipeline-ai.json)",
		Status:  StatusPass,
		Message: details,
	}
}

// CheckGovernanceHardening verifies that governance configuration files are
// protected against RBAC self-modification when agent_permissions is configured.
func CheckGovernanceHardening(rootDir string) CheckResult {
	const name = "Governance Hardening"
	cfg, err := config.Load(rootDir)
	if err != nil {
		return CheckResult{
			Name:    name,
			Status:  StatusWarn,
			Message: fmt.Sprintf("skipped: unable to load %s (%v)", config.FileName, err),
		}
	}

	if len(cfg.AgentPermissions) == 0 {
		return CheckResult{
			Name:    name,
			Status:  StatusPass,
			Message: "agent_permissions not configured (no RBAC self-modification surface)",
		}
	}

	cfgPath := filepath.Join(cfg.Root(), config.FileName)
	if !cfg.IsImmutable(cfgPath) {
		return CheckResult{
			Name:    name,
			Status:  StatusWarn,
			Message: fmt.Sprintf("agent_permissions is configured, but %s is not protected by immutable_paths; add %q to immutable_paths to prevent RBAC self-modification", config.FileName, config.FileName),
		}
	}

	return CheckResult{
		Name:    name,
		Status:  StatusPass,
		Message: fmt.Sprintf("%s is protected by immutable_paths (%d immutable paths configured)", config.FileName, len(cfg.ImmutablePaths)),
	}
}

// CheckGit verifies the git repository and local hook installation.
func CheckGit(rootDir string) CheckResult {
	gitDir := filepath.Join(rootDir, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		return CheckResult{
			Name:    "Git & Hooks",
			Status:  StatusWarn,
			Message: ".git directory not found",
		}
	}

	if out, err := exec.Command("git", "-C", rootDir, "config", "--get", "core.hooksPath").Output(); err == nil {
		if hooksPath := strings.TrimSpace(string(out)); hooksPath != "" {
			resolvedHooksPath := hooksPath
			if !filepath.IsAbs(resolvedHooksPath) {
				resolvedHooksPath = filepath.Join(rootDir, resolvedHooksPath)
			}
			prePush := filepath.Join(resolvedHooksPath, "pre-push")
			if info, statErr := os.Stat(prePush); statErr == nil && !info.IsDir() {
				return CheckResult{
					Name:    "Git & Hooks",
					Status:  StatusPass,
					Message: fmt.Sprintf("git repository initialized and pre-push hook active via core.hooksPath (%s)", hooksPath),
				}
			}
			return CheckResult{
				Name:    "Git & Hooks",
				Status:  StatusWarn,
				Message: fmt.Sprintf("core.hooksPath configured (%s), but pre-push hook not found at %s", hooksPath, filepath.Join(hooksPath, "pre-push")),
			}
		}
	}

	gitHookPrePush := filepath.Join(gitDir, "hooks", "pre-push")
	if info, err := os.Stat(gitHookPrePush); err == nil && !info.IsDir() {
		return CheckResult{
			Name:    "Git & Hooks",
			Status:  StatusPass,
			Message: "git repository initialized and pre-push hook configured at .git/hooks/pre-push",
		}
	}

	githooksPrePush := filepath.Join(rootDir, ".githooks", "pre-push")
	if info, err := os.Stat(githooksPrePush); err == nil && !info.IsDir() {
		return CheckResult{
			Name:    "Git & Hooks",
			Status:  StatusWarn,
			Message: "pre-push hook found at .githooks/pre-push, but core.hooksPath is not active (run: git config core.hooksPath .githooks)",
		}
	}

	return CheckResult{
		Name:    "Git & Hooks",
		Status:  StatusWarn,
		Message: "pre-push hook not found in .git/hooks/pre-push or core.hooksPath",
	}
}

// CheckAgents verifies the integrity of the .agents directory.
func CheckAgents(rootDir string) CheckResult {
	agentsDir := filepath.Join(rootDir, ".agents")
	if _, err := os.Stat(agentsDir); os.IsNotExist(err) {
		return CheckResult{
			Name:    "Antigravity (.agents)",
			Status:  StatusWarn,
			Message: ".agents directory not found (run 'pipeline-ai sync' to install)",
		}
	}

	hooksFile := filepath.Join(agentsDir, "hooks.json")
	if _, err := os.Stat(hooksFile); os.IsNotExist(err) {
		return CheckResult{
			Name:    "Antigravity (.agents)",
			Status:  StatusWarn,
			Message: ".agents/hooks.json not found",
		}
	}

	skillsDir := filepath.Join(agentsDir, "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil || len(entries) == 0 {
		return CheckResult{
			Name:    "Antigravity (.agents)",
			Status:  StatusWarn,
			Message: ".agents/skills is empty or inaccessible",
		}
	}

	return CheckResult{
		Name:    "Antigravity (.agents)",
		Status:  StatusPass,
		Message: fmt.Sprintf(".agents/hooks.json present, %d skills installed", len(entries)),
	}
}

// Collect runs all doctor checks and returns the results and whether the environment passed.
func Collect(rootDir string) ([]CheckResult, bool) {
	var results []CheckResult
	results = append(results, CheckGo())
	results = append(results, CheckToolchain()...)
	results = append(results, CheckConfig(rootDir))
	results = append(results, CheckGovernanceHardening(rootDir))
	results = append(results, CheckGit(rootDir))
	results = append(results, CheckAgents(rootDir))

	hasFail := false
	for _, res := range results {
		if res.Status == StatusFail {
			hasFail = true
		}
	}
	return results, !hasFail
}

// Run executes all doctor checks and prints the report to stdout.
// Returns 0 if all checks pass (or only warn), and 1 if there are critical failures.
func Run(rootDir string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stdout, "=== pipeline-ai doctor ===")
	fmt.Fprintln(stdout)

	results, ok := Collect(rootDir)
	for _, res := range results {
		var icon string
		switch res.Status {
		case StatusPass:
			icon = "✓"
		case StatusWarn:
			icon = "!"
		case StatusFail:
			icon = "✗"
		}
		fmt.Fprintf(stdout, " [%s] %-32s : %s\n", icon, res.Name, res.Message)
	}

	fmt.Fprintln(stdout)
	if !ok {
		fmt.Fprintln(stdout, "Result: One or more critical checks failed.")
		return 1
	}
	fmt.Fprintln(stdout, "Result: Environment validated successfully!")
	return 0
}

// RunJSON executes all doctor checks and writes the structured diagnostic as JSON to stdout.
// Returns 0 if passed (or warnings only), and 1 if there are critical failures.
func RunJSON(rootDir string, stdout io.Writer) int {
	results, ok := Collect(rootDir)
	rep := Report{
		OK:      ok,
		Results: results,
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return 1
	}
	if !ok {
		return 1
	}
	return 0
}
