package handoff

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Signals represents the handoff routing signals.
type Signals struct {
	Security    bool `json:"security"`
	SupplyChain bool `json:"supply_chain"`
	Migration   bool `json:"migration"`
	Performance bool `json:"performance"`
}

// Handoff represents the structured fields of a handoff contract between agents/skills.
type Handoff struct {
	From                 string   `json:"from"`
	To                   string   `json:"to"`
	DeliveryID           string   `json:"delivery_id"`
	TaskCode             string   `json:"task_code,omitempty"`
	Status               string   `json:"status"`
	Scope                string   `json:"scope"`
	Files                []string `json:"files"`
	SecurityRequirements string   `json:"security_requirements,omitempty"`
	Confirmed            string   `json:"confirmed"`
	Assumptions          string   `json:"assumptions"`
	Risks                string   `json:"risks"`
	Signals              Signals  `json:"signals"`
	Next                 string   `json:"next"`
	Reason               string   `json:"reason"`
}

// ValidationResult represents the result of validating handoff integrity and rules.
type ValidationResult struct {
	Valid    bool     `json:"valid"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Handoff  *Handoff `json:"handoff,omitempty"`
}

var recognizedKeys = map[string]string{
	// Canonical English keys
	"FROM":                  "FROM",
	"TO":                    "TO",
	"DELIVERY_ID":           "DELIVERY_ID",
	"TASK_CODE":             "TASK_CODE",
	"STATUS":                "STATUS",
	"SCOPE":                 "SCOPE",
	"FILES":                 "FILES",
	"SECURITY_REQUIREMENTS": "SECURITY_REQUIREMENTS",
	"CONFIRMED":             "CONFIRMED",
	"ASSUMPTIONS":           "ASSUMPTIONS",
	"RISKS":                 "RISKS",
	"SIGNALS":               "SIGNALS",
	"NEXT":                  "NEXT",
	"REASON":                "REASON",

	// Legacy Portuguese alias keys for backward compatibility
	"DE":                   "FROM",
	"PARA":                 "TO",
	"ESCOPO":               "SCOPE",
	"ARQUIVOS":             "FILES",
	"REQUISITOS_SEGURANCA": "SECURITY_REQUIREMENTS",
	"CONFIRMADO":           "CONFIRMED",
	"ASSUNCOES":            "ASSUMPTIONS",
	"RISCOS":               "RISKS",
	"SINAIS":               "SIGNALS",
	"PROXIMO":              "NEXT",
	"MOTIVO":               "REASON",
}

var evasivePhrases = map[string]bool{
	// English evasive phrases
	"ok":                true,
	"all good":          true,
	"all set":           true,
	"looks good":        true,
	"lgtm":              true,
	"tested":            true,
	"none":              true,
	"verified":          true,
	"verified and ok":   true,
	"passed":            true,
	"pass":              true,
	"success":           true,
	"done":              true,
	"completed":         true,
	"ready":             true,
	"validated":         true,
	"nothing to report": true,
	"n/a":               true,
	"not applicable":    true,
	"tests ok":          true,
	"tests pass":        true,
	"tests passed":      true,
	"works":             true,
	"it works":          true,

	// Legacy Portuguese evasive phrases
	"tudo certo":           true,
	"tudo ok":              true,
	"testado":              true,
	"testada":              true,
	"testados":             true,
	"testadas":             true,
	"nenhum":               true,
	"nenhuma":              true,
	"verificado":           true,
	"verificada":           true,
	"verifiquei":           true,
	"verifiquei e esta ok": true,
	"verifiquei e está ok": true,
	"verificado e ok":      true,
	"verificado e está ok": true,
	"verificado e esta ok": true,
	"esta ok":              true,
	"está ok":              true,
	"passou":               true,
	"passaram":             true,
	"sucesso":              true,
	"feito":                true,
	"concluido":            true,
	"concluído":            true,
	"pronto":               true,
	"validei":              true,
	"validado":             true,
	"validada":             true,
	"nada a declarar":      true,
	"nao se aplica":        true,
	"não se aplica":        true,
	"testes ok":            true,
}

func parseBool(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "yes", "true", "y", "1", "sim", "s":
		return true
	default:
		return false
	}
}

func parseInlineSignals(val string, sig *Signals) {
	parts := strings.Split(val, ",")
	for _, p := range parts {
		kv := strings.SplitN(strings.TrimSpace(p), ":", 2)
		if len(kv) == 2 {
			k := strings.ToUpper(strings.TrimSpace(kv[0]))
			v := parseBool(kv[1])
			switch k {
			case "SECURITY":
				sig.Security = v
			case "SUPPLY_CHAIN":
				sig.SupplyChain = v
			case "MIGRATION":
				sig.Migration = v
			case "PERFORMANCE":
				sig.Performance = v
			}
		}
	}
}

func cleanMarkdownFences(content string) string {
	s := strings.TrimSpace(content)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if strings.HasSuffix(s, "```") {
			s = strings.TrimSuffix(s, "```")
		}
		s = strings.TrimSpace(s)
		return s
	}

	if strings.Contains(s, "```") {
		start := strings.Index(s, "```")
		afterStart := s[start+3:]
		if firstNL := strings.Index(afterStart, "\n"); firstNL != -1 {
			body := afterStart[firstNL+1:]
			if end := strings.Index(body, "```"); end != -1 {
				inner := strings.TrimSpace(body[:end])
				if strings.Contains(inner, "FROM:") || strings.Contains(inner, "DE:") || strings.Contains(inner, "STATUS:") {
					return inner
				}
			}
		}
	}

	return s
}

