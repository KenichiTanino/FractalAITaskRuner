//go:build linux

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

func startInteractivePTY(ctx context.Context, spec LaunchSpec) (Session, error) {
	masterFd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}
	master := os.NewFile(uintptr(masterFd), "/dev/ptmx")

	// Unlock slave PTY.
	var unlock int32
	if err := ioctl(master.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("unlock pty: %w", err)
	}

	// Query slave PTY number.
	var ptyNum uint32
	if err := ioctl(master.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&ptyNum))); err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("get pty number: %w", err)
	}

	slavePath := fmt.Sprintf("/dev/pts/%d", ptyNum)
	slave, err := os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("open slave pty %s: %w", slavePath, err)
	}

	// Set a sensible initial terminal size.
	_ = setWinSize(master.Fd(), 80, 24)

	cmd := exec.CommandContext(ctx, spec.Path, spec.Args...)
	if spec.Dir != "" {
		cmd.Dir = spec.Dir
	}
	cmd.Env = ensureTermEnv(spec.Env)
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}

	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		_ = master.Close()
		return nil, fmt.Errorf("start %s in pty: %w", spec.Path, err)
	}

	// Close slave in parent so master receives EIO when the child exits.
	_ = slave.Close()

	s := &ptySession{
		cmd:    cmd,
		master: master,
		waitCh: make(chan error, 1),
	}

	go func() {
		err := cmd.Wait()
		s.waitCh <- err
		close(s.waitCh)
	}()

	return s, nil
}

type ptySession struct {
	cmd      *exec.Cmd
	master   *os.File
	waitCh   chan error
	waitOnce sync.Once
	waitErr  error
}

func (s *ptySession) Read(p []byte) (int, error) {
	n, err := s.master.Read(p)
	if err != nil && (errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed)) {
		return n, io.EOF
	}
	return n, err
}

func (s *ptySession) Write(p []byte) (int, error) {
	return s.master.Write(p)
}

func (s *ptySession) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return setWinSize(s.master.Fd(), uint16(cols), uint16(rows))
}

func (s *ptySession) Interrupt() error {
	if s.cmd.Process == nil {
		return nil
	}
	pid := s.cmd.Process.Pid
	// Send SIGINT to the session's process group first.
	if err := syscall.Kill(-pid, syscall.SIGINT); err == nil {
		return nil
	}
	if err := s.cmd.Process.Signal(os.Interrupt); err != nil {
		return s.cmd.Process.Kill()
	}
	return nil
}

func (s *ptySession) Wait() error {
	s.waitOnce.Do(func() {
		s.waitErr = <-s.waitCh
	})
	return s.waitErr
}

func (s *ptySession) Close() error {
	err := s.master.Close()
	if s.cmd.Process != nil {
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
	}
	return err
}

func configurePipeCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func interruptPipeProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err == nil {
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
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}

func ioctl(fd, cmd, ptr uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, cmd, ptr)
	if errno != 0 {
		return errno
	}
	return nil
}

func setWinSize(fd uintptr, cols, rows uint16) error {
	ws := struct {
		Rows   uint16
		Cols   uint16
		Xpixel uint16
		Ypixel uint16
	}{
		Rows: rows,
		Cols: cols,
	}
	return ioctl(fd, syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
}

func ensureTermEnv(base []string) []string {
	if len(base) == 0 {
		base = os.Environ()
	}
	hasTerm := false
	for _, entry := range base {
		if strings.HasPrefix(entry, "TERM=") {
			hasTerm = true
			break
		}
	}
	if hasTerm {
		return base
	}
	return append(append([]string(nil), base...), "TERM=xterm-256color")
}
