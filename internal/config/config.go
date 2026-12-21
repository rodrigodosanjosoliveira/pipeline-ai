// Package config loads the pipeline configuration from the .pipeline-ai.json
// file at the project root.
//
// Configuration lives in the project rather than the binary because the pattern
// supports multiple project formats (desktop, separate API+UI, and CLI) with
// different directory layouts. A single binary serves all of them (see D-03 and D-11).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// FileName is the configuration filename searched for at the project root.
const FileName = ".pipeline-ai.json"

// ErrNotFound indicates that no configuration file was found walking up from
// the given directory to the filesystem root. This is not a fatal error:
// projects that do not adopt the pipeline simply do not have the file.
var ErrNotFound = errors.New("config: " + FileName + " not found")

// AgentPermission defines per-agent file-pattern write rules (RBAC).
// Deny patterns always take precedence over Allow patterns.
// When Allow is non-empty, writes to unmatched paths are denied by default.
type AgentPermission struct {
	Allow []string `json:"allow,omitempty"`
	Deny  []string `json:"deny,omitempty"`
}

// Config represents the contents of .pipeline-ai.json.
type Config struct {
	// Version allows evolving the schema without breaking older projects.
	Version int `json:"version"`

	// ProjectType is "desktop" (Go + Wails + React), "api" (separate Go API +
	// React UI), or "cli" (command-line / terminal). See D-03.
	ProjectType string `json:"project_type"`

	// ProtectedPaths are directories that the main session cannot edit directly.
	// Paths are relative to the project root using "/" as separator.
	// A path ending with "/" matches the directory and everything beneath it.
	ProtectedPaths []string `json:"protected_paths"`

	// ImmutablePaths are strictly immutable paths that no agent or active
	// delivery may modify directly.
	ImmutablePaths []string `json:"immutable_paths"`

	// EditorAgents are agents authorized to edit code (D-11).
	EditorAgents []string `json:"editor_agents"`

	// AgentPermissions defines deterministic per-agent file-pattern write rules (RBAC).
	AgentPermissions map[string]AgentPermission `json:"agent_permissions,omitempty"`

	// SecuritySurfacePaths are paths whose modification automatically enables
	// require_security, even if triage omitted it (D-14).
	SecuritySurfacePaths []string `json:"security_surface_paths"`

	// EnabledModules are optional modules enabled by the project (D-15).
	EnabledModules []string `json:"enabled_modules"`

	// DeliveriesDir is where delivery reports are stored.
	DeliveriesDir string `json:"deliveries_dir"`

	// IndexFile is the index file where every delivery must be registered.
	IndexFile string `json:"index_file"`

	// BaseRef is the git reference used to compute the delivery diff.
	BaseRef string `json:"base_ref"`

	// DeliveryIDPattern is the regex used to validate delivery identifiers.
	DeliveryIDPattern string `json:"delivery_id_pattern"`

	// TaskCodePattern is the regex used to validate linked task codes.
	TaskCodePattern string `json:"task_code_pattern"`

	// CustomSections are additional required sections in the delivery report.
	CustomSections []string `json:"custom_sections"`

	// RequireIndex controls whether INDEX.md is required. Default: true.
	RequireIndex *bool `json:"require_index"`

	// RequireRollback indicates whether a rollback plan is mandatory in deliveries (C16).
	RequireRollback *bool `json:"require_rollback,omitempty"`

	// RoutingProfile sets the model routing profile (e.g., "hydrogen", "neon", "carbon").
	RoutingProfile string `json:"routing_profile,omitempty"`

	// ModelRouting maps skill -> recommended model.
	ModelRouting map[string]string `json:"model_routing,omitempty"`

	// HookAudit configures the append-only JSONL audit log for PreToolUse hook decisions.
	HookAudit *HookAuditConfig `json:"hook_audit,omitempty"`

	// root is the project root directory, populated on load.
	root string
}

// Root returns the project root directory (where the config file was found).
func (c *Config) Root() string { return c.root }

