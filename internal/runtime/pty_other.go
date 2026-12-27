//go:build !linux

package runtime

import (
	"context"
	"os"
	"os/exec"
)

func startInteractivePTY(ctx context.Context, spec LaunchSpec) (Session, error) {
	return startPipeSession(ctx, spec)
}

func configurePipeCmd(_ *exec.Cmd) {}

func interruptPipeProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}

func killPipeProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
