package triage

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

// Input representa os dados de entrada de uma demanda para triagem determinística.
type Input struct {
	Text   string   `json:"text"`
	Paths  []string `json:"paths,omitempty"`
	Labels []string `json:"labels,omitempty"`
}

// ClarityResult representa o resultado do gate determinístico de clareza.
type ClarityResult struct {
	Clear    bool     `json:"clear"`
	Warnings []string `json:"warnings,omitempty"`
}

// Result representa a classificação determinística completa da demanda.
type Result struct {
	Type             string        `json:"type"`
	RequireSecurity  bool          `json:"require_security"`
	SecurityReasons  []string      `json:"security_reasons,omitempty"`
	SuggestedModules []string      `json:"suggested_modules,omitempty"`
	SuggestedSkills  []string      `json:"suggested_skills"`
	ClarityGate      ClarityResult `json:"clarity_gate"`
	NeedsLLM         bool          `json:"needs_llm"`
	MatchedRules     []string      `json:"matched_rules,omitempty"`
}

var securityKeywords = []string{
	"auth",
	"autentic",
	"token",
	"jwt",
	"secret",
	"cripto",
	"crypto",
	"tls",
	"oauth",
	"rbac",
	"permiss",
	"security",
	"seguran",
	".github/workflows",
}

var vagueTerms = []string{
	"melhorar",
	"arrumar",
	"otimizar",
	"ajustar coisa",
}

// Classify executa a classificação híbrida determinística (zero-token) de uma demanda.
func Classify(in Input, cfg *config.Config) Result {
	text := strings.TrimSpace(in.Text)
	lowerText := strings.ToLower(text)
	paths := normalizeSlice(in.Paths)
	labels := normalizeSlice(in.Labels)

	res := Result{
		Type: "unknown",
		ClarityGate: ClarityResult{
			Clear: true,
		},
	}

	// 1. Classificação de tipo (labels -> paths docs -> keywords no texto)
	res.Type = classifyType(lowerText, paths, labels, &res.MatchedRules)

	// 2. Detecção de superfície de segurança
	detectSecurity(lowerText, paths, cfg, &res)

	// 3. Sugestão de módulos opcionais
	detectModules(lowerText, paths, &res)

	// 4. Sugestão de skills da esteira
	res.SuggestedSkills = buildSuggestedSkills(res.Type, res.RequireSecurity, res.SuggestedModules)

	// 5. Gate de clareza determinístico
	evaluateClarity(text, lowerText, paths, labels, &res)

	// 6. Flag de fallback para LLM
	res.NeedsLLM = res.Type == "unknown" || !res.ClarityGate.Clear

	return res
}

func classifyType(lowerText string, paths, labels []string, matched *[]string) string {
	// 1a. Labels têm prioridade máxima
	for _, lbl := range labels {
		switch lbl {
		case "hotfix":
			*matched = appendUnique(*matched, "label:hotfix")
			return "hotfix"
		case "fix", "bug":
			*matched = appendUnique(*matched, "label:"+lbl)
			return "fix"
		case "feat", "feature", "enhancement":
			*matched = appendUnique(*matched, "label:"+lbl)
			return "feat"
		case "refactor":
			*matched = appendUnique(*matched, "label:refactor")
			return "refactor"
		case "docs", "documentation":
			*matched = appendUnique(*matched, "label:"+lbl)
			return "docs"
		case "chore", "ci", "build", "deps":
			*matched = appendUnique(*matched, "label:"+lbl)
			return "chore"
		}
	}

	// 1b. Todos os paths são documentação (.md ou docs-ai/)
	if len(paths) > 0 && allDocsPaths(paths) {
		*matched = appendUnique(*matched, "paths:docs")
		return "docs"
	}

	// 1c. Keywords no texto
	type rule struct {
		typ      string
		keywords []string
	}
	rules := []rule{
		{
			typ:      "hotfix",
			keywords: []string{"hotfix", "emergencia", "emergência", "urgente em produção", "urgente em producao", "incidente crítico", "incidente critico"},
		},
		{
			typ:      "fix",
			keywords: []string{"corrigir", "correção", "correcao", "bug", "fix", "falha", "erro", "crash", "panic", "regressão", "regressao"},
		},
		{
			typ:      "refactor",
			keywords: []string{"refatorar", "refatoração", "refatoracao", "refactor", "reestruturar", "desacoplar"},
		},
		{
			typ:      "feat",
			keywords: []string{"adicionar", "criar", "implementar", "feat", "feature", "novo ", "nova ", "suporte a", "suportar", "expor"},
		},
		{
			typ:      "chore",
			keywords: []string{"chore", "workflow", "github actions", "ci/cd", "dependência", "dependencia", "dependências", "dependencias", "bump", "manutenção", "manutencao"},
		},
		{
			typ:      "docs",
			keywords: []string{"documentar", "documentação", "documentacao", "readme", "docs"},
		},
	}

	for _, r := range rules {
		for _, kw := range r.keywords {
			if strings.Contains(lowerText, kw) {
				*matched = appendUnique(*matched, "text:"+kw)
				return r.typ
			}
		}
	}

	return "unknown"
}

func allDocsPaths(paths []string) bool {
	for _, p := range paths {
		norm := normalizePath(p)
		if strings.HasSuffix(norm, ".md") || strings.HasPrefix(norm, "docs-ai/") || strings.HasPrefix(norm, "docs/") {
			continue
		}
		return false
	}
	return true
}

