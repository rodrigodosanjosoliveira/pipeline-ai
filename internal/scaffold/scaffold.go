package scaffold

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// PlanEntry represents a file that would be created or overwritten in a dry-run operation.
type PlanEntry struct {
	Path   string `json:"path"`
	Action string `json:"action"` // "create" or "overwrite"
}

// PlanResult consolidates the planned file operations for a side-effect-free dry-run simulation.
type PlanResult struct {
	DryRun  bool        `json:"dry_run"`
	Dir     string      `json:"dir"`
	Entries []PlanEntry `json:"entries"`
	Total   int         `json:"total"`
}

//go:embed all:templates
var templateFS embed.FS

var validNameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// Options defines the parameters for creating a new project.
type Options struct {
	Name      string
	Type      string // "desktop", "api", or "cli"
	Database  string // "PostgreSQL", "MongoDB", "DynamoDB"
	Module    string // Go module path
	TargetDir string // destination directory
	InitGit   bool   // initialize Git repository
	Summary   string // one-line project summary
	Stdout    io.Writer
	Stderr    io.Writer
}

// Normalize validates options and populates default values.
func (o *Options) Normalize() error {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		return fmt.Errorf("project name is required")
	}
	if !validNameRegex.MatchString(o.Name) {
		return fmt.Errorf("invalid project name %q: must contain only letters, digits, hyphens, or underscores and start with an alphanumeric character", o.Name)
	}

	o.Type = strings.ToLower(strings.TrimSpace(o.Type))
	if o.Type == "tui" {
		o.Type = "cli"
	}
	if o.Type != "desktop" && o.Type != "api" && o.Type != "cli" {
		return fmt.Errorf("invalid project type %q: use \"desktop\", \"api\", or \"cli\"", o.Type)
	}

	db := strings.ToLower(strings.TrimSpace(o.Database))
	switch {
	case strings.Contains(db, "mongo"):
		o.Database = "MongoDB"
	case strings.Contains(db, "dynamo"):
		o.Database = "DynamoDB"
	default:
		o.Database = "PostgreSQL"
	}

	if o.Module == "" {
		o.Module = o.Name
	}

	if o.TargetDir == "" {
		o.TargetDir = "."
	}

	if o.Summary == "" {
		o.Summary = fmt.Sprintf("%s application built with the pipeline-ai pattern.", o.Type)
	}

	if o.Stdout == nil {
		o.Stdout = io.Discard
	}
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}

	return nil
}

// PlanInit computes every file that Scaffold would create or overwrite in opts.TargetDir
// without creating directories or writing to disk.
func PlanInit(opts Options) (*PlanResult, error) {
	if err := opts.Normalize(); err != nil {
		return nil, err
	}

	absTarget, err := filepath.Abs(opts.TargetDir)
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

	walkEmbedded := func(srcDir, destPrefix string) error {
		return fs.WalkDir(templateFS, srcDir, func(path string, d fs.DirEntry, err error) error {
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
			addEntry(filepath.Join(destPrefix, rel))
			return nil
		})
	}

	if err := walkEmbedded("templates/agents", ".agents"); err != nil {
		return nil, fmt.Errorf("failed to plan .agents: %w", err)
	}
	if err := walkEmbedded("templates/docs-ai", "docs-ai"); err != nil {
		return nil, fmt.Errorf("failed to plan docs-ai: %w", err)
	}

	addEntry(".pipeline-ai.json")
	addEntry(".gitignore")
	addEntry(".githooks/pre-push")
	addEntry("go.mod")
	addEntry("Taskfile.yml")

	switch opts.Type {
	case "desktop":
		addEntry("main.go")
	case "api":
		addEntry("cmd/api/main.go")
	case "cli":
		addEntry(filepath.Join("cmd", opts.Name, "main.go"))
	}

	addEntry("AGENTS.md")
	addEntry("GEMINI.md")
	addEntry("CLAUDE.md")

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path < entries[j].Path
	})

	return &PlanResult{
		DryRun:  true,
		Dir:     opts.TargetDir,
		Entries: entries,
		Total:   len(entries),
	}, nil
}

