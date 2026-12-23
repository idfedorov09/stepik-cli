// Package course implements the 'stepik course' command.
package course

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
	"github.com/idfedorov09/stepik-cli/internal/syllabus"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	courseLong = templates.LongDesc(`
		Дерево курса (раздел → урок [→ шаг]) с прогрессом по каждому узлу.
		По умолчанию — до уровня уроков; --steps раскрывает шаги (больше запросов).`)

	courseExample = templates.Examples(`
		# Программа курса до уровня уроков
		stepik course 58852

		# Программа с шагами по ссылке из браузера
		stepik course https://stepik.org/course/58852/syllabus --steps

		# Программа в JSON
		stepik course 58852 -o json`)
)

// Progress summarizes the learner's progress on a node.
type Progress struct {
	Passed  int     `json:"steps_passed"`
	Total   int     `json:"steps_total"`
	Score   float64 `json:"score"`
	Cost    float64 `json:"cost"`
	Percent float64 `json:"percent"`
}

// Step is a step of a lesson in the output.
type Step struct {
	ID       int     `json:"id"`
	Position int     `json:"position"`
	Type     string  `json:"type"`
	Passed   bool    `json:"passed"`
	Score    float64 `json:"score"`
	Cost     float64 `json:"cost"`
	URL      string  `json:"url"`
}

// Lesson is a lesson of a section in the output.
type Lesson struct {
	ID     int    `json:"id"`
	UnitID int    `json:"unit_id"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Passed int    `json:"steps_passed"`
	Total  int    `json:"steps_total"`
	Done   bool   `json:"done"`
	Steps  []Step `json:"steps,omitempty"`
}

// Section is a section of the course in the output.
type Section struct {
	ID           int      `json:"id"`
	Position     int      `json:"position"`
	Title        string   `json:"title"`
	IsExam       bool     `json:"is_exam,omitempty"`
	SoftDeadline string   `json:"soft_deadline,omitempty"`
	HardDeadline string   `json:"hard_deadline,omitempty"`
	Passed       int      `json:"steps_passed"`
	Total        int      `json:"steps_total"`
	Lessons      []Lesson `json:"lessons"`
}

// Course is the course tree printed by the command.
type Course struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	Enrolled bool      `json:"enrolled"`
	Progress *Progress `json:"progress,omitempty"`
	Sections []Section `json:"sections"`
}

// Options holds the parameters of 'stepik course'.
type Options struct {
	Steps bool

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

// NewCmdCourse returns the 'course' command.
func NewCmdCourse(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "course <id|url>",
		Short:   "Программа курса: разделы, уроки и мой прогресс",
		Long:    courseLong,
		Example: courseExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().BoolVar(&o.Steps, "steps", o.Steps, "раскрыть шаги внутри уроков")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete resolves the course argument, the client and the printer.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printCourse))
	return err
}

// Run loads and prints the course tree.
func (o *Options) Run(ctx context.Context) error {
	tree, err := syllabus.Load(ctx, o.client, o.courseID, syllabus.Options{WithSteps: o.Steps})
	if err != nil {
		return err
	}
	return o.printer.PrintObj(newCourse(tree), o.Out)
}

func newProgress(p *stepik.Progress) *Progress {
	if p == nil {
		return nil
	}
	score, cost := float64(p.Score), float64(p.Cost)
	return &Progress{Passed: p.NStepsPassed, Total: p.NSteps, Score: score, Cost: cost, Percent: humanize.Percent(score, cost)}
}

func newCourse(t *syllabus.Course) Course {
	c := Course{
		ID: t.Course.ID, Title: t.Course.Title, URL: stepik.CourseURL(t.Course.ID),
		Enrolled: t.Course.Enrolled(), Progress: newProgress(t.Progress), Sections: []Section{},
	}
	for _, s := range t.Sections {
		c.Sections = append(c.Sections, newSection(s))
	}
	return c
}

func newSection(s syllabus.Section) Section {
	out := Section{
		ID: s.Section.ID, Position: s.Section.Position, Title: s.Section.Title, IsExam: s.Section.IsExam,
		SoftDeadline: s.Section.SoftDeadline, HardDeadline: s.Section.HardDeadline, Lessons: []Lesson{},
	}
	if s.Progress != nil {
		out.Passed, out.Total = s.Progress.NStepsPassed, s.Progress.NSteps
	}
	for _, l := range s.Lessons {
		out.Lessons = append(out.Lessons, newLesson(l))
	}
	return out
}

func newLesson(l syllabus.Lesson) Lesson {
	out := Lesson{
		ID: l.Lesson.ID, UnitID: l.Unit.ID, Title: l.Lesson.Title,
		URL: stepik.LessonURL(l.Lesson.ID), Total: len(l.Lesson.Steps),
	}
	if l.Progress != nil {
		out.Passed, out.Total = l.Progress.NStepsPassed, l.Progress.NSteps
	}
	out.Done = out.Total > 0 && out.Passed >= out.Total
	for _, st := range l.Steps {
		out.Steps = append(out.Steps, newStep(st))
	}
	return out
}

func newStep(s syllabus.Step) Step {
	out := Step{
		ID: s.Step.ID, Position: s.Step.Position, Type: s.Step.Block.Name,
		URL: stepik.StepURL(s.Step.Lesson, s.Step.Position),
	}
	if p := s.Progress; p != nil {
		out.Passed, out.Score, out.Cost = p.IsPassed, float64(p.Score), float64(p.Cost)
	}
	return out
}

func printCourse(c Course, w io.Writer) error {
	fmt.Fprintf(w, "%s (id %d)\n%s\n", c.Title, c.ID, c.URL)
	if p := c.Progress; p != nil {
		fmt.Fprintf(w, "Прогресс: %d/%d шагов, %.0f/%.0f баллов (%.0f%%)\n", p.Passed, p.Total, p.Score, p.Cost, p.Percent)
	}
	for _, s := range c.Sections {
		fmt.Fprintf(w, "\n%s %d. %s  [%d/%d]%s\n", humanize.Mark(s.Passed, s.Total), s.Position, s.Title, s.Passed, s.Total, deadline(s))
		for _, l := range s.Lessons {
			fmt.Fprintf(w, "    %s %d  %s  [%d/%d]\n", humanize.Mark(l.Passed, l.Total), l.ID, l.Title, l.Passed, l.Total)
			for _, st := range l.Steps {
				fmt.Fprintf(w, "        %s %d.%d  step %d  (%s)\n", humanize.Check(st.Passed), l.ID, st.Position, st.ID, st.Type)
			}
		}
	}
	return nil
}

func deadline(s Section) string {
	switch {
	case s.SoftDeadline != "" && s.HardDeadline != "":
		return "  дедлайн: " + humanize.Time(s.SoftDeadline) + " / жёсткий " + humanize.Time(s.HardDeadline)
	case s.SoftDeadline != "":
		return "  дедлайн: " + humanize.Time(s.SoftDeadline)
	case s.HardDeadline != "":
		return "  дедлайн: " + humanize.Time(s.HardDeadline)
	default:
		return ""
	}
}
