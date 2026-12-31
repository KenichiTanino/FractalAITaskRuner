package runner

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// WorktreeManager handles Git worktree creation, diffs, and merge-up operations.
type WorktreeManager struct{}

func NewWorktreeManager() *WorktreeManager {
	return &WorktreeManager{}
}

// InitRepo creates a new Git repository at repoPath with an initial empty commit on baseBranch
// so that subsequent `git worktree add` calls succeed immediately.
func (m *WorktreeManager) InitRepo(repoPath, baseBranch string) (string, error) {
	raw := strings.TrimSpace(repoPath)
	if raw == "" {
		return "", fmt.Errorf("repository path is required")
	}
	absPath, err := filepath.Abs(expandHome(raw))
	if err != nil {
		return "", fmt.Errorf("resolve repository path %q: %w", repoPath, err)
	}
	if _, err := os.Stat(filepath.Join(absPath, ".git")); err == nil {
		return "", fmt.Errorf("git repository already exists at %s", absPath)
	}
	if err := os.MkdirAll(absPath, 0o755); err != nil {
		return "", fmt.Errorf("create directory %s: %w", absPath, err)
	}

	branch := strings.TrimSpace(baseBranch)
	if branch == "" {
		branch = "main"
	}

	if err := runGit(absPath, "init", "-b", branch); err != nil {
		if err2 := runGit(absPath, "init"); err2 != nil {
			return "", err2
		}
		if err2 := runGit(absPath, "checkout", "-B", branch); err2 != nil {
			return "", err2
		}
	}

	// Ensure baseBranch resolves to a commit so worktree creation works right away.
	if err := runGit(absPath, "rev-parse", "--verify", "HEAD"); err != nil {
		if commitErr := runGit(absPath, "commit", "--allow-empty", "-m", "Initial commit"); commitErr != nil {
			if fallbackErr := runGit(
				absPath,
				"-c", "user.name=Fractal Task Runner",
				"-c", "user.email=fractal-runner@local",
				"commit", "--allow-empty", "-m", "Initial commit",
			); fallbackErr != nil {
				return "", fallbackErr
			}
		}
	}

	return absPath, nil
}

// CloneRepo clones repoURL into repoPath (checking out baseBranch if provided).
// It returns the resolved absolute path and the checked-out branch name.
func (m *WorktreeManager) CloneRepo(ctx context.Context, repoURL, repoPath, baseBranch string) (string, string, error) {
	url := strings.TrimSpace(repoURL)
	if url == "" {
		return "", "", fmt.Errorf("repository URL is required")
	}
	if strings.HasPrefix(url, "-") {
		return "", "", fmt.Errorf("invalid repository URL %q", url)
	}
	rawPath := strings.TrimSpace(repoPath)
	if rawPath == "" {
		return "", "", fmt.Errorf("destination path is required")
	}
	absPath, err := filepath.Abs(expandHome(rawPath))
	if err != nil {
		return "", "", fmt.Errorf("resolve repository path %q: %w", repoPath, err)
	}
	if _, err := os.Stat(filepath.Join(absPath, ".git")); err == nil {
		return "", "", fmt.Errorf("git repository already exists at %s", absPath)
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return "", "", fmt.Errorf("create parent directory for %s: %w", absPath, err)
	}

	cloneCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	branch := strings.TrimSpace(baseBranch)
	var args []string
	if branch != "" {
		args = []string{"clone", "-b", branch, "--", url, absPath}
	} else {
		args = []string{"clone", "--", url, absPath}
	}

	cmd := exec.CommandContext(cloneCtx, "git", args...)
	env := append([]string(nil), os.Environ()...)
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("git clone failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	// Detect the actual checked-out branch name.
	detectedBranch := branch
	headCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	headCmd.Dir = absPath
	if headOut, headErr := headCmd.Output(); headErr == nil {
		name := strings.TrimSpace(string(headOut))
		if name != "" && name != "HEAD" {
			detectedBranch = name
		}
	}
	if detectedBranch == "" {
		detectedBranch = "main"
	}

	return absPath, detectedBranch, nil
}

// WorktreeDirForRepo returns a stable worktree directory path scoped to both envKey and repoPath
// so changing a task's repository never collides with an existing worktree directory.
func WorktreeDirForRepo(tasksRoot, envKey, repoPath string) string {
	base := strings.ReplaceAll(envKey, ":", "_")
	cleanRepo := filepath.Clean(expandHome(strings.TrimSpace(repoPath)))
	if cleanRepo == "" || cleanRepo == "." {
		return filepath.Join(tasksRoot, ".worktrees", base)
	}
	sum := sha1.Sum([]byte(cleanRepo))
	short := hex.EncodeToString(sum[:])[:8]
	return filepath.Join(tasksRoot, ".worktrees", base+"_"+short)
}

func expandHome(p string) string {
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~/"))
		}
	}
	return p
}

// EnsureWorktree prepares an isolated worktree for branchName based on baseBranch.
func (m *WorktreeManager) EnsureWorktree(repoPath, baseBranch, branchName, worktreeDir string) error {
	if repoPath == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(worktreeDir, ".git")); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(worktreeDir), 0o755); err != nil {
		return err
	}
	if baseBranch == "" {
		baseBranch = "HEAD"
	}

	// Create branch if missing, then add worktree.
	if err := runGit(repoPath, "rev-parse", "--verify", branchName); err != nil {
		if err := runGit(repoPath, "worktree", "add", "-b", branchName, worktreeDir, baseBranch); err != nil {
			return err
		}
		return nil
	}
	return runGit(repoPath, "worktree", "add", worktreeDir, branchName)
}

// Diff returns `git diff` in workDir.
func (m *WorktreeManager) Diff(workDir string) (string, error) {
	if workDir == "" {
		return "", nil
	}
	cmd := exec.Command("git", "diff", "HEAD")
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Fallback to unstaged diff if HEAD does not exist yet
		cmd2 := exec.Command("git", "diff")
		cmd2.Dir = workDir
		out2, err2 := cmd2.CombinedOutput()
		if err2 != nil {
			return string(out), fmt.Errorf("git diff in %s: %w", workDir, err)
		}
		return string(out2), nil
	}
	return string(out), nil
}

// CommitAndMergeUp stages changes on child worktree and merges into parent worktree.
func (m *WorktreeManager) CommitAndMergeUp(childWorkDir, parentWorkDir, childBranch, message string) error {
	if childWorkDir == "" || parentWorkDir == "" || childBranch == "" {
		return nil
	}
	statusCmd := exec.Command("git", "status", "--porcelain")
	statusCmd.Dir = childWorkDir
	statusOut, err := statusCmd.Output()
	if err == nil && len(bytes.TrimSpace(statusOut)) > 0 {
		if err := runGit(childWorkDir, "add", "-A"); err != nil {
			return err
		}
		if err := runGit(childWorkDir, "commit", "-m", message); err != nil {
			return err
		}
	}
	return runGit(parentWorkDir, "merge", "--no-ff", "-m", message, childBranch)
}

func runGit(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
