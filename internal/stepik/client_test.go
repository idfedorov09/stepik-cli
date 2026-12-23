package stepik

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"
)

type fakeTokens struct{ refreshes atomic.Int32 }

func (f *fakeTokens) Token(_ context.Context, forceRefresh bool) (string, error) {
	if forceRefresh {
		f.refreshes.Add(1)
		return "fresh", nil
	}
	return "stale", nil
}

func TestGetManyBatchesAndRefreshesToken(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		requests.Add(1)
		var items []map[string]any
		for _, id := range r.URL.Query()["ids[]"] {
			items = append(items, map[string]any{"id": id})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"has_next": false}, "progresses": items})
	}))
	defer srv.Close()

	tokens := &fakeTokens{}
	c := NewClient(WithBaseURL(srv.URL), WithTokenSource(tokens))
	ids := make([]string, 0, 66)
	for i := range 65 {
		ids = append(ids, fmt.Sprint(i+1))
	}
	ids = append(ids, "1", "") // duplicates and empty ids are skipped

	got, err := GetMany[Progress](context.Background(), c, ids)
	if err != nil {
		t.Fatalf("GetMany() error = %v", err)
	}
	if len(got) != 65 {
		t.Errorf("GetMany() returned %d items, want 65", len(got))
	}
	if n := requests.Load(); n != 3 {
		t.Errorf("successful requests = %d, want 3 batches", n)
	}
	if tokens.refreshes.Load() == 0 {
		t.Error("token was not refreshed after 401")
	}
}

func TestListPaginates(t *testing.T) {
	var page atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := page.Add(1)
		fmt.Fprintf(w, `{"meta":{"has_next":%v},"courses":[{"id":%d},{"id":%d}]}`, p < 3, p*10, p*10+1)
	}))
	defer srv.Close()
	c := NewClient(WithBaseURL(srv.URL))

	tests := []struct {
		name  string
		limit int
		want  []int
	}{
		{name: "all pages", limit: 0, want: []int{10, 11, 20, 21, 30, 31}},
		{name: "limited", limit: 3, want: []int{10, 11, 20}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page.Store(0)
			courses, err := List[Course](context.Background(), c, nil, tt.limit)
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			var got []int
			for _, c := range courses {
				got = append(got, c.ID)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("ids mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGetReturnsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"detail":"Not found."}`, http.StatusNotFound)
	}))
	defer srv.Close()
	_, err := Get[Course](context.Background(), NewClient(WithBaseURL(srv.URL)), 1)
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("Get() error = %v (%T), want *APIError", err, err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d, want 404", apiErr.StatusCode)
	}
}

func TestDecoding(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Progress
	}{
		{
			name: "string score and ISO time",
			in:   `{"id":"p","score":"0.5","cost":1,"last_viewed":"2026-12-23T10:00:00Z"}`,
			want: Progress{ID: "p", Score: 0.5, Cost: 1, LastViewed: "2026-12-23T10:00:00Z"},
		},
		{
			name: "unix seconds",
			in:   `{"id":"p","last_viewed":1798000000}`,
			want: Progress{ID: "p", LastViewed: "2026-12-23T04:26:40Z"},
		},
		{
			name: "unix milliseconds and null score",
			in:   `{"id":"p","score":null,"last_viewed":1798000000000}`,
			want: Progress{ID: "p", LastViewed: "2026-12-23T04:26:40Z"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got Progress
			if err := json.Unmarshal([]byte(tt.in), &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Progress mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestEncodeQueryKeepsBrackets(t *testing.T) {
	if got, want := encodeQuery(map[string][]string{"ids[]": {"1", "2"}}), "ids[]=1&ids[]=2"; got != want {
		t.Errorf("encodeQuery() = %q, want %q", got, want)
	}
}

func TestCodeReply(t *testing.T) {
	code, lang, ok := Submission{Reply: json.RawMessage(`{"language":"python3","code":"print(1)"}`)}.CodeReply()
	if !ok || code != "print(1)" || lang != "python3" {
		t.Errorf("CodeReply() = %q, %q, %v", code, lang, ok)
	}
	if _, _, ok := (Submission{Reply: json.RawMessage(`{"choices":[true]}`)}).CodeReply(); ok {
		t.Error("CodeReply() ok = true for a choice reply")
	}
}
