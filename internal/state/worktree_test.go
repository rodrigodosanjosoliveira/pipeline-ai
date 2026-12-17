package state

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initTestGitRepo(t *testing.T, dir string) {
	t.Helper()

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "config", "commit.gpgsign", "false"},
	}
	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("command %v failed: %v\n%s", args, err, string(out))
		}
	}

	readmePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readmePath, []byte("# Test Repo\n"), 0o644); err != nil {
		t.Fatalf("failed to create README.md: %v", err)
	}

	commitCmds := [][]string{
		{"git", "add", "README.md"},
		{"git", "commit", "-m", "chore: initial commit"},
	}
	for _, args := range commitCmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("command %v failed: %v\n%s", args, err, string(out))
		}
	}
}

func TestCreateAndRemoveWorktree(t *testing.T) {
	tmpDir := t.TempDir()
	initTestGitRepo(t, tmpDir)

	worktreePath, branch, err := CreateWorktree(tmpDir, "DEL-055", "TASK-055")
	if err != nil {
		t.Fatalf("CreateWorktree returned unexpected error: %v", err)
	}

	if branch != "task/TASK-055" {
		t.Errorf("branch = %q, want %q", branch, "task/TASK-055")
	}

	if !strings.HasSuffix(filepath.Dir(worktreePath), ".pipeline-worktrees") {
		t.Errorf("filepath.Dir(worktreePath) = %q, want suffix .pipeline-worktrees", filepath.Dir(worktreePath))
	}

	if info, err := os.Stat(worktreePath); err != nil || !info.IsDir() {
		t.Fatalf("worktree directory %s does not exist or is not a directory: err=%v", worktreePath, err)
	}

	readmeInWorktree := filepath.Join(worktreePath, "README.md")
	if _, err := os.Stat(readmeInWorktree); err != nil {
		t.Errorf("initial commit README.md not found in worktree %s: %v", worktreePath, err)
	}

	if err := RemoveWorktree(tmpDir, worktreePath); err != nil {
		t.Fatalf("RemoveWorktree returned unexpected error: %v", err)
	}

	if _, err := os.Stat(worktreePath); !os.IsNotExist(err) {
		t.Errorf("worktree directory %s still exists after RemoveWorktree (err=%v)", worktreePath, err)
	}
}

func TestOpenWithWorktreePersistsFields(t *testing.T) {
	tmpDir := t.TempDir()

	active, err := OpenWithWorktree(tmpDir, "DEL-055", "TASK-055", time.Hour, "/tmp/wt", "task/TASK-055")
	if err != nil {
		t.Fatalf("OpenWithWorktree returned unexpected error: %v", err)
	}
	if active == nil {
		t.Fatalf("OpenWithWorktree returned nil")
	}

	got, err := Get(tmpDir)
	if err != nil {
		t.Fatalf("Get returned unexpected error: %v", err)
	}
	if got.WorktreePath != "/tmp/wt" {
		t.Errorf("got.WorktreePath = %q, want %q", got.WorktreePath, "/tmp/wt")
	}
	if got.Branch != "task/TASK-055" {
		t.Errorf("got.Branch = %q, want %q", got.Branch, "task/TASK-055")
	}
}

func TestCreateWorktreeOutsideGitRepoFails(t *testing.T) {
	tmpDir := t.TempDir()

	_, _, err := CreateWorktree(tmpDir, "DEL-055", "TASK-055")
	if err == nil {
		t.Fatalf("CreateWorktree outside a git repository expected error, got nil")
	}
	if strings.TrimSpace(err.Error()) == "" {
		t.Errorf("CreateWorktree returned error with empty message")
	}
}
