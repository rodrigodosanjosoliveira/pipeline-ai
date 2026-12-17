package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PlanEntry represents a file that would be created or overwritten during a dry-run plugin installation.
type PlanEntry struct {
	Path   string `json:"path"`
	Action string `json:"action"` // "create" or "overwrite"
}

// PlanResult aggregates the file plan for a dry-run plugin installation.
type PlanResult struct {
	DryRun    bool        `json:"dry_run"`
	SrcDir    string      `json:"src_dir"`
	TargetDir string      `json:"target_dir"`
	Entries   []PlanEntry `json:"entries"`
	Total     int         `json:"total"`
}

// Manifest represents the plugin manifest (plugin.json) following the Antigravity specification.
type Manifest struct {
	Name             string   `json:"name"`
	DisplayName      string   `json:"displayName,omitempty"`
	Version          string   `json:"version,omitempty"`
	Description      string   `json:"description,omitempty"`
	Logo             string   `json:"logo,omitempty"`
	SuggestedPrompts []string `json:"suggestedPrompts,omitempty"`
	Author           string   `json:"author,omitempty"`
	Repository       string   `json:"repository,omitempty"`
	Homepage         string   `json:"homepage,omitempty"`
	Disabled         bool     `json:"disabled,omitempty"`
}

// BundleReport consolidates the bundle verification diagnostic.
type BundleReport struct {
	Dir      string    `json:"dir"`
	Manifest *Manifest `json:"manifest"`
	Skills   []string  `json:"skills"`
}

// ValidateManifest validates the contents and required fields of the plugin.json manifest.
func ValidateManifest(data []byte) (*Manifest, error) {
	if len(data) == 0 {
		return nil, errors.New("empty payload")
	}

	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}

	if strings.TrimSpace(m.Name) == "" {
		return nil, errors.New("field 'name' is required")
	}
	if strings.TrimSpace(m.Description) == "" {
		return nil, errors.New("field 'description' is required")
	}
	if strings.TrimSpace(m.DisplayName) == "" {
		return nil, errors.New("field 'displayName' is required")
	}
	if strings.TrimSpace(m.Version) == "" {
		return nil, errors.New("field 'version' is required")
	}
	if strings.TrimSpace(m.Repository) == "" {
		return nil, errors.New("field 'repository' is required")
	}
	if len(m.SuggestedPrompts) > 3 {
		return nil, errors.New("field 'suggestedPrompts' cannot exceed 3 items")
	}

	return &m, nil
}

// VerifyBundle verifies the directory structure of a plugin bundle.
func VerifyBundle(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("invalid or missing bundle directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}

	manifestPath := filepath.Join(dir, "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("required file plugin.json not found: %w", err)
	}
	if _, err := ValidateManifest(data); err != nil {
		return fmt.Errorf("invalid plugin.json: %w", err)
	}

	rulesPath := filepath.Join(dir, "rules", "AGENTS.md")
	if _, err := os.Stat(rulesPath); err != nil {
		return fmt.Errorf("required file rules/AGENTS.md not found: %w", err)
	}

	mcpPath := filepath.Join(dir, "mcp_config.json")
	if _, err := os.Stat(mcpPath); err != nil {
		return fmt.Errorf("required file mcp_config.json not found: %w", err)
	}

	hooksPath := filepath.Join(dir, "hooks.json")
	if _, err := os.Stat(hooksPath); err != nil {
		return fmt.Errorf("required file hooks.json not found: %w", err)
	}

	skillsDir := filepath.Join(dir, "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return fmt.Errorf("skills/ catalog directory not found: %w", err)
	}
	if len(entries) == 0 {
		return errors.New("skills catalog is empty")
	}

	return nil
}

// PlanInstallToDir computes the files that InstallToDir would create or overwrite in targetDir
// without creating targetDir or writing any files to disk.
func PlanInstallToDir(srcDir, targetDir string) (*PlanResult, error) {
	if err := VerifyBundle(srcDir); err != nil {
		return nil, fmt.Errorf("cannot install invalid bundle: %w", err)
	}

	var entries []PlanEntry
	err := filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}

		slashPath := filepath.ToSlash(rel)
		dest := filepath.Join(targetDir, rel)
		action := "create"
		if _, statErr := os.Stat(dest); statErr == nil {
			action = "overwrite"
		}
		entries = append(entries, PlanEntry{
			Path:   slashPath,
			Action: action,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path < entries[j].Path
	})

	return &PlanResult{
		DryRun:    true,
		SrcDir:    srcDir,
		TargetDir: targetDir,
		Entries:   entries,
		Total:     len(entries),
	}, nil
}

// InstallToDir idempotently installs the bundle files into the target directory.
func InstallToDir(srcDir, targetDir string) error {
	if err := VerifyBundle(srcDir); err != nil {
		return fmt.Errorf("cannot install invalid bundle: %w", err)
	}

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return fmt.Errorf("failed to create target directory: %w", err)
	}

	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}

		if rel == "." {
			return nil
		}

		dest := filepath.Join(targetDir, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0755)
		}

		// Copy file safely
		srcFile, err := os.Open(path)
		if err != nil {
			return err
		}
		defer srcFile.Close()

		destFile, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		defer destFile.Close()

		_, err = io.Copy(destFile, srcFile)
		return err
	})
}
