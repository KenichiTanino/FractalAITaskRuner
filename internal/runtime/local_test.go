package runtime

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLocalRuntime_StartAndCaptureOutput(t *testing.T) {
	rt := NewLocalRuntime()

	var spec LaunchSpec
	if runtime.GOOS == "windows" {
		spec = LaunchSpec{Path: "cmd", Args: []string{"/c", "echo", "hello-fractal"}}
	} else {
		spec = LaunchSpec{Path: "sh", Args: []string{"-c", "echo hello-fractal"}}
	}

	sess, err := rt.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer sess.Close()

	out, err := io.ReadAll(sess)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if err := sess.Wait(); err != nil {
		t.Fatalf("Wait failed: %v", err)
	}
	if !strings.Contains(string(out), "hello-fractal") {
		t.Fatalf("expected hello-fractal in output, got %q", string(out))
	}
}

func TestLocalRuntime_InteractivePTYExecutesCommand(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux PTY test")
	}

	dir := t.TempDir()
	marker := "pty-marker-file.txt"
	if err := os.WriteFile(filepath.Join(dir, marker), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	rt := NewLocalRuntime()
	sess, err := rt.Start(context.Background(), LaunchSpec{
		Path:        "/bin/sh",
		Dir:         dir,
		Interactive: true,
	})
	if err != nil {
		t.Fatalf("Start interactive PTY failed: %v", err)
	}
	defer sess.Close()

	var muOut strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1024)
		for {
			n, err := sess.Read(buf)
			if n > 0 {
				muOut.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	// Simulate xterm.js Enter key ("\r").
	if _, err := sess.Write([]byte("ls\rexit\r")); err != nil {
		t.Fatalf("Write to PTY failed: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for interactive shell output; got %q", muOut.String())
	}

	if err := sess.Wait(); err != nil {
		t.Fatalf("interactive shell Wait failed: %v", err)
	}
	if !strings.Contains(muOut.String(), marker) {
		t.Fatalf("expected ls output to contain %q, got %q", marker, muOut.String())
	}
}
