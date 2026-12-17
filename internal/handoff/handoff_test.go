package handoff

import (
	"strings"
	"testing"
)

func validHandoffBase() *Handoff {
	return &Handoff{
		From:       "architecture-guardrails",
		To:         "test-writer",
		DeliveryID: "DEL-018",
		TaskCode:   "TASK-018",
		Status:     "ok",
		Scope:      "internal/handoff, cmd/pipeline-ai, internal/mcp",
		Files: []string{
			"internal/handoff/handoff.go",
			"internal/handoff/handoff_test.go",
		},
		Confirmed:   "go test -count=1 ./... ran successfully with 404 tests passing",
		Assumptions: "stdlib only with no external dependencies",
		Risks:       "none",
		Signals: Signals{
			Security:    false,
			SupplyChain: false,
			Migration:   false,
			Performance: false,
		},
		Next:   "test-writer",
		Reason: "write automated tests before implementation",
	}
}

func TestParse_Success(t *testing.T) {
	tests := []struct {
		name            string
		raw             string
		wantFrom        string
		wantTo          string
		wantDeliveryID  string
		wantTaskCode    string
		wantStatus      string
		wantScope       string
		wantFilesCount  int
		wantConfirmed   string
		wantAssumptions string
		wantRisks       string
		wantSecurity    bool
		wantSupplyChain bool
		wantMigration   bool
		wantPerformance bool
		wantSecReq      string
		wantNext        string
		wantReason      string
	}{
		{
			name: "complete canonical English plain text block",
			raw: `FROM: architecture-guardrails
TO: test-writer
DELIVERY_ID: DEL-018
TASK_CODE: TASK-018
STATUS: ok
SCOPE: internal/handoff, cmd/pipeline-ai, internal/mcp
FILES: internal/handoff/handoff.go, internal/handoff/handoff_test.go
CONFIRMED: go test -count=1 ./... ran successfully
ASSUMPTIONS: stdlib only with no external dependencies
RISKS: none
SIGNALS:
  SECURITY: no
  SUPPLY_CHAIN: no
  MIGRATION: no
  PERFORMANCE: no
NEXT: test-writer
REASON: write automated tests before implementation`,
			wantFrom:        "architecture-guardrails",
			wantTo:          "test-writer",
			wantDeliveryID:  "DEL-018",
			wantTaskCode:    "TASK-018",
			wantStatus:      "ok",
			wantScope:       "internal/handoff, cmd/pipeline-ai, internal/mcp",
			wantFilesCount:  2,
			wantConfirmed:   "go test -count=1 ./... ran successfully",
			wantAssumptions: "stdlib only with no external dependencies",
			wantRisks:       "none",
			wantSecurity:    false,
			wantSupplyChain: false,
			wantMigration:   false,
			wantPerformance: false,
			wantSecReq:      "",
			wantNext:        "test-writer",
			wantReason:      "write automated tests before implementation",
		},
		{
			name: "canonical English wrapped in markdown code fence with security yes and requirements",
			raw: "```text\n" +
				"FROM: test-writer\n" +
				"TO: dev-implementation\n" +
				"DELIVERY_ID: DEL-018\n" +
				"TASK_CODE: TASK-018\n" +
				"STATUS: ok\n" +
				"SCOPE: internal/handoff\n" +
				"FILES: internal/handoff/handoff_test.go\n" +
				"SECURITY_REQUIREMENTS: 1. Adversarial safeguard: reject malicious payloads without authentication\n" +
				"CONFIRMED: go test ./internal/handoff returned expected failures in the red phase\n" +
				"ASSUMPTIONS: none\n" +
				"RISKS: breaking compatibility with previous versions\n" +
				"SIGNALS:\n" +
				"  SECURITY: yes\n" +
				"  SUPPLY_CHAIN: yes\n" +
				"  MIGRATION: no\n" +
				"  PERFORMANCE: no\n" +
				"NEXT: dev-implementation\n" +
				"REASON: implement parser and validator functionality\n" +
				"```",
			wantFrom:        "test-writer",
			wantTo:          "dev-implementation",
			wantDeliveryID:  "DEL-018",
			wantTaskCode:    "TASK-018",
			wantStatus:      "ok",
			wantScope:       "internal/handoff",
			wantFilesCount:  1,
			wantConfirmed:   "go test ./internal/handoff returned expected failures in the red phase",
			wantAssumptions: "none",
			wantRisks:       "breaking compatibility with previous versions",
			wantSecurity:    true,
			wantSupplyChain: true,
			wantMigration:   false,
			wantPerformance: false,
			wantSecReq:      "1. Adversarial safeguard: reject malicious payloads without authentication",
			wantNext:        "dev-implementation",
			wantReason:      "implement parser and validator functionality",
		},
		{
			name: "canonical English wrapped in prose and markdown fence with blocked status",
			raw: "Here is the handoff:\n\n```\n" +
				"FROM: dev-implementation\n" +
				"TO: architecture-guardrails\n" +
				"DELIVERY_ID: DEL-018\n" +
				"STATUS: blocked\n" +
				"SCOPE: internal/handoff\n" +
				"FILES:\n" +
				"  - internal/handoff/handoff.go\n" +
				"  - internal/handoff/handoff_test.go\n" +
				"CONFIRMED: go build ./... failed with syntax error on line 42\n" +
				"ASSUMPTIONS: \n" +
				"RISKS: delivery delay\n" +
				"SIGNALS: SECURITY: no, SUPPLY_CHAIN: no, MIGRATION: yes, PERFORMANCE: yes\n" +
				"NEXT: architecture-guardrails\n" +
				"REASON: ambiguous architectural definition for the data model\n" +
				"```",
			wantFrom:        "dev-implementation",
			wantTo:          "architecture-guardrails",
			wantDeliveryID:  "DEL-018",
			wantTaskCode:    "",
			wantStatus:      "blocked",
			wantScope:       "internal/handoff",
			wantFilesCount:  2,
			wantConfirmed:   "go build ./... failed with syntax error on line 42",
			wantAssumptions: "",
			wantRisks:       "delivery delay",
			wantSecurity:    false,
			wantSupplyChain: false,
			wantMigration:   true,
			wantPerformance: true,
			wantSecReq:      "",
			wantNext:        "architecture-guardrails",
			wantReason:      "ambiguous architectural definition for the data model",
		},
		{
			name: "legacy Portuguese plain text block for backward compatibility",
			raw: `DE: architecture-guardrails
PARA: test-writer
DELIVERY_ID: DEL-018
TASK_CODE: TASK-018
STATUS: ok
ESCOPO: internal/handoff, cmd/pipeline-ai, internal/mcp
ARQUIVOS: internal/handoff/handoff.go, internal/handoff/handoff_test.go
CONFIRMADO: go test -count=1 ./... executado com sucesso
ASSUNCOES: stdlib pura sem dependencias externas
RISCOS: nenhum
SINAIS:
  SECURITY: nao
  SUPPLY_CHAIN: nao
  MIGRATION: nao
  PERFORMANCE: nao
PROXIMO: test-writer
MOTIVO: escrita de testes automatizados antes da implementacao`,
			wantFrom:        "architecture-guardrails",
			wantTo:          "test-writer",
			wantDeliveryID:  "DEL-018",
			wantTaskCode:    "TASK-018",
			wantStatus:      "ok",
			wantScope:       "internal/handoff, cmd/pipeline-ai, internal/mcp",
			wantFilesCount:  2,
			wantConfirmed:   "go test -count=1 ./... executado com sucesso",
			wantAssumptions: "stdlib pura sem dependencias externas",
			wantRisks:       "nenhum",
			wantSecurity:    false,
			wantSupplyChain: false,
			wantMigration:   false,
			wantPerformance: false,
			wantSecReq:      "",
			wantNext:        "test-writer",
			wantReason:      "escrita de testes automatizados antes da implementacao",
		},
		{
			name: "legacy Portuguese fenced block with bloqueado status normalized to blocked and security sim",
			raw: "Segue handoff:\n\n```text\n" +
				"DE: dev-implementation\n" +
				"PARA: architecture-guardrails\n" +
				"DELIVERY_ID: DEL-018\n" +
				"STATUS: bloqueado\n" +
				"ESCOPO: internal/handoff\n" +
				"ARQUIVOS:\n" +
				"  - internal/handoff/handoff.go\n" +
				"REQUISITOS_SEGURANCA: 1. Salvaguarda adversarial: rejeitar payloads sem autenticacao\n" +
				"CONFIRMADO: go build ./... falhou com erro de sintaxe na linha 42\n" +
				"ASSUNCOES: \n" +
				"RISCOS: atraso na delivery\n" +
				"SINAIS:\n" +
				"  SECURITY: sim\n" +
				"  SUPPLY_CHAIN: nao\n" +
				"  MIGRATION: sim\n" +
				"  PERFORMANCE: sim\n" +
				"PROXIMO: architecture-guardrails\n" +
				"MOTIVO: definicao arquitetural ambigua quanto ao modelo de dados\n" +
				"```",
			wantFrom:        "dev-implementation",
			wantTo:          "architecture-guardrails",
			wantDeliveryID:  "DEL-018",
			wantTaskCode:    "",
			wantStatus:      "blocked",
			wantScope:       "internal/handoff",
			wantFilesCount:  1,
			wantConfirmed:   "go build ./... falhou com erro de sintaxe na linha 42",
			wantAssumptions: "",
			wantRisks:       "atraso na delivery",
			wantSecurity:    true,
			wantSupplyChain: false,
			wantMigration:   true,
			wantPerformance: true,
			wantSecReq:      "1. Salvaguarda adversarial: rejeitar payloads sem autenticacao",
			wantNext:        "architecture-guardrails",
			wantReason:      "definicao arquitetural ambigua quanto ao modelo de dados",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := Parse(tt.raw)
			if err != nil {
				t.Fatalf("Parse() returned unexpected error: %v", err)
			}
			if h == nil {
				t.Fatalf("Parse() returned nil handoff")
			}

			if h.From != tt.wantFrom {
				t.Errorf("h.From = %q, want %q", h.From, tt.wantFrom)
			}
			if h.To != tt.wantTo {
				t.Errorf("h.To = %q, want %q", h.To, tt.wantTo)
			}
			if h.DeliveryID != tt.wantDeliveryID {
				t.Errorf("h.DeliveryID = %q, want %q", h.DeliveryID, tt.wantDeliveryID)
			}
			if tt.wantTaskCode != "" && h.TaskCode != tt.wantTaskCode {
				t.Errorf("h.TaskCode = %q, want %q", h.TaskCode, tt.wantTaskCode)
			}
			if h.Status != tt.wantStatus {
				t.Errorf("h.Status = %q, want %q", h.Status, tt.wantStatus)
			}
			if h.Scope != tt.wantScope {
				t.Errorf("h.Scope = %q, want %q", h.Scope, tt.wantScope)
			}
			if len(h.Files) != tt.wantFilesCount {
				t.Errorf("len(h.Files) = %d, want %d (files: %v)", len(h.Files), tt.wantFilesCount, h.Files)
			}
			if h.Confirmed != tt.wantConfirmed {
				t.Errorf("h.Confirmed = %q, want %q", h.Confirmed, tt.wantConfirmed)
			}
			if h.Assumptions != tt.wantAssumptions {
				t.Errorf("h.Assumptions = %q, want %q", h.Assumptions, tt.wantAssumptions)
			}
			if h.Risks != tt.wantRisks {
				t.Errorf("h.Risks = %q, want %q", h.Risks, tt.wantRisks)
			}
			if h.Signals.Security != tt.wantSecurity {
				t.Errorf("h.Signals.Security = %v, want %v", h.Signals.Security, tt.wantSecurity)
			}
			if h.Signals.SupplyChain != tt.wantSupplyChain {
				t.Errorf("h.Signals.SupplyChain = %v, want %v", h.Signals.SupplyChain, tt.wantSupplyChain)
			}
			if h.Signals.Migration != tt.wantMigration {
				t.Errorf("h.Signals.Migration = %v, want %v", h.Signals.Migration, tt.wantMigration)
			}
			if h.Signals.Performance != tt.wantPerformance {
				t.Errorf("h.Signals.Performance = %v, want %v", h.Signals.Performance, tt.wantPerformance)
			}
			if tt.wantSecReq != "" && h.SecurityRequirements != tt.wantSecReq {
				t.Errorf("h.SecurityRequirements = %q, want %q", h.SecurityRequirements, tt.wantSecReq)
			}
			if h.Next != tt.wantNext {
				t.Errorf("h.Next = %q, want %q", h.Next, tt.wantNext)
			}
			if h.Reason != tt.wantReason {
				t.Errorf("h.Reason = %q, want %q", h.Reason, tt.wantReason)
			}
		})
	}
}

