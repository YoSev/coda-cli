// Package cmd contains the cobra commands of coda-cli.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/yosev/coda-cli/internal/logger"
)

var (
	debugFlag   string
	debugFormat string
)

var rootCmd = &cobra.Command{
	Use:           "coda",
	Short:         "coda-cli is a wrapper for the coda workflow engine",
	SilenceUsage:  true,
	SilenceErrors: true,
	CompletionOptions: cobra.CompletionOptions{
		DisableDefaultCmd: true,
	},
	PersistentPreRun: func(cmd *cobra.Command, _ []string) {
		logger.Configure(logger.Options{
			Namespace:    debugFlag,
			NamespaceSet: cmd.Flags().Changed("debug"),
			Format:       debugFormat,
		})
	},
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&debugFlag, "debug", "d", "", "log levels and areas to print (debugo namespaces \"<level>:coda:cli:<area>\"), e.g. 'error:*,warn:*' or '*:coda:cli:http' (env DEBUG, default \""+logger.DefaultNamespace+"\")")
	rootCmd.PersistentFlags().StringVar(&debugFormat, "debug-format", "", "debug output format: plain or json (env DEBUG_FORMAT)")
	rootCmd.SetHelpCommand(&cobra.Command{Use: "no-help", Hidden: true})
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
