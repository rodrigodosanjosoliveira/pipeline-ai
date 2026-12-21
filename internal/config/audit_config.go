package config

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// Default settings for the hook decision audit log.
const (
	DefaultHookAuditPath             = ".pipeline-state/hook-audit.jsonl"
	DefaultHookAuditMaxBytes   int64 = 1 << 20
	DefaultHookAuditMaxBackups       = 3
)

// HookAuditConfig configures the append-only JSONL audit log recorded by
// the PreToolUse hook.
type HookAuditConfig struct {
	Enabled    *bool  `json:"enabled,omitempty"`
	Path       string `json:"path,omitempty"`
	LogAllow   bool   `json:"log_allow,omitempty"`
	MaxBytes   int64  `json:"max_bytes,omitempty"`
	MaxBackups int    `json:"max_backups,omitempty"`
}

func (c *Config) validateHookAudit() error {
	if c.HookAudit == nil {
		return nil
	}
	if c.HookAudit.MaxBytes < 0 {
		return fmt.Errorf("hook_audit.max_bytes must not be negative (got %d)", c.HookAudit.MaxBytes)
	}
	if c.HookAudit.MaxBackups < 0 {
		return fmt.Errorf("hook_audit.max_backups must not be negative (got %d)", c.HookAudit.MaxBackups)
	}
	if c.HookAudit.Path != "" {
		if err := validateAuditLogPath(c.HookAudit.Path); err != nil {
			return fmt.Errorf("hook_audit.path: %w", err)
		}
	}
	return nil
}

// validateAuditLogPath enforces SEC-05 constraints on hook_audit.path:
// no NUL bytes or control characters, non-empty, relative (no leading slash or
// Windows drive prefix), no parent directory traversal segments (".."), no
// trailing slash or trailing "/." (must refer to a file, not a directory),
// and no degenerate dot-only paths (".", "./", ".//").
func validateAuditLogPath(raw string) error {
	for _, r := range raw {
		if r == 0 {
			return fmt.Errorf("invalid audit path %q: NUL byte is not allowed", raw)
		}
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("invalid audit path %q: control character is not allowed", raw)
		}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("audit path must not be whitespace-only")
	}

	slash := strings.ReplaceAll(trimmed, "\\", "/")
	if strings.HasPrefix(slash, "/") {
		return fmt.Errorf("invalid audit path %q: absolute paths are not allowed", raw)
	}
	if hasWindowsDrivePrefix(slash) {
		return fmt.Errorf("invalid audit path %q: Windows drive absolute paths are not allowed", raw)
	}
	if strings.HasSuffix(slash, "/") {
		return fmt.Errorf("invalid audit path %q: directory path (trailing slash) is not allowed", raw)
	}
	if slash == "." || strings.HasSuffix(slash, "/.") {
		return fmt.Errorf("invalid audit path %q: directory dot path is not allowed", raw)
	}

	meaningful := 0
	for _, seg := range strings.Split(slash, "/") {
		if seg == ".." {
			return fmt.Errorf("invalid audit path %q: parent traversal ('..') is not allowed", raw)
		}
		if seg != "" && seg != "." {
			meaningful++
		}
	}
	if meaningful == 0 {
		return fmt.Errorf("invalid audit path %q: degenerate dot-only path is not allowed", raw)
	}
	return nil
}

// IsHookAuditEnabled reports whether hook decision audit logging is enabled.
// When omitted (nil), the default is true.
func (c *Config) IsHookAuditEnabled() bool {
	if c == nil || c.HookAudit == nil || c.HookAudit.Enabled == nil {
		return true
	}
	return *c.HookAudit.Enabled
}

// HookAuditLogAllow reports whether allowed edit decisions are also appended
// to the hook audit log. Defaults to false (deny-only).
func (c *Config) HookAuditLogAllow() bool {
	if c == nil || c.HookAudit == nil {
		return false
	}
	return c.HookAudit.LogAllow
}

// HookAuditPath returns the normalized slash-separated relative path to the
// hook audit log file, defaulting to DefaultHookAuditPath.
func (c *Config) HookAuditPath() string {
	if c == nil || c.HookAudit == nil || strings.TrimSpace(c.HookAudit.Path) == "" {
		return DefaultHookAuditPath
	}
	slash := strings.ReplaceAll(strings.TrimSpace(c.HookAudit.Path), "\\", "/")
	return path.Clean(slash)
}

