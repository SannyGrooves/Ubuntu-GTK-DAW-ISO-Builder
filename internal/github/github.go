// Package github is the repository search client (section 6, S13–S15): the required headers,
// an API-version fallback, a result cache, rate-limit handling (403/429 with Retry-After and
// x-ratelimit-reset, S14) and an optional token from the OS keyring (S26). The token is never
// logged or written anywhere else (rule 8).
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"isobuilder/internal/netretry"
)

// APIVersions are tried in order; the first is the version the brief names. A 400 that names
// the version header moves to the next (S13: "the newest version the docs list").
var APIVersions = []string{"2026-03-10", "2022-11-28"}

// Repo is one search result, marked "github" in the UI.
type Repo struct {
	FullName      string    `json:"fullName"`
	Description   string    `json:"description"`
	Stars         int       `json:"stars"`
	Licence       string    `json:"licence"` // SPDX id, "" when none
	PushedAt      time.Time `json:"pushedAt"`
	SizeKB        int64     `json:"sizeKB"`
	Archived      bool      `json:"archived"`
	DefaultBranch string    `json:"defaultBranch"`
	HTMLURL       string    `json:"htmlUrl"`
}

// Client talks to api.github.com.
type Client struct {
	HTTP    *http.Client
	BaseURL string                 // default https://api.github.com
	Token   func() (string, error) // optional; nil or "" means unauthenticated
	Retry   netretry.Policy
	Now     func() time.Time

	mu      sync.Mutex
	cache   map[string]cached
	version int
}

type cached struct {
	at    time.Time
	repos []Repo
}

// CacheTTL keeps search results for repeated queries while typing.
const CacheTTL = 10 * time.Minute

// RateLimitError is returned when GitHub refuses with a rate limit after the retries.
type RateLimitError struct {
	Reset time.Time
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("GitHub rate limit reached; try again after %s, or add a personal access token", e.Reset.Local().Format("15:04"))
}

func (c *Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.github.com"
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) do(ctx context.Context, rawURL string, accept string) (*http.Response, error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	var resp *http.Response
	pol := c.Retry
	if pol.Attempts == 0 {
		pol = netretry.Default()
	}
	var tok string
	if c.Token != nil {
		if t, err := c.Token(); err == nil {
			tok = t
		}
	}
	err := pol.Do(ctx, func(int) error {
		c.mu.Lock()
		v := APIVersions[c.version]
		c.mu.Unlock()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("X-GitHub-Api-Version", v)
		req.Header.Set("User-Agent", "isobuilder")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		r, err := hc.Do(req)
		if err != nil {
			return &netretry.RetryableError{Err: err}
		}
		switch {
		case r.StatusCode == http.StatusBadRequest && c.version+1 < len(APIVersions):
			b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
			r.Body.Close()
			if strings.Contains(strings.ToLower(string(b)), "version") {
				c.mu.Lock()
				c.version++
				c.mu.Unlock()
				return &netretry.RetryableError{Err: errors.New("API version not accepted"), After: time.Millisecond}
			}
			return fmt.Errorf("GitHub: 400 %s", Redact(strings.TrimSpace(string(b)), tok))
		case r.StatusCode == http.StatusTooManyRequests || (r.StatusCode == http.StatusForbidden && r.Header.Get("X-Ratelimit-Remaining") == "0"):
			r.Body.Close()
			wait, reset := c.rateWait(r)
			if wait > 2*time.Minute {
				return &RateLimitError{Reset: reset}
			}
			return &netretry.RetryableError{Err: &RateLimitError{Reset: reset}, After: wait}
		case r.StatusCode >= 500:
			r.Body.Close()
			return &netretry.RetryableError{Err: fmt.Errorf("GitHub: %s", r.Status)}
		case r.StatusCode >= 400:
			b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
			r.Body.Close()
			return fmt.Errorf("GitHub: %s %s", r.Status, Redact(strings.TrimSpace(string(b)), tok))
		}
		resp = r
		return nil
	})
	return resp, err
}

// tokenRe matches GitHub token formats (classic, fine-grained, OAuth, app) and bearer headers.
var tokenRe = regexp.MustCompile(`(?i)(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|bearer\s+[A-Za-z0-9._~+/=-]{8,})`)

// Redact removes tok and anything shaped like a GitHub token from s (rule 8).
func Redact(s, tok string) string {
	if tok != "" {
		s = strings.ReplaceAll(s, tok, "[redacted]")
	}
	return tokenRe.ReplaceAllString(s, "[redacted]")
}

// rateWait reads Retry-After (seconds) or x-ratelimit-reset (epoch seconds), S14.
func (c *Client) rateWait(r *http.Response) (time.Duration, time.Time) {
	if s := r.Header.Get("Retry-After"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			d := time.Duration(n) * time.Second
			return d, c.now().Add(d)
		}
	}
	if s := r.Header.Get("X-Ratelimit-Reset"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			t := time.Unix(n, 0)
			d := t.Sub(c.now())
			if d < 0 {
				d = 0
			}
			return d + time.Second, t
		}
	}
	return time.Minute, c.now().Add(time.Minute)
}

// Search runs GET /search/repositories (S13).
func (c *Client) Search(ctx context.Context, q string) ([]Repo, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]cached{}
	}
	if e, ok := c.cache[q]; ok && c.now().Sub(e.at) < CacheTTL {
		c.mu.Unlock()
		return e.repos, nil
	}
	c.mu.Unlock()
	u := c.base() + "/search/repositories?per_page=30&q=" + url.QueryEscape(q)
	resp, err := c.do(ctx, u, "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Items []struct {
			FullName      string    `json:"full_name"`
			Description   string    `json:"description"`
			Stars         int       `json:"stargazers_count"`
			PushedAt      time.Time `json:"pushed_at"`
			Size          int64     `json:"size"`
			Archived      bool      `json:"archived"`
			DefaultBranch string    `json:"default_branch"`
			HTMLURL       string    `json:"html_url"`
			License       *struct {
				SPDX string `json:"spdx_id"`
			} `json:"license"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body); err != nil {
		return nil, err
	}
	var out []Repo
	for _, it := range body.Items {
		r := Repo{FullName: it.FullName, Description: it.Description, Stars: it.Stars, PushedAt: it.PushedAt, SizeKB: it.Size,
			Archived: it.Archived, DefaultBranch: it.DefaultBranch, HTMLURL: it.HTMLURL}
		if it.License != nil && it.License.SPDX != "NOASSERTION" {
			r.Licence = it.License.SPDX
		}
		out = append(out, r)
	}
	c.mu.Lock()
	c.cache[q] = cached{at: c.now(), repos: out}
	c.mu.Unlock()
	return out, nil
}

// HeadCommit returns the current commit SHA of the default branch, which the project records
// when the user selects a repo (section 6).
func (c *Client) HeadCommit(ctx context.Context, repo, branch string) (string, error) {
	u := c.base() + "/repos/" + repo + "/commits/" + url.PathEscape(branch)
	resp, err := c.do(ctx, u, "application/vnd.github.sha")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(string(b))
	if len(sha) != 40 {
		return "", fmt.Errorf("unexpected commit id %q", sha)
	}
	return sha, nil
}

// Zipball opens the zip archive of repo at sha (S15). The caller closes the body.
func (c *Client) Zipball(ctx context.Context, repo, sha string) (io.ReadCloser, error) {
	resp, err := c.do(ctx, c.base()+"/repos/"+repo+"/zipball/"+sha, "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}
