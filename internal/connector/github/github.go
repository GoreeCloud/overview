// Package github reads the public repository list of one GitHub account.
// It sends GET requests to one fixed address, holds no credential, and so can
// neither see private repositories nor change anything.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

const (
	api      = "https://api.github.com"
	pageSize = 100
	maxPages = 10
	maxBody  = 4 << 20
)

var (
	account = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
	name    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

type Connector struct {
	owner  string
	base   string
	client *http.Client
	now    func() time.Time
}

func New(owner string) (*Connector, error) {
	if !account.MatchString(owner) {
		return nil, errors.New("not a valid GitHub account name")
	}
	return &Connector{owner: owner, base: api, now: time.Now, client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Connector) Describe() observation.Descriptor {
	return observation.Descriptor{
		ID: "github", Name: "GitHub",
		Scope:    "Public repository details for " + c.owner + ". No code, private repositories or sign-in.",
		Subject:  strings.ToLower(c.owner),
		LinkHost: "github.com",
		Kinds: []observation.Kind{{Name: "repository", Label: "Repositories", Metrics: []observation.Metric{
			{Name: "last-push", Label: "Last push", Type: observation.Time},
			{Name: "open-items", Label: "Open issues and pull requests", Type: observation.Count},
			{Name: "language", Label: "Main language", Type: observation.Text},
			{Name: "archived", Label: "Archived", Type: observation.Flag},
		}}},
		// GitHub allows 60 requests an hour without sign-in. Ten pages every
		// 15 minutes stays under that even for the largest accepted account.
		Every: 15 * time.Minute, StaleAfter: time.Hour, Timeout: 30 * time.Second,
	}
}

type repository struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Private    *bool      `json:"private"`
	Archived   bool       `json:"archived"`
	Language   string     `json:"language"`
	OpenIssues int64      `json:"open_issues_count"`
	PushedAt   *time.Time `json:"pushed_at"`
}

func (c *Connector) Collect(ctx context.Context) (observation.Batch, error) {
	var batch observation.Batch
	seen := map[int64]bool{}
	for page := 1; page <= maxPages; page++ {
		rows, err := c.page(ctx, page)
		if err != nil {
			return observation.Batch{}, err
		}
		for _, r := range rows {
			// A repository can move to the next page while the list is read.
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			if r.ID <= 0 || !name.MatchString(r.Name) || r.Private == nil || *r.Private {
				return observation.Batch{}, observation.ErrInvalid
			}
			e := observation.Entity{
				ID: "repository/" + strconv.FormatInt(r.ID, 10), Kind: "repository", Name: r.Name,
				// Built here rather than taken from the reply.
				Link: "https://github.com/" + c.owner + "/" + r.Name, ObservedAt: c.now().UTC(),
				Values: map[string]observation.Value{
					"open-items": observation.CountOf(r.OpenIssues),
					"archived":   observation.FlagOf(r.Archived),
				},
			}
			if r.PushedAt != nil {
				e.Values["last-push"] = observation.TimeOf(*r.PushedAt)
			}
			if r.Language != "" {
				e.Values["language"] = observation.TextOf(r.Language)
			}
			batch.Entities = append(batch.Entities, e)
		}
		if len(rows) < pageSize {
			return batch, nil
		}
	}
	batch.Partial = "Only the first " + strconv.Itoa(maxPages*pageSize) + " repositories were read."
	return batch, nil
}

func (c *Connector) page(ctx context.Context, page int) ([]repository, error) {
	query := url.Values{"type": {"owner"}, "sort": {"full_name"}, "per_page": {strconv.Itoa(pageSize)}, "page": {strconv.Itoa(page)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/users/"+c.owner+"/repos?"+query.Encode(), nil)
	if err != nil {
		return nil, observation.ErrUnavailable
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "GoreeCloud-Overview")
	res, err := c.client.Do(req)
	if err != nil {
		return nil, observation.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, c.failure(res)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, observation.ErrUnavailable
	}
	var rows []repository
	if len(body) > maxBody || json.Unmarshal(body, &rows) != nil || rows == nil || len(rows) > pageSize {
		return nil, observation.ErrInvalid
	}
	return rows, nil
}

func (c *Connector) failure(res *http.Response) error {
	limited := res.StatusCode == http.StatusTooManyRequests || res.Header.Get("Retry-After") != "" ||
		(res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0")
	if limited {
		retry := c.now().Add(time.Minute)
		if s, err := strconv.ParseInt(res.Header.Get("Retry-After"), 10, 32); err == nil && s > 0 {
			retry = c.now().Add(time.Duration(s) * time.Second)
		} else if at, err := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			retry = time.Unix(at, 0)
		}
		// A wrong or hostile header must not silence the source for days.
		if latest := c.now().Add(2 * time.Hour); retry.After(latest) {
			retry = latest
		}
		return observation.RateLimited{RetryAt: retry}
	}
	switch res.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return observation.ErrDenied
	}
	return observation.ErrUnavailable
}
