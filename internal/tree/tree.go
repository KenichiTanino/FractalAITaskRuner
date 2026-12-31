package tree

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Status represents the deterministic state of a task node.
type Status string

const (
	StatusPaused       Status = "PAUSED"
	StatusWaitingHuman Status = "WAITING_HUMAN"
	StatusDone         Status = "DONE"
	StatusRunning      Status = "RUNNING"
	StatusPending      Status = "PENDING"
)

// EnvMode controls whether a node isolates or shares its development environment.
type EnvMode string

const (
	EnvIsolated EnvMode = "isolated"
	EnvInherit  EnvMode = "inherit"
	EnvShared   EnvMode = "shared"
)

// TaskConfig represents task.toml in each task node directory.
type TaskConfig struct {
	Role          string            `json:"role"`
	Runtime       string            `json:"runtime"`
	ExecutionMode string            `json:"executionMode"`
	AutoDecompose bool              `json:"autoDecompose"`
	Git           GitConfig         `json:"git"`
	Environment   EnvironmentConfig `json:"environment"`
	Scope         ScopeConfig       `json:"scope"`
	Spec          SpecConfig        `json:"spec"`
	Escalation    EscalationConfig  `json:"escalation"`
	Verification  VerifyConfig      `json:"verification"`
}

type GitConfig struct {
	RepoURL    string `json:"repoUrl"`
	RepoPath   string `json:"repoPath"`
	BaseBranch string `json:"baseBranch"`
}

type EnvironmentConfig struct {
	Mode     EnvMode `json:"mode"`
	EnvGroup string  `json:"envGroup"`
}

type ScopeConfig struct {
	AllowedPaths   []string `json:"allowedPaths"`
	ForbiddenPaths []string `json:"forbiddenPaths"`
}

type SpecConfig struct {
	Goal        string   `json:"goal"`
	Constraints []string `json:"constraints"`
}

type EscalationConfig struct {
	StopIf []string `json:"stopIf"`
}

type VerifyConfig struct {
	Commands []string `json:"commands"`
}

// Node represents a single node in the fractal task tree.
type Node struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Path            string     `json:"path"`
	Depth           int        `json:"depth"`
	Role            string     `json:"role"`
	Status          Status     `json:"status"`
	Goal            string     `json:"goal"`
	Branch          string     `json:"branch,omitempty"`
	RepoURL         string     `json:"repoUrl,omitempty"`
	RepoPath        string     `json:"repoPath,omitempty"`
	BaseBranch      string     `json:"baseBranch,omitempty"`
	WorktreePath    string     `json:"worktreePath,omitempty"`
	WaitingQuestion string     `json:"waitingQuestion,omitempty"`
	ContextHistory  string     `json:"contextHistory,omitempty"`
	ChatHistory     string     `json:"chatHistory,omitempty"`
	Summary         string     `json:"summary,omitempty"`
	Config          TaskConfig `json:"-"`
	ResolvedEnvKey  string     `json:"resolvedEnvKey,omitempty"`
	Children        []*Node    `json:"children"`
}

// DefaultTaskConfig returns sensible defaults for a task node.
func DefaultTaskConfig() TaskConfig {
	return TaskConfig{
		Role:          "coding",
		Runtime:       "inherit",
		ExecutionMode: "parallel",
		Environment: EnvironmentConfig{
			Mode: EnvIsolated,
		},
	}
}