func isEvasiveEvidence(text string) bool {
	clean := strings.ToLower(strings.TrimSpace(text))
	clean = strings.Trim(clean, ".!?,;:- \t\r\n")

	if evasivePhrases[clean] {
		return true
	}

	if len(clean) < 10 {
		return true
	}

	hasCommandOrTool := strings.Contains(clean, "go ") ||
		strings.Contains(clean, "git ") ||
		strings.Contains(clean, "cat ") ||
		strings.Contains(clean, "grep ") ||
		strings.Contains(clean, "wc ") ||
		strings.Contains(clean, "curl ") ||
		strings.Contains(clean, "diff ") ||
		strings.Contains(clean, "make ") ||
		strings.Contains(clean, "gofmt") ||
		strings.Contains(clean, "govulncheck")

	hasPathOrFile := strings.Contains(clean, "/") ||
		strings.Contains(clean, "\\") ||
		strings.Contains(clean, ".go") ||
		strings.Contains(clean, ".md") ||
		strings.Contains(clean, ".json")

	hasExecutionArtifact := strings.Contains(text, "PASS") ||
		strings.Contains(text, "FAIL") ||
		strings.Contains(clean, "exit") ||
		strings.Contains(clean, "status") ||
		strings.Contains(clean, "test") ||
		strings.Contains(clean, "teste") ||
		strings.Contains(clean, "line") ||
		strings.Contains(clean, "linha") ||
		strings.Contains(clean, "time") ||
		strings.Contains(clean, "tempo") ||
		strings.Contains(clean, "%")

	if !hasCommandOrTool && !hasPathOrFile {
		hasDigits := false
		for _, r := range clean {
			if unicode.IsDigit(r) {
				hasDigits = true
				break
			}
		}
		if !hasDigits || !hasExecutionArtifact {
			return true
		}
	}

	return false
}

