// Package submissions implements the 'stepik submissions' command.
package submissions

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

// lessonConcurrency limits parallel per-step requests in --lesson mode.
const lessonConcurrency = 4

var (
	submissionsLong = templates.LongDesc(`
		История ваших решений с кодом/ответом, статусом, баллами и подсказкой грейдера.
		Можно выбрать один шаг (--step) или все задачи урока (--lesson).`)

	submissionsExample = templates.Examples(`
		# Решения одного шага по ссылке из браузера
		stepik submissions --step https://stepik.org/lesson/58852/step/3

		# Решения всех задач урока
		stepik submissions --lesson 290248

		# Неверные решения шага вместе с кодом
		stepik submissions --step 1015803 --status wrong --code`)
)

// View is one submission in the output.
type View struct {
	ID       int             `json:"id"`
	StepID   int             `json:"step_id"`
	Time     string          `json:"time"`
	Status   string          `json:"status"`
	Score    float64         `json:"score"`
	Hint     string          `json:"hint,omitempty"`
	Feedback json.RawMessage `json:"feedback,omitempty"`
	Language string          `json:"language,omitempty"`
	Code     string          `json:"code,omitempty"`
	Reply    json.RawMessage `json:"reply,omitempty"`
	Dataset  json.RawMessage `json:"attempt_dataset,omitempty"`
}

// NewView converts a submission and its attempt (which may be nil) into a
// View. The attempt dataset is included only when withDataset is set.
func NewView(s stepik.Submission, a *stepik.Attempt, withDataset bool) View {
	v := View{ID: s.ID, Time: s.Time, Status: s.Status, Score: float64(s.Score), Hint: s.Hint}
	if present(s.Feedback) && string(s.Feedback) != `""` {
		v.Feedback = s.Feedback
	}
	if a != nil {
		v.StepID = a.Step
		if withDataset {
			v.Dataset = a.Dataset
		}
	}
	if code, lang, ok := s.CodeReply(); ok {
		v.Language, v.Code = lang, code
	} else if present(s.Reply) {
		v.Reply = s.Reply
	}
	return v
}

func present(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null"
}

// PrintDetail writes a submission with its hint, feedback and code or answer.
func PrintDetail(w io.Writer, v View) {
	fmt.Fprintf(w, "\n--- решение %d (шаг %d) %s: %s, %.0f баллов ---\n",
		v.ID, v.StepID, humanize.Time(v.Time), v.Status, v.Score)
	if v.Hint != "" {
		fmt.Fprintf(w, "Подсказка грейдера: %s\n", v.Hint)
	}
	if len(v.Feedback) > 0 {
		fmt.Fprintf(w, "Feedback: %s\n", v.Feedback)
	}
	if v.Code != "" {
		fmt.Fprintf(w, "```%s\n%s\n```\n", v.Language, strings.TrimRight(v.Code, "\n"))
	} else if len(v.Reply) > 0 {
		fmt.Fprintf(w, "Ответ: %s\n", v.Reply)
	}
}

