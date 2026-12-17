package semantic_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic"
)

func TestResolvePreset(t *testing.T) {
	tests := []struct {
		name         string
		preset       string
		wantMode     string
		wantContains []string
		wantErr      error
	}{
		{
			name:         "yagni preset",
			preset:       "yagni",
			wantMode:     "noul",
			wantContains: []string{"YAGNI", "overengineering"},
			wantErr:      nil,
		},
		{
			name:         "minimalism alias",
			preset:       "minimalism",
			wantMode:     "noul",
			wantContains: []string{"YAGNI", "overengineering"},
			wantErr:      nil,
		},
		{
			name:         "ponytail alias",
			preset:       "ponytail",
			wantMode:     "noul",
			wantContains: []string{"YAGNI", "overengineering"},
			wantErr:      nil,
		},
		{
			name:         "case-insensitive preset with whitespace",
			preset:       "  YAGNI  ",
			wantMode:     "noul",
			wantContains: []string{"YAGNI"},
			wantErr:      nil,
		},
		{
			name:     "empty preset returns ErrInvalidPreset",
			preset:   "",
			wantMode: "",
			wantErr:  semantic.ErrInvalidPreset,
		},
		{
			name:     "unknown preset returns ErrInvalidPreset",
			preset:   "nonexistent",
			wantMode: "",
			wantErr:  semantic.ErrInvalidPreset,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, question, err := semantic.ResolvePreset(tt.preset)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ResolvePreset(%q) err = %v, want %v", tt.preset, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolvePreset(%q) returned unexpected error: %v", tt.preset, err)
			}
			if mode != tt.wantMode {
				t.Errorf("ResolvePreset(%q) mode = %q, want %q", tt.preset, mode, tt.wantMode)
			}
			if strings.TrimSpace(question) == "" {
				t.Errorf("ResolvePreset(%q) returned empty question", tt.preset)
			}
			for _, sub := range tt.wantContains {
				if !strings.Contains(strings.ToLower(question), strings.ToLower(sub)) {
					t.Errorf("ResolvePreset(%q) question = %q, does not contain %q", tt.preset, question, sub)
				}
			}
		})
	}
}
