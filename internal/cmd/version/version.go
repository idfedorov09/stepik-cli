// Package version implements the 'stepik version' command.
package version

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
	buildversion "github.com/idfedorov09/stepik-cli/internal/version"
)

var versionExample = templates.Examples(`
	# Версия CLI
	stepik version

	# Версия в JSON
	stepik version -o json`)

// Options holds the parameters of 'stepik version'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{
		PrintFlags: printers.NewPrintFlags(),
		IOStreams:  streams,
	}
}

// NewCmdVersion returns the 'version' command.
func NewCmdVersion(_ cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "version",
		Short:   "Показать версию stepik и параметры сборки",
		Example: versionExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete())
			cmdutil.CheckErr(o.Run())
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete configures the printer.
func (o *Options) Complete() error {
	var err error
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printInfo))
	return err
}

// Run prints the build version information.
func (o *Options) Run() error {
	return o.printer.PrintObj(buildversion.Get(), o.Out)
}

func printInfo(v buildversion.Info, w io.Writer) error {
	_, err := fmt.Fprintf(w, "stepik version %s (%s, %s)\n", v.GitVersion, v.GoVersion, v.Platform)
	return err
}
