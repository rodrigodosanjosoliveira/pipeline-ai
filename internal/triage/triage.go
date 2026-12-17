package triage

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

// Input represents the input data of a request for deterministic triage.
type Input struct {
	Text   string   `json:"text"`
	Paths  []string `json:"paths,omitempty"`
	Labels []string `json:"labels,omitempty"`
}

// ClarityResult represents the result of the deterministic clarity gate.
type ClarityResult struct {
	Clear    bool     `json:"clear"`
	Warnings []string `json:"warnings,omitempty"`
}

// Result represents the full deterministic classification of a request.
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
	// English keywords
	"auth",
	"token",
	"jwt",
	"secret",
	"crypto",
	"encrypt",
	"tls",
	"oauth",
	"rbac",
	"permiss",
	"security",
	"password",
	"credential",
	".github/workflows",
	// Portuguese fallback aliases
	"autentic",
	"cripto",
	"seguran",
}

var vagueTerms = []string{
	// English terms
	"improve",
	"optimize",
	"fix stuff",
	"fix things",
	"adjust stuff",
	"tweak stuff",
	"make better",
	// Portuguese fallback aliases
	"melhorar",
	"arrumar",
	"otimizar",
	"ajustar coisa",
}

// Classify runs the hybrid deterministic (zero-token) classification of a request.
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

	// 1. Type classification (labels -> docs paths -> text keywords)
	res.Type = classifyType(lowerText, paths, labels, &res.MatchedRules)

	// 2. Security surface detection
	detectSecurity(lowerText, paths, cfg, &res)

	// 3. Optional module suggestions
	detectModules(lowerText, paths, &res)

	// 4. Pipeline skill suggestions
	res.SuggestedSkills = buildSuggestedSkills(res.Type, res.RequireSecurity, res.SuggestedModules)

	// 5. Deterministic clarity gate
	evaluateClarity(text, lowerText, paths, labels, &res)

	// 6. LLM fallback flag
	res.NeedsLLM = res.Type == "unknown" || !res.ClarityGate.Clear

	return res
}

func classifyType(lowerText string, paths, labels []string, matched *[]string) string {
	// 1a. Labels have highest priority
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

	// 1b. All paths are documentation (.md, docs-ai/, or docs/)
	if len(paths) > 0 && allDocsPaths(paths) {
		*matched = appendUnique(*matched, "paths:docs")
		return "docs"
	}

	// 1c. Keywords in text (English first, Portuguese fallback aliases)
	type rule struct {
		typ      string
		keywords []string
	}
	rules := []rule{
		{
			typ: "hotfix",
			keywords: []string{
				// English
				"hotfix", "emergency", "urgent in production", "critical incident", "production outage",
				// Portuguese fallback aliases
				"emergencia", "emergência", "urgente em produção", "urgente em producao", "incidente crítico", "incidente critico",
			},
		},
		{
			typ: "fix",
			keywords: []string{
				// English
				"fix", "bug", "error", "failure", "crash", "panic", "regression", "broken",
				// Portuguese fallback aliases
				"corrigir", "correção", "correcao", "falha", "erro", "regressão", "regressao",
			},
		},
		{
			typ: "refactor",
			keywords: []string{
				// English
				"refactor", "restructure", "decouple", "clean up", "cleanup", "simplify",
				// Portuguese fallback aliases
				"refatorar", "refatoração", "refatoracao", "reestruturar", "desacoplar",
			},
		},
		{
			typ: "feat",
			keywords: []string{
				// English
				"feat", "feature", "add ", "create", "implement", "new ", "support for", "support ", "expose",
				// Portuguese fallback aliases
				"adicionar", "criar", "implementar", "novo ", "nova ", "suporte a", "suportar", "expor",
			},
		},
		{
			typ: "chore",
			keywords: []string{
				// English
				"chore", "workflow", "github actions", "ci/cd", "dependency", "dependencies", "bump", "maintenance", "upgrade",
				// Portuguese fallback aliases
				"dependência", "dependencia", "dependências", "dependencias", "manutenção", "manutencao",
			},
		},
		{
			typ: "docs",
			keywords: []string{
				// English
				"docs", "documentation", "document", "readme",
				// Portuguese fallback aliases
				"documentar", "documentação", "documentacao",
			},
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
					res.SecurityReasons = appendUnique(res.SecurityReasons, fmt.Sprintf("path %q touches security surface %q", p, surf))
					res.MatchedRules = appendUnique(res.MatchedRules, "security:path:"+normS)
				}
			}
		}
	}

	for _, p := range paths {
		normP := normalizePath(p)
		if strings.Contains(normP, ".github/workflows") {
			res.RequireSecurity = true
			res.SecurityReasons = appendUnique(res.SecurityReasons, fmt.Sprintf("path %q modifies CI/CD workflow", p))
			res.MatchedRules = appendUnique(res.MatchedRules, "security:path:.github/workflows")
		}
	}

	for _, kw := range securityKeywords {
		if strings.Contains(lowerText, kw) {
			res.RequireSecurity = true
			res.SecurityReasons = appendUnique(res.SecurityReasons, fmt.Sprintf("text contains security keyword %q", kw))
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

	// migration-reviewer (English first, Portuguese fallback aliases)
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

	// query-performance (English first, Portuguese fallback aliases)
	for _, kw := range []string{"sql", "query", "index", "n+1", "índice", "indice"} {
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
		res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, "request description is empty and no paths or labels were provided")
	} else if text != "" && len([]rune(text)) < 15 && len(paths) == 0 {
		res.ClarityGate.Clear = false
		res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, "description is too short (< 15 characters); please provide scope and objective")
	}

	if len(paths) == 0 && text != "" {
		words := strings.Fields(lowerText)
		hasPathHint := strings.Contains(lowerText, "/") || strings.Contains(lowerText, ".go") || strings.Contains(lowerText, ".md")
		for _, term := range vagueTerms {
			if strings.Contains(lowerText, term) && !hasPathHint && len(words) <= 4 {
				res.ClarityGate.Clear = false
				res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, fmt.Sprintf("vague term %q without specific scope or target files", term))
				break
			}
		}
	}

	if res.Type == "unknown" {
		res.ClarityGate.Clear = false
		res.ClarityGate.Warnings = appendUnique(res.ClarityGate.Warnings, "request type could not be determined deterministically")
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
