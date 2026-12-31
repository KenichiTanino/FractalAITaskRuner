package runner

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fractal-runner/internal/adapter"
	"fractal-runner/internal/config"
	"fractal-runner/internal/runtime"
	"fractal-runner/internal/tree"
)

// RunnerInfo summarizes active configuration for the WebUI header.
type RunnerInfo struct {
	Profile       string `json:"profile"`
	ActiveAdapter string `json:"activeAdapter"`
	NetworkLabel  string `json:"networkLabel"`
	Runtime       string `json:"runtime"`
	IsMockMode    bool   `json:"isMockMode"`
}

// TreeSnapshot is the payload returned by GET /api/tree.
type TreeSnapshot struct {
	Runner RunnerInfo   `json:"runner"`
	Roots  []*tree.Node `json:"roots"`
}

type ManagedSession struct {
	nodeID   string
	envKey   string
	takeOver bool
	session  runtime.Session

	mu          sync.Mutex
	interrupted bool
	done        chan struct{}
	recent      []byte
	subscribers map[chan []byte]struct{}
}

func newManagedSession(nodeID, envKey string, takeOver bool, sess runtime.Session) *ManagedSession {
	return &ManagedSession{
		nodeID:      nodeID,
		envKey:      envKey,
		takeOver:    takeOver,
		session:     sess,
		done:        make(chan struct{}),
		subscribers: make(map[chan []byte]struct{}),
	}
}

func (ms *ManagedSession) appendOutput(chunk []byte) {
	cp := append([]byte(nil), chunk...)
	ms.mu.Lock()
	ms.recent = append(ms.recent, cp...)
	const maxBuf = 64 * 1024
	if len(ms.recent) > maxBuf {
		ms.recent = ms.recent[len(ms.recent)-maxBuf:]
	}
	subs := make([]chan []byte, 0, len(ms.subscribers))
	for ch := range ms.subscribers {
		subs = append(subs, ch)
	}
	ms.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- cp:
		default:
		}
	}
}

func (ms *ManagedSession) subscribe() ([]byte, <-chan []byte, func()) {
	ch := make(chan []byte, 64)
	ms.mu.Lock()
	snapshot := append([]byte(nil), ms.recent...)
	ms.subscribers[ch] = struct{}{}
	ms.mu.Unlock()

	unsub := func() {
		ms.mu.Lock()
		delete(ms.subscribers, ch)
		close(ch)
		ms.mu.Unlock()
	}
	return snapshot, ch, unsub
}

// Dispatcher orchestrates recursive task execution, env locks, and human interventions.
type Dispatcher struct {
	tasksRoot string
	cfg       *config.EnvConfig
	rt        runtime.ConsoleRuntime
	wt        *WorktreeManager

	mu       sync.Mutex
	chatMu   sync.Mutex
	baseCtx  context.Context
	sessions map[string]*ManagedSession
	envLocks map[string]string // envKey -> owner nodeID
	envDirs  map[string]string // envKey -> resolved working directory
}

func NewDispatcher(tasksRoot string, cfg *config.EnvConfig, rt runtime.ConsoleRuntime) *Dispatcher {
	return &Dispatcher{
		tasksRoot: tasksRoot,
		cfg:       cfg,
		rt:        rt,
		wt:        NewWorktreeManager(),
		baseCtx:   context.Background(),
		sessions:  make(map[string]*ManagedSession),
		envLocks:  make(map[string]string),
		envDirs:   make(map[string]string),
	}
}

// RunLoop periodically scans the task tree and dispatches ready nodes until ctx is cancelled.
func (d *Dispatcher) RunLoop(ctx context.Context, interval time.Duration) {
	d.mu.Lock()
	d.baseCtx = ctx
	d.mu.Unlock()
	if interval <= 0 {
		interval = 2 * time.Second
	}
	log.Printf("[runner] dispatcher loop started tasks=%s interval=%s max_concurrency=%d", d.tasksRoot, interval, d.cfg.MaxConcurrency)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	if err := d.Tick(ctx); err != nil {
		log.Printf("[runner] tick error: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			log.Printf("[runner] dispatcher loop stopped")
			return
		case <-ticker.C:
			if err := d.Tick(ctx); err != nil {
				log.Printf("[runner] tick error: %v", err)
			}
		}
	}
}

