package whoami

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func setup(t *testing.T) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.UserID = 7
	f.Handle("/api/users/7", cmdtesting.Envelope("users",
		map[string]any{"id": 7, "full_name": "Иван Петров", "alias": "ivan"},
	))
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
	var got Identity
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	want := Identity{ID: 7, Name: "Иван Петров", Alias: "ivan", URL: "https://stepik.org/users/7"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("identity mismatch (-want +got):\n%s", diff)
	}
}

func TestRunHuman(t *testing.T) {
	got := run(t, setup(t), "")
	if diff := cmp.Diff("Иван Петров (id 7)\n", got); diff != "" {
		t.Errorf("output mismatch (-want +got):\n%s", diff)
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
