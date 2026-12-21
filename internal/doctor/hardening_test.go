package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckGovernanceHardening(t *testing.T) {
	tests := []struct {
		name        string
		cfgJSON     string
		wantStatus  CheckStatus
		msgContains string
	}{
		{
			name: "SEC-06 warns when agent_permissions configured without immutable_paths",
			cfgJSON: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation", "test-writer"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]},
					"test-writer": {"allow": ["**/*_test.go"]}
				}
			}`,
			wantStatus:  StatusWarn,
			msgContains: ".pipeline-ai.json",
		},
		{
			name: "SEC-06 warns when agent_permissions configured and immutable_paths omits .pipeline-ai.json",
			cfgJSON: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"immutable_paths": ["AGENTS.md", ".agents/hooks.json"],
				"editor_agents": ["dev-implementation"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]}
				}
			}`,
			wantStatus:  StatusWarn,
			msgContains: ".pipeline-ai.json",
		},
		{
			name: "SEC-06 passes when agent_permissions configured and .pipeline-ai.json is in immutable_paths",
			cfgJSON: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"immutable_paths": [".pipeline-ai.json", ".agents/hooks.json", ".pipeline-state/active-delivery.json"],
				"editor_agents": ["dev-implementation", "test-writer"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]},
					"test-writer": {"allow": ["**/*_test.go"]}
				}
			}`,
			wantStatus: StatusPass,
		},
		{
			name: "SEC-06 passes when .pipeline-ai.json is listed with uppercase in immutable_paths",
			cfgJSON: `{
				"version": 1,
				"project_type": "api",
				"protected_paths": ["internal/"],
				"immutable_paths": [".PIPELINE-AI.JSON"],
				"editor_agents": ["dev-implementation"],
				"agent_permissions": {
					"dev-implementation": {"deny": ["**/*_test.go"]}
				}
			}`,
			wantStatus: StatusPass,
		},
		{
			name: "SEC-06 passes when agent_permissions is empty even without immutable_paths",
			cfgJSON: `{
				"version": 1,
				"project_type": "cli",
				"protected_paths": ["internal/"],
				"editor_agents": ["dev-implementation"]
			}`,
			wantStatus: StatusPass,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".pipeline-ai.json"), []byte(tt.cfgJSON), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			res := CheckGovernanceHardening(dir)
			if res.Name == "" {
				t.Errorf("CheckGovernanceHardening() returned empty Name")
			}
			if res.Status != tt.wantStatus {
				t.Errorf("CheckGovernanceHardening() status = %v (msg: %q), want %v", res.Status, res.Message, tt.wantStatus)
			}
			if tt.msgContains != "" && !strings.Contains(strings.ToLower(res.Message), strings.ToLower(tt.msgContains)) {
				t.Errorf("CheckGovernanceHardening() message = %q, want it to contain %q", res.Message, tt.msgContains)
			}
		})
	}
}

func TestCollectIncludesGovernanceHardening(t *testing.T) {
	dir := t.TempDir()
	cfgJSON := `{
		"version": 1,
		"project_type": "api",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation"],
		"agent_permissions": {
			"dev-implementation": {"deny": ["**/*_test.go"]}
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, ".pipeline-ai.json"), []byte(cfgJSON), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	direct := CheckGovernanceHardening(dir)
	if direct.Status != StatusWarn {
		t.Fatalf("expected direct CheckGovernanceHardening to return StatusWarn, got %v (%q)", direct.Status, direct.Message)
	}

	results, _ := Collect(dir)
	found := false
	for _, r := range results {
		if r.Name == direct.Name {
			found = true
			if r.Status != StatusWarn {
				t.Errorf("Collect() check %q status = %v, want %v", r.Name, r.Status, StatusWarn)
			}
		}
	}
	if !found {
		t.Errorf("Collect() did not include CheckGovernanceHardening result (%q)", direct.Name)
	}
}

func TestCheckGovernanceHardeningRealRepoRoot(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	res := CheckGovernanceHardening(repoRoot)
	if res.Status != StatusPass {
		t.Errorf("CheckGovernanceHardening(%q) = %v (%q), want %v", repoRoot, res.Status, res.Message, StatusPass)
	}
}
