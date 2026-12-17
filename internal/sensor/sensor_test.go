package sensor

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writeFile failed: %v", err)
	}
}

func TestRunSensors_Success(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "go.mod"), "module testmod\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "calc.go"), "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	writeFile(t, filepath.Join(dir, "calc_test.go"), "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"incorrect sum\")\n\t}\n}\n")

	res, err := Run(dir)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned result is nil")
	}

	if res.Overall != StatusPass {
		t.Errorf("res.Overall = %q, want %q", res.Overall, StatusPass)
	}
	if !res.OK {
		t.Errorf("res.OK = false, want true")
	}
	if res.TestsRun < 1 {
		t.Errorf("res.TestsRun = %d, want >= 1", res.TestsRun)
	}
}

func TestRunSensors_ZeroTestsNegativeCheck(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "go.mod"), "module testmod\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "service.go"), "package service\n\nfunc DoSomething() string {\n\treturn \"done\"\n}\n")

	res, err := Run(dir)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned result is nil")
	}

	if res.Overall != StatusFail {
		t.Errorf("res.Overall = %q, want %q (negative self-check must fail when zero tests are executed)", res.Overall, StatusFail)
	}
	if res.OK {
		t.Errorf("res.OK = true, want false when zero tests are executed")
	}

	// Verify that the result or sensor messages explicitly mention zero tests / false positive prevented
	allMessages := strings.ToLower(res.Message)
	for _, s := range res.Sensors {
		allMessages += " " + strings.ToLower(s.Name) + " " + strings.ToLower(s.Message) + " " + strings.ToLower(s.Output)
	}

	hasWarning := strings.Contains(allMessages, "zero") ||
		strings.Contains(allMessages, "no test") ||
		strings.Contains(allMessages, "false positive") ||
		strings.Contains(allMessages, "safeguard")

	if !hasWarning {
		t.Errorf("error message did not mention zero tests / false positive prevented: %s", allMessages)
	}
}

func TestRunSensors_FmtFailure(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "go.mod"), "module testmod\n\ngo 1.24\n")
	// Unformatted code (extra spaces)
	writeFile(t, filepath.Join(dir, "bad_fmt.go"), "package   bad\n\nfunc  Bad( )  string   {\nreturn \"bad\"\n}\n")
	writeFile(t, filepath.Join(dir, "bad_fmt_test.go"), "package bad\n\nimport \"testing\"\n\nfunc TestBad(t *testing.T) {}\n")

	res, err := Run(dir)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned result is nil")
	}

	if res.Overall != StatusFail {
		t.Errorf("res.Overall = %q, want %q for unformatted code", res.Overall, StatusFail)
	}
	if res.OK {
		t.Errorf("res.OK = true, want false for gofmt failure")
	}

	foundFmtFail := false
	for _, s := range res.Sensors {
		if strings.Contains(strings.ToLower(s.Name), "fmt") && s.Status == StatusFail {
			foundFmtFail = true
			break
		}
	}
	if !foundFmtFail {
		t.Errorf("no 'fmt' sensor reported failure (sensors: %+v)", res.Sensors)
	}
}

func TestRunSensors_VetFailure(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "go.mod"), "module testmod\n\ngo 1.24\n")
	// Code with a go vet error (mismatched Printf format)
	writeFile(t, filepath.Join(dir, "bad_vet.go"), "package bad\n\nimport \"fmt\"\n\nfunc PrintWrong() {\n\tfmt.Printf(\"%d\", \"not an int\")\n}\n")
	writeFile(t, filepath.Join(dir, "bad_vet_test.go"), "package bad\n\nimport \"testing\"\n\nfunc TestPrintWrong(t *testing.T) {}\n")

	res, err := Run(dir)
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned result is nil")
	}

	if res.Overall != StatusFail {
		t.Errorf("res.Overall = %q, want %q for code with go vet error", res.Overall, StatusFail)
	}
	if res.OK {
		t.Errorf("res.OK = true, want false for go vet failure")
	}

	foundVetFail := false
	for _, s := range res.Sensors {
		if strings.Contains(strings.ToLower(s.Name), "vet") && s.Status == StatusFail {
			foundVetFail = true
			break
		}
	}
	if !foundVetFail {
		t.Errorf("no 'vet' sensor reported failure (sensors: %+v)", res.Sensors)
	}
}

