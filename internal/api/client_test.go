package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type fakeAuth struct{ forced atomic.Int32 }

func (f *fakeAuth) Token(_ context.Context, force bool) (string, error) {
	if force {
		f.forced.Add(1)
		return "new", nil
	}
	return "old", nil
}

func TestByIDsBatchesAndAuthRefresh(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer new" {
			w.WriteHeader(401)
			return
		}
		calls.Add(1)
		var items []map[string]any
		for _, id := range r.URL.Query()["ids[]"] {
			items = append(items, map[string]any{"id": id})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"has_next": false}, "progresses": items})
	}))
	defer srv.Close()

	fa := &fakeAuth{}
	c := New(fa)
	c.Base = srv.URL
	var ids []string
	for i := 0; i < 65; i++ {
		ids = append(ids, fmt.Sprint(i))
	}
	got, err := ByIDs[Progress](context.Background(), c, "progresses", ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 65 {
		t.Fatalf("получено %d, ожидалось 65", len(got))
	}
	if calls.Load() != 3 {
		t.Errorf("запросов %d, ожидалось 3 пачки", calls.Load())
	}
	if fa.forced.Load() == 0 {
		t.Error("после 401 токен должен был обновиться")
	}
}

func TestFlexAndList(t *testing.T) {
	var s Submission
	if err := json.Unmarshal([]byte(`{"id":1,"score":"0.5","status":"wrong"}`), &s); err != nil || s.Score != 0.5 {
		t.Fatalf("score: %v %v", s.Score, err)
	}
	page := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page++
		fmt.Fprintf(w, `{"meta":{"has_next":%v},"courses":[{"id":%d},{"id":%d}]}`, page < 3, page*10, page*10+1)
	}))
	defer srv.Close()
	c := New(nil)
	c.Base = srv.URL
	all, err := List[Course](context.Background(), c, "courses", nil, 0)
	if err != nil || len(all) != 6 {
		t.Fatalf("List: %d %v", len(all), err)
	}
	if !strings.Contains(encodeQuery(map[string][]string{"ids[]": {"1"}}), "ids[]=1") {
		t.Error("квадратные скобки не должны экранироваться")
	}
}
