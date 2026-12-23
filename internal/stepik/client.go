// Package stepik is a read-only client for the Stepik REST API
// (https://stepik.org/api/docs/).
//
// The client deliberately issues GET requests only: the CLI built on top of it
// observes a learner's progress and never changes anything on the platform.
package stepik

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/idfedorov09/stepik-cli/internal/version"
)

// DefaultBaseURL is the production Stepik endpoint.
const DefaultBaseURL = "https://stepik.org"

const maxAttempts = 4

// TokenSource supplies OAuth2 access tokens. When forceRefresh is true the
// source must obtain a fresh token instead of returning a cached one.
type TokenSource interface {
	Token(ctx context.Context, forceRefresh bool) (string, error)
}

// Client performs requests against the Stepik REST API.
type Client struct {
	httpClient *http.Client
	baseURL    string
	tokens     TokenSource
	userAgent  string
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API endpoint, e.g. for tests.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }

// WithHTTPClient overrides the underlying HTTP client.
func WithHTTPClient(hc *http.Client) Option { return func(c *Client) { c.httpClient = hc } }

// WithTokenSource authenticates requests with tokens from ts.
func WithTokenSource(ts TokenSource) Option { return func(c *Client) { c.tokens = ts } }

// NewClient returns a client. Without WithTokenSource it accesses public data
// anonymously.
func NewClient(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{Timeout: 60 * time.Second},
		baseURL:    DefaultBaseURL,
		userAgent:  "stepik-cli/" + version.Get().GitVersion + " (+https://github.com/idfedorov09/stepik-cli)",
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Authenticated reports whether the client sends an access token.
func (c *Client) Authenticated() bool { return c.tokens != nil }

// APIError is returned for non-successful HTTP responses.
type APIError struct {
	StatusCode int
	Path       string
	Body       string
}

func (e *APIError) Error() string {
	body := strings.TrimSpace(e.Body)
	if len(body) > 300 {
		body = body[:300] + "…"
	}
	return fmt.Sprintf("stepik API %s: HTTP %d: %s", e.Path, e.StatusCode, body)
}

// Get performs a GET request to path with query q and decodes the JSON
// response into out. A nil out discards the body.
func (c *Client) Get(ctx context.Context, path string, q url.Values, out any) error {
	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + encodeQuery(q)
	}
	body, err := c.do(ctx, u, path)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

// encodeQuery keeps the brackets of "ids[]" unescaped, which the API accepts
// and which keeps URLs readable in logs and errors.
func encodeQuery(q url.Values) string {
	return strings.NewReplacer("%5B", "[", "%5D", "]").Replace(q.Encode())
}

// do executes the request, retrying transport errors, 429 and 5xx responses
// with exponential backoff, and refreshing the token once on 401.
func (c *Client) do(ctx context.Context, u, path string) ([]byte, error) {
	refreshed := false
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")
		if c.tokens != nil {
			tok, err := c.tokens.Token(ctx, refreshed)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if err := sleep(ctx, backoff(attempt)); err != nil {
				return nil, err
			}
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}

		switch {
		case resp.StatusCode == http.StatusUnauthorized && c.tokens != nil && !refreshed:
			refreshed = true
			continue
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			lastErr = &APIError{StatusCode: resp.StatusCode, Path: path, Body: string(body)}
			delay := backoff(attempt)
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
				delay = time.Duration(s) * time.Second
			}
			if err := sleep(ctx, delay); err != nil {
				return nil, err
			}
			continue
		case resp.StatusCode >= 400:
			return nil, &APIError{StatusCode: resp.StatusCode, Path: path, Body: string(body)}
		}
		return body, nil
	}
	return nil, lastErr
}

func backoff(attempt int) time.Duration { return time.Duration(1<<attempt) * 500 * time.Millisecond }

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
