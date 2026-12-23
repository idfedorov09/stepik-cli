// Package humanize formats values for human-readable command output.
package humanize

import (
	"math"
	"strings"
	"time"
)

var timeLayouts = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999Z"}

// Time formats an API timestamp in local time as "2006-01-02 15:04".
// Empty input yields "-"; unparsable input is returned unchanged.
func Time(s string) string {
	if s == "" {
		return "-"
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Local().Format("2006-01-02 15:04")
		}
	}
	return s
}

// Truncate collapses whitespace in s and shortens it to at most n runes,
// marking the cut with an ellipsis.
func Truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Percent returns part/whole as a percentage rounded to one decimal place.
// A non-positive whole yields 0.
func Percent(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return math.Round(part/whole*1000) / 10
}

// Mark returns a completion glyph: done, partially done or not started.
func Mark(passed, total int) string {
	switch {
	case total > 0 && passed >= total:
		return "✓"
	case passed > 0:
		return "◐"
	default:
		return "○"
	}
}

// Check returns "✓" for true and "○" for false.
func Check(done bool) string {
	if done {
		return "✓"
	}
	return "○"
}
