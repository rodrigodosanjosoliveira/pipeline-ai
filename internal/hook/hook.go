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

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/audit"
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
		Path         string `json:"path"`
		Source       string `json:"source"`
		Destination  string `json:"destination"`
		OldPath      string `json:"old_path"`
		NewPath      string `json:"new_path"`
		From         string `json:"from"`
		To           string `json:"to"`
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
	"write_file":                 true,
	"edit_file":                  true,
	"create_file":                true,
	"patch_file":                 true,
	"apply_patch":                true,
	"delete_file":                true,
	"move_file":                  true,
	"edit":                       true,
	"write":                      true,
	"multiedit":                  true,
	"notebookedit":               true,
}

var destructiveTreeTools = map[string]bool{
	"delete_file": true,
	"move_file":   true,
}

var antigravityPathKeys = []string{
	"TargetFile", "target_file",
	"file_path", "FilePath",
	"path", "Path",
	"NotebookPath", "notebook_path",
	"source", "Source",
	"source_path", "SourcePath",
	"old_path", "OldPath",
	"from", "From",
	"destination", "Destination",
	"dest", "Dest",
	"destination_path", "DestinationPath",
	"new_path", "NewPath",
	"target_path", "TargetPath",
	"to", "To",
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

// filePaths extracts all non-empty path values from Antigravity ToolCall.Args
// and legacy ToolInput in deterministic order, deduplicating identical entries.
// Extracting every path key prevents shadowing attacks (e.g., safe file_path +
// protected notebook_path or safe source + immutable destination on move_file).
func (in *hookInput) filePaths() []string {
	var paths []string
	seen := make(map[string]bool)
	add := func(raw string) {
		s := strings.TrimSpace(raw)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		paths = append(paths, s)
	}

	if in.ToolCall != nil && in.ToolCall.Args != nil {
		for _, k := range antigravityPathKeys {
			if val, ok := in.ToolCall.Args[k]; ok {
				if s, ok := val.(string); ok {
					add(s)
				}
			}
		}
	}
	if in.ToolInput != nil {
		add(in.ToolInput.FilePath)
		add(in.ToolInput.NotebookPath)
		add(in.ToolInput.Path)
		add(in.ToolInput.Source)
		add(in.ToolInput.Destination)
		add(in.ToolInput.OldPath)
		add(in.ToolInput.NewPath)
		add(in.ToolInput.From)
		add(in.ToolInput.To)
	}
	return paths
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

// anchorTargetPath anchors rawPath against absStart without collapsing ".."
// segments lexically, preserving raw path components so symlink expansion
// resolves symlinks before subsequent ".." segments (POSIX kernel semantics).
func anchorTargetPath(rawPath, absStart string) string {
	norm := strings.ReplaceAll(rawPath, "\\", "/")
	if filepath.IsAbs(norm) || isWindowsDrivePath(norm) {
		return filepath.FromSlash(norm)
	}
	sep := string(os.PathSeparator)
	return strings.TrimRight(absStart, sep) + sep + filepath.FromSlash(norm)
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

type targetResolutionError struct {
	err error
}

func (e targetResolutionError) Error() string { return e.err.Error() }
func (e targetResolutionError) Unwrap() error { return e.err }

func canonicalRootKey(root string) string {
	if resolved, err := config.ResolvePath(root); err == nil {
		return resolved
	}
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return filepath.Clean(root)
}

func searchDirForTarget(absTarget string) string {
	if info, err := os.Lstat(absTarget); err == nil && info.IsDir() {
		return absTarget
	}
	return filepath.Dir(absTarget)
}

// loadApplicableConfigs discovers every pipeline config that governs either the
// absolutized session start directory or the anchored target file path (both
// lexically and after POSIX-order symlink expansion), deduplicated by canonical
// root. Any non-ErrNotFound load failure fails closed immediately.
func loadApplicableConfigs(absStart, anchoredPath string) ([]*config.Config, error) {
	var configs []*config.Config
	seenRoots := make(map[string]bool)
	addConfig := func(cfg *config.Config) {
		key := canonicalRootKey(cfg.Root())
		if !seenRoots[key] {
			seenRoots[key] = true
			configs = append(configs, cfg)
		}
	}

	if startCfg, err := config.Load(absStart); err == nil {
		addConfig(startCfg)
	} else if !errors.Is(err, config.ErrNotFound) {
		return nil, err
	}

	if isWindowsDrivePath(anchoredPath) && !filepath.IsAbs(anchoredPath) {
		return configs, nil
	}

	lexClean := filepath.Clean(anchoredPath)
	lexSearchDir := searchDirForTarget(lexClean)
	if targetCfg, err := config.Load(lexSearchDir); err == nil {
		addConfig(targetCfg)
	} else if !errors.Is(err, config.ErrNotFound) {
		return nil, err
	}

	// Resolve symlinks on the UNCLEANED anchoredPath so <symlink>/.. expands the
	// symlink before popping ".." (matching real OS kernel path resolution).
	resolvedTarget, resErr := config.ResolvePath(anchoredPath)
	if resErr != nil {
		if len(configs) == 0 {
			return nil, targetResolutionError{err: resErr}
		}
	} else {
		resSearchDir := searchDirForTarget(resolvedTarget)
		if targetCfg, err := config.Load(resSearchDir); err == nil {
			addConfig(targetCfg)
		} else if !errors.Is(err, config.ErrNotFound) {
			return nil, err
		}
	}

	return configs, nil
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

	tool := strings.TrimSpace(in.toolName())
	toolLower := strings.ToLower(tool)
	if !editTools[toolLower] {
		return replyAllow(in.isAntigravity(), stdout)
	}
	isDestructive := destructiveTreeTools[toolLower]

	rawPaths := in.filePaths()
	if len(rawPaths) == 0 {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: edit tool %q invoked with missing or empty file path.\n", tool)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}
	for _, rp := range rawPaths {
		if strings.ContainsRune(rp, 0) {
			msg := fmt.Sprintf("BLOCKED by pipeline-ai: edit tool %q invoked with invalid NUL byte in file path.\n", tool)
			fmt.Fprint(stderr, msg)
			return replyDeny(in.isAntigravity(), msg, stdout)
		}
	}

	agent, agentErr := in.resolveAgent()
	if agentErr != nil {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: %v.\n", agentErr)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}

	rawStart := in.startDir()
	absStart, absErr := filepath.Abs(rawStart)
	if absErr != nil {
		msg := fmt.Sprintf("BLOCKED by pipeline-ai: failed to resolve workspace directory %q: %v\n", rawStart, absErr)
		fmt.Fprint(stderr, msg)
		return replyDeny(in.isAntigravity(), msg, stdout)
	}

	type allowRecord struct {
		cfg        *config.Config
		targetPath string
		reason     string
	}
	var allowed []allowRecord

	for _, rawPath := range rawPaths {
		path := anchorTargetPath(rawPath, absStart)

		configs, cfgErr := loadApplicableConfigs(absStart, path)
		if cfgErr != nil {
			var resErr targetResolutionError
			if errors.As(cfgErr, &resErr) {
				msg := fmt.Sprintf("BLOCKED by pipeline-ai: failed to safely resolve target path %q (symlink error): %v\n", rawPath, resErr.err)
				fmt.Fprint(stderr, msg)
				return replyDeny(in.isAntigravity(), msg, stdout)
			}
			msg := fmt.Sprintf("pipeline-hook: %v\nFix %s before editing files.\n", cfgErr, config.FileName)
			fmt.Fprint(stderr, msg)
			return replyDeny(in.isAntigravity(), msg, stdout)
		}
		if len(configs) == 0 {
			continue
		}

		for _, cfg := range configs {
			// SEC-04: Fail closed on symlink loops or unresolvable paths for all
			// sessions (main session, unlisted agents, and RBAC-bound agents).
			if err := cfg.ValidatePathResolution(path); err != nil {
				msg := fmt.Sprintf("BLOCKED by pipeline-ai: failed to safely resolve target path %q (symlink error): %v\n", path, err)
				fmt.Fprint(stderr, msg)
				recordAudit(cfg, agent, tool, path, "deny", "unsafe path resolution: "+err.Error(), "", stderr)
				return replyDeny(in.isAntigravity(), msg, stdout)
			}

			// SEC-01: Audit log self-tampering protection runs unconditionally before
			// immutable, RBAC, editor-agent, or active-delivery checks.
			if cfg.IsAuditLogPath(path) || (isDestructive && cfg.IsAuditLogAncestor(path)) {
				msg := fmt.Sprintf("BLOCKED by pipeline-ai: path %q is a protected hook audit log (no agent or active delivery may modify it).\n", path)
				fmt.Fprint(stderr, msg)
				recordAudit(cfg, agent, tool, path, "deny", "protected hook audit log (tampering blocked)", "", stderr)
				return replyDeny(in.isAntigravity(), msg, stdout)
			}

			if cfg.IsImmutable(path) || (isDestructive && cfg.IsImmutableAncestor(path)) {
				msg := fmt.Sprintf("BLOCKED by pipeline-ai: path %q is strictly immutable (no agent is allowed to write to it directly).\n", path)
				fmt.Fprint(stderr, msg)
				recordAudit(cfg, agent, tool, path, "deny", "strictly immutable path", "", stderr)
				return replyDeny(in.isAntigravity(), msg, stdout)
			}

			if agent != "" {
				if ok, rbacReason := cfg.CheckAgentWrite(agent, path); !ok {
					msg := rbacBlockMessage(path, agent, rbacReason)
					fmt.Fprint(stderr, msg)
					auditReason := "agent RBAC denied"
					if rbacReason != "" {
						auditReason = "agent RBAC: " + rbacReason
					}
					recordAudit(cfg, agent, tool, path, "deny", auditReason, "", stderr)
					return replyDeny(in.isAntigravity(), msg, stdout)
				}
			}

			isProtected := cfg.IsProtected(path) || (isDestructive && cfg.IsProtectedAncestor(path))
			if !isProtected {
				allowed = append(allowed, allowRecord{cfg: cfg, targetPath: path, reason: "unprotected path"})
				continue
			}
			if cfg.IsEditorAgent(agent) {
				allowed = append(allowed, allowRecord{cfg: cfg, targetPath: path, reason: "authorized editor agent"})
				continue
			}

			// Active delivery allows edits to protected paths only for the main session.
			// Named non-editor agents (e.g., pm-triage, code-reviewer) remain read-only.
			if agent == "" {
				active, activeErr := state.IsActive(cfg.Root())
				if active {
					allowed = append(allowed, allowRecord{cfg: cfg, targetPath: path, reason: "active delivery"})
					continue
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
					recordAudit(cfg, agent, tool, path, "deny", "active delivery expired", delID, stderr)
					return replyDeny(in.isAntigravity(), msg, stdout)
				}
			}

			msg := blockMessage(path, agent, cfg)
			fmt.Fprint(stderr, msg)
			auditReason := "direct edit to protected path"
			if agent != "" {
				auditReason = "unauthorized agent on protected path"
			}
			recordAudit(cfg, agent, tool, path, "deny", auditReason, "", stderr)
			return replyDeny(in.isAntigravity(), msg, stdout)
		}
	}

	for _, rec := range allowed {
		recordAudit(rec.cfg, agent, tool, rec.targetPath, "allow", rec.reason, "", stderr)
	}
	return replyAllow(in.isAntigravity(), stdout)
}

// recordAudit appends a structured hook decision to the configured JSONL audit
// log. It never records file contents or tool payload bodies, and write errors
// are emitted as warnings to stderr without altering the enforcement decision.
func recordAudit(cfg *config.Config, agent, tool, absPath, decision, reason, deliveryID string, stderr io.Writer) {
	if cfg == nil || !cfg.IsHookAuditEnabled() {
		return
	}
	if decision == "allow" && !cfg.HookAuditLogAllow() {
		return
	}

	targetPath := filepath.ToSlash(filepath.Clean(absPath))
	if rel, ok := cfg.RelPath(absPath); ok {
		targetPath = rel
	}

	if deliveryID == "" {
		if activeDel, err := state.Get(cfg.Root()); err == nil && activeDel != nil {
			deliveryID = activeDel.DeliveryID
		}
	}

	auditPath := filepath.Join(cfg.Root(), filepath.FromSlash(cfg.HookAuditPath()))
	// SEC-02: Verify canonical containment inside cfg.Root() before appending so
	// intermediate directory symlinks cannot redirect audit writes outside root.
	if rel, ok := cfg.RelPath(auditPath); !ok || !strings.EqualFold(rel, cfg.HookAuditPath()) {
		fmt.Fprintf(stderr, "pipeline-hook: warning: refusing to append audit log outside configured path %q\n", cfg.HookAuditPath())
		return
	}

	_, err := audit.Append(auditPath, audit.Entry{
		AgentType:  agent,
		Tool:       tool,
		TargetPath: targetPath,
		Decision:   decision,
		Reason:     reason,
		DeliveryID: deliveryID,
	}, audit.Options{
		RootDir:    cfg.Root(),
		MaxBytes:   cfg.HookAuditMaxBytes(),
		MaxBackups: cfg.HookAuditMaxBackups(),
	})
	if err != nil {
		fmt.Fprintf(stderr, "pipeline-hook: warning: failed to append audit log: %v\n", err)
	}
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
