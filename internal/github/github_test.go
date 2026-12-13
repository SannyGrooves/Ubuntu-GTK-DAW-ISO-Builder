package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"isobuilder/internal/netretry"
)

const fakeToken = "ghp_TESTTOKEN0123456789abcdefABCDEF012345"

func fastRetry() netretry.Policy {
	return netretry.Policy{Attempts: 4, Base: time.Millisecond, Max: time.Millisecond, Budget: 5 * time.Minute,
		Sleep: func(context.Context, time.Duration) error { return nil }}
}

const searchBody = `{"total_count":2,"items":[
 {"full_name":"a/b","description":"x","stargazers_count":5,"pushed_at":"2026-11-01T00:00:00Z","size":100,"archived":false,"default_branch":"main","html_url":"https://github.com/a/b","license":{"spdx_id":"MIT"}},
 {"full_name":"c/d","description":"y","stargazers_count":1,"pushed_at":"2026-11-01T00:00:00Z","size":300000,"archived":true,"default_branch":"master","html_url":"https://github.com/c/d","license":{"spdx_id":"NOASSERTION"}}]}`

func TestSearchHeadersAndCache(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/search/repositories" || r.URL.Query().Get("q") != "drum machine" {
			t.Errorf("path %s q %q", r.URL.Path, r.URL.Query().Get("q"))
		}
		if r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" {
			t.Errorf("headers %v", r.Header)
		}
		if r.Header.Get("Authorization") != "Bearer "+fakeToken {
			t.Errorf("auth header missing")
		}
		io.WriteString(w, searchBody)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Retry: fastRetry(), Token: func() (string, error) { return fakeToken, nil }}
	rs, err := c.Search(context.Background(), "drum machine")
	if err != nil || len(rs) != 2 {
		t.Fatalf("%v %v", rs, err)
	}
	if rs[0].Licence != "MIT" || rs[1].Licence != "" || !rs[1].Archived || rs[1].SizeKB != 300000 {
		t.Fatalf("mapping %+v", rs)
	}
	if _, err := c.Search(context.Background(), "drum machine"); err != nil || calls != 1 {
		t.Fatalf("cache: calls=%d err=%v", calls, err)
	}
}

func TestVersionFallback(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.Header.Get("X-GitHub-Api-Version")
		seen = append(seen, v)
		if v == "2026-03-10" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"message":"Unsupported 'X-GitHub-Api-Version' header"}`)
			return
		}
		io.WriteString(w, searchBody)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Retry: fastRetry()}
	if _, err := c.Search(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(seen) != "[2026-03-10 2022-11-28]" {
		t.Fatalf("versions %v", seen)
	}
}

func TestRateLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		hdr    map[string]string
	}{
		{"429 retry-after", 429, map[string]string{"Retry-After": "3"}},
		{"403 reset", 403, map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": fmt.Sprint(time.Now().Add(10 * time.Second).Unix())}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var n int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if atomic.AddInt32(&n, 1) == 1 {
					for k, v := range tc.hdr {
						w.Header().Set(k, v)
					}
					w.WriteHeader(tc.status)
					return
				}
				io.WriteString(w, searchBody)
			}))
			defer srv.Close()
			var slept []time.Duration
			p := fastRetry()
			p.Sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
			c := &Client{BaseURL: srv.URL, Retry: p}
			if _, err := c.Search(context.Background(), "x"); err != nil {
				t.Fatal(err)
			}
			if len(slept) != 1 || slept[0] < 2*time.Second || slept[0] > 15*time.Second {
				t.Fatalf("waits %v", slept)
			}
		})
	}
	// A reset far away is not waited out: the user sees a clear error at once.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Ratelimit-Remaining", "0")
		w.Header().Set("X-Ratelimit-Reset", fmt.Sprint(time.Now().Add(time.Hour).Unix()))
		w.WriteHeader(403)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Retry: fastRetry()}
	_, err := c.Search(context.Background(), "x")
	var rl *RateLimitError
	if !errors.As(err, &rl) || !strings.Contains(err.Error(), "personal access token") {
		t.Fatalf("got %v", err)
	}
}

func TestServerErrorsRetried(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) < 3 {
			w.WriteHeader(502)
			return
		}
		io.WriteString(w, searchBody)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Retry: fastRetry()}
	if _, err := c.Search(context.Background(), "x"); err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	// Always failing: the error names the status after the attempts run out.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv2.Close()
	c2 := &Client{BaseURL: srv2.URL, Retry: fastRetry()}
	if _, err := c2.Search(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("got %v", err)
	}
}

func TestHeadCommitAndZipball(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/a/b/commits/main":
			if r.Header.Get("Accept") != "application/vnd.github.sha" {
				t.Errorf("accept %q", r.Header.Get("Accept"))
			}
			io.WriteString(w, sha)
		case "/repos/a/b/zipball/" + sha:
			io.WriteString(w, "PK-zip")
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Retry: fastRetry()}
	got, err := c.HeadCommit(context.Background(), "a/b", "main")
	if err != nil || got != sha {
		t.Fatalf("%q %v", got, err)
	}
	rc, err := c.Zipball(context.Background(), "a/b", sha)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "PK-zip" {
		t.Fatalf("%q", b)
	}
	if _, err := c.HeadCommit(context.Background(), "a/missing", "main"); err == nil {
		t.Fatal("404 not reported")
	}
}

// TestTokenNeverLogged checks rule 8: errors and the default logger never carry the token.
func TestTokenNeverLogged(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(old)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Echo the request headers back in the error body, as a hostile or buggy proxy might.
		w.WriteHeader(422)
		fmt.Fprintf(w, "%v", r.Header)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Retry: fastRetry(), Token: func() (string, error) { return fakeToken, nil }}
	_, err := c.Search(context.Background(), "x")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), fakeToken) || strings.Contains(logs.String(), fakeToken) {
		t.Fatalf("token leaked: err=%q logs=%q", err, logs.String())
	}
}
