package search

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.UserID = 0 // search works anonymously
	f.Handle("/api/search-results", cmdtesting.Envelope("search-results",
		map[string]any{"course": 1}, map[string]any{"course": 2}, map[string]any{"course": 1},
		map[string]any{"course": 0, "lesson": 9}, map[string]any{"course": 3},
	))
	f.Handle("/api/courses", cmdtesting.Envelope("courses",
		map[string]any{"id": 1, "title": "Go basics", "language": "ru", "learners_count": 100, "review_summary": 11,
			"certificate_regular_threshold": 10, "summary": "Learn Go"},
		map[string]any{"id": 2, "title": "Go pro", "language": "en", "is_paid": true, "price": "990", "enrollment": 5},
		map[string]any{"id": 3, "title": "Go ru paid", "language": "ru", "is_paid": true, "price": 100},
	))
	f.Handle("/api/course-review-summaries", cmdtesting.Envelope("course-review-summaries",
		map[string]any{"id": 11, "course": 1, "average": 4.5, "count": 8}))
	return f
}

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		opts    func(*Options)
		wantIDs []int
	}{
		{name: "all", opts: func(*Options) {}, wantIDs: []int{1, 2, 3}},
		{name: "limit", opts: func(o *Options) { o.Limit = 2 }, wantIDs: []int{1, 2}},
		{name: "free", opts: func(o *Options) { o.Free = true }, wantIDs: []int{1}},
		{name: "certificate", opts: func(o *Options) { o.Certificate = true }, wantIDs: []int{1}},
		{name: "lang", opts: func(o *Options) { o.Lang = "ru" }, wantIDs: []int{1, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			streams, _, out, _ := iostreams.NewTest()
			o := NewOptions(streams)
			o.PrintFlags.OutputFormat = "json"
			tt.opts(o)
			if err := o.Complete(setup(t), []string{"go"}); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if err := o.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			var rows []Row
			if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
				t.Fatalf("decoding output: %v\n%s", err, out)
			}
			var got []int
			for _, r := range rows {
				got = append(got, r.ID)
			}
			if diff := cmp.Diff(tt.wantIDs, got); diff != "" {
				t.Errorf("course ids mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRow(t *testing.T) {
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = "json"
	o.Limit = 1
	if err := o.Complete(setup(t), []string{"go", "basics"}); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var rows []Row
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	want := []Row{{ID: 1, Title: "Go basics", URL: "https://stepik.org/course/1", Language: "ru", Learners: 100,
		Rating: 4.5, Reviews: 8, HasCertificate: true, Summary: "Learn Go"}}
	if diff := cmp.Diff(want, rows); diff != "" {
		t.Errorf("rows mismatch (-want +got):\n%s", diff)
	}
}

func TestHumanOutput(t *testing.T) {
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	if err := o.Complete(setup(t), []string{"go"}); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"СЛУШАТЕЛИ", "Go basics", "4.50 (8)", "бесплатно", "990"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestValidate(t *testing.T) {
	o := NewOptions(iostreams.IOStreams{})
	o.Limit = 0
	if err := o.Validate(&cobra.Command{Use: "search"}); err == nil {
		t.Error("Validate() succeeded with --limit 0, want error")
	}
}
