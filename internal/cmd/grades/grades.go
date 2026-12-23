// Package grades implements the 'stepik grades' command.
package grades

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"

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
	gradesLong = templates.LongDesc(`
		Баллы текущего пользователя по курсу, место в рейтинге курса, дата записи,
		последний просмотр и статус сертификата.`)

	gradesExample = templates.Examples(`
		# Оценки по курсу
		stepik grades 58852

		# По ссылке, в JSON
		stepik grades https://stepik.org/course/58852 -o json`)
)

// Options holds the parameters of 'stepik grades'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	userID     func(ctx context.Context) (int, error)
	courseID   int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdGrades returns the 'grades' command.
func NewCmdGrades(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "grades <course id|url>",
		Short:   "Мои баллы, место в рейтинге курса и статус сертификата",
		Long:    gradesLong,
		Example: gradesExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete resolves the course argument and fills in fields derived from the
// factory and flags.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.userID = f.CurrentUserID
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printGrade))
	return err
}

// Run prints the grade of the current user in the course.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.userID(ctx)
	if err != nil {
		return err
	}
	q := url.Values{"course": {strconv.Itoa(o.courseID)}, "user": {strconv.Itoa(uid)}}
	gs, err := stepik.List[stepik.CourseGrade](ctx, o.client, q, 1)
	if err != nil {
		return err
	}
	if len(gs) == 0 {
		return fmt.Errorf("оценок по курсу %d нет (вы записаны?)", o.courseID)
	}
	return o.printer.PrintObj(gs[0], o.Out)
}

func printGrade(g stepik.CourseGrade, w io.Writer) error {
	fmt.Fprintf(w, "Курс %d: баллы %.1f\n", g.Course, float64(g.Score))
	if g.UsersCount > 0 {
		fmt.Fprintf(w, "Место в рейтинге: %d из %d\n", g.RankPosition, g.UsersCount)
	}
	fmt.Fprintf(w, "Записались: %s | последний просмотр: %s\n", humanize.Time(g.DateJoined), humanize.Time(g.LastViewed.String()))
	var err error
	if g.CertificateURL != "" {
		_, err = fmt.Fprintf(w, "Сертификат: %s (%s)\n", g.CertificateURL, humanize.Time(g.CertificateIssueDate))
	} else {
		_, err = fmt.Fprintln(w, "Сертификат: не выдан")
	}
	return err
}