// Options holds the parameters of 'stepik submissions'.
type Options struct {
	Step     string
	Lesson   string
	Status   string
	Limit    int
	ShowCode bool

	PrintFlags    *printers.PrintFlags
	printer       printers.ResourcePrinter
	client        *stepik.Client
	currentUserID func(context.Context) (int, error)
	lessonID      int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Limit: 20, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdSubmissions returns the 'submissions' command.
func NewCmdSubmissions(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "submissions",
		Short:   "Мои отправленные решения (по шагу или уроку)",
		Long:    submissionsLong,
		Example: submissionsExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().StringVar(&o.Step, "step", o.Step, "шаг: id или ссылка")
	cmd.Flags().StringVar(&o.Lesson, "lesson", o.Lesson, "урок: id или ссылка (все задачи урока)")
	cmd.Flags().StringVar(&o.Status, "status", o.Status, "фильтр по статусу: correct|wrong")
	cmd.Flags().IntVar(&o.Limit, "limit", o.Limit, "максимум решений")
	cmd.Flags().BoolVar(&o.ShowCode, "code", o.ShowCode, "показать код/ответ каждого решения")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Validate checks that the options are consistent.
func (o *Options) Validate(cmd *cobra.Command) error {
	if o.Step != "" && o.Lesson != "" {
		return cmdutil.UsageErrorf(cmd, "--step и --lesson несовместимы")
	}
	switch o.Status {
	case "", stepik.StatusCorrect, stepik.StatusWrong:
		return nil
	default:
		return cmdutil.UsageErrorf(cmd, "неизвестный статус %q, допустимы: correct, wrong", o.Status)
	}
}

// Complete fills in fields derived from the factory and flags.
func (o *Options) Complete(f cmdutil.Factory) error {
	var err error
	if o.Lesson != "" {
		if o.lessonID, err = resolve.Lesson(o.Lesson); err != nil {
			return err
		}
	}
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.currentUserID = f.CurrentUserID
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(o.printViews))
	return err
}

// Run lists the submissions.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.currentUserID(ctx)
	if err != nil {
		return err
	}
	subs, err := o.submissions(ctx, uid)
	if err != nil {
		return err
	}
	attempts, err := stepik.AttemptsOf(ctx, o.client, subs)
	if err != nil {
		return err
	}
	views := make([]View, 0, len(subs))
	for _, s := range subs {
		views = append(views, NewView(s, attempts[s.Attempt], false))
	}
	return o.printer.PrintObj(views, o.Out)
}

func (o *Options) filter(uid, step int) stepik.SubmissionFilter {
	return stepik.SubmissionFilter{User: uid, Step: step, Status: o.Status, Limit: o.Limit}
}

func (o *Options) submissions(ctx context.Context, uid int) ([]stepik.Submission, error) {
	switch {
	case o.Step != "":
		st, err := cmdutil.ResolveStep(ctx, o.client, o.Step)
		if err != nil {
			return nil, err
		}
		return stepik.ListSubmissions(ctx, o.client, o.filter(uid, st.ID))
	case o.lessonID != 0:
		return o.lessonSubmissions(ctx, uid)
	default:
		subs, err := stepik.ListSubmissions(ctx, o.client, o.filter(uid, 0))
		if err != nil {
			return nil, fmt.Errorf("глобальная лента решений недоступна (%w); укажите --step или --lesson", err)
		}
		return subs, nil
	}
}

// lessonSubmissions merges the submissions of every quiz step of the lesson,
// newest first.
func (o *Options) lessonSubmissions(ctx context.Context, uid int) ([]stepik.Submission, error) {
	l, err := stepik.Get[stepik.Lesson](ctx, o.client, o.lessonID)
	if err != nil {
		return nil, err
	}
	steps, err := stepik.LessonSteps(ctx, o.client, l)
	if err != nil {
		return nil, err
	}
	var quiz []stepik.Step
	for _, s := range steps {
		if s.IsQuiz() {
			quiz = append(quiz, s)
		}
	}
	perStep := make([][]stepik.Submission, len(quiz))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(lessonConcurrency)
	for i, s := range quiz {
		g.Go(func() error {
			var err error
			perStep[i], err = stepik.ListSubmissions(gctx, o.client, o.filter(uid, s.ID))
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var subs []stepik.Submission
	for _, r := range perStep {
		subs = append(subs, r...)
	}
	sort.SliceStable(subs, func(i, j int) bool { return subs[i].Time > subs[j].Time })
	if o.Limit > 0 && len(subs) > o.Limit {
		subs = subs[:o.Limit]
	}
	return subs, nil
}

func (o *Options) printViews(views []View, w io.Writer) error {
	if len(views) == 0 {
		_, err := fmt.Fprintln(w, "Решений не найдено.")
		return err
	}
	tw := printers.GetNewTabWriter(w)
	fmt.Fprintln(tw, "ID\tSTEP\tВРЕМЯ\tСТАТУС\tБАЛЛ\tЯЗЫК\tПОДСКАЗКА")
	for _, v := range views {
		fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%.0f\t%s\t%s\n", v.ID, v.StepID, humanize.Time(v.Time),
			v.Status, v.Score, v.Language, humanize.Truncate(v.Hint, 50))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if o.ShowCode {
		for _, v := range views {
			PrintDetail(w, v)
		}
	}
	return nil
}
