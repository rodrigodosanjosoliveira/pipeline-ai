package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/pr"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/queue"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/triage"
)

// runParityRPC sends a single JSON-RPC 2.0 request through ServeStream and
// decodes the full response line without the default 64 KiB bufio.Scanner limit.
func runParityRPC(t *testing.T, s *Server, payload any) map[string]any {
	t.Helper()

	reqBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to marshal JSON-RPC request: %v", err)
	}

	in := bytes.NewBuffer(append(reqBytes, '\n'))
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	if err := s.ServeStream(in, out, errOut); err != nil && err != io.EOF {
		t.Fatalf("ServeStream failed: %v", err)
	}

	raw := bytes.TrimSpace(out.Bytes())
	if len(raw) == 0 {
		t.Fatalf("no response emitted on stdout (stderr=%q)", errOut.String())
	}

	var res map[string]any
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("response is not valid JSON: %v, raw: %s", err, string(raw))
	}
	return res
}

// callMCPTool invokes a tool via JSON-RPC tools/call and returns its first text
// content and isError flag.
func callMCPTool(t *testing.T, s *Server, name string, args map[string]any) (string, bool) {
	t.Helper()

	if args == nil {
		args = map[string]any{}
	}
	res := runParityRPC(t, s, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      name,
			"arguments": args,
		},
	})

	if rpcErr, hasErr := res["error"]; hasErr && rpcErr != nil {
		t.Fatalf("tools/call %q returned JSON-RPC error instead of ToolResult: %v", name, rpcErr)
	}

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/call %q missing result object: %v", name, res)
	}

	isErr, _ := result["isError"].(bool)
	content, ok := result["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("tools/call %q missing or empty content: %v", name, result)
	}
	first, ok := content[0].(map[string]any)
	if !ok || first["type"] != "text" {
		t.Fatalf("tools/call %q invalid content[0]: %v", name, content[0])
	}
	text, ok := first["text"].(string)
	if !ok {
		t.Fatalf("tools/call %q content[0].text is not a string: %v", name, first)
	}
	return text, isErr
}

func createTestSymlink(t *testing.T, target, linkPath string) {
	t.Helper()
	if err := os.Symlink(target, linkPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable on Windows without elevated privileges: %v", err)
		}
		t.Fatalf("os.Symlink(%q, %q) failed: %v", target, linkPath, err)
	}
}

func TestMCPParityToolsList(t *testing.T) {
	s := NewServer(t.TempDir())
	res := runParityRPC(t, s, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
		"params":  map[string]any{},
	})

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in tools/list: %v", res)
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("missing tools slice in tools/list: %v", result)
	}

	const wantTotalTools = 17
	if len(tools) != wantTotalTools {
		var names []string
		for _, raw := range tools {
			if m, ok := raw.(map[string]any); ok {
				if n, ok := m["name"].(string); ok {
					names = append(names, n)
				}
			}
		}
		t.Fatalf("tools/list count = %d, want %d (tools: %v)", len(tools), wantTotalTools, names)
	}

	byName := make(map[string]map[string]any, len(tools))
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("tool entry is not an object: %v", raw)
		}
		name, _ := tool["name"].(string)
		if name == "" {
			t.Fatalf("tool entry has empty name: %v", tool)
		}
		if _, dup := byName[name]; dup {
			t.Fatalf("duplicate tool name %q in tools/list", name)
		}
		byName[name] = tool
	}

	expectedTools := []string{
		"pipeline_doctor",
		"pipeline_validate",
		"pipeline_scaffold_delivery",
		"pipeline_sync_skills",
		"pipeline_close_delivery",
		"pipeline_run_sensors",
		"pipeline_manage_modules",
		"pipeline_run_pipeline",
		"pipeline_validate_handoff",
		"pipeline_get_metrics",
		"pipeline_get_dashboard_html",
		"pipeline_eval_semantic",
		"pipeline_list_debt",
		"pipeline_triage_classify",
		"pipeline_pr_comments",
		"pipeline_queue",
		"pipeline_metrics_audit",
	}
	for _, name := range expectedTools {
		if _, ok := byName[name]; !ok {
			t.Errorf("expected tool %q missing from tools/list", name)
		}
	}

	schemaChecks := []struct {
		toolName       string
		requiredProps  []string
		requiredFields []string
	}{
		{
			toolName:      "pipeline_triage_classify",
			requiredProps: []string{"text", "paths", "labels", "dir"},
		},
		{
			toolName:      "pipeline_pr_comments",
			requiredProps: []string{"pr", "dir", "max_body_chars"},
		},
		{
			toolName:       "pipeline_queue",
			requiredProps:  []string{"action", "dir", "id", "title", "kind", "max_attempts", "claim", "reason"},
			requiredFields: []string{"action"},
		},
		{
			toolName:      "pipeline_metrics_audit",
			requiredProps: []string{"dir"},
		},
	}

	for _, sc := range schemaChecks {
		t.Run("schema/"+sc.toolName, func(t *testing.T) {
			tool, ok := byName[sc.toolName]
			if !ok {
				t.Fatalf("tool %q not registered", sc.toolName)
			}
			desc, _ := tool["description"].(string)
			if strings.TrimSpace(desc) == "" {
				t.Errorf("tool %q has empty description", sc.toolName)
			}
			schema, ok := tool["inputSchema"].(map[string]any)
			if !ok {
				t.Fatalf("tool %q missing inputSchema", sc.toolName)
			}
			if schema["type"] != "object" {
				t.Errorf("tool %q inputSchema.type = %v, want %q", sc.toolName, schema["type"], "object")
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("tool %q inputSchema missing properties", sc.toolName)
			}
			for _, prop := range sc.requiredProps {
				if _, exists := props[prop]; !exists {
					t.Errorf("tool %q inputSchema.properties missing %q", sc.toolName, prop)
				}
			}
			if len(sc.requiredFields) > 0 {
				reqRaw, ok := schema["required"].([]any)
				if !ok {
					t.Fatalf("tool %q inputSchema missing required array", sc.toolName)
				}
				reqSet := make(map[string]bool, len(reqRaw))
				for _, r := range reqRaw {
					if rs, ok := r.(string); ok {
						reqSet[rs] = true
					}
				}
				for _, rf := range sc.requiredFields {
					if !reqSet[rf] {
						t.Errorf("tool %q inputSchema.required missing %q", sc.toolName, rf)
					}
				}
			}
		})
	}

	// Verify enum values on pipeline_queue action and kind properties.
	if qTool, ok := byName["pipeline_queue"]; ok {
		schema := qTool["inputSchema"].(map[string]any)
		props := schema["properties"].(map[string]any)

		assertEnum := func(propName string, want []string) {
			t.Helper()
			p, ok := props[propName].(map[string]any)
			if !ok {
				t.Fatalf("pipeline_queue property %q is not an object", propName)
			}
			enumRaw, ok := p["enum"].([]any)
			if !ok {
				t.Fatalf("pipeline_queue property %q missing enum", propName)
			}
			got := make(map[string]bool, len(enumRaw))
			for _, item := range enumRaw {
				if s, ok := item.(string); ok {
					got[s] = true
				}
			}
			for _, w := range want {
				if !got[w] {
					t.Errorf("pipeline_queue.%s enum missing %q (got %v)", propName, w, enumRaw)
				}
			}
		}

		assertEnum("action", []string{"add", "next", "done", "fail", "list"})
		assertEnum("kind", []string{"resolve_pr", "finalize", "implement"})
	}
}

