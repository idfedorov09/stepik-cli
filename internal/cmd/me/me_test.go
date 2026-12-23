package me

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.UserID = 7
	f.Handle("/api/users/7", cmdtesting.Envelope("users", map[string]any{
		"id": 7, "full_name": "Иван Петров", "alias": "ivan", "reputation": 12,
		"knowledge": 34, "solved_steps_count": 56, "join_date": "2020-01-02T03:04:05Z",
		"short_bio": "Go developer",
	}))
	return f
}

func run(t *testing.T, f *cmdtesting.TestFactory, format string) string {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.PrintFlags.OutputFormat = format
	if err := o.Complete(f); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return out.String()
}

func TestRunJSON(t *testing.T) {
	out := run(t, setup(t), "json")
	var got stepik.User
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	want := stepik.User{
		ID: 7, FullName: "Иван Петров", Alias: "ivan", Reputation: 12, Knowledge: 34,
		Solved: 56, JoinDate: "2020-01-02T03:04:05Z", ShortBio: "Go developer",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("user mismatch (-want +got):\n%s", diff)
	}
}

func TestRunHuman(t *testing.T) {
	out := run(t, setup(t), "")
	for _, want := range []string{
		"Иван Петров (id 7, @ivan)",
		"Решено шагов: 56 | Знания: 34 | Репутация: 12",
		"О себе: Go developer",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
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
