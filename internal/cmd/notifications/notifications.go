// Package notifications implements the 'stepik notifications' command.
package notifications

import (
	"context"
	"fmt"
	"io"
	"net/url"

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
	notificationsLong = templates.LongDesc(`
		Уведомления текущего пользователя: ответы на комментарии, анонсы курсов,
		рецензии. Текст уведомления преобразуется в Markdown.`)

	notificationsExample = templates.Examples(`
		# Последние уведомления
		stepik notifications

		# Только непрочитанные, в JSON
		stepik notifications --unread -o json`)
)

// Row is one notification in the output.
type Row struct {
	ID      int    `json:"id"`
	Unread  bool   `json:"unread"`
	Time    string `json:"time"`
	Type    string `json:"type"`
	Text    string `json:"text"`
	Courses []int  `json:"courses,omitempty"`
}

// Options holds the parameters of 'stepik notifications'.
type Options struct {
	Unread bool
	Limit  int

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Limit: 20, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdNotifications returns the 'notifications' command.
func NewCmdNotifications(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "notifications",
		Short:   "Мои уведомления (ответы на комментарии, анонсы, ревью)",
		Long:    notificationsLong,
		Example: notificationsExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().BoolVar(&o.Unread, "unread", o.Unread, "только непрочитанные")
	cmd.Flags().IntVar(&o.Limit, "limit", o.Limit, "максимум уведомлений")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory and flags.
func (o *Options) Complete(f cmdutil.Factory) error {
	var err error
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printRows))
	return err
}

// Run lists the notifications.
func (o *Options) Run(ctx context.Context) error {
	q := url.Values{}
	if o.Unread {
		q.Set("is_unread", "true")
	}
	ns, err := stepik.List[stepik.Notification](ctx, o.client, q, o.Limit)
	if err != nil {
		return err
	}
	rows := make([]Row, 0, len(ns))
	for _, n := range ns {
		rows = append(rows, Row{
			ID:      n.ID,
			Unread:  n.IsUnread,
			Time:    n.Time,
			Type:    n.Type,
			Text:    htmlmd.Convert(n.HTMLText),
			Courses: n.Courses,
		})
	}
	return o.printer.PrintObj(rows, o.Out)
}

func printRows(rows []Row, w io.Writer) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "Уведомлений нет.")
		return err
	}
	for _, r := range rows {
		mark := " "
		if r.Unread {
			mark = "●"
		}
		if _, err := fmt.Fprintf(w, "%s %s  %s\n", mark, humanize.Time(r.Time), humanize.Truncate(r.Text, 160)); err != nil {
			return err
		}
	}
	return nil
}
