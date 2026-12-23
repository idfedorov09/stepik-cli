// Package lesson implements the 'stepik lesson' command.
package lesson

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	lessonLong = templates.LongDesc(`
		Список шагов урока с типом, баллами и отметкой о прохождении.
		Принимает id урока, ссылку на урок или ссылку на любой его шаг.`)

	lessonExample = templates.Examples(`
		# Шаги урока
		stepik lesson 290248

		# Урок по ссылке на шаг, в JSON
		stepik lesson https://stepik.org/lesson/290248/step/3 -o json`)
)

// Progress summarizes the learner's progress on the lesson.
type Progress struct {
	Passed  int     `json:"steps_passed"`
	Total   int     `json:"steps_total"`
	Score   float64 `json:"score"`
	Cost    float64 `json:"cost"`
	Percent float64 `json:"percent"`
}

// Step is a step of the lesson in the output.
type Step struct {
	ID       int     `json:"id"`
	Position int     `json:"position"`
	Type     string  `json:"type"`
	Passed   bool    `json:"passed"`
	Score    float64 `json:"score"`
	Cost     float64 `json:"cost"`
	URL      string  `json:"url"`
}

// Lesson is the output of 'stepik lesson'.
type Lesson struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	Minutes  int       `json:"estimated_minutes,omitempty"`
	Progress *Progress `json:"progress,omitempty"`
	Steps    []Step    `json:"steps"`
}

// Options holds the parameters of 'stepik lesson'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	lessonID int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdLesson returns the 'lesson' command.
func NewCmdLesson(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "lesson <id|url>",
		Short:   "Урок: список шагов с типами и моим статусом",
		Long:    lessonLong,
		Example: lessonExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на урок"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete resolves the lesson argument, the client and the printer.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.lessonID, err = resolve.Lesson(args[0]); err != nil {
		return err
	}
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printLesson))
	return err
}

// Run fetches the lesson with its steps and prints it.
func (o *Options) Run(ctx context.Context) error {
	l, err := stepik.Get[stepik.Lesson](ctx, o.client, o.lessonID)
	if err != nil {
		return err
	}
	steps, err := stepik.LessonSteps(ctx, o.client, l)
	if err != nil {
		return err
	}
	ids := []string{l.Progress}
	for _, s := range steps {
		ids = append(ids, s.Progress)
	}
	progress, err := stepik.Progresses(ctx, o.client, ids)
	if err != nil {
		return err
	}
	out := Lesson{
		ID: l.ID, Title: l.Title, URL: stepik.LessonURL(l.ID), Minutes: l.TimeToComplete / 60,
		Progress: newProgress(progress[l.Progress]), Steps: []Step{},
	}
	for _, s := range steps {
		out.Steps = append(out.Steps, newStep(s, progress[s.Progress]))
	}
	return o.printer.PrintObj(out, o.Out)
}

func newProgress(p *stepik.Progress) *Progress {
	if p == nil {
		return nil
	}
	score, cost := float64(p.Score), float64(p.Cost)
	return &Progress{Passed: p.NStepsPassed, Total: p.NSteps, Score: score, Cost: cost, Percent: humanize.Percent(score, cost)}
}

func newStep(s stepik.Step, p *stepik.Progress) Step {
	out := Step{ID: s.ID, Position: s.Position, Type: s.Block.Name, URL: stepik.StepURL(s.Lesson, s.Position)}
	if p != nil {
		out.Passed, out.Score, out.Cost = p.IsPassed, float64(p.Score), float64(p.Cost)
	}
	return out
}

func printLesson(l Lesson, w io.Writer) error {
	fmt.Fprintf(w, "%s (id %d)\n%s\n", l.Title, l.ID, l.URL)
	if p := l.Progress; p != nil {
		fmt.Fprintf(w, "Прогресс: %d/%d шагов\n", p.Passed, p.Total)
	}
	for _, s := range l.Steps {
		fmt.Fprintf(w, "  %s %2d  %-12s step %d  %.0f/%.0f\n", humanize.Check(s.Passed), s.Position, s.Type, s.ID, s.Score, s.Cost)
	}
	return nil
}
