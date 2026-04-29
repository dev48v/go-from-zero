# STEP 2 — Multi-stage Dockerfile
#
# Why multi-stage? A Go program needs the compiler+stdlib (~400 MB) to
# build, but the resulting binary is fully static — at runtime we don't
# need Go itself, libc, or even a shell. We split into two stages:
#
#   1. builder: pulls modules, compiles a static binary
#   2. runtime: copies that binary into a near-empty image (~12 MB)
#
# The runtime image has no package manager, no shell, no SSH, no Python.
# Smaller surface = fewer CVEs, faster cold-starts on Render/Fly.

# ---- Stage 1: builder ----------------------------------------------
# Pin a specific Go minor + alpine to get reproducible builds. Using
# `latest` here would silently change behaviour when Go ships a new
# release. Alpine keeps the builder small (~330 MB vs ~830 MB for
# debian-slim), which speeds CI cache pulls.
FROM golang:1.23-alpine AS builder

# git is needed if go.mod ever pulls a private/Git-hosted module.
# ca-certificates lets `go mod download` validate TLS to proxy.golang.org.
RUN apk add --no-cache git ca-certificates

WORKDIR /src

# Copy go.mod / go.sum FIRST so Docker can cache the module download
# layer. As long as deps don't change, `go mod download` re-uses the
# cache even if main.go changes — saves ~10 s per rebuild.
COPY go.mod ./
# go.sum may not exist on the very first build (no deps). The shell
# wildcard makes the COPY a no-op rather than an error.
COPY go.sum* ./
RUN go mod download

# Now copy the actual source. Anything outside the COPY (.git, README,
# etc) stays out of the image — kept lean by .dockerignore.
COPY . .

# Compile a fully static binary:
#   CGO_ENABLED=0   → don't link against libc, so the binary runs on
#                     `scratch` / `alpine` / `distroless` interchangeably
#   -trimpath       → strips local paths from the binary, makes builds
#                     reproducible across machines
#   -ldflags "-s -w"→ drops debug + DWARF tables, ~30% smaller binary
#   -o /out/server  → fixed output path so the next stage knows where
#                     to copy from
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server .

# ---- Stage 2: runtime ----------------------------------------------
# Alpine 3.20 gives us /bin/sh + a CA bundle for HTTPS calls to the
# GitHub API. `scratch` would be even smaller but then `apk` /
# `ca-certificates` aren't available, and Render's healthcheck console
# loses `wget`. Alpine is the practical sweet spot.
FROM alpine:3.20

# tzdata so log timestamps render in the right zone if TZ=Asia/Kolkata.
# ca-certificates so HTTPS to api.github.com works (no roots in alpine
# base image by default).
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S app && adduser -S app -G app

WORKDIR /app
COPY --from=builder /out/server /app/server

# Drop root. Even if a future code path were exploitable, the process
# can't write to /etc, install packages, or read other users' files.
USER app

# Document the port. Render reads $PORT and ignores EXPOSE, but it still
# helps `docker run` users and IDEs auto-detect.
EXPOSE 8080

# Use exec form so SIGTERM from Docker / Render reaches the Go process
# directly (instead of going to /bin/sh). This lets us shut down
# gracefully later if we add a context-aware http.Server.
ENTRYPOINT ["/app/server"]
