# go-from-zero — GitHub Repo Stats Dashboard

> Day 24 of the **TechFromZero** series — a new technology, every day,
> from scratch, with detailed comments on every line.

A small Go web app that takes any public GitHub repo (`owner/repo`) and
shows its stars, forks, language, top contributors, recent commits and
releases. Built with **only the Go standard library** — no router, no
template engine, no cache library, no GitHub SDK.

🌐 **Live demo:** https://go-from-zero.onrender.com
📦 **Image size:** ~14 MB (multi-stage build, distroless-style alpine)
⏱  **Cold start:** under 100 ms once the container is warm

---

## Quick start

```bash
git clone https://github.com/dev48v/go-from-zero.git
cd go-from-zero
docker compose up --build
# open http://localhost:8080
```

That's it. No host Go install required — the multi-stage `Dockerfile`
compiles inside `golang:1.23-alpine` and copies the static binary into
`alpine:3.20` for runtime.

> **Optional:** set `GITHUB_TOKEN` in a `.env` file (or via
> `docker compose run -e GITHUB_TOKEN=…`) to raise the GitHub API rate
> limit from **60/hr** (anonymous) to **5000/hr**. The app works
> without one.

---

## What you'll learn (step by step)

Every commit on `main` adds exactly one concept. Read the log top-down
and you have a 30-minute Go tutorial that ends with a deployable web
app.

| Step | Commit | Concept |
|------|--------|---------|
| 1 | `Step 1: scaffold Go module + minimal HTTP server` | `go.mod`, `net/http`, `slog`, `os.Getenv("PORT")` |
| 2 | `Step 2: multi-stage Dockerfile + docker-compose` | `CGO_ENABLED=0`, `-ldflags "-s -w"`, alpine runtime, non-root user |
| 3 | `Step 3: GitHub API client + Repo type` | `context.Context`, struct tags, sentinel errors, rate-limit handling |
| 4 | `Step 4: html/template base layout, home page…` | `html/template` blocks, `embed.FS`, `http.FileServer`, middleware |
| 5 | `Step 5: /repo route + stats page (sequential fetch)` | template funcs, query parsing, multi-endpoint composition |
| 6 | `Step 6: fan-out concurrent GitHub fetches…` | goroutines, `sync.WaitGroup`, partial-failure UX |
| 7 | `Step 7: in-memory generic TTL cache…` | Go generics, `sync.RWMutex`, TTL eviction without a janitor |
| 8 | `Step 8: README + Render deploy config` | `render.yaml`, free-tier deploy, healthcheck endpoint |

```bash
git log --oneline
```

---

## Architecture

```
            ┌──────────────────┐
   browser  │  HTML form       │
   ─────────►  GET /repo?q=…   │
            └────────┬─────────┘
                     │
               net/http ServeMux (Go 1.22+ method patterns)
                     │
            ┌────────▼─────────┐
            │  web.Server      │  parseQuery → cache lookup
            └────────┬─────────┘
                     │ miss
       ┌─────────────┼─────────────┐ ── concurrent (goroutines)
       │             │             │
       ▼             ▼             ▼
  /contributors  /commits     /releases
       └────────────┬────────────┘
                    │
              wg.Wait() ── render template ── HTTP response
```

- **Required call:** `GetRepo` runs first; a 404 short-circuits the
  three optional fan-out calls.
- **Optional calls:** contributors / commits / releases run in parallel.
  Any single failure logs a warning but the page still renders with the
  partial data we have.
- **Cache:** generic `Cache[V]` (one per shape) keyed by `owner/repo`.
  TTL is 5 minutes — enough that a hammer-refresh on the home page
  doesn't burn the rate limit, short enough that star counts feel live.

---

## Project layout

```
.
├── main.go                          # config + bootstrap (40 lines)
├── go.mod                           # module declaration, no deps
├── Dockerfile                       # multi-stage build
├── docker-compose.yml               # `docker compose up`
├── render.yaml                      # Blueprint for Render free tier
└── internal/
    ├── github/                      # tiny GitHub REST wrapper
    │   ├── client.go                # base HTTP client + Repo
    │   ├── contributors.go
    │   ├── commits.go
    │   └── releases.go
    ├── cache/
    │   └── cache.go                 # generic Cache[V] with TTL
    └── web/
        ├── server.go                # routes, handlers, middleware
        ├── funcs.go                 # template helpers (num, age, …)
        ├── templates/               # base.html, home.html, repo.html
        └── static/style.css         # indigo theme, no framework
```

The `internal/` directory is a Go convention — packages under
`internal/` can only be imported by code in the same module, so we
get a hard guarantee that nobody downstream couples to our internals.

---

## Why no third-party libraries?

Goal of the *FromZero* series is to make every line readable. Pulling
in `gin`, `echo`, `chi`, `go-github`, or `go-cache` would hide the
interesting bits — exactly the bits you should read once in your life.

Stdlib gives us:

- routing (`http.ServeMux` with method patterns since Go 1.22)
- HTML templating with auto-XSS-escape (`html/template`)
- structured logging (`log/slog`, Go 1.21)
- file embedding (`embed.FS`, Go 1.16)
- generics (`Cache[V]`, Go 1.18)
- HTTP server with timeouts (`http.Server`)

Total external deps: **zero**.

---

## Endpoints

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/` | Search form |
| `GET` | `/repo?q=owner/repo` | Stats page |
| `GET` | `/healthz` | Liveness probe (used by Render) |
| `GET` | `/static/*` | Embedded CSS |

---

## Deploy to Render (free)

1. Push this repo to GitHub.
2. In Render, **New → Blueprint** → pick the repo.
3. Render reads `render.yaml`, builds the Docker image, exposes the URL.
4. Set `GITHUB_TOKEN` in **Environment → Secret** if you want 5000 req/hr.

The free tier sleeps after 15 min idle, so the very first request
after a quiet period takes ~50 s while the container spins up. Every
subsequent request is fast (~80 ms response, 5-min cache).

---

## Local dev with hot reload

The image is small enough that `docker compose up --build` rebuilds in
~5 s on a warm cache. For tighter iteration, install Go 1.23 locally
and run:

```bash
go run .
```

The `embed.FS` directives use the *file path on disk* during dev too,
so editing templates or CSS doesn't even need a rebuild — just a
browser refresh.

---

## License

MIT — copy, fork, learn, ship.
