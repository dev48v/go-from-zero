package github

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// Commit is a flattened slice of /repos/{o}/{r}/commits. The real
// payload nests author info three levels deep — flattening it here
// makes templates simpler and decouples the view from API shape.
type Commit struct {
	SHA        string    `json:"sha"`
	HTMLURL    string    `json:"html_url"`
	Message    string    `json:"-"` // populated from .commit.message below
	AuthorName string    `json:"-"` // populated from .commit.author.name
	Date       time.Time `json:"-"` // populated from .commit.author.date
}

// rawCommit mirrors the actual JSON tree. We unmarshal into this then
// copy into Commit so the public type stays clean.
type rawCommit struct {
	SHA     string `json:"sha"`
	HTMLURL string `json:"html_url"`
	Commit  struct {
		Message string `json:"message"`
		Author  struct {
			Name string    `json:"name"`
			Date time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

// ListCommits returns the most recent N commits on the default branch.
// `per_page` is GitHub's name; we surface it as `limit` for clarity.
func (c *Client) ListCommits(ctx context.Context, owner, repo string, limit int) ([]Commit, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/commits?per_page=%d",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), limit,
	)

	var raw []rawCommit
	if err := c.doJSON(ctx, endpoint, &raw); err != nil {
		return nil, err
	}

	out := make([]Commit, len(raw))
	for i, rc := range raw {
		out[i] = Commit{
			SHA:        rc.SHA,
			HTMLURL:    rc.HTMLURL,
			Message:    rc.Commit.Message,
			AuthorName: rc.Commit.Author.Name,
			Date:       rc.Commit.Author.Date,
		}
	}
	return out, nil
}