func TestParse_Errors(t *testing.T) {
	tests := []struct {
		name        string
		raw         string
		wantErrPart string
	}{
		{
			name:        "empty content",
			raw:         "   \n\t  ",
			wantErrPart: "empty handoff content",
		},
		{
			name:        "no recognized keys",
			raw:         "FOO: bar\nBAZ: qux",
			wantErrPart: "no recognized handoff keys",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := Parse(tt.raw)
			if err == nil {
				t.Fatalf("Parse() returned nil error, got handoff: %+v", h)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.wantErrPart)) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.wantErrPart)
			}
		})
	}
}

func TestValidate_MandatoryFields(t *testing.T) {
	tests := []struct {
		name        string
		mutate      func(h *Handoff)
		wantValid   bool
		wantErrPart string
	}{
		{
			name:      "valid base handoff with status ok",
			mutate:    func(h *Handoff) {},
			wantValid: true,
		},
		{
			name: "valid handoff with status blocked",
			mutate: func(h *Handoff) {
				h.Status = "blocked"
			},
			wantValid: true,
		},
		{
			name: "fails when FROM is missing",
			mutate: func(h *Handoff) {
				h.From = ""
			},
			wantValid:   false,
			wantErrPart: "FROM",
		},
		{
			name: "fails when TO is missing",
			mutate: func(h *Handoff) {
				h.To = ""
			},
			wantValid:   false,
			wantErrPart: "TO",
		},
		{
			name: "fails when DELIVERY_ID is missing",
			mutate: func(h *Handoff) {
				h.DeliveryID = ""
			},
			wantValid:   false,
			wantErrPart: "DELIVERY_ID",
		},
		{
			name: "fails when NEXT is missing",
			mutate: func(h *Handoff) {
				h.Next = ""
			},
			wantValid:   false,
			wantErrPart: "NEXT",
		},
		{
			name: "fails when REASON is missing",
			mutate: func(h *Handoff) {
				h.Reason = ""
			},
			wantValid:   false,
			wantErrPart: "REASON",
		},
		{
			name: "fails when STATUS is empty",
			mutate: func(h *Handoff) {
				h.Status = ""
			},
			wantValid:   false,
			wantErrPart: "STATUS",
		},
		{
			name: "fails when STATUS is invalid",
			mutate: func(h *Handoff) {
				h.Status = "in-progress"
			},
			wantValid:   false,
			wantErrPart: "STATUS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := validHandoffBase()
			tt.mutate(h)

			res := Validate(h)
			if res == nil {
				t.Fatalf("Validate() returned nil result")
			}

			if res.Valid != tt.wantValid {
				t.Errorf("res.Valid = %v, want %v (errors: %v)", res.Valid, tt.wantValid, res.Errors)
			}

			if !tt.wantValid {
				if len(res.Errors) == 0 {
					t.Fatalf("expected validation errors, but errors list is empty")
				}
				found := false
				for _, errStr := range res.Errors {
					if strings.Contains(strings.ToUpper(errStr), strings.ToUpper(tt.wantErrPart)) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("errors %v do not contain expected substring %q", res.Errors, tt.wantErrPart)
				}
			}
		})
	}
}

