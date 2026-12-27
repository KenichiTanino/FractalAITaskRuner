package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fractal-runner/internal/config"
	"fractal-runner/internal/runtime"
	"fractal-runner/internal/tree"
)

func TestDispatcher_EnvScopeLocking(t *testing.T) {
	tasksRoot := t.TempDir()

	// A1 and A12 share the same env key ("shared:env-a1"), A2 is isolated.
	for _, item := range []struct {
		name string
		env  tree.EnvironmentConfig
	}{
		{"A1", tree.EnvironmentConfig{Mode: tree.EnvShared, EnvGroup: "env-a1"}},
		{"A12", tree.EnvironmentConfig{Mode: tree.EnvShared, EnvGroup: "env-a1"}},
		{"A2", tree.EnvironmentConfig{Mode: tree.EnvIsolated}},
	} {
		if err := tree.CreateNode(filepath.Join(tasksRoot, item.name), tree.TaskConfig{
			Role:        "shell",
			Environment: item.env,
			Spec:        tree.SpecConfig{Goal: "echo " + item.name},
		}); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.DefaultEnvConfig()
	cfg.MaxConcurrency = 4
	d := NewDispatcher(tasksRoot, cfg, runtime.NewLocalRuntime())

	if !d.tryAcquireEnv("shared:env-a1", "A1") {
		t.Fatal("expected A1 to acquire shared:env-a1")
	}
	if d.tryAcquireEnv("shared:env-a1", "A12") {
		t.Fatal("expected A12 to be blocked while A1 holds shared:env-a1")
	}
	if !d.tryAcquireEnv("isolated:A2", "A2") {
		t.Fatal("expected A2 to run in parallel on isolated env")
	}

	d.releaseEnv("shared:env-a1", "A1")
	if !d.tryAcquireEnv("shared:env-a1", "A12") {
		t.Fatal("expected A12 to acquire shared:env-a1 after A1 releases it")
	}

	_ = context.Background()
}

func TestDispatcher_SnapshotNestedDoesNotDeadlock(t *testing.T) {
	tasksRoot := t.TempDir()
	cfg := config.DefaultEnvConfig()
	d := NewDispatcher(tasksRoot, cfg, runtime.NewLocalRuntime())

	if err := d.CreateRoot("root-1", "planner", "Root goal", "", "main"); err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}
	if err := d.AddChild("root-1", "child-1", "coding", "Child goal"); err != nil {
		t.Fatalf("AddChild failed: %v", err)
	}

	snap, err := d.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snap.Roots) != 1 || len(snap.Roots[0].Children) != 1 {
		t.Fatalf("unexpected tree shape: roots=%d", len(snap.Roots))
	}
}

func TestDispatcher_CreateRepoAndWorktree(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "new-repo")
	wtDir := filepath.Join(base, "wt-1")

	cfg := config.DefaultEnvConfig()
	d := NewDispatcher(filepath.Join(base, "tasks"), cfg, runtime.NewLocalRuntime())

	absRepo, err := d.CreateRepo(repoDir, "main")
	if err != nil {
		t.Fatalf("CreateRepo failed: %v", err)
	}
	if absRepo != repoDir {
		t.Fatalf("expected abs path %q, got %q", repoDir, absRepo)
	}
	if _, err := d.CreateRepo(repoDir, "main"); err == nil {
		t.Fatalf("expected error when repository already exists")
	}
	if err := d.wt.EnsureWorktree(absRepo, "main", "agent/root-1", wtDir); err != nil {
		t.Fatalf("EnsureWorktree on newly created repo failed: %v", err)
	}
}

