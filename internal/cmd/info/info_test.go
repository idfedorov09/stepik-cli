package info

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
	f.UserID = 0 // public data, no login needed
	f.Handle("/api/courses/10", cmdtesting.Envelope("courses", map[string]any{
		"id": 10, "title": "SQL", "summary": "Basics", "description": "<p>Long <b>text</b></p>",
		"requirements": "", "target_audience": "<p>Everyone</p>", "workload": "3h", "language": "ru",
		"learners_count": 500, "is_paid": false, "sections": []int{1, 2}, "total_units": 12,
		"review_summary": 77, "authors": []int{5, 6}, "certificate_regular_threshold": "50",
	}))
	f.Handle("/api/course-review-summaries/77", cmdtesting.Envelope("course-review-summaries",
		map[string]any{"id": 77, "average": 4.75, "count": 40}))
	f.Handle("/api/users", cmdtesting.Envelope("users",
		map[string]any{"id": 6, "full_name": "Bob"}, map[string]any{"id": 5, "full_name": "Alice"}))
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
	out, err := run(t, setup(t), "json", "https://stepik.org/course/10/promo")
	if err != nil {
		t.Fatal(err)
	}
	var got CourseInfo
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	cert := 50.0
	want := CourseInfo{
		ID: 10, Title: "SQL", URL: "https://stepik.org/course/10", Summary: "Basics",
		Description: "Long **text**", TargetAudience: "Everyone", Workload: "3h", Language: "ru",
		Learners: 500, Rating: 4.75, RatingCount: 40, Authors: []string{"Alice", "Bob"},
		Sections: 2, Lessons: 12, CertRegular: &cert,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("course info mismatch (-want +got):\n%s", diff)
	}
}

func TestHumanOutput(t *testing.T) {
	out, err := run(t, setup(t), "", "10")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"SQL (id 10)", "Авторы: Alice, Bob", "Рейтинг: 4.75 (40)", "Разделов: 2 | Уроков: 12",
		"Сертификат: от 50 баллов", "Для кого:\nEveryone", "Описание:\nLong **text**",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Требования") {
		t.Errorf("output contains empty requirements section:\n%s", out)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name string
		arg  string
	}{
		{name: "not a course url", arg: "https://stepik.org/lesson/3"},
		{name: "unknown course", arg: "11"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := run(t, setup(t), "json", tt.arg); err == nil {
				t.Errorf("run(%q) succeeded, want error", tt.arg)
			}
		})
	}
}
