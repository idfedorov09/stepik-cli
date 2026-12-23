// Package resolve parses Stepik identifiers and browser URLs.
//
// Users and agents can pass either a numeric id or a URL copied from the
// browser wherever a course, lesson or step is expected.
package resolve

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Kind is the kind of object a Ref points to.
type Kind int

// Kinds of references.
const (
	// KindUnknown is a bare number; its meaning depends on the caller.
	KindUnknown Kind = iota
	// KindCourse is a course URL; ID is the course id.
	KindCourse
	// KindLesson is a lesson URL; ID is the lesson id.
	KindLesson
	// KindLessonStep is a step URL; ID is the lesson id and Pos the 1-based
	// position of the step in the lesson (not a step id).
	KindLessonStep
)

// Ref is a parsed reference.
type Ref struct {
	Kind Kind
	ID   int
	Pos  int
}

var trailingID = regexp.MustCompile(`(\d+)$`)

// slugID extracts the id from a path segment such as "Some-Title-58852".
func slugID(seg string) (int, bool) {
	if unescaped, err := url.PathUnescape(seg); err == nil {
		seg = unescaped
	}
	m := trailingID.FindStringSubmatch(seg)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// Parse parses a number or a Stepik URL:
//
//	58852
//	https://stepik.org/course/Slug-58852/syllabus
//	https://stepik.org/lesson/Slug-290248/step/3?unit=271724
//	stepik.org/lesson/290248
func Parse(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return Ref{Kind: KindUnknown, ID: n}, nil
	}
	if !strings.Contains(s, "://") && strings.HasPrefix(s, "stepik.org") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Path == "" {
		return Ref{}, fmt.Errorf("%q не похоже на id или ссылку Stepik", s)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, p := range parts {
		if (p != "course" && p != "lesson") || i+1 >= len(parts) {
			continue
		}
		id, ok := slugID(parts[i+1])
		if !ok {
			continue
		}
		if p == "course" {
			return Ref{Kind: KindCourse, ID: id}, nil
		}
		if i+3 < len(parts) && parts[i+2] == "step" {
			if pos, err := strconv.Atoi(parts[i+3]); err == nil {
				return Ref{Kind: KindLessonStep, ID: id, Pos: pos}, nil
			}
		}
		return Ref{Kind: KindLesson, ID: id}, nil
	}
	return Ref{}, fmt.Errorf("в ссылке %q нет course или lesson", s)
}

// Course returns the course id from a number or a course URL.
func Course(s string) (int, error) {
	r, err := Parse(s)
	if err != nil {
		return 0, err
	}
	if r.Kind != KindUnknown && r.Kind != KindCourse {
		return 0, fmt.Errorf("%q — не ссылка на курс", s)
	}
	return r.ID, nil
}

// Lesson returns the lesson id from a number, a lesson URL or a step URL.
func Lesson(s string) (int, error) {
	r, err := Parse(s)
	if err != nil {
		return 0, err
	}
	switch r.Kind {
	case KindUnknown, KindLesson, KindLessonStep:
		return r.ID, nil
	default:
		return 0, fmt.Errorf("%q — не ссылка на урок", s)
	}
}
