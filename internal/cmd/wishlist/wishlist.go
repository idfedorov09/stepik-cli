// Package wishlist implements the 'stepik wishlist' command.
package wishlist

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	wishlistLong = templates.LongDesc(`
		Курсы, добавленные в список желаний, в порядке добавления.`)

	wishlistExample = templates.Examples(`
		# Список желаний
		stepik wishlist

		# В JSON
		stepik wishlist -o json`)
)

// Row is one course in the wish list.
type Row struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Paid  bool   `json:"is_paid"`
}

// Options holds the parameters of 'stepik wishlist'.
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

// NewCmdWishlist returns the 'wishlist' command.
func NewCmdWishlist(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "wishlist",
		Short:   "Мои желаемые курсы",
		Long:    wishlistLong,
		Example: wishlistExample,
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
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printRows))
	return err
}

// Run lists the wish list of the current user.
func (o *Options) Run(ctx context.Context) error {
	rows, err := o.rows(ctx)
	if err != nil {
		return err
	}
	return o.printer.PrintObj(rows, o.Out)
}

func (o *Options) rows(ctx context.Context) ([]Row, error) {
	uid, err := o.userID(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{"user": {strconv.Itoa(uid)}}
	items, err := stepik.List[stepik.WishListItem](ctx, o.client, q, 0)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.Course)
	}
	courses, err := stepik.GetMany[stepik.Course](ctx, o.client, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]stepik.Course, len(courses))
	for _, c := range courses {
		byID[c.ID] = c
	}
	rows := []Row{}
	for _, id := range ids {
		if c, ok := byID[id]; ok {
			rows = append(rows, Row{ID: c.ID, Title: c.Title, URL: stepik.CourseURL(c.ID), Paid: c.IsPaid})
			delete(byID, id)
		}
	}
	return rows, nil
}

func printRows(rows []Row, w io.Writer) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "Список желаний пуст.")
		return err
	}
	for _, r := range rows {
		if _, err := fmt.Fprintf(w, "%d  %s  (платный: %v)\n", r.ID, r.Title, r.Paid); err != nil {
			return err
		}
	}
	return nil
}
