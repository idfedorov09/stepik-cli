// Package templates normalizes help text of commands, following the conventions
// used by kubectl.
package templates

import (
	"strings"

	"github.com/MakeNowJust/heredoc"
)

// Indentation is the prefix applied to every example line.
const Indentation = "  "

// LongDesc normalizes a command's long description: it removes common leading
// indentation and surrounding blank lines.
func LongDesc(s string) string {
	if s == "" {
		return s
	}
	return strings.TrimSpace(heredoc.Doc(s))
}

// Examples normalizes a command's examples: every line is trimmed and indented
// by Indentation.
func Examples(s string) string {
	if s == "" {
		return s
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, l := range lines {
		lines[i] = Indentation + strings.TrimSpace(l)
	}
	return strings.Join(lines, "\n")
}
