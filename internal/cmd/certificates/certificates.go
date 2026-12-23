// Package certificates implements the 'stepik certificates' command.
package certificates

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
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	certificatesLong = templates.LongDesc(`
		Сертификаты, выданные текущему пользователю: дата, тип, курс и ссылка.`)

	certificatesExample = templates.Examples(`
		# Мои сертификаты
		stepik certificates

		# В JSON
		stepik certificates -o json`)
)

// Options holds the parameters of 'stepik certificates'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	userID     func(ctx context.Context) (int, error)

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdCertificates returns the 'certificates' command.
func NewCmdCertificates(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "certificates",
		Short:   "Мои сертификаты",
		Long:    certificatesLong,
		Example: certificatesExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory and flags.
func (o *Options) Complete(f cmdutil.Factory) error {
	var err error
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.userID = f.CurrentUserID
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printCertificates))
	return err
}

// Run lists the certificates of the current user.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.userID(ctx)
	if err != nil {
		return err
	}
	q := url.Values{"user": {strconv.Itoa(uid)}}
	certs, err := stepik.List[stepik.Certificate](ctx, o.client, q, 0)
	if err != nil {
		return err
	}
	if certs == nil {
		certs = []stepik.Certificate{}
	}
	return o.printer.PrintObj(certs, o.Out)
}

func printCertificates(certs []stepik.Certificate, w io.Writer) error {
	if len(certs) == 0 {
		_, err := fmt.Fprintln(w, "Сертификатов пока нет.")
		return err
	}
	for _, c := range certs {
		if _, err := fmt.Fprintf(w, "%s  [%s]  %s\n  %s\n", humanize.Time(c.IssueDate), c.Type, c.CourseTitle, c.URL); err != nil {
			return err
		}
	}
	return nil
}
