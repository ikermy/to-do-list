package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"joon/internal/app"
	"joon/internal/platform/config"
	"joon/internal/platform/lifecycle"
	"joon/internal/platform/logging"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe the local /healthz endpoint and exit")
	flag.Parse()

	if *healthcheck {
		if err := runHealthcheck(); err != nil {
			fmt.Fprintln(os.Stderr, "healthcheck:", err)
			os.Exit(1)
		}
		return
	}

	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

// runHealthcheck is used as the container HEALTHCHECK command. Distroless images
// have no shell/curl, so the binary probes itself.
func runHealthcheck() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.New(cfg)

	ctx, stop := lifecycle.NotifyContext(context.Background())
	defer stop()

	return app.Run(ctx, cfg, logger)
}
