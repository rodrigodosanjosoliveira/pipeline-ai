package pr

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestClassifyComment(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		author       string
		wantCategory string
		wantSeverity string
		wantIsBot    bool
	}{
		{
			name:         "explicit bug",
			body:         "fix this nil pointer panic",
			author:       "alice",
			wantCategory: "bug",
			wantSeverity: "blocker",
			wantIsBot:    false,
		},
		{
			name:         "security",
			body:         "possible SQL injection / secret leak",
			author:       "bob",
			wantCategory: "security",
			wantSeverity: "blocker",
			wantIsBot:    false,
		},
		{
			name:         "CI or security bot",
			body:         "test failed",
			author:       "github-actions[bot]",
			wantCategory: "bug",
			wantSeverity: "blocker",
			wantIsBot:    true,
		},
		{
			name:         "nitpick",
			body:         "nit: typo in comment",
			author:       "carol",
			wantCategory: "nitpick",
			wantSeverity: "nitpick",
			wantIsBot:    false,
		},
		{
			name:         "question",
			body:         "Why did we choose this timeout?",
			author:       "dave",
			wantCategory: "question",
			wantSeverity: "question",
			wantIsBot:    false,
		},
		{
			name:         "suggestion",
			body:         "Consider extracting a helper here",
			author:       "eve",
			wantCategory: "suggestion",
			wantSeverity: "suggestion",
			wantIsBot:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotCat, gotSev, gotBot := ClassifyComment(tt.body, tt.author)
			if gotCat != tt.wantCategory {
				t.Errorf("ClassifyComment(%q, %q) category = %q, want %q", tt.body, tt.author, gotCat, tt.wantCategory)
			}
			if gotSev != tt.wantSeverity {
				t.Errorf("ClassifyComment(%q, %q) severity = %q, want %q", tt.body, tt.author, gotSev, tt.wantSeverity)
			}
			if gotBot != tt.wantIsBot {
				t.Errorf("ClassifyComment(%q, %q) isBot = %v, want %v", tt.body, tt.author, gotBot, tt.wantIsBot)
			}
		})
	}
}

func TestCollectOffline(t *testing.T) {
	longBody := "Consider extracting a helper here because this function is getting quite long and hard to read"

	prViewJSON := `{
		"number": 42,
		"title": "feat: add pr comments collector",
		"url": "https://github.com/org/repo/pull/42",
		"comments": [
			{
				"author": {"login": "carol"},
				"body": "nit: typo in comment",
				"url": "https://github.com/org/repo/pull/42#issuecomment-1"
			},
			{
				"author": {"login": "eve"},
				"body": "` + longBody + `",
				"url": "https://github.com/org/repo/pull/42#issuecomment-2"
			}
		],
		"reviews": [
			{
				"author": {"login": "bob"},
				"body": "possible SQL injection / secret leak",
				"state": "CHANGES_REQUESTED"
			}
		],
		"statusCheckRollup": [
			{
				"name": "go-vet",
				"status": "COMPLETED",
				"conclusion": "SUCCESS",
				"detailsUrl": "https://github.com/org/repo/runs/1"
			},
			{
				"name": "go-test",
				"status": "COMPLETED",
				"conclusion": "FAILURE",
				"detailsUrl": "https://github.com/org/repo/runs/2"
			}
		]
	}`

	apiCommentsJSON := `[
		{
			"id": 101,
			"user": {"login": "alice"},
			"path": "internal/pr/pr.go",
			"line": 15,
			"body": "fix this nil pointer panic",
			"html_url": "https://github.com/org/repo/pull/42#discussion_r101"
		}
	]`

	mockRunner := func(ctx context.Context, dir string, name string, args ...string) ([]byte, error) {
		if name != "gh" {
			return nil, errors.New("unexpected command: " + name)
		}
		if len(args) >= 2 && args[0] == "pr" && args[1] == "view" {
			return []byte(prViewJSON), nil
		}
		if len(args) >= 1 && args[0] == "api" {
			return []byte(apiCommentsJSON), nil
		}
		return nil, errors.New("unexpected gh args: " + strings.Join(args, " "))
	}

	report, err := Collect(context.Background(), Options{
		Dir:          ".",
		PRNumber:     42,
		MaxBodyChars: 40,
		Runner:       mockRunner,
	})
	if err != nil {
		t.Fatalf("Collect() returned unexpected error: %v", err)
	}
	if report == nil {
		t.Fatalf("Collect() returned nil report")
	}

	if report.PRNumber != 42 {
		t.Errorf("PRNumber = %d, want 42", report.PRNumber)
	}
	if report.TotalComments != 4 {
		t.Errorf("TotalComments = %d, want 4", report.TotalComments)
	}
	if report.Blockers != 2 {
		t.Errorf("Blockers = %d, want 2", report.Blockers)
	}
	if report.Suggestions != 1 {
		t.Errorf("Suggestions = %d, want 1", report.Suggestions)
	}
	if report.Nitpicks != 1 {
		t.Errorf("Nitpicks = %d, want 1", report.Nitpicks)
	}
	if report.FailingChecks != 1 {
		t.Errorf("FailingChecks = %d, want 1", report.FailingChecks)
	}
	if !report.Truncated {
		t.Errorf("Truncated = false, want true for body with %d chars and MaxBodyChars=40", len(longBody))
	}

	for _, c := range report.Comments {
		if len([]rune(c.Body)) > 43 {
			t.Errorf("comment body from %q was not truncated (len=%d): %q", c.Author, len([]rune(c.Body)), c.Body)
		}
	}
}

func TestCollectError(t *testing.T) {
	mockRunner := func(ctx context.Context, dir string, name string, args ...string) ([]byte, error) {
		return nil, errors.New("gh: not authenticated or no pull request found")
	}

	report, err := Collect(context.Background(), Options{
		Dir:    ".",
		Runner: mockRunner,
	})
	if err == nil {
		t.Fatalf("Collect() expected error when Runner fails, got nil (report=%+v)", report)
	}
}

func TestDefaultCmdRunnerIgnoresStderrOnSuccess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires POSIX sh")
	}

	t.Run("ignores stderr on successful command", func(t *testing.T) {
		out, err := defaultCmdRunner(
			context.Background(),
			"",
			"sh",
			"-c",
			`printf "hint: warning on stderr\n" >&2; printf "{\"number\":21}\n"`,
		)
		if err != nil {
			t.Fatalf("defaultCmdRunner() returned unexpected error: %v", err)
		}
		got := strings.TrimSpace(string(out))
		want := `{"number":21}`
		if got != want {
			t.Errorf("defaultCmdRunner() stdout = %q, want %q", got, want)
		}
	})

	t.Run("includes stderr in error when command fails", func(t *testing.T) {
		_, err := defaultCmdRunner(
			context.Background(),
			"",
			"sh",
			"-c",
			`printf "auth required\n" >&2; exit 1`,
		)
		if err == nil {
			t.Fatalf("defaultCmdRunner() expected error when command fails, got nil")
		}
		if !strings.Contains(err.Error(), "auth required") {
			t.Errorf("error = %q, want it to contain %q", err.Error(), "auth required")
		}
	})
}
