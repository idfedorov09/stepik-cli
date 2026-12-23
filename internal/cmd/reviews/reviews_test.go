package reviews

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/course-reviews", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		items := []any{
			map[string]any{"id": 1, "course": 42, "user": 7, "score": 5, "text": "<p>Great</p>", "reply_text": "<p>Thanks</p>", "create_date": "2026-12-01T10:00:00Z"},
			map[string]any{"id": 2, "course": 42, "user": 8, "score": 1, "text": "Bad", "create_date": "2026-12-02T10:00:00Z"},
		}
		if r.URL.Query().Get("score") == "1" {
			items = items[1:]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cmdtesting.Envelope("course-reviews", items...))
	}))
	f.Handle("/api/users", cmdtesting.Envelope("users",
		map[string]any{"id": 7, "full_name": "Ann"}, map[string]any{"id": 8, "full_name": "Bob"}))
	f.Handle("/api/course-review-summaries", cmdtesting.Envelope("course-review-summaries",
		map[string]any{"id": 3, "course": 42, "average": 3, "count": 2, "distribution": []int{1, 0, 0, 0, 1}}))
	return f
}

func runJSON(t *testing.T, f *cmdtesting.TestFactory, opts func(*Options)) Result {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = "json"
	opts(o)
	if err := o.Complete(f, []string{"https://stepik.org/course/42/promo"}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	var res Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	return res
}

func TestRun(t *testing.T) {
	ann := Review{ID: 1, Author: "Ann", Score: 5, Date: "2026-12-01T10:00:00Z", Text: "Great", Reply: "Thanks"}
	bob := Review{ID: 2, Author: "Bob", Score: 1, Date: "2026-12-02T10:00:00Z", Text: "Bad"}
	summary := &stepik.CourseReviewSummary{ID: 3, Course: 42, Average: 3, Count: 2, Distribution: []int{1, 0, 0, 0, 1}}
	tests := []struct {
		name string
		opts func(*Options)
		want Result
	}{
		{name: "all", opts: func(*Options) {}, want: Result{Summary: summary, Reviews: []Review{ann, bob}}},
		{name: "score", opts: func(o *Options) { o.Score = 1 }, want: Result{Summary: summary, Reviews: []Review{bob}}},
		{name: "limit", opts: func(o *Options) { o.Limit = 1 }, want: Result{Summary: summary, Reviews: []Review{ann}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runJSON(t, setup(t), tt.opts)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("result mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRunWithoutSummary(t *testing.T) {
	f := setup(t)
	f.Handle("/api/course-review-summaries", cmdtesting.Envelope("course-review-summaries"))
	if got := runJSON(t, f, func(*Options) {}); got.Summary != nil {
		t.Errorf("Summary = %+v, want nil", got.Summary)
	}
}

func TestHumanOutput(t *testing.T) {
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	if err := o.Complete(setup(t), []string{"42"}); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Рейтинг 3.00 из 5 (2 отзывов)", "[1 0 0 0 1]", "★5  Ann", "Great", "↳ ответ автора: Thanks"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, score := range []int{-1, 6} {
		o := NewOptions(iostreams.IOStreams{})
		o.Score = score
		if err := o.Validate(&cobra.Command{Use: "reviews"}); err == nil {
			t.Errorf("Validate() with --score %d succeeded, want error", score)
		}
	}
}

func TestCompleteBadCourse(t *testing.T) {
	o := NewOptions(iostreams.IOStreams{})
	if err := o.Complete(setup(t), []string{"https://stepik.org/lesson/1"}); err == nil {
		t.Error("Complete() with a lesson URL succeeded, want error")
	}
}
