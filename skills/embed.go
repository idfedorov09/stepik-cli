// Package skills содержит навык (SKILL.md) для ИИ-агентов, встроенный в бинарник.
package skills

import _ "embed"

// Stepik — содержимое stepik/SKILL.md.
//
//go:embed stepik/SKILL.md
var Stepik string
