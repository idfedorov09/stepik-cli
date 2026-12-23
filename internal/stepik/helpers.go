package stepik

import (
	"context"
	"errors"
	"fmt"
)

// CourseURL returns the web URL of a course.
func CourseURL(id int) string { return fmt.Sprintf("%s/course/%d", DefaultBaseURL, id) }

// LessonURL returns the web URL of a lesson.
func LessonURL(id int) string { return fmt.Sprintf("%s/lesson/%d", DefaultBaseURL, id) }

// StepURL returns the web URL of the step at position (1-based) in a lesson.
func StepURL(lesson, position int) string {
	return fmt.Sprintf("%s/lesson/%d/step/%d", DefaultBaseURL, lesson, position)
}

// UserURL returns the web URL of a user profile.
func UserURL(id int) string { return fmt.Sprintf("%s/users/%d", DefaultBaseURL, id) }

// CurrentUserID returns the id of the user the client is authenticated as.
func CurrentUserID(ctx context.Context, c *Client) (int, error) {
	s, err := Get[Stepics](ctx, c, 1)
	if err != nil {
		return 0, err
	}
	if s.User == 0 {
		return 0, ErrGuest
	}
	return s.User, nil
}

// ErrGuest is returned when the API treats the request as anonymous.
var ErrGuest = errors.New("API считает запрос гостевым: токен недействителен, выполните `stepik auth login`")

// Progresses fetches progress objects by id and indexes them by id.
// Empty ids are ignored.
func Progresses(ctx context.Context, c *Client, ids []string) (map[string]*Progress, error) {
	ps, err := GetMany[Progress](ctx, c, ids)
	if err != nil {
		return nil, err
	}
	m := make(map[string]*Progress, len(ps))
	for i := range ps {
		m[ps[i].ID] = &ps[i]
	}
	return m, nil
}

// UserNames fetches user profiles and returns their full names indexed by id.
// Lookup failures are not fatal: missing names are simply absent.
func UserNames(ctx context.Context, c *Client, ids []int) map[int]string {
	names := map[int]string{}
	users, err := GetMany[User](ctx, c, ids)
	if err != nil {
		return names
	}
	for _, u := range users {
		names[u.ID] = u.FullName
	}
	return names
}

// LessonSteps returns the steps of a lesson in lesson order.
func LessonSteps(ctx context.Context, c *Client, l *Lesson) ([]Step, error) {
	steps, err := GetMany[Step](ctx, c, l.Steps)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]Step, len(steps))
	for _, s := range steps {
		byID[s.ID] = s
	}
	ordered := make([]Step, 0, len(l.Steps))
	for _, id := range l.Steps {
		if s, ok := byID[id]; ok {
			ordered = append(ordered, s)
		}
	}
	return ordered, nil
}
