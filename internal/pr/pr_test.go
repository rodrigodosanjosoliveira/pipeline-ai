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
			name:         "bug explicito",
			body:         "fix this nil pointer panic",
			author:       "alice",
			wantCategory: "bug",
			wantSeverity: "blocker",
			wantIsBot:    false,
		},
		{
			name:         "seguranca",
			body:         "possible SQL injection / secret leak",
			author:       "bob",
			wantCategory: "security",
			wantSeverity: "blocker",
			wantIsBot:    false,
		},
		{
			name:         "bot de CI ou seguranca",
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
			name:         "pergunta",
			body:         "Why did we choose this timeout?",
			author:       "dave",
			wantCategory: "question",
			wantSeverity: "question",
			wantIsBot:    false,
		},
		{
			name:         "sugestao",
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
				t.Errorf("ClassifyComment(%q, %q) category = %q, esperado %q", tt.body, tt.author, gotCat, tt.wantCategory)
			}
			if gotSev != tt.wantSeverity {
				t.Errorf("ClassifyComment(%q, %q) severity = %q, esperado %q", tt.body, tt.author, gotSev, tt.wantSeverity)
			}
			if gotBot != tt.wantIsBot {
				t.Errorf("ClassifyComment(%q, %q) isBot = %v, esperado %v", tt.body, tt.author, gotBot, tt.wantIsBot)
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
			return nil, errors.New("comando inesperado: " + name)
		}
		if len(args) >= 2 && args[0] == "pr" && args[1] == "view" {
			return []byte(prViewJSON), nil
		}
		if len(args) >= 1 && args[0] == "api" {
			return []byte(apiCommentsJSON), nil
		}
		return nil, errors.New("argumentos gh inesperados: " + strings.Join(args, " "))
	}

	report, err := Collect(context.Background(), Options{
		Dir:          ".",
		PRNumber:     42,
		MaxBodyChars: 40,
		Runner:       mockRunner,
	})
	if err != nil {
		t.Fatalf("Collect() retornou erro inesperado: %v", err)
	}
	if report == nil {
		t.Fatalf("Collect() retornou report nil")
	}

	if report.PRNumber != 42 {
		t.Errorf("PRNumber = %d, esperado 42", report.PRNumber)
	}
	if report.TotalComments != 4 {
		t.Errorf("TotalComments = %d, esperado 4", report.TotalComments)
	}
	if report.Blockers != 2 {
		t.Errorf("Blockers = %d, esperado 2", report.Blockers)
	}
	if report.Suggestions != 1 {
		t.Errorf("Suggestions = %d, esperado 1", report.Suggestions)
	}
	if report.Nitpicks != 1 {
		t.Errorf("Nitpicks = %d, esperado 1", report.Nitpicks)
	}
	if report.FailingChecks != 1 {
		t.Errorf("FailingChecks = %d, esperado 1", report.FailingChecks)
	}
	if !report.Truncated {
		t.Errorf("Truncated = false, esperado true para body com %d chars e MaxBodyChars=40", len(longBody))
	}

	for _, c := range report.Comments {
		if len([]rune(c.Body)) > 43 {
			t.Errorf("body do comentário de %q não foi truncado (len=%d): %q", c.Author, len([]rune(c.Body)), c.Body)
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
		t.Fatalf("Collect() deveria retornar erro quando Runner falha, obteve nil (report=%+v)", report)
	}
}

func TestDefaultCmdRunnerIgnoresStderrOnSuccess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("teste requer sh POSIX")
	}

	t.Run("ignora stderr em comando bem-sucedido", func(t *testing.T) {
		out, err := defaultCmdRunner(
			context.Background(),
			"",
			"sh",
			"-c",
			`printf "hint: warning on stderr\n" >&2; printf "{\"number\":21}\n"`,
		)
		if err != nil {
			t.Fatalf("defaultCmdRunner() retornou erro inesperado: %v", err)
		}
		got := strings.TrimSpace(string(out))
		want := `{"number":21}`
		if got != want {
			t.Errorf("defaultCmdRunner() stdout = %q, esperado %q", got, want)
		}
	})

	t.Run("inclui stderr no erro quando comando falha", func(t *testing.T) {
		_, err := defaultCmdRunner(
			context.Background(),
			"",
			"sh",
			"-c",
			`printf "auth required\n" >&2; exit 1`,
		)
		if err == nil {
			t.Fatalf("defaultCmdRunner() deveria retornar erro quando comando falha, obteve nil")
		}
		if !strings.Contains(err.Error(), "auth required") {
			t.Errorf("erro = %q, esperado conter %q", err.Error(), "auth required")
		}
	})
}
