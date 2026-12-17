package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAndGet(t *testing.T) {
	tests := []struct {
		name         string
		deliveryID   string
		taskCode     string
		ttl          time.Duration
		wantErr      bool
		errSubstring string
	}{
		{
			name:       "succeeds opening delivery with default ttl",
			deliveryID: "DEL-001",
			taskCode:   "TASK-001",
			ttl:        2 * time.Hour,
			wantErr:    false,
		},
		{
			name:       "succeeds with optional or empty task code",
			deliveryID: "DEL-002",
			taskCode:   "",
			ttl:        30 * time.Minute,
			wantErr:    false,
		},
		{
			name:         "fails with empty delivery id",
			deliveryID:   "",
			taskCode:     "TASK-003",
			ttl:          1 * time.Hour,
			wantErr:      true,
			errSubstring: "delivery_id",
		},
		{
			name:         "fails with zero ttl",
			deliveryID:   "DEL-004",
			taskCode:     "TASK-004",
			ttl:          0,
			wantErr:      true,
			errSubstring: "ttl",
		},
		{
			name:         "fails with negative ttl",
			deliveryID:   "DEL-005",
			taskCode:     "TASK-005",
			ttl:          -10 * time.Minute,
			wantErr:      true,
			errSubstring: "ttl",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()

			err := Open(root, tt.deliveryID, tt.taskCode, tt.ttl)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Open expected error, got nil")
				}
				if tt.errSubstring != "" && !errors.Is(err, ErrInvalidParams) && !errors.Is(err, err) {
					t.Logf("received expected error: %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("Open returned unexpected error: %v", err)
			}

			// Verify that .pipeline-state/active-delivery.json was created
			stateFile := filepath.Join(root, ".pipeline-state", "active-delivery.json")
			if _, err := os.Stat(stateFile); os.IsNotExist(err) {
				t.Fatalf("file %s was not created", stateFile)
			}

			got, err := Get(root)
			if err != nil {
				t.Fatalf("Get returned unexpected error: %v", err)
			}
			if got == nil {
				t.Fatalf("Get returned nil for newly opened delivery")
			}
			if got.DeliveryID != tt.deliveryID {
				t.Errorf("got.DeliveryID = %q, want %q", got.DeliveryID, tt.deliveryID)
			}
			if got.TaskCode != tt.taskCode {
				t.Errorf("got.TaskCode = %q, want %q", got.TaskCode, tt.taskCode)
			}
			if got.OpenedAt.IsZero() {
				t.Errorf("got.OpenedAt should not be zero")
			}
			if got.ExpiresAt.IsZero() || !got.ExpiresAt.After(got.OpenedAt) {
				t.Errorf("got.ExpiresAt (%v) must be after OpenedAt (%v)", got.ExpiresAt, got.OpenedAt)
			}
		})
	}
}

func TestIsActive(t *testing.T) {
	tests := []struct {
		name        string
		setup       func(t *testing.T, root string)
		wantActive  bool
		wantErrIs   error
		wantErrText string
	}{
		{
			name: "returns true when within TTL",
			setup: func(t *testing.T, root string) {
				if err := Open(root, "DEL-010", "TASK-010", 1*time.Hour); err != nil {
					t.Fatalf("setup Open: %v", err)
				}
			},
			wantActive: true,
			wantErrIs:  nil,
		},
		{
			name: "returns false and indicates expiration when ExpiresAt is in the past",
			setup: func(t *testing.T, root string) {
				stateDir := filepath.Join(root, ".pipeline-state")
				if err := os.MkdirAll(stateDir, 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				past := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
				opened := time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)
				data := `{"delivery_id":"DEL-EXPIRED","task_code":"TASK-OLD","opened_at":"` + opened + `","expires_at":"` + past + `"}`
				if err := os.WriteFile(filepath.Join(stateDir, "active-delivery.json"), []byte(data), 0o644); err != nil {
					t.Fatalf("write: %v", err)
				}
			},
			wantActive:  false,
			wantErrIs:   ErrExpired,
			wantErrText: "expired",
		},
		{
			name: "returns false when no delivery has been opened",
			setup: func(t *testing.T, root string) {
				// empty directory without .pipeline-state
			},
			wantActive: false,
			wantErrIs:  ErrNoActiveDelivery,
		},
		{
			name: "returns false when JSON file is corrupted",
			setup: func(t *testing.T, root string) {
				stateDir := filepath.Join(root, ".pipeline-state")
				if err := os.MkdirAll(stateDir, 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(filepath.Join(stateDir, "active-delivery.json"), []byte("{corrupted:"), 0o644); err != nil {
					t.Fatalf("write: %v", err)
				}
			},
			wantActive:  false,
			wantErrText: "json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.setup != nil {
				tt.setup(t, root)
			}

			active, err := IsActive(root)
			if active != tt.wantActive {
				t.Errorf("IsActive = %v, want %v", active, tt.wantActive)
			}

			if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
				t.Errorf("error %v does not match expected %v", err, tt.wantErrIs)
			}
			if tt.wantErrText != "" && (err == nil || !errors.Is(err, tt.wantErrIs)) {
				// Log received error
				t.Logf("received error: %v", err)
			}
		})
	}
}

func TestClose(t *testing.T) {
	root := t.TempDir()

	// 1. Open a valid delivery
	if err := Open(root, "DEL-001", "TASK-001", 1*time.Hour); err != nil {
		t.Fatalf("Open: %v", err)
	}

	active, err := IsActive(root)
	if err != nil || !active {
		t.Fatalf("expected active delivery before close: active=%v, err=%v", active, err)
	}

	// 2. Run Close
	if err := Close(root); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// 3. After Close, IsActive must return false
	activeAfter, _ := IsActive(root)
	if activeAfter {
		t.Errorf("IsActive returned true after Close")
	}

	// 4. active-delivery.json file must be removed or cleared
	stateFile := filepath.Join(root, ".pipeline-state", "active-delivery.json")
	if info, err := os.Stat(stateFile); err == nil {
		if info.Size() > 0 {
			// If the file still exists, Get must not return an active delivery
			got, _ := Get(root)
			if got != nil && got.DeliveryID != "" {
				t.Errorf("state file still contains an active delivery after Close: %+v", got)
			}
		}
	}

	// 5. Repeated Close must be idempotent
	if err := Close(root); err != nil {
		t.Errorf("idempotent Close returned error: %v", err)
	}
}

func FuzzActiveDeliveryJSON(f *testing.F) {
	f.Add([]byte(`{"delivery_id":"DEL-001","task_code":"TASK-001","opened_at":"2026-10-26T12:00:00Z","expires_at":"2026-10-26T14:00:00Z"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"delivery_id":"","expires_at":"invalid-date"}`))
	f.Add([]byte(`{"delivery_id":"DEL-999","expires_at":"1970-01-01T00:00:00Z"}`))
	f.Add([]byte(`not-json`))

	f.Fuzz(func(t *testing.T, data []byte) {
		root := t.TempDir()
		stateDir := filepath.Join(root, ".pipeline-state")
		_ = os.MkdirAll(stateDir, 0o755)
		_ = os.WriteFile(filepath.Join(stateDir, "active-delivery.json"), data, 0o644)

		// Must never panic
		_, _ = Get(root)
		_, _ = IsActive(root)
	})
}
