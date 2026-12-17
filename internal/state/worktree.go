package state

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// WorktreesDirName is the default directory where isolated git worktrees are created.
const WorktreesDirName = ".pipeline-worktrees"

const gitWorktreeTimeout = 15 * time.Second

func sanitizeWorktreeToken(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	for _, r := range trimmed {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func runGitCommand(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitWorktreeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// CreateWorktree creates an isolated git worktree for the delivery under .pipeline-worktrees/.
func CreateWorktree(rootDir, deliveryID, taskCode string) (worktreePath, branch string, err error) {
	sanitizedDelivery := sanitizeWorktreeToken(deliveryID)
	if sanitizedDelivery == "" {
		return "", "", fmt.Errorf("%w: delivery_id is required to create a worktree", ErrInvalidParams)
	}

	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", "", fmt.Errorf("state: failed to resolve absolute path for %q: %w", rootDir, err)
	}

	if out, gitErr := runGitCommand(absRoot, "rev-parse", "--is-inside-work-tree"); gitErr != nil || out != "true" {
		return "", "", fmt.Errorf("state: %q is not a valid git repository (%v: %s)", absRoot, gitErr, out)
	}

	if sanitizedTask := sanitizeWorktreeToken(taskCode); sanitizedTask != "" {
		branch = "task/" + sanitizedTask
	} else {
		branch = "delivery/" + sanitizedDelivery
	}

	worktreesParent := filepath.Join(absRoot, WorktreesDirName)
	if err := os.MkdirAll(worktreesParent, 0o755); err != nil {
		return "", "", fmt.Errorf("state: failed to create directory %s: %w", worktreesParent, err)
	}

	worktreePath = filepath.Join(worktreesParent, sanitizedDelivery)

	out, err := runGitCommand(absRoot, "worktree", "add", "-b", branch, worktreePath)
	if err != nil {
		if strings.Contains(strings.ToLower(out), "already exists") {
			fallbackOut, fallbackErr := runGitCommand(absRoot, "worktree", "add", worktreePath, branch)
			if fallbackErr != nil {
				return "", "", fmt.Errorf("state: failed to add worktree on existing branch %q: %w (%s)", branch, fallbackErr, fallbackOut)
			}
			return worktreePath, branch, nil
		}
		return "", "", fmt.Errorf("state: failed to create worktree at %s (branch %s): %w (%s)", worktreePath, branch, err, out)
	}

	return worktreePath, branch, nil
}

// RemoveWorktree removes an isolated git worktree with --force.
func RemoveWorktree(rootDir, worktreePath string) error {
	if strings.TrimSpace(worktreePath) == "" {
		return fmt.Errorf("%w: worktree_path is required to remove a worktree", ErrInvalidParams)
	}

	out, err := runGitCommand(rootDir, "worktree", "remove", "--force", worktreePath)
	if err != nil {
		return fmt.Errorf("state: failed to remove worktree %s: %w (%s)", worktreePath, err, out)
	}
	return nil
}
