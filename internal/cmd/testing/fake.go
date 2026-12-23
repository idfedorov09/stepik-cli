// Package testing provides a fake Factory backed by an in-process HTTP server
// for command tests.
package testing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/config"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

// TestFactory is a cmdutil.Factory that talks to a fake Stepik API.
type TestFactory struct {
	// UserID is returned by CurrentUserID; zero means "not logged in".
	UserID int
	// Store is a configuration store in a temporary directory.
	Store *config.Store

	server *httptest.Server
	mu     sync.Mutex
	routes map[string]any
}

var _ cmdutil.Factory = (*TestFactory)(nil)

// NewTestFactory starts a fake API server that is closed with the test.
func NewTestFactory(t *testing.T) *TestFactory {
	t.Helper()
	f := &TestFactory{
		UserID: 1,
		Store:  &config.Store{Dir: t.TempDir()},
		routes: map[string]any{},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

// Handle registers the JSON body returned for an API path such as
// "/api/courses". The body is either a value marshaled to JSON or an
// http.HandlerFunc for full control.
func (f *TestFactory) Handle(path string, body any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[path] = body
}

// HandleQuery registers a handler that builds the JSON body from the query
// parameters of the request, e.g. to filter by ids[] or user.
func (f *TestFactory) HandleQuery(path string, body func(q url.Values) any) {
	f.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(body(r.URL.Query())); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
}

// Envelope wraps items into a Stepik list response for resource.
func Envelope(resource string, items ...any) map[string]any {
	if items == nil {
		items = []any{}
	}
	return map[string]any{"meta": map[string]any{"page": 1, "has_next": false}, resource: items}
}

func (f *TestFactory) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	body, ok := f.routes[r.URL.Path]
	f.mu.Unlock()
	if !ok {
		http.Error(w, fmt.Sprintf("unexpected request %s", r.URL), http.StatusNotFound)
		return
	}
	if h, ok := body.(http.HandlerFunc); ok {
		h(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// URL returns the base URL of the fake API.
func (f *TestFactory) URL() string { return strings.TrimRight(f.server.URL, "/") }

// ConfigStore implements cmdutil.Factory.
func (f *TestFactory) ConfigStore() (*config.Store, error) { return f.Store, nil }

// LoadApp implements cmdutil.Factory.
func (f *TestFactory) LoadApp() (*config.App, error) { return f.Store.LoadApp() }

// Client implements cmdutil.Factory.
func (f *TestFactory) Client() (*stepik.Client, error) {
	opts := []stepik.Option{stepik.WithBaseURL(f.URL())}
	if f.UserID != 0 {
		opts = append(opts, stepik.WithTokenSource(staticToken("test-token")))
	}
	return stepik.NewClient(opts...), nil
}

// AuthenticatedClient implements cmdutil.Factory.
func (f *TestFactory) AuthenticatedClient() (*stepik.Client, error) {
	if f.UserID == 0 {
		return nil, cmdutil.ErrNotLoggedIn
	}
	return f.Client()
}

// CurrentUserID implements cmdutil.Factory.
func (f *TestFactory) CurrentUserID(context.Context) (int, error) {
	if f.UserID == 0 {
		return 0, cmdutil.ErrNotLoggedIn
	}
	return f.UserID, nil
}

type staticToken string

func (s staticToken) Token(context.Context, bool) (string, error) { return string(s), nil }