// Tick performs one scan-and-dispatch pass over the fractal tree.
func (d *Dispatcher) Tick(ctx context.Context) error {
	active := d.activeNodeIDs()
	roots, err := tree.ScanTree(d.tasksRoot, active)
	if err != nil {
		return err
	}

	var ready []*tree.Node
	for _, r := range roots {
		d.collectReady(r, nil, &ready)
	}

	for _, node := range ready {
		if d.activeCount() >= d.cfg.MaxConcurrency {
			break
		}
		if !d.tryAcquireEnv(node.ResolvedEnvKey, node.ID) {
			continue
		}
		if err := d.launchNode(ctx, roots, node, adapter.ModeAutopilot); err != nil {
			log.Printf("[runner] launch failed node=%s role=%s err=%v", node.ID, node.Role, err)
			d.releaseEnv(node.ResolvedEnvKey, node.ID)
		}
	}
	return nil
}

func (d *Dispatcher) collectReady(node *tree.Node, ancestors []*tree.Node, out *[]*tree.Node) {
	if node.Status == tree.StatusPaused || node.Status == tree.StatusDone || node.Status == tree.StatusWaitingHuman {
		return
	}
	if d.isActive(node.ID) {
		return
	}

	if len(node.Children) == 0 {
		*out = append(*out, node)
		return
	}

	allChildrenDone := true
	for i, child := range node.Children {
		if child.Status != tree.StatusDone {
			allChildrenDone = false
		}
		// Sequential execution_mode waits for prior sibling completion.
		if child.Config.ExecutionMode == "sequential" && i > 0 && node.Children[i-1].Status != tree.StatusDone {
			continue
		}
		d.collectReady(child, append(ancestors, node), out)
	}

	if allChildrenDone {
		*out = append(*out, node)
	}
}

func (d *Dispatcher) launchNode(ctx context.Context, roots []*tree.Node, node *tree.Node, mode adapter.Mode) error {
	adCfg, ok := d.cfg.Adapters[node.Role]
	if !ok {
		adCfg = config.AdapterConfig{Type: node.Role}
	}
	ad, err := adapter.Resolve(node.Role, adCfg)
	if err != nil {
		log.Printf("[runner] adapter resolve failed node=%s role=%s err=%v", node.ID, node.Role, err)
		return err
	}

	workDir := d.resolveWorkDir(roots, node)
	ancestors, siblings := findContextForNode(roots, node.ID)
	prompt := BuildPrompt(ancestors, siblings, node)

	spec, err := ad.BuildCommand(mode, adapter.InvocationRequest{
		WorkDir: workDir,
		Prompt:  prompt,
		Role:    node.Role,
	})
	if err != nil {
		log.Printf("[runner] build command failed node=%s role=%s adapter=%s mode=%s err=%v", node.ID, node.Role, ad.Name(), mode, err)
		return err
	}

	log.Printf("[runner] launching node=%s role=%s adapter=%s mode=%s dir=%s cmd=%s %s",
		node.ID, node.Role, ad.Name(), mode, spec.Dir, spec.Path, formatArgsForLog(spec.Args))

	sess, err := d.rt.Start(ctx, runtime.LaunchSpec{
		Path:        spec.Path,
		Args:        spec.Args,
		Dir:         spec.Dir,
		Env:         d.cfg.BuildEnv(os.Environ()),
		Interactive: spec.Interactive,
	})
	if err != nil {
		log.Printf("[runner] start failed node=%s path=%s dir=%s err=%v", node.ID, spec.Path, spec.Dir, err)
		return err
	}

	ms := newManagedSession(node.ID, node.ResolvedEnvKey, mode == adapter.ModeTakeOver, sess)
	ms.appendOutput([]byte(fmt.Sprintf("[runner] started %s %s (dir=%s, mode=%s)\r\n", spec.Path, formatArgsForLog(spec.Args), spec.Dir, mode)))
	d.mu.Lock()
	d.sessions[node.ID] = ms
	d.mu.Unlock()

	go d.pumpSession(ms, node)
	return nil
}