func TestValidate_NilHandoff(t *testing.T) {
	res := Validate(nil)
	if res == nil {
		t.Fatalf("Validate(nil) returned nil result")
	}
	if res.Valid {
		t.Errorf("Validate(nil).Valid = true, want false")
	}
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0], "nil") {
		t.Errorf("Validate(nil).Errors = %v, want error mentioning nil", res.Errors)
	}
}

func TestValidate_EvidenceRequirement(t *testing.T) {
	tests := []struct {
		name        string
		confirmed   string
		wantValid   bool
		wantErrPart string
	}{
		{
			name:        "fails with empty CONFIRMED",
			confirmed:   "",
			wantValid:   false,
			wantErrPart: "CONFIRMED",
		},
		{
			name:        "fails with English evasive phrase 'verified and ok'",
			confirmed:   "Verified and ok",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'all good'",
			confirmed:   "all good",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'looks good'",
			confirmed:   "looks good",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'lgtm'",
			confirmed:   "LGTM!",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'tests passed'",
			confirmed:   "tests passed",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'ok'",
			confirmed:   "ok",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'tested'",
			confirmed:   "tested",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with English evasive phrase 'none'",
			confirmed:   "none",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with legacy Portuguese evasive phrase 'Verifiquei e está ok'",
			confirmed:   "Verifiquei e está ok",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with legacy Portuguese evasive phrase 'tudo certo'",
			confirmed:   "tudo certo",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with legacy Portuguese evasive phrase 'testado'",
			confirmed:   "testado",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "fails with legacy Portuguese evasive phrase 'nenhum'",
			confirmed:   "nenhum",
			wantValid:   false,
			wantErrPart: "evidence",
		},
		{
			name:        "passes with executed command output",
			confirmed:   "go test ./... PASS in 0.42s with 100% of tests passing",
			wantValid:   true,
			wantErrPart: "",
		},
		{
			name:        "passes with command output and file path",
			confirmed:   "cat internal/handoff/handoff.go | wc -l returned 45 lines",
			wantValid:   true,
			wantErrPart: "",
		},
		{
			name:        "passes with numeric English execution artifact",
			confirmed:   "42 tests ran with time 1.2s and 0 failures",
			wantValid:   true,
			wantErrPart: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := validHandoffBase()
			h.Confirmed = tt.confirmed

			res := Validate(h)
			if res == nil {
				t.Fatalf("Validate() returned nil result")
			}

			if res.Valid != tt.wantValid {
				t.Errorf("res.Valid = %v, want %v (errors: %v)", res.Valid, tt.wantValid, res.Errors)
			}

			if !tt.wantValid {
				if len(res.Errors) == 0 {
					t.Fatalf("expected validation errors for CONFIRMED=%q", tt.confirmed)
				}
				if tt.wantErrPart != "" {
					found := false
					for _, errStr := range res.Errors {
						if strings.Contains(strings.ToLower(errStr), strings.ToLower(tt.wantErrPart)) {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("errors %v do not mention %q", res.Errors, tt.wantErrPart)
					}
				}
			}
		})
	}
}

