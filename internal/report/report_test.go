package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

const validReport = `---
delivery_id: DEL-001
task_code: TASK-42
title: Fix token parser padding handling
status: done
require_security: false
---

# Context
The parser rejected tokens containing padding characters.

# Scope
internal/auth/parser.go

# Implementation
Normalized input before decoding.

# Tests
Table-driven suite covering 6 cases.

# Code Review
Approved with no blockers.

# Final Checklist
- [x] build passes
- [x] tests pass
- [x] vet clean
`

const legacyPortugueseReport = `---
delivery_id: DEL-001
task_code: TASK-42
title: Ajuste no parser de tokens
status: done
require_security: false
---

# Contexto
Parser rejeitava tokens com padding.

# Escopo
internal/auth/parser.go

# Implementação
Normalização antes do decode.

# Testes
` + "```\n$ go test ./...\nok  \tpkg\t0.01s\nPASS\n```" + `

# Code Review
Aprovado sem ressalvas.

# Final Checklist
- [x] build passa
- [x] testes passam
- [x] vet limpo
`

func hasError(fs []Finding, substr string) bool {
	for _, f := range fs {
		if f.Level == "ERROR" && strings.Contains(f.Message, substr) {
			return true
		}
	}
	return false
}

func TestValidReport(t *testing.T) {
	r, err := Parse(validReport)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if fs := r.Validate(); len(fs) != 0 {
		t.Errorf("expected zero findings, got %d: %v", len(fs), fs)
	}
}

func TestLegacyPortugueseReportBackwardCompat(t *testing.T) {
	r, err := Parse(legacyPortugueseReport)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if fs := r.Validate(); len(fs) != 0 {
		t.Errorf("expected legacy Portuguese report to validate cleanly, got %d findings: %v", len(fs), fs)
	}

	// Ensure canonical English section keys were populated from Portuguese headings.
	for _, key := range []string{"context", "scope", "implementation", "tests"} {
		if _, ok := r.Sections[key]; !ok {
			t.Errorf("expected canonical section key %q to be populated", key)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"missing front matter", "# Context\ntext"},
		{"unclosed front matter", "---\ndelivery_id: X\n# Context"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Parse(tt.content); err == nil {
				t.Error("expected parse error, got nil")
			}
		})
	}
}

func TestRequiredFrontMatter(t *testing.T) {
	content := strings.Replace(validReport, "task_code: TASK-42\n", "", 1)
	r, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !hasError(r.Validate(), "task_code") {
		t.Error("expected error about missing task_code")
	}
}

func TestMissingRequiredSection(t *testing.T) {
	content := strings.Replace(validReport, "# Code Review\nApproved with no blockers.\n", "", 1)
	r, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !hasError(r.Validate(), "code review") {
		t.Error("expected error about missing Code Review section")
	}
}

// TestPartialPlaceholder guards against regression of divergence 2: the bash
// version only rejected when the entire value was TODO. Here the marker appears
// mid-sentence.
func TestPartialPlaceholder(t *testing.T) {
	content := strings.Replace(
		validReport,
		"Table-driven suite covering 6 cases.",
		"Table-driven suite covering 6 cases. TODO: still missing expiration case.",
		1,
	)
	r, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !hasError(r.Validate(), "TODO") {
		t.Errorf("expected error about TODO marker, got: %v", r.Validate())
	}
}

// TestPortugueseProseNotMarker guards against false positives from substring
// matching: words like "todos" (contains "todo") and "independente" (contains
// "pendente") must be accepted in legacy Portuguese reports.
func TestPortugueseProseNotMarker(t *testing.T) {
	phrases := []string{
		"Todos os testes passaram.",
		"O módulo é independente do storage.",
		"Cobre todo o fluxo de autenticação.",
		"Nenhum item pendente no checklist.",
		"All tests passed.",
		"The module is independent of storage.",
	}
	for _, phrase := range phrases {
		t.Run(phrase, func(t *testing.T) {
			content := strings.Replace(validReport, "Table-driven suite covering 6 cases.", phrase, 1)
			r, err := Parse(content)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if fs := r.Validate(); len(fs) != 0 {
				t.Errorf("legitimate prose was rejected: %v", fs)
			}
		})
	}
}

