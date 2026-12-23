package wishlist

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func setup(t *testing.T, items ...any) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/wish-lists", cmdtesting.Envelope("wish-lists", items...))
	f.Handle("/api/courses", cmdtesting.Envelope("courses",
		map[string]any{"id": 10, "title": "SQL", "is_paid": false},
		map[string]any{"id": 20, "title": "Go", "is_paid": true},
	))
	return f
}

func run(t *testing.T, f *cmdtesting.TestFactory, format string) string {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	if err := o.Complete(f); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return out.String()
}

func TestRunJSON(t *testing.T) {
	tests := []struct {
		name  string
		items []any
		want  []Row
	}{
		{
			name: "wish list order",
			items: []any{
				map[string]any{"id": 1, "course": 20},
				map[string]any{"id": 2, "course": 10},
			},
			want: []Row{
				{ID: 20, Title: "Go", URL: "https://stepik.org/course/20", Paid: true},
				{ID: 10, Title: "SQL", URL: "https://stepik.org/course/10"},
			},
		},
		{name: "empty", want: []Row{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := run(t, setup(t, tt.items...), "json")
			var got []Row
			if err := json.Unmarshal([]byte(out), &got); err != nil {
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
		want  string
	}{
		{
			name:  "one",
			items: []any{map[string]any{"id": 1, "course": 20}},
			want:  "20  Go  (платный: true)\n",
		},
		{name: "empty", want: "Список желаний пуст.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, setup(t, tt.items...), "")
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("output mismatch (-want +got):\n%s", diff)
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