func TestValidate_SecurityRequirementsCondition(t *testing.T) {
	tests := []struct {
		name                 string
		securitySignal       bool
		securityRequirements string
		wantValid            bool
		wantErrPart          string
	}{
		{
			name:                 "fails when SECURITY=yes and SECURITY_REQUIREMENTS is empty",
			securitySignal:       true,
			securityRequirements: "",
			wantValid:            false,
			wantErrPart:          "SECURITY_REQUIREMENTS",
		},
		{
			name:                 "passes when SECURITY=yes and SECURITY_REQUIREMENTS is provided",
			securitySignal:       true,
			securityRequirements: "1. Adversarial requirement: reject unauthenticated payloads on validation endpoint",
			wantValid:            true,
			wantErrPart:          "",
		},
		{
			name:                 "passes when SECURITY=no and SECURITY_REQUIREMENTS is empty",
			securitySignal:       false,
			securityRequirements: "",
			wantValid:            true,
			wantErrPart:          "",
		},
		{
			name:                 "passes when SECURITY=no and SECURITY_REQUIREMENTS is optionally provided",
			securitySignal:       false,
			securityRequirements: "Optional additional safeguards",
			wantValid:            true,
			wantErrPart:          "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := validHandoffBase()
			h.Signals.Security = tt.securitySignal
			h.SecurityRequirements = tt.securityRequirements

			res := Validate(h)
			if res == nil {
				t.Fatalf("Validate() returned nil result")
			}

			if res.Valid != tt.wantValid {
				t.Errorf("res.Valid = %v, want %v (errors: %v)", res.Valid, tt.wantValid, res.Errors)
			}

			if !tt.wantValid {
				if len(res.Errors) == 0 {
					t.Fatalf("expected validation errors")
				}
				found := false
				for _, errStr := range res.Errors {
					if strings.Contains(strings.ToUpper(errStr), strings.ToUpper(tt.wantErrPart)) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("errors %v do not contain %q", res.Errors, tt.wantErrPart)
				}
			}
		})
	}
}

