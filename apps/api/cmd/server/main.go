package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"nusa/api/internal/game"
	"nusa/api/internal/httpapi"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func main() {
	mode := env("NUSA_MODE", "development")
	data := env("NUSA_DATA_DIR", "../../.data")
	tickSeconds, err := strconv.ParseInt(env("TICK_SECONDS", "60"), 10, 64)
	if err != nil || tickSeconds < 10 {
		log.Fatal("TICK_SECONDS must be at least 10")
	}
	if mode == "production" && os.Getenv("DATABASE_URL") == "" {
		log.Fatal("production requires DATABASE_URL")
	}
	secret := os.Getenv("SESSION_SECRET")
	if secret == "" && mode == "development" {
		if err = os.MkdirAll(data, 0700); err != nil {
			log.Fatal(err)
		}
		path := filepath.Join(data, "session.key")
		b, readErr := os.ReadFile(path)
		if os.IsNotExist(readErr) {
			var random [32]byte
			if _, err = rand.Read(random[:]); err != nil {
				log.Fatal(err)
			}
			b = []byte(hex.EncodeToString(random[:]))
			if err = os.WriteFile(path, b, 0600); err != nil {
				log.Fatal(err)
			}
		} else if readErr != nil {
			log.Fatal(readErr)
		}
		secret = string(b)
	}
	listener, err := net.Listen("tcp", env("NUSA_LISTEN", "127.0.0.1:8080"))
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	seed := game.NewWorld(time.Now(), tickSeconds)
	var store game.Store
	if url := os.Getenv("DATABASE_URL"); url != "" {
		dbCtx, done := context.WithTimeout(ctx, 10*time.Second)
		pg, pgErr := game.NewPostgresStore(dbCtx, url, seed)
		done()
		if pgErr != nil {
			log.Fatal(pgErr)
		}
		defer pg.Close()
		store = pg
	} else {
		store, err = game.NewFileStore(filepath.Join(data, "world.json"), seed)
		if err != nil {
			log.Fatal(err)
		}
	}
	engine := &game.Engine{Store: store, TickSeconds: tickSeconds, Now: time.Now}
	handler, err := httpapi.New(engine, httpapi.Config{Mode: mode, Origin: env("APP_ORIGIN", "http://127.0.0.1:3000"), Secret: secret, SupabaseURL: os.Getenv("SUPABASE_URL"), SupabaseKey: os.Getenv("SUPABASE_PUBLISHABLE_KEY")})
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := engine.Tick(ctx); err != nil && ctx.Err() == nil {
					log.Printf("simulation failed: %T", err)
				}
			}
		}
	}()
	go func() {
		<-ctx.Done()
		shutdown, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("NUSA API http://%s · %s · day every %ds", listener.Addr(), mode, tickSeconds)
	if err = server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