func (d *Dispatcher) pumpSession(ms *ManagedSession, node *tree.Node) {
	defer close(ms.done)
	buf := make([]byte, 4096)
	totalBytes := 0
	var aiReply strings.Builder
	for {
		n, err := ms.session.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			totalBytes += n
			ms.appendOutput(chunk)
			if !ms.takeOver {
				aiReply.Write(chunk)
				log.Printf("[worker:%s] %s", ms.nodeID, strings.TrimRight(string(chunk), "\r\n"))
			}
		}
		if err != nil {
			break
		}
	}
	waitErr := ms.session.Wait()

	d.mu.Lock()
	isCurrent := d.sessions[ms.nodeID] == ms
	if isCurrent {
		delete(d.sessions, ms.nodeID)
	}
	d.mu.Unlock()
	if isCurrent {
		d.releaseEnv(ms.envKey, ms.nodeID)
	}

	ms.mu.Lock()
	interrupted := ms.interrupted
	ms.mu.Unlock()

	log.Printf("[runner] worker exited node=%s takeOver=%v bytes=%d interrupted=%v err=%v",
		ms.nodeID, ms.takeOver, totalBytes, interrupted, waitErr)

	// Persist AI command response to CHAT.md for autopilot sessions.
	if !ms.takeOver {
		replyText := strings.TrimSpace(aiReply.String())
		if replyText != "" {
			role := "ASSISTANT"
			if waitErr != nil {
				role = "ERROR"
			}
			if err := d.appendChat(node.Path, role, replyText); err != nil {
				log.Printf("[runner] append CHAT.md failed node=%s err=%v", node.ID, err)
			}
		}
	}

	// In autopilot mode:
	// - clean exit without WAITING_HUMAN.md / DONE -> mark DONE
	// - abnormal exit -> write WAITING_HUMAN.md to stop infinite retry loops
	if !ms.takeOver && !interrupted {
		waitingPath := filepath.Join(node.Path, "WAITING_HUMAN.md")
		donePath := filepath.Join(node.Path, "DONE")
		if _, err := os.Stat(waitingPath); os.IsNotExist(err) {
			if _, err := os.Stat(donePath); os.IsNotExist(err) {
				if waitErr == nil {
					if err := tree.MarkDone(node.Path, "Completed via oneshot autopilot worker."); err != nil {
						log.Printf("[runner] MarkDone failed node=%s err=%v", node.Path, err)
					}
				} else {
					ms.mu.Lock()
					tail := strings.TrimSpace(string(ms.recent))
					ms.mu.Unlock()
					const maxTail = 2000
					if len(tail) > maxTail {
						tail = tail[len(tail)-maxTail:]
					}
					msg := fmt.Sprintf("ワーカーが異常終了したため自動実行を停止しました。\n- エラー: %v\n", waitErr)
					if tail != "" {
						msg += "\n直近の出力:\n" + tail + "\n"
					}
					if err := os.WriteFile(waitingPath, []byte(msg), 0o644); err != nil {
						log.Printf("[runner] write WAITING_HUMAN.md failed node=%s err=%v", node.Path, err)
					} else {
						log.Printf("[runner] stopped retries by writing WAITING_HUMAN.md node=%s", node.ID)
					}
				}
			}
		}
	}
}

