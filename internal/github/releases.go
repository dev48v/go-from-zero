package github

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// Release is a slim view of /repos/{o}/{r}/releases. Some repos have
// thousands of tags but few releases — releases are the curated ones
// (with notes), so they make a more interesting UI than raw tags.
type Release struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	HTMLURL     string    `json:"html_url"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

// ListReleases fetches up to N latest releases. Repos with no releases
// (e.g. application repos that don't publish artifacts) will return an
// empty slice — handled gracefully in the template with `{{if}}`.
func (c *Client) ListReleases(ctx context.Context, owner, repo string, limit int) ([]Release, error) {
	if limit <= 0 || limit > 100 {
		limit = 5
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=%d",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), limit,
	)
	var out []Release
	if err := c.doJSON(ctx, endpoint, &out); err != nil {
		return nil, err
	}
	// `Name` can be empty — GitHub falls back to TagName in the UI.
	// Mirror that here so the template doesn't have to.
	for i := range out {
		if out[i].Name == "" {
			out[i].Name = out[i].TagName
		}
	}
	return out, nil
}