func detectSecurity(lowerText string, paths []string, cfg *config.Config, res *Result) {
	if cfg != nil && len(cfg.SecuritySurfacePaths) > 0 {
		for _, p := range paths {
			normP := normalizePath(p)
			for _, surf := range cfg.SecuritySurfacePaths {
				normS := normalizePath(surf)
				if normS == "" {
					continue
				}
				if strings.HasPrefix(normP, normS) || strings.Contains(normP, normS) {
					res.RequireSecurity = true
					res.SecurityReasons = appendUnique(res.SecurityReasons, fmt.Sprintf("path %q toca superfície de segurança %q", p, surf))
					res.MatchedRules = appendUnique(res.MatchedRules, "security:path:"+normS)
				}
			}
		}
	}

	for _, p := range paths {
		normP := normalizePath(p)
		if strings.Contains(normP, ".github/workflows") {
			res.RequireSecurity = true
			res.SecurityReasons = appendUnique(res.SecurityReasons, fmt.Sprintf("path %q altera workflow de CI/CD", p))
			res.MatchedRules = appendUnique(res.MatchedRules, "security:path:.github/workflows")
		}
	}

	for _, kw := range securityKeywords {
		if strings.Contains(lowerText, kw) {
			res.RequireSecurity = true
			res.SecurityReasons = appendUnique(res.SecurityReasons, fmt.Sprintf("texto contém termo de segurança %q", kw))
			res.MatchedRules = appendUnique(res.MatchedRules, "security:text:"+kw)
		}
	}

	if res.RequireSecurity {
		res.SuggestedModules = appendUnique(res.SuggestedModules, "security-review")
	}
}

func detectModules(lowerText string, paths []string, res *Result) {
	// supply-chain-review
	for _, p := range paths {
		base := filepath.Base(normalizePath(p))
		if base == "go.mod" || base == "go.sum" {
			res.SuggestedModules = appendUnique(res.SuggestedModules, "supply-chain-review")
			res.MatchedRules = appendUnique(res.MatchedRules, "module:supply-chain-review")
			break
		}
	}
	if strings.Contains(lowerText, "go.mod") || strings.Contains(lowerText, "go.sum") {
		res.SuggestedModules = appendUnique(res.SuggestedModules, "supply-chain-review")
		res.MatchedRules = appendUnique(res.MatchedRules, "module:supply-chain-review")
	}

	// migration-reviewer
	for _, p := range paths {
		normP := normalizePath(p)
		if strings.Contains(normP, "migrations/") || strings.Contains(normP, "migration") {
			res.SuggestedModules = appendUnique(res.SuggestedModules, "migration-reviewer")
			res.MatchedRules = appendUnique(res.MatchedRules, "module:migration-reviewer")
			break
		}
	}
	if strings.Contains(lowerText, "migration") || strings.Contains(lowerText, "migração") || strings.Contains(lowerText, "migracao") {
		res.SuggestedModules = appendUnique(res.SuggestedModules, "migration-reviewer")
		res.MatchedRules = appendUnique(res.MatchedRules, "module:migration-reviewer")
	}

	// query-performance
	for _, kw := range []string{"sql", "query", "index", "n+1"} {
		if strings.Contains(lowerText, kw) {
			res.SuggestedModules = appendUnique(res.SuggestedModules, "query-performance")
			res.MatchedRules = appendUnique(res.MatchedRules, "module:query-performance")
			break
		}
	}

	// release-ops
	for _, kw := range []string{"release", "tag", "changelog", "semver"} {
		if strings.Contains(lowerText, kw) {
			res.SuggestedModules = appendUnique(res.SuggestedModules, "release-ops")
			res.MatchedRules = appendUnique(res.MatchedRules, "module:release-ops")
			break
		}
	}
}

func buildSuggestedSkills(typ string, requireSecurity bool, modules []string) []string {
	if typ == "docs" && !requireSecurity {
		return []string{"pm-triage", "docs-update", "git-delivery"}
	}

	skills := []string{
		"pm-triage",
		"architecture-guardrails",
		"test-writer",
		"dev-implementation",
		"code-reviewer",
	}
	for _, m := range modules {
		skills = appendUnique(skills, m)
	}
	skills = append(skills, "qa-validation", "docs-update", "git-delivery")
	return skills
}

func evaluateClarity(text, lowerText string, paths, labels []string, res *Result) {
	if text == "" && len(paths) == 0 && len(labels) == 0 {
		res.ClarityGate.Clear = false
		res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, "descrição da demanda está vazia e sem paths ou labels")
	} else if text != "" && len([]rune(text)) < 15 && len(paths) == 0 {
		res.ClarityGate.Clear = false
		res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, "descrição muito curta (< 15 caracteres); informe escopo e objetivo")
	}

	if len(paths) == 0 && text != "" {
		words := strings.Fields(lowerText)
		hasPathHint := strings.Contains(lowerText, "/") || strings.Contains(lowerText, ".go") || strings.Contains(lowerText, ".md")
		for _, term := range vagueTerms {
			if strings.Contains(lowerText, term) && !hasPathHint && len(words) <= 4 {
				res.ClarityGate.Clear = false
				res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, fmt.Sprintf("termo vago %q sem escopo ou arquivos específicos", term))
				break
			}
		}
	}

	if res.Type == "unknown" {
		res.ClarityGate.Clear = false
		res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, "tipo da demanda não pôde ser determinado deterministicamente")
	}
}

func normalizeSlice(in []string) []string {
	var out []string
	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			out = append(out, strings.ToLower(trimmed))
		}
	}
	return out
}

func normalizePath(p string) string {
	p = strings.TrimSpace(strings.ToLower(p))
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "./")
	return p
}

func appendUnique(slice []string, item string) []string {
	if slices.Contains(slice, item) {
		return slice
	}
	return append(slice, item)
}
