// Package resolve разбирает ссылки и идентификаторы Stepik.
package resolve

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type Kind int

const (
	KindUnknown Kind = iota
	KindCourse
	KindLesson
	KindStep       // ID — реальный step id
	KindLessonStep // ID — lesson id, Pos — позиция шага в уроке
)

// Ref — разобранная ссылка.
type Ref struct {
	Kind Kind
	ID   int
	Pos  int
}

var trailID = regexp.MustCompile(`(\d+)$`)

func slugID(seg string) (int, bool) {
	seg, _ = url.PathUnescape(seg)
	m := trailID.FindStringSubmatch(seg)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, true
}

// Parse разбирает число или URL Stepik:
//
//	58852
//	https://stepik.org/course/Slug-58852/syllabus
//	https://stepik.org/lesson/Slug-290248/step/3?unit=271724
//	https://stepik.org/lesson/290248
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
		return Ref{}, fmt.Errorf("не удалось разобрать %q как id или ссылку Stepik", s)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, p := range parts {
		switch p {
		case "course", "lesson":
			if i+1 >= len(parts) {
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
				pos, err := strconv.Atoi(parts[i+3])
				if err == nil {
					return Ref{Kind: KindLessonStep, ID: id, Pos: pos}, nil
				}
			}
			return Ref{Kind: KindLesson, ID: id}, nil
		}
	}
	return Ref{}, fmt.Errorf("не удалось найти course/lesson в ссылке %q", s)
}

// Course возвращает id курса из числа или ссылки.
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

// Lesson возвращает id урока из числа или ссылки (в т.ч. ссылки на шаг).
func Lesson(s string) (int, error) {
	r, err := Parse(s)
	if err != nil {
		return 0, err
	}
	switch r.Kind {
	case KindUnknown, KindLesson, KindLessonStep:
		return r.ID, nil
	}
	return 0, fmt.Errorf("%q — не ссылка на урок", s)
}