// ScanTree recursively scans tasksRoot and builds the fractal task tree.
// activeIDs lists node IDs currently executing in a worker session.
func ScanTree(tasksRoot string, activeIDs map[string]bool) ([]*Node, error) {
	entries, err := os.ReadDir(tasksRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []*Node{}, nil
		}
		return nil, fmt.Errorf("read tasks root %s: %w", tasksRoot, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	roots := []*Node{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(tasksRoot, entry.Name())
		if !fileExists(filepath.Join(dir, "task.toml")) {
			continue
		}
		node, err := scanNode(tasksRoot, dir, 0, false, "", activeIDs)
		if err != nil {
			return nil, err
		}
		roots = append(roots, node)
	}
	return roots, nil
}

func scanNode(
	tasksRoot string,
	dir string,
	depth int,
	ancestorPaused bool,
	parentEnvKey string,
	activeIDs map[string]bool,
) (*Node, error) {
	cfg, err := LoadTaskConfig(filepath.Join(dir, "task.toml"))
	if err != nil {
		return nil, err
	}

	rel, err := filepath.Rel(tasksRoot, dir)
	if err != nil {
		rel = filepath.Base(dir)
	}
	id := filepath.ToSlash(rel)
	name := filepath.Base(dir)

	isPaused := ancestorPaused || fileExists(filepath.Join(dir, "PAUSE"))
	hasWaiting := fileExists(filepath.Join(dir, "WAITING_HUMAN.md"))
	hasDone := fileExists(filepath.Join(dir, "DONE"))

	status := StatusPending
	switch {
	case isPaused:
		status = StatusPaused
	case hasWaiting:
		status = StatusWaitingHuman
	case hasDone:
		status = StatusDone
	case activeIDs[id]:
		status = StatusRunning
	}

	envKey := resolveEnvKey(id, cfg.Environment, parentEnvKey)

	node := &Node{
		ID:             id,
		Name:           name,
		Path:           dir,
		Depth:          depth,
		Role:           cfg.Role,
		Status:         status,
		Goal:           cfg.Spec.Goal,
		Branch:         "agent/" + id,
		RepoURL:        cfg.Git.RepoURL,
		RepoPath:       cfg.Git.RepoPath,
		BaseBranch:     cfg.Git.BaseBranch,
		Config:         cfg,
		ResolvedEnvKey: envKey,
		Children:       []*Node{},
	}

	if hasWaiting {
		if b, err := os.ReadFile(filepath.Join(dir, "WAITING_HUMAN.md")); err == nil {
			node.WaitingQuestion = strings.TrimSpace(string(b))
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "context_history.md")); err == nil {
		node.ContextHistory = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(dir, "CHAT.md")); err == nil {
		node.ChatHistory = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(dir, "summary.md")); err == nil {
		node.Summary = strings.TrimSpace(string(b))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		childDir := filepath.Join(dir, entry.Name())
		if !fileExists(filepath.Join(childDir, "task.toml")) {
			continue
		}
		child, err := scanNode(tasksRoot, childDir, depth+1, isPaused, envKey, activeIDs)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, child)
	}

	return node, nil
}

func resolveEnvKey(nodeID string, envCfg EnvironmentConfig, parentEnvKey string) string {
	switch envCfg.Mode {
	case EnvInherit:
		if parentEnvKey != "" {
			return parentEnvKey
		}
		return "isolated:" + nodeID
	case EnvShared:
		if strings.TrimSpace(envCfg.EnvGroup) != "" {
			return "shared:" + strings.TrimSpace(envCfg.EnvGroup)
		}
		return "isolated:" + nodeID
	default:
		return "isolated:" + nodeID
	}
}

// WriteAnswer persists ANSWER.md, appends to context_history.md, and clears WAITING_HUMAN.md.
func WriteAnswer(nodeDir, answer string) error {
	if err := os.WriteFile(filepath.Join(nodeDir, "ANSWER.md"), []byte(answer+"\n"), 0o644); err != nil {
		return err
	}
	if err := AppendContextHistory(nodeDir, "ANSWER", answer); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(nodeDir, "WAITING_HUMAN.md"))
	return nil
}

// AppendChat appends a timestamped chat message (HUMAN / ASSISTANT / ERROR) to CHAT.md.
func AppendChat(nodeDir, role, body string) error {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil
	}
	chatPath := filepath.Join(nodeDir, "CHAT.md")
	needsLeadingNewline := false
	if info, err := os.Stat(chatPath); err == nil && info.Size() > 0 {
		needsLeadingNewline = true
	}

	f, err := os.OpenFile(chatPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	prefix := ""
	if needsLeadingNewline {
		prefix = "\n"
	}
	header := strings.ToUpper(strings.TrimSpace(role))
	if header == "" {
		header = "MESSAGE"
	}
	entry := fmt.Sprintf("%s## [%s %s]\n%s\n", prefix, header, time.Now().Format("15:04:05"), trimmed)
	_, err = f.WriteString(entry)
	return err
}

