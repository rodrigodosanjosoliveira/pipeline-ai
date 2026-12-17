// Package report parses and validates delivery reports.
//
// Front matter is parsed by a lightweight custom parser restricted to "key: value"
// pairs in order to keep the module free of external dependencies (see D-17 and D-19).
package report

import (
	"bufio"
	"fmt"
	"regexp"
	"strings"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

// Report represents a parsed delivery report.
type Report struct {
	Front    map[string]string
	Sections map[string]string // canonical normalized heading -> body
	Order    []string          // headings in order of appearance
	Body     string
}

// Finding represents a validation issue.
type Finding struct {
	Level   string // "ERROR" or "WARNING"
	Message string
}

func (f Finding) String() string { return f.Level + ": " + f.Message }

// Markers that must not survive into a finished delivery.
//
// Matching is performed on whole words rather than substrings. An earlier version
// used strings.Contains and rejected valid Portuguese prose because "todos"
// contains "todo" and "independente" contains "pendente".
//
// Code convention markers (TODO, FIXME) match uppercase only: that is how they
// appear in code comments, and requiring uppercase avoids false positives with
// common words such as Portuguese "todo".
var codeMarkerRE = regexp.MustCompile(`\b(TODO|TBD|FIXME|XXX|HACK|WIP)\b`)

// Placeholder filler phrases, matched case-insensitively on whole words
// (supports both English and legacy Portuguese phrases).
var fillerRE = regexp.MustCompile(`(?i)\b(to be defined|to be filled|fill here|describe here|insert here|placeholder|lorem ipsum|a definir|a preencher|preencher aqui|descreva aqui)\b`)

// requiredFront lists the front matter fields required in every delivery report.
var requiredFront = []string{"delivery_id", "task_code", "title", "status"}

// alwaysSections lists the canonical section names required regardless of flags.
var alwaysSections = []string{
	"context",
	"scope",
	"implementation",
	"tests",
	"code review",
	"final checklist",
}

// sectionAliases maps legacy Portuguese normalized headings to canonical English keys.
var sectionAliases = map[string]string{
	"contexto":      "context",
	"escopo":        "scope",
	"implementacao": "implementation",
	"testes":        "tests",
}

// conditionalSections maps a front matter flag to the section it requires.
var conditionalSections = map[string]string{
	"require_security":    "security",
	"require_migration":   "migration",
	"require_performance": "performance",
}

// Parse reads and parses the raw contents of a delivery report.
func Parse(content string) (*Report, error) {
	content = strings.ReplaceAll(content, "\r\n", "\n")

	front, body, err := splitFrontMatter(content)
	if err != nil {
		return nil, err
	}

	r := &Report{
		Front:    front,
		Sections: map[string]string{},
		Body:     body,
	}
	r.parseSections(body)
	return r, nil
}

func splitFrontMatter(content string) (map[string]string, string, error) {
	if !strings.HasPrefix(content, "---\n") {
		return nil, "", fmt.Errorf("report does not start with front matter (---)")
	}
	rest := content[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, "", fmt.Errorf("front matter was not closed with ---")
	}
	raw := rest[:end]
	body := rest[end+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")

	front := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(strings.ToLower(key))
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		front[key] = value
	}
	if err := sc.Err(); err != nil {
		return nil, "", fmt.Errorf("failed to read front matter: %w", err)
	}
	return front, body, nil
}

func (r *Report) parseSections(body string) {
	var current string
	var buf strings.Builder

	flush := func() {
		if current != "" {
			r.Sections[current] = strings.TrimSpace(buf.String())
		}
		buf.Reset()
	}

	sc := bufio.NewScanner(strings.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			flush()
			current = canonicalSection(normalize(strings.TrimLeft(line, "# ")))
			r.Order = append(r.Order, current)
			continue
		}
		buf.WriteString(line)
		buf.WriteString("\n")
	}
	flush()
}

// canonicalSection maps legacy Portuguese normalized section headings to
// canonical English section keys.
func canonicalSection(s string) string {
	if canonical, ok := sectionAliases[s]; ok {
		return canonical
	}
	return s
}

