// Package step implements the 'stepik step' command.
package step

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	stepLong = templates.LongDesc(`
		Подробности шага. Принимает id шага или ссылку из браузера
		(например https://stepik.org/lesson/58852/step/3 — «3» это позиция в уроке).`)

	stepExample = templates.Examples(`
		# Условие шага по ссылке из браузера
		stepik step https://stepik.org/lesson/58852/step/3

		# Шаг по id в JSON (с шаблонами кода в options.code_templates)
		stepik step 123456 -o json`)
)

// Video describes the video of a video step.
type Video struct {
	Duration  int               `json:"duration_sec"`
	URLs      map[string]string `json:"urls,omitempty"`
	Subtitles []string          `json:"subtitle_languages,omitempty"`
}

// Step is the output of 'stepik step'.
type Step struct {
	ID          int             `json:"id"`
	LessonID    int             `json:"lesson_id"`
	Lesson      string          `json:"lesson_title,omitempty"`
	Position    int             `json:"position"`
	Type        string          `json:"type"`
	URL         string          `json:"url"`
	Passed      bool            `json:"passed"`
	Score       float64         `json:"score"`
	Cost        float64         `json:"cost"`
	Text        string          `json:"text_markdown"`
	Options     json.RawMessage `json:"options,omitempty"`
	Video       *Video          `json:"video,omitempty"`
	Comments    int             `json:"comments_count"`
	CorrectPct  float64         `json:"correct_ratio_percent"`
	MaxAttempts int             `json:"max_submissions,omitempty"`
}

// Options holds the parameters of 'stepik step'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	stepRef string

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdStep returns the 'step' command.
func NewCmdStep(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "step <id|url>",
		Short:   "Шаг: условие (Markdown), тип, шаблоны кода, мой статус",
		Long:    stepLong,
		Example: stepExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на шаг"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete stores the step argument and sets up the client and the printer.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	o.stepRef = args[0]
	var err error
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printStep))
	return err
}

// Run fetches the step and prints it.
func (o *Options) Run(ctx context.Context) error {
	st, err := cmdutil.ResolveStep(ctx, o.client, o.stepRef)
	if err != nil {
		return err
	}
	out := newStep(st)
	o.addDetails(ctx, st, &out)
	return o.printer.PrintObj(out, o.Out)
}

func newStep(st *stepik.Step) Step {
	out := Step{
		ID: st.ID, LessonID: st.Lesson, Position: st.Position, Type: st.Block.Name,
		URL: stepik.StepURL(st.Lesson, st.Position), Text: htmlmd.Convert(st.Block.Text),
		Comments: st.DiscussionCount, CorrectPct: humanize.Percent(st.CorrectRatio, 1), MaxAttempts: st.MaxSubmissions,
	}
	if opts := st.Block.Options; len(opts) > 2 && string(opts) != "null" {
		out.Options = opts
	}
	if v := st.Block.Video; v != nil {
		out.Video = &Video{Duration: v.Duration, URLs: map[string]string{}}
		for _, u := range v.URLs {
			out.Video.URLs[u.Quality] = u.URL
		}
		for _, s := range st.Block.Subtitles {
			out.Video.Subtitles = append(out.Video.Subtitles, s.Language)
		}
	}
	return out
}

// addDetails fills in the lesson title and the learner's progress. It is best
// effort: lookup failures leave the fields empty.
func (o *Options) addDetails(ctx context.Context, st *stepik.Step, out *Step) {
	if l, err := stepik.Get[stepik.Lesson](ctx, o.client, st.Lesson); err == nil {
		out.Lesson = l.Title
	}
	if progress, err := stepik.Progresses(ctx, o.client, []string{st.Progress}); err == nil {
		if p := progress[st.Progress]; p != nil {
			out.Passed, out.Score, out.Cost = p.IsPassed, float64(p.Score), float64(p.Cost)
		}
	}
}

func printStep(v Step, w io.Writer) error {
	fmt.Fprintf(w, "Шаг %d.%d — %s  (step id %d)\n", v.LessonID, v.Position, v.Type, v.ID)
	if v.Lesson != "" {
		fmt.Fprintf(w, "Урок: %s\n", v.Lesson)
	}
	fmt.Fprintf(w, "%s\n", v.URL)
	status := "не решён"
	if v.Passed {
		status = "пройден"
	}
	fmt.Fprintf(w, "Статус: %s | баллы %.0f/%.0f | верно у %.1f%% | комментариев %d\n", status, v.Score, v.Cost, v.CorrectPct, v.Comments)
	if v.MaxAttempts > 0 {
		fmt.Fprintf(w, "Лимит попыток: %d\n", v.MaxAttempts)
	}
	fmt.Fprintf(w, "\n%s\n", v.Text)
	printVideo(w, v.Video)
	printCodeOptions(w, v.Options)
	return nil
}

func printVideo(w io.Writer, v *Video) {
	if v == nil {
		return
	}
	fmt.Fprintf(w, "\nВидео: %d сек, субтитры: %v\n", v.Duration, v.Subtitles)
	qualities := make([]string, 0, len(v.URLs))
	for q := range v.URLs {
		qualities = append(qualities, q)
	}
	sort.Strings(qualities)
	if len(qualities) > 0 {
		best := qualities[len(qualities)-1]
		fmt.Fprintf(w, "  %sp: %s\n", best, v.URLs[best])
	}
}

// codeOptions is the subset of programming-task options shown to humans.
type codeOptions struct {
	TimeLimit     any            `json:"execution_time_limit"`
	MemoryLimit   any            `json:"execution_memory_limit"`
	Samples       []any          `json:"samples"`
	CodeTemplates map[string]any `json:"code_templates"`
}

// printCodeOptions prints limits, samples and languages of a programming task.
// Options of other step types print nothing. Fields are typed loosely so that
// an unexpected shape of one field does not hide the others.
func printCodeOptions(w io.Writer, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var o codeOptions
	if json.Unmarshal(raw, &o) != nil {
		return
	}
	if o.TimeLimit != nil {
		fmt.Fprintf(w, "\nЛимит времени: %v c, памяти: %v МБ\n", o.TimeLimit, o.MemoryLimit)
	}
	for i, s := range o.Samples {
		if pair, ok := s.([]any); ok && len(pair) == 2 {
			fmt.Fprintf(w, "\nПример %d\n  Вход:\n%s\n  Выход:\n%s\n", i+1, indent(fmt.Sprint(pair[0])), indent(fmt.Sprint(pair[1])))
		}
	}
	if len(o.CodeTemplates) > 0 {
		langs := make([]string, 0, len(o.CodeTemplates))
		for lang := range o.CodeTemplates {
			langs = append(langs, lang)
		}
		sort.Strings(langs)
		fmt.Fprintf(w, "\nЯзыки: %s\n(шаблоны кода — в --json, поле options.code_templates)\n", strings.Join(langs, ", "))
	}
}

func indent(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    ")
}
