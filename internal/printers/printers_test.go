package printers

import (
	"bytes"
	"io"
	"testing"

	"github.com/spf13/cobra"
)

type obj struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func TestToPrinter(t *testing.T) {
	human := HumanPrinter(func(o obj, w io.Writer) error {
		_, err := io.WriteString(w, "human:"+o.Name)
		return err
	})
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr bool
	}{
		{name: "default is human", want: "human:x"},
		{name: "json keeps html", args: []string{"-o", "json"}, want: "{\n  \"name\": \"x\",\n  \"url\": \"a&b\"\n}\n"},
		{name: "hidden --json", args: []string{"--json"}, want: "{\n  \"name\": \"x\",\n  \"url\": \"a&b\"\n}\n"},
		{name: "yaml", args: []string{"-o", "yaml"}, want: "name: x\nurl: a&b\n"},
		{name: "unknown", args: []string{"-o", "xml"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(OutputEnv, "")
			f := NewPrintFlags()
			cmd := &cobra.Command{Use: "x"}
			f.AddFlags(cmd)
			if err := cmd.ParseFlags(tt.args); err != nil {
				t.Fatal(err)
			}
			p, err := f.ToPrinter(human)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ToPrinter() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			var buf bytes.Buffer
			if err := p.PrintObj(obj{Name: "x", URL: "a&b"}, &buf); err != nil {
				t.Fatalf("PrintObj() error = %v", err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOutputEnvDefault(t *testing.T) {
	t.Setenv(OutputEnv, "JSON")
	if f := NewPrintFlags(); f.IsHuman() {
		t.Error("IsHuman() = true with STEPIK_OUTPUT=JSON")
	}
}

func TestHumanPrinterTypeMismatch(t *testing.T) {
	p := HumanPrinter(func(int, io.Writer) error { return nil })
	if err := p.PrintObj("not an int", io.Discard); err == nil {
		t.Error("PrintObj() with wrong type error = nil")
	}
}
