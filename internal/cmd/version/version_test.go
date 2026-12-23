package version

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	buildversion "github.com/idfedorov09/stepik-cli/internal/version"
)

func TestVersion(t *testing.T) {
	tests := []struct {
		name   string
		format string
	}{
		{name: "human", format: ""},
		{name: "json", format: "json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			streams, _, out, _ := iostreams.NewTest()
			o := NewOptions(streams)
			o.PrintFlags.OutputFormat = tt.format
			if err := o.Complete(); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if err := o.Run(); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			want := buildversion.Get()
			if tt.format == "" {
				if !strings.Contains(out.String(), "stepik version "+want.GitVersion) {
					t.Errorf("human output = %q, want version %q", out.String(), want.GitVersion)
				}
				return
			}
			var got buildversion.Info
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Info mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
