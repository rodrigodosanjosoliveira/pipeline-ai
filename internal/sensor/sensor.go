// Package sensor runs quality sensor suites (fmt, vet, test, and optional vuln) with structured output and a safeguard against false positives.
package sensor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

// DefaultMaxOutputBytes defines the default byte limit per sensor output (8 KB).
const DefaultMaxOutputBytes = 8192

// Options configures output limits and verbosity for sensor execution.
type Options struct {
	MaxOutputBytes int    `json:"max_output_bytes,omitempty"`
	VerboseOutput  bool   `json:"verbose_output,omitempty"`
	IncludeVuln    bool   `json:"include_vuln,omitempty"`
	VulnBinary     string `json:"-"`
}

// SensorStatus represents the execution status of a sensor.
type SensorStatus string

const (
	StatusPass SensorStatus = "PASS"
	StatusFail SensorStatus = "FAIL"
	StatusSkip SensorStatus = "SKIP"
)

// CheckResult describes the execution result of an individual sensor.
type CheckResult struct {
	Name         string       `json:"name"`
	Status       SensorStatus `json:"status"`
	Message      string       `json:"message"`
	Output       string       `json:"output,omitempty"`
	Truncated    bool         `json:"truncated,omitempty"`
	TotalBytes   int          `json:"total_bytes,omitempty"`
	OmittedBytes int          `json:"omitted_bytes,omitempty"`
	FailedTests  []string     `json:"failed_tests,omitempty"`
}

// Result represents the consolidated, structured result of all sensors.
type Result struct {
	Overall  SensorStatus  `json:"overall"`
	OK       bool          `json:"ok"`
	TestsRun int           `json:"tests_run"`
	Sensors  []CheckResult `json:"sensors"`
	Message  string        `json:"message,omitempty"`
}

func findBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	candidates := []string{
		filepath.Join("/usr/local/go/bin", name),
		filepath.Join("/usr/bin", name),
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, "go", "bin", name))
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return name
}

func resolveVulnBinary(override string) (string, bool) {
	if trimmed := strings.TrimSpace(override); trimmed != "" {
		if fi, err := os.Stat(trimmed); err == nil && !fi.IsDir() {
			return trimmed, true
		}
		if p, err := exec.LookPath(trimmed); err == nil {
			return p, true
		}
		return "", false
	}

	if p, err := exec.LookPath("govulncheck"); err == nil {
		return p, true
	}

	var candidates []string
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, "go", "bin", "govulncheck"))
	}
	candidates = append(candidates, filepath.Join("/usr/local/go/bin", "govulncheck"))

	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c, true
		}
	}
	return "", false
}

// BoundOutput limits output size in bytes while ensuring a safe cut on UTF-8 rune boundaries.
func BoundOutput(raw string, maxBytes int) (bounded string, truncated bool, totalBytes int, omittedBytes int) {
	totalBytes = len(raw)
	if maxBytes <= 0 {
		maxBytes = DefaultMaxOutputBytes
	}
	if totalBytes <= maxBytes {
		return raw, false, totalBytes, 0
	}

	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(raw[cut]) {
		cut--
	}
	return raw[:cut], true, totalBytes, totalBytes - cut
}

