// Package skill implements the 'stepik skill' command and its 'install'
// subcommand.
package skill

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
	"github.com/idfedorov09/stepik-cli/skills"
)

var (
	skillExample = templates.Examples(`
		# Вывести SKILL.md в stdout
		stepik skill

		# Установить skill в ~/.agents/skills/stepik/SKILL.md
		stepik skill install`)

	installExample = templates.Examples(`
		# Установить в каталог по умолчанию (~/.agents/skills)
		stepik skill install

		# Установить в указанный каталог
		stepik skill install --dir ./skills`)
)

// Options holds the parameters of 'stepik skill'.
type Options struct {
	iostreams.IOStreams
}

// NewOptions returns Options bound to streams.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{IOStreams: streams}
}

// NewCmdSkill returns the 'skill' command and its 'install' subcommand.
func NewCmdSkill(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "skill",
		Short:   "Напечатать SKILL.md — инструкцию для ИИ-агента по работе с этим CLI",
		Example: skillExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Run())
		},
	}
	cmd.AddCommand(NewCmdInstall(f, streams))
	return cmd
}

// Run writes the embedded SKILL.md to Out.
func (o *Options) Run() error {
	_, err := io.WriteString(o.Out, skills.Stepik)
	return err
}

// InstallResult describes an installed skill file.
type InstallResult struct {
	Path string `json:"path"`
}

// InstallOptions holds the parameters of 'stepik skill install'.
type InstallOptions struct {
	Dir string

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	homeDir    func() (string, error)

	iostreams.IOStreams
}

// NewInstallOptions returns InstallOptions with defaults.
func NewInstallOptions(streams iostreams.IOStreams) *InstallOptions {
	return &InstallOptions{
		PrintFlags: printers.NewPrintFlags(),
		homeDir:    os.UserHomeDir,
		IOStreams:  streams,
	}
}

// NewCmdInstall returns the 'skill install' subcommand.
func NewCmdInstall(_ cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewInstallOptions(streams)
	cmd := &cobra.Command{
		Use:     "install",
		Short:   "Установить skill в каталог навыков агента (<dir>/stepik/SKILL.md)",
		Example: installExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete())
			cmdutil.CheckErr(o.Run())
		},
	}
	cmd.Flags().StringVar(&o.Dir, "dir", o.Dir, "каталог навыков (по умолчанию ~/.agents/skills)")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete resolves the target directory and printer.
func (o *InstallOptions) Complete() error {
	if o.Dir == "" {
		home, err := o.homeDir()
		if err != nil {
			return err
		}
		o.Dir = filepath.Join(home, ".agents", "skills")
	}
	var err error
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printInstalled))
	return err
}

// Run writes SKILL.md into <Dir>/stepik/SKILL.md.
func (o *InstallOptions) Run() error {
	target := filepath.Join(o.Dir, "stepik")
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	path := filepath.Join(target, "SKILL.md")
	if err := os.WriteFile(path, []byte(skills.Stepik), 0o644); err != nil {
		return err
	}
	if o.PrintFlags.IsHuman() {
		return o.printer.PrintObj(InstallResult{Path: path}, o.ErrOut)
	}
	return o.printer.PrintObj(InstallResult{Path: path}, o.Out)
}

func printInstalled(r InstallResult, w io.Writer) error {
	_, err := fmt.Fprintln(w, "Skill установлен:", r.Path)
	return err
}
