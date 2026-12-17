package config

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// normalizeAgentName canonicalizes an agent identifier for case-insensitive,
// whitespace-trimmed matching across validation and runtime RBAC checks.
// Calling ToLower(ToUpper(...)) guarantees Unicode case-folding consistency
// for characters whose ToUpper and ToLower mappings are asymmetric (e.g., 'ſ'/'S', 'ı'/'I').
func normalizeAgentName(name string) string {
	return strings.ToLower(strings.ToUpper(strings.TrimSpace(name)))
}

func (c *Config) validateAgentPermissions() error {
	if len(c.AgentPermissions) == 0 {
		return nil
	}
	keys := make([]string, 0, len(c.AgentPermissions))
	for k := range c.AgentPermissions {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	seen := make(map[string]string, len(c.AgentPermissions))
	for _, rawAgent := range keys {
		perm := c.AgentPermissions[rawAgent]
		if strings.ContainsRune(rawAgent, 0) {
			return fmt.Errorf("agent_permissions contains invalid agent name %q: NUL byte is not allowed", rawAgent)
		}
		norm := normalizeAgentName(rawAgent)
		if norm == "" {
			return errors.New("agent_permissions contains an empty or whitespace-only agent name")
		}
		if prev, exists := seen[norm]; exists {
			return fmt.Errorf("agent_permissions contains duplicate agent key %q (conflicts with %q)", rawAgent, prev)
		}
		seen[norm] = rawAgent

		if len(perm.Allow) == 0 && len(perm.Deny) == 0 {
			return fmt.Errorf("agent_permissions[%q] must define at least one allow or deny pattern", rawAgent)
		}
		for _, p := range perm.Allow {
			if err := validateGlobPattern(p); err != nil {
				return fmt.Errorf("agent_permissions[%q].allow: %w", rawAgent, err)
			}
		}
		for _, p := range perm.Deny {
			if err := validateGlobPattern(p); err != nil {
				return fmt.Errorf("agent_permissions[%q].deny: %w", rawAgent, err)
			}
		}
	}
	return nil
}

// validateGlobPattern enforces SEC-05 pattern constraints:
// non-empty, no NUL bytes, relative (no leading slash or Windows drive prefix),
// no parent directory traversal segments (".."), no degenerate dot-only patterns
// (".", "./", ".//"), and valid path.Match syntax.
func validateGlobPattern(raw string) error {
	if strings.ContainsRune(raw, 0) {
		return fmt.Errorf("invalid pattern %q: NUL byte is not allowed", raw)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("pattern must not be empty or whitespace-only")
	}

	slash := strings.ReplaceAll(trimmed, "\\", "/")
	if strings.HasPrefix(slash, "/") {
		return fmt.Errorf("invalid pattern %q: absolute paths are not allowed", raw)
	}
	if hasWindowsDrivePrefix(slash) {
		return fmt.Errorf("invalid pattern %q: Windows drive absolute paths are not allowed", raw)
	}

	meaningful := 0
	for _, seg := range strings.Split(slash, "/") {
		if seg == ".." {
			return fmt.Errorf("invalid pattern %q: parent traversal ('..') is not allowed", raw)
		}
		if seg != "" && seg != "." {
			meaningful++
		}
	}
	if meaningful == 0 {
		return fmt.Errorf("invalid pattern %q: degenerate dot-only pattern is not allowed", raw)
	}

	for _, seg := range splitPatternSegments(slash) {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("invalid glob syntax in pattern %q: %w", raw, err)
		}
	}
	return nil
}

func hasWindowsDrivePrefix(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// CheckAgentWrite evaluates per-agent file-pattern write permissions (RBAC)
// for agentType targeting absPath.
//
// Backward compatibility: if c is nil, agentType is empty/whitespace, or the
// agent has no entry in AgentPermissions, CheckAgentWrite returns (true, "").
//
// For any RBAC-bound agent:
//   - Empty/NUL paths, symlink loops, and paths resolving outside the project
//     root are denied fail-closed (SEC-01/SEC-02).
//   - Explicit Deny patterns always take precedence over Allow patterns (SEC-03).
//   - A non-empty Allow list enforces default-deny for unmatched paths.
func (c *Config) CheckAgentWrite(agentType, absPath string) (allowed bool, reason string) {
	if c == nil || len(c.AgentPermissions) == 0 {
		return true, ""
	}
	normAgent := normalizeAgentName(agentType)
	if normAgent == "" {
		return true, ""
	}

	perm, found := c.lookupAgentPermission(normAgent)
	if !found {
		return true, ""
	}

	rel, ok := c.relToRoot(absPath)
	if !ok {
		return false, fmt.Sprintf("path %q could not be resolved inside the project root", absPath)
	}

	for _, pattern := range perm.Deny {
		if matchGlob(pattern, rel) {
			return false, fmt.Sprintf("path %q matches deny pattern %q", rel, pattern)
		}
	}

	if len(perm.Allow) > 0 {
		for _, pattern := range perm.Allow {
			if matchGlob(pattern, rel) {
				return true, ""
			}
		}
		return false, fmt.Sprintf("path %q does not match any allow pattern", rel)
	}

	return true, ""
}

func (c *Config) lookupAgentPermission(normAgent string) (AgentPermission, bool) {
	for k, perm := range c.AgentPermissions {
		if normalizeAgentName(k) == normAgent {
			return perm, true
		}
	}
	return AgentPermission{}, false
}

// splitPatternSegments normalizes a glob pattern into slash-delimited segments.
// A trailing slash is treated as a recursive directory glob ("/**"), and
// consecutive "**" segments are collapsed into one.
func splitPatternSegments(pattern string) []string {
	p := strings.TrimSpace(pattern)
	p = strings.ReplaceAll(p, "\\", "/")
	isDir := strings.HasSuffix(p, "/")

	rawSegs := strings.Split(p, "/")
	segs := make([]string, 0, len(rawSegs)+1)
	for _, seg := range rawSegs {
		if seg == "" || seg == "." {
			continue
		}
		if seg == "**" && len(segs) > 0 && segs[len(segs)-1] == "**" {
			continue
		}
		segs = append(segs, seg)
	}
	if isDir && (len(segs) == 0 || segs[len(segs)-1] != "**") {
		segs = append(segs, "**")
	}
	return segs
}

func splitPathSegments(rel string) []string {
	rawSegs := strings.Split(rel, "/")
	segs := make([]string, 0, len(rawSegs))
	for _, seg := range rawSegs {
		if seg == "" || seg == "." {
			continue
		}
		segs = append(segs, seg)
	}
	return segs
}

// matchGlob reports whether slash-separated relative path rel matches pattern.
// It supports path.Match wildcards per segment, trailing "/" as "/**", and "**"
// matching zero or more directory segments using O(P*N) dynamic programming.
func matchGlob(pattern, rel string) bool {
	patSegs := splitPatternSegments(pattern)
	pathSegs := splitPathSegments(rel)

	n := len(pathSegs)
	prev := make([]bool, n+1)
	curr := make([]bool, n+1)
	prev[0] = true

	for _, pat := range patSegs {
		clear(curr)
		if pat == "**" {
			curr[0] = prev[0]
			for j := 1; j <= n; j++ {
				curr[j] = prev[j] || curr[j-1]
			}
		} else {
			for j := 1; j <= n; j++ {
				if prev[j-1] {
					matched, err := path.Match(pat, pathSegs[j-1])
					if err == nil && matched {
						curr[j] = true
					}
				}
			}
		}
		prev, curr = curr, prev
	}
	return prev[n]
}
