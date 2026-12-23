// Package submission implements the 'stepik submission' command.
package submission

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/cmd/submissions"
	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	submissionLong = templates.LongDesc(`
		Одно решение целиком: условие шага, данные попытки, ваш ответ или код,
		статус, баллы и подсказка грейдера.`)

	submissionExample = templates.Examples(`
		# Показать решение
		stepik submission 123456789

		# Сравнить код двух решений
		stepik submission diff 123456788 123456789`)
)

// Detail is a submission together with the statement of its step.
type Detail struct {
	Submission       submissions.View `json:"submission"`
	StepTextMarkdown string           `json:"step_text_markdown"`
	StepURL          string           `json:"step_url"`
}

// Options holds the parameters of 'stepik submission'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	id         int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdSubmission returns the 'submission' command.
func NewCmdSubmission(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "submission <id>",
		Short:   "Одно решение целиком: условие шага, мой ответ, вердикт",
		Long:    submissionLong,
		Example: submissionExample,
		Args:    cmdutil.ExactArgs(1, "id решения"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	cmd.AddCommand(NewCmdDiff(f, streams))
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *Options) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	var err error
	if o.id, err = parseID(cmd, args[0]); err != nil {
		return err
	}
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printDetail))
	return err
}

// Run shows the submission.
func (o *Options) Run(ctx context.Context) error {
	s, err := stepik.Get[stepik.Submission](ctx, o.client, o.id)
	if err != nil {
		return err
	}
	a, err := stepik.Get[stepik.Attempt](ctx, o.client, s.Attempt)
	if err != nil {
		return err
	}
	d := Detail{Submission: submissions.NewView(*s, a, true)}
	// The statement is optional context: a failure to load it is not fatal.
	if st, err := stepik.Get[stepik.Step](ctx, o.client, a.Step); err == nil {
		d.StepTextMarkdown = htmlmd.Convert(st.Block.Text)
		d.StepURL = stepik.StepURL(st.Lesson, st.Position)
	}
	return o.printer.PrintObj(d, o.Out)
}

func printDetail(d Detail, w io.Writer) error {
	v := d.Submission
	fmt.Fprintf(w, "Условие (шаг %d):\n%s\n", v.StepID, d.StepTextMarkdown)
	if len(v.Dataset) > 0 {
		fmt.Fprintf(w, "\nДанные попытки: %s\n", v.Dataset)
	}
	submissions.PrintDetail(w, v)
	return nil
}

func parseID(cmd *cobra.Command, s string) (int, error) {
	id, err := strconv.Atoi(s)
	if err != nil || id <= 0 {
		return 0, cmdutil.UsageErrorf(cmd, "%q — не id решения", s)
	}
	return id, nil
}
