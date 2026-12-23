package submissions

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
)

// submissionsByStep serves /api/submissions filtered by the step parameter.
func submissionsByStep(byStep map[string][]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items := byStep[r.URL.Query().Get("step")]
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cmdtesting.Envelope("submissions", items...))
	}
}

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/steps/7", cmdtesting.Envelope("steps",
		map[string]any{"id": 7, "lesson": 3, "position": 1, "block": map[string]any{"name": "code"}}))
	f.Handle("/api/lessons/3", cmdtesting.Envelope("lessons",
		map[string]any{"id": 3, "title": "L", "steps": []int{6, 7, 8}}))
	f.Handle("/api/steps", cmdtesting.Envelope("steps",
		map[string]any{"id": 6, "lesson": 3, "position": 1, "block": map[string]any{"name": "text"}},
		map[string]any{"id": 7, "lesson": 3, "position": 2, "block": map[string]any{"name": "code"}},
		map[string]any{"id": 8, "lesson": 3, "position": 3, "block": map[string]any{"name": "choice"}},
	))
	f.Handle("/api/submissions", submissionsByStep(map[string][]any{
		"7": {
			map[string]any{"id": 101, "status": "wrong", "score": "0", "hint": "bad", "time": "2026-12-01T10:00:00Z",
				"attempt": 1001, "reply": map[string]any{"language": "python3", "code": "print(1)\n"}},
		},
		"8": {
			map[string]any{"id": 102, "status": "correct", "score": 1, "time": "2026-12-02T10:00:00Z",
				"attempt": 1002, "reply": map[string]any{"choices": []bool{true}}, "feedback": ""},
		},
	}))
	f.Handle("/api/attempts", cmdtesting.Envelope("attempts",
		map[string]any{"id": 1001, "step": 7, "dataset": map[string]any{"x": 1}},
		map[string]any{"id": 1002, "step": 8},
	))
	return f
}

// normalize round-trips v through JSON so that values differing only in JSON
// formatting compare equal.
func normalize(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func run(t *testing.T, f *cmdtesting.TestFactory, opts func(*Options)) (string, error) {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	opts(o)
	if err := o.Complete(f); err != nil {
		return "", err
	}
	err := o.Run(context.Background())
	return out.String(), err
}

func TestRunJSON(t *testing.T) {
	code := View{ID: 101, StepID: 7, Time: "2026-12-01T10:00:00Z", Status: "wrong", Hint: "bad",
		Language: "python3", Code: "print(1)\n"}
	choice := View{ID: 102, StepID: 8, Time: "2026-12-02T10:00:00Z", Status: "correct", Score: 1,
		Reply: json.RawMessage(`{"choices":[true]}`)}
	tests := []struct {
		name string
		opts func(*Options)
		want []View
	}{
		{name: "step", opts: func(o *Options) { o.Step = "7" }, want: []View{code}},
		{name: "lesson", opts: func(o *Options) { o.Lesson = "https://stepik.org/lesson/3" }, want: []View{choice, code}},
		{name: "lesson limit", opts: func(o *Options) { o.Lesson = "3"; o.Limit = 1 }, want: []View{choice}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := run(t, setup(t), func(o *Options) {
				o.PrintFlags.OutputFormat = "json"
				tt.opts(o)
			})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if diff := cmp.Diff(normalize(t, tt.want), normalize(t, json.RawMessage(out))); diff != "" {
				t.Errorf("views mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHumanOutput(t *testing.T) {
	out, err := run(t, setup(t), func(o *Options) { o.Step = "7"; o.ShowCode = true })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ID", "ПОДСКАЗКА", "101", "wrong", "python3", "Подсказка грейдера: bad", "```python3\nprint(1)\n```"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestHumanOutputEmpty(t *testing.T) {
	f := setup(t)
	f.Handle("/api/submissions", cmdtesting.Envelope("submissions"))
	out, err := run(t, f, func(o *Options) { o.Step = "7" })
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff("Решений не найдено.\n", out); diff != "" {
		t.Errorf("output mismatch (-want +got):\n%s", diff)
	}
}

func TestGlobalFeedError(t *testing.T) {
	f := setup(t)
	f.Handle("/api/submissions", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	_, err := run(t, f, func(*Options) {})
	if err == nil || !strings.Contains(err.Error(), "укажите --step или --lesson") {
		t.Errorf("Run() error = %v, want hint about --step/--lesson", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		opts    func(*Options)
		wantErr bool
	}{
		{name: "defaults", opts: func(*Options) {}},
		{name: "correct", opts: func(o *Options) { o.Status = "correct" }},
		{name: "bad status", opts: func(o *Options) { o.Status = "ok" }, wantErr: true},
		{name: "step and lesson", opts: func(o *Options) { o.Step = "1"; o.Lesson = "2" }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := NewOptions(iostreams.IOStreams{})
			tt.opts(o)
			err := o.Validate(&cobra.Command{Use: "submissions"})
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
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
