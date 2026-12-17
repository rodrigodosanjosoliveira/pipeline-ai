package pr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultMaxBodyChars is the default character limit per comment body.
	DefaultMaxBodyChars = 500
	defaultCmdTimeout   = 15 * time.Second
)

// CmdRunner abstracts external command execution (e.g., gh) to enable offline testing.
type CmdRunner func(ctx context.Context, dir string, name string, args ...string) ([]byte, error)

// Options configures the collection of comments and checks for a Pull Request.
type Options struct {
	Dir          string
	PRNumber     int
	MaxBodyChars int
	Runner       CmdRunner
}

// Comment represents a normalized and classified Pull Request comment.
type Comment struct {
	Source   string `json:"source"`
	Author   string `json:"author"`
	IsBot    bool   `json:"is_bot"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Path     string `json:"path,omitempty"`
	Line     int    `json:"line,omitempty"`
	State    string `json:"state,omitempty"`
	URL      string `json:"url,omitempty"`
	Body     string `json:"body"`
}

// Check represents a CI status check associated with the Pull Request.
type Check struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	DetailsURL string `json:"details_url,omitempty"`
}

// Report consolidates metadata, classified comments, and checks for a Pull Request.
type Report struct {
	PRNumber      int       `json:"pr_number"`
	Title         string    `json:"title"`
	URL           string    `json:"url"`
	TotalComments int       `json:"total_comments"`
	Blockers      int       `json:"blockers"`
	Suggestions   int       `json:"suggestions"`
	Questions     int       `json:"questions"`
	Nitpicks      int       `json:"nitpicks"`
	FailingChecks int       `json:"failing_checks"`
	Truncated     bool      `json:"truncated"`
	Comments      []Comment `json:"comments"`
	Checks        []Check   `json:"checks"`
}

type ghPRViewPayload struct {
	Number            int                `json:"number"`
	Title             string             `json:"title"`
	URL               string             `json:"url"`
	Comments          []ghIssueComment   `json:"comments"`
	Reviews           []ghReview         `json:"reviews"`
	StatusCheckRollup []ghStatusCheckRow `json:"statusCheckRollup"`
}

type ghAuthor struct {
	Login string `json:"login"`
}

type ghIssueComment struct {
	Author ghAuthor `json:"author"`
	Body   string   `json:"body"`
	URL    string   `json:"url"`
}

type ghReview struct {
	Author ghAuthor `json:"author"`
	Body   string   `json:"body"`
	State  string   `json:"state"`
	URL    string   `json:"url"`
}

type ghStatusCheckRow struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	DetailsURL string `json:"detailsUrl"`
}

type ghAPIComment struct {
	ID      int64    `json:"id"`
	User    ghAuthor `json:"user"`
	Path    string   `json:"path"`
	Line    int      `json:"line"`
	Body    string   `json:"body"`
	HTMLURL string   `json:"html_url"`
}

func defaultCmdRunner(ctx context.Context, dir string, name string, args ...string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCmdTimeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, name, args...)
	if strings.TrimSpace(dir) != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return stdout.Bytes(), fmt.Errorf("%w: %s", err, msg)
		}
		return stdout.Bytes(), err
	}
	return stdout.Bytes(), nil
}

// ClassifyComment deterministically classifies a PR comment by category,
// severity, and bot authorship without external dependencies.
func ClassifyComment(body, author string) (category, severity string, isBot bool) {
	lowerAuthor := strings.ToLower(strings.TrimSpace(author))
	isBot = strings.HasSuffix(lowerAuthor, "[bot]") ||
		strings.Contains(lowerAuthor, "bot") ||
		lowerAuthor == "dependabot" ||
		lowerAuthor == "renovate" ||
		lowerAuthor == "codecov" ||
		lowerAuthor == "sonarcloud" ||
		lowerAuthor == "github-actions"

	lowerBody := strings.ToLower(strings.TrimSpace(body))

	securityKeywords := []string{
		"sql injection",
		"xss",
		"csrf",
		"ssrf",
		"rce",
		"path traversal",
		"command injection",
		"secret leak",
		"secret",
		"credential",
		"token leak",
		"password",
		"vulnerability",
		"cve-",
		"security",
		"auth bypass",
		"injection",
		"unsanitized",
		"hardcoded key",
		"hardcoded secret",
	}
	for _, kw := range securityKeywords {
		if strings.Contains(lowerBody, kw) {
			return "security", "blocker", isBot
		}
	}

	bugKeywords := []string{
		"nil pointer",
		"null pointer",
		"panic",
		"race condition",
		"data race",
		"deadlock",
		"crash",
		"test failed",
		"failing",
		"fix this",
		"must fix",
		"blocker",
		"blocking",
		"regression",
		"memory leak",
		"overflow",
		"broken",
		"bug",
	}
	for _, kw := range bugKeywords {
		if strings.Contains(lowerBody, kw) {
			return "bug", "blocker", isBot
		}
	}

	nitpickKeywords := []string{
		"nit:",
		"nitpick",
		"typo",
		"formatting",
		"whitespace",
		"minor:",
		"style:",
		"cosmetic",
	}
	for _, kw := range nitpickKeywords {
		if strings.Contains(lowerBody, kw) {
			return "nitpick", "nitpick", isBot
		}
	}

	if strings.Contains(lowerBody, "?") ||
		strings.HasPrefix(lowerBody, "why ") ||
		strings.HasPrefix(lowerBody, "how ") ||
		strings.HasPrefix(lowerBody, "what ") ||
		strings.Contains(lowerBody, "could you explain") ||
		strings.Contains(lowerBody, "can you clarify") ||
		strings.Contains(lowerBody, "question:") {
		return "question", "question", isBot
	}

	return "suggestion", "suggestion", isBot
}

// Collect gathers metadata, comments (issue, review, and inline), and status checks
// for a Pull Request using the gh CLI.
func Collect(ctx context.Context, opts Options) (*Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	runner := opts.Runner
	if runner == nil {
		runner = defaultCmdRunner
	}

	maxBody := opts.MaxBodyChars
	if maxBody <= 0 {
		maxBody = DefaultMaxBodyChars
	}

	viewArgs := []string{"pr", "view"}
	if opts.PRNumber > 0 {
		viewArgs = append(viewArgs, strconv.Itoa(opts.PRNumber))
	}
	viewArgs = append(viewArgs, "--json", "number,title,url,comments,reviews,statusCheckRollup")

	rawView, err := runner(ctx, opts.Dir, "gh", viewArgs...)
	if err != nil {
		return nil, fmt.Errorf("pr: failed to execute gh pr view: %w", err)
	}
	if len(strings.TrimSpace(string(rawView))) == 0 {
		return nil, errors.New("pr: empty output from gh pr view")
	}

	var view ghPRViewPayload
	if err := json.Unmarshal(rawView, &view); err != nil {
		return nil, fmt.Errorf("pr: failed to decode gh pr view JSON: %w", err)
	}

	report := &Report{
		PRNumber: view.Number,
		Title:    view.Title,
		URL:      view.URL,
		Comments: make([]Comment, 0),
		Checks:   make([]Check, 0, len(view.StatusCheckRollup)),
	}
	if report.PRNumber == 0 && opts.PRNumber > 0 {
		report.PRNumber = opts.PRNumber
	}

	appendComment := func(source, author, body, path string, line int, state, url string) {
		trimmed := strings.TrimSpace(body)
		if trimmed == "" {
			return
		}
		cat, sev, isBot := ClassifyComment(trimmed, author)
		truncatedBody, wasTruncated := truncateBody(trimmed, maxBody)
		if wasTruncated {
			report.Truncated = true
		}

		report.Comments = append(report.Comments, Comment{
			Source:   source,
			Author:   author,
			IsBot:    isBot,
			Category: cat,
			Severity: sev,
			Path:     path,
			Line:     line,
			State:    state,
			URL:      url,
			Body:     truncatedBody,
		})

		report.TotalComments++
		switch sev {
		case "blocker":
			report.Blockers++
		case "suggestion":
			report.Suggestions++
		case "question":
			report.Questions++
		case "nitpick":
			report.Nitpicks++
		}
	}

	for _, c := range view.Comments {
		appendComment("issue_comment", c.Author.Login, c.Body, "", 0, "", c.URL)
	}

	for _, r := range view.Reviews {
		appendComment("review", r.Author.Login, r.Body, "", 0, r.State, r.URL)
	}

	// Fail-safe collection of inline review comments via gh api
	if report.PRNumber > 0 {
		endpoint := buildInlineCommentsEndpoint(report.URL, report.PRNumber)
		if rawAPI, apiErr := runner(ctx, opts.Dir, "gh", "api", endpoint); apiErr == nil && len(strings.TrimSpace(string(rawAPI))) > 0 {
			var apiComments []ghAPIComment
			if unmarshalErr := json.Unmarshal(rawAPI, &apiComments); unmarshalErr == nil {
				for _, c := range apiComments {
					appendComment("review_comment", c.User.Login, c.Body, c.Path, c.Line, "", c.HTMLURL)
				}
			}
		}
	}

	for _, chk := range view.StatusCheckRollup {
		report.Checks = append(report.Checks, Check{
			Name:       chk.Name,
			Status:     chk.Status,
			Conclusion: chk.Conclusion,
			DetailsURL: chk.DetailsURL,
		})
		if isFailingConclusion(chk.Conclusion) {
			report.FailingChecks++
		}
	}

	return report, nil
}

func truncateBody(body string, maxChars int) (string, bool) {
	runes := []rune(body)
	if len(runes) <= maxChars {
		return body, false
	}
	return string(runes[:maxChars]) + "...", true
}

func buildInlineCommentsEndpoint(prURL string, prNumber int) string {
	ownerRepo := extractOwnerRepo(prURL)
	if ownerRepo == "" {
		ownerRepo = "{owner}/{repo}"
	}
	return fmt.Sprintf("repos/%s/pulls/%d/comments", ownerRepo, prNumber)
}

func extractOwnerRepo(prURL string) string {
	trimmed := strings.TrimSpace(prURL)
	if trimmed == "" {
		return ""
	}
	idx := strings.Index(trimmed, "://")
	if idx >= 0 {
		trimmed = trimmed[idx+3:]
	}
	parts := strings.Split(trimmed, "/")
	// Expected: github.com/<owner>/<repo>/pull/<num>
	if len(parts) >= 3 && parts[1] != "" && parts[2] != "" {
		return parts[1] + "/" + parts[2]
	}
	return ""
}

func isFailingConclusion(conclusion string) bool {
	switch strings.ToUpper(strings.TrimSpace(conclusion)) {
	case "FAILURE", "TIMED_OUT", "CANCELLED", "ACTION_REQUIRED", "STARTUP_FAILURE", "ERROR":
		return true
	default:
		return false
	}
}
