package scaffold

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncAgents(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Directory without .agents must return an error
	var stdout, stderr bytes.Buffer
	err := Sync(tmpDir, &stdout, &stderr)
	if err == nil {
		t.Errorf("Sync in a directory without .agents should return an error")
	}

	// 2. Simulate an existing initialized project
	agentsDir := filepath.Join(tmpDir, ".agents")
	skillsDir := filepath.Join(agentsDir, "skills")
	rulesDir := filepath.Join(agentsDir, "rules")
	if err := os.MkdirAll(skillsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Custom rule that must NOT be deleted by sync
	customRule := filepath.Join(rulesDir, "my-custom-rule.md")
	if err := os.WriteFile(customRule, []byte("# User Rule"), 0644); err != nil {
		t.Fatal(err)
	}

	// Application source file that must NEVER be modified
	userCode := filepath.Join(tmpDir, "main.go")
	if err := os.WriteFile(userCode, []byte("package main\nfunc main() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Run sync
	stdout.Reset()
	stderr.Reset()
	err = Sync(tmpDir, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Sync failed on project with .agents: %v", err)
	}

	// Post-sync assertions:
	// a) Custom user rule remains intact
	if data, err := os.ReadFile(customRule); err != nil || string(data) != "# User Rule" {
		t.Errorf("Sync deleted or corrupted user custom rule: %v", err)
	}

	// b) Application file main.go remains intact
	if data, err := os.ReadFile(userCode); err != nil || string(data) != "package main\nfunc main() {}\n" {
		t.Errorf("Sync modified user application code")
	}

	// c) Official skills were synced (including pr-resolver)
	for _, skill := range []string{"pm-triage", "pr-resolver"} {
		skillPath := filepath.Join(skillsDir, skill, "SKILL.md")
		if _, err := os.Stat(skillPath); os.IsNotExist(err) {
			t.Errorf("Sync did not sync %s/SKILL.md: %v", skill, err)
		}
	}

	// d) hooks.json exists
	hooksJSON := filepath.Join(agentsDir, "hooks.json")
	if _, err := os.Stat(hooksJSON); os.IsNotExist(err) {
		t.Errorf("Sync did not sync hooks.json: %v", err)
	}

	// e) orchestration.md was synced
	orchestrationRule := filepath.Join(rulesDir, "orchestration.md")
	if _, err := os.Stat(orchestrationRule); os.IsNotExist(err) {
		t.Errorf("Sync did not sync .agents/rules/orchestration.md: %v", err)
	}

	// f) Output reports dynamic synced skill count
	if !strings.Contains(stdout.String(), "17 skills in .agents/skills synced successfully") {
		t.Errorf("expected dynamic skill count output, got: %s", stdout.String())
	}
}

func TestSyncSecurityShiftLeft(t *testing.T) {
	tmpDir := t.TempDir()

	agentsDir := filepath.Join(tmpDir, ".agents")
	skillsDir := filepath.Join(agentsDir, "skills")
	rulesDir := filepath.Join(agentsDir, "rules")
	if err := os.MkdirAll(skillsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Write legacy/outdated file without SECURITY_REQUIREMENTS
	oldHandoff := filepath.Join(rulesDir, "handoff-contract.md")
	if err := os.WriteFile(oldHandoff, []byte("# Legacy Contract\nMissing PRE security fields\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := Sync(tmpDir, &stdout, &stderr); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	// Verify synced handoff-contract.md and skills contain SECURITY_REQUIREMENTS
	tests := []struct {
		name    string
		relPath string
		want    string
	}{
		{
			name:    "synced handoff-contract contains SECURITY_REQUIREMENTS",
			relPath: filepath.Join(".agents", "rules", "handoff-contract.md"),
			want:    "SECURITY_REQUIREMENTS",
		},
		{
			name:    "synced architecture-guardrails contains SECURITY_REQUIREMENTS",
			relPath: filepath.Join(".agents", "skills", "architecture-guardrails", "SKILL.md"),
			want:    "SECURITY_REQUIREMENTS",
		},
		{
			name:    "synced test-writer contains SECURITY_REQUIREMENTS",
			relPath: filepath.Join(".agents", "skills", "test-writer", "SKILL.md"),
			want:    "SECURITY_REQUIREMENTS",
		},
		{
			name:    "synced security-review contains SECURITY_REQUIREMENTS",
			relPath: filepath.Join(".agents", "skills", "security-review", "SKILL.md"),
			want:    "SECURITY_REQUIREMENTS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(tmpDir, tt.relPath)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read synced file %s: %v", tt.relPath, err)
			}
			if !strings.Contains(string(data), tt.want) {
				t.Errorf("synced file %s does not contain %q", tt.relPath, tt.want)
			}
		})
	}
}

func TestTemplatesAgentsSkillsParity(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("failed to resolve repo root: %v", err)
	}

	readDirTree := func(root string) map[string][]byte {
		t.Helper()
		files := make(map[string][]byte)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(rel)] = data
			return nil
		})
		if err != nil {
			t.Fatalf("failed to walk %s: %v", root, err)
		}
		return files
	}

	compareTrees := func(nameA string, treeA map[string][]byte, nameB string, treeB map[string][]byte) {
		t.Helper()
		for rel, dataA := range treeA {
			dataB, ok := treeB[rel]
			if !ok {
				t.Errorf("%s is missing %s (present in %s)", nameB, rel, nameA)
				continue
			}
			if !bytes.Equal(dataA, dataB) {
				t.Errorf("content drift detected for %s between %s and %s", rel, nameA, nameB)
			}
		}
		for rel := range treeB {
			if _, ok := treeA[rel]; !ok {
				t.Errorf("%s has extra file %s not present in %s", nameB, rel, nameA)
			}
		}
	}

	tmplSkills := readDirTree(filepath.Join(repoRoot, "internal", "scaffold", "templates", "agents", "skills"))
	agentsSkills := readDirTree(filepath.Join(repoRoot, ".agents", "skills"))
	pluginSkills := readDirTree(filepath.Join(repoRoot, "plugin", "skills"))

	if len(tmplSkills) == 0 {
		t.Fatalf("embedded templates/agents/skills directory is empty")
	}

	compareTrees("internal/scaffold/templates/agents/skills", tmplSkills, ".agents/skills", agentsSkills)
	compareTrees("internal/scaffold/templates/agents/skills", tmplSkills, "plugin/skills", pluginSkills)

	tmplRules := readDirTree(filepath.Join(repoRoot, "internal", "scaffold", "templates", "agents", "rules"))
	agentsRules := readDirTree(filepath.Join(repoRoot, ".agents", "rules"))
	compareTrees("internal/scaffold/templates/agents/rules", tmplRules, ".agents/rules", agentsRules)
}