// SetPause creates or removes the PAUSE marker file in nodeDir.
func SetPause(nodeDir string, pause bool) error {
	pausePath := filepath.Join(nodeDir, "PAUSE")
	if pause {
		return os.WriteFile(pausePath, []byte("paused at "+time.Now().Format(time.RFC3339)+"\n"), 0o644)
	}
	err := os.Remove(pausePath)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// UpdateGoal updates [spec].goal in task.toml while preserving all other sections and comments.
func UpdateGoal(nodeDir, goal string) error {
	cfgPath := filepath.Join(nodeDir, "task.toml")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf("read task config %s: %w", cfgPath, err)
	}
	updated := replaceTOMLSpecGoal(string(data), goal)
	if err := os.WriteFile(cfgPath, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("write task config %s: %w", cfgPath, err)
	}
	return nil
}

// UpdateGitConfig updates [git] fields in task.toml while preserving all other sections and comments.
func UpdateGitConfig(nodeDir string, gitCfg GitConfig) error {
	cfgPath := filepath.Join(nodeDir, "task.toml")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf("read task config %s: %w", cfgPath, err)
	}
	updated := replaceTOMLGitSection(string(data), gitCfg)
	if err := os.WriteFile(cfgPath, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("write task config %s: %w", cfgPath, err)
	}
	return nil
}

func replaceTOMLGitSection(content string, gitCfg GitConfig) string {
	eol := "\n"
	if strings.Contains(content, "\r\n") {
		eol = "\r\n"
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var gitLines []string
	if gitCfg.RepoURL != "" {
		gitLines = append(gitLines, fmt.Sprintf("repo_url = %q", gitCfg.RepoURL))
	}
	if gitCfg.RepoPath != "" {
		gitLines = append(gitLines, fmt.Sprintf("repo_path = %q", gitCfg.RepoPath))
	}
	if gitCfg.BaseBranch != "" {
		gitLines = append(gitLines, fmt.Sprintf("base_branch = %q", gitCfg.BaseBranch))
	}

	sectionStart := -1
	sectionEnd := len(lines)
	for i, line := range lines {
		trimmed := strings.TrimSpace(stripComment(line))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sec := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			if sectionStart >= 0 {
				sectionEnd = i
				break
			}
			if sec == "git" {
				sectionStart = i
			}
		}
	}

	if sectionStart >= 0 {
		// Preserve non-git-key lines (e.g. comments) only if needed, otherwise rebuild [git] cleanly.
		var kept []string
		for _, line := range lines[sectionStart+1 : sectionEnd] {
			trimmed := strings.TrimSpace(stripComment(line))
			if trimmed == "" {
				continue
			}
			if key, _, ok := strings.Cut(trimmed, "="); ok {
				k := strings.TrimSpace(key)
				if k == "repo_url" || k == "repo_path" || k == "base_branch" {
					continue
				}
			}
			kept = append(kept, line)
		}

		out := make([]string, 0, len(lines)+len(gitLines)+2)
		out = append(out, lines[:sectionStart]...)
		if len(gitLines) > 0 || len(kept) > 0 {
			out = append(out, "[git]")
			out = append(out, gitLines...)
			out = append(out, kept...)
			out = append(out, "")
		}
		out = append(out, lines[sectionEnd:]...)
		return strings.Join(out, eol)
	}

	if len(gitLines) == 0 {
		return content
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	lines = append(lines, "[git]")
	lines = append(lines, gitLines...)
	lines = append(lines, "")
	return strings.Join(lines, eol)
}

func replaceTOMLSpecGoal(content, goal string) string {
	eol := "\n"
	if strings.Contains(content, "\r\n") {
		eol = "\r\n"
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	goalLine := fmt.Sprintf("goal = %q", goal)

	inSpec := false
	specHeaderIdx := -1
	replaced := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(stripComment(line))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sec := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			if sec == "spec" {
				inSpec = true
				specHeaderIdx = i
			} else {
				inSpec = false
			}
			continue
		}
		if inSpec && trimmed != "" {
			if key, _, ok := strings.Cut(trimmed, "="); ok && strings.TrimSpace(key) == "goal" {
				lines[i] = goalLine
				replaced = true
				break
			}
		}
	}

	if !replaced {
		if specHeaderIdx >= 0 {
			insertAt := specHeaderIdx + 1
			out := make([]string, 0, len(lines)+1)
			out = append(out, lines[:insertAt]...)
			out = append(out, goalLine)
			out = append(out, lines[insertAt:]...)
			lines = out
		} else {
			// Trim trailing empty lines before appending [spec]
			for len(lines) > 0 && lines[len(lines)-1] == "" {
				lines = lines[:len(lines)-1]
			}
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "[spec]", goalLine, "")
		}
	}

	return strings.Join(lines, eol)
}

