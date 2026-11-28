package main

import (
	"context"
	"log"
	"nusa/api/internal/platform/runtime"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	app, err := runtime.Open(ctx, runtime.Environment(), true)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Repo.Close()
	log.Print("Migrations and idempotent seed verified; existing world retained")
}
