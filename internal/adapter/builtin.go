package adapter

import (
	"fmt"
	"strings"

	"fractal-runner/internal/config"
)

const promptPlaceholder = "{{prompt}}"

type builtinAdapter struct {
	kind string
	cfg  config.AdapterConfig
}

func (a *builtinAdapter) Name() string {
	return a.kind
}

func (a *builtinAdapter) BuildCommand(mode Mode, req InvocationRequest) (CommandSpec, error) {
	switch mode {
	case ModeAutopilot:
		return a.buildAutopilot(req)
	case ModeTakeOver:
		return a.buildTakeOver(req)
	default:
		return CommandSpec{}, fmt.Errorf("unsupported adapter mode %q", mode)
	}
}

func (a *builtinAdapter) buildAutopilot(req InvocationRequest) (CommandSpec, error) {
	if len(a.cfg.AutopilotCmd) > 0 {
		args, replaced := expandPromptTemplate(a.cfg.AutopilotCmd[1:], req.Prompt)
		args = append(args, a.cfg.ExtraArgs...)
		if !replaced && req.Prompt != "" {
			args = append(args, req.Prompt)
		}
		return CommandSpec{
			Path:        a.cfg.AutopilotCmd[0],
			Args:        args,
			Dir:         req.WorkDir,
			Interactive: false,
		}, nil
	}

	bin, baseArgs := a.splitCmd(a.defaultBinary())
	model := firstNonEmpty(req.Model, a.cfg.Model)

	switch a.kind {
	case "codex":
		// codex exec --full-auto [baseArgs...] [--model m] [extraArgs...] <prompt>
		args := []string{"exec", "--full-auto"}
		args = append(args, baseArgs...)
		args = appendModelIfMissing(args, model)
		args = append(args, a.cfg.ExtraArgs...)
		if req.Prompt != "" {
			args = append(args, req.Prompt)
		}
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: false}, nil

	case "claude":
		// claude -p <prompt> --permission-mode acceptEdits [baseArgs...] [--model m] [extraArgs...]
		var args []string
		if req.Prompt != "" {
			args = append(args, "-p", req.Prompt)
		}
		args = append(args, "--permission-mode", "acceptEdits")
		args = append(args, baseArgs...)
		args = appendModelIfMissing(args, model)
		args = append(args, a.cfg.ExtraArgs...)
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: false}, nil

	case "agy":
		// Default overridable via env.toml `autopilot_cmd` (or `cmd`).
		// agy --print <prompt> --mode accept-edits [baseArgs...] [--model m] [extraArgs...]
		var args []string
		if req.Prompt != "" {
			args = append(args, "--print", req.Prompt)
		}
		if !hasFlag(baseArgs, "--mode") && !hasFlag(a.cfg.ExtraArgs, "--mode") {
			args = append(args, "--mode", "accept-edits")
		}
		args = append(args, baseArgs...)
		args = appendModelIfMissing(args, model)
		args = append(args, a.cfg.ExtraArgs...)
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: false}, nil

	case "gemini":
		// gemini -p <prompt> --yolo [baseArgs...] [--model m] [extraArgs...]
		var args []string
		if req.Prompt != "" {
			args = append(args, "-p", req.Prompt)
		}
		args = append(args, "--yolo")
		args = append(args, baseArgs...)
		args = appendModelIfMissing(args, model)
		args = append(args, a.cfg.ExtraArgs...)
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: false}, nil

	case "shell":
		if len(baseArgs) == 0 {
			baseArgs = []string{"-c"}
		}
		args := append([]string{}, baseArgs...)
		args = append(args, a.cfg.ExtraArgs...)
		if req.Prompt != "" {
			args = append(args, req.Prompt)
		}
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: false}, nil

	default:
		args := append([]string{}, baseArgs...)
		args = append(args, a.cfg.ExtraArgs...)
		if req.Prompt != "" {
			args = append(args, req.Prompt)
		}
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: false}, nil
	}
}

func (a *builtinAdapter) buildTakeOver(req InvocationRequest) (CommandSpec, error) {
	if len(a.cfg.TakeOverCmd) > 0 {
		args := append([]string{}, a.cfg.TakeOverCmd[1:]...)
		args = append(args, a.cfg.ExtraArgs...)
		return CommandSpec{
			Path:        a.cfg.TakeOverCmd[0],
			Args:        args,
			Dir:         req.WorkDir,
			Interactive: true,
		}, nil
	}

	bin, baseArgs := a.splitCmd(a.defaultBinary())
	model := firstNonEmpty(req.Model, a.cfg.Model)

	switch a.kind {
	case "shell":
		// Interactive shell fallback without `-c`
		var args []string
		for _, arg := range baseArgs {
			if arg == "-c" || arg == "-lc" {
				continue
			}
			args = append(args, arg)
		}
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: true}, nil

	default:
		var args []string
		args = append(args, baseArgs...)
		args = appendModelIfMissing(args, model)
		args = append(args, a.cfg.ExtraArgs...)
		return CommandSpec{Path: bin, Args: args, Dir: req.WorkDir, Interactive: true}, nil
	}
}

func (a *builtinAdapter) defaultBinary() string {
	switch a.kind {
	case "codex":
		return "codex"
	case "claude":
		return "claude"
	case "agy":
		return "agy"
	case "gemini":
		return "gemini"
	case "shell":
		return "sh"
	default:
		return a.kind
	}
}

func (a *builtinAdapter) splitCmd(fallbackBin string) (string, []string) {
	if len(a.cfg.Cmd) == 0 {
		return fallbackBin, nil
	}
	if len(a.cfg.Cmd) == 1 {
		return a.cfg.Cmd[0], nil
	}
	return a.cfg.Cmd[0], append([]string{}, a.cfg.Cmd[1:]...)
}

func expandPromptTemplate(args []string, prompt string) ([]string, bool) {
	out := make([]string, len(args))
	replaced := false
	for i, arg := range args {
		if strings.Contains(arg, promptPlaceholder) {
			out[i] = strings.ReplaceAll(arg, promptPlaceholder, prompt)
			replaced = true
		} else {
			out[i] = arg
		}
	}
	return out, replaced
}

func hasFlag(args []string, flagName string) bool {
	prefix := flagName + "="
	for _, a := range args {
		if a == flagName || strings.HasPrefix(a, prefix) {
			return true
		}
	}
	return false
}

func appendModelIfMissing(args []string, model string) []string {
	if model == "" {
		return args
	}
	for _, a := range args {
		if a == "--model" || a == "-m" || strings.HasPrefix(a, "--model=") {
			return args
		}
	}
	return append(args, "--model", model)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
