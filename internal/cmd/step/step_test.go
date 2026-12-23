package step

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

var codeStep = map[string]any{
	"id": 70, "lesson": 7, "position": 2, "progress": "p70", "discussions_count": 3,
	"correct_ratio": 0.4567, "max_submissions_count": 5,
	"block": map[string]any{
		"name": "code", "text": "<p>Sum <b>two</b> numbers</p>",
		"options": map[string]any{
			"execution_time_limit": 5, "execution_memory_limit": 256,
			"samples":        [][]string{{"1 2\n", "3\n"}},
			"code_templates": map[string]string{"python3": "", "go": ""},
		},
	},
}

var videoStep = map[string]any{
	"id": 71, "lesson": 7, "position": 1, "progress": "p71",
	"block": map[string]any{
		"name": "video", "text": "", "options": map[string]any{},
		"video":          map[string]any{"duration": 120, "urls": []map[string]any{{"quality": "360", "url": "u360"}, {"quality": "720", "url": "u720"}}},
		"subtitle_files": []map[string]any{{"language_code": "ru", "url": "s"}},
	},
}

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/lessons/7", cmdtesting.Envelope("lessons", map[string]any{"id": 7, "title": "Basics", "steps": []int{71, 70}}))
	f.Handle("/api/steps/70", cmdtesting.Envelope("steps", codeStep))
	f.Handle("/api/steps/71", cmdtesting.Envelope("steps", videoStep))
	f.Handle("/api/progresses", cmdtesting.Envelope("progresses",
		map[string]any{"id": "p70", "is_passed": true, "score": 1, "cost": 1}))
	return f
}

func run(t *testing.T, f *cmdtesting.TestFactory, format, arg string) (string, error) {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	if err := o.Complete(f, []string{arg}); err != nil {
		return "", err
	}
	err := o.Run(context.Background())
	return out.String(), err
}

func TestRunJSON(t *testing.T) {
	tests := []struct {
		name string
		arg  string
		want Step
	}{
		{
			name: "code step by url",
			arg:  "https://stepik.org/lesson/7/step/2",
			want: Step{
				ID: 70, LessonID: 7, Lesson: "Basics", Position: 2, Type: "code", URL: "https://stepik.org/lesson/7/step/2",
				Passed: true, Score: 1, Cost: 1, Text: "Sum **two** numbers", Comments: 3, CorrectPct: 45.7, MaxAttempts: 5,
			},
		},
		{
			name: "video step by id",
			arg:  "71",
			want: Step{
				ID: 71, LessonID: 7, Lesson: "Basics", Position: 1, Type: "video", URL: "https://stepik.org/lesson/7/step/1",
				Video: &Video{Duration: 120, URLs: map[string]string{"360": "u360", "720": "u720"}, Subtitles: []string{"ru"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := run(t, setup(t), "json", tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			var got Step
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			got.Options = nil // compared separately
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("step mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestOptionsKept(t *testing.T) {
	out, err := run(t, setup(t), "json", "70")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"code_templates"`) {
		t.Errorf("JSON output lacks options.code_templates:\n%s", out)
	}
	if out, _ := run(t, setup(t), "json", "71"); strings.Contains(out, `"options"`) {
		t.Errorf("JSON output has empty options:\n%s", out)
	}
}

func TestHumanOutput(t *testing.T) {
	tests := []struct {
		arg  string
		want []string
	}{
		{
			arg: "70",
			want: []string{
				"Шаг 7.2 — code  (step id 70)", "Урок: Basics",
				"Статус: пройден | баллы 1/1 | верно у 45.7% | комментариев 3", "Лимит попыток: 5",
				"Sum **two** numbers", "Лимит времени: 5 c, памяти: 256 МБ",
				"Пример 1\n  Вход:\n    1 2\n  Выход:\n    3\n", "Языки: go, python3",
			},
		},
		{
			arg:  "71",
			want: []string{"Статус: не решён", "Видео: 120 сек, субтитры: [ru]", "  720p: u720"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			out, err := run(t, setup(t), "", tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
		})
	}
}

func TestRunErrors(t *testing.T) {
	for _, arg := range []string{"https://stepik.org/lesson/7/step/9", "https://stepik.org/course/1"} {
		if _, err := run(t, setup(t), "json", arg); err == nil {
			t.Errorf("run(%q) succeeded, want error", arg)
		}
	}
}
