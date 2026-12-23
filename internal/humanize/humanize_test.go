package humanize

import "testing"

func TestTruncate(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"  many   spaces\nhere ", 20, "many spaces here"},
		{"абвгдеж", 4, "абв…"},
	}
	for _, tt := range tests {
		if got := Truncate(tt.in, tt.n); got != tt.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
		}
	}
}

func TestPercent(t *testing.T) {
	tests := []struct {
		part, whole, want float64
	}{
		{19, 169, 11.2},
		{1, 3, 33.3},
		{5, 0, 0},
	}
	for _, tt := range tests {
		if got := Percent(tt.part, tt.whole); got != tt.want {
			t.Errorf("Percent(%v, %v) = %v, want %v", tt.part, tt.whole, got, tt.want)
		}
	}
}

func TestMark(t *testing.T) {
	tests := []struct {
		passed, total int
		want          string
	}{
		{0, 0, "○"}, {0, 5, "○"}, {2, 5, "◐"}, {5, 5, "✓"},
	}
	for _, tt := range tests {
		if got := Mark(tt.passed, tt.total); got != tt.want {
			t.Errorf("Mark(%d, %d) = %q, want %q", tt.passed, tt.total, got, tt.want)
		}
	}
}

func TestTime(t *testing.T) {
	if got := Time(""); got != "-" {
		t.Errorf("Time(\"\") = %q, want -", got)
	}
	if got := Time("garbage"); got != "garbage" {
		t.Errorf("Time(garbage) = %q, want unchanged", got)
	}
	t.Setenv("TZ", "UTC")
	if got := Time("2026-12-23T10:00:00Z"); len(got) != len("2006-01-02 15:04") {
		t.Errorf("Time() = %q, want local formatted time", got)
	}
}
