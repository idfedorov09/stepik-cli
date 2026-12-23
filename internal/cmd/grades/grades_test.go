package grades

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

var grade = map[string]any{
	"id": 5, "course": 10, "score": "42.5", "rank_position": 3, "users_count": 100,
	"date_joined": "2026-01-01T00:00:00Z", "last_viewed": 1798000000,
	"certificate_url": "https://stepik.org/cert/9", "certificate_issue_date": "2026-02-01T00:00:00Z",
}

// setup serves grades only for course 10 and user 7.
func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.UserID = 7
	f.Handle("/api/course-grades", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []any
		if q := r.URL.Query(); q.Get("course") == "10" && q.Get("user") == "7" {
			items = append(items, grade)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cmdtesting.Envelope("course-grades", items...))
	}))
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
	for _, arg := range []string{"10", "https://stepik.org/course/10/syllabus"} {
		t.Run(arg, func(t *testing.T) {
			out, err := run(t, setup(t), "json", arg)
			if err != nil {
				t.Fatalf("run error = %v", err)
			}
			var got stepik.CourseGrade
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("decoding output: %v\n%s", err, out)
			}
			want := stepik.CourseGrade{
				ID: 5, Course: 10, Score: 42.5, RankPosition: 3, UsersCount: 100,
				DateJoined: "2026-01-01T00:00:00Z", LastViewed: "2026-12-23T04:26:40Z",
				CertificateURL: "https://stepik.org/cert/9", CertificateIssueDate: "2026-02-01T00:00:00Z",
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("grade mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRunHuman(t *testing.T) {
	out, err := run(t, setup(t), "", "10")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Курс 10: баллы 42.5",
		"Место в рейтинге: 3 из 100",
		"Сертификат: https://stepik.org/cert/9",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name   string
		arg    string
		userID int
	}{
		{name: "no grades", arg: "20", userID: 7},
		{name: "bad argument", arg: "https://example.com/x", userID: 7},
		{name: "not logged in", arg: "10", userID: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			f.UserID = tt.userID
			if _, err := run(t, f, "json", tt.arg); err == nil {
				t.Error("run succeeded, want error")
			}
		})
	}
}
