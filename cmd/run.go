package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/yosev/coda-cli/internal/script"
)

func init() {
	rootCmd.AddCommand(
		&cobra.Command{
			Use:                   "j <coda script as json | ->",
			Args:                  cobra.ExactArgs(1),
			DisableFlagsInUseLine: true,
			Short:                 "run a coda script given as json (- reads stdin)",
			Example:               `  coda j '{"coda": {...}}'` + "\n" + `  cat script.coda.json | coda j -`,
			RunE:                  runInline(script.JSON),
		},
		&cobra.Command{
			Use:                   "jj <coda script as json file>",
			Args:                  cobra.ExactArgs(1),
			DisableFlagsInUseLine: true,
			Short:                 "run a coda script from a json file",
			Example:               `  coda jj script.coda.json`,
			RunE:                  runFile(script.JSON),
		},
		&cobra.Command{
			Use:                   "y <coda script as yaml | ->",
			Args:                  cobra.ExactArgs(1),
			DisableFlagsInUseLine: true,
			Short:                 "run a coda script given as yaml (- reads stdin)",
			Example:               `  cat script.coda.yaml | coda y -`,
			RunE:                  runInline(script.YAML),
		},
		&cobra.Command{
			Use:                   "yy <coda script as yaml file>",
			Args:                  cobra.ExactArgs(1),
			DisableFlagsInUseLine: true,
			Short:                 "run a coda script from a yaml file",
			Example:               `  coda yy script.coda.yaml`,
			RunE:                  runFile(script.YAML),
		},
	)
}

// runInline runs the script given as argument, or read from stdin for "-".
func runInline(format script.Format) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		src := args[0]
		if src == "-" {
			b, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return fmt.Errorf("failed to read from stdin: %w", err)
			}
			src = string(b)
		}
		return run(cmd, format, src)
	}
}

// runFile runs the script in the file given as argument; a shebang line is ignored.
func runFile(format script.Format) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		b, err := os.ReadFile(args[0])
		if err != nil {
			return fmt.Errorf("failed to read %s file: %w", format, err)
		}
		return run(cmd, format, script.StripShebang(string(b)))
	}
}

func run(cmd *cobra.Command, format script.Format, src string) error {
	result, err := script.Run(format, src)
	if err != nil {
		return fmt.Errorf("error: %w", err)
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), string(result))
	return err
}
