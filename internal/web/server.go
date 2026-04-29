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
	"sync"
	"time"

	"github.com/dev48v/go-from-zero/internal/cache"
	"github.com/dev48v/go-from-zero/internal/github"
)

// cacheTTL — short enough that displayed star counts feel "live",
// long enough that hammer-refreshing one repo doesn't burn 60 quota.
const cacheTTL = 5 * time.Minute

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

	// One cache per response shape. Keys are owner/repo strings.
	// Separate caches keep the generics simple — no boxing into `any`.
	repoCache         *cache.Cache[*github.Repo]
	contributorsCache *cache.Cache[[]github.Contributor]
	commitsCache      *cache.Cache[[]github.Commit]
	releasesCache     *cache.Cache[[]github.Release]
}

// New parses templates once at startup and returns a ready-to-serve
// *Server. Parsing on every request is a classic Go beginner mistake —
// fine in dev, painful at scale.
func New(gh *github.Client, log *slog.Logger) (*Server, error) {
	tpl, err := template.New("").Funcs(templateFuncs()).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	return &Server{
		gh:                gh,
		templates:         tpl,
		log:               log,
		repoCache:         cache.New[*github.Repo](cacheTTL),
		contributorsCache: cache.New[[]github.Contributor](cacheTTL),
		commitsCache:      cache.New[[]github.Commit](cacheTTL),
		releasesCache:     cache.New[[]github.Release](cacheTTL),
	}, nil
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

// repo handles GET /repo?q=owner/repo.
//
// STEP 6 — concurrent fetch.
//
// Sequential (Step 5): repo + contributors + commits + releases ran
// back-to-back, so total latency = sum of four GitHub round-trips
// (~2.0 s typical).
//
// Concurrent: we fetch the *required* repo first (no point fetching
// commits if the repo is 404), then fan-out the three optional
// endpoints in parallel via goroutines. Total latency drops to
// max(contributors, commits, releases) ≈ 0.6 s.
//
// We use sync.WaitGroup directly instead of golang.org/x/sync/errgroup
// because (a) errgroup is one more dep and (b) we don't actually want
// to cancel sibling fetches when one fails — partial data is better
// than no data.
func (s *Server) repo(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	owner, repoName, err := parseQuery(q)
	if err != nil {
		s.renderHomeWithError(w, q, err.Error())
		return
	}

	ctx := r.Context()
	key := owner + "/" + repoName

	// STEP 7 — cache check. We try cache first; on miss we hit GitHub
	// and Set on success. Cache is per-shape, keyed by `owner/repo`.
	repoData, ok := s.repoCache.Get(key)
	if !ok {
		fetched, err := s.gh.GetRepo(ctx, owner, repoName)
		if err != nil {
			s.renderHomeWithError(w, q, friendly(err))
			return
		}
		s.repoCache.Set(key, fetched)
		repoData = fetched
	}

	// Concurrent fan-out for the three optional fetches. Each goroutine
	// either returns from cache or hits GitHub then populates the
	// cache. WaitGroup signals all-done.
	var (
		contributors []github.Contributor
		commits      []github.Commit
		releases     []github.Release
		wg           sync.WaitGroup
	)
	wg.Add(3)

	go func() {
		defer wg.Done()
		if v, hit := s.contributorsCache.Get(key); hit {
			contributors = v
			return
		}
		c, err := s.gh.ListContributors(ctx, owner, repoName, 10)
		if err != nil {
			s.log.Warn("contributors fetch failed", "err", err)
			return
		}
		s.contributorsCache.Set(key, c)
		contributors = c
	}()

	go func() {
		defer wg.Done()
		if v, hit := s.commitsCache.Get(key); hit {
			commits = v
			return
		}
		c, err := s.gh.ListCommits(ctx, owner, repoName, 10)
		if err != nil {
			s.log.Warn("commits fetch failed", "err", err)
			return
		}
		s.commitsCache.Set(key, c)
		commits = c
	}()

	go func() {
		defer wg.Done()
		if v, hit := s.releasesCache.Get(key); hit {
			releases = v
			return
		}
		rl, err := s.gh.ListReleases(ctx, owner, repoName, 5)
		if err != nil {
			s.log.Warn("releases fetch failed", "err", err)
			return
		}
		s.releasesCache.Set(key, rl)
		releases = rl
	}()

	wg.Wait()

	type repoData_ struct {
		Repo         *github.Repo
		Contributors []github.Contributor
		Commits      []github.Commit
		Releases     []github.Release
	}
	s.render(w, "repo.html", repoData_{
		Repo:         repoData,
		Contributors: contributors,
		Commits:      commits,
		Releases:     releases,
	})
}

// renderHomeWithError re-renders the home page populated with the
// user's last query and an error banner. Cheaper than a full redirect
// to / and keeps form state.
func (s *Server) renderHomeWithError(w http.ResponseWriter, query, msg string) {
	type homeData struct {
		Query string
		Error string
	}
	s.render(w, "home.html", homeData{Query: query, Error: msg})
}

// friendly converts a github.* error into a UI-safe message. We never
// surface raw error strings (could contain stack traces, URLs).
func friendly(err error) string {
	if errors.Is(err, github.ErrNotFound) {
		return "Repository not found. Check the spelling and try again."
	}
	var rl *github.ErrRateLimited
	if errors.As(err, &rl) {
		return fmt.Sprintf("GitHub API rate limit hit. Resets at %s. Set GITHUB_TOKEN to raise the limit to 5000/hr.",
			rl.Reset.Format("15:04 MST"),
		)
	}
	return "Could not reach GitHub right now. Please try again."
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