func TestRunSensors_DesktopEnvironment(t *testing.T) {
	tests := []struct {
		name             string
		projectType      string
		expectDesktopEnv bool
	}{
		{
			name:             "desktop project injects CGO_ENABLED=0 GOOS=windows GOARCH=amd64",
			projectType:      "desktop",
			expectDesktopEnv: true,
		},
		{
			name:             "api project keeps system default environment",
			projectType:      "api",
			expectDesktopEnv: false,
		},
		{
			name:             "cli project keeps system default environment",
			projectType:      "cli",
			expectDesktopEnv: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			// 1. Configuration file .pipeline-ai.json
			cfgContent := fmt.Sprintf(`{
  "version": 1,
  "project_type": %q,
  "protected_paths": ["internal/"]
}
`, tc.projectType)
			writeFile(t, filepath.Join(dir, ".pipeline-ai.json"), cfgContent)

			// 2. Valid Go files with a test verifying no CGO / build environment variables
			writeFile(t, filepath.Join(dir, "go.mod"), "module desktopmod\n\ngo 1.24\n")
			writeFile(t, filepath.Join(dir, "app.go"), "package desktopmod\n\nfunc AppName() string {\n\treturn \"demo\"\n}\n")
			writeFile(t, filepath.Join(dir, "app_test.go"), `package desktopmod

import (
	"os"
	"testing"
)

func TestApp(t *testing.T) {
	if AppName() != "demo" {
		t.Fatal("invalid AppName")
	}
	if os.Getenv("CGO_ENABLED") == "1" {
		t.Fatal("CGO must not be enabled in desktop projects")
	}
}
`)

			// 3. Mock Go toolchain wrapper to inspect calls and injected env vars
			binDir := t.TempDir()
			logFile := filepath.Join(binDir, "calls.log")

			goScript := fmt.Sprintf(`#!/bin/sh
echo "CMD=$1|GOOS=$GOOS|GOARCH=$GOARCH|CGO_ENABLED=$CGO_ENABLED" >> %q
if [ "$1" = "test" ]; then
  echo "=== RUN   TestApp"
  echo "--- PASS: TestApp (0.00s)"
  echo "PASS"
  exit 0
fi
exit 0
`, logFile)

			gofmtScript := `#!/bin/sh
exit 0
`
			goBinPath := filepath.Join(binDir, "go")
			if err := os.WriteFile(goBinPath, []byte(goScript), 0o755); err != nil {
				t.Fatalf("failed to create go mock: %v", err)
			}
			gofmtBinPath := filepath.Join(binDir, "gofmt")
			if err := os.WriteFile(gofmtBinPath, []byte(gofmtScript), 0o755); err != nil {
				t.Fatalf("failed to create gofmt mock: %v", err)
			}

			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			res, err := Run(dir)
			if err != nil {
				t.Fatalf("Run returned unexpected error: %v", err)
			}
			if res == nil {
				t.Fatal("res is nil")
			}
			if !res.OK {
				t.Fatalf("expected res.OK=true, got false: %s", res.Message)
			}

			// 4. Parse the recorded call log
			logData, err := os.ReadFile(logFile)
			if err != nil {
				t.Fatalf("failed to read call log: %v", err)
			}
			logLines := strings.Split(strings.TrimSpace(string(logData)), "\n")

			type cmdEnv struct {
				cmd        string
				goos       string
				goarch     string
				cgoEnabled string
			}
			recorded := make(map[string]cmdEnv)

			for _, line := range logLines {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				parts := strings.Split(line, "|")
				var entry cmdEnv
				for _, part := range parts {
					kv := strings.SplitN(part, "=", 2)
					if len(kv) != 2 {
						continue
					}
					switch kv[0] {
					case "CMD":
						entry.cmd = kv[1]
					case "GOOS":
						entry.goos = kv[1]
					case "GOARCH":
						entry.goarch = kv[1]
					case "CGO_ENABLED":
						entry.cgoEnabled = kv[1]
					}
				}
				if entry.cmd != "" {
					recorded[entry.cmd] = entry
				}
			}

			for _, requiredCmd := range []string{"vet", "test"} {
				entry, ok := recorded[requiredCmd]
				if !ok {
					t.Fatalf("command %s was not executed (recorded calls: %v)", requiredCmd, logLines)
				}

				if tc.expectDesktopEnv {
					if entry.goos != "windows" {
						t.Errorf("command %s: want GOOS=\"windows\", got %q", requiredCmd, entry.goos)
					}
					if entry.goarch != "amd64" {
						t.Errorf("command %s: want GOARCH=\"amd64\", got %q", requiredCmd, entry.goarch)
					}
					if entry.cgoEnabled != "0" {
						t.Errorf("command %s: want CGO_ENABLED=\"0\", got %q", requiredCmd, entry.cgoEnabled)
					}
				} else {
					if entry.goos == "windows" {
						t.Errorf("command %s: should not set GOOS=windows for %s project", requiredCmd, tc.projectType)
					}
					if entry.cgoEnabled == "0" {
						t.Errorf("command %s: should not force CGO_ENABLED=0 for %s project", requiredCmd, tc.projectType)
					}
				}
			}
		})
	}
}

