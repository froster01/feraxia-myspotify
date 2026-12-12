package main

import (
	"io"
	"log"
	"os"
	"vinyl/internal/app"
)

func main() {
	// Upstream diagnostics may include provider responses.
	log.SetOutput(io.Discard)
	if len(os.Args) != 2 || app.RunEngine(os.Args[1]) != nil {
		os.Exit(1)
	}
}
