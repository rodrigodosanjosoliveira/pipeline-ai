package config

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// normalizeAgentName canonicalizes an agent identifier for case-insensitive,
// whitespace-trimmed matching across validation and runtime RBAC checks.
// Calling ToLower(ToUpper(...)) guarantees Unicode case-folding consistency
// for characters whose ToUpper and ToLower mappings are asymmetric (e.g., 'ſ'/'S', 'ı'/'I').
func normalizeAgentName(name string) string {
	return foldCase(strings.TrimSpace(name))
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
			if err := validateFoldedGlobPattern(p); err != nil {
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
		if err := validateSegmentSyntax(seg); err != nil {
			return fmt.Errorf("invalid glob syntax in pattern %q: %w", raw, err)
		}
	}
	return nil
}

// validateFoldedGlobPattern ensures that Unicode case-folding a deny pattern
// does not produce invalid path.Match syntax (e.g., "[A-_]" folding to "[a-_]").
func validateFoldedGlobPattern(raw string) error {
	slash := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	for _, seg := range splitPatternSegments(slash) {
		if seg == "**" {
			continue
		}
		if err := validateSegmentSyntax(foldCase(seg)); err != nil {
			return fmt.Errorf("invalid case-folded glob syntax in pattern %q: %w", raw, err)
		}
	}
	return nil
}

// validateSegmentSyntax validates both top-level path.Match syntax and every
// character-class range expression "[...]" inside seg. Go's path.Match silently
// treats inverted ranges (lo > hi, such as "[A-_]" folded to "[a-_]") as empty
// matches instead of errors, so inverted ranges are explicitly rejected.
func validateSegmentSyntax(seg string) error {
	if _, err := path.Match(seg, ""); err != nil {
		return err
	}
	for i := 0; i < len(seg); {
		if seg[i] == '\\' {
			i++
			if i < len(seg) {
				_, w := utf8.DecodeRuneInString(seg[i:])
				i += w
			}
			continue
		}
		if seg[i] != '[' {
			_, w := utf8.DecodeRuneInString(seg[i:])
			i += w
			continue
		}
		i++ // skip '['
		if i < len(seg) && seg[i] == '^' {
			i++
		}
		nrange := 0
		closed := false
		for i < len(seg) {
			if seg[i] == ']' && nrange > 0 {
				i++
				closed = true
				break
			}
			lo, next, err := decodePatternRune(seg, i)
			if err != nil {
				return err
			}
			i = next
			if i < len(seg) && seg[i] == '-' {
				i++
				if i >= len(seg) || seg[i] == ']' {
					return path.ErrBadPattern
				}
				hi, nextHi, err := decodePatternRune(seg, i)
				if err != nil {
					return err
				}
				i = nextHi
				if lo > hi {
					return fmt.Errorf("%w: inverted character range %q-%q", path.ErrBadPattern, lo, hi)
				}
			}
			nrange++
		}
		if !closed {
			return path.ErrBadPattern
		}
	}
	return nil
}

func decodePatternRune(s string, i int) (rune, int, error) {
	if i >= len(s) {
		return 0, i, path.ErrBadPattern
	}
	if s[i] == '\\' {
		i++
		if i >= len(s) {
			return 0, i, path.ErrBadPattern
		}
	}
	r, w := utf8.DecodeRuneInString(s[i:])
	if r == utf8.RuneError && w == 1 {
		return 0, i, path.ErrBadPattern
	}
	return r, i + w, nil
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
		if matchGlobFold(pattern, rel) {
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

// matchGlobFold reports whether slash-separated relative path rel matches
// pattern using Unicode case-insensitive matching. Used for RBAC deny rules so
// case-variant filenames cannot bypass deny filters on case-insensitive
// filesystems (APFS/NTFS), while allow rules remain strictly case-sensitive.
// If path.Match ever reports an error at runtime, it fails closed (returns true).
func matchGlobFold(pattern, rel string) bool {
	return matchGlobInternal(foldCase(pattern), foldCase(rel), true)
}

// matchGlob reports whether slash-separated relative path rel matches pattern.
// It supports path.Match wildcards per segment, trailing "/" as "/**", and "**"
// matching zero or more directory segments using O(P*N) dynamic programming.
func matchGlob(pattern, rel string) bool {
	return matchGlobInternal(pattern, rel, false)
}

func matchGlobInternal(pattern, rel string, failClosedOnErr bool) bool {
	patSegs := splitPatternSegments(pattern)
	pathSegs := splitPathSegments(rel)

	if failClosedOnErr {
		for _, pat := range patSegs {
			if pat == "**" {
				continue
			}
			if err := validateSegmentSyntax(pat); err != nil {
				return true
			}
		}
	}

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
					if err != nil {
						if failClosedOnErr {
							return true
						}
						continue
					}
					if matched {
						curr[j] = true
					}
				}
			}
		}
		prev, curr = curr, prev
	}
	return prev[n]
}
