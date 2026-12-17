package scaffold

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// PlanSync computes the files that Sync would write to targetDir without creating directories or writing to disk.
func PlanSync(targetDir string) (*PlanResult, error) {
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, fmt.Errorf("invalid target path: %w", err)
	}

	var entries []PlanEntry
	addEntry := func(relPath string) {
		slashPath := filepath.ToSlash(relPath)
		dest := filepath.Join(absTarget, filepath.FromSlash(slashPath))
		action := "create"
		if _, statErr := os.Stat(dest); statErr == nil {
			action = "overwrite"
		}
		entries = append(entries, PlanEntry{
			Path:   slashPath,
			Action: action,
		})
	}

	addEntry(".agents/hooks.json")

	if err := fs.WalkDir(templateFS, "templates/agents/rules", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel("templates/agents/rules", path)
		if err != nil {
			return err
		}
		addEntry(filepath.Join(".agents", "rules", rel))
		return nil
	}); err != nil {
		return nil, fmt.Errorf("failed to plan rules: %w", err)
	}

	if err := fs.WalkDir(templateFS, "templates/agents/skills", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel("templates/agents/skills", path)
		if err != nil {
			return err
		}
		addEntry(filepath.Join(".agents", "skills", rel))
		return nil
	}); err != nil {
		return nil, fmt.Errorf("failed to plan skills: %w", err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path < entries[j].Path
	})

	return &PlanResult{
		DryRun:  true,
		Dir:     targetDir,
		Entries: entries,
		Total:   len(entries),
	}, nil
}

// Sync updates the skills, rules, and hooks under .agents/ in an existing project
// from the latest embedded templates while preserving project config and application files.
func Sync(targetDir string, stdout, stderr io.Writer) error {
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return fmt.Errorf("invalid target path: %w", err)
	}

	agentsDir := filepath.Join(absTarget, ".agents")
	info, err := os.Stat(agentsDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf(".agents directory not found in %s: run this command from the root of a pipeline-ai project", absTarget)
	}

	fmt.Fprintf(stdout, "Syncing .agents from embedded templates...\n")

	// 1. Sync hooks.json
	hooksPath := filepath.Join(agentsDir, "hooks.json")
	if err := copyEmbeddedFile("templates/agents/hooks.json", hooksPath); err != nil {
		return fmt.Errorf("failed to sync hooks.json: %w", err)
	}
	fmt.Fprintf(stdout, "  ✓ .agents/hooks.json updated\n")

	// 2. Sync official rules in .agents/rules
	rulesDir := filepath.Join(agentsDir, "rules")
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		return err
	}
	err = fs.WalkDir(templateFS, "templates/agents/rules", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel("templates/agents/rules", path)
		if err != nil {
			return err
		}
		target := filepath.Join(rulesDir, rel)
		data, err := templateFS.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "  ✓ .agents/rules/%s updated\n", rel)
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to sync rules: %w", err)
	}

	// 3. Sync skills catalog in .agents/skills
	skillsDir := filepath.Join(agentsDir, "skills")
	if err := os.MkdirAll(skillsDir, 0755); err != nil {
		return err
	}
	skillCount := 0
	err = fs.WalkDir(templateFS, "templates/agents/skills", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("templates/agents/skills", path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(skillsDir, rel)
		if d.IsDir() {
			if filepath.Dir(rel) == "." {
				skillCount++
			}
			return os.MkdirAll(target, 0755)
		}
		data, err := templateFS.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
	if err != nil {
		return fmt.Errorf("failed to sync skills: %w", err)
	}
	fmt.Fprintf(stdout, "  ✓ %d skills in .agents/skills synced successfully\n", skillCount)

	fmt.Fprintf(stdout, "\nSync completed successfully!\n")
	return nil
}
