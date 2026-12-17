// Package hook implements the PreToolUse hook logic for Antigravity and legacy compatibility.
package hook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state"
)

const (
	ExitAllow = 0
	ExitBlock = 2
)

type toolCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type hookInput struct {
	ToolCall       *toolCall `json:"toolCall"`
	WorkspacePaths []string  `json:"workspacePaths"`
	SubagentID     string    `json:"subagentId"`

	ToolName  string `json:"tool_name"`
	AgentType string `json:"agent_type"`
	CWD       string `json:"cwd"`
	ToolInput *struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"tool_input"`
}

type antigravityOutput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

var editTools = map[string]bool{
	"write_to_file":              true,
	"replace_file_content":       true,
	"multi_replace_file_content": true,
	"Edit":                       true,
	"Write":                      true,
	"MultiEdit":                  true,
	"NotebookEdit":               true,
}

func (in *hookInput) isAntigravity() bool {
	return in.ToolCall != nil
}

func (in *hookInput) toolName() string {
	if in.ToolCall != nil {
		return in.ToolCall.Name
	}
	return in.ToolName
}

func (in *hookInput) filePath() string {
	if in.ToolCall != nil && in.ToolCall.Args != nil {
		for _, k := range []string{"TargetFile", "target_file", "file_path", "FilePath", "path", "Path", "NotebookPath", "notebook_path"} {
			if val, ok := in.ToolCall.Args[k]; ok {
				if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
	}
	if in.ToolInput != nil {
		if s := strings.TrimSpace(in.ToolInput.FilePath); s != "" {
			return s
		}
		if s := strings.TrimSpace(in.ToolInput.NotebookPath); s != "" {
			return s
		}
	}
	return ""
}

func (in *hookInput) resolveAgent() (string, error) {
	sub := strings.TrimSpace(in.SubagentID)
	legacy := strings.TrimSpace(in.AgentType)
	if strings.ContainsRune(sub, 0) || strings.ContainsRune(legacy, 0) {
		return "", errors.New("agent identity field contains invalid NUL byte")
	}
	if sub != "" && legacy != "" && !strings.EqualFold(sub, legacy) {
		return "", fmt.Errorf("conflicting agent identity fields: subagentId=%q vs agent_type=%q", sub, legacy)
	}
	if in.isAntigravity() {
		if sub != "" {
			return sub, nil
		}
		return legacy, nil
	}
	if legacy != "" {
		return legacy, nil
	}
	return sub, nil
}

func resolveTargetPath(rawPath, startDir, cfgRoot string) string {
	norm := strings.ReplaceAll(rawPath, "\\", "/")
	if filepath.IsAbs(norm) || isWindowsDrivePath(norm) {
		return norm
	}
	base := strings.TrimSpace(startDir)
	if base == "" || !filepath.IsAbs(base) {
		base = cfgRoot
	}
	if base == "" {
		return norm
	}
	return filepath.Join(base, filepath.FromSlash(norm))
}

func isWindowsDrivePath(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func (in *hookInput) startDir() string {
	if len(in.WorkspacePaths) > 0 && strings.TrimSpace(in.WorkspacePaths[0]) != "" {
		return in.WorkspacePaths[0]
	}
	if in.CWD != "" {
		return in.CWD
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// Run executes the write validation for the PreToolUse hook.
func Run(stdin io.Reader, stdout, stderr io.Writer) int {
	raw, err := io.ReadAll(stdin)
	if err != nil {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: failed to read hook stdin: %v\nRun 'pipeline-ai doctor' to check the environment.\n", err)
		fmt.Fprint(stderr, msg)
		return replyDeny(false, msg, stdout)
	}

	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: unreadable hook payload or invalid JSON: %v\nRun 'pipeline-ai doctor' to check the IDE or environment integrity.\n", err)
		fmt.Fprint(stderr, msg)
		isAnti := strings.Contains(string(raw), "toolCall")
		return replyDeny(isAnti, msg, stdout)
	}

	tool := in.toolName()
	if !editTools[tool] {
		return replyAllow(in.isAntigravity(), stdout)
	}

	if !in.isAntigravity() && in.ToolInput == nil {
		return replyAllow(false, stdout)
	}

	path := in.filePath()
	if path == "" {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: edit tool %q invoked with missing or empty file path.\n", tool)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}
	if strings.ContainsRune(path, 0) {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: edit tool %q invoked with invalid NUL byte in file path.\n", tool)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}

	agent, agentErr := in.resolveAgent()
	if agentErr != nil {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: %v.\n", agentErr)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}

	start := in.startDir()
	cfg, err := config.Load(start)
	if err != nil {
		if err == config.ErrNotFound {
			return replyAllow(in.isAntigravity(), stdout)
		}
		msg := fmt.Sprintf("pipeline-hook: %v\nFix %s before editing files.\n", err, config.FileName)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}

	path = resolveTargetPath(path, start, cfg.Root())

	if cfg.IsImmutable(path) {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: path %q is strictly immutable (no agent is allowed to write to it directly).\n", path)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}

	if agent != "" {
		if allowed, rbacReason := cfg.CheckAgentWrite(agent, path); !allowed {
			msg := rbacBlockMessage(path, agent, rbacReason)
			fmt.Fprint(stderr, msg)
			return replyDeny(in.isAntigravity(), msg, stdout)
		}
	}

	if !cfg.IsProtected(path) {
		return replyAllow(in.isAntigravity(), stdout)
	}
	if cfg.IsEditorAgent(agent) {
		return replyAllow(in.isAntigravity(), stdout)
	}

	// Active delivery allows edits to protected paths only for the main session.
	// Named non-editor agents (e.g., pm-triage, code-reviewer) remain read-only.
	if agent == "" {
		active, activeErr := state.IsActive(cfg.Root())
		if active {
			return replyAllow(in.isAntigravity(), stdout)
		}
		if errors.Is(activeErr, state.ErrExpired) {
			activeDel, _ := state.Get(cfg.Root())
			var delID, expStr string
			if activeDel != nil {
				delID = activeDel.DeliveryID
				expStr = activeDel.ExpiresAt.Format(time.RFC3339)
			}
			msg := fmt.Sprintf("BLOCKED by pipeline-ai: active delivery %s expired at %s. Renew with 'pipeline-ai delivery open %s' or finalize with 'pipeline-ai delivery close'.\n", delID, expStr, delID)
			fmt.Fprint(stderr, msg)
			return replyDeny(in.isAntigravity(), msg, stdout)
		}
	}

	msg := blockMessage(path, agent, cfg)
	fmt.Fprint(stderr, msg)
	return replyDeny(in.isAntigravity(), msg, stdout)
}

func replyAllow(isAntigravity bool, stdout io.Writer) int {
	if isAntigravity {
		_ = json.NewEncoder(stdout).Encode(antigravityOutput{Decision: "allow"})
	}
	return ExitAllow
}

func replyDeny(isAntigravity bool, reason string, stdout io.Writer) int {
	if isAntigravity {
		_ = json.NewEncoder(stdout).Encode(antigravityOutput{
			Decision: "deny",
			Reason:   reason,
		})
		return ExitAllow
	}
	return ExitBlock
}

func rbacBlockMessage(path, agentType, reason string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "BLOCKED by pipeline-ai (agent RBAC): agent %q is not permitted to write to %q.\n", agentType, path)
	if reason != "" {
		fmt.Fprintf(&b, "  reason: %s\n", reason)
	}
	b.WriteString("To adjust per-agent write permissions, edit agent_permissions in " + config.FileName + ".\n")

	return b.String()
}

func blockMessage(path, agentType string, cfg *config.Config) string {
	var b strings.Builder

	b.WriteString("BLOCKED by pipeline-ai: direct edit to a protected path.\n\n")
	fmt.Fprintf(&b, "  file:   %s\n", path)
	if agentType == "" {
		b.WriteString("  source: main session\n")
	} else {
		fmt.Fprintf(&b, "  source: agent %q (no write permission)\n", agentType)
	}

	b.WriteString("\nCode can only be modified by pipeline agents or while a delivery is active.\n")
	b.WriteString("To allow edits in the main session, open a delivery with 'pipeline-ai delivery open <DEL-ID>'.\n")
	b.WriteString("Authorized agents:\n")
	if len(cfg.EditorAgents) == 0 {
		b.WriteString("  (none configured in editor_agents)\n")
	}
	for _, a := range cfg.EditorAgents {
		fmt.Fprintf(&b, "  - %s\n", a)
	}

	b.WriteString("\nNext step: start the task with /triage to route it to the right agent.\n")
	b.WriteString("To change the protected scope, edit protected_paths in " + config.FileName + ".\n")

	return b.String()
}
