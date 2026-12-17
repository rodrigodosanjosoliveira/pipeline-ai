package triage

import (
	"slices"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

func TestClassifyType(t *testing.T) {
	tests := []struct {
		name     string
		input    Input
		cfg      *config.Config
		wantType string
	}{
		{
			name:     "hotfix by label",
			input:    Input{Text: "fix critical checkout failure", Labels: []string{"hotfix"}},
			wantType: "hotfix",
		},
		{
			name:     "hotfix by English text",
			input:    Input{Text: "emergency production outage causing HTTP 500"},
			wantType: "hotfix",
		},
		{
			name:     "hotfix by legacy Portuguese text",
			input:    Input{Text: "hotfix urgente em produção para erro 500"},
			wantType: "hotfix",
		},
		{
			name:     "fix by English text",
			input:    Input{Text: "fix bug in configuration parser"},
			wantType: "fix",
		},
		{
			name:     "fix by legacy Portuguese text",
			input:    Input{Text: "corrigir falha no parser de configuração"},
			wantType: "fix",
		},
		{
			name:     "feat by English text",
			input:    Input{Text: "add metrics endpoint to the HTTP server"},
			wantType: "feat",
		},
		{
			name:     "feat by legacy Portuguese text",
			input:    Input{Text: "adicionar endpoint de métricas no servidor HTTP"},
			wantType: "feat",
		},
		{
			name:     "refactor by English text",
			input:    Input{Text: "refactor dashboard package to decouple rendering"},
			wantType: "refactor",
		},
		{
			name:     "refactor by legacy Portuguese text",
			input:    Input{Text: "refatorar pacote dashboard para reduzir duplicação"},
			wantType: "refactor",
		},
		{
			name:     "docs by paths only",
			input:    Input{Paths: []string{"README.md", "docs-ai/01-GLOBAL-INVARIANTS.md"}},
			wantType: "docs",
		},
		{
			name:     "docs by English text",
			input:    Input{Text: "update documentation for CLI flags in README"},
			wantType: "docs",
		},
		{
			name:     "chore by English text",
			input:    Input{Text: "update release workflow in GitHub Actions"},
			wantType: "chore",
		},
		{
			name:     "chore by legacy Portuguese text",
			input:    Input{Text: "manutenção das dependências do projeto"},
			wantType: "chore",
		},
		{
			name:     "unknown by generic English text",
			input:    Input{Text: "adjust stuff"},
			wantType: "unknown",
		},
		{
			name:     "unknown by generic legacy Portuguese text",
			input:    Input{Text: "ajustar coisa"},
			wantType: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, tt.cfg)
			if got.Type != tt.wantType {
				t.Errorf("Classify(%+v).Type = %q, want %q (matched_rules=%v)", tt.input, got.Type, tt.wantType, got.MatchedRules)
			}
		})
	}
}

func TestClassifySecuritySurface(t *testing.T) {
	tests := []struct {
		name  string
		input Input
		cfg   *config.Config
	}{
		{
			name:  "path in SecuritySurfacePaths",
			input: Input{Text: "adjust token validation in internal/auth/jwt.go", Paths: []string{"internal/auth/jwt.go"}},
			cfg: &config.Config{
				SecuritySurfacePaths: []string{"internal/auth"},
			},
		},
		{
			name:  "English security keywords in text",
			input: Input{Text: "add JWT authentication to main API"},
			cfg:   nil,
		},
		{
			name:  "legacy Portuguese security keywords in text",
			input: Input{Text: "adicionar autenticação com criptografia na API principal"},
			cfg:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, tt.cfg)
			if !got.RequireSecurity {
				t.Errorf("Classify(%+v).RequireSecurity = false, want true", tt.input)
			}
			if len(got.SecurityReasons) == 0 {
				t.Errorf("Classify(%+v).SecurityReasons is empty, want at least one reason", tt.input)
			}
			if !slices.Contains(got.SuggestedModules, "security-review") {
				t.Errorf("Classify(%+v).SuggestedModules = %v, want to contain %q", tt.input, got.SuggestedModules, "security-review")
			}
		})
	}
}

func TestClassifySuggestedModules(t *testing.T) {
	tests := []struct {
		name       string
		input      Input
		wantModule string
	}{
		{
			name:       "supply-chain-review by go.mod",
			input:      Input{Text: "update project dependencies", Paths: []string{"go.mod", "go.sum"}},
			wantModule: "supply-chain-review",
		},
		{
			name:       "migration-reviewer by migrations/ path",
			input:      Input{Text: "add audit table", Paths: []string{"migrations/001_init.sql"}},
			wantModule: "migration-reviewer",
		},
		{
			name:       "migration-reviewer by legacy Portuguese text",
			input:      Input{Text: "criar migração para nova tabela de auditoria"},
			wantModule: "migration-reviewer",
		},
		{
			name:       "query-performance by English text with query/index/sql",
			input:      Input{Text: "optimize sql query by adding composite index on orders table"},
			wantModule: "query-performance",
		},
		{
			name:       "query-performance by legacy Portuguese text with índice",
			input:      Input{Text: "criar índice composto na tabela orders"},
			wantModule: "query-performance",
		},
		{
			name:       "release-ops by text with release/tag",
			input:      Input{Text: "prepare release v1.2.0 and publish tag to repository"},
			wantModule: "release-ops",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, nil)
			if !slices.Contains(got.SuggestedModules, tt.wantModule) {
				t.Errorf("Classify(%+v).SuggestedModules = %v, want to contain %q", tt.input, got.SuggestedModules, tt.wantModule)
			}
		})
	}
}

func TestClassifyClarityGate(t *testing.T) {
	tests := []struct {
		name         string
		input        Input
		wantClear    bool
		wantWarnings bool
		wantNeedsLLM bool
		wantType     string
	}{
		{
			name:         "empty text",
			input:        Input{Text: ""},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "text too short (< 15 chars)",
			input:        Input{Text: "fix parser"},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "vague English term without scope",
			input:        Input{Text: "improve system performance"},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "vague legacy Portuguese term without scope",
			input:        Input{Text: "melhorar sistema"},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "clear English request with scope",
			input:        Input{Text: "add -json flag to triage command in cmd/pipeline-ai/main.go"},
			wantClear:    true,
			wantWarnings: false,
			wantNeedsLLM: false,
			wantType:     "feat",
		},
		{
			name:         "clear legacy Portuguese request with scope",
			input:        Input{Text: "adicionar flag -json no comando triage em cmd/pipeline-ai/main.go"},
			wantClear:    true,
			wantWarnings: false,
			wantNeedsLLM: false,
			wantType:     "feat",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, nil)
			if got.ClarityGate.Clear != tt.wantClear {
				t.Errorf("ClarityGate.Clear = %v, want %v (warnings=%v)", got.ClarityGate.Clear, tt.wantClear, got.ClarityGate.Warnings)
			}
			if tt.wantWarnings && len(got.ClarityGate.Warnings) == 0 {
				t.Errorf("ClarityGate.Warnings is empty, want clarity warnings")
			}
			if got.NeedsLLM != tt.wantNeedsLLM {
				t.Errorf("NeedsLLM = %v, want %v", got.NeedsLLM, tt.wantNeedsLLM)
			}
			if tt.wantType != "" && got.Type != tt.wantType {
				t.Errorf("Type = %q, want %q", got.Type, tt.wantType)
			}
		})
	}
}
