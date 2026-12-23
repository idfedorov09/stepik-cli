package next

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

// setup serves a course with two lessons: lesson 7 is done, lesson 8 has a
// passed text step, an unpassed video and an unpassed quiz.
func setup(t *testing.T, quizPassed bool) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/courses/10", cmdtesting.Envelope("courses",
		map[string]any{"id": 10, "title": "SQL", "sections": []int{100}, "last_step": "ls"}))
	f.Handle("/api/last-steps/ls", cmdtesting.Envelope("last-steps", map[string]any{"id": "ls", "step": 80}))
	f.Handle("/api/steps/80", cmdtesting.Envelope("steps",
		map[string]any{"id": 80, "lesson": 8, "position": 1, "block": map[string]any{"name": "text"}}))
	f.Handle("/api/sections", cmdtesting.Envelope("sections",
		map[string]any{"id": 100, "position": 1, "title": "Intro", "units": []int{1000, 1001}}))
	f.Handle("/api/units", cmdtesting.Envelope("units",
		map[string]any{"id": 1000, "lesson": 7}, map[string]any{"id": 1001, "lesson": 8}))
	f.Handle("/api/lessons", cmdtesting.Envelope("lessons",
		map[string]any{"id": 7, "title": "Select", "steps": []int{70}, "progress": "pl7"},
		map[string]any{"id": 8, "title": "Join", "steps": []int{80, 81, 82}, "progress": "pl8"}))
	f.Handle("/api/steps", cmdtesting.Envelope("steps",
		map[string]any{"id": 80, "lesson": 8, "position": 1, "block": map[string]any{"name": "text"}, "progress": "p80"},
		map[string]any{"id": 81, "lesson": 8, "position": 2, "block": map[string]any{"name": "video"}, "progress": "p81"},
		map[string]any{"id": 82, "lesson": 8, "position": 3, "block": map[string]any{"name": "code"}, "progress": "p82"}))
	f.Handle("/api/progresses", cmdtesting.Envelope("progresses",
		map[string]any{"id": "pl7", "n_steps": 1, "n_steps_passed": 1},
		map[string]any{"id": "pl8", "n_steps": 3, "n_steps_passed": 1},
		map[string]any{"id": "p80", "is_passed": true},
		map[string]any{"id": "p81", "is_passed": quizPassed},
		map[string]any{"id": "p82", "is_passed": quizPassed}))
	return f
}

func run(t *testing.T, f *cmdtesting.TestFactory, format string) string {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	if err := o.Complete(f, []string{"10"}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return out.String()
}

func TestRunJSON(t *testing.T) {
	last := &StepRef{StepID: 80, LessonID: 8, Lesson: "Join", Section: "Intro", Position: 1, Type: "text", URL: "https://stepik.org/lesson/8/step/1"}
	tests := []struct {
		name       string
		quizPassed bool
		want       Result
	}{
		{
			name: "in progress",
			want: Result{
				Course: "SQL", CourseID: 10, LastViewed: last,
				Next:         &StepRef{StepID: 81, LessonID: 8, Lesson: "Join", Section: "Intro", Position: 2, Type: "video", URL: "https://stepik.org/lesson/8/step/2"},
				NextUnsolved: &StepRef{StepID: 82, LessonID: 8, Lesson: "Join", Section: "Intro", Position: 3, Type: "code", URL: "https://stepik.org/lesson/8/step/3"},
			},
		},
		{
			name:       "complete",
			quizPassed: true,
			want:       Result{Course: "SQL", CourseID: 10, Complete: true, LastViewed: last},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got Result
			if err := json.Unmarshal([]byte(run(t, setup(t, tt.quizPassed), "json")), &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("result mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHumanOutput(t *testing.T) {
	out := run(t, setup(t, false), "")
	for _, want := range []string{
		"Курс: SQL (id 10)",
		"Последний просмотренный: Intro / Join — шаг 1 (text)",
		"Следующий шаг: Intro / Join — шаг 2 (video)",
		"Следующая нерешённая задача: Intro / Join — шаг 3 (code)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRequiresLogin(t *testing.T) {
	f := setup(t, false)
	f.UserID = 0
	o := NewOptions(iostreams.IOStreams{})
	if err := o.Complete(f, []string{"10"}); err == nil {
		t.Fatal("Complete() succeeded without login, want error")
	}
}
