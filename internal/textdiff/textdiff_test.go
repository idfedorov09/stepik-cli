package textdiff

import (
	"strings"
	"testing"
)

func TestLines(t *testing.T) {
	tests := []struct {
		name     string
		a, b     string
		want     []string // substrings expected in the diff
		wantNone bool
	}{
		{name: "identical", a: "a\nb", b: "a\nb", wantNone: true},
		{name: "changed line", a: "x = 1\nprint(x)", b: "x = 2\nprint(x)", want: []string{"- x = 1", "+ x = 2", "  print(x)"}},
		{name: "appended", a: "a", b: "a\nb", want: []string{"  a", "+ b"}},
		{
			name: "collapses long unchanged run",
			a:    "0\n1\n2\n3\n4\n5\n6\n7\n8\nold",
			b:    "0\n1\n2\n3\n4\n5\n6\n7\n8\nnew",
			want: []string{"одинаковых строк", "- old", "+ new"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lines(tt.a, tt.b)
			if tt.wantNone {
				if got != "" {
					t.Errorf("Lines() = %q, want empty", got)
				}
				return
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("Lines() missing %q in:\n%s", w, got)
				}
			}
		})
	}
}
