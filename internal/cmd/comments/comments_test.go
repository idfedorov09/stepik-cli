package comments

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/steps/70", cmdtesting.Envelope("steps",
		map[string]any{"id": 70, "lesson": 7, "position": 1, "discussion_proxy": "dp70"}))
	f.Handle("/api/steps/71", cmdtesting.Envelope("steps", map[string]any{"id": 71, "lesson": 7, "position": 2}))
	f.Handle("/api/discussion-proxies/dp70", cmdtesting.Envelope("discussion-proxies",
		map[string]any{"id": "dp70", "discussions": []int{1, 2, 3, 4}}))
	f.Handle("/api/comments", cmdtesting.Envelope("comments",
		map[string]any{"id": 1, "user": 5, "user_role": "teacher", "time": "2026-12-01T10:00:00Z", "text": "<p>Hint <b>here</b></p>",
			"reply_count": 2, "replies": []int{10, 11}, "is_pinned": true},
		map[string]any{"id": 2, "user": 6, "is_deleted": true},
		map[string]any{"id": 3, "user": 6, "user_role": "student", "time": "2026-12-02T10:00:00Z", "text": "line1<br>line2"},
		map[string]any{"id": 10, "user": 6, "text": "Thanks"},
		map[string]any{"id": 11, "user": 5, "text": "gone", "is_deleted": true}))
	f.Handle("/api/users", cmdtesting.Envelope("users",
		map[string]any{"id": 5, "full_name": "Teacher"}, map[string]any{"id": 6, "full_name": "Student"}))
	return f
}

func run(t *testing.T, format, arg string, opts func(*Options)) (string, error) {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	opts(o)
	if err := o.Complete(setup(t), []string{arg}); err != nil {
		return "", err
	}
	err := o.Run(context.Background())
	return out.String(), err
}

func TestRunJSON(t *testing.T) {
	first := Comment{ID: 1, Author: "Teacher", AuthorID: 5, Role: "teacher", Time: "2026-12-01T10:00:00Z",
		Text: "Hint **here**", ReplyCount: 2, Pinned: true}
	third := Comment{ID: 3, Author: "Student", AuthorID: 6, Role: "student", Time: "2026-12-02T10:00:00Z", Text: "line1\nline2"}
	withReplies := first
	withReplies.Replies = []Comment{{ID: 10, Author: "Student", AuthorID: 6, Text: "Thanks"}}
	tests := []struct {
		name string
		opts func(*Options)
		want []Comment
	}{
		{name: "default", opts: func(*Options) {}, want: []Comment{first, third}},
		{name: "limit", opts: func(o *Options) { o.Limit = 2 }, want: []Comment{first}},
		{name: "replies", opts: func(o *Options) { o.Replies = true }, want: []Comment{withReplies, third}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := run(t, "json", "70", tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			var got []Comment
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("comments mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHumanOutput(t *testing.T) {
	out, err := run(t, "", "70", func(o *Options) { o.Replies = true })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Комментарии к шагу 70 (показано 2 из 4)",
		"#1 Teacher [teacher], ", "(ответов: 2)\nHint **here**",
		"    ↳ #10 Student, - (ответов: 0)\n",
		"#3 Student, ", "line1\nline2",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "[student]") {
		t.Errorf("output shows the student role:\n%s", out)
	}
}

func TestNoDiscussion(t *testing.T) {
	_, err := run(t, "json", "71", func(*Options) {})
	if !errors.Is(err, errNoDiscussion) {
		t.Errorf("Run() error = %v, want %v", err, errNoDiscussion)
	}
}
