package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"fractal-runner/internal/api"
	"fractal-runner/internal/config"
	"fractal-runner/internal/runner"
	"fractal-runner/internal/runtime"
	"fractal-runner/web"
)

func main() {
	home, _ := os.UserHomeDir()
	defaultCfgPath := filepath.Join(home, ".fractal-runner", "env.toml")

	cfgPath := flag.String("config", defaultCfgPath, "path to env.toml")
	tasksRoot := flag.String("tasks", "./tasks", "path to fractal tasks directory")
	addr := flag.String("addr", ":8080", "HTTP listen address")
	noDispatch := flag.Bool("no-dispatch", false, "serve WebUI/API without running background dispatcher")
	flag.Parse()

	cfg := config.DefaultEnvConfig()
	if loaded, err := config.LoadEnvFile(*cfgPath); err == nil {
		cfg = loaded
		log.Printf("loaded env config from %s (profile=%s)", *cfgPath, cfg.Profile)
	} else {
		log.Printf("using default env config (%v)", err)
	}

	if err := os.MkdirAll(*tasksRoot, 0o755); err != nil {
		log.Fatalf("create tasks dir %s: %v", *tasksRoot, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rt := runtime.NewLocalRuntime()
	dispatcher := runner.NewDispatcher(*tasksRoot, cfg, rt)

	if !*noDispatch {
		go dispatcher.RunLoop(ctx, 2*time.Second)
	}

	distFS, err := web.DistFS()
	if err != nil {
		log.Printf("warning: embedded web dist not available: %v", err)
	}

	srv := &http.Server{
		Addr:    *addr,
		Handler: api.NewServer(dispatcher, distFS).Handler(),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("Fractal AI Task Runner listening on http://localhost%s (tasks=%s)", *addr, *tasksRoot)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server failed: %v", err)
	}
}
