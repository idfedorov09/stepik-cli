package export

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	f.Handle("/api/courses/10", cmdtesting.Envelope("courses",
		map[string]any{"id": 10, "title": "SQL", "sections": []int{100}}))
	f.Handle("/api/sections", cmdtesting.Envelope("sections",
		map[string]any{"id": 100, "position": 1, "title": "Intro: basics", "units": []int{1000}}))
	f.Handle("/api/units", cmdtesting.Envelope("units",
		map[string]any{"id": 1000, "section": 100, "lesson": 3}))
	f.Handle("/api/lessons", cmdtesting.Envelope("lessons",
		map[string]any{"id": 3, "title": "Select", "steps": []int{6, 7, 8, 9}}))
	f.Handle("/api/steps", cmdtesting.Envelope("steps",
		map[string]any{"id": 6, "lesson": 3, "position": 1, "block": map[string]any{"name": "text", "text": "theory"}},
		map[string]any{"id": 7, "lesson": 3, "position": 2, "block": map[string]any{"name": "code", "text": "<p>Write it</p>"}},
		map[string]any{"id": 8, "lesson": 3, "position": 3, "block": map[string]any{"name": "choice"}},
		map[string]any{"id": 9, "lesson": 3, "position": 4, "block": map[string]any{"name": "string"}},
	))
	f.Handle("/api/submissions", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("status"); got != "correct" {
			t.Errorf("status filter = %q, want correct", got)
		}
		replies := map[string]any{
			"7": map[string]any{"language": "PostgreSQL", "code": "SELECT 1;"},
			"8": map[string]any{"choices": []bool{false, true}},
		}
		var items []any
		if reply, ok := replies[r.URL.Query().Get("step")]; ok {
			items = append(items, map[string]any{"id": 1, "status": "correct", "reply": reply})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cmdtesting.Envelope("submissions", items...))
	}))
	return f
}

func TestRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.Dir = dir
	o.PrintFlags.OutputFormat = "json"
	if err := o.Complete(setup(t), []string{"https://stepik.org/course/10/syllabus"}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	var got Result
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	want := Result{Dir: dir, SolutionsSaved: 2, QuizStepsWithoutCorrectSolution: 1}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("result mismatch (-want +got):\n%s", diff)
	}

	files := map[string]string{}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	wantNames := []string{
		"01_Intro_basics/01_Select/step_2_7.md",
		"01_Intro_basics/01_Select/step_2_7.sql",
		"01_Intro_basics/01_Select/step_3_8.answer.json",
		"01_Intro_basics/01_Select/step_3_8.md",
		"README.md",
	}
	if diff := cmp.Diff(wantNames, names); diff != "" {
		t.Errorf("exported files mismatch (-want +got):\n%s", diff)
	}
	contents := map[string]string{
		"README.md":                              "# SQL\n\nhttps://stepik.org/course/10\n\n## 1. Intro: basics\n- Select (lesson 3)\n",
		"01_Intro_basics/01_Select/step_2_7.sql": "SELECT 1;",
		"01_Intro_basics/01_Select/step_2_7.md":  "# Шаг 3.2 (code)\n\nhttps://stepik.org/lesson/3/step/2\n\nWrite it\n",
	}
	for name, want := range contents {
		if diff := cmp.Diff(want, files[name]); diff != "" {
			t.Errorf("%s content mismatch (-want +got):\n%s", name, diff)
		}
	}
	if !strings.Contains(files["01_Intro_basics/01_Select/step_3_8.answer.json"], `"choices"`) {
		t.Errorf("answer.json = %q, want the raw reply", files["01_Intro_basics/01_Select/step_3_8.answer.json"])
	}
}

func TestHumanOutput(t *testing.T) {
	dir := t.TempDir()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.Dir = dir
	if err := o.Complete(setup(t), []string{"10"}); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := "Готово: " + dir + "\nСохранено решений: 2, задач без верного решения: 1\n"
	if diff := cmp.Diff(want, out.String()); diff != "" {
		t.Errorf("output mismatch (-want +got):\n%s", diff)
	}
}

func TestComplete(t *testing.T) {
	tests := []struct {
		name     string
		arg      string
		loggedIn bool
		wantDir  string
		wantErr  bool
	}{
		{name: "default dir", arg: "10", loggedIn: true, wantDir: "stepik-course-10"},
		{name: "not a course", arg: "https://stepik.org/lesson/3", loggedIn: true, wantErr: true},
		{name: "not logged in", arg: "10", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			if !tt.loggedIn {
				f.UserID = 0
			}
			o := NewOptions(iostreams.IOStreams{})
			err := o.Complete(f, []string{tt.arg})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Complete() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && o.Dir != tt.wantDir {
				t.Errorf("Dir = %q, want %q", o.Dir, tt.wantDir)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	o := NewOptions(iostreams.IOStreams{})
	o.Workers = 0
	if err := o.Validate(&cobra.Command{Use: "export"}); err == nil {
		t.Error("Validate() with --workers 0 succeeded, want error")
	}
}