// Find walks upward from start looking for FileName until the filesystem root.
// It returns the path to the discovered file.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("config: invalid start path: %w", err)
	}
	for {
		candidate := filepath.Join(dir, FileName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNotFound
		}
		dir = parent
	}
}

// Load locates and loads the configuration starting from start.
func Load(start string) (*Config, error) {
	path, err := Find(start)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: failed to read %s: %w", path, err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("config: %s contains invalid JSON: %w", path, err)
	}
	c.root = filepath.Dir(path)
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("config: invalid %s: %w", path, err)
	}
	return &c, nil
}

func (c *Config) applyDefaults() {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.DeliveriesDir == "" {
		c.DeliveriesDir = "docs-ai/deliveries"
	}
	if c.IndexFile == "" {
		c.IndexFile = filepath.ToSlash(filepath.Join(c.DeliveriesDir, "INDEX.md"))
	}
	if c.BaseRef == "" {
		c.BaseRef = "origin/main"
	}
}

// AllowedModules lists the valid optional modules recognized by the pattern (D-15).
var AllowedModules = map[string]bool{
	"data-model":         true,
	"migration-reviewer": true,
	"query-performance":  true,
	"release-ops":        true,
	"agent-auditor":      true,
	"context-loader":     true,
}

func (c *Config) validate() error {
	if c.Version != 1 {
		return fmt.Errorf("version %d is not supported by this binary (expected 1)", c.Version)
	}
	switch c.ProjectType {
	case "desktop", "api", "cli":
	case "":
		return errors.New(`project_type is required ("desktop", "api", or "cli")`)
	default:
		return fmt.Errorf(`invalid project_type %q (use "desktop", "api", or "cli")`, c.ProjectType)
	}
	if len(c.ProtectedPaths) == 0 {
		return errors.New("protected_paths is empty: the hook would not protect anything")
	}
	for _, m := range c.EnabledModules {
		mod := strings.ToLower(strings.TrimSpace(m))
		if !AllowedModules[mod] {
			return fmt.Errorf("invalid module %q in enabled_modules", m)
		}
	}
	if c.DeliveryIDPattern != "" {
		if _, err := regexp.Compile(c.DeliveryIDPattern); err != nil {
			return fmt.Errorf("invalid delivery_id_pattern %q: %w", c.DeliveryIDPattern, err)
		}
	}
	if c.TaskCodePattern != "" {
		if _, err := regexp.Compile(c.TaskCodePattern); err != nil {
			return fmt.Errorf("invalid task_code_pattern %q: %w", c.TaskCodePattern, err)
		}
	}
	for k, v := range c.ModelRouting {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return errors.New("model_routing must not contain empty keys or values")
		}
	}
	if err := c.validateAgentPermissions(); err != nil {
		return err
	}
	if err := c.validateHookAudit(); err != nil {
		return err
	}
	return nil
}

// Default patterns for delivery identifiers and task codes.
const (
	DefaultDeliveryIDPattern = `^DEL-[0-9]{3,}$`
	DefaultTaskCodePattern   = `^[A-Z0-9]+-[0-9]+$`
)

// IsIndexRequired reports whether INDEX.md is required for registering deliveries.
// When omitted from configuration (nil), the default is true.
func (c *Config) IsIndexRequired() bool {
	if c == nil || c.RequireIndex == nil {
		return true
	}
	return *c.RequireIndex
}

// IsRollbackRequired reports whether a rollback plan is mandatory in delivery reports (C16).
// When omitted from configuration (nil), the default is false.
func (c *Config) IsRollbackRequired() bool {
	if c == nil || c.RequireRollback == nil {
		return false
	}
	return *c.RequireRollback
}

