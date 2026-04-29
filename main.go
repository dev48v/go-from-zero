// STEP 4 — Compose the GitHub client + web server.
//
// main.go now does three things and nothing else:
//   1. read config from env
//   2. construct dependencies (logger, github client, web.Server)
//   3. start the HTTP server
//
// Anything more (handlers, templates) lives under internal/. Keeping
// main thin makes it trivial to swap out — e.g. add a CLI subcommand,
// or run as an AWS Lambda handler.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/dev48v/go-from-zero/internal/github"
	"github.com/dev48v/go-from-zero/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// GITHUB_TOKEN is optional. Anonymous calls give us 60 req/hr,
	// which is enough to demo the app. Token raises that to 5000/hr.
	gh := github.New(os.Getenv("GITHUB_TOKEN"))

	srv, err := web.New(gh, log)
	if err != nil {
		log.Error("init web server", "err", err)
		os.Exit(1)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	// Build an http.Server explicitly so we can set sane timeouts.
	// Defaults are zero (no timeout), which lets a slow client tie up
	// a connection forever — a small but real DoS vector.
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second, // GitHub upstream calls take a few seconds
		IdleTimeout:       60 * time.Second,
	}

	log.Info("server starting", "addr", addr)
	if err := httpServer.ListenAndServe(); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}
