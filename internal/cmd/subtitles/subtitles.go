// Package subtitles implements the 'stepik subtitles' command.
package subtitles

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	subtitlesutil "github.com/idfedorov09/stepik-cli/internal/subtitles"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	subtitlesLong = templates.LongDesc(`
		Скачивает субтитры видеошага и печатает их одним абзацем чистого текста:
		без таймкодов, номеров реплик и разметки. Так агент может «прочитать» лекцию.
		По умолчанию берётся первая доступная дорожка; --lang выбирает язык.`)

	subtitlesExample = templates.Examples(`
		# Текст лекции по ссылке на видеошаг
		stepik subtitles https://stepik.org/lesson/58852/step/1

		# Английские субтитры в JSON
		stepik subtitles 123456 --lang en -o json`)
)

// Result is the output of 'stepik subtitles'.
type Result struct {
	StepID    int      `json:"step_id"`
	Language  string   `json:"language"`
	Available []string `json:"available"`
	Text      string   `json:"text"`
}

// Options holds the parameters of 'stepik subtitles'.
type Options struct {
	Lang string

	// HTTPClient downloads subtitle files, which are served outside the API.
	HTTPClient *http.Client

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	stepRef string

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{HTTPClient: http.DefaultClient, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdSubtitles returns the 'subtitles' command.
func NewCmdSubtitles(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "subtitles <step id|url>",
		Short:   "Субтитры видеошага как чистый текст (агент может «прочитать» лекцию)",
		Long:    subtitlesLong,
		Example: subtitlesExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на шаг"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().StringVar(&o.Lang, "lang", o.Lang, "язык субтитров (например ru, en)")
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
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printResult))
	return err
}

// Run downloads the subtitles of the step and prints them as plain text.
func (o *Options) Run(ctx context.Context) error {
	st, err := cmdutil.ResolveStep(ctx, o.client, o.stepRef)
	if err != nil {
		return err
	}
	sub, langs, err := o.pick(st)
	if err != nil {
		return err
	}
	raw, err := o.download(ctx, sub.URL)
	if err != nil {
		return err
	}
	res := Result{StepID: st.ID, Language: sub.Language, Available: langs, Text: subtitlesutil.PlainText(raw)}
	return o.printer.PrintObj(res, o.Out)
}

// pick selects the subtitle track for o.Lang, or the first track if no
// language was requested. It also returns all available languages.
func (o *Options) pick(st *stepik.Step) (stepik.SubtitleFile, []string, error) {
	files := st.Block.Subtitles
	if len(files) == 0 {
		return stepik.SubtitleFile{}, nil, fmt.Errorf("у шага %d нет субтитров (тип %q)", st.ID, st.Block.Name)
	}
	langs := make([]string, 0, len(files))
	for _, s := range files {
		langs = append(langs, s.Language)
	}
	if o.Lang == "" {
		return files[0], langs, nil
	}
	for _, s := range files {
		if s.Language == o.Lang {
			return s, langs, nil
		}
	}
	return stepik.SubtitleFile{}, nil, fmt.Errorf("нет субтитров %q, доступны: %v", o.Lang, langs)
}

func (o *Options) download(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := o.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("загрузка субтитров %s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func printResult(r Result, w io.Writer) error {
	_, err := fmt.Fprintln(w, r.Text)
	return err
}
