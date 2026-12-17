package debt_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt"
)

func TestParseComment(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		wantLimit   string
		wantTrigger string
		wantOK      bool
	}{
		{
			name:        "pipe format with explicit upgrade",
			line:        "// shortcut: in-memory storage | upgrade: when exceeding 10k records",
			wantLimit:   "in-memory storage",
			wantTrigger: "when exceeding 10k records",
			wantOK:      true,
		},
		{
			name:        "simple comma format",
			line:        "// shortcut: fixed 512KB buffer, migrate to streaming above 1MB",
			wantLimit:   "fixed 512KB buffer",
			wantTrigger: "migrate to streaming above 1MB",
			wantOK:      true,
		},
		{
			name:        "format with extra spaces and tabs",
			line:        "\t//   shortcut:   in-process local locks   |   upgrade:   distribute via Redis in multi-node  ",
			wantLimit:   "in-process local locks",
			wantTrigger: "distribute via Redis in multi-node",
			wantOK:      true,
		},
		{
			name:        "case-insensitive SHORTCUT and UPGRADE",
			line:        "// SHORTCUT: polling every 5s | UPGRADE: use webhook when latency < 1s is required",
			wantLimit:   "polling every 5s",
			wantTrigger: "use webhook when latency < 1s is required",
			wantOK:      true,
		},
		{
			name:        "inline comment after Go code",
			line:        "var cache = map[string]string{} // shortcut: map without expiration | upgrade: add TTL when memory > 100MB",
			wantLimit:   "map without expiration",
			wantTrigger: "add TTL when memory > 100MB",
			wantOK:      true,
		},
		{
			name:        "regular comment without shortcut marker",
			line:        "// Load configuration from disk",
			wantLimit:   "",
			wantTrigger: "",
			wantOK:      false,
		},
		{
			name:        "traditional TODO comment ignored",
			line:        "// TODO: refactor this later",
			wantLimit:   "",
			wantTrigger: "",
			wantOK:      false,
		},
		{
			name:        "shortcut without upgrade trigger (incomplete)",
			line:        "// shortcut: only a limit without a trigger",
			wantLimit:   "",
			wantTrigger: "",
			wantOK:      false,
		},
		{
			name:        "empty shortcut",
			line:        "// shortcut: | upgrade: ",
			wantLimit:   "",
			wantTrigger: "",
			wantOK:      false,
		},
		{
			name:        "empty line",
			line:        "",
			wantLimit:   "",
			wantTrigger: "",
			wantOK:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotLimit, gotTrigger, gotOK := debt.ParseComment(tt.line)
			if gotOK != tt.wantOK {
				t.Fatalf("ParseComment(%q) ok = %v, want %v", tt.line, gotOK, tt.wantOK)
			}
			if gotLimit != tt.wantLimit {
				t.Errorf("ParseComment(%q) limit = %q, want %q", tt.line, gotLimit, tt.wantLimit)
			}
			if gotTrigger != tt.wantTrigger {
				t.Errorf("ParseComment(%q) trigger = %q, want %q", tt.line, gotTrigger, tt.wantTrigger)
			}
		})
	}
}

func TestScanDir(t *testing.T) {
	t.Run("directory with multiple Go files ignoring tests and hidden/vendor dirs", func(t *testing.T) {
		tmpDir := t.TempDir()

		writeFile := func(relPath, content string) {
			t.Helper()
			fullPath := filepath.Join(tmpDir, filepath.FromSlash(relPath))
			if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", fullPath, err)
			}
			if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", fullPath, err)
			}
		}

		writeFile("internal/store/memory.go", `package store

// TODO: regular comment should not be included
// shortcut: single-file JSON storage | upgrade: migrate to SQLite when > 50MB
type MemoryStore struct{}

func (m *MemoryStore) Save() {
	// shortcut: process-wide global lock, use per-key lock above 100 req/s
}
`)

		writeFile("cmd/app/main.go", `package main

// shortcut: fixed CLI flags config | upgrade: support YAML file if options exceed 10
func main() {}
`)

		// Files that MUST be ignored:
		writeFile("internal/store/memory_test.go", `package store
// shortcut: false positive in test file | upgrade: must never appear
`)
		writeFile(".git/hooks/hook.go", `package hooks
// shortcut: false positive in .git | upgrade: must never appear
`)
		writeFile(".hidden/secret.go", `package hidden
// shortcut: false positive in hidden dir | upgrade: must never appear
`)
		writeFile("vendor/pkg/dep.go", `package dep
// shortcut: false positive in vendor | upgrade: must never appear
`)
		writeFile("node_modules/pkg/index.go", `package idx
// shortcut: false positive in node_modules | upgrade: must never appear
`)
		writeFile("README.md", `# Docs
// shortcut: false positive in markdown | upgrade: must never appear
`)

		summary, err := debt.ScanDir(tmpDir)
		if err != nil {
			t.Fatalf("ScanDir returned unexpected error: %v", err)
		}
		if summary == nil {
			t.Fatalf("ScanDir returned nil summary")
		}
		if summary.Total != 3 {
			t.Fatalf("summary.Total = %d, want 3; items: %+v", summary.Total, summary.Items)
		}
		if len(summary.Items) != 3 {
			t.Fatalf("len(summary.Items) = %d, want 3", len(summary.Items))
		}

		// Verify deterministic sorting by File and Line
		if summary.Items[0].File != "cmd/app/main.go" || summary.Items[0].Line != 3 {
			t.Errorf("Items[0] = %+v, want File=cmd/app/main.go Line=3", summary.Items[0])
		}
		if summary.Items[0].Limit != "fixed CLI flags config" || summary.Items[0].UpgradeTrigger != "support YAML file if options exceed 10" {
			t.Errorf("Items[0] unexpected limit/trigger: %+v", summary.Items[0])
		}

		if summary.Items[1].File != "internal/store/memory.go" || summary.Items[1].Line != 4 {
			t.Errorf("Items[1] = %+v, want File=internal/store/memory.go Line=4", summary.Items[1])
		}
		if summary.Items[2].File != "internal/store/memory.go" || summary.Items[2].Line != 8 {
			t.Errorf("Items[2] = %+v, want File=internal/store/memory.go Line=8", summary.Items[2])
		}
	})

	t.Run("directory without shortcuts returns Total 0 and non-nil empty slice", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "clean.go"), []byte("package clean\n\n// clean code\nfunc OK() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		summary, err := debt.ScanDir(tmpDir)
		if err != nil {
			t.Fatalf("ScanDir failed: %v", err)
		}
		if summary.Total != 0 {
			t.Errorf("summary.Total = %d, want 0", summary.Total)
		}
		if summary.Items == nil || len(summary.Items) != 0 {
			t.Errorf("summary.Items = %v, want non-nil empty slice", summary.Items)
		}
	})
}

func FuzzParseComment(f *testing.F) {
	f.Add("// shortcut: in-memory storage | upgrade: when exceeding 10k records")
	f.Add("// shortcut: fixed 512KB buffer, migrate to streaming above 1MB")
	f.Add("// TODO: adjust later")
	f.Add("// shortcut: | upgrade:")
	f.Add("")

	f.Fuzz(func(t *testing.T, line string) {
		limit, trigger, ok := debt.ParseComment(line)
		if ok {
			if limit == "" || trigger == "" {
				t.Errorf("ParseComment(%q) returned ok=true with empty limit=%q or trigger=%q", line, limit, trigger)
			}
		} else {
			if limit != "" || trigger != "" {
				t.Errorf("ParseComment(%q) returned ok=false with non-empty limit=%q, trigger=%q", line, limit, trigger)
			}
		}
	})
}