func TestCodeAndFillerMarkers(t *testing.T) {
	tests := []struct {
		phrase  string
		wantErr bool
	}{
		{"Missing expiration coverage. FIXME before merge.", true},
		{"Deadline TBD with the team.", true},
		{"Left as XXX for now.", true},
		{"Still WIP.", true},
		{"Section to be defined.", true},
		{"Details to be filled.", true},
		{"Fill here before merge.", true},
		{"Describe here the approach.", true},
		{"Insert here the diagram.", true},
		{"Temporary placeholder text.", true},
		{"Lorem ipsum dolor.", true},
		{"Seção a definir.", true},
		{"Campo a preencher.", true},
		{"Preencher aqui depois.", true},
		{"Descreva aqui o impacto.", true},
		{"The fix me note was resolved.", false},
		{"Ran on Windows XP environment.", false},
	}
	for _, tt := range tests {
		t.Run(tt.phrase, func(t *testing.T) {
			content := strings.Replace(validReport, "Table-driven suite covering 6 cases.", tt.phrase, 1)
			r, err := Parse(content)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			fs := r.Validate()
			if tt.wantErr && len(fs) == 0 {
				t.Error("expected validation failure, but passed")
			}
			if !tt.wantErr && len(fs) != 0 {
				t.Errorf("expected validation pass, but failed: %v", fs)
			}
		})
	}
}

func TestIncompleteChecklist(t *testing.T) {
	content := strings.Replace(validReport, "- [x] vet clean", "- [ ] vet clean", 1)
	r, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !hasError(r.Validate(), "incomplete checklist item") {
		t.Error("expected error about incomplete checklist item")
	}
}

func TestConditionalFlags(t *testing.T) {
	tests := []struct {
		name    string
		front   string
		section string
		wantErr string
	}{
		{
			name:    "security enabled without section",
			front:   "require_security: true",
			section: "",
			wantErr: `section "security"`,
		},
		{
			name:    "security enabled with N/A",
			front:   "require_security: true",
			section: "\n# Security\nN/A\n",
			wantErr: "N/A",
		},
		{
			name:    "security enabled with not applicable",
			front:   "require_security: true",
			section: "\n# Security\nnot applicable\n",
			wantErr: "N/A",
		},
		{
			name:    "security enabled with none",
			front:   "require_security: true",
			section: "\n# Security\nnone\n",
			wantErr: "N/A",
		},
		{
			name:    "security enabled with legacy PT nenhum",
			front:   "require_security: true",
			section: "\n# Security\nnenhum\n",
			wantErr: "N/A",
		},
		{
			name:    "security enabled and filled",
			front:   "require_security: true",
			section: "\n# Security\ngovulncheck clean; no new vulnerable symbols.\n",
			wantErr: "",
		},
		{
			name:    "security disabled without section",
			front:   "require_security: false",
			section: "",
			wantErr: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := strings.Replace(validReport, "require_security: false", tt.front, 1) + tt.section
			r, err := Parse(content)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			fs := r.Validate()
			if tt.wantErr == "" {
				if len(fs) != 0 {
					t.Errorf("expected zero findings, got: %v", fs)
				}
				return
			}
			if !hasError(fs, tt.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tt.wantErr, fs)
			}
		})
	}
}

