package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"nusa/api/internal/ops"
	"time"
)

func serveHTTPWorker(ctx context.Context, addr string, run func(context.Context) error, ready func(context.Context) error, logger *slog.Logger) error {
	server := &http.Server{
		Addr: addr, Handler: ops.NewHTTPWorker(run, ready, logger),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 115 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 8192,
		BaseContext:    func(net.Listener) context.Context { return ctx },
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdown)
		case <-done:
		}
	}()
	logger.Info("nusa_http_worker_ready", "listen", addr, "version", "0.6.0-alpha")
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
