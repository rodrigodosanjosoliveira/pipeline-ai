// Package state manages the lifecycle and persistence of the repository's active delivery.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DirName is the name of the state directory at the project root.
const DirName = ".pipeline-state"

// FileName is the name of the file storing the active delivery metadata.
const FileName = "active-delivery.json"

// Sentinel errors for the state package.
var (
	ErrNoActiveDelivery = errors.New("no active delivery")
	ErrExpired          = errors.New("active delivery expired")
	ErrInvalidParams    = errors.New("invalid parameters")
)

// ActiveDelivery represents the metadata for an in-progress delivery.
type ActiveDelivery struct {
	DeliveryID   string    `json:"delivery_id"`
	TaskCode     string    `json:"task_code,omitempty"`
	OpenedAt     time.Time `json:"opened_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	WorktreePath string    `json:"worktree_path,omitempty"`
	Branch       string    `json:"branch,omitempty"`
}

// Open registers a new active delivery with the specified TTL.
func Open(rootDir, deliveryID, taskCode string, ttl time.Duration) error {
	_, err := OpenWithWorktree(rootDir, deliveryID, taskCode, ttl, "", "")
	return err
}

// OpenWithWorktree registers a new active delivery with optional worktree and branch metadata.
func OpenWithWorktree(rootDir, deliveryID, taskCode string, ttl time.Duration, worktreePath, branch string) (*ActiveDelivery, error) {
	if strings.TrimSpace(deliveryID) == "" {
		return nil, fmt.Errorf("%w: delivery_id is required", ErrInvalidParams)
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("%w: ttl must be positive", ErrInvalidParams)
	}

	now := time.Now().UTC()
	active := ActiveDelivery{
		DeliveryID:   strings.TrimSpace(deliveryID),
		TaskCode:     strings.TrimSpace(taskCode),
		OpenedAt:     now,
		ExpiresAt:    now.Add(ttl),
		WorktreePath: strings.TrimSpace(worktreePath),
		Branch:       strings.TrimSpace(branch),
	}

	stateDir := filepath.Join(rootDir, DirName)
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("state: failed to create directory %s: %w", stateDir, err)
	}

	data, err := json.MarshalIndent(active, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("state: failed to marshal json: %w", err)
	}

	stateFile := filepath.Join(stateDir, FileName)
	if err := os.WriteFile(stateFile, data, 0o644); err != nil {
		return nil, fmt.Errorf("state: failed to write %s: %w", stateFile, err)
	}

	return &active, nil
}

// Get reads and decodes the active delivery in rootDir.
func Get(rootDir string) (*ActiveDelivery, error) {
	stateFile := filepath.Join(rootDir, DirName, FileName)
	data, err := os.ReadFile(stateFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoActiveDelivery
		}
		return nil, fmt.Errorf("state: failed to read %s: %w", stateFile, err)
	}

	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, ErrNoActiveDelivery
	}

	var active ActiveDelivery
	if err := json.Unmarshal(data, &active); err != nil {
		return nil, fmt.Errorf("state: invalid json in %s: %w", stateFile, err)
	}

	if active.DeliveryID == "" {
		return nil, ErrNoActiveDelivery
	}

	return &active, nil
}

// IsActive checks whether an open delivery exists and has not expired.
func IsActive(rootDir string) (bool, error) {
	active, err := Get(rootDir)
	if err != nil {
		return false, err
	}

	if time.Now().UTC().After(active.ExpiresAt) {
		return false, ErrExpired
	}

	return true, nil
}

// Close closes the active delivery by removing the state file.
func Close(rootDir string) error {
	stateFile := filepath.Join(rootDir, DirName, FileName)
	err := os.Remove(stateFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("state: failed to remove %s: %w", stateFile, err)
	}
	return nil
}
