package course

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
	f.Handle("/api/courses/10", cmdtesting.Envelope("courses",
		map[string]any{"id": 10, "title": "SQL", "enrollment": 1, "progress": "pc", "sections": []int{100}}))
	f.Handle("/api/sections", cmdtesting.Envelope("sections",
		map[string]any{"id": 100, "position": 1, "title": "Intro", "units": []int{1000, 1001}, "progress": "ps",
			"soft_deadline": "2026-12-30T10:00:00Z"}))
	f.Handle("/api/units", cmdtesting.Envelope("units",
		map[string]any{"id": 1000, "section": 100, "lesson": 7, "position": 1},
		map[string]any{"id": 1001, "section": 100, "lesson": 8, "position": 2}))
	f.Handle("/api/lessons", cmdtesting.Envelope("lessons",
		map[string]any{"id": 7, "title": "Select", "steps": []int{70, 71}, "progress": "pl7"},
		map[string]any{"id": 8, "title": "Join", "steps": []int{80}}))
	f.Handle("/api/steps", cmdtesting.Envelope("steps",
		map[string]any{"id": 70, "lesson": 7, "position": 1, "block": map[string]any{"name": "text"}, "progress": "pst70"},
		map[string]any{"id": 71, "lesson": 7, "position": 2, "block": map[string]any{"name": "code"}, "progress": "pst71"},
		map[string]any{"id": 80, "lesson": 8, "position": 1, "block": map[string]any{"name": "video"}}))
	f.Handle("/api/progresses", cmdtesting.Envelope("progresses",
		map[string]any{"id": "pc", "score": "1", "cost": 4, "n_steps": 3, "n_steps_passed": 2},
		map[string]any{"id": "ps", "n_steps": 3, "n_steps_passed": 2},
		map[string]any{"id": "pl7", "n_steps": 2, "n_steps_passed": 2},
		map[string]any{"id": "pst70", "is_passed": true},
		map[string]any{"id": "pst71", "is_passed": true, "score": 1, "cost": 1}))
	return f
}

func run(t *testing.T, f *cmdtesting.TestFactory, format string, steps bool) string {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	o.Steps = steps
	if err := o.Complete(f, []string{"https://stepik.org/course/10/syllabus"}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return out.String()
}

func TestRunJSON(t *testing.T) {
	f := setup(t)
	var got Course
	if err := json.Unmarshal([]byte(run(t, f, "json", true)), &got); err != nil {
		t.Fatal(err)
	}
	want := Course{
		ID: 10, Title: "SQL", URL: "https://stepik.org/course/10", Enrolled: true,
		Progress: &Progress{Passed: 2, Total: 3, Score: 1, Cost: 4, Percent: 25},
		Sections: []Section{{
			ID: 100, Position: 1, Title: "Intro", SoftDeadline: "2026-12-30T10:00:00Z", Passed: 2, Total: 3,
			Lessons: []Lesson{
				{ID: 7, UnitID: 1000, Title: "Select", URL: "https://stepik.org/lesson/7", Passed: 2, Total: 2, Done: true,
					Steps: []Step{
						{ID: 70, Position: 1, Type: "text", Passed: true, URL: "https://stepik.org/lesson/7/step/1"},
						{ID: 71, Position: 2, Type: "code", Passed: true, Score: 1, Cost: 1, URL: "https://stepik.org/lesson/7/step/2"},
					}},
				{ID: 8, UnitID: 1001, Title: "Join", URL: "https://stepik.org/lesson/8", Total: 1,
					Steps: []Step{{ID: 80, Position: 1, Type: "video", URL: "https://stepik.org/lesson/8/step/1"}}},
			},
		}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("course mismatch (-want +got):\n%s", diff)
	}
}

func TestHumanOutput(t *testing.T) {
	tests := []struct {
		name    string
		steps   bool
		want    []string
		notWant []string
	}{
		{
			name:    "lessons",
			want:    []string{"SQL (id 10)", "Прогресс: 2/3 шагов, 1/4 баллов (25%)", "◐ 1. Intro  [2/3]  дедлайн:", "✓ 7  Select  [2/2]", "○ 8  Join  [0/1]"},
			notWant: []string{"step 70"},
		},
		{
			name:  "steps",
			steps: true,
			want:  []string{"✓ 7.1  step 70  (text)", "○ 8.1  step 80  (video)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := run(t, setup(t), "", tt.steps)
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(out, w) {
					t.Errorf("output contains %q:\n%s", w, out)
				}
			}
		})
	}
}

func TestCompleteBadArg(t *testing.T) {
	o := NewOptions(iostreams.IOStreams{})
	if err := o.Complete(setup(t), []string{"https://stepik.org/lesson/5"}); err == nil {
		t.Fatal("Complete() succeeded for a lesson URL, want error")
	}
}
