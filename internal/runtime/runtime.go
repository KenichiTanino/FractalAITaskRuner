package runtime

import (
	"context"
	"io"
)

// LaunchSpec defines the process and environment for a console session.
type LaunchSpec struct {
	Path        string
	Args        []string
	Dir         string
	Env         []string
	Interactive bool
}

// Session represents a running worker console process.
type Session interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	Interrupt() error
	Wait() error
}

// ConsoleRuntime abstracts local PTY, Docker, and MicroVM execution backends.
type ConsoleRuntime interface {
	Name() string
	Start(ctx context.Context, spec LaunchSpec) (Session, error)
}