// MarkDone writes summary.md (if provided) and creates the DONE marker file.
func MarkDone(nodeDir, summary string) error {
	if strings.TrimSpace(summary) != "" {
		if err := os.WriteFile(filepath.Join(nodeDir, "summary.md"), []byte(summary+"\n"), 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(nodeDir, "DONE"), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644)
}

// AppendContextHistory appends a timestamped human/system entry to context_history.md.
func AppendContextHistory(nodeDir, tag, body string) error {
	historyPath := filepath.Join(nodeDir, "context_history.md")
	f, err := os.OpenFile(historyPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	entry := fmt.Sprintf("[%s %s] %s\n", tag, time.Now().Format("15:04:05"), strings.TrimSpace(body))
	_, err = f.WriteString(entry)
	return err
}

// CreateNode creates a new task directory and writes its task.toml.
func CreateNode(dir string, cfg TaskConfig) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if cfg.Role == "" {
		cfg.Role = "coding"
	}
	if cfg.Environment.Mode == "" {
		cfg.Environment.Mode = EnvIsolated
	}
	var b strings.Builder
	fmt.Fprintf(&b, "role = %q\n", cfg.Role)
	fmt.Fprintf(&b, "runtime = %q\n", firstNonEmpty(cfg.Runtime, "inherit"))
	fmt.Fprintf(&b, "execution_mode = %q\n", firstNonEmpty(cfg.ExecutionMode, "parallel"))
	fmt.Fprintf(&b, "auto_decompose = %v\n\n", cfg.AutoDecompose)

	if cfg.Git.RepoURL != "" || cfg.Git.RepoPath != "" || cfg.Git.BaseBranch != "" {
		b.WriteString("[git]\n")
		if cfg.Git.RepoURL != "" {
			fmt.Fprintf(&b, "repo_url = %q\n", cfg.Git.RepoURL)
		}
		if cfg.Git.RepoPath != "" {
			fmt.Fprintf(&b, "repo_path = %q\n", cfg.Git.RepoPath)
		}
		if cfg.Git.BaseBranch != "" {
			fmt.Fprintf(&b, "base_branch = %q\n", cfg.Git.BaseBranch)
		}
		b.WriteString("\n")
	}

	b.WriteString("[environment]\n")
	fmt.Fprintf(&b, "mode = %q\n", cfg.Environment.Mode)
	if cfg.Environment.EnvGroup != "" {
		fmt.Fprintf(&b, "env_group = %q\n", cfg.Environment.EnvGroup)
	}
	b.WriteString("\n[spec]\n")
	fmt.Fprintf(&b, "goal = %q\n", cfg.Spec.Goal)

	return os.WriteFile(filepath.Join(dir, "task.toml"), []byte(b.String()), 0o644)
}

// LoadTaskConfig reads and parses a task.toml file.
func LoadTaskConfig(path string) (TaskConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return TaskConfig{}, fmt.Errorf("read task config %s: %w", path, err)
	}
	return ParseTaskTOML(string(data))
}

