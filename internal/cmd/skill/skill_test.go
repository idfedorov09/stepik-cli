package skill

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/skills"
)

func TestPrintSkill(t *testing.T) {
	streams, _, out, _ := iostreams.NewTest()
	cmd := NewCmdSkill(nil, streams)
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if out.String() != skills.Stepik {
		t.Errorf("skill output length = %d, want %d", out.Len(), len(skills.Stepik))
	}
}

func TestInstallSkill(t *testing.T) {
	dir := t.TempDir()
	streams, _, out, errOut := iostreams.NewTest()
	o := NewInstallOptions(streams)
	o.Dir = dir
	if err := o.Complete(); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	wantPath := filepath.Join(dir, "stepik", "SKILL.md")
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(data) != skills.Stepik {
		t.Error("installed file contents do not match embedded SKILL.md")
	}
	if !strings.Contains(errOut.String(), wantPath) {
		t.Errorf("human diagnostic = %q, want path %q", errOut.String(), wantPath)
	}
	if out.Len() != 0 {
		t.Errorf("human stdout = %q, want empty", out.String())
	}

	// JSON output goes to Out.
	streams, _, out, _ = iostreams.NewTest()
	oj := NewInstallOptions(streams)
	oj.homeDir = func() (string, error) { return dir, nil }
	oj.PrintFlags.OutputFormat = "json"
	if err := oj.Complete(); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := oj.Run(); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	var got InstallResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	want := InstallResult{Path: filepath.Join(dir, ".agents", "skills", "stepik", "SKILL.md")}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("InstallResult mismatch (-want +got):\n%s", diff)
	}
}