func TestBoundOutput(t *testing.T) {
	tests := []struct {
		name             string
		raw              string
		maxBytes         int
		wantTruncated    bool
		wantTotalBytes   int
		wantOmittedMin   int
		wantContains     string
		checkValidUTF8   bool
		expectUnmodified bool
	}{
		{
			name:             "text smaller than maxBytes is not truncated",
			raw:              "line 1\nline 2\nline 3",
			maxBytes:         256,
			wantTruncated:    false,
			wantTotalBytes:   len("line 1\nline 2\nline 3"),
			wantOmittedMin:   0,
			expectUnmodified: true,
			checkValidUTF8:   true,
		},
		{
			name:           "text larger than maxBytes truncates and reports metadata",
			raw:            strings.Repeat("long log line for truncation test output\n", 40),
			maxBytes:       120,
			wantTruncated:  true,
			wantTotalBytes: len(strings.Repeat("long log line for truncation test output\n", 40)),
			wantOmittedMin: 1,
			checkValidUTF8: true,
		},
		{
			name:           "preserves valid UTF-8 when cut lands inside a multibyte character",
			raw:            strings.Repeat("café naïve 🚀 ", 30),
			maxBytes:       55, // lands on an arbitrary boundary across 2-byte and 4-byte characters ("é", "ï", "🚀")
			wantTruncated:  true,
			wantTotalBytes: len(strings.Repeat("café naïve 🚀 ", 30)),
			wantOmittedMin: 1,
			checkValidUTF8: true,
		},
		{
			name:             "zero or negative maxBytes uses DefaultMaxOutputBytes",
			raw:              "short",
			maxBytes:         0,
			wantTruncated:    false,
			wantTotalBytes:   5,
			wantOmittedMin:   0,
			expectUnmodified: true,
			checkValidUTF8:   true,
		},
	}

	if DefaultMaxOutputBytes != 8192 {
		t.Errorf("DefaultMaxOutputBytes = %d, want 8192", DefaultMaxOutputBytes)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bounded, truncated, totalBytes, omittedBytes := BoundOutput(tt.raw, tt.maxBytes)
			if truncated != tt.wantTruncated {
				t.Errorf("truncated = %v, want %v", truncated, tt.wantTruncated)
			}
			if totalBytes != tt.wantTotalBytes {
				t.Errorf("totalBytes = %d, want %d", totalBytes, tt.wantTotalBytes)
			}
			if tt.wantTruncated {
				if omittedBytes < tt.wantOmittedMin {
					t.Errorf("omittedBytes = %d, want >= %d", omittedBytes, tt.wantOmittedMin)
				}
			} else if omittedBytes != 0 {
				t.Errorf("omittedBytes = %d, want 0 when not truncated", omittedBytes)
			}
			if tt.expectUnmodified && bounded != tt.raw {
				t.Errorf("bounded = %q, want %q", bounded, tt.raw)
			}
			if tt.checkValidUTF8 && !utf8.ValidString(bounded) {
				t.Errorf("bounded contains invalid UTF-8: %q", bounded)
			}
		})
	}
}