func formatArgsForLog(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		s := strings.ReplaceAll(a, "\n", "\\n")
		if len(s) > 120 {
			s = s[:120] + "...(truncated)"
		}
		parts[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(parts, " ")
}

func (d *Dispatcher) resolveWorkDir(roots []*tree.Node, node *tree.Node) string {
	d.mu.Lock()
	if existing, ok := d.envDirs[node.ResolvedEnvKey]; ok {
		d.mu.Unlock()
		return existing
	}
	d.mu.Unlock()

	repoPath := findRepoPath(roots, node)
	workDir := node.Path
	if repoPath != "" {
		baseBranch := findBaseBranch(roots, node)
		wtDir := WorktreeDirForRepo(d.tasksRoot, node.ResolvedEnvKey, repoPath)
		if err := d.wt.EnsureWorktree(repoPath, baseBranch, node.Branch, wtDir); err == nil {
			workDir = wtDir
		} else {
			log.Printf("[runner] worktree failed node=%s repo=%s branch=%s err=%v (falling back to %s)",
				node.ID, repoPath, node.Branch, err, node.Path)
		}
	}

	d.mu.Lock()
	d.envDirs[node.ResolvedEnvKey] = workDir
	d.mu.Unlock()
	return workDir
}

func (d *Dispatcher) Snapshot() (TreeSnapshot, error) {
	roots, err := tree.ScanTree(d.tasksRoot, d.activeNodeIDs())
	if err != nil {
		return TreeSnapshot{}, err
	}
	d.populateWorktreePaths(roots)

	netLabel := "Direct (No Proxy)"
	if d.cfg.Network.UseProxy {
		netLabel = "Proxy (" + d.cfg.Network.HTTPSProxy + ")"
	}
	activeAdapter := "codex"
	if ad, ok := d.cfg.Adapters["coding"]; ok && len(ad.Cmd) > 0 {
		activeAdapter = strings.Join(ad.Cmd, " ")
	} else if ad, ok := d.cfg.Adapters["coding"]; ok && ad.Type != "" {
		activeAdapter = ad.Type
	}

	return TreeSnapshot{
		Runner: RunnerInfo{
			Profile:       d.cfg.Profile,
			ActiveAdapter: activeAdapter,
			NetworkLabel:  netLabel,
			Runtime:       d.cfg.DefaultRuntime,
			IsMockMode:    false,
		},
		Roots: roots,
	}, nil
}

func (d *Dispatcher) populateWorktreePaths(nodes []*tree.Node) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.populateWorktreePathsLocked(nodes)
}

func (d *Dispatcher) populateWorktreePathsLocked(nodes []*tree.Node) {
	for _, n := range nodes {
		if dir, ok := d.envDirs[n.ResolvedEnvKey]; ok {
			n.WorktreePath = dir
		}
		d.populateWorktreePathsLocked(n.Children)
	}
}

func (d *Dispatcher) SubmitAnswer(nodeID, answer string) error {
	nodeDir := filepath.Join(d.tasksRoot, filepath.FromSlash(nodeID))
	return tree.WriteAnswer(nodeDir, answer)
}

func (d *Dispatcher) UpdateGoal(nodeID, goal string) error {
	nodeDir := filepath.Join(d.tasksRoot, filepath.FromSlash(nodeID))
	return tree.UpdateGoal(nodeDir, strings.TrimSpace(goal))
}

func (d *Dispatcher) appendChat(nodeDir, role, body string) error {
	d.chatMu.Lock()
	defer d.chatMu.Unlock()
	return tree.AppendChat(nodeDir, role, body)
}

