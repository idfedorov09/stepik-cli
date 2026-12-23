package submission

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/textdiff"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	diffLong = templates.LongDesc(`
		Построчное сравнение кода двух ваших решений: "- " — удалено,
		"+ " — добавлено. Длинные общие участки сворачиваются. Для задач без кода
		сравниваются ответы в JSON.`)

	diffExample = templates.Examples(`
		# Что изменилось между неверным и верным решением
		stepik submission diff 123456788 123456789`)
)

// Diff is the difference between the code of two submissions.
type Diff struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Diff is empty when the submissions are identical.
	Diff string `json:"diff"`
}

// DiffOptions holds the parameters of 'stepik submission diff'.
type DiffOptions struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	from, to   int

	iostreams.IOStreams
}

// NewDiffOptions returns DiffOptions with defaults.
func NewDiffOptions(streams iostreams.IOStreams) *DiffOptions {
	return &DiffOptions{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdDiff returns the 'submission diff' command.
func NewCmdDiff(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewDiffOptions(streams)
	cmd := &cobra.Command{
		Use:     "diff <id1> <id2>",
		Short:   "Сравнить код двух моих решений (унифицированный diff)",
		Long:    diffLong,
		Example: diffExample,
		Args:    cmdutil.ExactArgs(2, "два id решений"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *DiffOptions) Complete(f cmdutil.Factory, cmd *cobra.Command, args []string) error {
	var err error
	if o.from, err = parseID(cmd, args[0]); err != nil {
		return err
	}
	if o.to, err = parseID(cmd, args[1]); err != nil {
		return err
	}
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printDiff))
	return err
}

// Run compares the two submissions.
func (o *DiffOptions) Run(ctx context.Context) error {
	from, err := o.code(ctx, o.from)
	if err != nil {
		return err
	}
	to, err := o.code(ctx, o.to)
	if err != nil {
		return err
	}
	d := Diff{From: strconv.Itoa(o.from), To: strconv.Itoa(o.to), Diff: textdiff.Lines(from, to)}
	return o.printer.PrintObj(d, o.Out)
}

// code returns the source code of a submission, or its raw reply for
// non-programming steps.
func (o *DiffOptions) code(ctx context.Context, id int) (string, error) {
	s, err := stepik.Get[stepik.Submission](ctx, o.client, id)
	if err != nil {
		return "", err
	}
	if code, _, ok := s.CodeReply(); ok {
		return code, nil
	}
	return string(s.Reply), nil
}

func printDiff(d Diff, w io.Writer) error {
	if d.Diff == "" {
		_, err := fmt.Fprintln(w, "Решения идентичны.")
		return err
	}
	_, err := fmt.Fprintln(w, d.Diff)
	return err
}
