package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCloneRepo_LocalRepoAndWorktreeDirForRepo(t *testing.T) {
	wm := NewWorktreeManager()
	tmp := t.TempDir()

	// Create a source git repo with an initial commit on "main".
	srcDir := filepath.Join(tmp, "src-repo")
	if _, err := wm.InitRepo(srcDir, "main"); err != nil {
		t.Fatalf("InitRepo failed: %v", err)
	}

	destDir := filepath.Join(tmp, "cloned-repo")
	gotPath, gotBranch, err := wm.CloneRepo(context.Background(), srcDir, destDir, "")
	if err != nil {
		t.Fatalf("CloneRepo failed: %v", err)
	}
	if gotPath != destDir {
		t.Errorf("gotPath=%q, want %q", gotPath, destDir)
	}
	if gotBranch != "main" {
		t.Errorf("gotBranch=%q, want %q", gotBranch, "main")
	}
	if _, err := os.Stat(filepath.Join(destDir, ".git")); err != nil {
		t.Errorf("expected .git in cloned repo: %v", err)
	}

	// Cloning into an already existing repo must fail without overwriting it.
	if _, _, err := wm.CloneRepo(context.Background(), srcDir, destDir, ""); err == nil {
		t.Errorf("expected error when cloning into existing repo")
	}

	// WorktreeDirForRepo produces distinct paths for different repos.
	wt1 := WorktreeDirForRepo(tmp, "isolated:task1", "/tmp/repo-a")
	wt2 := WorktreeDirForRepo(tmp, "isolated:task1", "/tmp/repo-b")
	if wt1 == wt2 {
		t.Errorf("expected different worktree dirs for different repos, both %q", wt1)
	}
}
