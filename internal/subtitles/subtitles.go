// Package subtitles converts WebVTT/SRT subtitle files to plain text.
package subtitles

import (
	"regexp"
	"strings"
)

var (
	cueTiming = regexp.MustCompile(`^\d{1,2}:\d{2}(:\d{2})?[.,]\d{3}\s+-->`)
	cueNumber = regexp.MustCompile(`^\d+$`)
	markupTag = regexp.MustCompile(`<[^>]+>`)
)

// headerPrefixes start WebVTT lines that carry no spoken text.
var headerPrefixes = []string{"WEBVTT", "NOTE", "Kind:", "Language:"}

// PlainText returns the spoken text of a subtitle file as a single paragraph.
// Timings, cue numbers, headers and markup are dropped, and consecutive
// duplicate lines (common in auto-generated captions) are collapsed.
func PlainText(raw string) string {
	var out []string
	last := ""
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || cueTiming.MatchString(line) || cueNumber.MatchString(line) || isHeader(line) {
			continue
		}
		line = strings.TrimSpace(markupTag.ReplaceAllString(line, ""))
		if line != "" && line != last {
			out = append(out, line)
			last = line
		}
	}
	return strings.Join(out, " ")
}

func isHeader(line string) bool {
	for _, p := range headerPrefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}