// Scaffold generates the full project layout from the embedded templates.
func Scaffold(opts Options) error {
	if err := opts.Normalize(); err != nil {
		return err
	}

	absTarget, err := filepath.Abs(opts.TargetDir)
	if err != nil {
		return fmt.Errorf("invalid target path: %w", err)
	}

	if err := os.MkdirAll(absTarget, 0755); err != nil {
		return fmt.Errorf("failed to create target directory: %w", err)
	}

	// 1. Create the directory skeleton for the chosen project format
	if err := createDirSkeleton(absTarget, opts.Type, opts.Name); err != nil {
		return err
	}

	// 2. Copy embedded static assets (.agents and docs-ai)
	if err := copyEmbeddedDir("templates/agents", filepath.Join(absTarget, ".agents")); err != nil {
		return fmt.Errorf("failed to copy .agents: %w", err)
	}
	if err := copyEmbeddedDir("templates/docs-ai", filepath.Join(absTarget, "docs-ai")); err != nil {
		return fmt.Errorf("failed to copy docs-ai: %w", err)
	}

	// 3. Copy the format-specific .pipeline-ai.json
	jsonTemplate := "templates/pipeline-ai.desktop.json"
	switch opts.Type {
	case "api":
		jsonTemplate = "templates/pipeline-ai.api.json"
	case "cli":
		jsonTemplate = "templates/pipeline-ai.cli.json"
	}
	if err := copyEmbeddedFile(jsonTemplate, filepath.Join(absTarget, ".pipeline-ai.json")); err != nil {
		return fmt.Errorf("failed to copy .pipeline-ai.json: %w", err)
	}

	// 4. Copy .gitignore and .githooks/pre-push
	if err := copyEmbeddedFile("templates/gitignore.tmpl", filepath.Join(absTarget, ".gitignore")); err != nil {
		return fmt.Errorf("failed to copy .gitignore: %w", err)
	}
	githooksDir := filepath.Join(absTarget, ".githooks")
	if err := os.MkdirAll(githooksDir, 0755); err != nil {
		return fmt.Errorf("failed to create .githooks: %w", err)
	}
	prePushDest := filepath.Join(githooksDir, "pre-push")
	if err := copyEmbeddedFile("templates/pre-push.tmpl", prePushDest); err != nil {
		return fmt.Errorf("failed to copy pre-push hook: %w", err)
	}
	_ = os.Chmod(prePushDest, 0755)

	// 5. Generate go.mod
	goModContent := fmt.Sprintf(`module %s

go 1.24

tool (
	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-hook
	github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-validate
)
`, opts.Module)
	if err := os.WriteFile(filepath.Join(absTarget, "go.mod"), []byte(goModContent), 0644); err != nil {
		return fmt.Errorf("failed to write go.mod: %w", err)
	}

	// 6. Generate Taskfile.yml
	taskfileTemplate := "templates/Taskfile.desktop.yml"
	switch opts.Type {
	case "api":
		taskfileTemplate = "templates/Taskfile.api.yml"
	case "cli":
		taskfileTemplate = "templates/Taskfile.cli.yml"
	}
	if err := copyEmbeddedFile(taskfileTemplate, filepath.Join(absTarget, "Taskfile.yml")); err != nil {
		return fmt.Errorf("failed to copy Taskfile.yml: %w", err)
	}

	// 7. Generate main.go
	switch opts.Type {
	case "desktop":
		data, err := templateFS.ReadFile("templates/main.desktop.go.tmpl")
		if err != nil {
			return err
		}
		rendered := strings.ReplaceAll(string(data), "{{PROJECT_NAME}}", opts.Name)
		if err := os.WriteFile(filepath.Join(absTarget, "main.go"), []byte(rendered), 0644); err != nil {
			return err
		}
	case "api":
		data, err := templateFS.ReadFile("templates/main.api.go.tmpl")
		if err != nil {
			return err
		}
		rendered := strings.ReplaceAll(string(data), "{{PROJECT_NAME}}", opts.Name)
		if err := os.WriteFile(filepath.Join(absTarget, "cmd", "api", "main.go"), []byte(rendered), 0644); err != nil {
			return err
		}
	case "cli":
		data, err := templateFS.ReadFile("templates/main.cli.go.tmpl")
		if err != nil {
			return err
		}
		rendered := strings.ReplaceAll(string(data), "{{PROJECT_NAME}}", opts.Name)
		if err := os.WriteFile(filepath.Join(absTarget, "cmd", opts.Name, "main.go"), []byte(rendered), 0644); err != nil {
			return err
		}
	}

	// 8. Generate interpolated AGENTS.md, GEMINI.md, and CLAUDE.md
	if err := renderMarkdownDoc("templates/AGENTS.md.tmpl", filepath.Join(absTarget, "AGENTS.md"), opts); err != nil {
		return err
	}
	if err := renderMarkdownDoc("templates/GEMINI.md.tmpl", filepath.Join(absTarget, "GEMINI.md"), opts); err != nil {
		return err
	}
	if err := renderMarkdownDoc("templates/CLAUDE.md.tmpl", filepath.Join(absTarget, "CLAUDE.md"), opts); err != nil {
		return err
	}

	// 9. Initialize Git repository if requested
	if opts.InitGit {
		if err := initGitRepo(absTarget, opts.Stdout, opts.Stderr); err != nil {
			fmt.Fprintf(opts.Stderr, "warning: could not initialize git repository: %v\n", err)
		}
	}

	return nil
}