// BoundTestOutput extracts failing test names, filters out passing test blocks (when !verbose),
// and limits the byte size while preserving valid UTF-8 boundaries.
func BoundTestOutput(raw string, maxBytes int, verbose bool) (bounded string, failedTests []string, truncated bool, totalBytes int, omittedBytes int) {
	totalBytes = len(raw)
	if maxBytes <= 0 {
		maxBytes = DefaultMaxOutputBytes
	}

	lines := strings.Split(raw, "\n")
	seenFail := make(map[string]bool)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--- FAIL: ") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "--- FAIL: "))
			name := rest
			if idx := strings.IndexAny(rest, " ("); idx >= 0 {
				name = rest[:idx]
			}
			if name != "" && !seenFail[name] {
				seenFail[name] = true
				failedTests = append(failedTests, name)
			}
		}
	}

	candidate := raw
	if !verbose && totalBytes > 0 {
		var kept []string
		var block []string
		inBlock := false

		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "=== RUN ") {
				if inBlock && len(block) > 0 {
					kept = append(kept, block...)
				}
				block = []string{line}
				inBlock = true
				continue
			}
			if strings.HasPrefix(trimmed, "=== PAUSE ") || strings.HasPrefix(trimmed, "=== CONT ") {
				continue
			}
			if inBlock {
				block = append(block, line)
				if strings.HasPrefix(trimmed, "--- PASS:") || strings.HasPrefix(trimmed, "--- SKIP:") {
					block = nil
					inBlock = false
				} else if strings.HasPrefix(trimmed, "--- FAIL:") {
					kept = append(kept, block...)
					block = nil
					inBlock = false
				}
				continue
			}
			if trimmed == "PASS" {
				continue
			}
			kept = append(kept, line)
		}
		if inBlock && len(block) > 0 {
			kept = append(kept, block...)
		}
		candidate = strings.Join(kept, "\n")
	}

	if len(candidate) > maxBytes {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(candidate[cut]) {
			cut--
		}
		bounded = candidate[:cut]
	} else {
		bounded = candidate
	}

	if len(bounded) < totalBytes {
		truncated = true
		omittedBytes = totalBytes - len(bounded)
	}
	return bounded, failedTests, truncated, totalBytes, omittedBytes
}

// Run executes the quality sensors in the specified directory with default options.
func Run(dir string) (*Result, error) {
	return RunWithOptions(dir, Options{MaxOutputBytes: DefaultMaxOutputBytes})
}

