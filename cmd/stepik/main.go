// Command stepik is a read-only command-line client for Stepik.org.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/idfedorov09/stepik-cli/internal/cmd"
	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := cmd.NewDefaultStepikCommand().ExecuteContext(ctx)
	stop()
	cmdutil.CheckErr(err)
}
