package certificates

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

func setup(t *testing.T, items ...any) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.UserID = 7
	f.Handle("/api/certificates", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("user"); got != "7" {
			http.Error(w, "unexpected user "+got, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cmdtesting.Envelope("certificates", items...))
	}))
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

var cert = map[string]any{
	"id": 1, "course": 10, "course_title": "SQL", "issue_date": "2026-01-02T03:04:05Z",
	"grade": 95, "type": "regular", "url": "https://stepik.org/cert/1",
}

func TestRunJSON(t *testing.T) {
	tests := []struct {
		name  string
		items []any
		want  []stepik.Certificate
	}{
		{
			name:  "one",
			items: []any{cert},
			want: []stepik.Certificate{{
				ID: 1, Course: 10, CourseTitle: "SQL", IssueDate: "2026-01-02T03:04:05Z",
				Grade: 95.0, Type: "regular", URL: "https://stepik.org/cert/1",
			}},
		},
		{name: "none", want: []stepik.Certificate{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := run(t, setup(t, tt.items...), "json")
			var got []stepik.Certificate
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("decoding output: %v\n%s", err, out)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("certificates mismatch (-want +got):\n%s", diff)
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
		{name: "one", items: []any{cert}, want: []string{"[regular]  SQL", "  https://stepik.org/cert/1"}},
		{name: "none", want: []string{"Сертификатов пока нет."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := run(t, setup(t, tt.items...), "")
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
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
