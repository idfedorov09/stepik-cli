// Package skills embeds the SKILL.md agent instructions into the binary.
package skills

import _ "embed"

// Stepik is the embedded contents of stepik/SKILL.md.
//
//go:embed stepik/SKILL.md
var Stepik string
