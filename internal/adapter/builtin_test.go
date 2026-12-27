package adapter

import (
	"reflect"
	"testing"

	"fractal-runner/internal/config"
)

func TestBuiltinAdapters_AutopilotAndTakeOver(t *testing.T) {
	tests := []struct {
		name           string
		role           string
		cfg            config.AdapterConfig
		req            InvocationRequest
		wantAutopilot  CommandSpec
		wantTakeOver   CommandSpec
	}{
		{
			name: "codex inferred from cmd",
			role: "planner",
			cfg: config.AdapterConfig{
				Cmd: []string{"codex", "--model", "enterprise-pro"},
			},
			req: InvocationRequest{WorkDir: "/repo/wt", Prompt: "implement auth"},
			wantAutopilot: CommandSpec{
				Path:        "codex",
				Args:        []string{"exec", "--full-auto", "--model", "enterprise-pro", "implement auth"},
				Dir:         "/repo/wt",
				Interactive: false,
			},
			wantTakeOver: CommandSpec{
				Path:        "codex",
				Args:        []string{"--model", "enterprise-pro"},
				Dir:         "/repo/wt",
				Interactive: true,
			},
		},
		{
			name: "claude default",
			role: "coding",
			cfg: config.AdapterConfig{
				Type:  "claude",
				Model: "claude-sonnet",
			},
			req: InvocationRequest{WorkDir: "/repo/wt", Prompt: "fix bug"},
			wantAutopilot: CommandSpec{
				Path:        "claude",
				Args:        []string{"-p", "fix bug", "--permission-mode", "acceptEdits", "--model", "claude-sonnet"},
				Dir:         "/repo/wt",
				Interactive: false,
			},
			wantTakeOver: CommandSpec{
				Path:        "claude",
				Args:        []string{"--model", "claude-sonnet"},
				Dir:         "/repo/wt",
				Interactive: true,
			},
		},
		{
			name: "agy default",
			role: "coding",
			cfg: config.AdapterConfig{
				Cmd: []string{"agy"},
			},
			req: InvocationRequest{WorkDir: "/repo/wt", Prompt: "add tests"},
			wantAutopilot: CommandSpec{
				Path:        "agy",
				Args:        []string{"--print", "add tests", "--mode", "accept-edits"},
				Dir:         "/repo/wt",
				Interactive: false,
			},
			wantTakeOver: CommandSpec{
				Path:        "agy",
				Dir:         "/repo/wt",
				Interactive: true,
			},
		},
		{
			name: "agy overridden via env.toml",
			role: "coding",
			cfg: config.AdapterConfig{
				Type:         "agy",
				AutopilotCmd: []string{"/opt/agy/bin/agy", "oneshot", "{{prompt}}"},
				TakeOverCmd:  []string{"/opt/agy/bin/agy", "tui"},
			},
			req: InvocationRequest{WorkDir: "/repo/wt", Prompt: "refactor"},
			wantAutopilot: CommandSpec{
				Path:        "/opt/agy/bin/agy",
				Args:        []string{"oneshot", "refactor"},
				Dir:         "/repo/wt",
				Interactive: false,
			},
			wantTakeOver: CommandSpec{
				Path:        "/opt/agy/bin/agy",
				Args:        []string{"tui"},
				Dir:         "/repo/wt",
				Interactive: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ad, err := Resolve(tc.role, tc.cfg)
			if err != nil {
				t.Fatalf("Resolve failed: %v", err)
			}

			gotAuto, err := ad.BuildCommand(ModeAutopilot, tc.req)
			if err != nil {
				t.Fatalf("BuildCommand(Autopilot) failed: %v", err)
			}
			if !reflect.DeepEqual(gotAuto, tc.wantAutopilot) {
				t.Errorf("Autopilot mismatch:\n got: %#v\nwant: %#v", gotAuto, tc.wantAutopilot)
			}

			gotTake, err := ad.BuildCommand(ModeTakeOver, tc.req)
			if err != nil {
				t.Fatalf("BuildCommand(TakeOver) failed: %v", err)
			}
			if !reflect.DeepEqual(gotTake, tc.wantTakeOver) {
				t.Errorf("TakeOver mismatch:\n got: %#v\nwant: %#v", gotTake, tc.wantTakeOver)
			}
		})
	}
}