func TestBoundTestOutput(t *testing.T) {
	// Build output with 50 passing tests
	var passBuilder strings.Builder
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&passBuilder, "=== RUN   TestCase%02d\n", i)
		fmt.Fprintf(&passBuilder, "--- PASS: TestCase%02d (0.00s)\n", i)
	}
	passBuilder.WriteString("PASS\n")
	passBuilder.WriteString("ok  \tpkg\t0.1s\n")
	fiftyPassingRaw := passBuilder.String()

	// Build mixed output with several PASS and 2 FAIL (TestAlpha and TestBeta)
	var mixedBuilder strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&mixedBuilder, "=== RUN   TestPass%02d\n", i)
		fmt.Fprintf(&mixedBuilder, "--- PASS: TestPass%02d (0.00s)\n", i)
	}
	mixedBuilder.WriteString("=== RUN   TestAlpha\n")
	mixedBuilder.WriteString("    alpha_test.go:15: detailed error in TestAlpha\n")
	mixedBuilder.WriteString("--- FAIL: TestAlpha (0.01s)\n")
	for i := 11; i <= 20; i++ {
		fmt.Fprintf(&mixedBuilder, "=== RUN   TestPass%02d\n", i)
		fmt.Fprintf(&mixedBuilder, "--- PASS: TestPass%02d (0.00s)\n", i)
	}
	mixedBuilder.WriteString("=== RUN   TestBeta\n")
	mixedBuilder.WriteString("    beta_test.go:42: detailed error in TestBeta\n")
	mixedBuilder.WriteString("--- FAIL: TestBeta (0.02s)\n")
	mixedBuilder.WriteString("FAIL\n")
	mixedBuilder.WriteString("FAIL\tpkg\t0.15s\n")
	mixedRaw := mixedBuilder.String()

	tests := []struct {
		name               string
		raw                string
		maxBytes           int
		verbose            bool
		wantFailedTests    []string
		wantTruncated      bool
		wantContains       []string
		wantNotContains    []string
		wantMaxBoundedSize int
	}{
		{
			name:            "50 passing tests with verbose=false filters RUN and PASS and keeps ok summary",
			raw:             fiftyPassingRaw,
			maxBytes:        8192,
			verbose:         false,
			wantFailedTests: nil,
			wantTruncated:   true,
			wantContains:    []string{"ok  \tpkg\t0.1s"},
			wantNotContains: []string{"=== RUN   TestCase01", "--- PASS: TestCase01"},
		},
		{
			name:            "mixed output with verbose=false preserves TestAlpha and TestBeta failure blocks and omits PASS",
			raw:             mixedRaw,
			maxBytes:        8192,
			verbose:         false,
			wantFailedTests: []string{"TestAlpha", "TestBeta"},
			wantTruncated:   true,
			wantContains: []string{
				"--- FAIL: TestAlpha",
				"alpha_test.go:15: detailed error in TestAlpha",
				"--- FAIL: TestBeta",
				"beta_test.go:42: detailed error in TestBeta",
				"FAIL\tpkg\t0.15s",
			},
			wantNotContains: []string{
				"--- PASS: TestPass01",
				"--- PASS: TestPass15",
			},
		},
		{
			name:            "verbose=true preserves PASS lines up to maxBytes",
			raw:             fiftyPassingRaw,
			maxBytes:        300,
			verbose:         true,
			wantFailedTests: nil,
			wantTruncated:   true,
			wantContains:    []string{"--- PASS: TestCase01"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bounded, failedTests, truncated, totalBytes, omittedBytes := BoundTestOutput(tt.raw, tt.maxBytes, tt.verbose)

			if !utf8.ValidString(bounded) {
				t.Errorf("bounded is not valid UTF-8")
			}
			if totalBytes != len(tt.raw) {
				t.Errorf("totalBytes = %d, want %d", totalBytes, len(tt.raw))
			}
			if truncated != tt.wantTruncated {
				t.Errorf("truncated = %v, want %v", truncated, tt.wantTruncated)
			}
			if tt.wantTruncated && omittedBytes <= 0 {
				t.Errorf("omittedBytes = %d, want > 0 when truncated=true", omittedBytes)
			}
			if len(tt.wantFailedTests) == 0 {
				if len(failedTests) != 0 {
					t.Errorf("failedTests = %v, want empty", failedTests)
				}
			} else if !reflect.DeepEqual(failedTests, tt.wantFailedTests) {
				t.Errorf("failedTests = %v, want %v", failedTests, tt.wantFailedTests)
			}

			for _, sub := range tt.wantContains {
				if !strings.Contains(bounded, sub) {
					t.Errorf("bounded does not contain %q; output:\n%s", sub, bounded)
				}
			}
			for _, notSub := range tt.wantNotContains {
				if strings.Contains(bounded, notSub) {
					t.Errorf("bounded should not contain %q; output:\n%s", notSub, bounded)
				}
			}
		})
	}
}

