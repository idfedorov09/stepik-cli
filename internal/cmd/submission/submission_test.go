package submission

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
	f.Handle("/api/submissions/5", cmdtesting.Envelope("submissions",
		map[string]any{"id": 5, "status": "wrong", "score": 0, "hint": "off by one", "time": "2026-12-01T10:00:00Z",
			"attempt": 50, "reply": map[string]any{"language": "go", "code": "a\nb\nc"}}))
	f.Handle("/api/submissions/6", cmdtesting.Envelope("submissions",
		map[string]any{"id": 6, "status": "correct", "score": 1, "time": "2026-12-02T10:00:00Z",
			"attempt": 51, "reply": map[string]any{"language": "go", "code": "a\nB\nc"}}))
	f.Handle("/api/attempts/50", cmdtesting.Envelope("attempts",
		map[string]any{"id": 50, "step": 7, "dataset": map[string]any{"n": 3}}))
	f.Handle("/api/steps/7", cmdtesting.Envelope("steps",
		map[string]any{"id": 7, "lesson": 3, "position": 2, "block": map[string]any{"name": "code", "text": "<p>Sum <b>it</b></p>"}}))
	return f
}

func TestRunJSON(t *testing.T) {
	f := setup(t)
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = "json"
	if err := o.Complete(f, &cobra.Command{}, []string{"5"}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	want := map[string]any{
		"submission": map[string]any{
			"id": 5.0, "step_id": 7.0, "time": "2026-12-01T10:00:00Z", "status": "wrong", "score": 0.0,
			"hint": "off by one", "language": "go", "code": "a\nb\nc", "attempt_dataset": map[string]any{"n": 3.0},
		},
		"step_text_markdown": "Sum **it**",
		"step_url":           "https://stepik.org/lesson/3/step/2",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("detail mismatch (-want +got):\n%s", diff)
	}
}

func TestHumanOutput(t *testing.T) {
	f := setup(t)
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	if err := o.Complete(f, &cobra.Command{}, []string{"5"}); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Условие (шаг 7):", "Данные попытки: {", "решение 5 (шаг 7)", "Подсказка грейдера: off by one", "```go\na\nb\nc\n```"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestComplete(t *testing.T) {
	tests := []struct {
		name     string
		arg      string
		loggedIn bool
		wantErr  bool
	}{
		{name: "ok", arg: "5", loggedIn: true},
		{name: "not a number", arg: "abc", loggedIn: true, wantErr: true},
		{name: "not logged in", arg: "5", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			if !tt.loggedIn {
				f.UserID = 0
			}
			err := NewOptions(iostreams.IOStreams{}).Complete(f, &cobra.Command{}, []string{tt.arg})
			if (err != nil) != tt.wantErr {
				t.Errorf("Complete() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDiff(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		format    string
		wantHuman string
		wantJSON  Diff
	}{
		{name: "json", args: []string{"5", "6"}, format: "json", wantJSON: Diff{From: "5", To: "6", Diff: "  a\n- b\n+ B\n  c"}},
		{name: "human", args: []string{"5", "6"}, wantHuman: "  a\n- b\n+ B\n  c\n"},
		{name: "identical", args: []string{"5", "5"}, wantHuman: "Решения идентичны.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			streams, _, out, _ := iostreams.NewTest()
			o := NewDiffOptions(streams)
			o.PrintFlags.OutputFormat = tt.format
			if err := o.Complete(f, &cobra.Command{}, tt.args); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if err := o.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if tt.format == "" {
				if diff := cmp.Diff(tt.wantHuman, out.String()); diff != "" {
					t.Errorf("output mismatch (-want +got):\n%s", diff)
				}
				return
			}
			var got Diff
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.wantJSON, got); diff != "" {
				t.Errorf("diff mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCommandTree(t *testing.T) {
	cmd := NewCmdSubmission(cmdtesting.NewTestFactory(t), iostreams.IOStreams{})
	if _, _, err := cmd.Find([]string{"diff"}); err != nil {
		t.Errorf("subcommand diff not found: %v", err)
	}
}
