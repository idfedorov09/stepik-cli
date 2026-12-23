package util

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// DefaultErrorExitCode is the exit code for failed commands.
const DefaultErrorExitCode = 1

var fatalErrHandler = fatal

// BehaviorOnFatal overrides how CheckErr terminates the process. Tests use it
// to capture errors instead of exiting.
func BehaviorOnFatal(f func(msg string, code int)) { fatalErrHandler = f }

// DefaultBehaviorOnFatal restores the default of printing and exiting.
func DefaultBehaviorOnFatal() { fatalErrHandler = fatal }

func fatal(msg string, code int) {
	if msg != "" {
		if !strings.HasSuffix(msg, "\n") {
			msg += "\n"
		}
		fmt.Fprint(os.Stderr, msg)
	}
	os.Exit(code)
}

// CheckErr prints a user-friendly error and exits with a non-zero code.
// A nil error is a no-op.
func CheckErr(err error) {
	if err == nil {
		return
	}
	var usage usageError
	if errors.As(err, &usage) {
		fatalErrHandler(fmt.Sprintf("ошибка: %v\nСм. справку: '%s --help'", err, usage.cmdPath), DefaultErrorExitCode)
		return
	}
	fatalErrHandler("ошибка: "+err.Error(), DefaultErrorExitCode)
}

type usageError struct {
	cmdPath string
	msg     string
}

func (e usageError) Error() string { return e.msg }

// UsageErrorf returns an error about wrong command usage that points the user
// to the command help.
func UsageErrorf(cmd *cobra.Command, format string, args ...any) error {
	return usageError{cmdPath: cmd.CommandPath(), msg: fmt.Sprintf(format, args...)}
}

// ExactArgs returns a validator for cobra.Command.Args that produces
// UsageErrorf errors with a human description of the expected arguments.
func ExactArgs(n int, what string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return UsageErrorf(cmd, "ожидается %s", what)
		}
		return nil
	}
}
