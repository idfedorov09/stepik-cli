package courses

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/user-courses", cmdtesting.Envelope("user-courses",
		map[string]any{"id": 1, "course": 10, "last_viewed": "2026-12-23T10:00:00Z"},
		map[string]any{"id": 2, "course": 20, "is_archived": true, "last_viewed": "2026-01-01T10:00:00Z"},
		map[string]any{"id": 3, "course": 30, "is_favorite": true, "last_viewed": 1798000000},
	))
	f.Handle("/api/courses", cmdtesting.Envelope("courses",
		map[string]any{"id": 10, "title": "SQL", "enrollment": 1, "progress": "p10", "certificate_regular_threshold": 100},
		map[string]any{"id": 20, "title": "Old", "enrollment": 2, "progress": "p20"},
		map[string]any{"id": 30, "title": "Go", "enrollment": 3, "progress": "p30"},
	))
	f.Handle("/api/progresses", cmdtesting.Envelope("progresses",
		map[string]any{"id": "p10", "score": "19", "cost": 169, "n_steps": 206, "n_steps_passed": 26},
		map[string]any{"id": "p30", "score": 1, "cost": 2, "n_steps": 4, "n_steps_passed": 1},
	))
	return f
}

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		opts    func(*Options)
		wantIDs []int
	}{
		{name: "active", opts: func(*Options) {}, wantIDs: []int{10, 30}},
		{name: "archived", opts: func(o *Options) { o.Archived = true }, wantIDs: []int{20}},
		{name: "favorite", opts: func(o *Options) { o.Favorite = true }, wantIDs: []int{30}},
		{name: "all", opts: func(o *Options) { o.All = true }, wantIDs: []int{10, 30, 20}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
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

func TestRunProgress(t *testing.T) {
	f := setup(t)
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = "json"
	if err := o.Complete(f); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var rows []Row
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	sql := rows[0]
	left := 81.0
	want := Row{
		ID: 10, Title: "SQL", URL: "https://stepik.org/course/10", Enrolled: true,
		StepsPassed: 26, StepsTotal: 206, Score: 19, Cost: 169, Percent: 11.2,
		LastViewed: "2026-12-23T10:00:00Z", PointsToCertificate: &left,
	}
	if diff := cmp.Diff(want, sql); diff != "" {
		t.Errorf("row mismatch (-want +got):\n%s", diff)
	}
}

func TestHumanOutput(t *testing.T) {
	f := setup(t)
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	if err := o.Complete(f); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ID", "SQL", "26/206", "11%", "81"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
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
