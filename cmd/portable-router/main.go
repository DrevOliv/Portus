package main

import (
	"context"
	"fmt"
	"os"

	"portable-router/internal/api"
)

func main() {
	if err := api.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
