package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

const cfgBody = `{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": ["internal/", "frontend/src/"],
  "editor_agents": ["dev-implementation", "test-writer"]
}`

func setupProject(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(body), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return dir
}

func TestRun(t *testing.T) {
	root := setupProject(t, cfgBody)
	protected := filepath.Join(root, "internal", "auth", "token.go")
	unprotected := filepath.Join(root, "docs-ai", "note.md")

	tests := []struct {
		name               string
		payload            string
		want               int
		wantStderrContains string
	}{
		{
			name:    "main session on protected path blocks",
			payload: `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			want:    exitBlock,
		},
		{
			name:    "authorized agent passes",
			payload: `{"tool_name":"Edit","agent_type":"dev-implementation","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			want:    exitAllow,
		},
		{
			name:    "unauthorized agent blocks",
			payload: `{"tool_name":"Write","agent_type":"pm-triage","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			want:    exitBlock,
		},
		{
			name:    "unprotected path passes",
			payload: `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"` + unprotected + `"}}`,
			want:    exitAllow,
		},
		{
			name:    "read tool passes",
			payload: `{"tool_name":"Read","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			want:    exitAllow,
		},
		{
			name:    "MultiEdit is covered",
			payload: `{"tool_name":"MultiEdit","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			want:    exitBlock,
		},
		{
			name:    "edit payload without file_path blocks",
			payload: `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{}}`,
			want:    exitBlock,
		},
		{
			name:    "edit payload with empty file_path blocks",
			payload: `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"   "}}`,
			want:    exitBlock,
		},
		{
			name:               "invalid JSON blocks fail-closed suggesting doctor",
			payload:            `{"tool_name":`,
			want:               exitBlock,
			wantStderrContains: "doctor",
		},
		{
			name:               "empty stdin blocks fail-closed suggesting doctor",
			payload:            "",
			want:               exitBlock,
			wantStderrContains: "doctor",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(tt.payload), &stdout, &stderr)
			if got != tt.want {
				t.Errorf("run = %d, want %d (stderr: %s)", got, tt.want, stderr.String())
			}
			if tt.wantStderrContains != "" && !strings.Contains(stderr.String(), tt.wantStderrContains) {
				t.Errorf("stderr does not contain %q (stderr: %s)", tt.wantStderrContains, stderr.String())
			}
		})
	}
}

// TestRootLevelFieldRegression pins the bug that existed in the bash version: the path
// arrives in tool_input.file_path. A payload with file_path at the root must not
// block anything because that is not the real PreToolUse format.
func TestRootLevelFieldRegression(t *testing.T) {
	root := setupProject(t, cfgBody)
	protected := filepath.Join(root, "internal", "auth", "token.go")

	payload := `{"tool_name":"Edit","cwd":"` + root + `","file_path":"` + protected + `"}`

	var stdout, stderr bytes.Buffer
	if got := run(strings.NewReader(payload), &stdout, &stderr); got != exitAllow {
		t.Errorf("run = %d, want %d: root-level field is not the PreToolUse format", got, exitAllow)
	}
}

func TestMalformedConfigBlocks(t *testing.T) {
	root := setupProject(t, `{"version":1,`)
	payload := `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"` + filepath.Join(root, "internal", "x.go") + `"}}`

	var stdout, stderr bytes.Buffer
	if got := run(strings.NewReader(payload), &stdout, &stderr); got != exitBlock {
		t.Errorf("run = %d, want %d: malformed config must block", got, exitBlock)
	}
	if !strings.Contains(stderr.String(), config.FileName) {
		t.Errorf("stderr does not mention config file: %s", stderr.String())
	}
}

func TestBlockMessageGuidance(t *testing.T) {
	root := setupProject(t, cfgBody)
	payload := `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"` + filepath.Join(root, "internal", "x.go") + `"}}`

	var stdout, stderr bytes.Buffer
	run(strings.NewReader(payload), &stdout, &stderr)
	msg := stderr.String()

	for _, want := range []string{"BLOCKED", "/triage", "dev-implementation"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message does not contain %q:\n%s", want, msg)
		}
	}
}

func TestAntigravityProtocol(t *testing.T) {
	root := setupProject(t, cfgBody)
	protected := filepath.Join(root, "internal", "auth", "token.go")
	unprotected := filepath.Join(root, "docs-ai", "note.md")

	tests := []struct {
		name         string
		payload      string
		wantExit     int
		wantDecision string
		containsText string
	}{
		{
			name: "write_to_file on protected path blocks",
			payload: `{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": "` + protected + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "BLOCKED by pipeline-ai",
		},
		{
			name: "replace_file_content on protected path blocks",
			payload: `{
				"toolCall": {"name": "replace_file_content", "args": {"TargetFile": "` + protected + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "dev-implementation",
		},
		{
			name: "multi_replace_file_content on protected path blocks",
			payload: `{
				"toolCall": {"name": "multi_replace_file_content", "args": {"TargetFile": "` + protected + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "BLOCKED",
		},
		{
			name: "authorized agent in subagentId passes",
			payload: `{
				"toolCall": {"name": "replace_file_content", "args": {"TargetFile": "` + protected + `"}},
				"workspacePaths": ["` + root + `"],
				"subagentId": "dev-implementation"
			}`,
			wantExit:     exitAllow,
			wantDecision: "allow",
		},
		{
			name: "write_to_file on unprotected path passes",
			payload: `{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": "` + unprotected + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "allow",
		},
		{
			name: "non-edit tool passes",
			payload: `{
				"toolCall": {"name": "run_command", "args": {"CommandLine": "go test ./..."}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "allow",
		},
		{
			name: "NotebookEdit on protected path with notebook_path and unauthorized agent blocks",
			payload: `{
				"toolCall": {"name": "NotebookEdit", "args": {"notebook_path": "` + filepath.Join(root, "internal", "foo.go") + `"}},
				"workspacePaths": ["` + root + `"],
				"subagentId": "pm-triage"
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "BLOCKED",
		},
		{
			name: "NotebookEdit on protected path with notebook_path in main session blocks",
			payload: `{
				"toolCall": {"name": "NotebookEdit", "args": {"notebook_path": "` + filepath.Join(root, "internal", "foo.go") + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "BLOCKED",
		},
		{
			name: "write_to_file with missing path blocks with deny",
			payload: `{
				"toolCall": {"name": "write_to_file", "args": {}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
		},
		{
			name: "write_to_file with empty path blocks with deny",
			payload: `{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": "   "}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
		},
		{
			name: "Edit with missing path blocks with deny",
			payload: `{
				"toolCall": {"name": "Edit", "args": {}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
		},
		{
			name:         "malformed Antigravity payload containing toolCall replies with deny",
			payload:      `{"toolCall": {"name": "write_to_file", "args": {`,
			wantExit:     exitAllow,
			wantDecision: "deny",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(tt.payload), &stdout, &stderr)
			if got != tt.wantExit {
				t.Errorf("exit = %d, want %d", got, tt.wantExit)
			}
			outStr := stdout.String()
			if !strings.Contains(outStr, `"decision":"`+tt.wantDecision+`"`) {
				t.Errorf("stdout does not have decision %q: %s", tt.wantDecision, outStr)
			}
			if tt.containsText != "" && !strings.Contains(outStr, tt.containsText) {
				t.Errorf("stdout does not contain %q: %s", tt.containsText, outStr)
			}
		})
	}
}

func TestAntigravityMalformedConfig(t *testing.T) {
	root := setupProject(t, `{"version":1,`)
	payload := `{
		"toolCall": {"name": "write_to_file", "args": {"TargetFile": "` + filepath.Join(root, "internal", "x.go") + `"}},
		"workspacePaths": ["` + root + `"]
	}`

	var stdout, stderr bytes.Buffer
	got := run(strings.NewReader(payload), &stdout, &stderr)
	if got != exitAllow {
		t.Errorf("exit = %d, want %d", got, exitAllow)
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, `"decision":"deny"`) {
		t.Errorf("stdout does not have decision deny: %s", outStr)
	}
	if !strings.Contains(outStr, config.FileName) {
		t.Errorf("stdout does not mention config file: %s", outStr)
	}
}

type errReader struct{}

func (errReader) Read(p []byte) (n int, err error) {
	return 0, errors.New("simulated read error")
}

func TestUnreadableStdinBlocks(t *testing.T) {
	var stdout, stderr bytes.Buffer
	got := run(errReader{}, &stdout, &stderr)
	if got != exitBlock {
		t.Errorf("run = %d, want %d for unreadable stdin", got, exitBlock)
	}
	if !strings.Contains(stderr.String(), "doctor") {
		t.Errorf("stderr does not suggest doctor: %s", stderr.String())
	}
}

func setActiveDelivery(t *testing.T, root, delivID, taskCode string, expiresAt time.Time) {
	t.Helper()
	dir := filepath.Join(root, ".pipeline-state")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir .pipeline-state: %v", err)
	}
	body := fmt.Sprintf(`{
  "delivery_id": %q,
  "task_code": %q,
  "opened_at": %q,
  "expires_at": %q
}`, delivID, taskCode, time.Now().UTC().Format(time.RFC3339), expiresAt.UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, "active-delivery.json"), []byte(body), 0o644); err != nil {
		t.Fatalf("write active-delivery.json: %v", err)
	}
}

func TestHybridGateActiveDelivery(t *testing.T) {
	root := setupProject(t, cfgBody)
	protected := filepath.Join(root, "internal", "auth", "token.go")

	tests := []struct {
		name         string
		setupState   func(t *testing.T, root string)
		payload      string
		wantExit     int
		wantDecision string
		containsText string
	}{
		{
			name: "main session allowed with valid active delivery in CLI protocol",
			setupState: func(t *testing.T, root string) {
				setActiveDelivery(t, root, "DEL-010", "TASK-010", time.Now().Add(1*time.Hour))
			},
			payload:  `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			wantExit: exitAllow,
		},
		{
			name: "main session allowed with valid active delivery in Antigravity protocol",
			setupState: func(t *testing.T, root string) {
				setActiveDelivery(t, root, "DEL-010", "TASK-010", time.Now().Add(1*time.Hour))
			},
			payload: `{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": "` + protected + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "allow",
		},
		{
			name: "main session blocked when active delivery is expired in CLI protocol",
			setupState: func(t *testing.T, root string) {
				setActiveDelivery(t, root, "DEL-010", "TASK-010", time.Now().Add(-15*time.Minute))
			},
			payload:      `{"tool_name":"Edit","cwd":"` + root + `","tool_input":{"file_path":"` + protected + `"}}`,
			wantExit:     exitBlock,
			containsText: "expir",
		},
		{
			name: "main session blocked when active delivery is expired in Antigravity protocol",
			setupState: func(t *testing.T, root string) {
				setActiveDelivery(t, root, "DEL-010", "TASK-010", time.Now().Add(-15*time.Minute))
			},
			payload: `{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": "` + protected + `"}},
				"workspacePaths": ["` + root + `"]
			}`,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "expir",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subRoot := setupProject(t, cfgBody)
			subProtected := filepath.Join(subRoot, "internal", "auth", "token.go")
			payload := strings.ReplaceAll(tt.payload, protected, subProtected)
			payload = strings.ReplaceAll(payload, root, subRoot)

			if tt.setupState != nil {
				tt.setupState(t, subRoot)
			}

			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(payload), &stdout, &stderr)
			if got != tt.wantExit {
				t.Errorf("exit = %d, want %d (stderr: %s, stdout: %s)", got, tt.wantExit, stderr.String(), stdout.String())
			}

			if tt.wantDecision != "" {
				outStr := stdout.String()
				if !strings.Contains(outStr, `"decision":"`+tt.wantDecision+`"`) {
					t.Errorf("stdout does not contain decision %q: %s", tt.wantDecision, outStr)
				}
			}

			if tt.containsText != "" {
				combined := stdout.String() + "\n" + stderr.String()
				if !strings.Contains(strings.ToLower(combined), strings.ToLower(tt.containsText)) {
					t.Errorf("output does not contain %q (stdout: %s, stderr: %s)", tt.containsText, stdout.String(), stderr.String())
				}
			}
		})
	}
}

func TestImmutablePathsHookBlocking(t *testing.T) {
	const cfgWithImmutable = `{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": ["internal/", "cmd/"],
  "immutable_paths": [
    ".pipeline-ai.json",
    "AGENTS.md",
    "internal/core/"
  ],
  "editor_agents": ["dev-implementation", "test-writer"]
}`

	tests := []struct {
		name         string
		filePath     string
		agentType    string
		withDelivery bool
		wantExit     int
		wantDecision string
		containsText string
	}{
		{
			name:         "dev-implementation trying to edit .pipeline-ai.json always blocks",
			filePath:     ".pipeline-ai.json",
			agentType:    "dev-implementation",
			withDelivery: false,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "immutable",
		},
		{
			name:         "main session with active delivery trying to edit AGENTS.md always blocks",
			filePath:     "AGENTS.md",
			agentType:    "",
			withDelivery: true,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "immutable",
		},
		{
			name:         "dev-implementation with active delivery trying to edit file in internal/core/ always blocks",
			filePath:     filepath.Join("internal", "core", "guard.go"),
			agentType:    "dev-implementation",
			withDelivery: true,
			wantExit:     exitAllow,
			wantDecision: "deny",
			containsText: "immutable",
		},
		{
			name:         "dev-implementation trying to edit regular protected path (non-immutable) passes",
			filePath:     filepath.Join("internal", "auth", "token.go"),
			agentType:    "dev-implementation",
			withDelivery: false,
			wantExit:     exitAllow,
			wantDecision: "allow",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t, cfgWithImmutable)
			target := filepath.Join(root, tt.filePath)

			if tt.withDelivery {
				setActiveDelivery(t, root, "DEL-010", "TASK-010", time.Now().Add(1*time.Hour))
			}

			payload := fmt.Sprintf(`{
				"toolCall": {"name": "write_to_file", "args": {"TargetFile": %q}},
				"workspacePaths": [%q],
				"subagentId": %q
			}`, target, root, tt.agentType)

			var stdout, stderr bytes.Buffer
			got := run(strings.NewReader(payload), &stdout, &stderr)
			if got != tt.wantExit {
				t.Errorf("exit = %d, want %d (stderr: %s)", got, tt.wantExit, stderr.String())
			}

			outStr := stdout.String()
			if tt.wantDecision != "" && !strings.Contains(outStr, `"decision":"`+tt.wantDecision+`"`) {
				t.Errorf("stdout does not contain decision %q: %s", tt.wantDecision, outStr)
			}
			if tt.containsText != "" {
				combined := strings.ToLower(stdout.String() + "\n" + stderr.String())
				if !strings.Contains(combined, strings.ToLower(tt.containsText)) {
					t.Errorf("output does not mention immutability: stdout=%s stderr=%s", stdout.String(), stderr.String())
				}
			}
		})
	}
}
