// Package export implements the 'stepik export' command.
package export

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/filename"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/syllabus"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

// maxNameRunes limits the length of section and lesson directory names.
const maxNameRunes = 50

var (
	exportLong = templates.LongDesc(`
		Выгружает ваши верные решения курса в папки — для grep, git или портфолио:

		  <dir>/README.md                         программа курса
		  <dir>/01_Раздел/02_Урок/step_5_<id>.md  условие шага
		  <dir>/01_Раздел/02_Урок/step_5_<id>.py  последнее верное решение (код)
		  <dir>/.../step_3_<id>.answer.json       последний верный ответ (не-код задачи)

		Только читает данные с Stepik, ничего не отправляет.`)

	exportExample = templates.Examples(`
		# Выгрузить решения в ./stepik-course-58852
		stepik export https://stepik.org/course/58852

		# В свой каталог, 8 параллельных запросов
		stepik export 58852 --dir ~/solutions/sql --workers 8`)
)

// Result summarizes an export.
type Result struct {
	Dir                             string `json:"dir"`
	SolutionsSaved                  int    `json:"solutions_saved"`
	QuizStepsWithoutCorrectSolution int    `json:"quiz_steps_without_correct_solution"`
}

// Options holds the parameters of 'stepik export'.
type Options struct {
	Dir     string
	Workers int

	PrintFlags    *printers.PrintFlags
	printer       printers.ResourcePrinter
	client        *stepik.Client
	currentUserID func(context.Context) (int, error)
	courseID      int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Workers: 4, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdExport returns the 'export' command.
func NewCmdExport(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "export <course id|url>",
		Short:   "Выгрузить мои верные решения курса в папки (для grep, git, портфолио)",
		Long:    exportLong,
		Example: exportExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().StringVar(&o.Dir, "dir", o.Dir, "куда выгружать (по умолчанию ./stepik-course-<id>)")
	cmd.Flags().IntVar(&o.Workers, "workers", o.Workers, "параллельных запросов")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	if o.Dir == "" {
		o.Dir = fmt.Sprintf("stepik-course-%d", o.courseID)
	}
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.currentUserID = f.CurrentUserID
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printResult))
	return err
}

// Validate checks that the options are consistent.
func (o *Options) Validate(cmd *cobra.Command) error {
	if o.Workers < 1 {
		return cmdutil.UsageErrorf(cmd, "--workers должен быть не меньше 1")
	}
	return nil
}

// job is a quiz step to export into dir.
type job struct {
	dir  string
	step stepik.Step
}

// Run exports the solutions.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.currentUserID(ctx)
	if err != nil {
		return err
	}
	course, err := syllabus.Load(ctx, o.client, o.courseID, syllabus.Options{WithSteps: true})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return err
	}
	readme, jobs := o.plan(course)
	if err := os.WriteFile(filepath.Join(o.Dir, "README.md"), []byte(readme), 0o644); err != nil {
		return err
	}

	var saved, skipped atomic.Int32
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(o.Workers)
	for _, j := range jobs {
		g.Go(func() error {
			ok, err := o.export(gctx, uid, j)
			switch {
			case err != nil:
				return err
			case ok:
				saved.Add(1)
			default:
				skipped.Add(1)
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	res := Result{Dir: o.Dir, SolutionsSaved: int(saved.Load()), QuizStepsWithoutCorrectSolution: int(skipped.Load())}
	return o.printer.PrintObj(res, o.Out)
}

// plan returns the README with the course syllabus and the quiz steps to export.
func (o *Options) plan(course *syllabus.Course) (string, []job) {
	var readme strings.Builder
	fmt.Fprintf(&readme, "# %s\n\n%s\n", course.Course.Title, stepik.CourseURL(o.courseID))
	var jobs []job
	for si, s := range course.Sections {
		fmt.Fprintf(&readme, "\n## %d. %s\n", s.Section.Position, s.Section.Title)
		for li, l := range s.Lessons {
			fmt.Fprintf(&readme, "- %s (lesson %d)\n", l.Lesson.Title, l.Lesson.ID)
			dir := filepath.Join(o.Dir,
				fmt.Sprintf("%02d_%s", si+1, filename.Sanitize(s.Section.Title, maxNameRunes)),
				fmt.Sprintf("%02d_%s", li+1, filename.Sanitize(l.Lesson.Title, maxNameRunes)))
			for _, st := range l.Steps {
				if st.Step.IsQuiz() {
					jobs = append(jobs, job{dir: dir, step: st.Step})
				}
			}
		}
	}
	return readme.String(), jobs
}

// export saves the statement and the latest correct solution of a step. It
// reports false if the user has no correct solution.
func (o *Options) export(ctx context.Context, uid int, j job) (bool, error) {
	subs, err := stepik.ListSubmissions(ctx, o.client, stepik.SubmissionFilter{
		User: uid, Step: j.step.ID, Status: stepik.StatusCorrect, Limit: 1,
	})
	if err != nil || len(subs) == 0 {
		return false, err
	}
	if err := os.MkdirAll(j.dir, 0o755); err != nil {
		return false, err
	}
	st := j.step
	base := filepath.Join(j.dir, fmt.Sprintf("step_%d_%d", st.Position, st.ID))
	md := fmt.Sprintf("# Шаг %d.%d (%s)\n\n%s\n\n%s\n", st.Lesson, st.Position, st.Block.Name,
		stepik.StepURL(st.Lesson, st.Position), htmlmd.Convert(st.Block.Text))
	if err := os.WriteFile(base+".md", []byte(md), 0o644); err != nil {
		return false, err
	}
	if code, lang, ok := subs[0].CodeReply(); ok {
		err = os.WriteFile(base+"."+filename.ExtForLanguage(lang), []byte(code), 0o644)
	} else {
		err = os.WriteFile(base+".answer.json", subs[0].Reply, 0o644)
	}
	return err == nil, err
}

func printResult(r Result, w io.Writer) error {
	_, err := fmt.Fprintf(w, "Готово: %s\nСохранено решений: %d, задач без верного решения: %d\n",
		r.Dir, r.SolutionsSaved, r.QuizStepsWithoutCorrectSolution)
	return err
}