// HookAuditMaxBytes returns the maximum size in bytes of the active audit log
// before rotation, defaulting to DefaultHookAuditMaxBytes.
func (c *Config) HookAuditMaxBytes() int64 {
	if c == nil || c.HookAudit == nil || c.HookAudit.MaxBytes <= 0 {
		return DefaultHookAuditMaxBytes
	}
	return c.HookAudit.MaxBytes
}

// HookAuditMaxBackups returns the maximum number of rotated audit log backups
// retained on disk, defaulting to DefaultHookAuditMaxBackups.
func (c *Config) HookAuditMaxBackups() int {
	if c == nil || c.HookAudit == nil || c.HookAudit.MaxBackups <= 0 {
		return DefaultHookAuditMaxBackups
	}
	return c.HookAudit.MaxBackups
}

// IsAuditLogPath reports whether absPath resolves to the configured hook audit
// log or any of its rotated backup files (e.g., "<audit_path>.1", "<audit_path>.2").
//
// Matching is case-insensitive (to prevent bypasses on case-insensitive
// filesystems like macOS APFS and Windows NTFS) and checks both:
//  1. the symlink-expanded relative path via relToRoot (catching aliases and
//     dangling symlinks pointing at the audit log or its backups), and
//  2. the lexical relative path without symlink expansion (ensuring protection
//     still holds if the audit log path itself was replaced with a symlink).
func (c *Config) IsAuditLogPath(absPath string) bool {
	if c == nil {
		return false
	}
	auditRel := c.HookAuditPath()
	if rel, ok := c.relToRoot(absPath); ok && matchesAuditRel(rel, auditRel) {
		return true
	}
	if lexRel, ok := c.lexicalRelToRoot(absPath); ok && matchesAuditRel(lexRel, auditRel) {
		return true
	}
	return false
}

// IsAuditLogAncestor reports whether absPath is an ancestor directory (such as
// "." or ".pipeline-state") of the configured hook audit log path. Used by
// destructive tree operations (delete_file, move_file) to prevent removing or
// renaming parent directories containing the audit log.
func (c *Config) IsAuditLogAncestor(absPath string) bool {
	if c == nil {
		return false
	}
	auditEntry := normalizeMatchPattern(c.HookAuditPath())
	if rel, ok := c.relToRoot(absPath); ok && isAncestorOf(rel, auditEntry) {
		return true
	}
	if lexRel, ok := c.lexicalRelToRoot(absPath); ok && isAncestorOf(lexRel, auditEntry) {
		return true
	}
	return false
}

func matchesAuditRel(rel, auditRel string) bool {
	if rel == "" || auditRel == "" {
		return false
	}
	relFold := foldCase(rel)
	auditFold := foldCase(auditRel)
	if relFold == auditFold {
		return true
	}
	return strings.HasPrefix(relFold, auditFold+".")
}

// lexicalRelToRoot normalizes absPath relative to c.root without expanding
// symlinks inside the project root. It checks against both filepath.Abs(c.root)
// and resolveSymlinkAncestors(c.root) so OS root aliases (e.g., macOS /var vs
// /private/var) match consistently.
func (c *Config) lexicalRelToRoot(absPath string) (string, bool) {
	if strings.ContainsRune(absPath, 0) || strings.TrimSpace(absPath) == "" {
		return "", false
	}
	if strings.TrimSpace(c.root) == "" {
		return "", false
	}

	norm := strings.ReplaceAll(absPath, "\\", "/")
	if hasWindowsDrivePrefix(norm) && !filepath.IsAbs(norm) {
		return "", false
	}

	candidate := norm
	if !filepath.IsAbs(norm) {
		candidate = filepath.Join(c.root, filepath.FromSlash(norm))
	} else {
		candidate = filepath.FromSlash(norm)
	}

	clean, err := filepath.Abs(candidate)
	if err != nil {
		return "", false
	}

	if absRoot, err := filepath.Abs(c.root); err == nil {
		if rel, err := filepath.Rel(absRoot, clean); err == nil {
			rel = filepath.ToSlash(rel)
			if rel != ".." && !strings.HasPrefix(rel, "../") {
				return rel, true
			}
		}
	}

	if canonicalRoot, err := resolveSymlinkAncestors(c.root); err == nil {
		if rel, err := filepath.Rel(canonicalRoot, clean); err == nil {
			rel = filepath.ToSlash(rel)
			if rel != ".." && !strings.HasPrefix(rel, "../") {
				return rel, true
			}
		}
	}

	return "", false
}