func TestMCPTriageClassify(t *testing.T) {
	t.Run("happy paths table-driven", func(t *testing.T) {
		root := t.TempDir()
		cfgBody := `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"security_surface_paths": ["internal/billing/"]
		}`
		if err := os.WriteFile(filepath.Join(root, ".pipeline-ai.json"), []byte(cfgBody), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
			t.Fatalf("mkdir sub: %v", err)
		}

		s := NewServer(root)

		tests := []struct {
			name          string
			args          map[string]any
			wantType      string
			wantSecurity  bool
			wantModule    string
			wantNeedsLLM  bool
			checkNeedsLLM bool
		}{
			{
				name:          "feature by text",
				args:          map[string]any{"text": "add MCP parity tools for triage and queue"},
				wantType:      "feat",
				wantSecurity:  false,
				wantNeedsLLM:  false,
				checkNeedsLLM: true,
			},
			{
				name:         "fix by text with security keyword",
				args:         map[string]any{"text": "fix JWT token validation bug in auth middleware"},
				wantType:     "fix",
				wantSecurity: true,
				wantModule:   "security-review",
			},
			{
				name:         "docs by paths array",
				args:         map[string]any{"paths": []any{"README.md", "docs-ai/01-GLOBAL-INVARIANTS.md"}},
				wantType:     "docs",
				wantSecurity: false,
			},
			{
				name:         "docs by comma-separated paths string",
				args:         map[string]any{"paths": "README.md, docs/guide.md"},
				wantType:     "docs",
				wantSecurity: false,
			},
			{
				name:         "hotfix by labels array",
				args:         map[string]any{"text": "checkout crash in production", "labels": []any{"hotfix"}},
				wantType:     "hotfix",
				wantSecurity: false,
			},
			{
				name:         "fix by comma-separated labels string",
				args:         map[string]any{"labels": "fix, urgent"},
				wantType:     "fix",
				wantSecurity: false,
			},
			{
				name:         "supply-chain module via go.mod path",
				args:         map[string]any{"text": "bump dependency in go.mod", "paths": []any{"go.mod"}},
				wantType:     "chore",
				wantSecurity: false,
				wantModule:   "supply-chain-review",
			},
			{
				name:         "project security_surface_paths match",
				args:         map[string]any{"text": "refactor billing handler", "paths": []any{"internal/billing/charge.go"}},
				wantType:     "refactor",
				wantSecurity: true,
				wantModule:   "security-review",
			},
			{
				name:         "valid subdirectory dir inherits root config",
				args:         map[string]any{"dir": "sub", "text": "update charge rounding", "paths": []any{"internal/billing/charge.go"}},
				wantType:     "unknown",
				wantSecurity: true,
				wantModule:   "security-review",
			},
			{
				name:          "vague request flags needs_llm",
				args:          map[string]any{"text": "adjust stuff"},
				wantType:      "unknown",
				wantSecurity:  false,
				wantNeedsLLM:  true,
				checkNeedsLLM: true,
			},
			{
				name:         "boundary text exactly 65536 bytes",
				args:         map[string]any{"text": "fix " + strings.Repeat("a", 65536-4)},
				wantType:     "fix",
				wantSecurity: false,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				text, isErr := callMCPTool(t, s, "pipeline_triage_classify", tt.args)
				if isErr {
					t.Fatalf("expected isError=false, got true: %s", text)
				}
				var got triage.Result
				if err := json.Unmarshal([]byte(text), &got); err != nil {
					t.Fatalf("output is not valid triage.Result JSON: %v\nraw:\n%s", err, text)
				}
				if got.Type != tt.wantType {
					t.Errorf("Type = %q, want %q (res=%+v)", got.Type, tt.wantType, got)
				}
				if got.RequireSecurity != tt.wantSecurity {
					t.Errorf("RequireSecurity = %v, want %v (reasons=%v)", got.RequireSecurity, tt.wantSecurity, got.SecurityReasons)
				}
				if tt.wantModule != "" {
					found := false
					for _, m := range got.SuggestedModules {
						if m == tt.wantModule {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("SuggestedModules = %v, want to contain %q", got.SuggestedModules, tt.wantModule)
					}
				}
				if tt.checkNeedsLLM && got.NeedsLLM != tt.wantNeedsLLM {
					t.Errorf("NeedsLLM = %v, want %v", got.NeedsLLM, tt.wantNeedsLLM)
				}
			})
		}
	})

	t.Run("ignores out-of-root parent .pipeline-ai.json", func(t *testing.T) {
		parent := t.TempDir()
		parentCfg := `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"security_surface_paths": ["internal/parentonly/"]
		}`
		if err := os.WriteFile(filepath.Join(parent, ".pipeline-ai.json"), []byte(parentCfg), 0o644); err != nil {
			t.Fatalf("write parent config: %v", err)
		}

		childRoot := filepath.Join(parent, "workspace")
		if err := os.MkdirAll(childRoot, 0o755); err != nil {
			t.Fatalf("mkdir childRoot: %v", err)
		}

		s := NewServer(childRoot)
		text, isErr := callMCPTool(t, s, "pipeline_triage_classify", map[string]any{
			"text":  "refactor helper in internal/parentonly/helper.go",
			"paths": []any{"internal/parentonly/helper.go"},
		})
		if isErr {
			t.Fatalf("expected isError=false when parent config is outside root, got true: %s", text)
		}
		var got triage.Result
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatalf("invalid JSON: %v\nraw:\n%s", err, text)
		}
		if got.RequireSecurity {
			t.Errorf("out-of-root parent .pipeline-ai.json leaked security_surface_paths into child classification: %+v", got)
		}
	})

	t.Run("SEC-05 fails closed on malformed .pipeline-ai.json", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".pipeline-ai.json"), []byte(`{"version": 1, INVALID`), 0o644); err != nil {
			t.Fatalf("write malformed config: %v", err)
		}

		s := NewServer(root)
		text, isErr := callMCPTool(t, s, "pipeline_triage_classify", map[string]any{
			"text": "add new endpoint to API server",
		})
		if !isErr {
			t.Fatalf("SEC-05: expected isError=true on malformed .pipeline-ai.json, got isError=false: %s", text)
		}
	})

	t.Run("SEC-05 input validation bounds types and control characters", func(t *testing.T) {
		root := t.TempDir()
		s := NewServer(root)

		makeItems := func(n int) []any {
			items := make([]any, n)
			for i := range n {
				items[i] = "item"
			}
			return items
		}
		makeCSV := func(n int) string {
			parts := make([]string, n)
			for i := range n {
				parts[i] = "item"
			}
			return strings.Join(parts, ",")
		}

		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "empty arguments", args: map[string]any{}},
			{name: "whitespace text and empty slices", args: map[string]any{"text": "   \t\n ", "paths": []any{}, "labels": []any{}}},
			{name: "text exceeds 64 KiB", args: map[string]any{"text": strings.Repeat("x", 65537)}},
			{name: "text contains NUL byte", args: map[string]any{"text": "fix bug\x00hidden"}},
			{name: "text wrong type int", args: map[string]any{"text": 42}},
			{name: "text wrong type bool", args: map[string]any{"text": true}},
			{name: "paths exceeds 500 items array", args: map[string]any{"paths": makeItems(501)}},
			{name: "paths exceeds 500 items CSV", args: map[string]any{"paths": makeCSV(501)}},
			{name: "paths comma-flood CSV rejected even with valid text", args: map[string]any{"text": "fix parser bug", "paths": strings.Repeat(",", 600)}},
			{name: "paths element contains NUL byte", args: map[string]any{"paths": []any{"ok.go", "bad\x00.go"}}},
			{name: "paths CSV contains NUL byte", args: map[string]any{"paths": "ok.go,bad\x00.go"}},
			{name: "paths contains non-string element", args: map[string]any{"paths": []any{"ok.go", 123}}},
			{name: "paths wrong top-level type", args: map[string]any{"paths": 123}},
			{name: "labels exceeds 100 items array", args: map[string]any{"labels": makeItems(101)}},
			{name: "labels exceeds 100 items CSV", args: map[string]any{"labels": makeCSV(101)}},
			{name: "labels comma-flood CSV rejected even with valid text", args: map[string]any{"text": "fix parser bug", "labels": strings.Repeat(",", 150)}},
			{name: "labels element contains NUL byte", args: map[string]any{"labels": []any{"fix", "bad\x00"}}},
			{name: "labels CSV contains NUL byte", args: map[string]any{"labels": "fix,bad\x00"}},
			{name: "labels contains non-string element", args: map[string]any{"labels": []any{"fix", false}}},
			{name: "labels wrong top-level type", args: map[string]any{"labels": map[string]any{"a": "b"}}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				text, isErr := callMCPTool(t, s, "pipeline_triage_classify", tt.args)
				if !isErr {
					t.Errorf("SEC-05: expected isError=true for %s, got isError=false: %s", tt.name, text)
				}
			})
		}
	})
}

