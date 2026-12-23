// Package next implements the 'stepik next' command.
package next

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/syllabus"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	nextLong = templates.LongDesc(`
		Показывает последний просмотренный шаг и первый ещё не пройденный шаг курса
		(next_step), а также первую непроверенную задачу (next_unsolved_quiz).`)

	nextExample = templates.Examples(`
		# Где я остановился в курсе
		stepik next 58852

		# То же в JSON по ссылке из браузера
		stepik next https://stepik.org/course/58852/syllabus -o json`)
)

// Result is the output of 'stepik next'.
type Result struct {
	Course       string   `json:"course"`
	CourseID     int      `json:"course_id"`
	Complete     bool     `json:"course_complete"`
	LastViewed   *StepRef `json:"last_viewed_step,omitempty"`
	Next         *StepRef `json:"next_step,omitempty"`
	NextUnsolved *StepRef `json:"next_unsolved_quiz,omitempty"`
}

// StepRef points to a step of the course.
type StepRef struct {
	StepID   int    `json:"step_id"`
	LessonID int    `json:"lesson_id"`
	Lesson   string `json:"lesson_title,omitempty"`
	Section  string `json:"section_title,omitempty"`
	Position int    `json:"position"`
	Type     string `json:"type,omitempty"`
	URL      string `json:"url"`
}

// Options holds the parameters of 'stepik next'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	courseID int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdNext returns the 'next' command.
func NewCmdNext(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "next <course id|url>",
		Short:   "Где я остановился и какой шаг следующий",
		Long:    nextLong,
		Example: nextExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete resolves the course argument, the client and the printer.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printResult))
	return err
}

// Run finds the last viewed and the next steps and prints them.
func (o *Options) Run(ctx context.Context) error {
	tree, err := syllabus.Load(ctx, o.client, o.courseID, syllabus.Options{})
	if err != nil {
		return err
	}
	res := Result{Course: tree.Course.Title, CourseID: o.courseID, LastViewed: o.lastViewed(ctx, tree)}
	if res.Next, res.NextUnsolved, err = o.nextSteps(ctx, tree); err != nil {
		return err
	}
	res.Complete = res.Next == nil
	return o.printer.PrintObj(res, o.Out)
}

// lastViewed returns the last step the user viewed. It is best effort: lookup
// failures yield nil.
func (o *Options) lastViewed(ctx context.Context, tree *syllabus.Course) *StepRef {
	if tree.Course.LastStep == "" {
		return nil
	}
	ls, err := stepik.Get[stepik.LastStep](ctx, o.client, tree.Course.LastStep)
	if err != nil || ls.Step == 0 {
		return nil
	}
	st, err := stepik.Get[stepik.Step](ctx, o.client, ls.Step)
	if err != nil {
		return nil
	}
	ref := &StepRef{StepID: st.ID, LessonID: st.Lesson, Position: st.Position, Type: st.Block.Name, URL: stepik.StepURL(st.Lesson, st.Position)}
	if s, l, ok := tree.FindLesson(st.Lesson); ok {
		ref.Lesson, ref.Section = l.Lesson.Title, s.Section.Title
	}
	return ref
}

// nextSteps walks the lessons in order, loading the steps of unfinished ones
// only, until both the first unpassed step and the first unpassed quiz are found.
func (o *Options) nextSteps(ctx context.Context, tree *syllabus.Course) (next, quiz *StepRef, err error) {
	for _, s := range tree.Sections {
		for _, l := range s.Lessons {
			if l.Done() {
				continue
			}
			steps, err := o.lessonSteps(ctx, l.Lesson)
			if err != nil {
				return nil, nil, err
			}
			for _, st := range steps {
				if st.Passed() {
					continue
				}
				ref := &StepRef{
					StepID: st.Step.ID, LessonID: l.Lesson.ID, Lesson: l.Lesson.Title, Section: s.Section.Title,
					Position: st.Step.Position, Type: st.Step.Block.Name, URL: stepik.StepURL(l.Lesson.ID, st.Step.Position),
				}
				if next == nil {
					next = ref
				}
				if quiz == nil && st.Step.IsQuiz() {
					quiz = ref
				}
				if next != nil && quiz != nil {
					return next, quiz, nil
				}
			}
		}
	}
	return next, quiz, nil
}

func (o *Options) lessonSteps(ctx context.Context, l stepik.Lesson) ([]syllabus.Step, error) {
	steps, err := stepik.LessonSteps(ctx, o.client, &l)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(steps))
	for _, st := range steps {
		ids = append(ids, st.Progress)
	}
	progress, err := stepik.Progresses(ctx, o.client, ids)
	if err != nil {
		return nil, err
	}
	out := make([]syllabus.Step, 0, len(steps))
	for _, st := range steps {
		out = append(out, syllabus.Step{Step: st, Progress: progress[st.Progress]})
	}
	return out, nil
}

func printResult(r Result, w io.Writer) error {
	fmt.Fprintf(w, "Курс: %s (id %d)\n", r.Course, r.CourseID)
	printRef(w, "Последний просмотренный", r.LastViewed)
	if r.Complete {
		_, err := fmt.Fprintln(w, "Курс пройден полностью 🎉")
		return err
	}
	printRef(w, "Следующий шаг", r.Next)
	printRef(w, "Следующая нерешённая задача", r.NextUnsolved)
	return nil
}

func printRef(w io.Writer, label string, r *StepRef) {
	if r == nil {
		return
	}
	fmt.Fprintf(w, "%s: %s / %s — шаг %d (%s)\n  step id %d  %s\n", label, r.Section, r.Lesson, r.Position, r.Type, r.StepID, r.URL)
}
