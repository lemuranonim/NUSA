package main

import (
	"log"
	"nusa/api/internal/platform/runtime"
)

func main() {
	if err := runtime.Serve(true); err != nil {
		log.Fatal(err)
	}
}
