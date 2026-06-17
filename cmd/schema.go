package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/yosev/coda"
)

var schemaCmd = &cobra.Command{
	Use:                   "schema",
	DisableFlagsInUseLine: true,
	Short:                 "coda json schema",
	Args:                  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), coda.New().Schema())
		return err
	},
}

func init() {
	rootCmd.AddCommand(schemaCmd)
}