func TestValidateContent_EnglishAndLegacyPortuguese(t *testing.T) {
	englishHandoff := `FROM: dev-implementation
TO: code-reviewer
DELIVERY_ID: DEL-020
STATUS: blocked
SCOPE: internal/handoff
FILES: internal/handoff/handoff.go
CONFIRMED: go test -race ./internal/handoff PASS in 0.15s
ASSUMPTIONS: stdlib only
RISKS: none
SIGNALS:
  SECURITY: no
NEXT: architecture-guardrails
REASON: waiting for schema confirmation`

	res, err := ValidateContent(englishHandoff)
	if err != nil {
		t.Fatalf("ValidateContent(english) returned error: %v", err)
	}
	if !res.Valid {
		t.Errorf("ValidateContent(english).Valid = false, errors: %v", res.Errors)
	}
	if res.Handoff.Status != "blocked" {
		t.Errorf("english status = %q, want %q", res.Handoff.Status, "blocked")
	}

	legacyPortugueseHandoff := `DE: dev-implementation
PARA: code-reviewer
DELIVERY_ID: DEL-020
STATUS: bloqueado
ESCOPO: internal/handoff
ARQUIVOS: internal/handoff/handoff.go
CONFIRMADO: go test -race ./internal/handoff PASS em 0.15s
ASSUNCOES: apenas stdlib
RISCOS: nenhum
SINAIS:
  SECURITY: nao
PROXIMO: architecture-guardrails
MOTIVO: aguardando confirmacao de esquema`

	resPT, err := ValidateContent(legacyPortugueseHandoff)
	if err != nil {
		t.Fatalf("ValidateContent(legacy PT) returned error: %v", err)
	}
	if !resPT.Valid {
		t.Errorf("ValidateContent(legacy PT).Valid = false, errors: %v", resPT.Errors)
	}
	if resPT.Handoff.Status != "blocked" {
		t.Errorf("legacy PT normalized status = %q, want %q", resPT.Handoff.Status, "blocked")
	}
}

