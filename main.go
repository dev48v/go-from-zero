// STEP 1 — A tiny HTTP server.
//
// Goal of this commit: prove the toolchain works end-to-end (build, run,
// curl) before we add ANY feature. Every later step stacks on top of this
// one without rewriting it.
//
// Why net/http and not a framework (gin, echo, fiber)?
//   - Stdlib `net/http` is production-grade. Heroku, Caddy, Kubernetes
//     control planes — all use it directly.
//   - Zero deps means `go.sum` stays empty until we genuinely need a lib.
//   - The router we use later (ServeMux) gained method-aware patterns in
//     Go 1.22, so for a CRUD-shaped app we no longer need a third party.
package main

import (
	"log/slog" // stdlib structured logger (Go 1.21+) — JSON-friendly
	"net/http"
	"os"
)

func main() {
	// `slog` writes structured key/value logs. Render/Fly/Railway parse
	// these as JSON automatically when we switch the handler later.
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	mux := http.NewServeMux()

	// One route for now: GET / → "ok". Health-check shaped on purpose so
	// platform load balancers can poke it without a special endpoint.
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok — go-from-zero day 24\n"))
	})

	// PORT is set by every PaaS (Render, Fly, Railway, Heroku). Default to
	// 8080 locally so `docker run -p 8080:8080` and `go run .` both work.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	log.Info("server starting", "addr", addr)
	// `ListenAndServe` blocks. If it returns, something went wrong — log
	// and exit non-zero so the supervisor (Docker, systemd) restarts us.
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}
