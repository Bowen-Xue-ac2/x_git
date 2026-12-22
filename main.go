package main

import (
	"context"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/cli"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/spf13/cobra"
	"os"
)

func main() {
	cobra.MousetrapHelpText = ""
	s := console.Standard()
	if err := cli.Command(s).ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(s.Err, s.Paint(console.Coral, "error"), console.Safe(err.Error()))
		os.Exit(1)
	}
}
