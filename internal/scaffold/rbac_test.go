package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
)

func TestScaffoldTemplatesDefaultAgentPermissions(t *testing.T) {
	templates := []struct {
		name        string
		file        string
		hasFrontend bool
	}{
		{name: "api", file: "templates/pipeline-ai.api.json", hasFrontend: true},
		{name: "cli", file: "templates/pipeline-ai.cli.json", hasFrontend: false},
		{name: "desktop", file: "templates/pipeline-ai.desktop.json", hasFrontend: true},
	}

	for _, tmpl := range templates {
		t.Run(tmpl.name, func(t *testing.T) {
			data, err := templateFS.ReadFile(tmpl.file)
			if err != nil {
				t.Fatalf("ReadFile(%s): %v", tmpl.file, err)
			}

			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, config.FileName), data, 0o644); err != nil {
				t.Fatalf("write %s: %v", config.FileName, err)
			}

			cfg, err := config.Load(dir)
			if err != nil {
				t.Fatalf("config.Load(%s): %v", tmpl.file, err)
			}

			for _, requiredAgent := range []string{"dev-implementation", "test-writer", "docs-update"} {
				if _, ok := cfg.AgentPermissions[requiredAgent]; !ok {
					t.Errorf("template %s missing agent_permissions entry for %q", tmpl.file, requiredAgent)
				}
			}

			checks := []struct {
				agent       string
				relPath     string
				wantAllowed bool
			}{
				// dev-implementation: denied on Go tests, allowed on Go production code
				{"dev-implementation", filepath.Join("internal", "app", "service_test.go"), false},
				{"dev-implementation", "main_test.go", false},
				{"dev-implementation", filepath.Join("internal", "app", "service.go"), true},

				// test-writer: allowed on Go tests and testdata, denied on production Go and docs
				{"test-writer", filepath.Join("internal", "app", "service_test.go"), true},
				{"test-writer", "main_test.go", true},
				{"test-writer", filepath.Join("internal", "app", "testdata", "fixture.json"), true},
				{"test-writer", filepath.Join("internal", "app", "service.go"), false},
				{"test-writer", "README.md", false},

				// docs-update: allowed on docs-ai, docs, markdown, CHANGELOG.md; denied on Go code/tests
				{"docs-update", filepath.Join("docs-ai", "deliveries", "DEL-068", "report.md"), true},
				{"docs-update", filepath.Join("docs", "guide.md"), true},
				{"docs-update", "README.md", true},
				{"docs-update", "CHANGELOG.md", true},
				{"docs-update", filepath.Join("internal", "app", "service.go"), false},
				{"docs-update", filepath.Join("internal", "app", "service_test.go"), false},
			}

			if tmpl.hasFrontend {
				checks = append(checks,
					struct {
						agent       string
						relPath     string
						wantAllowed bool
					}{"dev-implementation", filepath.Join("frontend", "src", "App.test.tsx"), false},
					struct {
						agent       string
						relPath     string
						wantAllowed bool
					}{"dev-implementation", filepath.Join("frontend", "src", "utils.spec.ts"), false},
					struct {
						agent       string
						relPath     string
						wantAllowed bool
					}{"dev-implementation", filepath.Join("frontend", "src", "App.tsx"), true},
					struct {
						agent       string
						relPath     string
						wantAllowed bool
					}{"test-writer", filepath.Join("frontend", "src", "App.test.tsx"), true},
					struct {
						agent       string
						relPath     string
						wantAllowed bool
					}{"test-writer", filepath.Join("frontend", "src", "utils.spec.ts"), true},
					struct {
						agent       string
						relPath     string
						wantAllowed bool
					}{"test-writer", filepath.Join("frontend", "src", "App.tsx"), false},
				)
			}

			for _, c := range checks {
				target := filepath.Join(dir, c.relPath)
				got, reason := cfg.CheckAgentWrite(c.agent, target)
				if got != c.wantAllowed {
					t.Errorf("template %s: CheckAgentWrite(%q, %q) = (%v, %q), want %v",
						tmpl.name, c.agent, c.relPath, got, reason, c.wantAllowed)
				}
			}
		})
	}
}
