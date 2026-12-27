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