// Parse extracts the structured fields from a text handoff (plain or wrapped in a markdown code fence).
func Parse(content string) (*Handoff, error) {
	clean := cleanMarkdownFences(content)
	if strings.TrimSpace(clean) == "" {
		return nil, errors.New("empty handoff content")
	}

	h := &Handoff{
		Files: make([]string, 0),
	}

	lines := strings.Split(clean, "\n")
	currentField := ""
	foundAnyKey := false

	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		trimmedLine := strings.TrimSpace(line)

		if strings.HasPrefix(trimmedLine, "```") {
			continue
		}

		if currentField == "SIGNALS" || strings.HasPrefix(trimmedLine, "SECURITY:") || strings.HasPrefix(trimmedLine, "SUPPLY_CHAIN:") || strings.HasPrefix(trimmedLine, "MIGRATION:") || strings.HasPrefix(trimmedLine, "PERFORMANCE:") {
			parts := strings.SplitN(trimmedLine, ":", 2)
			if len(parts) == 2 {
				k := strings.ToUpper(strings.TrimSpace(parts[0]))
				v := strings.TrimSpace(parts[1])
				switch k {
				case "SECURITY":
					h.Signals.Security = parseBool(v)
					foundAnyKey = true
					continue
				case "SUPPLY_CHAIN":
					h.Signals.SupplyChain = parseBool(v)
					foundAnyKey = true
					continue
				case "MIGRATION":
					h.Signals.Migration = parseBool(v)
					foundAnyKey = true
					continue
				case "PERFORMANCE":
					h.Signals.Performance = parseBool(v)
					foundAnyKey = true
					continue
				}
			}
		}

		parts := strings.SplitN(trimmedLine, ":", 2)
		if len(parts) == 2 {
			k := strings.ToUpper(strings.TrimSpace(parts[0]))
			if canonicalKey, ok := recognizedKeys[k]; ok {
				currentField = canonicalKey
				foundAnyKey = true
				val := strings.TrimSpace(parts[1])

				switch canonicalKey {
				case "FROM":
					h.From = val
				case "TO":
					h.To = val
				case "DELIVERY_ID":
					h.DeliveryID = val
				case "TASK_CODE":
					h.TaskCode = val
				case "STATUS":
					st := strings.ToLower(val)
					if st == "bloqueado" {
						st = "blocked"
					}
					h.Status = st
				case "SCOPE":
					h.Scope = val
				case "FILES":
					if val != "" {
						for _, item := range strings.Split(val, ",") {
							item = strings.TrimSpace(item)
							if item != "" {
								h.Files = append(h.Files, item)
							}
						}
					}
				case "SECURITY_REQUIREMENTS":
					h.SecurityRequirements = val
				case "CONFIRMED":
					h.Confirmed = val
				case "ASSUMPTIONS":
					h.Assumptions = val
				case "RISKS":
					h.Risks = val
				case "SIGNALS":
					if val != "" {
						parseInlineSignals(val, &h.Signals)
					}
				case "NEXT":
					h.Next = val
				case "REASON":
					h.Reason = val
				}
				continue
			}
		}

		if trimmedLine == "" {
			continue
		}

		switch currentField {
		case "FILES":
			item := strings.TrimPrefix(trimmedLine, "-")
			item = strings.TrimPrefix(item, "*")
			item = strings.TrimSpace(item)
			if item != "" {
				h.Files = append(h.Files, item)
			}
		case "CONFIRMED":
			if h.Confirmed == "" {
				h.Confirmed = trimmedLine
			} else {
				h.Confirmed += "\n" + trimmedLine
			}
		case "SECURITY_REQUIREMENTS":
			if h.SecurityRequirements == "" {
				h.SecurityRequirements = trimmedLine
			} else {
				h.SecurityRequirements += "\n" + trimmedLine
			}
		case "ASSUMPTIONS":
			if h.Assumptions == "" {
				h.Assumptions = trimmedLine
			} else {
				h.Assumptions += "\n" + trimmedLine
			}
		case "RISKS":
			if h.Risks == "" {
				h.Risks = trimmedLine
			} else {
				h.Risks += "\n" + trimmedLine
			}
		case "SCOPE":
			if h.Scope == "" {
				h.Scope = trimmedLine
			} else {
				h.Scope += " " + trimmedLine
			}
		case "REASON":
			if h.Reason == "" {
				h.Reason = trimmedLine
			} else {
				h.Reason += " " + trimmedLine
			}
		}
	}

	if !foundAnyKey {
		return nil, errors.New("no recognized handoff keys found in content")
	}

	return h, nil
}

// Validate checks integrity rules and invariants on a parsed handoff.
func Validate(h *Handoff) *ValidationResult {
	res := &ValidationResult{
		Valid:    true,
		Errors:   make([]string, 0),
		Warnings: make([]string, 0),
		Handoff:  h,
	}

	if h == nil {
		res.Valid = false
		res.Errors = append(res.Errors, "handoff is nil")
		return res
	}

	if strings.TrimSpace(h.From) == "" {
		res.Errors = append(res.Errors, "FROM field is required")
	}
	if strings.TrimSpace(h.To) == "" {
		res.Errors = append(res.Errors, "TO field is required")
	}
	if strings.TrimSpace(h.DeliveryID) == "" {
		res.Errors = append(res.Errors, "DELIVERY_ID field is required")
	}
	if strings.TrimSpace(h.Next) == "" {
		res.Errors = append(res.Errors, "NEXT field is required")
	}
	if strings.TrimSpace(h.Reason) == "" {
		res.Errors = append(res.Errors, "REASON field is required")
	}

	statusLower := strings.ToLower(strings.TrimSpace(h.Status))
	if statusLower == "" {
		res.Errors = append(res.Errors, "STATUS field is required")
	} else if statusLower != "ok" && statusLower != "blocked" {
		res.Errors = append(res.Errors, fmt.Sprintf("invalid STATUS field: %q (allowed values: 'ok' or 'blocked')", h.Status))
	}

	trimmedConf := strings.TrimSpace(h.Confirmed)
	if trimmedConf == "" {
		res.Errors = append(res.Errors, "CONFIRMED field is required and must contain real evidence of executed commands and gates")
	} else if isEvasiveEvidence(trimmedConf) {
		res.Errors = append(res.Errors, "insufficient evidence in CONFIRMED: generic or evasive responses are not allowed; provide real command outputs, file paths, or executed tests")
	}

	if h.Signals.Security && strings.TrimSpace(h.SecurityRequirements) == "" {
		res.Errors = append(res.Errors, "SECURITY_REQUIREMENTS field is required when the SECURITY signal is enabled (SECURITY: yes)")
	}

	if len(res.Errors) > 0 {
		res.Valid = false
	}

	return res
}

// ValidateContent parses and validates raw handoff content.
func ValidateContent(content string) (*ValidationResult, error) {
	h, err := Parse(content)
	if err != nil {
		return &ValidationResult{
			Valid:  false,
			Errors: []string{fmt.Sprintf("failed to parse handoff: %v", err)},
		}, err
	}
	res := Validate(h)
	return res, nil
}
