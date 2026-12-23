package download

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/filename"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/syllabus"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	lessonExample = templates.Examples(`
		# Текст и субтитры урока
		stepik download lesson https://stepik.org/lesson/58852/step/1

		# Урок вместе с видео в 1080p
		stepik download lesson 58852 --videos --quality 1080`)

	courseExample = templates.Examples(`
		# Весь курс без видео
		stepik download course https://stepik.org/course/58852

		# Только теория и видео, в свой каталог
		stepik download course 58852 --videos --theory-only --dir ~/stepik/sql`)
)

// LessonOptions holds the parameters of 'stepik download lesson'.
type LessonOptions struct {
	*Options
	lessonID int
}

func newCmdLesson(f cmdutil.Factory, parent *Options) *cobra.Command {
	o := &LessonOptions{Options: parent}
	cmd := &cobra.Command{
		Use:     "lesson <id|url>",
		Short:   "Скачать один урок",
		Example: lessonExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на урок"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *LessonOptions) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.lessonID, err = resolve.Lesson(args[0]); err != nil {
		return err
	}
	return o.Options.Complete(f)
}

// Run downloads the lesson.
func (o *LessonOptions) Run(ctx context.Context) error {
	l, err := stepik.Get[stepik.Lesson](ctx, o.client, o.lessonID)
	if err != nil {
		return err
	}
	steps, err := stepik.LessonSteps(ctx, o.client, l)
	if err != nil {
		return err
	}
	dir := o.Dir
	if dir == "" {
		dir = fmt.Sprintf("%d_%s", l.ID, filename.Sanitize(l.Title, maxNameRunes))
	}
	return o.run(ctx, dir, func(ctx context.Context, d *downloader) error {
		return d.lesson(ctx, *l, steps, dir)
	})
}

// CourseOptions holds the parameters of 'stepik download course'.
type CourseOptions struct {
	*Options
	courseID int
}

func newCmdCourse(f cmdutil.Factory, parent *Options) *cobra.Command {
	o := &CourseOptions{Options: parent}
	cmd := &cobra.Command{
		Use:     "course <id|url>",
		Short:   "Скачать весь курс",
		Example: courseExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *CourseOptions) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	return o.Options.Complete(f)
}

// Run downloads every lesson of the course.
func (o *CourseOptions) Run(ctx context.Context) error {
	course, err := syllabus.Load(ctx, o.client, o.courseID, syllabus.Options{WithSteps: true})
	if err != nil {
		return err
	}
	dir := o.Dir
	if dir == "" {
		dir = fmt.Sprintf("%d_%s", o.courseID, filename.Sanitize(course.Course.Title, maxNameRunes))
	}
	return o.run(ctx, dir, func(ctx context.Context, d *downloader) error {
		for si, s := range course.Sections {
			for li, l := range s.Lessons {
				steps := make([]stepik.Step, 0, len(l.Steps))
				for _, st := range l.Steps {
					steps = append(steps, st.Step)
				}
				p := lessonDir(dir, si, s.Section.Title, li, l.Lesson.Title)
				if err := d.lesson(ctx, l.Lesson, steps, p); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