// ParseTaskTOML parses the subset of TOML used in task.toml.
func ParseTaskTOML(content string) (TaskConfig, error) {
	cfg := DefaultTaskConfig()
	section := ""
	lines := strings.Split(content, "\n")

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(stripComment(lines[i]))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		key, rawVal, ok := strings.Cut(line, "=")
		if !ok {
			return cfg, fmt.Errorf("line %d: invalid syntax %q", i+1, line)
		}
		key = strings.TrimSpace(key)
		rawVal = strings.TrimSpace(rawVal)

		for strings.HasPrefix(rawVal, "[") && !balancedBrackets(rawVal) {
			i++
			if i >= len(lines) {
				return cfg, fmt.Errorf("unterminated array for %q", key)
			}
			next := strings.TrimSpace(stripComment(lines[i]))
			if next != "" {
				rawVal += " " + next
			}
		}

		if err := applyTaskField(&cfg, section, key, rawVal); err != nil {
			return cfg, fmt.Errorf("line %d (%s.%s): %w", i+1, section, key, err)
		}
	}
	return cfg, nil
}

func applyTaskField(cfg *TaskConfig, section, key, rawVal string) error {
	switch section {
	case "":
		switch key {
		case "role":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Role = v
		case "runtime":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Runtime = v
		case "execution_mode":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.ExecutionMode = v
		case "auto_decompose":
			v, err := strconv.ParseBool(rawVal)
			if err != nil {
				return err
			}
			cfg.AutoDecompose = v
		}
	case "git":
		switch key {
		case "repo_url":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Git.RepoURL = v
		case "repo_path":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Git.RepoPath = v
		case "base_branch":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Git.BaseBranch = v
		}
	case "environment":
		switch key {
		case "mode":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Environment.Mode = EnvMode(v)
		case "env_group":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Environment.EnvGroup = v
		}
	case "scope":
		switch key {
		case "allowed_paths":
			v, err := parseStringArray(rawVal)
			if err != nil {
				return err
			}
			cfg.Scope.AllowedPaths = v
		case "forbidden_paths":
			v, err := parseStringArray(rawVal)
			if err != nil {
				return err
			}
			cfg.Scope.ForbiddenPaths = v
		}
	case "spec":
		switch key {
		case "goal":
			v, err := parseString(rawVal)
			if err != nil {
				return err
			}
			cfg.Spec.Goal = v
		case "constraints":
			v, err := parseStringArray(rawVal)
			if err != nil {
				return err
			}
			cfg.Spec.Constraints = v
		}
	case "escalation":
		if key == "stop_if" {
			v, err := parseStringArray(rawVal)
			if err != nil {
				return err
			}
			cfg.Escalation.StopIf = v
		}
	case "verification":
		if key == "commands" {
			v, err := parseStringArray(rawVal)
			if err != nil {
				return err
			}
			cfg.Verification.Commands = v
		}
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func stripComment(line string) string {
	inSingle, inDouble, escaped := false, false, false
	for i, r := range line {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && inDouble {
			escaped = true
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
		} else if r == '\'' && !inDouble {
			inSingle = !inSingle
		} else if r == '#' && !inSingle && !inDouble {
			return line[:i]
		}
	}
	return line
}

func balancedBrackets(s string) bool {
	depth, inSingle, inDouble, escaped := 0, false, false, false
	for _, r := range s {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && inDouble {
			escaped = true
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
		} else if r == '\'' && !inDouble {
			inSingle = !inSingle
		} else if !inSingle && !inDouble {
			if r == '[' {
				depth++
			} else if r == ']' {
				depth--
			}
		}
	}
	return depth <= 0
}

func parseString(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return strconv.Unquote(raw)
	}
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return raw[1 : len(raw)-1], nil
	}
	return "", fmt.Errorf("invalid string %q", raw)
}

func parseStringArray(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "[") || !strings.HasSuffix(raw, "]") {
		return nil, fmt.Errorf("expected array, got %q", raw)
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return nil, nil
	}
	var items []string
	var cur strings.Builder
	inSingle, inDouble, escaped := false, false, false
	flush := func() error {
		tok := strings.TrimSpace(cur.String())
		cur.Reset()
		if tok == "" {
			return nil
		}
		v, err := parseString(tok)
		if err != nil {
			return err
		}
		items = append(items, v)
		return nil
	}
	for _, r := range inner {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && inDouble {
			cur.WriteRune(r)
			escaped = true
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteRune(r)
		} else if r == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteRune(r)
		} else if r == ',' && !inSingle && !inDouble {
			if err := flush(); err != nil {
				return nil, err
			}
		} else {
			cur.WriteRune(r)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return items, nil
}