// EnableModule idempotently adds an optional module to EnabledModules and validates the config.
func (c *Config) EnableModule(mod string) error {
	if c == nil {
		return errors.New("config: nil config")
	}
	normalized := strings.ToLower(strings.TrimSpace(mod))
	if normalized == "" || !AllowedModules[normalized] {
		return fmt.Errorf("config: invalid or unknown module: %q", mod)
	}
	if c.IsModuleEnabled(normalized) {
		return nil
	}
	c.EnabledModules = append(c.EnabledModules, normalized)
	if err := c.validate(); err != nil {
		return err
	}
	return nil
}

// DisableModule idempotently removes a module from EnabledModules.
func (c *Config) DisableModule(mod string) error {
	if c == nil {
		return errors.New("config: nil config")
	}
	normalized := strings.ToLower(strings.TrimSpace(mod))
	if normalized == "" {
		return nil
	}
	filtered := make([]string, 0, len(c.EnabledModules))
	for _, m := range c.EnabledModules {
		if !strings.EqualFold(strings.TrimSpace(m), normalized) {
			filtered = append(filtered, m)
		}
	}
	c.EnabledModules = filtered
	return nil
}

// Save marshals the configuration as formatted JSON and writes it to the given
// targetPath or to the default project root file.
func (c *Config) Save(targetPath ...string) error {
	if c == nil {
		return errors.New("config: nil config")
	}
	var dest string
	if len(targetPath) > 0 && targetPath[0] != "" {
		dest = targetPath[0]
	} else {
		if c.root == "" {
			return errors.New("config: root is not set for saving configuration")
		}
		dest = filepath.Join(c.root, FileName)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("config: failed to marshal JSON: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(dest, data, 0644); err != nil {
		return fmt.Errorf("config: failed to write %s: %w", dest, err)
	}
	return nil
}

// ValidateDeliveryID validates whether id matches the configured (or default) pattern.
func (c *Config) ValidateDeliveryID(id string) error {
	pattern := DefaultDeliveryIDPattern
	if c != nil && c.DeliveryIDPattern != "" {
		pattern = c.DeliveryIDPattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("invalid delivery_id_pattern %q: %w", pattern, err)
	}
	if !re.MatchString(id) {
		return fmt.Errorf("invalid delivery_id %q (does not match pattern %q)", id, pattern)
	}
	return nil
}

// ValidateTaskCode validates whether code matches the configured (or default) pattern.
func (c *Config) ValidateTaskCode(code string) error {
	pattern := DefaultTaskCodePattern
	if c != nil && c.TaskCodePattern != "" {
		pattern = c.TaskCodePattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("invalid task_code_pattern %q: %w", pattern, err)
	}
	if !re.MatchString(code) {
		return fmt.Errorf("invalid task_code %q (does not match pattern %q)", code, pattern)
	}
	return nil
}

// IsModuleEnabled reports whether the optional module name is enabled in the project (D-15).
func (c *Config) IsModuleEnabled(name string) bool {
	if name == "" {
		return false
	}
	for _, m := range c.EnabledModules {
		if strings.EqualFold(strings.TrimSpace(m), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

// IsEditorAgent reports whether agentType is authorized to edit code.
// An empty agentType represents the main session, which is never authorized.
func (c *Config) IsEditorAgent(agentType string) bool {
	norm := normalizeAgentName(agentType)
	if norm == "" {
		return false
	}
	for _, a := range c.EditorAgents {
		if normalizeAgentName(a) == norm {
			return true
		}
	}
	return false
}

// IsProtected reports whether the absolute path absPath falls under any
// protected_path. Paths outside the project root are never protected.
func (c *Config) IsProtected(absPath string) bool {
	if c == nil {
		return false
	}
	rel, ok := c.relToRoot(absPath)
	if !ok {
		return false
	}
	return matchesAny(rel, c.ProtectedPaths)
}

// IsProtectedAncestor reports whether absPath is an ancestor directory (such as
// "." or a parent folder) of any configured protected_path. Used by destructive
// tree operations (delete_file, move_file) to prevent deleting/moving a parent
// directory containing protected code.
func (c *Config) IsProtectedAncestor(absPath string) bool {
	if c == nil {
		return false
	}
	if rel, ok := c.relToRoot(absPath); ok && isAncestorOfAny(rel, c.ProtectedPaths) {
		return true
	}
	if lexRel, ok := c.lexicalRelToRoot(absPath); ok && isAncestorOfAny(lexRel, c.ProtectedPaths) {
		return true
	}
	return false
}

// IsImmutable reports whether the absolute path absPath falls under any
// immutable_path. It checks both the symlink-expanded path (catching aliases
// and dangling symlinks pointing into immutable paths) and the lexical path
// (catching immutable paths replaced by symlinks pointing outside root).
func (c *Config) IsImmutable(absPath string) bool {
	if c == nil {
		return false
	}
	if rel, ok := c.relToRoot(absPath); ok && matchesAny(rel, c.ImmutablePaths) {
		return true
	}
	if lexRel, ok := c.lexicalRelToRoot(absPath); ok && matchesAny(lexRel, c.ImmutablePaths) {
		return true
	}
	return false
}

// IsImmutableAncestor reports whether absPath is an ancestor directory (such as
// "." or ".agents") of any configured immutable_path. Used by destructive tree
// operations (delete_file, move_file) to block removing/renaming parent folders
// containing immutable files.
func (c *Config) IsImmutableAncestor(absPath string) bool {
	if c == nil {
		return false
	}
	if rel, ok := c.relToRoot(absPath); ok && isAncestorOfAny(rel, c.ImmutablePaths) {
		return true
	}
	if lexRel, ok := c.lexicalRelToRoot(absPath); ok && isAncestorOfAny(lexRel, c.ImmutablePaths) {
		return true
	}
	return false
}

// IsSecuritySurface reports whether the relative path relPath touches the
// security surface. It takes a relative path because the source is `git diff --name-only`.
func (c *Config) IsSecuritySurface(relPath string) bool {
	if c == nil {
		return false
	}
	return matchesAny(filepath.ToSlash(relPath), c.SecuritySurfacePaths)
}

// RelPath resolves absPath relative to the project root using forward slashes,
// expanding symlinks (including dangling symlinks). It returns ("", false) when
// c is nil or absPath falls outside the project root or cannot be resolved safely.
func (c *Config) RelPath(absPath string) (string, bool) {
	if c == nil {
		return "", false
	}
	return c.relToRoot(absPath)
}

// joinRawAbs anchors rawPath to base without collapsing ".." segments lexically,
// preserving raw path components so symlink resolution can expand symlinks before
// evaluating subsequent ".." segments (matching POSIX kernel semantics).
func joinRawAbs(base, rawPath string) (string, error) {
	if strings.ContainsRune(rawPath, 0) || strings.TrimSpace(rawPath) == "" {
		return "", fmt.Errorf("config: invalid empty or NUL path %q", rawPath)
	}
	norm := strings.ReplaceAll(rawPath, "\\", "/")
	if hasWindowsDrivePrefix(norm) && !filepath.IsAbs(norm) {
		return "", fmt.Errorf("config: unsupported non-absolute Windows drive path %q", rawPath)
	}
	if filepath.IsAbs(norm) {
		return filepath.FromSlash(norm), nil
	}
	if strings.TrimSpace(base) == "" {
		return "", fmt.Errorf("config: cannot anchor relative path %q without project root", rawPath)
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", fmt.Errorf("config: failed to resolve base path %q: %w", base, err)
	}
	sep := string(os.PathSeparator)
	return strings.TrimRight(absBase, sep) + sep + filepath.FromSlash(norm), nil
}

// ResolvePath normalizes backslashes and resolves symlinks (including dangling
// symlinks and ancestor symlinks) for absPath without premature lexical Clean,
// failing closed on symlink loops or chains exceeding maxSymlinkHops.
func ResolvePath(absPath string) (string, error) {
	if strings.ContainsRune(absPath, 0) || strings.TrimSpace(absPath) == "" {
		return "", fmt.Errorf("config: invalid empty or NUL path %q", absPath)
	}
	norm := strings.ReplaceAll(absPath, "\\", "/")
	if hasWindowsDrivePrefix(norm) && !filepath.IsAbs(norm) {
		return "", fmt.Errorf("config: unsupported non-absolute Windows drive path %q", absPath)
	}
	var rawAbs string
	if filepath.IsAbs(norm) {
		rawAbs = filepath.FromSlash(norm)
	} else {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("config: failed to determine working directory for %q: %w", absPath, err)
		}
		rawAbs, err = joinRawAbs(wd, norm)
		if err != nil {
			return "", err
		}
	}
	return resolveSymlinkAncestors(rawAbs)
}

// ValidatePathResolution verifies that absPath can be safely normalized and
// resolved without symlink loops (exceeding maxSymlinkHops) or unexpected
// filesystem errors. Valid existing or non-existent paths (inside or cleanly
// outside the project root) return nil.
func (c *Config) ValidatePathResolution(absPath string) error {
	var root string
	if c != nil {
		root = c.root
	}
	rawAbs, err := joinRawAbs(root, absPath)
	if err != nil {
		return err
	}
	if _, err := resolveSymlinkAncestors(rawAbs); err != nil {
		return err
	}
	return nil
}

// maxSymlinkHops caps recursive symlink expansion to prevent infinite loops.
const maxSymlinkHops = 40

// relToRoot converts an input path to a slash-separated path relative to the
// project root. Relative paths are anchored to c.root (not process CWD) without
// premature lexical Clean, backslashes are normalized to forward slashes,
// symlinks (including dangling symlinks) are expanded before ".." resolution,
// and symlink loops or out-of-root paths fail closed with ok=false.
func (c *Config) relToRoot(absPath string) (string, bool) {
	if strings.ContainsRune(absPath, 0) || strings.TrimSpace(absPath) == "" {
		return "", false
	}
	if strings.TrimSpace(c.root) == "" {
		return "", false
	}

	absRoot, err := filepath.Abs(c.root)
	if err != nil {
		return "", false
	}
	canonicalRoot, err := resolveSymlinkAncestors(absRoot)
	if err != nil {
		return "", false
	}

	rawAbs, err := joinRawAbs(absRoot, absPath)
	if err != nil {
		return "", false
	}
	clean, err := resolveSymlinkAncestors(rawAbs)
	if err != nil {
		return "", false
	}

	rel, err := filepath.Rel(canonicalRoot, clean)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

// resolveSymlinkAncestors resolves symlinks in absPath component-by-component
// strictly left-to-right (expanding symlinks before applying subsequent ".."
// segments, matching POSIX kernel semantics), including dangling symlinks whose
// targets do not yet exist and symlinks in ancestor directories. It strictly
// caps total symlink hops at maxSymlinkHops and returns an error on symlink
// loops, long chains, or unexpected filesystem errors so callers can fail closed.
func resolveSymlinkAncestors(absPath string) (string, error) {
	resolved, queue := splitRootAndParts(absPath)
	hops := 0

	for len(queue) > 0 {
		part := queue[0]
		queue = queue[1:]
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			resolved = filepath.Dir(resolved)
			continue
		}

		next := filepath.Join(resolved, part)
		info, err := os.Lstat(next)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if !hasParentSegment(queue) {
					for _, rem := range queue {
						if rem == "" || rem == "." {
							continue
						}
						next = filepath.Join(next, rem)
					}
					return next, nil
				}
				resolved = next
				continue
			}
			return "", fmt.Errorf("config: failed to inspect path %q while resolving symlink: %w", next, err)
		}

		if info.Mode()&os.ModeSymlink != 0 {
			hops++
			if hops > maxSymlinkHops {
				return "", fmt.Errorf("config: symlink loop or chain exceeding %d hops detected while resolving %q", maxSymlinkHops, absPath)
			}
			target, readErr := os.Readlink(next)
			if readErr != nil {
				return "", fmt.Errorf("config: failed to read symlink %q: %w", next, readErr)
			}
			var tParts []string
			if filepath.IsAbs(target) {
				var tRoot string
				tRoot, tParts = splitRootAndParts(target)
				resolved = tRoot
			} else {
				tParts = splitPathComponents(target)
			}
			merged := make([]string, 0, len(tParts)+len(queue))
			merged = append(merged, tParts...)
			merged = append(merged, queue...)
			queue = merged
			continue
		}

		resolved = next
	}

	return resolved, nil
}

func splitRootAndParts(p string) (string, []string) {
	vol := filepath.VolumeName(p)
	afterVol := filepath.FromSlash(p[len(vol):])
	sep := string(os.PathSeparator)
	root := vol
	if strings.HasPrefix(afterVol, sep) {
		root = vol + sep
		afterVol = strings.TrimLeft(afterVol, sep)
	}
	return root, splitPathComponents(afterVol)
}

func splitPathComponents(p string) []string {
	p = filepath.FromSlash(p)
	if p == "" || p == "." {
		return nil
	}
	raw := strings.Split(p, string(os.PathSeparator))
	parts := make([]string, 0, len(raw))
	for _, seg := range raw {
		if seg == "" || seg == "." {
			continue
		}
		parts = append(parts, seg)
	}
	return parts
}

func hasParentSegment(parts []string) bool {
	for _, seg := range parts {
		if seg == ".." {
			return true
		}
	}
	return false
}

// foldCase canonicalizes strings for Unicode case-insensitive comparison.
// Calling ToLower(ToUpper(...)) guarantees consistency for characters whose
// ToUpper and ToLower mappings are asymmetric (e.g., Kelvin sign U+212A 'K', 'ſ').
func foldCase(s string) string {
	return strings.ToLower(strings.ToUpper(s))
}

func normalizeMatchRel(rel string) string {
	r := strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	for strings.HasPrefix(r, "./") {
		r = strings.TrimPrefix(r, "./")
	}
	r = strings.TrimSuffix(r, "/")
	return foldCase(r)
}

func normalizeMatchPattern(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = strings.TrimSuffix(p, "/")
	return foldCase(p)
}

func isAncestorOf(rel, entryFold string) bool {
	if entryFold == "" {
		return false
	}
	relFold := normalizeMatchRel(rel)
	if relFold == "" {
		return false
	}
	if relFold == "." {
		return true
	}
	return strings.HasPrefix(entryFold, relFold+"/")
}

func isAncestorOfAny(rel string, patterns []string) bool {
	for _, p := range patterns {
		entry := normalizeMatchPattern(p)
		if isAncestorOf(rel, entry) {
			return true
		}
	}
	return false
}

// matchesAny applies Unicode case-insensitive path pattern matching rules to rel.
//
// Rules:
//   - a pattern (with or without trailing "/") matches the exact path/directory
//     and everything beneath it, without matching sibling prefixes.
func matchesAny(rel string, patterns []string) bool {
	relFold := normalizeMatchRel(rel)
	if relFold == "" || relFold == "." {
		return false
	}
	for _, p := range patterns {
		dir := normalizeMatchPattern(p)
		if dir == "" {
			continue
		}
		if relFold == dir || strings.HasPrefix(relFold, dir+"/") {
			return true
		}
	}
	return false
}

// DefaultModelRouting returns a copy of the default mapping of skills to recommended Gemini models.
func DefaultModelRouting() map[string]string {
	return map[string]string{
		"docs-update":             "gemini-4-hydrogen-low",
		"git-delivery":            "gemini-4-hydrogen-low",
		"context-loader":          "gemini-4-hydrogen-low",
		"pm-triage":               "gemini-4-hydrogen-medium",
		"test-writer":             "gemini-4-hydrogen-medium",
		"dev-implementation":      "gemini-4-hydrogen-medium",
		"pr-resolver":             "gemini-4-hydrogen-medium",
		"qa-validation":           "gemini-4-hydrogen-medium",
		"release-ops":             "gemini-4-hydrogen-medium",
		"architecture-guardrails": "gemini-4-hydrogen-high",
		"code-reviewer":           "gemini-4-hydrogen-high",
		"security-review":         "gemini-4-hydrogen-high",
		"supply-chain-review":     "gemini-4-hydrogen-high",
		"migration-reviewer":      "gemini-4-hydrogen-high",
		"query-performance":       "gemini-4-hydrogen-high",
		"data-model":              "gemini-4-hydrogen-high",
		"agent-auditor":           "gemini-4-hydrogen-high",
	}
}

// ModelRoutingForProfile returns a copy of the skill-to-model mapping for the
// specified profile ("hydrogen", "neon", "carbon").
// Empty or unknown profiles fall back to DefaultModelRouting ("hydrogen").
func ModelRoutingForProfile(profile string) map[string]string {
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "neon":
		return map[string]string{
			"docs-update":             "gemini-4-hydrogen-low",
			"git-delivery":            "gemini-4-hydrogen-low",
			"context-loader":          "gemini-4-hydrogen-low",
			"pm-triage":               "gemini-4-neon",
			"test-writer":             "gemini-4-neon",
			"dev-implementation":      "gemini-4-neon",
			"pr-resolver":             "gemini-4-neon",
			"qa-validation":           "gemini-4-neon",
			"release-ops":             "gemini-4-neon",
			"architecture-guardrails": "gemini-4-neon-high",
			"code-reviewer":           "gemini-4-neon-high",
			"security-review":         "gemini-4-neon-high",
			"supply-chain-review":     "gemini-4-neon-high",
			"migration-reviewer":      "gemini-4-neon-high",
			"query-performance":       "gemini-4-neon-high",
			"data-model":              "gemini-4-neon-high",
			"agent-auditor":           "gemini-4-neon-high",
		}
	case "carbon":
		return map[string]string{
			"docs-update":             "gemini-4-hydrogen-low",
			"git-delivery":            "gemini-4-hydrogen-low",
			"context-loader":          "gemini-4-hydrogen-low",
			"pm-triage":               "gemini-4-neon",
			"test-writer":             "gemini-4-neon",
			"dev-implementation":      "gemini-4-neon",
			"pr-resolver":             "gemini-4-neon",
			"qa-validation":           "gemini-4-neon",
			"release-ops":             "gemini-4-neon",
			"architecture-guardrails": "gemini-4-carbon",
			"code-reviewer":           "gemini-4-carbon",
			"security-review":         "gemini-4-carbon",
			"supply-chain-review":     "gemini-4-carbon",
			"migration-reviewer":      "gemini-4-carbon",
			"query-performance":       "gemini-4-carbon",
			"data-model":              "gemini-4-carbon",
			"agent-auditor":           "gemini-4-carbon",
		}
	default:
		return DefaultModelRouting()
	}
}

// ResolveSkillModel returns the configured model for the given skill.
// It first checks explicit overrides in ModelRouting, then falls back to the
// profile configured in RoutingProfile via ModelRoutingForProfile.
// For unknown skills, it returns "gemini-4-neon" for "neon"/"carbon" profiles
// and "gemini-4-hydrogen-medium" otherwise.
func (c *Config) ResolveSkillModel(skill string) string {
	trimmed := strings.TrimSpace(skill)
	if c != nil && c.ModelRouting != nil {
		if m, ok := c.ModelRouting[trimmed]; ok && strings.TrimSpace(m) != "" {
			return strings.TrimSpace(m)
		}
	}
	profile := ""
	if c != nil {
		profile = strings.ToLower(strings.TrimSpace(c.RoutingProfile))
	}
	defaults := ModelRoutingForProfile(profile)
	if m, ok := defaults[trimmed]; ok && strings.TrimSpace(m) != "" {
		return strings.TrimSpace(m)
	}
	if profile == "neon" || profile == "carbon" {
		return "gemini-4-neon"
	}
	return "gemini-4-hydrogen-medium"
}