func TestDispatcher_SendChatSavesHumanAndAssistantToChatMD(t *testing.T) {
	tasksRoot := t.TempDir()
	outFile := filepath.Join(tasksRoot, "captured_prompt.txt")

	cfg := config.DefaultEnvConfig()
	cfg.Adapters["coding"] = config.AdapterConfig{
		Type:         "shell",
		AutopilotCmd: []string{"sh", "-c", `printf "%s" "$1" > "$2"; echo "AI reply: ok"`, "sh", "{{prompt}}", outFile},
	}

	d := NewDispatcher(tasksRoot, cfg, runtime.NewLocalRuntime())
	if err := d.CreateRoot("task-1", "coding", "Initial goal", "", "main"); err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}

	// Simulate a node previously marked DONE and PAUSED.
	nodeDir := filepath.Join(tasksRoot, "task-1")
	if err := tree.MarkDone(nodeDir, "done before"); err != nil {
		t.Fatal(err)
	}
	if err := tree.SetPause(nodeDir, true); err != nil {
		t.Fatal(err)
	}

	if err := d.SendChat("task-1", "Change approach to X"); err != nil {
		t.Fatalf("SendChat failed: %v", err)
	}

	chatPath := filepath.Join(nodeDir, "CHAT.md")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(chatPath)
		if err == nil && strings.Contains(string(b), "AI reply: ok") {
			chat := string(b)
			if !strings.Contains(chat, "## [HUMAN ") || !strings.Contains(chat, "Change approach to X") {
				t.Fatalf("missing HUMAN entry in CHAT.md:\n%s", chat)
			}
			if !strings.Contains(chat, "## [ASSISTANT ") {
				t.Fatalf("missing ASSISTANT entry in CHAT.md:\n%s", chat)
			}
			if _, err := os.Stat(filepath.Join(nodeDir, "INTERRUPT.md")); !os.IsNotExist(err) {
				t.Fatalf("INTERRUPT.md should not be created")
			}
			promptBytes, err := os.ReadFile(outFile)
			if err != nil {
				t.Fatalf("read captured prompt: %v", err)
			}
			if !strings.Contains(string(promptBytes), "Change approach to X") {
				t.Fatalf("expected chat message in prompt, got:\n%s", string(promptBytes))
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected CHAT.md to contain both HUMAN and ASSISTANT messages")
}

func TestDispatcher_WorkerErrorStopsRetryLoop(t *testing.T) {
	tasksRoot := t.TempDir()
	cfg := config.DefaultEnvConfig()
	cfg.Adapters["coding"] = config.AdapterConfig{
		Type:         "shell",
		AutopilotCmd: []string{"sh", "-c", "echo boom >&2; exit 2"},
	}

	d := NewDispatcher(tasksRoot, cfg, runtime.NewLocalRuntime())
	if err := d.CreateRoot("fail-1", "coding", "Should fail once", "", "main"); err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}

	if err := d.Tick(context.Background()); err != nil {
		t.Fatalf("Tick failed: %v", err)
	}

	waitingPath := filepath.Join(tasksRoot, "fail-1", "WAITING_HUMAN.md")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(waitingPath); err == nil {
			if !strings.Contains(string(b), "exit status 2") || !strings.Contains(string(b), "boom") {
				t.Fatalf("unexpected WAITING_HUMAN.md content:\n%s", string(b))
			}
			// Subsequent Tick must not relaunch the failed node.
			if err := d.Tick(context.Background()); err != nil {
				t.Fatalf("second Tick failed: %v", err)
			}
			if d.activeCount() != 0 {
				t.Fatalf("expected 0 active sessions after WAITING_HUMAN.md, got %d", d.activeCount())
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected WAITING_HUMAN.md to be created on worker error")
}

func TestDispatcher_SendChatForceStopsStubbornWorker(t *testing.T) {
	tasksRoot := t.TempDir()
	flagFile := filepath.Join(tasksRoot, "second_ran.txt")

	cfg := config.DefaultEnvConfig()
	cfg.Adapters["coding"] = config.AdapterConfig{
		Type:         "shell",
		AutopilotCmd: []string{"sh", "-c", `trap '' INT; case "$1" in *SECOND_RUN*) echo ok > "$2"; exit 0;; esac; sleep 30`, "sh", "{{prompt}}", flagFile},
	}

	d := NewDispatcher(tasksRoot, cfg, runtime.NewLocalRuntime())
	if err := d.CreateRoot("stubborn-1", "coding", "First run", "", "main"); err != nil {
		t.Fatal(err)
	}

	// Start first worker that ignores SIGINT.
	if err := d.SendChat("stubborn-1", "FIRST_RUN"); err != nil {
		t.Fatalf("first SendChat failed: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	// Second SendChat must escalate to SIGKILL after SIGINT timeout and start the new worker.
	if err := d.SendChat("stubborn-1", "SECOND_RUN"); err != nil {
		t.Fatalf("second SendChat failed: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(flagFile); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected second worker to run after force-stopping stubborn first worker")
}
