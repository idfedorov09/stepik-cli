package util

import (
	"context"
	"fmt"

	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

// ResolveStep turns a step id or a browser URL into a step. In a URL like
// https://stepik.org/lesson/58852/step/3 the trailing number is the position of
// the step within the lesson, not its id.
func ResolveStep(ctx context.Context, c *stepik.Client, s string) (*stepik.Step, error) {
	ref, err := resolve.Parse(s)
	if err != nil {
		return nil, err
	}
	switch ref.Kind {
	case resolve.KindLessonStep:
		l, err := stepik.Get[stepik.Lesson](ctx, c, ref.ID)
		if err != nil {
			return nil, err
		}
		if ref.Pos < 1 || ref.Pos > len(l.Steps) {
			return nil, fmt.Errorf("в уроке %d нет шага %d (всего %d)", ref.ID, ref.Pos, len(l.Steps))
		}
		return stepik.Get[stepik.Step](ctx, c, l.Steps[ref.Pos-1])
	case resolve.KindUnknown:
		return stepik.Get[stepik.Step](ctx, c, ref.ID)
	default:
		return nil, fmt.Errorf("%q — не ссылка на шаг", s)
	}
}
