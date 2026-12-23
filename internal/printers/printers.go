// Package printers renders command results either as machine-readable JSON/YAML
// or through a command-specific human-readable printer.
package printers

import (
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"

	"sigs.k8s.io/yaml"
)

// ResourcePrinter prints an object to a writer.
type ResourcePrinter interface {
	PrintObj(obj any, w io.Writer) error
}

// ResourcePrinterFunc is a function adapter for ResourcePrinter.
type ResourcePrinterFunc func(obj any, w io.Writer) error

// PrintObj implements ResourcePrinter.
func (fn ResourcePrinterFunc) PrintObj(obj any, w io.Writer) error { return fn(obj, w) }

// HumanPrinter adapts a typed print function to ResourcePrinter. Printing an
// object of any other type is reported as an error.
func HumanPrinter[T any](fn func(obj T, w io.Writer) error) ResourcePrinter {
	return ResourcePrinterFunc(func(obj any, w io.Writer) error {
		v, ok := obj.(T)
		if !ok {
			return fmt.Errorf("human printer: unexpected object type %T", obj)
		}
		return fn(v, w)
	})
}

// JSONPrinter prints objects as indented JSON without HTML escaping.
type JSONPrinter struct{}

// PrintObj implements ResourcePrinter.
func (JSONPrinter) PrintObj(obj any, w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(obj)
}

// YAMLPrinter prints objects as YAML, honoring their JSON field tags.
type YAMLPrinter struct{}

// PrintObj implements ResourcePrinter.
func (YAMLPrinter) PrintObj(obj any, w io.Writer) error {
	b, err := yaml.Marshal(obj)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// GetNewTabWriter returns a tabwriter configured for aligned table output.
func GetNewTabWriter(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
}
