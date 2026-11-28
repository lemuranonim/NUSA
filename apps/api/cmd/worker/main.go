package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"nusa/api/internal/ops"
	"nusa/api/internal/platform/runtime"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	kind := flag.String("job", "all", "world_tick, scheduled_actions, outbox, or all")
	loop := flag.Bool("loop", false, "continuously process jobs for local containers")
	httpMode := flag.Bool("http", false, "serve a separate IAM-private synchronous scheduled HTTP worker")
	flag.Parse()
	if *kind != "all" && !ops.ValidKind(*kind) {
		log.Fatal("invalid job")
	}
	if *httpMode && (*loop || *kind != "all") {
		log.Fatal("HTTP worker requires --job=all and cannot use --loop")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	cfg := runtime.Environment()
	startup, finishStartup := context.WithTimeout(ctx, 45*time.Second)
	app, err := runtime.Open(startup, cfg, false)
	finishStartup()
	if err != nil {
		log.Fatal("worker startup failed; verify runtime configuration and database connectivity")
	}
	defer app.Repo.Close()
	if *httpMode {
		run := func(work context.Context) error {
			return app.Scheduler.Run(work, "all", time.Now().UTC())
		}
		if err = serveHTTPWorker(ctx, cfg.Listen, run, app.Repo.Pool.Ping, app.Logger); err != nil {
			fmt.Fprintln(os.Stderr, "HTTP worker server failed")
			os.Exit(1)
		}
		return
	}
	for {
		runCtx, end := context.WithTimeout(ctx, 110*time.Second)
		err = app.Scheduler.Run(runCtx, *kind, time.Now().UTC())
		end()
		if err != nil && !(*loop) {
			log.Fatal("worker failed; inspect operational records")
		}
		if !*loop {
			return
		}
		if err != nil && ctx.Err() == nil {
			log.Print("worker iteration failed; durable retry retained")
		}
		timer := time.NewTimer(30 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
