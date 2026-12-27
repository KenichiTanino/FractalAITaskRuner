package adapter

import (
	"fmt"
	"path/filepath"
	"strings"

	"fractal-runner/internal/config"
)

// Mode represents how an agent process is launched.
type Mode string

const (
	// ModeAutopilot runs the agent in one-shot non-interactive mode and exits on completion.
	ModeAutopilot Mode = "autopilot"
	// ModeTakeOver launches the interactive TUI (or shell) for direct human control.
	ModeTakeOver Mode = "takeover"
)

// InvocationRequest describes the context passed when building an agent command.
type InvocationRequest struct {
	WorkDir string
	Prompt  string
	Model   string
	Role    string
}

// CommandSpec is the resolved executable command ready for PTY/runtime execution.
type CommandSpec struct {
	Path        string
	Args        []string
	Dir         string
	Interactive bool
}

// Adapter builds an executable CommandSpec for Autopilot or TakeOver mode.
type Adapter interface {
	Name() string
	BuildCommand(mode Mode, req InvocationRequest) (CommandSpec, error)
}

// Resolve selects the appropriate Adapter for an AdapterConfig.
// Precedence for type detection: cfg.Type -> basename of cfg.Cmd[0] -> role fallback.
func Resolve(role string, cfg config.AdapterConfig) (Adapter, error) {
	kind := strings.ToLower(strings.TrimSpace(cfg.Type))
	if kind == "" && len(cfg.Cmd) > 0 {
		kind = inferTypeFromBinary(cfg.Cmd[0])
	}
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(role))
	}

	switch kind {
	case "codex", "claude", "agy", "gemini", "shell":
		return &builtinAdapter{kind: kind, cfg: cfg}, nil
	default:
		if len(cfg.AutopilotCmd) > 0 || len(cfg.Cmd) > 0 {
			return &builtinAdapter{kind: kind, cfg: cfg}, nil
		}
		return nil, fmt.Errorf("unknown adapter type %q for role %q (set type or cmd in env.toml)", kind, role)
	}
}

func inferTypeFromBinary(bin string) string {
	base := strings.ToLower(filepath.Base(bin))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	switch base {
	case "codex":
		return "codex"
	case "claude":
		return "claude"
	case "agy", "antigravity":
		return "agy"
	case "gemini":
		return "gemini"
	case "sh", "bash", "zsh", "pwsh", "powershell":
		return "shell"
	default:
		return base
	}
}
