package runtime

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func Serve(combined bool) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	cfg := Environment()
	if combined && cfg.Mode == "production" {
		return errors.New("production must run cmd/api and scheduled cmd/worker separately")
	}
	if cfg.Mode == "production" && (!strings.HasPrefix(cfg.SupabaseURL, "https://") || cfg.PublishableKey == "") {
		return errors.New("production requires HTTPS SUPABASE_URL and a publishable key")
	}
	startup, done := context.WithTimeout(ctx, 45*time.Second)
	defer done()
	app, err := Open(startup, cfg, combined)
	if err != nil {
		return err
	}
	defer app.Repo.Close()
	workerCtx, stop := context.WithCancel(ctx)
	defer stop()
	workerDone := make(chan struct{})
	if combined {
		go func() { defer close(workerDone); app.Work(workerCtx) }()
	} else {
		close(workerDone)
	}
	server := &http.Server{Addr: cfg.Listen, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	go func() {
		<-ctx.Done()
		shutdown, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		_ = server.Shutdown(shutdown)
	}()
	app.Logger.Info("nusa_ready", "listen", cfg.Listen, "world_id", app.World, "version", "0.6.0-alpha", "combined_local_worker", combined)
	err = server.ListenAndServe()
	stop()
	<-workerDone
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
