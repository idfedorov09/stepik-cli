package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

var items = []any{
	map[string]any{"id": 1, "is_unread": true, "time": "2026-12-23T10:00:00Z", "type": "comments",
		"html_text": "<p>Ответ на <b>ваш</b> комментарий</p>", "courses": []int{10}},
	map[string]any{"id": 2, "is_unread": false, "time": "2026-12-22T10:00:00Z", "type": "default",
		"html_text": "Анонс"},
}

// setup serves items, filtering by is_unread like the real API.
func setup(t *testing.T, items ...any) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/notifications", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var out []any
		for _, it := range items {
			if r.URL.Query().Get("is_unread") == "true" && !it.(map[string]any)["is_unread"].(bool) {
				continue
			}
			out = append(out, it)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cmdtesting.Envelope("notifications", out...))
	}))
	return f
}

func TestRunJSON(t *testing.T) {
	tests := []struct {
		name string
		opts func(*Options)
		want []Row
	}{
		{
			name: "all",
			opts: func(*Options) {},
			want: []Row{
				{ID: 1, Unread: true, Time: "2026-12-23T10:00:00Z", Type: "comments", Text: "Ответ на **ваш** комментарий", Courses: []int{10}},
				{ID: 2, Time: "2026-12-22T10:00:00Z", Type: "default", Text: "Анонс"},
			},
		},
		{
			name: "unread",
			opts: func(o *Options) { o.Unread = true },
			want: []Row{
				{ID: 1, Unread: true, Time: "2026-12-23T10:00:00Z", Type: "comments", Text: "Ответ на **ваш** комментарий", Courses: []int{10}},
			},
		},
		{
			name: "limit",
			opts: func(o *Options) { o.Limit = 1 },
			want: []Row{
				{ID: 1, Unread: true, Time: "2026-12-23T10:00:00Z", Type: "comments", Text: "Ответ на **ваш** комментарий", Courses: []int{10}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, items...)
			streams, _, out, _ := iostreams.NewTest()
			o := NewOptions(streams)
			o.PrintFlags.OutputFormat = "json"
			tt.opts(o)
			if err := o.Complete(f); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if err := o.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			var got []Row
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("decoding output: %v\n%s", err, out)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("rows mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRunHuman(t *testing.T) {
	tests := []struct {
		name  string
		items []any
		want  []string
	}{
		{name: "some", items: items, want: []string{"● ", "Ответ на **ваш** комментарий", "Анонс"}},
		{name: "none", want: []string{"Уведомлений нет."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, tt.items...)
			streams, _, out, _ := iostreams.NewTest()
			o := NewOptions(streams)
			if err := o.Complete(f); err != nil {
				t.Fatal(err)
			}
			if err := o.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestRequiresLogin(t *testing.T) {
	f := setup(t)
	f.UserID = 0
	o := NewOptions(iostreams.IOStreams{})
	if err := o.Complete(f); err == nil {
		t.Fatal("Complete() succeeded without login, want error")
	}
}
