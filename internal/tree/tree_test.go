package tree

import (
	"path/filepath"
	"testing"
)

func TestScanTree_EnvScopeAndStateMarkers(t *testing.T) {
	root := t.TempDir()

	// A1 (isolated) -> A12 (inherit A1's env)
	a1Dir := filepath.Join(root, "A1")
	if err := CreateNode(a1Dir, TaskConfig{
		Role:        "planner",
		Environment: EnvironmentConfig{Mode: EnvIsolated},
		Spec:        SpecConfig{Goal: "Parent A1"},
	}); err != nil {
		t.Fatal(err)
	}

	a12Dir := filepath.Join(a1Dir, "A12")
	if err := CreateNode(a12Dir, TaskConfig{
		Role:        "coding",
		Environment: EnvironmentConfig{Mode: EnvInherit},
		Spec:        SpecConfig{Goal: "Child A12 sharing A1 env"},
	}); err != nil {
		t.Fatal(err)
	}

	// A2 (isolated separately) with WAITING_HUMAN
	a2Dir := filepath.Join(root, "A2")
	if err := CreateNode(a2Dir, TaskConfig{
		Role:        "coding",
		Environment: EnvironmentConfig{Mode: EnvIsolated},
		Spec:        SpecConfig{Goal: "Independent A2"},
	}); err != nil {
		t.Fatal(err)
	}

	if err := WriteAnswer(a2Dir, "Use field roles"); err != nil {
		t.Fatal(err)
	}
	if err := SetPause(a1Dir, true); err != nil {
		t.Fatal(err)
	}

	nodes, err := ScanTree(root, map[string]bool{"A2": true})
	if err != nil {
		t.Fatalf("ScanTree failed: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 root nodes, got %d", len(nodes))
	}

	a1 := nodes[0]
	a2 := nodes[1]
	if a1.Status != StatusPaused || a1.Children[0].Status != StatusPaused {
		t.Errorf("expected A1 and A12 to inherit PAUSED status, got %s and %s", a1.Status, a1.Children[0].Status)
	}
	if a1.ResolvedEnvKey != a1.Children[0].ResolvedEnvKey {
		t.Errorf("expected A1 and A12 to share ResolvedEnvKey, got %q vs %q", a1.ResolvedEnvKey, a1.Children[0].ResolvedEnvKey)
	}
	if a2.ResolvedEnvKey == a1.ResolvedEnvKey {
		t.Errorf("expected A2 to have isolated env key, got same %q", a2.ResolvedEnvKey)
	}
	if a2.Status != StatusRunning {
		t.Errorf("expected A2 status RUNNING, got %s", a2.Status)
	}
}

func TestScanTree_EmptyReturnsNonNilSlice(t *testing.T) {
	root := t.TempDir()
	nodes, err := ScanTree(root, map[string]bool{})
	if err != nil {
		t.Fatalf("ScanTree failed: %v", err)
	}
	if nodes == nil {
		t.Fatalf("expected non-nil empty slice for empty tasks dir, got nil")
	}
	if len(nodes) != 0 {
		t.Fatalf("expected 0 nodes, got %d", len(nodes))
	}
}

func TestUpdateGoal_PreservesOtherFields(t *testing.T) {
	dir := t.TempDir()
	if err := CreateNode(dir, TaskConfig{
		Role:          "planner",
		ExecutionMode: "sequential",
		Git:           GitConfig{RepoPath: "/tmp/repo", BaseBranch: "main"},
		Environment:   EnvironmentConfig{Mode: EnvIsolated},
		Spec:          SpecConfig{Goal: "初期ゴール"},
	}); err != nil {
		t.Fatal(err)
	}

	want := "更新後のゴール\n2行目の説明 \"引用\""
	if err := UpdateGoal(dir, want); err != nil {
		t.Fatalf("UpdateGoal failed: %v", err)
	}

	got, err := LoadTaskConfig(filepath.Join(dir, "task.toml"))
	if err != nil {
		t.Fatalf("LoadTaskConfig failed: %v", err)
	}
	if got.Spec.Goal != want {
		t.Errorf("goal mismatch: got %q, want %q", got.Spec.Goal, want)
	}
	if got.Role != "planner" || got.ExecutionMode != "sequential" || got.Git.RepoPath != "/tmp/repo" {
		t.Errorf("other fields were altered: %+v", got)
	}
}

func TestUpdateGitConfig_UpdatesAndPreservesOtherSections(t *testing.T) {
	dir := t.TempDir()
	if err := CreateNode(dir, TaskConfig{
		Role:        "coding",
		Environment: EnvironmentConfig{Mode: EnvIsolated},
		Spec:        SpecConfig{Goal: "Repo update test"},
	}); err != nil {
		t.Fatal(err)
	}

	// Add [git] section where none existed.
	want := GitConfig{
		RepoURL:    "https://github.com/example/app.git",
		RepoPath:   "/tmp/work/app",
		BaseBranch: "main",
	}
	if err := UpdateGitConfig(dir, want); err != nil {
		t.Fatalf("UpdateGitConfig(add) failed: %v", err)
	}
	got, err := LoadTaskConfig(filepath.Join(dir, "task.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Git != want {
		t.Errorf("git mismatch after add: got %+v, want %+v", got.Git, want)
	}
	if got.Spec.Goal != "Repo update test" {
		t.Errorf("goal altered: got %q", got.Spec.Goal)
	}

	// Replace existing [git] section.
	want2 := GitConfig{
		RepoURL:    "https://github.com/example/other.git",
		RepoPath:   "/tmp/work/other",
		BaseBranch: "develop",
	}
	if err := UpdateGitConfig(dir, want2); err != nil {
		t.Fatalf("UpdateGitConfig(replace) failed: %v", err)
	}
	got2, err := LoadTaskConfig(filepath.Join(dir, "task.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if got2.Git != want2 {
		t.Errorf("git mismatch after replace: got %+v, want %+v", got2.Git, want2)
	}
	if got2.Spec.Goal != "Repo update test" {
		t.Errorf("goal altered after replace: got %q", got2.Spec.Goal)
	}
}