func FuzzParseHandoff(f *testing.F) {
	seeds := []string{
		`FROM: architecture-guardrails
TO: test-writer
DELIVERY_ID: DEL-018
TASK_CODE: TASK-018
STATUS: ok
SCOPE: internal/handoff
FILES: internal/handoff/handoff.go
CONFIRMED: go test ./... PASS
ASSUMPTIONS: none
RISKS: none
SIGNALS:
  SECURITY: no
  SUPPLY_CHAIN: no
  MIGRATION: no
  PERFORMANCE: no
NEXT: dev-implementation
REASON: implementation`,

		`DE: architecture-guardrails
PARA: test-writer
DELIVERY_ID: DEL-018
TASK_CODE: TASK-018
STATUS: bloqueado
ESCOPO: internal/handoff
ARQUIVOS: internal/handoff/handoff.go
CONFIRMADO: go test ./... PASS
ASSUNCOES: nenhuma
RISCOS: nenhum
SINAIS:
  SECURITY: nao
  SUPPLY_CHAIN: nao
  MIGRATION: nao
  PERFORMANCE: nao
PROXIMO: dev-implementation
MOTIVO: implementacao`,

		"```text\nFROM: pm-triage\nTO: architecture-guardrails\nDELIVERY_ID: DEL-001\nSTATUS: ok\nNEXT: architecture-guardrails\nREASON: architecture\n```",
		"",
		"STATUS: invalid\nCONFIRMED: all good\n",
		"FROM: a\nTO: b\nDELIVERY_ID: DEL-999\nSTATUS: ok\nSIGNALS:\n  SECURITY: yes\nSECURITY_REQUIREMENTS: 1. Adversarial\nCONFIRMED: go test\nNEXT: c\nREASON: d\n",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data string) {
		h, err := Parse(data)
		if err == nil && h != nil {
			res := Validate(h)
			if res == nil {
				t.Errorf("Validate() returned nil for parsed handoff")
			}
		}
	})
}
