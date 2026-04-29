package github

import (
	"context"
	"fmt"
	"net/url"
)

// Contributor is one row from /repos/{o}/{r}/contributors. We pull only
// the fields the UI actually shows.
type Contributor struct {
	Login         string `json:"login"`
	HTMLURL       string `json:"html_url"`
	AvatarURL     string `json:"avatar_url"`
	Contributions int    `json:"contributions"`
}

// ListContributors fetches up to `perPage` (max 100) top contributors
// in commit-count order. GitHub paginates by default at 30 — we ask for
// 10 because the UI grid fits 10 cleanly, and it's one less round-trip
// than fetching 30 and slicing.
func (c *Client) ListContributors(ctx context.Context, owner, repo string, perPage int) ([]Contributor, error) {
	if perPage <= 0 || perPage > 100 {
		perPage = 10
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/contributors?per_page=%d&anon=false",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), perPage,
	)
	var out []Contributor
	if err := c.doJSON(ctx, endpoint, &out); err != nil {
		return nil, err
	}
	return out, nil
}