func createDirSkeleton(root, projType, projName string) error {
	cleanRoot := filepath.Clean(root)
	dirs := []string{
		"internal/domain",
		"internal/storage",
		"internal/config",
		"docs-ai/deliveries/_template",
	}

	switch projType {
	case "desktop":
		dirs = append(dirs, "frontend/src", "build", "internal/app")
	case "api":
		dirs = append(dirs, "frontend/src", "cmd/api", "internal/http", "migrations")
	case "cli":
		dirs = append(dirs, filepath.Join("cmd", projName), "internal/app")
	}

	for _, d := range dirs {
		target := filepath.Clean(filepath.Join(cleanRoot, d))
		rel, err := filepath.Rel(cleanRoot, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("invalid directory path outside project root: %s", d)
		}
		if err := os.MkdirAll(target, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", d, err)
		}
	}
	return nil
}

func copyEmbeddedFile(srcPath, destPath string) error {
	data, err := templateFS.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("failed to read template %s: %w", srcPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	return os.WriteFile(destPath, data, 0644)
}

func copyEmbeddedDir(srcDir, destDir string) error {
	return fs.WalkDir(templateFS, srcDir, func(path string, d fs.DirEntry, err error) error {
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

		target := filepath.Join(destDir, rel)
		if d.IsDir() {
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
}

func renderMarkdownDoc(tmplPath, destPath string, opts Options) error {
	data, err := templateFS.ReadFile(tmplPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", tmplPath, err)
	}

	tree := ""
	switch opts.Type {
	case "desktop":
		tree = `.agents/  .pipeline-ai.json  docs-ai/  build/
frontend/src/
internal/{app,domain,storage,config}/
main.go  Taskfile.yml  go.mod  go.sum`
	case "api":
		tree = `.agents/  .pipeline-ai.json  docs-ai/
cmd/api/main.go
internal/{http,domain,storage,config}/
frontend/src/  migrations/
Taskfile.yml  go.mod  go.sum`
	case "cli":
		tree = fmt.Sprintf(`.agents/  .pipeline-ai.json  docs-ai/
cmd/%s/main.go
internal/{app,domain,storage,config}/
Taskfile.yml  go.mod  go.sum`, opts.Name)
	}

	s := string(data)
	s = strings.ReplaceAll(s, "{{PROJECT_NAME}}", opts.Name)
	s = strings.ReplaceAll(s, "{{PROJECT_SUMMARY}}", opts.Summary)
	s = strings.ReplaceAll(s, "{{desktop | api}}", opts.Type)
	s = strings.ReplaceAll(s, "{{PostgreSQL | MongoDB | DynamoDB}}", opts.Database)
	s = strings.ReplaceAll(s, "{{DIRECTORY_TREE}}", tree)

	return os.WriteFile(destPath, []byte(s), 0644)
}

func initGitRepo(root string, stdout, stderr io.Writer) error {
	gitDir := filepath.Join(root, ".git")
	if info, err := os.Stat(gitDir); err == nil && info.IsDir() {
		return nil // already initialized
	}

	runCmd := func(args ...string) error {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		return cmd.Run()
	}

	if err := runCmd("init", "-b", "main"); err != nil {
		if err := runCmd("init"); err != nil {
			return err
		}
	}
	_ = runCmd("config", "core.hooksPath", ".githooks")
	_ = runCmd("add", ".")
	_ = runCmd("commit", "-m", "feat: initialize project with pipeline-ai pattern")
	return nil
}