// normalize makes a section heading comparable: lowercase, stripped of accents and punctuation.
func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"á", "a", "à", "a", "ã", "a", "â", "a",
		"é", "e", "ê", "e",
		"í", "i",
		"ó", "o", "ô", "o", "õ", "o",
		"ú", "u", "ü", "u",
		"ç", "c",
		":", "", ".", "",
	)
	return strings.TrimSpace(replacer.Replace(s))
}

// Flag reads a boolean flag from front matter. Missing flags default to false (see D-14).
func (r *Report) Flag(name string) bool {
	v, ok := r.Front[strings.ToLower(name)]
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "yes", "sim", "1":
		return true
	default:
		return false
	}
}

// Validate runs all self-contained checks on the report.
// Cross-checking against the git diff is handled by the validator command, which has repository access.
func (r *Report) Validate() []Finding {
	var out []Finding

	out = append(out, r.checkFrontMatter()...)
	out = append(out, r.checkSections()...)
	out = append(out, r.checkRollback()...)
	out = append(out, r.checkTestEvidence()...)
	out = append(out, r.checkPlaceholders()...)
	out = append(out, r.checkChecklist()...)

	return out
}

// ValidateWithConfig validates the report against project rules from .pipeline-ai.json.
func (r *Report) ValidateWithConfig(cfg *config.Config) []Finding {
	out := r.Validate()
	if cfg == nil {
		return out
	}

	if cfg.IsRollbackRequired() && !r.Flag("require_rollback") {
		body, ok := r.findRollbackSection()
		if !ok || strings.TrimSpace(body) == "" || isNA(strings.TrimSpace(body)) {
			out = append(out, Finding{
				Level:   "ERROR",
				Message: "project policy requires a rollback plan, but no rollback section was provided",
			})
		}
	}

	if err := cfg.ValidateDeliveryID(r.Front["delivery_id"]); err != nil {
		out = append(out, Finding{Level: "ERROR", Message: fmt.Sprintf("front matter: %v", err)})
	}

	if err := cfg.ValidateTaskCode(r.Front["task_code"]); err != nil {
		out = append(out, Finding{Level: "ERROR", Message: fmt.Sprintf("front matter: %v", err)})
	}

	for _, sec := range cfg.CustomSections {
		normSec := canonicalSection(normalize(sec))
		body, ok := r.Sections[normSec]
		if !ok {
			out = append(out, Finding{
				Level:   "ERROR",
				Message: "missing required custom section: " + strings.ToLower(sec),
			})
			continue
		}
		if strings.TrimSpace(body) == "" {
			out = append(out, Finding{
				Level:   "ERROR",
				Message: "empty required custom section: " + strings.ToLower(sec),
			})
		}
	}

	return out
}

func (r *Report) checkFrontMatter() []Finding {
	var out []Finding
	for _, key := range requiredFront {
		v, ok := r.Front[key]
		if !ok {
			out = append(out, Finding{"ERROR", "front matter: missing required field: " + key})
			continue
		}
		if strings.TrimSpace(v) == "" {
			out = append(out, Finding{"ERROR", "front matter: empty field: " + key})
		}
	}
	return out
}

func (r *Report) checkSections() []Finding {
	var out []Finding

	for _, want := range alwaysSections {
		body, ok := r.Sections[want]
		if !ok {
			out = append(out, Finding{"ERROR", "missing required section: " + want})
			continue
		}
		if strings.TrimSpace(body) == "" {
			out = append(out, Finding{"ERROR", "empty section: " + want})
		}
	}

	for flag, section := range conditionalSections {
		if !r.Flag(flag) {
			continue
		}
		body, ok := r.Sections[section]
		if !ok {
			out = append(out, Finding{"ERROR",
				fmt.Sprintf("%s=true requires section %q, which is missing", flag, section)})
			continue
		}
		trimmed := strings.TrimSpace(body)
		if trimmed == "" {
			out = append(out, Finding{"ERROR",
				fmt.Sprintf("%s=true but section %q is empty", flag, section)})
			continue
		}
		if isNA(trimmed) {
			out = append(out, Finding{"ERROR",
				fmt.Sprintf("%s=true but section %q is marked as N/A", flag, section)})
		}
	}

	return out
}

