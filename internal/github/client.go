// Package github is a tiny, hand-rolled wrapper around the public GitHub
// REST API. We deliberately avoid `google/go-github` so beginners can see
// every byte: how an HTTP client is built, how a token header is set,
// how JSON decodes onto a struct, and how rate-limit headers surface as
// real errors.
//
// API docs:  https://docs.github.com/en/rest
// All endpoints used here are public — no authentication required for
// public repos. Anonymous calls are limited to 60 requests per hour per
// IP. Setting GITHUB_TOKEN raises that to 5000/hr.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// baseURL is the only place the GitHub host appears. Tests can swap it
// out by constructing a Client with a different baseURL field — useful
// for pointing at a httptest.Server stand-in.
const baseURL = "https://api.github.com"

// Client is an HTTP wrapper for github.com. Zero-value not safe — always
// build via New() so we get a properly-configured *http.Client with
// timeouts (default has none, which means a slow GitHub can hang the
// whole web server).
type Client struct {
	httpClient *http.Client
	baseURL    string
	token      string // empty string = anonymous (60 req/hr)
	userAgent  string // GitHub requires a non-empty User-Agent
}

// New constructs a Client. token may be empty.
func New(token string) *Client {
	return &Client{
		httpClient: &http.Client{
			// 10 s is long enough for healthy GitHub responses (p99 ~1 s)
			// but short enough that a wedged connection doesn't pile up
			// goroutines waiting forever.
			Timeout: 10 * time.Second,
		},
		baseURL:   baseURL,
		token:     strings.TrimSpace(token),
		userAgent: "go-from-zero (https://github.com/dev48v/go-from-zero)",
	}
}

// ErrNotFound is returned when GitHub responds 404 — usually a typo in
// owner/repo. We expose it as a sentinel so handlers can map it to a
// 404 page instead of a generic 500.
var ErrNotFound = errors.New("github: repository not found")

// ErrRateLimited surfaces 403 responses where x-ratelimit-remaining=0.
// The Reset field tells the caller when to retry.
type ErrRateLimited struct {
	Reset time.Time
}

func (e *ErrRateLimited) Error() string {
	return fmt.Sprintf("github: rate limit exceeded, resets at %s", e.Reset.Format(time.RFC3339))
}

// Repo is a slice of fields we actually render. The full /repos response
// has 80+ fields; pulling only what we need keeps memory tight and
// makes the JSON tags self-documenting.
type Repo struct {
	FullName    string    `json:"full_name"`     // "owner/repo"
	Description string    `json:"description"`   // may be null/empty
	HTMLURL     string    `json:"html_url"`      // browser link
	Stars       int       `json:"stargazers_count"`
	Forks       int       `json:"forks_count"`
	Watchers    int       `json:"subscribers_count"` // GitHub renames `watchers` over time
	OpenIssues  int       `json:"open_issues_count"` // includes PRs (GitHub quirk)
	Language    string    `json:"language"`
	License     *struct { // pointer because some repos have null license
		Name string `json:"name"`
		SPDX string `json:"spdx_id"`
	} `json:"license"`
	Topics    []string  `json:"topics"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Size      int       `json:"size"` // KB
	Archived  bool      `json:"archived"`
	Fork      bool      `json:"fork"`
}

// GetRepo fetches /repos/{owner}/{repo}. Returns ErrNotFound for 404,
// *ErrRateLimited for hit rate-limits, error for everything else.
func (c *Client) GetRepo(ctx context.Context, owner, repo string) (*Repo, error) {
	// url.PathEscape protects against owners with weird characters and
	// against accidental ".." path traversal that could change the
	// endpoint. Always escape user input that lands in URLs.
	endpoint := fmt.Sprintf("%s/repos/%s/%s",
		c.baseURL,
		url.PathEscape(owner),
		url.PathEscape(repo),
	)

	var out Repo
	if err := c.doJSON(ctx, endpoint, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// doJSON performs a GET, decodes JSON into `out`, and centralises all
// the error mapping (404, 403 + rate-limited, network, non-2xx). All
// other endpoints reuse this — DRY for HTTP boilerplate.
func (c *Client) doJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}

	// GitHub recommends pinning the API version. Without this header
	// they're free to break us when they ship v4.
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", c.userAgent)
	if c.token != "" {
		// "Bearer" is the modern form. "token <pat>" still works but is
		// being deprecated in docs.
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// ctx cancellation lands here as `context.Canceled` —
		// fmt.Errorf wraps it so callers can errors.Is() against it.
		return fmt.Errorf("http: %w", err)
	}
	// Drain + close so the connection can be reused (HTTP keep-alive).
	// Forgetting this is a classic Go bug — connections leak under load.
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		// fall through to decode
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusForbidden:
		// 403 has two flavours: secondary rate limit AND auth failure.
		// The remaining-header is 0 only for primary rate limits.
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			resetUnix, _ := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
			return &ErrRateLimited{Reset: time.Unix(resetUnix, 0)}
		}
		return fmt.Errorf("github: forbidden (status 403)")
	default:
		return fmt.Errorf("github: unexpected status %d", resp.StatusCode)
	}

	// json.NewDecoder streams from the body — slightly less memory than
	// io.ReadAll + json.Unmarshal, and we don't need the raw bytes.
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}
