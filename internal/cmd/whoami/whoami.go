// Package whoami implements the 'stepik whoami' command.
package whoami

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	whoamiLong = templates.LongDesc(`
		Показывает id, имя, алиас и ссылку на профиль пользователя, под которым
		выполнен вход.`)

	whoamiExample = templates.Examples(`
		# Кто я
		stepik whoami

		# В JSON
		stepik whoami -o json`)
)

// Identity describes the logged-in user.
type Identity struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
	URL   string `json:"url"`
}

// Options holds the parameters of 'stepik whoami'.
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

// NewCmdWhoami returns the 'whoami' command.
func NewCmdWhoami(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "whoami",
		Short:   "Кто я (id и имя текущего пользователя)",
		Long:    whoamiLong,
		Example: whoamiExample,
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
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printIdentity))
	return err
}

// Run prints the current user.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.userID(ctx)
	if err != nil {
		return err
	}
	u, err := stepik.Get[stepik.User](ctx, o.client, uid)
	if err != nil {
		return err
	}
	id := Identity{ID: u.ID, Name: u.FullName, Alias: u.Alias, URL: stepik.UserURL(u.ID)}
	return o.printer.PrintObj(id, o.Out)
}

func printIdentity(id Identity, w io.Writer) error {
	_, err := fmt.Fprintf(w, "%s (id %d)\n", id.Name, id.ID)
	return err
}