var rollbackSectionCandidates = []string{
	"rollback plan",
	"rollback",
	"reversibility",
	"plano de rollback",
	"reversibilidade",
	"plano de reversibilidade",
}

func (r *Report) findRollbackSection() (string, bool) {
	for _, cand := range rollbackSectionCandidates {
		norm := normalize(cand)
		if body, ok := r.Sections[norm]; ok {
			return body, true
		}
	}
	return "", false
}

func (r *Report) checkRollback() []Finding {
	if !r.Flag("require_rollback") {
		return nil
	}
	body, ok := r.findRollbackSection()
	if !ok {
		return []Finding{{"ERROR", `require_rollback=true requires a "Rollback Plan" (or "Rollback" / "Reversibility") section, which is missing`}}
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return []Finding{{"ERROR", `require_rollback=true but the rollback section is empty`}}
	}
	if isNA(trimmed) {
		return []Finding{{"ERROR", `require_rollback=true but the rollback section is marked as N/A`}}
	}
	return nil
}

func isNA(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "n/a", "na", "none", "not applicable", "-", "nenhum", "nenhuma", "não se aplica", "nao se aplica":
		return true
	}
	return false
}

func (r *Report) checkPlaceholders() []Finding {
	var out []Finding

	for _, re := range []*regexp.Regexp{codeMarkerRE, fillerRE} {
		for _, loc := range re.FindAllStringIndex(r.Body, -1) {
			out = append(out, Finding{"ERROR",
				fmt.Sprintf("placeholder marker %q found in report (line %d)",
					r.Body[loc[0]:loc[1]], lineOf(r.Body, loc[0]))})
		}
	}

	for key, value := range r.Front {
		for _, re := range []*regexp.Regexp{codeMarkerRE, fillerRE} {
			if m := re.FindString(value); m != "" {
				out = append(out, Finding{"ERROR",
					fmt.Sprintf("front matter: field %q contains placeholder marker %q", key, m)})
				break
			}
		}
	}

	return out
}

func lineOf(s string, idx int) int {
	if idx < 0 || idx > len(s) {
		return 0
	}
	return strings.Count(s[:idx], "\n") + 1
}

func (r *Report) checkChecklist() []Finding {
	var out []Finding

	body, ok := r.Sections["final checklist"]
	if !ok {
		return out // already reported by checkSections
	}

	var total, done int
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "- [ ]"):
			total++
			out = append(out, Finding{"ERROR", "incomplete checklist item: " + strings.TrimSpace(line[5:])})
		case strings.HasPrefix(line, "- [x]"), strings.HasPrefix(line, "- [X]"):
			total++
			done++
		}
	}

	if total == 0 {
		out = append(out, Finding{"ERROR", "Final Checklist contains no items"})
	}
	_ = done

	return out
}

func (r *Report) checkTestEvidence() []Finding {
	body, ok := r.Sections["tests"]
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil
	}

	hasRealOutput := strings.Contains(body, "PASS") ||
		strings.Contains(body, "FAIL") ||
		strings.Contains(body, "ok  \t") ||
		strings.Contains(body, "ok\t") ||
		strings.Contains(body, "ok ") ||
		strings.Contains(body, "=== RUN") ||
		strings.Contains(body, "--- PASS:") ||
		strings.Contains(body, "--- FAIL:") ||
		strings.Contains(body, "--- SKIP:")

	if hasRealOutput {
		return nil
	}

	lower := strings.ToLower(trimmed)
	lacksEvidence := false

	if strings.Contains(lower, "go test") {
		lacksEvidence = true
	} else if strings.Contains(lower, "[no test files]") {
		lacksEvidence = true
	} else if strings.Contains(lower, "ran successfully") ||
		strings.Contains(lower, "executed successfully") ||
		strings.Contains(lower, "were run") ||
		strings.Contains(lower, "were executed") ||
		strings.Contains(lower, "rodados com sucesso") ||
		strings.Contains(lower, "executados com sucesso") ||
		strings.Contains(lower, "foram rodados") ||
		strings.Contains(lower, "foram executados") {
		lacksEvidence = true
	}

	if lacksEvidence {
		return []Finding{
			{
				Level:   "ERROR",
				Message: "report must include real test execution evidence in the Tests section",
			},
		}
	}

	return nil
}
