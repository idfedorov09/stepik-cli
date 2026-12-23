// Package syllabus assembles the structure of a course (sections → lessons →
// steps) together with the learner's progress on every node.
package syllabus

import (
	"context"

	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

// Course is a course tree annotated with progress.
type Course struct {
	Course   *stepik.Course
	Progress *stepik.Progress
	Sections []Section
}

// Section is a course section with its lessons.
type Section struct {
	Section  stepik.Section
	Progress *stepik.Progress
	Lessons  []Lesson
}

// Lesson is a lesson as placed in a course, optionally with its steps.
type Lesson struct {
	Unit     stepik.Unit
	Lesson   stepik.Lesson
	Progress *stepik.Progress
	Steps    []Step
}

// Done reports whether every step of the lesson is passed.
func (l Lesson) Done() bool {
	return l.Progress != nil && l.Progress.NSteps > 0 && l.Progress.NStepsPassed >= l.Progress.NSteps
}

// Step is a step with the learner's progress.
type Step struct {
	Step     stepik.Step
	Progress *stepik.Progress
}

// Passed reports whether the step is passed.
func (s Step) Passed() bool { return s.Progress != nil && s.Progress.IsPassed }

// Options control how much of the tree is loaded.
type Options struct {
	// WithSteps loads the steps of every lesson. It costs extra requests.
	WithSteps bool
}

// Load fetches the course tree. Requests for each level are batched.
func Load(ctx context.Context, c *stepik.Client, courseID int, opts Options) (*Course, error) {
	course, err := stepik.Get[stepik.Course](ctx, c, courseID)
	if err != nil {
		return nil, err
	}
	sections, err := stepik.GetMany[stepik.Section](ctx, c, course.Sections)
	if err != nil {
		return nil, err
	}
	sectionByID := indexBy(sections, func(s stepik.Section) int { return s.ID })

	var unitIDs []int
	for _, id := range course.Sections {
		unitIDs = append(unitIDs, sectionByID[id].Units...)
	}
	units, err := stepik.GetMany[stepik.Unit](ctx, c, unitIDs)
	if err != nil {
		return nil, err
	}
	unitByID := indexBy(units, func(u stepik.Unit) int { return u.ID })

	lessonIDs := make([]int, 0, len(units))
	for _, u := range units {
		lessonIDs = append(lessonIDs, u.Lesson)
	}
	lessons, err := stepik.GetMany[stepik.Lesson](ctx, c, lessonIDs)
	if err != nil {
		return nil, err
	}
	lessonByID := indexBy(lessons, func(l stepik.Lesson) int { return l.ID })

	var steps []stepik.Step
	if opts.WithSteps {
		var stepIDs []int
		for _, l := range lessons {
			stepIDs = append(stepIDs, l.Steps...)
		}
		if steps, err = stepik.GetMany[stepik.Step](ctx, c, stepIDs); err != nil {
			return nil, err
		}
	}
	stepByID := indexBy(steps, func(s stepik.Step) int { return s.ID })

	progressIDs := []string{course.Progress}
	for _, s := range sections {
		progressIDs = append(progressIDs, s.Progress)
	}
	for _, l := range lessons {
		progressIDs = append(progressIDs, l.Progress)
	}
	for _, s := range steps {
		progressIDs = append(progressIDs, s.Progress)
	}
	progress, err := stepik.Progresses(ctx, c, progressIDs)
	if err != nil {
		return nil, err
	}

	tree := &Course{Course: course, Progress: progress[course.Progress]}
	for _, sid := range course.Sections {
		sec, ok := sectionByID[sid]
		if !ok {
			continue
		}
		sn := Section{Section: sec, Progress: progress[sec.Progress]}
		for _, uid := range sec.Units {
			u, ok := unitByID[uid]
			if !ok {
				continue
			}
			l, ok := lessonByID[u.Lesson]
			if !ok {
				continue
			}
			ln := Lesson{Unit: u, Lesson: l, Progress: progress[l.Progress]}
			for _, stid := range l.Steps {
				if st, ok := stepByID[stid]; ok {
					ln.Steps = append(ln.Steps, Step{Step: st, Progress: progress[st.Progress]})
				}
			}
			sn.Lessons = append(sn.Lessons, ln)
		}
		tree.Sections = append(tree.Sections, sn)
	}
	return tree, nil
}

// FindLesson returns the section and lesson nodes for a lesson id.
func (c *Course) FindLesson(lessonID int) (*Section, *Lesson, bool) {
	for i := range c.Sections {
		for j := range c.Sections[i].Lessons {
			if c.Sections[i].Lessons[j].Lesson.ID == lessonID {
				return &c.Sections[i], &c.Sections[i].Lessons[j], true
			}
		}
	}
	return nil, nil, false
}

func indexBy[T any](items []T, key func(T) int) map[int]T {
	m := make(map[int]T, len(items))
	for _, it := range items {
		m[key(it)] = it
	}
	return m
}
