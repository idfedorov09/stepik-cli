package cmd

import (
	"strings"
	"testing"

	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

func TestRootHelpGroupsCommands(t *testing.T) {
	streams, _, out, _ := iostreams.NewTest()
	root := NewStepikCommand(streams)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute(--help) error = %v", err)
	}
	help := out.String()
	for _, want := range []string{
		"Моё обучение:",
		"Материалы курсов:",
		"Мои решения:",
		"Каталог:",
		"Аккаунт:",
		"courses",
		"download",
		"submissions",
		"version",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("root help missing %q:\n%s", want, help)
		}
	}
}
