// Package filename builds safe file and directory names for exported content.
package filename

import (
	"regexp"
	"strings"
)

var unsafeRun = regexp.MustCompile(`[^\p{L}\p{N}_.-]+`)

// Sanitize turns a title into a portable file name of at most maxRunes runes.
// Letters of any script, digits, "_", "." and "-" are kept; other runs become
// "_". An empty result is replaced with "untitled".
func Sanitize(title string, maxRunes int) string {
	s := strings.Trim(unsafeRun.ReplaceAllString(strings.TrimSpace(title), "_"), "_.")
	r := []rune(s)
	if len(r) > maxRunes {
		r = r[:maxRunes]
	}
	if len(r) == 0 {
		return "untitled"
	}
	return string(r)
}

// langExt maps Stepik programming language names to file extensions.
var langExt = map[string]string{
	"python": "py", "python3": "py", "pypy3": "py", "go": "go",
	"java": "java", "kotlin": "kt", "scala": "scala",
	"c": "c", "c++": "cpp", "c#": "cs", "mono c#": "cs",
	"javascript": "js", "node.js": "js", "typescript": "ts",
	"rust": "rs", "haskell": "hs", "ruby": "rb", "php": "php", "swift": "swift",
	"r": "r", "sql": "sql", "mysql": "sql", "postgresql": "sql", "sqlite": "sql",
	"pascalabc": "pas", "free pascal": "pas", "bash": "sh", "shell": "sh",
	"asm32": "asm", "asm64": "asm", "perl": "pl", "julia": "jl", "dart": "dart",
}

// ExtForLanguage returns the file extension for a Stepik language name such
// as "python3.10" or "c++17". Unknown languages map to "txt".
func ExtForLanguage(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if ext, ok := langExt[l]; ok {
		return ext
	}
	// Versioned names: pick the longest known prefix ("c++17" → "c++", not "c").
	best := ""
	for name := range langExt {
		if strings.HasPrefix(l, name) && len(name) > len(best) {
			best = name
		}
	}
	if best != "" {
		return langExt[best]
	}
	return "txt"
}
