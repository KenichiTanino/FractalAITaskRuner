package runtime

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// LocalRuntime executes commands directly on the host via os/exec pipes (or Linux PTY for interactive sessions).
// It implements ConsoleRuntime and can later be swapped with Docker/MicroVM drivers.
type LocalRuntime struct{}

// NewLocalRuntime constructs a local console runtime.
func NewLocalRuntime() *LocalRuntime {
	return &LocalRuntime{}
}

func (r *LocalRuntime) Name() string {
	return "local"
}

func (r *LocalRuntime) Start(ctx context.Context, spec LaunchSpec) (Session, error) {
	if spec.Path == "" {
		return nil, fmt.Errorf("empty executable path")
	}
	if spec.Interactive {
		return startInteractivePTY(ctx, spec)
	}
	return startPipeSession(ctx, spec)
}

func startPipeSession(ctx context.Context, spec LaunchSpec) (Session, error) {
	cmd := exec.CommandContext(ctx, spec.Path, spec.Args...)
	if spec.Dir != "" {
		cmd.Dir = spec.Dir
	}
	if len(spec.Env) > 0 {
		cmd.Env = spec.Env
	}
	// Non-interactive sessions receive /dev/null on stdin so CLIs never block waiting for EOF.
	cmd.Stdin = nil
	configurePipeCmd(cmd)

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return nil, fmt.Errorf("start %s: %w", spec.Path, err)
	}

	s := &localSession{
		cmd:    cmd,
		reader: pr,
		writer: pw,
		waitCh: make(chan error, 1),
	}

	go func() {
		err := cmd.Wait()
		_ = pw.Close()
		s.waitCh <- err
		close(s.waitCh)
	}()

	return s, nil
}

type localSession struct {
	cmd      *exec.Cmd
	reader   *io.PipeReader
	writer   *io.PipeWriter
	waitCh   chan error
	waitOnce sync.Once
	waitErr  error
}

func (s *localSession) Read(p []byte) (int, error) {
	return s.reader.Read(p)
}

func (s *localSession) Write(_ []byte) (int, error) {
	return 0, fmt.Errorf("stdin is closed for non-interactive session")
}

func (s *localSession) Resize(_, _ int) error {
	// Pipe-based fallback does not carry terminal winsize; native PTY/ConPTY overrides this.
	return nil
}

func (s *localSession) Interrupt() error {
	return interruptPipeProcess(s.cmd)
}

func (s *localSession) Wait() error {
	s.waitOnce.Do(func() {
		s.waitErr = <-s.waitCh
	})
	return s.waitErr
}

func (s *localSession) Close() error {
	_ = s.reader.Close()
	return killPipeProcess(s.cmd)
}
