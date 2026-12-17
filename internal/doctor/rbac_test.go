package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckConfigAgentRBAC(t *testing.T) {
	tests := []struct {
		name           string
		cfgJSON        string
		wantStatus     CheckStatus
		wantContains   []string
		wantNotContain []string
	}{
		{
			name: "reports agent RBAC rule count when configured",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/", "cmd/"],
				"editor_agents": ["dev-implementation", "test-writer", "docs-update"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]},
					"test-writer": {"allow": ["**/*_test.go", "**/testdata/**"]},
					"docs-update": {"allow": ["docs-ai/**", "**/*.md"]}
				}
			}`,
			wantStatus:   StatusPass,
			wantContains: []string{"3 agent RBAC rules"},
		},
		{
			name: "reports singular agent RBAC rule when exactly 1 agent is configured",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]}
				}
			}`,
			wantStatus:     StatusPass,
			wantContains:   []string{"1 agent RBAC rule"},
			wantNotContain: []string{"1 agent RBAC rules"},
		},
		{
			name: "omits agent RBAC from message when not configured",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"]
			}`,
			wantStatus:     StatusPass,
			wantNotContain: []string{"agent RBAC"},
		},
		{
			name: "fails when agent_permissions has invalid glob pattern",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"test-writer": {"allow": ["internal/[unclosed"]}
				}
			}`,
			wantStatus: StatusFail,
		},
		{
			name: "fails when agent_permissions has path traversal pattern",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["../secret.go"]}
				}
			}`,
			wantStatus: StatusFail,
		},
		{
			name: "fails when agent_permissions has empty rule",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {}
				}
			}`,
			wantStatus: StatusFail,
		},
		{
			name: "fails when agent_permissions has case-insensitive duplicate keys",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]},
					"Dev-Implementation": {"deny": ["docs/**"]}
				}
			}`,
			wantStatus: StatusFail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".pipeline-ai.json"), []byte(tt.cfgJSON), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			res := CheckConfig(dir)
			if res.Status != tt.wantStatus {
				t.Errorf("CheckConfig() status = %v (msg: %q), want %v", res.Status, res.Message, tt.wantStatus)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(res.Message, want) {
					t.Errorf("CheckConfig() message = %q, want it to contain %q", res.Message, want)
				}
			}
			for _, forbidden := range tt.wantNotContain {
				if strings.Contains(res.Message, forbidden) {
					t.Errorf("CheckConfig() message = %q, want it NOT to contain %q", res.Message, forbidden)
				}
			}
		})
	}
}
