// Package me implements the 'stepik me' command.
package me

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	meLong = templates.LongDesc(`
		Профиль текущего пользователя: дата регистрации, число решённых шагов,
		знания и репутация.`)

	meExample = templates.Examples(`
		# Мой профиль
		stepik me

		# Профиль в JSON
		stepik me -o json`)
)

// Options holds the parameters of 'stepik me'.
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

// NewCmdMe returns the 'me' command.
func NewCmdMe(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "me",
		Short:   "Мой профиль: репутация, знания, решённые шаги",
		Long:    meLong,
		Example: meExample,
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
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printUser))
	return err
}

// Run prints the profile of the current user.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.userID(ctx)
	if err != nil {
		return err
	}
	u, err := stepik.Get[stepik.User](ctx, o.client, uid)
	if err != nil {
		return err
	}
	return o.printer.PrintObj(*u, o.Out)
}

func printUser(u stepik.User, w io.Writer) error {
	fmt.Fprintf(w, "%s (id %d, @%s)\n", u.FullName, u.ID, u.Alias)
	fmt.Fprintf(w, "На платформе с: %s\n", humanize.Time(u.JoinDate))
	_, err := fmt.Fprintf(w, "Решено шагов: %d | Знания: %d | Репутация: %d\n", u.Solved, u.Knowledge, u.Reputation)
	if err != nil || u.ShortBio == "" {
		return err
	}
	_, err = fmt.Fprintf(w, "О себе: %s\n", u.ShortBio)
	return err
}