func TestFlag(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"true", true},
		{"TRUE", true},
		{"yes", true},
		{"sim", true},
		{"1", true},
		{"false", false},
		{"", false},
		{"maybe", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			r := &Report{Front: map[string]string{"require_security": tt.value}}
			if got := r.Flag("require_security"); got != tt.want {
				t.Errorf("Flag(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestMissingFlagIsFalse(t *testing.T) {
	r := &Report{Front: map[string]string{}}
	if r.Flag("require_security") {
		t.Error("missing flag must default to false (D-14)")
	}
}

func TestNormalizeHeadings(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Implementação", "implementacao"},
		{"# Code Review", "code review"},
		{"  TESTS  ", "tests"},
		{"Migração:", "migracao"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := normalize(strings.TrimLeft(tt.in, "# ")); got != tt.want {
				t.Errorf("normalize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValidateWithConfig(t *testing.T) {
	tests := []struct {
		name          string
		cfg           *config.Config
		reportContent string
		wantErrSubstr string
		customEmpty   bool
		wantNoError   bool
	}{
		{
			name:          "nil cfg approves validReport",
			cfg:           nil,
			reportContent: validReport,
			wantNoError:   true,
		},
		{
			name: "delivery_id does not match cfg.DeliveryIDPattern",
			cfg: &config.Config{
				DeliveryIDPattern: `^REL-\d+$`,
			},
			reportContent: validReport, // delivery_id: DEL-001
			wantErrSubstr: "delivery_id",
		},
		{
			name: "delivery_id matches cfg.DeliveryIDPattern",
			cfg: &config.Config{
				DeliveryIDPattern: `^DEL-\d+$`,
			},
			reportContent: validReport,
			wantNoError:   true,
		},
		{
			name: "task_code does not match cfg.TaskCodePattern",
			cfg: &config.Config{
				TaskCodePattern: `^ISSUE-\d+$`,
			},
			reportContent: validReport, // task_code: TASK-42
			wantErrSubstr: "task_code",
		},
		{
			name: "task_code matches cfg.TaskCodePattern",
			cfg: &config.Config{
				TaskCodePattern: `^TASK-\d+$`,
			},
			reportContent: validReport,
			wantNoError:   true,
		},
		{
			name: "missing required custom section",
			cfg: &config.Config{
				CustomSections: []string{"Architecture"},
			},
			reportContent: validReport, // does not contain # Architecture
			wantErrSubstr: "missing required custom section: architecture",
		},
		{
			name: "empty required custom section",
			cfg: &config.Config{
				CustomSections: []string{"Architecture"},
			},
			reportContent: validReport + "\n# Architecture\n\n",
			customEmpty:   true,
		},
		{
			name: "all required custom sections filled passes",
			cfg: &config.Config{
				CustomSections: []string{"Architecture", "Rollback Plan"},
			},
			reportContent: validReport + "\n# Architecture\nTechnical architectural decision.\n\n# Rollback Plan\nDetailed rollback procedure.\n",
			wantNoError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Parse(tt.reportContent)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			fs := r.ValidateWithConfig(tt.cfg)
			if tt.wantNoError {
				for _, f := range fs {
					if f.Level == "ERROR" {
						t.Errorf("expected no errors, got finding: %v", f)
					}
				}
			} else if tt.customEmpty {
				found := false
				for _, f := range fs {
					if f.Level == "ERROR" && strings.Contains(f.Message, "empty") && strings.Contains(strings.ToLower(f.Message), "architecture") {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected empty custom section error for architecture, got findings: %v", fs)
				}
			} else {
				if !hasError(fs, tt.wantErrSubstr) {
					t.Errorf("expected error containing %q, got findings: %v", tt.wantErrSubstr, fs)
				}
			}
		})
	}
}

func FuzzValidateWithConfig(f *testing.F) {
	f.Add(validReport)
	f.Add(legacyPortugueseReport)
	f.Add("---\ndelivery_id: DEL-001\n---\n")
	f.Add("")
	cfg := &config.Config{
		DeliveryIDPattern: `^DEL-\d+$`,
		TaskCodePattern:   `^TASK-\d+$`,
		CustomSections:    []string{"Architecture"},
	}
	f.Fuzz(func(t *testing.T, content string) {
		r, err := Parse(content)
		if err != nil {
			return
		}
		_ = r.ValidateWithConfig(cfg)
	})
}

func TestTestsSectionSafeguard_ExecutionEvidence(t *testing.T) {
	tests := []struct {
		name         string
		baseReport   string
		oldSnippet   string
		testsContent string
		wantError    bool
	}{
		{
			name:         "valid evidence with ok and PASS",
			baseReport:   validReport,
			oldSnippet:   "Table-driven suite covering 6 cases.",
			testsContent: "```\n$ go test ./...\nok  \tgithub.com/rodrigodosanjosoliveira/pipeline-ai/internal/report\t0.041s\nPASS\n```",
			wantError:    false,
		},
		{
			name:         "empty tests section",
			baseReport:   validReport,
			oldSnippet:   "Table-driven suite covering 6 cases.",
			testsContent: "",
			wantError:    true,
		},
		{
			name:         "command only without test output",
			baseReport:   validReport,
			oldSnippet:   "Table-driven suite covering 6 cases.",
			testsContent: "```bash\n$ go test ./...\n```",
			wantError:    true,
		},
		{
			name:         "only no test files without executed tests",
			baseReport:   validReport,
			oldSnippet:   "Table-driven suite covering 6 cases.",
			testsContent: "```\n$ go test ./...\n?   \tgithub.com/rodrigodosanjosoliveira/pipeline-ai/foo\t[no test files]\n```",
			wantError:    true,
		},
		{
			name:         "generic English text without execution log",
			baseReport:   validReport,
			oldSnippet:   "Table-driven suite covering 6 cases.",
			testsContent: "Unit tests were executed successfully.",
			wantError:    true,
		},
		{
			name:         "legacy Portuguese section with generic text without log",
			baseReport:   legacyPortugueseReport,
			oldSnippet:   "```\n$ go test ./...\nok  \tpkg\t0.01s\nPASS\n```",
			testsContent: "Os testes de unidade foram rodados com sucesso.",
			wantError:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := strings.Replace(tt.baseReport, tt.oldSnippet, tt.testsContent, 1)
			r, err := Parse(content)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			fs := r.Validate()

			hasTestErr := false
			for _, f := range fs {
				lower := strings.ToLower(f.Message)
				if f.Level == "ERROR" && (strings.Contains(lower, "test") || strings.Contains(lower, "evidence")) {
					hasTestErr = true
					break
				}
			}

			if tt.wantError && !hasTestErr {
				t.Errorf("expected missing test execution evidence error in Tests section, got findings: %v", fs)
			}
			if !tt.wantError && hasTestErr {
				t.Errorf("unexpected test evidence error for valid content, got: %v", fs)
			}
		})
	}
}

func TestValidate_RequireRollback(t *testing.T) {
	baseFront := func(requireRollback string) string {
		var extra string
		if requireRollback != "" {
			extra = "\nrequire_rollback: " + requireRollback
		}
		return `---
delivery_id: DEL-001
task_code: TASK-42
title: Fix token parser padding handling
status: done
require_security: false` + extra + `
---

# Context
The parser rejected tokens containing padding characters.

# Scope
internal/auth/parser.go

# Implementation
Normalized input before decoding.

# Tests
` + "```\n$ go test ./...\nok  \tpkg\t0.01s\nPASS\n```" + `

# Code Review
Approved with no blockers.

# Final Checklist
- [x] build passes
- [x] tests pass
- [x] vet clean
`
	}

	tests := []struct {
		name            string
		frontRollback   string
		rollbackSection string
		rollbackBody    string
		wantErr         bool
	}{
		{
			name:            "require_rollback true with valid Rollback Plan",
			frontRollback:   "true",
			rollbackSection: "Rollback Plan",
			rollbackBody:    "1. Revert commit via git revert\n2. Run database rollback script.",
			wantErr:         false,
		},
		{
			name:            "require_rollback true with valid Rollback section",
			frontRollback:   "true",
			rollbackSection: "Rollback",
			rollbackBody:    "Revert deployment to previous release tag.",
			wantErr:         false,
		},
		{
			name:            "require_rollback true with valid Reversibility section",
			frontRollback:   "true",
			rollbackSection: "Reversibility",
			rollbackBody:    "Disable feature flag from the admin console.",
			wantErr:         false,
		},
		{
			name:            "require_rollback true with legacy PT Plano de Rollback",
			frontRollback:   "true",
			rollbackSection: "Plano de Rollback",
			rollbackBody:    "Comandos de rollback e reversão de migração.",
			wantErr:         false,
		},
		{
			name:            "require_rollback true with legacy PT Reversibilidade",
			frontRollback:   "true",
			rollbackSection: "Reversibilidade",
			rollbackBody:    "Desativar flag de feature via painel de administração.",
			wantErr:         false,
		},
		{
			name:            "require_rollback true with legacy PT Plano de Reversibilidade",
			frontRollback:   "true",
			rollbackSection: "Plano de Reversibilidade",
			rollbackBody:    "Passos de mitigação e reversão.",
			wantErr:         false,
		},
		{
			name:            "require_rollback true without rollback section",
			frontRollback:   "true",
			rollbackSection: "",
			wantErr:         true,
		},
		{
			name:            "require_rollback true with empty rollback section",
			frontRollback:   "true",
			rollbackSection: "Rollback Plan",
			rollbackBody:    "   \n",
			wantErr:         true,
		},
		{
			name:            "require_rollback true with N/A rollback section",
			frontRollback:   "true",
			rollbackSection: "Rollback Plan",
			rollbackBody:    "N/A",
			wantErr:         true,
		},
		{
			name:            "require_rollback true with not applicable rollback section",
			frontRollback:   "true",
			rollbackSection: "Rollback Plan",
			rollbackBody:    "not applicable",
			wantErr:         true,
		},
		{
			name:            "require_rollback true with legacy PT não se aplica",
			frontRollback:   "true",
			rollbackSection: "Plano de Rollback",
			rollbackBody:    "não se aplica",
			wantErr:         true,
		},
		{
			name:            "require_rollback false without rollback section",
			frontRollback:   "false",
			rollbackSection: "",
			wantErr:         false,
		},
		{
			name:            "require_rollback omitted without rollback section",
			frontRollback:   "",
			rollbackSection: "",
			wantErr:         false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := baseFront(tt.frontRollback)
			if tt.rollbackSection != "" {
				raw += "\n# " + tt.rollbackSection + "\n" + tt.rollbackBody + "\n"
			}

			rep, err := Parse(raw)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			findings := rep.Validate()
			hasRollbackErr := false
			for _, f := range findings {
				if f.Level == "ERROR" && strings.Contains(strings.ToLower(f.Message), "rollback") {
					hasRollbackErr = true
					break
				}
			}

			if tt.wantErr && !hasRollbackErr {
				t.Errorf("expected rollback error in Validate(), got findings: %v", findings)
			}
			if !tt.wantErr && hasRollbackErr {
				t.Errorf("unexpected rollback error in Validate(), got: %v", findings)
			}
		})
	}

	t.Run("project policy require_rollback via ValidateWithConfig", func(t *testing.T) {
		// 1. Project requires rollback in .pipeline-ai.json, but report omitted flag and section.
		tmpDir := t.TempDir()
		cfgJSON := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "require_rollback": true}`
		if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgJSON), 0644); err != nil {
			t.Fatal(err)
		}
		cfgRequired, err := config.Load(tmpDir)
		if err != nil {
			t.Fatal(err)
		}

		rawNoSection := baseFront("")
		rep1, err := Parse(rawNoSection)
		if err != nil {
			t.Fatal(err)
		}
		fs1 := rep1.ValidateWithConfig(cfgRequired)
		hasErr1 := false
		for _, f := range fs1 {
			if f.Level == "ERROR" && strings.Contains(strings.ToLower(f.Message), "rollback") {
				hasErr1 = true
				break
			}
		}
		if !hasErr1 {
			t.Errorf("expected rollback error enforced by project config, findings: %v", fs1)
		}

		// 2. Project requires rollback and report includes a filled Rollback Plan section.
		rawWithSection := baseFront("") + "\n# Rollback Plan\nRevert commands: git revert HEAD\n"
		rep2, err := Parse(rawWithSection)
		if err != nil {
			t.Fatal(err)
		}
		fs2 := rep2.ValidateWithConfig(cfgRequired)
		for _, f := range fs2 {
			if f.Level == "ERROR" && strings.Contains(strings.ToLower(f.Message), "rollback") {
				t.Errorf("unexpected rollback error with valid section: %v", f)
			}
		}

		// 3. Project sets require_rollback: false and report omits rollback section.
		tmpDirFalse := t.TempDir()
		cfgFalseJSON := `{"version": 1, "project_type": "desktop", "protected_paths": ["internal/"], "require_rollback": false}`
		if err := os.WriteFile(filepath.Join(tmpDirFalse, ".pipeline-ai.json"), []byte(cfgFalseJSON), 0644); err != nil {
			t.Fatal(err)
		}
		cfgNotRequired, err := config.Load(tmpDirFalse)
		if err != nil {
			t.Fatal(err)
		}

		fs3 := rep1.ValidateWithConfig(cfgNotRequired)
		for _, f := range fs3 {
			if f.Level == "ERROR" && strings.Contains(strings.ToLower(f.Message), "rollback") {
				t.Errorf("unexpected rollback error when require_rollback=false: %v", f)
			}
		}
	})
}

func FuzzValidate_RequireRollback(f *testing.F) {
	f.Add("true", "Rollback Plan", "rollback steps")
	f.Add("false", "", "")
	f.Add("", "Reversibility", "revert immediately")
	f.Add("true", "Plano de Rollback", "N/A")
	f.Add("1", "Rollback Plan", "123")
	f.Add("invalid", "Rollback Plan", "todo")

	f.Fuzz(func(t *testing.T, reqRollback, secName, body string) {
		raw := `---
delivery_id: DEL-001
task_code: TASK-42
title: Fuzz Rollback
status: done
require_rollback: ` + reqRollback + `
---

# Context
Context

# Scope
internal/test.go

# Implementation
Implementation

# Tests
` + "```\nPASS\n```" + `

# Code Review
OK

# Final Checklist
- [x] item 1
`
		if secName != "" {
			raw += "\n# " + secName + "\n" + body + "\n"
		}

		rep, err := Parse(raw)
		if err != nil {
			return
		}
		_ = rep.Validate()
	})
}
