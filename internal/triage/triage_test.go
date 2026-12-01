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
			name:     "hotfix por label",
			input:    Input{Text: "corrigir falha critica no checkout", Labels: []string{"hotfix"}},
			wantType: "hotfix",
		},
		{
			name:     "hotfix por texto",
			input:    Input{Text: "hotfix urgente em produção para erro 500"},
			wantType: "hotfix",
		},
		{
			name:     "fix por texto",
			input:    Input{Text: "corrigir bug no parser de configuração"},
			wantType: "fix",
		},
		{
			name:     "feat por texto",
			input:    Input{Text: "adicionar endpoint de métricas no servidor HTTP"},
			wantType: "feat",
		},
		{
			name:     "refactor por texto",
			input:    Input{Text: "refatorar pacote dashboard para reduzir duplicação"},
			wantType: "refactor",
		},
		{
			name:     "docs apenas por paths",
			input:    Input{Paths: []string{"README.md", "docs-ai/01-INVARIANTES-GLOBAIS.md"}},
			wantType: "docs",
		},
		{
			name:     "chore por texto",
			input:    Input{Text: "atualizar workflow de release no GitHub Actions"},
			wantType: "chore",
		},
		{
			name:     "unknown por texto genérico",
			input:    Input{Text: "ajustar coisa"},
			wantType: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, tt.cfg)
			if got.Type != tt.wantType {
				t.Errorf("Classify(%+v).Type = %q, esperado %q (matched_rules=%v)", tt.input, got.Type, tt.wantType, got.MatchedRules)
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
			name:  "path em SecuritySurfacePaths",
			input: Input{Text: "ajustar validação de token em internal/auth/jwt.go", Paths: []string{"internal/auth/jwt.go"}},
			cfg: &config.Config{
				SecuritySurfacePaths: []string{"internal/auth"},
			},
		},
		{
			name:  "keywords de segurança no texto",
			input: Input{Text: "adicionar autenticação JWT na API principal"},
			cfg:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, tt.cfg)
			if !got.RequireSecurity {
				t.Errorf("Classify(%+v).RequireSecurity = false, esperado true", tt.input)
			}
			if len(got.SecurityReasons) == 0 {
				t.Errorf("Classify(%+v).SecurityReasons vazio, esperado pelo menos um motivo", tt.input)
			}
			if !slices.Contains(got.SuggestedModules, "security-review") {
				t.Errorf("Classify(%+v).SuggestedModules = %v, esperado conter %q", tt.input, got.SuggestedModules, "security-review")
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
			name:       "supply-chain-review por go.mod",
			input:      Input{Text: "atualizar dependências do projeto", Paths: []string{"go.mod", "go.sum"}},
			wantModule: "supply-chain-review",
		},
		{
			name:       "migration-reviewer por migrations/",
			input:      Input{Text: "adicionar tabela de auditoria", Paths: []string{"migrations/001_init.sql"}},
			wantModule: "migration-reviewer",
		},
		{
			name:       "query-performance por texto com query/index/sql",
			input:      Input{Text: "otimizar query sql adicionando index composto na tabela orders"},
			wantModule: "query-performance",
		},
		{
			name:       "release-ops por texto com release/tag",
			input:      Input{Text: "preparar release v1.2.0 e publicar tag no repositório"},
			wantModule: "release-ops",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Classify(tt.input, nil)
			if !slices.Contains(got.SuggestedModules, tt.wantModule) {
				t.Errorf("Classify(%+v).SuggestedModules = %v, esperado conter %q", tt.input, got.SuggestedModules, tt.wantModule)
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
			name:         "texto vazio",
			input:        Input{Text: ""},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "texto muito curto (< 15 chars)",
			input:        Input{Text: "fix parser"},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "termo vago sem escopo",
			input:        Input{Text: "melhorar sistema"},
			wantClear:    false,
			wantWarnings: true,
			wantNeedsLLM: true,
		},
		{
			name:         "demanda clara com escopo",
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
				t.Errorf("ClarityGate.Clear = %v, esperado %v (warnings=%v)", got.ClarityGate.Clear, tt.wantClear, got.ClarityGate.Warnings)
			}
			if tt.wantWarnings && len(got.ClarityGate.Warnings) == 0 {
				t.Errorf("ClarityGate.Warnings vazio, esperado avisos de clareza")
			}
			if got.NeedsLLM != tt.wantNeedsLLM {
				t.Errorf("NeedsLLM = %v, esperado %v", got.NeedsLLM, tt.wantNeedsLLM)
			}
			if tt.wantType != "" && got.Type != tt.wantType {
				t.Errorf("Type = %q, esperado %q", got.Type, tt.wantType)
			}
		})
	}
}