func TestRunWithOptions_BoundedAndFailedTests(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "go.mod"), "module boundedtestmod\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "svc.go"), "package svc\n\nfunc Value() int {\n\treturn 42\n}\n")

	var testSrc strings.Builder
	testSrc.WriteString("package svc\n\nimport (\n\t\"strings\"\n\t\"testing\"\n)\n\n")
	for i := 1; i <= 15; i++ {
		fmt.Fprintf(&testSrc, "func TestPass%02d(t *testing.T) {\n\tif Value() != 42 {\n\t\tt.Fatal(\"err\")\n\t}\n}\n\n", i)
	}
	testSrc.WriteString("func TestBrokenHeavy(t *testing.T) {\n")
	testSrc.WriteString("\tt.Log(strings.Repeat(\"extensive failure detail 🚀 \", 40))\n")
	testSrc.WriteString("\tt.Fatal(\"critical failure in TestBrokenHeavy\")\n")
	testSrc.WriteString("}\n")

	writeFile(t, filepath.Join(dir, "svc_test.go"), testSrc.String())

	res, err := RunWithOptions(dir, Options{
		MaxOutputBytes: 256,
		VerboseOutput:  false,
	})
	if err != nil {
		t.Fatalf("RunWithOptions returned unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("returned result is nil")
	}
	if res.Overall != StatusFail || res.OK {
		t.Errorf("res.Overall = %q, res.OK = %v, want FAIL/false", res.Overall, res.OK)
	}
	if res.TestsRun != 16 {
		t.Errorf("res.TestsRun = %d, want 16", res.TestsRun)
	}

	var testSensor *CheckResult
	for i := range res.Sensors {
		if res.Sensors[i].Name == "test" {
			testSensor = &res.Sensors[i]
			break
		}
	}
	if testSensor == nil {
		t.Fatal("'test' sensor not found in res.Sensors")
	}
	if !testSensor.Truncated {
		t.Errorf("testSensor.Truncated = false, want true")
	}
	if testSensor.TotalBytes <= 256 {
		t.Errorf("testSensor.TotalBytes = %d, want > 256", testSensor.TotalBytes)
	}
	if testSensor.OmittedBytes <= 0 {
		t.Errorf("testSensor.OmittedBytes = %d, want > 0", testSensor.OmittedBytes)
	}
	if !reflect.DeepEqual(testSensor.FailedTests, []string{"TestBrokenHeavy"}) {
		t.Errorf("testSensor.FailedTests = %v, want [\"TestBrokenHeavy\"]", testSensor.FailedTests)
	}
	if !utf8.ValidString(testSensor.Output) {
		t.Errorf("testSensor.Output is not valid UTF-8")
	}
}

func FuzzBoundTestOutput(f *testing.F) {
	f.Add("=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\nok\tpkg\t0.01s\n", 128, false)
	f.Add("=== RUN   TestFail\n    a_test.go:10: boom 🚀 éï\n--- FAIL: TestFail (0.01s)\nFAIL\n", 64, false)
	f.Add(strings.Repeat("line with utf8 café naïve 🚀🔥\n", 50), 100, true)
	f.Add("", 0, false)
	f.Add("short text", -10, true)

	f.Fuzz(func(t *testing.T, raw string, maxBytes int, verbose bool) {
		bounded, _, truncated, totalBytes, omittedBytes := BoundTestOutput(raw, maxBytes, verbose)
		if utf8.ValidString(raw) && !utf8.ValidString(bounded) {
			t.Errorf("BoundTestOutput produced invalid UTF-8 for valid UTF-8 input (maxBytes=%d, verbose=%v)", maxBytes, verbose)
		}
		if totalBytes != len(raw) {
			t.Errorf("totalBytes = %d, len(raw) = %d", totalBytes, len(raw))
		}
		if !truncated && omittedBytes != 0 {
			t.Errorf("truncated=false but omittedBytes=%d", omittedBytes)
		}
	})
}

