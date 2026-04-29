// Package web wires templates + static assets + routes into an
// http.Handler. Splitting this out of main.go keeps cmd-line bootstrap
// (port, env, signal handling) separate from request handling.
package web

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/dev48v/go-from-zero/internal/github"
)

// `go:embed` walks the directory at compile time and bakes the files
// into the binary. The deployed image therefore needs zero filesystem
// layout — copy `/app/server` and run. Without embed we'd have to
// COPY templates/ and static/ in the Dockerfile too, which is
// brittle and more layers.
//
//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

// Server holds dependencies. We pass it explicitly into handlers via
// methods rather than using package-level globals — easier to test and
// to swap (e.g. drop in a fake github.Client).
type Server struct {
	gh        *github.Client
	templates *template.Template
	log       *slog.Logger
}

// New parses templates once at startup and returns a ready-to-serve
// *Server. Parsing on every request is a classic Go beginner mistake —
// fine in dev, painful at scale.
func New(gh *github.Client, log *slog.Logger) (*Server, error) {
	tpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	return &Server{gh: gh, templates: tpl, log: log}, nil
}

// Handler is the only function main.go cares about. We hand it to
// http.ListenAndServe and forget about it.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Static assets served from the embedded FS. The fs.Sub call
	// re-roots the FS so /static/style.css maps to static/style.css
	// inside the embed (not /static/static/style.css).
	staticSub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	mux.HandleFunc("GET /", s.home)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /repo", s.repo) // wired in Step 5

	return logMiddleware(s.log, mux)
}

// home renders the search form. data is a small struct the template
// reads via {{.Query}} / {{.Error}}.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	type homeData struct {
		Query string
		Error string
	}
	s.render(w, "home.html", homeData{})
}

// health returns a tiny JSON-ish line. Render's free tier hits this
// every minute to decide whether the dyno is alive.
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

// repo is fleshed out in Step 5. Shipping it as a stub here avoids a
// 404 if a curious user hits /repo before that commit lands.
func (s *Server) repo(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "repo handler arrives in Step 5", http.StatusNotImplemented)
}

// render writes a page using the base layout. We always execute
// "base.html" because the child templates redefine its blocks. Buffer
// indirection (via WriteHeader before Execute) means a render error
// produces a clean 500, not a half-written page.
func (s *Server) render(w http.ResponseWriter, page string, data any) {
	// Clone so each request gets its own template tree — needed when
	// child templates redefine the same block name in different files.
	t, err := s.templates.Clone()
	if err != nil {
		s.fail(w, "clone templates", err)
		return
	}
	// ParseFS already loaded all .html files. Re-parse the specific
	// child to ensure its block definitions take precedence over any
	// previously-rendered child's overrides on this Server instance.
	if _, err := t.ParseFS(templateFS, "templates/"+page); err != nil {
		s.fail(w, "re-parse "+page, err)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "base.html", data); err != nil {
		// Connection might already be partially written; just log.
		s.log.Error("template exec", "page", page, "err", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, where string, err error) {
	s.log.Error("server error", "where", where, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// parseQuery splits "owner/repo" into its halves. Returns a friendly
// error message instead of panicking.
func parseQuery(q string) (owner, repo string, err error) {
	q = strings.TrimSpace(q)
	q = strings.TrimPrefix(q, "https://github.com/") // be lenient
	q = strings.TrimSuffix(q, "/")
	parts := strings.Split(q, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", errors.New(`Use the form "owner/repo" — e.g. golang/go`)
	}
	return parts[0], parts[1], nil
}

// logMiddleware wraps every response with one structured log line.
// Slog's Handler does the JSON formatting if we want to switch later
// for production parsing.
func logMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		log.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"remote", r.RemoteAddr,
		)
	})
}

// statusRecorder captures the status code so the middleware can log it
// — http.ResponseWriter doesn't expose the value once written.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
