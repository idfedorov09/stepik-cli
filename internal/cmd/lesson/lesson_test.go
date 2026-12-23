package lesson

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
	f.Handle("/api/lessons/7", cmdtesting.Envelope("lessons",
		map[string]any{"id": 7, "title": "Select", "steps": []int{71, 70}, "progress": "pl", "time_to_complete": 600}))
	f.Handle("/api/steps", cmdtesting.Envelope("steps",
		map[string]any{"id": 70, "lesson": 7, "position": 2, "block": map[string]any{"name": "code"}, "progress": "p70"},
		map[string]any{"id": 71, "lesson": 7, "position": 1, "block": map[string]any{"name": "text"}, "progress": "p71"}))
	f.Handle("/api/progresses", cmdtesting.Envelope("progresses",
		map[string]any{"id": "pl", "score": 1, "cost": 2, "n_steps": 2, "n_steps_passed": 1},
		map[string]any{"id": "p70", "score": "1.0", "cost": 2},
		map[string]any{"id": "p71", "is_passed": true}))
	return f
}

func run(t *testing.T, f *cmdtesting.TestFactory, format string) string {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	if err := o.Complete(f, []string{"https://stepik.org/lesson/7/step/2"}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return out.String()
}

func TestRunJSON(t *testing.T) {
	var got Lesson
	if err := json.Unmarshal([]byte(run(t, setup(t), "json")), &got); err != nil {
		t.Fatal(err)
	}
	want := Lesson{
		ID: 7, Title: "Select", URL: "https://stepik.org/lesson/7", Minutes: 10,
		Progress: &Progress{Passed: 1, Total: 2, Score: 1, Cost: 2, Percent: 50},
		Steps: []Step{
			{ID: 71, Position: 1, Type: "text", Passed: true, URL: "https://stepik.org/lesson/7/step/1"},
			{ID: 70, Position: 2, Type: "code", Score: 1, Cost: 2, URL: "https://stepik.org/lesson/7/step/2"},
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("lesson mismatch (-want +got):\n%s", diff)
	}
}

func TestHumanOutput(t *testing.T) {
	out := run(t, setup(t), "")
	for _, want := range []string{"Select (id 7)", "Прогресс: 1/2 шагов", "✓  1  text", "○  2  code         step 70  1/2"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestCompleteBadArg(t *testing.T) {
	o := NewOptions(iostreams.IOStreams{})
	if err := o.Complete(setup(t), []string{"https://stepik.org/course/1"}); err == nil {
		t.Fatal("Complete() succeeded for a course URL, want error")
	}
}