func TestMCPPRComments(t *testing.T) {
	samplePRViewJSON := `{
		"number": 42,
		"title": "feat: CLI to MCP parity",
		"url": "https://github.com/org/repo/pull/42",
		"comments": [
			{
				"author": {"login": "carol"},
				"body": "nit: minor typo in comment",
				"url": "https://github.com/org/repo/pull/42#issuecomment-1"
			},
			{
				"author": {"login": "eve"},
				"body": "Consider extracting this helper because the payload is intentionally longer than thirty characters for truncation verification",
				"url": "https://github.com/org/repo/pull/42#issuecomment-2"
			}
		],
		"reviews": [
			{
				"author": {"login": "bob"},
				"body": "possible SQL injection / secret leak here",
				"state": "CHANGES_REQUESTED",
				"url": "https://github.com/org/repo/pull/42#pullrequestreview-1"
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

	sampleInlineJSON := `[
		{
			"id": 99,
			"user": {"login": "github-actions[bot]"},
			"path": "internal/mcp/server.go",
			"line": 120,
			"body": "test failed due to nil pointer",
			"html_url": "https://github.com/org/repo/pull/42#discussion_r99"
		}
	]`

	t.Run("happy path collects report checks deadline and supports explicit pr", func(t *testing.T) {
		root := t.TempDir()
		sub := filepath.Join(root, "subdir")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatalf("mkdir sub: %v", err)
		}

		var capturedCalls [][]string
		var capturedDir string
		var sawDeadline bool
		var deadlineRemaining time.Duration

		s := NewServer(root)
		s.prRunner = func(ctx context.Context, dir string, name string, args ...string) ([]byte, error) {
			if name != "gh" {
				t.Errorf("expected command 'gh', got %q", name)
			}
			if dl, ok := ctx.Deadline(); ok {
				sawDeadline = true
				deadlineRemaining = time.Until(dl)
			}
			capturedDir = dir
			call := append([]string{name}, args...)
			capturedCalls = append(capturedCalls, call)

			if len(args) >= 2 && args[0] == "pr" && args[1] == "view" {
				return []byte(samplePRViewJSON), nil
			}
			if len(args) >= 2 && args[0] == "api" {
				return []byte(sampleInlineJSON), nil
			}
			return nil, errors.New("unexpected command")
		}

		text, isErr := callMCPTool(t, s, "pipeline_pr_comments", map[string]any{
			"pr":             42,
			"dir":            "subdir",
			"max_body_chars": 30,
		})
		if isErr {
			t.Fatalf("expected isError=false, got true: %s", text)
		}
		if !sawDeadline {
			t.Errorf("SEC-04: prRunner context must carry a bounded timeout deadline")
		} else if deadlineRemaining <= 0 || deadlineRemaining > 25*time.Second {
			t.Errorf("SEC-04: unexpected deadline remaining %v (expected ~20s timeout)", deadlineRemaining)
		}

		evalSub, _ := filepath.EvalSymlinks(sub)
		evalCaptured, _ := filepath.EvalSymlinks(capturedDir)
		if evalCaptured != evalSub && capturedDir != sub {
			t.Errorf("captured dir = %q, want %q", capturedDir, sub)
		}

		if len(capturedCalls) < 1 || !strings.Contains(strings.Join(capturedCalls[0], " "), "pr view 42") {
			t.Errorf("expected gh pr view 42 invocation, got calls: %v", capturedCalls)
		}

		var rep pr.Report
		if err := json.Unmarshal([]byte(text), &rep); err != nil {
			t.Fatalf("output is not valid pr.Report JSON: %v\nraw:\n%s", err, text)
		}
		if rep.PRNumber != 42 {
			t.Errorf("PRNumber = %d, want 42", rep.PRNumber)
		}
		if rep.TotalComments != 4 {
			t.Errorf("TotalComments = %d, want 4", rep.TotalComments)
		}
		if rep.Blockers != 2 || rep.Nitpicks != 1 || rep.Suggestions != 1 {
			t.Errorf("unexpected counts: blockers=%d nitpicks=%d suggestions=%d", rep.Blockers, rep.Nitpicks, rep.Suggestions)
		}
		if rep.FailingChecks != 1 {
			t.Errorf("FailingChecks = %d, want 1", rep.FailingChecks)
		}
		if !rep.Truncated {
			t.Errorf("SEC-04: expected Truncated=true when comment exceeds max_body_chars=30")
		}
		for _, c := range rep.Comments {
			if len([]rune(c.Body)) > 33 {
				t.Errorf("SEC-04: comment body exceeded max_body_chars+ellipsis: len=%d body=%q", len([]rune(c.Body)), c.Body)
			}
		}
	})

	t.Run("default pr=0 and boundary max_body_chars=0 and 4000", func(t *testing.T) {
		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "omitted params use defaults", args: map[string]any{}},
			{name: "explicit zero values", args: map[string]any{"pr": 0, "max_body_chars": 0}},
			{name: "max_body_chars upper bound 4000", args: map[string]any{"pr": 42, "max_body_chars": 4000}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				s := NewServer(t.TempDir())
				s.prRunner = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
					if len(args) >= 2 && args[0] == "pr" && args[1] == "view" {
						return []byte(samplePRViewJSON), nil
					}
					return []byte("[]"), nil
				}
				text, isErr := callMCPTool(t, s, "pipeline_pr_comments", tt.args)
				if isErr {
					t.Fatalf("expected isError=false for %s, got true: %s", tt.name, text)
				}
				var rep pr.Report
				if err := json.Unmarshal([]byte(text), &rep); err != nil {
					t.Fatalf("invalid pr.Report JSON: %v", err)
				}
			})
		}
	})

	t.Run("SEC-04 rejects invalid args before invoking prRunner", func(t *testing.T) {
		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "negative pr", args: map[string]any{"pr": -1}},
			{name: "fractional pr", args: map[string]any{"pr": 1.5}},
			{name: "string pr", args: map[string]any{"pr": "42"}},
			{name: "bool pr", args: map[string]any{"pr": true}},
			{name: "negative max_body_chars", args: map[string]any{"max_body_chars": -5}},
			{name: "max_body_chars exceeds 4000 (4001)", args: map[string]any{"max_body_chars": 4001}},
			{name: "max_body_chars exceeds 4000 (100000)", args: map[string]any{"max_body_chars": 100000}},
			{name: "fractional max_body_chars", args: map[string]any{"max_body_chars": 12.5}},
			{name: "string max_body_chars", args: map[string]any{"max_body_chars": "500"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				runnerCalled := false
				s := NewServer(t.TempDir())
				s.prRunner = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
					runnerCalled = true
					return []byte(samplePRViewJSON), nil
				}

				text, isErr := callMCPTool(t, s, "pipeline_pr_comments", tt.args)
				if !isErr {
					t.Errorf("SEC-04: expected isError=true for %s, got isError=false: %s", tt.name, text)
				}
				if runnerCalled {
					t.Errorf("SEC-04: prRunner must NOT be invoked when validation fails for %s", tt.name)
				}
			})
		}
	})

	t.Run("SEC-04 redacts GH_TOKEN and GITHUB_TOKEN from runner errors", func(t *testing.T) {
		const (
			ghToken     = "ghp_secret_gh_token_pipeline_test_999"
			githubToken = "ghs_secret_github_token_pipeline_test_888"
		)
		t.Setenv("GH_TOKEN", ghToken)
		t.Setenv("GITHUB_TOKEN", githubToken)

		s := NewServer(t.TempDir())
		s.prRunner = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
			return nil, errors.New("gh failed with GH_TOKEN=" + ghToken + " and GITHUB_TOKEN=" + githubToken)
		}

		text, isErr := callMCPTool(t, s, "pipeline_pr_comments", map[string]any{"pr": 42})
		if !isErr {
			t.Fatalf("expected isError=true on runner failure, got false: %s", text)
		}
		if strings.Contains(text, ghToken) {
			t.Errorf("SEC-04 violation: raw GH_TOKEN leaked in MCP response: %s", text)
		}
		if strings.Contains(text, githubToken) {
			t.Errorf("SEC-04 violation: raw GITHUB_TOKEN leaked in MCP response: %s", text)
		}
		if !strings.Contains(text, "[REDACTED]") {
			t.Errorf("SEC-04: expected [REDACTED] marker in error output, got: %s", text)
		}
	})

	t.Run("SEC-04 runner timeout error returns isError=true", func(t *testing.T) {
		s := NewServer(t.TempDir())
		s.prRunner = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
			return nil, context.DeadlineExceeded
		}

		text, isErr := callMCPTool(t, s, "pipeline_pr_comments", map[string]any{})
		if !isErr {
			t.Fatalf("expected isError=true on timeout, got false: %s", text)
		}
	})
}

func TestMCPQueue(t *testing.T) {
	t.Run("full lifecycle and 1:1 CLI JSON parity", func(t *testing.T) {
		root := t.TempDir()
		s := NewServer(root)

		// 1. list on empty queue returns non-nil empty tasks slice "tasks": []
		listText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{"action": "list"})
		if isErr {
			t.Fatalf("empty list returned isError=true: %s", listText)
		}
		var rawList map[string]json.RawMessage
		if err := json.Unmarshal([]byte(listText), &rawList); err != nil {
			t.Fatalf("list output is not valid JSON: %v\nraw:\n%s", err, listText)
		}
		if strings.TrimSpace(string(rawList["tasks"])) != "[]" {
			t.Errorf("empty list tasks JSON = %s, want [] (non-nil empty array)", string(rawList["tasks"]))
		}
		var emptyList struct {
			Tasks []queue.Task `json:"tasks"`
			Stats queue.Stats  `json:"stats"`
		}
		if err := json.Unmarshal([]byte(listText), &emptyList); err != nil {
			t.Fatalf("failed to decode list payload: %v", err)
		}
		if emptyList.Stats.Total != 0 {
			t.Errorf("empty list stats.total = %d, want 0", emptyList.Stats.Total)
		}

		// 2. next on empty queue returns literal "null"
		nextEmptyText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{"action": "next"})
		if isErr {
			t.Fatalf("empty next returned isError=true: %s", nextEmptyText)
		}
		if strings.TrimSpace(nextEmptyText) != "null" {
			t.Errorf("empty next text = %q, want %q", strings.TrimSpace(nextEmptyText), "null")
		}

		// 3. add tasks with default kind/max_attempts and explicit priorities
		addImplText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "add",
			"id":     "T-IMPL",
			"title":  "Implement feature",
		})
		if isErr {
			t.Fatalf("add T-IMPL failed: %s", addImplText)
		}
		var tImpl queue.Task
		if err := json.Unmarshal([]byte(addImplText), &tImpl); err != nil {
			t.Fatalf("add T-IMPL invalid JSON: %v", err)
		}
		if tImpl.ID != "T-IMPL" || tImpl.Kind != queue.KindImplement || tImpl.MaxAttempts != queue.DefaultMaxAttempts || tImpl.Status != queue.StatusPending {
			t.Errorf("unexpected default task: %+v", tImpl)
		}

		addFinText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action":       "add",
			"id":           "T-FIN",
			"title":        "Finalize delivery",
			"kind":         "finalize",
			"max_attempts": 2,
		})
		if isErr {
			t.Fatalf("add T-FIN failed: %s", addFinText)
		}

		addPRText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action":       "add",
			"id":           "T-PR",
			"title":        "Resolve PR #75",
			"kind":         "resolve_pr",
			"max_attempts": 0, // 0 uses default 3
		})
		if isErr {
			t.Fatalf("add T-PR failed: %s", addPRText)
		}
		var tPR queue.Task
		if err := json.Unmarshal([]byte(addPRText), &tPR); err != nil {
			t.Fatalf("add T-PR invalid JSON: %v", err)
		}
		if tPR.MaxAttempts != queue.DefaultMaxAttempts {
			t.Errorf("max_attempts=0 should default to %d, got %d", queue.DefaultMaxAttempts, tPR.MaxAttempts)
		}
		_ = addFinText

		// 4. next without claim peeks highest priority (resolve_pr) without mutating status
		peekText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "next",
			"claim":  false,
		})
		if isErr {
			t.Fatalf("next peek failed: %s", peekText)
		}
		var peeked queue.Task
		if err := json.Unmarshal([]byte(peekText), &peeked); err != nil {
			t.Fatalf("next peek invalid JSON: %v", err)
		}
		if peeked.ID != "T-PR" || peeked.Status != queue.StatusPending {
			t.Errorf("peeked = %+v, want ID=T-PR Status=pending", peeked)
		}

		// 5. next with claim=true claims T-PR as in_progress
		claimText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "next",
			"claim":  true,
		})
		if isErr {
			t.Fatalf("next claim failed: %s", claimText)
		}
		var claimed queue.Task
		if err := json.Unmarshal([]byte(claimText), &claimed); err != nil {
			t.Fatalf("next claim invalid JSON: %v", err)
		}
		if claimed.ID != "T-PR" || claimed.Status != queue.StatusInProgress {
			t.Errorf("claimed = %+v, want ID=T-PR Status=in_progress", claimed)
		}

		// 6. done marks T-PR as done
		doneText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "done",
			"id":     "T-PR",
		})
		if isErr {
			t.Fatalf("done T-PR failed: %s", doneText)
		}
		var doneTask queue.Task
		if err := json.Unmarshal([]byte(doneText), &doneTask); err != nil {
			t.Fatalf("done invalid JSON: %v", err)
		}
		if doneTask.Status != queue.StatusDone {
			t.Errorf("doneTask.Status = %q, want done", doneTask.Status)
		}

		// 7. fail twice on T-FIN (max_attempts=2) trips circuit breaker -> blocked
		fail1Text, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "fail",
			"id":     "T-FIN",
			"reason": "transient flake",
		})
		if isErr {
			t.Fatalf("fail 1 T-FIN failed: %s", fail1Text)
		}
		var failed1 queue.Task
		if err := json.Unmarshal([]byte(fail1Text), &failed1); err != nil {
			t.Fatalf("fail 1 invalid JSON: %v", err)
		}
		if failed1.Status != queue.StatusPending || failed1.Attempts != 1 || failed1.LastError != "transient flake" {
			t.Errorf("unexpected 1st failure state: %+v", failed1)
		}

		fail2Text, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "fail",
			"id":     "T-FIN",
			"reason": "persistent failure",
		})
		if isErr {
			t.Fatalf("fail 2 T-FIN failed: %s", fail2Text)
		}
		var failed2 queue.Task
		if err := json.Unmarshal([]byte(fail2Text), &failed2); err != nil {
			t.Fatalf("fail 2 invalid JSON: %v", err)
		}
		if failed2.Status != queue.StatusBlocked || failed2.Attempts != 2 || failed2.LastError != "persistent failure" {
			t.Errorf("unexpected 2nd failure state: %+v", failed2)
		}

		// 8. list returns sorted tasks and accurate stats
		finalListText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{"action": "list"})
		if isErr {
			t.Fatalf("final list failed: %s", finalListText)
		}
		var finalList struct {
			Tasks []queue.Task `json:"tasks"`
			Stats queue.Stats  `json:"stats"`
		}
		if err := json.Unmarshal([]byte(finalListText), &finalList); err != nil {
			t.Fatalf("final list invalid JSON: %v", err)
		}
		if finalList.Stats.Total != 3 || finalList.Stats.Done != 1 || finalList.Stats.Blocked != 1 || finalList.Stats.Pending != 1 {
			t.Errorf("unexpected final stats: %+v", finalList.Stats)
		}
	})

	t.Run("boundary lengths max_attempts=100 and subdir", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
			t.Fatalf("mkdir sub: %v", err)
		}
		s := NewServer(root)

		id128 := strings.Repeat("A", 128)
		title512 := strings.Repeat("T", 512)
		reason1024 := strings.Repeat("R", 1024)

		text, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action":       "add",
			"dir":          "sub",
			"id":           id128,
			"title":        title512,
			"max_attempts": 100,
		})
		if isErr {
			t.Fatalf("boundary add failed: %s", text)
		}

		failText, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "fail",
			"dir":    "sub",
			"id":     id128,
			"reason": reason1024,
		})
		if isErr {
			t.Fatalf("boundary fail failed: %s", failText)
		}
		if _, err := os.Stat(filepath.Join(root, "sub", ".pipeline-state", "queue.json")); err != nil {
			t.Errorf("expected queue.json inside subdir: %v", err)
		}
	})

	t.Run("SEC-03 refuses symlinked .pipeline-state directory", func(t *testing.T) {
		outside := t.TempDir()
		root := t.TempDir()
		createTestSymlink(t, outside, filepath.Join(root, ".pipeline-state"))

		s := NewServer(root)
		actions := []map[string]any{
			{"action": "list"},
			{"action": "next"},
			{"action": "add", "id": "T-1", "title": "Should fail"},
			{"action": "done", "id": "T-1"},
			{"action": "fail", "id": "T-1", "reason": "nope"},
		}
		for _, args := range actions {
			text, isErr := callMCPTool(t, s, "pipeline_queue", args)
			if !isErr {
				t.Errorf("SEC-03: action %v succeeded despite symlinked .pipeline-state: %s", args["action"], text)
			}
		}

		entries, err := os.ReadDir(outside)
		if err != nil {
			t.Fatalf("readdir outside: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("SEC-03: files were written through symlinked .pipeline-state into outside dir: %v", entries)
		}
	})

	t.Run("SEC-03 refuses symlinked .pipeline-state/queue.json targeting .pipeline-ai.json", func(t *testing.T) {
		root := t.TempDir()
		const originalConfig = `{"version":1,"project_type":"cli","protected_paths":["internal/"]}`
		cfgPath := filepath.Join(root, ".pipeline-ai.json")
		if err := os.WriteFile(cfgPath, []byte(originalConfig), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		stateDir := filepath.Join(root, ".pipeline-state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatalf("mkdir stateDir: %v", err)
		}
		createTestSymlink(t, cfgPath, filepath.Join(stateDir, "queue.json"))

		s := NewServer(root)
		actions := []map[string]any{
			{"action": "list"},
			{"action": "next"},
			{"action": "add", "id": "T-1", "title": "Must not clobber config"},
			{"action": "done", "id": "T-1"},
			{"action": "fail", "id": "T-1", "reason": "nope"},
		}
		for _, args := range actions {
			text, isErr := callMCPTool(t, s, "pipeline_queue", args)
			if !isErr {
				t.Errorf("SEC-03: action %v succeeded despite symlinked queue.json: %s", args["action"], text)
			}
		}

		after, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf("read config after attack: %v", err)
		}
		if string(after) != originalConfig {
			t.Fatalf("SEC-03: .pipeline-ai.json was modified through symlinked queue.json!")
		}
	})

	t.Run("SEC-03 refuses non-regular queue.json and non-directory .pipeline-state", func(t *testing.T) {
		// Case 1: queue.json is a directory
		root1 := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root1, ".pipeline-state", "queue.json"), 0o755); err != nil {
			t.Fatalf("mkdir queue.json dir: %v", err)
		}
		s1 := NewServer(root1)
		for _, args := range []map[string]any{{"action": "list"}, {"action": "add", "id": "T-1", "title": "Title"}} {
			text, isErr := callMCPTool(t, s1, "pipeline_queue", args)
			if !isErr {
				t.Errorf("SEC-03: expected isError=true when queue.json is a directory (%v): %s", args["action"], text)
			}
		}

		// Case 2: .pipeline-state is a regular file
		root2 := t.TempDir()
		if err := os.WriteFile(filepath.Join(root2, ".pipeline-state"), []byte("file"), 0o644); err != nil {
			t.Fatalf("write .pipeline-state file: %v", err)
		}
		s2 := NewServer(root2)
		for _, args := range []map[string]any{{"action": "list"}, {"action": "add", "id": "T-1", "title": "Title"}} {
			text, isErr := callMCPTool(t, s2, "pipeline_queue", args)
			if !isErr {
				t.Errorf("SEC-03: expected isError=true when .pipeline-state is a regular file (%v): %s", args["action"], text)
			}
		}
	})

	t.Run("SEC-05 strict validation bounds types and control characters", func(t *testing.T) {
		root := t.TempDir()
		s := NewServer(root)

		// Seed one valid task for duplicate/fail/done checks.
		if text, isErr := callMCPTool(t, s, "pipeline_queue", map[string]any{
			"action": "add",
			"id":     "SEED-1",
			"title":  "Seeded task",
		}); isErr {
			t.Fatalf("failed to seed task: %s", text)
		}

		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "missing action", args: map[string]any{}},
			{name: "unknown action", args: map[string]any{"action": "delete"}},
			{name: "non-string action", args: map[string]any{"action": 123}},
			{name: "add missing id", args: map[string]any{"action": "add", "title": "No ID"}},
			{name: "add missing title", args: map[string]any{"action": "add", "id": "T-NO-TITLE"}},
			{name: "add duplicate id", args: map[string]any{"action": "add", "id": "SEED-1", "title": "Dup"}},
			{name: "add invalid kind", args: map[string]any{"action": "add", "id": "T-BAD-KIND", "title": "Title", "kind": "deploy"}},
			{name: "add non-string kind", args: map[string]any{"action": "add", "id": "T-KIND-INT", "title": "Title", "kind": 42}},
			{name: "id exceeds 128 bytes", args: map[string]any{"action": "add", "id": strings.Repeat("x", 129), "title": "Title"}},
			{name: "id contains NUL", args: map[string]any{"action": "add", "id": "BAD\x00ID", "title": "Title"}},
			{name: "id contains newline", args: map[string]any{"action": "add", "id": "BAD\nID", "title": "Title"}},
			{name: "id contains carriage return", args: map[string]any{"action": "add", "id": "BAD\rID", "title": "Title"}},
			{name: "id contains tab", args: map[string]any{"action": "add", "id": "BAD\tID", "title": "Title"}},
			{name: "id contains bell 0x07", args: map[string]any{"action": "add", "id": "BAD\x07ID", "title": "Title"}},
			{name: "id contains DEL 0x7f", args: map[string]any{"action": "add", "id": "BAD\x7fID", "title": "Title"}},
			{name: "id non-string", args: map[string]any{"action": "add", "id": 100, "title": "Title"}},
			{name: "title exceeds 512 bytes", args: map[string]any{"action": "add", "id": "T-LONG-TITLE", "title": strings.Repeat("t", 513)}},
			{name: "title contains NUL", args: map[string]any{"action": "add", "id": "T-NUL-TITLE", "title": "bad\x00title"}},
			{name: "title non-string", args: map[string]any{"action": "add", "id": "T-INT-TITLE", "title": 999}},
			{name: "max_attempts negative (-1)", args: map[string]any{"action": "add", "id": "T-NEG", "title": "Title", "max_attempts": -1}},
			{name: "max_attempts exceeds 100 (101)", args: map[string]any{"action": "add", "id": "T-101", "title": "Title", "max_attempts": 101}},
			{name: "max_attempts fractional", args: map[string]any{"action": "add", "id": "T-FLT", "title": "Title", "max_attempts": 2.5}},
			{name: "max_attempts string", args: map[string]any{"action": "add", "id": "T-STR", "title": "Title", "max_attempts": "3"}},
			{name: "claim string instead of bool", args: map[string]any{"action": "next", "claim": "true"}},
			{name: "claim int instead of bool", args: map[string]any{"action": "next", "claim": 1}},
			{name: "fail reason exceeds 1024 bytes", args: map[string]any{"action": "fail", "id": "SEED-1", "reason": strings.Repeat("r", 1025)}},
			{name: "fail reason contains NUL", args: map[string]any{"action": "fail", "id": "SEED-1", "reason": "bad\x00reason"}},
			{name: "fail reason non-string", args: map[string]any{"action": "fail", "id": "SEED-1", "reason": 55}},
			{name: "done missing id", args: map[string]any{"action": "done"}},
			{name: "done unknown id", args: map[string]any{"action": "done", "id": "NO-SUCH-TASK"}},
			{name: "fail unknown id", args: map[string]any{"action": "fail", "id": "NO-SUCH-TASK", "reason": "err"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				text, isErr := callMCPTool(t, s, "pipeline_queue", tt.args)
				if !isErr {
					t.Errorf("SEC-05: expected isError=true for %s, got isError=false: %s", tt.name, text)
				}
			})
		}
	})
}

func TestMCPMetricsAudit(t *testing.T) {
	t.Run("SEC-02 absent audit log returns valid empty summary with zero side-effect files", func(t *testing.T) {
		root := t.TempDir()
		s := NewServer(root)

		text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
		if isErr {
			t.Fatalf("expected isError=false when audit log is absent, got true: %s", text)
		}

		var sum audit.Summary
		if err := json.Unmarshal([]byte(text), &sum); err != nil {
			t.Fatalf("output is not valid audit.Summary JSON: %v\nraw:\n%s", err, text)
		}
		if !sum.ChainValid {
			t.Errorf("ChainValid = false, want true (ChainError=%q)", sum.ChainError)
		}
		if sum.TotalEntries != 0 || sum.DenyTotal != 0 || sum.AllowTotal != 0 {
			t.Errorf("expected zero counts on absent audit log, got: %+v", sum)
		}
		if _, err := os.Stat(filepath.Join(root, ".pipeline-state")); !os.IsNotExist(err) {
			t.Errorf("SEC-02: pipeline_metrics_audit created side-effect .pipeline-state directory on absent audit log")
		}
	})

	t.Run("valid hash-chained log with allow deny and false-positive candidates", func(t *testing.T) {
		root := t.TempDir()
		logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")

		base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		entries := []audit.Entry{
			{TS: base.Format(time.RFC3339), AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/mcp/server_test.go", Decision: "deny", Reason: "RBAC test file deny", DeliveryID: "DEL-075"},
			{TS: base.Add(time.Second).Format(time.RFC3339), AgentType: "dev-implementation", Tool: "Edit", TargetPath: "internal/mcp/server_test.go", Decision: "deny", Reason: "RBAC test file deny", DeliveryID: "DEL-075"},
			{TS: base.Add(2 * time.Second).Format(time.RFC3339), AgentType: "test-writer", Tool: "Edit", TargetPath: "internal/mcp/parity_test.go", Decision: "allow", Reason: "authorized", DeliveryID: "DEL-075"},
		}
		for _, e := range entries {
			if _, err := audit.Append(logPath, e, audit.Options{RootDir: root}); err != nil {
				t.Fatalf("audit.Append failed: %v", err)
			}
		}

		s := NewServer(root)
		text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
		if isErr {
			t.Fatalf("expected isError=false for valid audit log, got true: %s", text)
		}

		var sum audit.Summary
		if err := json.Unmarshal([]byte(text), &sum); err != nil {
			t.Fatalf("invalid audit.Summary JSON: %v\nraw:\n%s", err, text)
		}
		if !sum.ChainValid {
			t.Errorf("ChainValid = false, want true (ChainError=%q)", sum.ChainError)
		}
		if sum.TotalEntries != 3 || sum.DenyTotal != 2 || sum.AllowTotal != 1 {
			t.Errorf("unexpected counts: total=%d deny=%d allow=%d", sum.TotalEntries, sum.DenyTotal, sum.AllowTotal)
		}
		if len(sum.FalsePositiveCandidates) != 1 || sum.FalsePositiveCandidates[0].Count != 2 {
			t.Errorf("unexpected FalsePositiveCandidates: %+v", sum.FalsePositiveCandidates)
		}
	})

	t.Run("valid rotated backups and custom hook_audit.path", func(t *testing.T) {
		root := t.TempDir()
		cfgBody := `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"hook_audit": {
				"path": "logs/custom-audit.jsonl",
				"max_bytes": 350,
				"max_backups": 3
			}
		}`
		if err := os.WriteFile(filepath.Join(root, ".pipeline-ai.json"), []byte(cfgBody), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}

		logPath := filepath.Join(root, "logs", "custom-audit.jsonl")
		for i := range 5 {
			_, err := audit.Append(logPath, audit.Entry{
				TS:         time.Date(2026, 12, 20, 12, 0, i, 0, time.UTC).Format(time.RFC3339),
				AgentType:  "dev-implementation",
				Tool:       "Edit",
				TargetPath: "internal/mcp/server_test.go",
				Decision:   "deny",
				Reason:     "blocked edit attempt",
				DeliveryID: "DEL-075",
			}, audit.Options{RootDir: root, MaxBytes: 350, MaxBackups: 3})
			if err != nil {
				t.Fatalf("audit.Append %d failed: %v", i, err)
			}
		}

		s := NewServer(root)
		text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
		if isErr {
			t.Fatalf("expected isError=false for valid rotated custom audit log, got true: %s", text)
		}
		var sum audit.Summary
		if err := json.Unmarshal([]byte(text), &sum); err != nil {
			t.Fatalf("invalid audit.Summary JSON: %v", err)
		}
		if !sum.ChainValid {
			t.Errorf("ChainValid = false, want true (err=%q)", sum.ChainError)
		}
		if sum.RotatedFiles < 1 || sum.FilesVerified < 2 {
			t.Errorf("expected rotated files verified, got rotated=%d verified=%d", sum.RotatedFiles, sum.FilesVerified)
		}
	})

	t.Run("SEC-02 tampered chain returns isError=true with chain_valid=false", func(t *testing.T) {
		root := t.TempDir()
		logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
		if _, err := audit.Append(logPath, audit.Entry{
			TS:         "2026-12-20T12:00:00Z",
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/mcp/server.go",
			Decision:   "deny",
			Reason:     "original reason",
			DeliveryID: "DEL-075",
		}, audit.Options{RootDir: root}); err != nil {
			t.Fatalf("audit.Append failed: %v", err)
		}

		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("read audit log: %v", err)
		}
		tampered := strings.Replace(string(raw), "original reason", "tampered reason", 1)
		if err := os.WriteFile(logPath, []byte(tampered), 0o600); err != nil {
			t.Fatalf("write tampered log: %v", err)
		}

		s := NewServer(root)
		text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
		if !isErr {
			t.Fatalf("SEC-02: expected isError=true for tampered audit chain, got false: %s", text)
		}
		var sum audit.Summary
		if err := json.Unmarshal([]byte(text), &sum); err != nil {
			t.Fatalf("SEC-02: expected structured audit.Summary JSON on tamper, got parse error %v; raw:\n%s", err, text)
		}
		if sum.ChainValid {
			t.Errorf("SEC-02: ChainValid = true on tampered log, want false")
		}
		if strings.TrimSpace(sum.ChainError) == "" {
			t.Errorf("SEC-02: ChainError is empty on tampered log")
		}
	})

	t.Run("SEC-02 missing active log with orphaned .1 backup returns isError=true and chain_valid=false", func(t *testing.T) {
		root := t.TempDir()
		logPath := filepath.Join(root, ".pipeline-state", "hook-audit.jsonl")
		if _, err := audit.Append(logPath, audit.Entry{
			TS:         "2026-12-20T12:00:00Z",
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/mcp/server.go",
			Decision:   "deny",
			Reason:     "rotated entry",
			DeliveryID: "DEL-075",
		}, audit.Options{RootDir: root}); err != nil {
			t.Fatalf("audit.Append failed: %v", err)
		}
		// Rename active log to .1 leaving active log missing.
		if err := os.Rename(logPath, logPath+".1"); err != nil {
			t.Fatalf("rename to .1: %v", err)
		}

		s := NewServer(root)
		text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
		if !isErr {
			t.Fatalf("SEC-02: expected isError=true for orphaned .1 backup, got false: %s", text)
		}
		var sum audit.Summary
		if err := json.Unmarshal([]byte(text), &sum); err != nil {
			t.Fatalf("SEC-02: expected audit.Summary JSON, got %v; raw:\n%s", err, text)
		}
		if sum.ChainValid {
			t.Errorf("SEC-02: ChainValid = true for orphaned .1 backup, want false")
		}
	})

	t.Run("SEC-02 refuses symlinked audit log and symlinked .pipeline-state", func(t *testing.T) {
		// Case 1: symlinked audit log file
		outside := t.TempDir()
		outsideLog := filepath.Join(outside, "external.jsonl")
		if err := os.WriteFile(outsideLog, []byte(""), 0o600); err != nil {
			t.Fatalf("write external log: %v", err)
		}
		root1 := t.TempDir()
		stateDir1 := filepath.Join(root1, ".pipeline-state")
		if err := os.MkdirAll(stateDir1, 0o755); err != nil {
			t.Fatalf("mkdir stateDir1: %v", err)
		}
		createTestSymlink(t, outsideLog, filepath.Join(stateDir1, "hook-audit.jsonl"))

		s1 := NewServer(root1)
		text1, isErr1 := callMCPTool(t, s1, "pipeline_metrics_audit", map[string]any{})
		if !isErr1 {
			t.Errorf("SEC-02: expected isError=true for symlinked audit log, got false: %s", text1)
		}

		// Case 2: symlinked .pipeline-state directory
		root2 := t.TempDir()
		createTestSymlink(t, outside, filepath.Join(root2, ".pipeline-state"))

		s2 := NewServer(root2)
		text2, isErr2 := callMCPTool(t, s2, "pipeline_metrics_audit", map[string]any{})
		if !isErr2 {
			t.Errorf("SEC-02: expected isError=true for symlinked .pipeline-state, got false: %s", text2)
		}
	})

	t.Run("SEC-02 fails closed on malformed .pipeline-ai.json and traversal hook_audit.path", func(t *testing.T) {
		tests := []struct {
			name    string
			cfgBody string
		}{
			{
				name:    "malformed JSON",
				cfgBody: `{"version": 1, broken`,
			},
			{
				name:    "traversal hook_audit.path",
				cfgBody: `{"version":1,"project_type":"cli","protected_paths":["internal/"],"hook_audit":{"path":"../outside.jsonl"}}`,
			},
			{
				name:    "absolute hook_audit.path",
				cfgBody: `{"version":1,"project_type":"cli","protected_paths":["internal/"],"hook_audit":{"path":"/etc/passwd"}}`,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				root := t.TempDir()
				if err := os.WriteFile(filepath.Join(root, ".pipeline-ai.json"), []byte(tt.cfgBody), 0o644); err != nil {
					t.Fatalf("write config: %v", err)
				}
				s := NewServer(root)
				text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
				if !isErr {
					t.Errorf("SEC-02: expected isError=true for %s, got false: %s", tt.name, text)
				}
			})
		}
	})

	t.Run("SEC-02 ignores out-of-root parent .pipeline-ai.json", func(t *testing.T) {
		parent := t.TempDir()
		// Parent has a custom audit path that does NOT match child's default log.
		parentCfg := `{
			"version": 1,
			"project_type": "cli",
			"protected_paths": ["internal/"],
			"hook_audit": {"path": "parent-only.jsonl"}
		}`
		if err := os.WriteFile(filepath.Join(parent, ".pipeline-ai.json"), []byte(parentCfg), 0o644); err != nil {
			t.Fatalf("write parent config: %v", err)
		}

		childRoot := filepath.Join(parent, "child-repo")
		if err := os.MkdirAll(childRoot, 0o755); err != nil {
			t.Fatalf("mkdir childRoot: %v", err)
		}
		childLog := filepath.Join(childRoot, ".pipeline-state", "hook-audit.jsonl")
		if _, err := audit.Append(childLog, audit.Entry{
			TS:         "2026-12-20T12:00:00Z",
			AgentType:  "dev-implementation",
			Tool:       "Edit",
			TargetPath: "internal/mcp/server_test.go",
			Decision:   "deny",
			Reason:     "child repo denial",
			DeliveryID: "DEL-075",
		}, audit.Options{RootDir: childRoot}); err != nil {
			t.Fatalf("append child audit log: %v", err)
		}

		s := NewServer(childRoot)
		text, isErr := callMCPTool(t, s, "pipeline_metrics_audit", map[string]any{})
		if isErr {
			t.Fatalf("SEC-02: expected childRoot audit to succeed ignoring out-of-root parent config, got error: %s", text)
		}
		var sum audit.Summary
		if err := json.Unmarshal([]byte(text), &sum); err != nil {
			t.Fatalf("invalid audit.Summary JSON: %v", err)
		}
		if !sum.ChainValid || sum.TotalEntries != 1 {
			t.Errorf("expected child log summary (chain_valid=true, total_entries=1), got: %+v", sum)
		}
	})
}

func TestMCPParityRootContainmentSEC01(t *testing.T) {
	outside := t.TempDir()
	root := t.TempDir()

	// Create fixtures inside root:
	// - valid subdir
	// - regular file (non-dir)
	// - symlink escaping to outside
	// - nested symlink escaping to outside
	// - symlink loop (loop-a <-> loop-b)
	subDir := filepath.Join(root, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	regFile := filepath.Join(root, "not-a-dir.txt")
	if err := os.WriteFile(regFile, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write regular file: %v", err)
	}
	createTestSymlink(t, outside, filepath.Join(root, "escape-link"))
	createTestSymlink(t, outside, filepath.Join(subDir, "nested-escape"))
	createTestSymlink(t, filepath.Join(root, "loop-b"), filepath.Join(root, "loop-a"))
	createTestSymlink(t, filepath.Join(root, "loop-a"), filepath.Join(root, "loop-b"))

	badDirs := []struct {
		name string
		dir  any
	}{
		{name: "parent traversal ..", dir: ".."},
		{name: "parent traversal ../outside", dir: "../outside"},
		{name: "nested traversal sub/../../outside", dir: "sub/../../outside"},
		{name: "absolute path outside root", dir: outside},
		{name: "UNC path //host/share/dir", dir: "//host/share/dir"},
		{name: "symlink escaping root", dir: "escape-link"},
		{name: "nested symlink escaping root", dir: "sub/nested-escape"},
		{name: "symlink loop", dir: "loop-a"},
		{name: "NUL byte in dir", dir: "sub\x00evil"},
		{name: "regular file non-dir", dir: "not-a-dir.txt"},
		{name: "non-existent directory", dir: "does-not-exist"},
		{name: "non-string dir int", dir: 42},
		{name: "non-string dir bool", dir: true},
		{name: "non-string dir array", dir: []any{"."}},
	}

	toolCalls := []struct {
		toolName string
		baseArgs func() map[string]any
	}{
		{
			toolName: "pipeline_triage_classify",
			baseArgs: func() map[string]any {
				return map[string]any{"text": "add new endpoint to API"}
			},
		},
		{
			toolName: "pipeline_pr_comments",
			baseArgs: func() map[string]any {
				return map[string]any{"pr": 1}
			},
		},
		{
			toolName: "pipeline_queue",
			baseArgs: func() map[string]any {
				return map[string]any{"action": "list"}
			},
		},
		{
			toolName: "pipeline_metrics_audit",
			baseArgs: func() map[string]any {
				return map[string]any{}
			},
		},
	}

	for _, tc := range toolCalls {
		for _, bd := range badDirs {
			t.Run(tc.toolName+"/"+bd.name, func(t *testing.T) {
				prCalled := false
				s := NewServer(root)
				s.prRunner = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
					prCalled = true
					return []byte(`{"number":1,"title":"x","url":""}`), nil
				}

				args := tc.baseArgs()
				args["dir"] = bd.dir

				text, isErr := callMCPTool(t, s, tc.toolName, args)
				if !isErr {
					t.Errorf("SEC-01: %s accepted adversarial dir %v (%s), got isError=false: %s", tc.toolName, bd.dir, bd.name, text)
				}
				if tc.toolName == "pipeline_pr_comments" && prCalled {
					t.Errorf("SEC-01: pipeline_pr_comments invoked prRunner despite rejected dir %v (%s)", bd.dir, bd.name)
				}
			})
		}
	}
}

func TestMCPParityContainedConfigSymlinkAndNonRegularRefusal(t *testing.T) {
	const secretSentinel = "SENTINEL_SECRET_DO_NOT_LEAK_DEL075_XYZ987"

	type fixtureCase struct {
		name       string
		setup      func(t *testing.T, root, outside string)
		forbidLeak string
	}

	fixtures := []fixtureCase{
		{
			name: "symlinked .pipeline-ai.json pointing to valid external config",
			setup: func(t *testing.T, root, outside string) {
				extCfg := filepath.Join(outside, "external-config.json")
				body := `{"version":1,"project_type":"cli","protected_paths":["internal/"],"security_surface_paths":["internal/external/"]}`
				if err := os.WriteFile(extCfg, []byte(body), 0o644); err != nil {
					t.Fatalf("write external config: %v", err)
				}
				createTestSymlink(t, extCfg, filepath.Join(root, ".pipeline-ai.json"))
			},
		},
		{
			name: "symlinked .pipeline-ai.json pointing to sensitive non-JSON file outside root",
			setup: func(t *testing.T, root, outside string) {
				secretFile := filepath.Join(outside, "secret.env")
				if err := os.WriteFile(secretFile, []byte("SECRET_TOKEN="+secretSentinel+"\n"), 0o600); err != nil {
					t.Fatalf("write secret file: %v", err)
				}
				createTestSymlink(t, secretFile, filepath.Join(root, ".pipeline-ai.json"))
			},
			forbidLeak: secretSentinel,
		},
		{
			name: "dangling symlink .pipeline-ai.json",
			setup: func(t *testing.T, root, outside string) {
				createTestSymlink(t, filepath.Join(outside, "nonexistent-target.json"), filepath.Join(root, ".pipeline-ai.json"))
			},
		},
		{
			name: "directory named .pipeline-ai.json",
			setup: func(t *testing.T, root, _ string) {
				if err := os.MkdirAll(filepath.Join(root, ".pipeline-ai.json"), 0o755); err != nil {
					t.Fatalf("mkdir .pipeline-ai.json dir: %v", err)
				}
			},
		},
	}

	tools := []struct {
		name string
		args map[string]any
	}{
		{
			name: "pipeline_triage_classify",
			args: map[string]any{"text": "add health endpoint to API server", "paths": []any{"internal/external/handler.go"}},
		},
		{
			name: "pipeline_metrics_audit",
			args: map[string]any{},
		},
	}

	for _, tool := range tools {
		for _, fx := range fixtures {
			t.Run(tool.name+"/"+fx.name, func(t *testing.T) {
				outside := t.TempDir()
				root := t.TempDir()
				fx.setup(t, root, outside)

				s := NewServer(root)
				text, isErr := callMCPTool(t, s, tool.name, tool.args)
				if !isErr {
					t.Errorf("BLOCKER: %s must fail closed (isError=true) for %s, got isError=false: %s", tool.name, fx.name, text)
				}
				if fx.forbidLeak != "" {
					if strings.Contains(text, fx.forbidLeak) {
						t.Errorf("BLOCKER: %s leaked external file sentinel %q in error output: %s", tool.name, fx.forbidLeak, text)
					}
					if strings.Contains(strings.ToLower(text), "invalid json") {
						t.Errorf("BLOCKER: %s followed symlink and parsed external non-JSON file instead of refusing symlink pre-I/O: %s", tool.name, text)
					}
				}
			})
		}
	}
}