func TestRunWithOptions_VulnSensor(t *testing.T) {
	setupProject := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "go.mod"), "module vulnmod\n\ngo 1.24\n")
		writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc Hello() string {\n\treturn \"ok\"\n}\n")
		writeFile(t, filepath.Join(dir, "main_test.go"), "package main\n\nimport \"testing\"\n\nfunc TestHello(t *testing.T) {\n\tif Hello() != \"ok\" {\n\t\tt.Fatal(\"err\")\n\t}\n}\n")
		return dir
	}

	findVulnCheck := func(t *testing.T, res *Result) *CheckResult {
		t.Helper()
		for i := range res.Sensors {
			if res.Sensors[i].Name == "vuln" {
				return &res.Sensors[i]
			}
		}
		return nil
	}

	t.Run("missing binary returns StatusSkip and keeps res.OK=true", func(t *testing.T) {
		dir := setupProject(t)
		missingBin := filepath.Join(t.TempDir(), "govulncheck-missing")

		res, err := RunWithOptions(dir, Options{
			IncludeVuln: true,
			VulnBinary:  missingBin,
		})
		if err != nil {
			t.Fatalf("RunWithOptions returned unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("returned result is nil")
		}
		if !res.OK {
			t.Errorf("res.OK = false, want true when govulncheck is not installed (msg: %s)", res.Message)
		}

		vulnCheck := findVulnCheck(t, res)
		if vulnCheck == nil {
			t.Fatalf("'vuln' check not found in res.Sensors: %+v", res.Sensors)
		}
		if vulnCheck.Status != StatusSkip {
			t.Errorf("vulnCheck.Status = %q, want %q", vulnCheck.Status, StatusSkip)
		}
		if !strings.Contains(strings.ToLower(vulnCheck.Message), "govulncheck") {
			t.Errorf("vulnCheck.Message = %q, want to contain 'govulncheck'", vulnCheck.Message)
		}
	})

	t.Run("mock exit 0 returns StatusPass and res.OK=true", func(t *testing.T) {
		dir := setupProject(t)
		mockBin := filepath.Join(t.TempDir(), "mock-govulncheck-pass")
		script := "#!/bin/sh\necho \"No vulnerabilities found.\"\nexit 0\n"
		if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
			t.Fatalf("failed to create mock script: %v", err)
		}

		res, err := RunWithOptions(dir, Options{
			IncludeVuln: true,
			VulnBinary:  mockBin,
		})
		if err != nil {
			t.Fatalf("RunWithOptions returned unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("returned result is nil")
		}
		if !res.OK {
			t.Errorf("res.OK = false, want true (msg: %s)", res.Message)
		}

		vulnCheck := findVulnCheck(t, res)
		if vulnCheck == nil {
			t.Fatalf("'vuln' check not found in res.Sensors: %+v", res.Sensors)
		}
		if vulnCheck.Status != StatusPass {
			t.Errorf("vulnCheck.Status = %q, want %q", vulnCheck.Status, StatusPass)
		}
	})

	t.Run("mock exit 3 with long output truncates and returns StatusFail with res.OK=false", func(t *testing.T) {
		dir := setupProject(t)
		mockBin := filepath.Join(t.TempDir(), "mock-govulncheck-fail")
		script := "#!/bin/sh\necho \"Vulnerability #1: GO-2026-9999 found in example.com/vuln/pkg with detailed stack trace\"\nexit 3\n"
		if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
			t.Fatalf("failed to create mock script: %v", err)
		}

		res, err := RunWithOptions(dir, Options{
			IncludeVuln:    true,
			VulnBinary:     mockBin,
			MaxOutputBytes: 32,
		})
		if err != nil {
			t.Fatalf("RunWithOptions returned unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("returned result is nil")
		}
		if res.OK {
			t.Errorf("res.OK = true, want false when vuln exits with 3")
		}

		vulnCheck := findVulnCheck(t, res)
		if vulnCheck == nil {
			t.Fatalf("'vuln' check not found in res.Sensors: %+v", res.Sensors)
		}
		if vulnCheck.Status != StatusFail {
			t.Errorf("vulnCheck.Status = %q, want %q", vulnCheck.Status, StatusFail)
		}
		if !vulnCheck.Truncated {
			t.Errorf("vulnCheck.Truncated = false, want true with MaxOutputBytes=32")
		}
		if vulnCheck.TotalBytes <= 32 {
			t.Errorf("vulnCheck.TotalBytes = %d, want > 32", vulnCheck.TotalBytes)
		}
		if vulnCheck.OmittedBytes <= 0 {
			t.Errorf("vulnCheck.OmittedBytes = %d, want > 0", vulnCheck.OmittedBytes)
		}
	})
}
