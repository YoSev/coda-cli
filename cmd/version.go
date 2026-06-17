package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/yosev/coda-cli/internal/buildinfo"
	"github.com/yosev/coda-cli/internal/script"
)

var versionCmd = &cobra.Command{
	Use:                   "version",
	DisableFlagsInUseLine: true,
	Short:                 "coda cli and engine version",
	Args:                  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "cli: %s (runtime: %s|%s) | engine: %s\n",
			buildinfo.Version, runtime.GOOS, runtime.GOARCH, script.EngineVersion())
		return err
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
