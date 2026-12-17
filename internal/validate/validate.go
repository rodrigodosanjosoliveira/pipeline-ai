// Package validate validates delivery reports and git diff compliance.
package validate

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/report"
)

const (
	ExitOK       = 0
	ExitFail     = 1
	ExitBadUsage = 2
)

// Run executes delivery report validation and writes human-readable output.
func Run(reportPath, baseRef string, noGit bool, stdout, stderr io.Writer) int {
	absReport, err := filepath.Abs(reportPath)
	if err != nil {
		fmt.Fprintf(stderr, "invalid path: %v\n", err)
		return ExitBadUsage
	}

	content, err := os.ReadFile(absReport)
	if err != nil {
		fmt.Fprintf(stderr, "failed to read report: %v\n", err)
		return ExitBadUsage
	}

	cfg, err := config.Load(filepath.Dir(absReport))
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return ExitBadUsage
	}

	r, err := report.Parse(string(content))
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return ExitFail
	}

	findings := r.ValidateWithConfig(cfg)
	findings = append(findings, checkIndex(cfg, r)...)

	if !noGit {
		if baseRef == "" {
			baseRef = cfg.BaseRef
		}
		findings = append(findings, checkSecuritySurface(cfg, r, baseRef)...)
	}

	return printResult(stdout, filepath.Base(absReport), findings)
}

// ValidationResult represents the structured validation result for JSON serialization.
type ValidationResult struct {
	Status   string           `json:"status"`
	OK       bool             `json:"ok"`
	Report   string           `json:"report"`
	Errors   int              `json:"errors"`
	Warnings int              `json:"warnings"`
	Findings []report.Finding `json:"findings"`
}

// RunJSON executes validation and writes the structured result as JSON to stdout.
func RunJSON(reportPath, baseRef string, noGit bool, stdout, stderr io.Writer) int {
	absReport, err := filepath.Abs(reportPath)
	if err != nil {
		fmt.Fprintf(stderr, "invalid path: %v\n", err)
		return ExitBadUsage
	}

	content, err := os.ReadFile(absReport)
	if err != nil {
		fmt.Fprintf(stderr, "failed to read report: %v\n", err)
		return ExitBadUsage
	}

	cfg, err := config.Load(filepath.Dir(absReport))
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return ExitBadUsage
	}

	r, err := report.Parse(string(content))
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return ExitFail
	}

	findings := r.ValidateWithConfig(cfg)
	findings = append(findings, checkIndex(cfg, r)...)

	if !noGit {
		if baseRef == "" {
			baseRef = cfg.BaseRef
		}
		findings = append(findings, checkSecuritySurface(cfg, r, baseRef)...)
	}

	var nErrors, nWarnings int
	for _, f := range findings {
		switch f.Level {
		case "ERROR", "ERRO":
			nErrors++
		case "WARNING", "AVISO":
			nWarnings++
		}
	}

	status := "PASS"
	ok := true
	if nErrors > 0 {
		status = "FAIL"
		ok = false
	}
	if findings == nil {
		findings = []report.Finding{}
	}

	res := ValidationResult{
		Status:   status,
		OK:       ok,
		Report:   filepath.Base(absReport),
		Errors:   nErrors,
		Warnings: nWarnings,
		Findings: findings,
	}

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(stderr, "failed to encode JSON: %v\n", err)
		return ExitBadUsage
	}

	if ok {
		return ExitOK
	}
	return ExitFail
}

func checkIndex(cfg *config.Config, r *report.Report) []report.Finding {
	if cfg != nil && !cfg.IsIndexRequired() {
		return nil
	}
	id := strings.TrimSpace(r.Front["delivery_id"])
	if id == "" {
		return nil
	}

	indexPath := filepath.Join(cfg.Root(), filepath.FromSlash(cfg.IndexFile))
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return []report.Finding{{
			Level:   "ERROR",
			Message: fmt.Sprintf("index not found at %s: %v", cfg.IndexFile, err),
		}}
	}
	if !strings.Contains(string(data), id) {
		return []report.Finding{{
			Level:   "ERROR",
			Message: fmt.Sprintf("delivery %s is not registered in %s", id, cfg.IndexFile),
		}}
	}
	return nil
}

func checkSecuritySurface(cfg *config.Config, r *report.Report, baseRef string) []report.Finding {
	changed, err := changedFiles(cfg.Root(), baseRef)
	if err != nil {
		return []report.Finding{{
			Level:   "ERROR",
			Message: fmt.Sprintf("could not compute diff against %s (%v); use --no-git to skip git checks", baseRef, err),
		}}
	}

	var touched []string
	for _, f := range changed {
		if cfg.IsSecuritySurface(f) {
			touched = append(touched, f)
		}
	}
	if len(touched) == 0 {
		return nil
	}
	if r.Flag("require_security") {
		return nil
	}

	return []report.Finding{{
		Level: "ERROR",
		Message: fmt.Sprintf(
			"diff touches security surface (%s) but require_security is disabled; enable the flag and fill in the Security section",
			strings.Join(touched, ", "),
		),
	}}
}

func changedFiles(root, baseRef string) ([]string, error) {
	commands := [][]string{
		{"diff", "--name-only", baseRef + "...HEAD"},
		{"diff", "--name-only", "HEAD"},
		{"diff", "--cached", "--name-only"},
		{"ls-files", "--others", "--exclude-standard"},
	}

	seen := make(map[string]bool)
	var files []string

	for _, args := range commands {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !seen[line] {
				seen[line] = true
				files = append(files, line)
			}
		}
	}
	return files, nil
}

func printResult(stdout io.Writer, name string, findings []report.Finding) int {
	var errors, warnings int
	for _, f := range findings {
		switch f.Level {
		case "ERROR", "ERRO":
			errors++
		default:
			warnings++
		}
	}

	fmt.Fprintf(stdout, "pipeline-validate: %s\n", name)
	if len(findings) == 0 {
		fmt.Fprintln(stdout, "PASSED: no issues found.")
		return ExitOK
	}

	for _, f := range findings {
		fmt.Fprintf(stdout, "  %s\n", f)
	}
	fmt.Fprintf(stdout, "\n%d error(s), %d warning(s)\n", errors, warnings)

	if errors > 0 {
		fmt.Fprintln(stdout, "FAILED")
		return ExitFail
	}
	fmt.Fprintln(stdout, "PASSED with warnings")
	return ExitOK
}