func (d *Dispatcher) SendChat(nodeID, message string) error {
	log.Printf("[runner] chat message node=%s len=%d", nodeID, len(message))
	nodeDir := filepath.Join(d.tasksRoot, filepath.FromSlash(nodeID))
	if err := d.appendChat(nodeDir, "HUMAN", message); err != nil {
		return err
	}
	// Clear blocking markers on the target node so the chat message triggers a run.
	for _, marker := range []string{"DONE", "WAITING_HUMAN.md", "PAUSE"} {
		err := os.Remove(filepath.Join(nodeDir, marker))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	// Stop any running worker and immediately launch with updated CHAT.md history.
	if err := d.stopAndWaitSession(nodeID, 3*time.Second); err != nil {
		return err
	}

	roots, err := tree.ScanTree(d.tasksRoot, d.activeNodeIDs())
	if err != nil {
		return err
	}
	node := findNodeByID(roots, nodeID)
	if node == nil {
		return fmt.Errorf("node %q not found", nodeID)
	}
	if !d.tryAcquireEnv(node.ResolvedEnvKey, node.ID) {
		return fmt.Errorf("environment %q is locked by another task", node.ResolvedEnvKey)
	}
	d.mu.Lock()
	ctx := d.baseCtx
	d.mu.Unlock()
	if err := d.launchNode(ctx, roots, node, adapter.ModeAutopilot); err != nil {
		d.releaseEnv(node.ResolvedEnvKey, node.ID)
		return err
	}
	return nil
}

func (d *Dispatcher) InjectInterrupt(nodeID, instruction string) error {
	return d.SendChat(nodeID, instruction)
}

func (d *Dispatcher) SetPause(nodeID string, pause bool) error {
	nodeDir := filepath.Join(d.tasksRoot, filepath.FromSlash(nodeID))
	if err := tree.SetPause(nodeDir, pause); err != nil {
		return err
	}
	if pause {
		d.stopSession(nodeID)
	}
	return nil
}

func (d *Dispatcher) AddChild(parentID, name, role, goal string) error {
	childDir := filepath.Join(d.tasksRoot, filepath.FromSlash(parentID), name)
	return tree.CreateNode(childDir, tree.TaskConfig{
		Role: role,
		Environment: tree.EnvironmentConfig{
			Mode: tree.EnvIsolated,
		},
		Spec: tree.SpecConfig{
			Goal: goal,
		},
	})
}

func (d *Dispatcher) CreateRoot(name, role, goal, repoURL, repoPath, baseBranch string) error {
	cleanURL := strings.TrimSpace(repoURL)
	cleanPath := strings.TrimSpace(repoPath)
	cleanBranch := strings.TrimSpace(baseBranch)

	if cleanURL != "" {
		if cleanPath == "" {
			cleanPath = d.defaultClonePath(name)
		} else if abs, err := filepath.Abs(expandHome(cleanPath)); err == nil {
			cleanPath = abs
		}
		if _, err := os.Stat(filepath.Join(cleanPath, ".git")); os.IsNotExist(err) {
			absPath, detectedBranch, err := d.wt.CloneRepo(d.getBaseCtx(), cleanURL, cleanPath, cleanBranch)
			if err != nil {
				return err
			}
			cleanPath = absPath
			if cleanBranch == "" {
				cleanBranch = detectedBranch
			}
		}
	}

	rootDir := filepath.Join(d.tasksRoot, name)
	return tree.CreateNode(rootDir, tree.TaskConfig{
		Role: role,
		Git: tree.GitConfig{
			RepoURL:    cleanURL,
			RepoPath:   cleanPath,
			BaseBranch: cleanBranch,
		},
		Environment: tree.EnvironmentConfig{
			Mode: tree.EnvIsolated,
		},
		Spec: tree.SpecConfig{
			Goal: goal,
		},
	})
}

func (d *Dispatcher) CreateRepo(repoPath, baseBranch string) (string, error) {
	return d.wt.InitRepo(repoPath, baseBranch)
}

func (d *Dispatcher) CloneRepo(ctx context.Context, repoURL, repoPath, baseBranch, taskName string) (string, string, error) {
	dest := strings.TrimSpace(repoPath)
	if dest == "" {
		dest = d.defaultClonePath(taskName)
	}
	return d.wt.CloneRepo(ctx, repoURL, dest, baseBranch)
}

func (d *Dispatcher) UpdateNodeRepo(ctx context.Context, nodeID, repoURL, repoPath, baseBranch string, doClone bool) (tree.GitConfig, error) {
	cleanURL := strings.TrimSpace(repoURL)
	cleanPath := strings.TrimSpace(repoPath)
	cleanBranch := strings.TrimSpace(baseBranch)

	roots, err := tree.ScanTree(d.tasksRoot, d.activeNodeIDs())
	if err != nil {
		return tree.GitConfig{}, err
	}
	node := findNodeByID(roots, nodeID)
	if node == nil {
		return tree.GitConfig{}, fmt.Errorf("node %q not found", nodeID)
	}

	if doClone {
		if cleanURL == "" {
			return tree.GitConfig{}, fmt.Errorf("repository URL is required to clone")
		}
		if cleanPath == "" {
			cleanPath = d.defaultClonePath(nodeID)
		}
		absPath, detectedBranch, err := d.wt.CloneRepo(ctx, cleanURL, cleanPath, cleanBranch)
		if err != nil {
			return tree.GitConfig{}, err
		}
		cleanPath = absPath
		if cleanBranch == "" {
			cleanBranch = detectedBranch
		}
	} else if cleanPath != "" {
		if abs, err := filepath.Abs(expandHome(cleanPath)); err == nil {
			cleanPath = abs
		}
	}

	gitCfg := tree.GitConfig{
		RepoURL:    cleanURL,
		RepoPath:   cleanPath,
		BaseBranch: cleanBranch,
	}
	nodeDir := filepath.Join(d.tasksRoot, filepath.FromSlash(nodeID))
	if err := tree.UpdateGitConfig(nodeDir, gitCfg); err != nil {
		return tree.GitConfig{}, err
	}

	// Invalidate cached workdir so subsequent runs and git diff use the new repository.
	d.mu.Lock()
	delete(d.envDirs, node.ResolvedEnvKey)
	d.mu.Unlock()

	return gitCfg, nil
}

func (d *Dispatcher) getBaseCtx() context.Context {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.baseCtx != nil {
		return d.baseCtx
	}
	return context.Background()
}

func (d *Dispatcher) defaultClonePath(nodeID string) string {
	absTasks, err := filepath.Abs(d.tasksRoot)
	if err != nil {
		absTasks = d.tasksRoot
	}
	return filepath.Join(filepath.Dir(absTasks), "work", sanitizeRepoDirName(nodeID))
}

func sanitizeRepoDirName(id string) string {
	s := strings.TrimSpace(id)
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_", " ", "_")
	s = replacer.Replace(s)
	s = strings.Trim(s, "._")
	if s == "" {
		return "task-repo"
	}
	return s
}

func (d *Dispatcher) SetTakeOver(nodeID string, takeOver bool) error {
	log.Printf("[runner] takeover requested node=%s takeOver=%v", nodeID, takeOver)
	if err := d.stopAndWaitSession(nodeID, 3*time.Second); err != nil {
		return err
	}
	if !takeOver {
		return nil
	}
	roots, err := tree.ScanTree(d.tasksRoot, d.activeNodeIDs())
	if err != nil {
		return err
	}
	node := findNodeByID(roots, nodeID)
	if node == nil {
		return fmt.Errorf("node %q not found", nodeID)
	}
	if !d.tryAcquireEnv(node.ResolvedEnvKey, node.ID) {
		return fmt.Errorf("environment %q is locked by another task", node.ResolvedEnvKey)
	}
	d.mu.Lock()
	ctx := d.baseCtx
	d.mu.Unlock()

	adCfg := d.cfg.Adapters[node.Role]
	if len(adCfg.TakeOverCmd) > 0 {
		if err := d.launchNode(ctx, roots, node, adapter.ModeTakeOver); err != nil {
			d.releaseEnv(node.ResolvedEnvKey, node.ID)
			return err
		}
		return nil
	}
	if err := d.launchTakeOverShell(ctx, roots, node); err != nil {
		d.releaseEnv(node.ResolvedEnvKey, node.ID)
		return err
	}
	return nil
}

func (d *Dispatcher) launchTakeOverShell(ctx context.Context, roots []*tree.Node, node *tree.Node) error {
	shellPath := resolveInteractiveShell()
	workDir := d.resolveWorkDir(roots, node)

	log.Printf("[runner] launching takeover shell node=%s dir=%s shell=%s", node.ID, workDir, shellPath)

	sess, err := d.rt.Start(ctx, runtime.LaunchSpec{
		Path:        shellPath,
		Dir:         workDir,
		Env:         d.cfg.BuildEnv(os.Environ()),
		Interactive: true,
	})
	if err != nil {
		log.Printf("[runner] takeover shell start failed node=%s shell=%s dir=%s err=%v", node.ID, shellPath, workDir, err)
		return err
	}

	ms := newManagedSession(node.ID, node.ResolvedEnvKey, true, sess)
	ms.appendOutput([]byte(fmt.Sprintf("[runner] interactive shell started: %s (dir=%s)\r\n", shellPath, workDir)))
	d.mu.Lock()
	d.sessions[node.ID] = ms
	d.mu.Unlock()

	go d.pumpSession(ms, node)
	return nil
}

func resolveInteractiveShell() string {
	candidates := []string{os.Getenv("SHELL"), "/bin/bash", "/bin/sh", "sh"}
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if filepath.IsAbs(c) {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		} else if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return "/bin/sh"
}

func (d *Dispatcher) GitDiff(nodeID string) (string, error) {
	roots, err := tree.ScanTree(d.tasksRoot, d.activeNodeIDs())
	if err != nil {
		return "", err
	}
	node := findNodeByID(roots, nodeID)
	if node == nil {
		return "", fmt.Errorf("node %q not found", nodeID)
	}
	workDir := d.resolveWorkDir(roots, node)
	return d.wt.Diff(workDir)
}

func (d *Dispatcher) SubscribeConsole(nodeID string) ([]byte, <-chan []byte, func()) {
	d.mu.Lock()
	ms := d.sessions[nodeID]
	d.mu.Unlock()
	if ms == nil {
		return nil, nil, func() {}
	}
	return ms.subscribe()
}

func (d *Dispatcher) WriteConsoleInput(nodeID string, data []byte) error {
	d.mu.Lock()
	ms := d.sessions[nodeID]
	d.mu.Unlock()
	if ms == nil || !ms.takeOver {
		return fmt.Errorf("node %q is not in Take Over mode", nodeID)
	}
	_, err := ms.session.Write(data)
	return err
}

func (d *Dispatcher) stopSession(nodeID string) *ManagedSession {
	d.mu.Lock()
	ms := d.sessions[nodeID]
	d.mu.Unlock()
	if ms != nil {
		ms.mu.Lock()
		ms.interrupted = true
		ms.mu.Unlock()
		_ = ms.session.Interrupt()
	}
	return ms
}

func (d *Dispatcher) stopAndWaitSession(nodeID string, timeout time.Duration) error {
	ms := d.stopSession(nodeID)
	if ms == nil {
		return nil
	}
	select {
	case <-ms.done:
		return nil
	case <-time.After(timeout):
		log.Printf("[runner] worker did not exit after SIGINT; force killing node=%s", nodeID)
		_ = ms.session.Close()
	}
	select {
	case <-ms.done:
		return nil
	case <-time.After(2 * time.Second):
		return fmt.Errorf("previous worker for %q did not stop even after force kill", nodeID)
	}
}

func (d *Dispatcher) tryAcquireEnv(envKey, nodeID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if owner, busy := d.envLocks[envKey]; busy && owner != nodeID {
		return false
	}
	d.envLocks[envKey] = nodeID
	return true
}

func (d *Dispatcher) releaseEnv(envKey, nodeID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.envLocks[envKey] == nodeID {
		delete(d.envLocks, envKey)
	}
}

func (d *Dispatcher) activeNodeIDs() map[string]bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]bool, len(d.sessions))
	for id := range d.sessions {
		out[id] = true
	}
	return out
}