// RunWithOptions executes the quality sensors in the specified directory using the provided Options.
func RunWithOptions(dir string, opts Options) (*Result, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	cfg, _ := config.Load(absDir)
	var cmdEnv []string
	if cfg != nil && cfg.ProjectType == "desktop" {
		cmdEnv = append(os.Environ(), "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64")
	}

	var checks []CheckResult
	overallOK := true

	// 1. FMT sensor: gofmt -l .
	gofmtBin := findBinary("gofmt")
	fmtCmd := exec.Command(gofmtBin, "-l", ".")
	fmtCmd.Dir = absDir
	fmtOut, fmtErr := fmtCmd.CombinedOutput()
	trimmedFmt := strings.TrimSpace(string(fmtOut))

	var fmtCheck CheckResult
	fmtCheck.Name = "fmt"
	if fmtErr != nil || len(trimmedFmt) > 0 {
		fmtCheck.Status = StatusFail
		overallOK = false
		if fmtErr != nil && len(trimmedFmt) == 0 {
			fmtCheck.Message = fmt.Sprintf("Failed to run gofmt: %v", fmtErr)
		} else {
			lines := strings.Split(trimmedFmt, "\n")
			fmtCheck.Message = fmt.Sprintf("Unformatted files (%d): %s", len(lines), strings.Join(lines, ", "))
			fmtCheck.Output, fmtCheck.Truncated, fmtCheck.TotalBytes, fmtCheck.OmittedBytes = BoundOutput(trimmedFmt, opts.MaxOutputBytes)
		}
	} else {
		fmtCheck.Status = StatusPass
		fmtCheck.Message = "All files are properly formatted according to gofmt."
	}
	checks = append(checks, fmtCheck)

	// 2. VET sensor: go vet ./...
	goBin := findBinary("go")
	vetCmd := exec.Command(goBin, "vet", "./...")
	vetCmd.Dir = absDir
	if cmdEnv != nil {
		vetCmd.Env = cmdEnv
	}
	vetOut, vetErr := vetCmd.CombinedOutput()
	trimmedVet := strings.TrimSpace(string(vetOut))

	var vetCheck CheckResult
	vetCheck.Name = "vet"
	if vetErr != nil {
		vetCheck.Status = StatusFail
		vetCheck.Message = "go vet reported static analysis issues."
		vetCheck.Output, vetCheck.Truncated, vetCheck.TotalBytes, vetCheck.OmittedBytes = BoundOutput(trimmedVet, opts.MaxOutputBytes)
		overallOK = false
	} else {
		vetCheck.Status = StatusPass
		vetCheck.Message = "go vet passed with no warnings or errors."
	}
	checks = append(checks, vetCheck)

	// 3. TEST sensor: go test -v ./...
	testCmd := exec.Command(goBin, "test", "-v", "./...")
	testCmd.Dir = absDir
	if cmdEnv != nil {
		testCmd.Env = cmdEnv
	}
	testOut, testErr := testCmd.CombinedOutput()
	testStr := string(testOut)

	var testsRun, testsPass, testsFail, testsSkip int
	for _, line := range strings.Split(testStr, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--- PASS:") {
			testsRun++
			testsPass++
		} else if strings.HasPrefix(trimmed, "--- FAIL:") {
			testsRun++
			testsFail++
		} else if strings.HasPrefix(trimmed, "--- SKIP:") {
			testsRun++
			testsSkip++
		}
	}

	var testCheck CheckResult
	testCheck.Name = "test"
	trimmedTest := strings.TrimSpace(testStr)
	testCheck.Output, testCheck.FailedTests, testCheck.Truncated, testCheck.TotalBytes, testCheck.OmittedBytes = BoundTestOutput(trimmedTest, opts.MaxOutputBytes, opts.VerboseOutput)

	// False-positive safeguard: zero tests executed fails the check
	if testsRun == 0 {
		testCheck.Status = StatusFail
		testCheck.Message = "Safeguard triggered: zero tests executed (false positive prevented / no tests run)."
		overallOK = false
	} else if testErr != nil || testsFail > 0 {
		testCheck.Status = StatusFail
		testCheck.Message = fmt.Sprintf("Tests failed (%d failed, %d skipped, %d passed out of %d total).", testsFail, testsSkip, testsPass, testsRun)
		overallOK = false
	} else {
		testCheck.Status = StatusPass
		testCheck.Message = fmt.Sprintf("All tests passed (%d tests run, %d skipped).", testsRun, testsSkip)
	}
	checks = append(checks, testCheck)

	// 4. VULN sensor (optional): govulncheck ./...
	if opts.IncludeVuln {
		vulnBin, found := resolveVulnBinary(opts.VulnBinary)
		if !found {
			checks = append(checks, CheckResult{
				Name:    "vuln",
				Status:  StatusSkip,
				Message: "govulncheck is not installed (install with: go install golang.org/x/vuln/cmd/govulncheck@latest)",
			})
		} else {
			vulnCmd := exec.Command(vulnBin, "./...")
			vulnCmd.Dir = absDir
			if cmdEnv != nil {
				vulnCmd.Env = cmdEnv
			}
			vulnOut, vulnErr := vulnCmd.CombinedOutput()
			trimmedVuln := strings.TrimSpace(string(vulnOut))

			vulnCheck := CheckResult{
				Name: "vuln",
			}
			vulnCheck.Output, vulnCheck.Truncated, vulnCheck.TotalBytes, vulnCheck.OmittedBytes = BoundOutput(trimmedVuln, opts.MaxOutputBytes)
			if vulnErr != nil {
				vulnCheck.Status = StatusFail
				vulnCheck.Message = "govulncheck detected vulnerabilities or encountered an error."
				overallOK = false
			} else {
				vulnCheck.Status = StatusPass
				vulnCheck.Message = "govulncheck passed: no invoked vulnerabilities detected."
			}
			checks = append(checks, vulnCheck)
		}
	}

	var overallStatus SensorStatus = StatusPass
	var message string
	if !overallOK {
		overallStatus = StatusFail
		if testsRun == 0 {
			message = "Safeguard triggered: zero tests executed (false positive prevented)."
		} else {
			message = "One or more quality sensors failed."
		}
	} else {
		message = fmt.Sprintf("All sensors passed (%d tests run).", testsRun)
	}

	return &Result{
		Overall:  overallStatus,
		OK:       overallOK,
		TestsRun: testsRun,
		Sensors:  checks,
		Message:  message,
	}, nil
}
