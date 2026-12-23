package activity

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func setup(t *testing.T, items ...any) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/user-activities", cmdtesting.Envelope("user-activities", items...))
	return f
}

func pins(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = 1
	}
	out[n-1] = 5
	return out
}

func TestRunJSON(t *testing.T) {
	tests := []struct {
		name string
		days int
		want Activity
	}{
		{
			name: "last 3 days",
			days: 3,
			want: Activity{
				CurrentStreak: 4, LongestStreak: 9, Last7Days: 11, Last30Days: 34, Last365Days: 43,
				Daily: []int{1, 1, 5}, DailyNote: dailyNote,
			},
		},
		{
			name: "all days",
			days: 0,
			want: Activity{
				CurrentStreak: 4, LongestStreak: 9, Last7Days: 11, Last30Days: 34, Last365Days: 43,
				Daily: pins(39), DailyNote: dailyNote,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, map[string]any{"id": 1, "pins": pins(39), "current_streak": 4, "longest_streak": 9})
			streams, _, out, _ := iostreams.NewTest()
			o := NewOptions(streams)
			o.Days = tt.days
			o.PrintFlags.OutputFormat = "json"
			if err := o.Complete(f); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if err := o.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			var got Activity
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("decoding output: %v\n%s", err, out)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("activity mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRunHuman(t *testing.T) {
	f := setup(t, map[string]any{"id": 1, "pins": []int{0, 2, 3}, "current_streak": 2, "longest_streak": 7})
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.Days = 2
	if err := o.Complete(f); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := "Сегодня решено: 3\nТекущий стрик: 2 дн. (рекорд 7)\n" +
		"За 7 дней: 5 | 30 дней: 5 | год: 5\nПоследние 2 дн.: [2 3]\n"
	if diff := cmp.Diff(want, out.String()); diff != "" {
		t.Errorf("output mismatch (-want +got):\n%s", diff)
	}
}

func TestRunNotFound(t *testing.T) {
	f := setup(t)
	o := NewOptions(iostreams.IOStreams{})
	if err := o.Complete(f); err != nil {
		t.Fatal(err)
	}
	if err := o.Run(context.Background()); err == nil {
		t.Fatal("Run() succeeded without activity, want error")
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