func (d *Dispatcher) activeCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.sessions)
}

func (d *Dispatcher) isActive(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.sessions[id]
	return ok
}

func findNodeByID(nodes []*tree.Node, id string) *tree.Node {
	for _, n := range nodes {
		if n.ID == id {
			return n
		}
		if found := findNodeByID(n.Children, id); found != nil {
			return found
		}
	}
	return nil
}

func findContextForNode(roots []*tree.Node, targetID string) ([]*tree.Node, []string) {
	var ancestors []*tree.Node
	var siblings []string

	var walk func(nodes []*tree.Node, chain []*tree.Node) bool
	walk = func(nodes []*tree.Node, chain []*tree.Node) bool {
		for _, n := range nodes {
			if n.ID == targetID {
				ancestors = append([]*tree.Node(nil), chain...)
				for _, sib := range nodes {
					if sib.ID != targetID && sib.Status == tree.StatusDone && sib.Summary != "" {
						siblings = append(siblings, fmt.Sprintf("### %s\n%s", sib.Name, sib.Summary))
					}
				}
				return true
			}
			if walk(n.Children, append(chain, n)) {
				return true
			}
		}
		return false
	}
	walk(roots, nil)
	return ancestors, siblings
}

func findRepoPath(roots []*tree.Node, target *tree.Node) string {
	if target.Config.Git.RepoPath != "" {
		return target.Config.Git.RepoPath
	}
	ancestors, _ := findContextForNode(roots, target.ID)
	for i := len(ancestors) - 1; i >= 0; i-- {
		if ancestors[i].Config.Git.RepoPath != "" {
			return ancestors[i].Config.Git.RepoPath
		}
	}
	return ""
}

func findBaseBranch(roots []*tree.Node, target *tree.Node) string {
	if target.Config.Git.BaseBranch != "" {
		return target.Config.Git.BaseBranch
	}
	ancestors, _ := findContextForNode(roots, target.ID)
	for i := len(ancestors) - 1; i >= 0; i-- {
		if ancestors[i].Config.Git.BaseBranch != "" {
			return ancestors[i].Config.Git.BaseBranch
		}
	}
	return "main"
}
