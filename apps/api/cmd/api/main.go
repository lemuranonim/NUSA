package main

import (
	"log"
	"nusa/api/internal/platform/runtime"
)

func main() {
	if err := runtime.Serve(false); err != nil {
		log.Fatal(err)
	}
}
