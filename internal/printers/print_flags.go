package printers

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// OutputEnv is the environment variable that sets the default output format.
const OutputEnv = "STEPIK_OUTPUT"

// PrintFlags binds the --output flag and builds the matching printer.
type PrintFlags struct {
	// OutputFormat is "" (human-readable), "json" or "yaml".
	OutputFormat string
	// json is a hidden shorthand for --output=json kept for agent scripts.
	json bool
}

// NewPrintFlags returns PrintFlags whose default format comes from OutputEnv.
func NewPrintFlags() *PrintFlags {
	return &PrintFlags{OutputFormat: strings.ToLower(os.Getenv(OutputEnv))}
}

// AllowedFormats lists the supported values of --output.
func (f *PrintFlags) AllowedFormats() []string { return []string{"json", "yaml"} }

// AddFlags registers the output flags on cmd.
func (f *PrintFlags) AddFlags(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.OutputFormat, "output", "o", f.OutputFormat,
		fmt.Sprintf("формат вывода: %s (по умолчанию — текст для человека)", strings.Join(f.AllowedFormats(), "|")))
	cmd.Flags().BoolVar(&f.json, "json", false, "то же, что --output=json")
	_ = cmd.Flags().MarkHidden("json")
	_ = cmd.RegisterFlagCompletionFunc("output", cobra.FixedCompletions(f.AllowedFormats(), cobra.ShellCompDirectiveNoFileComp))
}

// IsHuman reports whether the human-readable format is selected.
func (f *PrintFlags) IsHuman() bool { return f.format() == "" }

func (f *PrintFlags) format() string {
	if f.json {
		return "json"
	}
	return f.OutputFormat
}

// ToPrinter returns the printer for the selected format, falling back to human
// for the default format.
func (f *PrintFlags) ToPrinter(human ResourcePrinter) (ResourcePrinter, error) {
	switch format := f.format(); format {
	case "":
		return human, nil
	case "json":
		return JSONPrinter{}, nil
	case "yaml":
		return YAMLPrinter{}, nil
	default:
		if slices.Contains(f.AllowedFormats(), format) {
			return nil, fmt.Errorf("printer for --output=%q is not implemented", format)
		}
		return nil, fmt.Errorf("неизвестный формат --output=%q, допустимы: %s", format, strings.Join(f.AllowedFormats(), ", "))
	}
}
