package cmd

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yosev/coda"
	"github.com/yosev/coda/pkg/fn"
)

var docsAmount bool

var docsCmd = &cobra.Command{
	Use:                   "docs",
	DisableFlagsInUseLine: true,
	Short:                 "coda operations documentation",
	Args:                  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		fns := coda.New().Fn.GetFns()
		var b strings.Builder
		if docsAmount {
			writeAmounts(&b, fns)
		} else {
			writeDocs(&b, fns)
		}
		_, err := io.WriteString(cmd.OutOrStdout(), b.String())
		return err
	},
}

func init() {
	docsCmd.Flags().BoolVarP(&docsAmount, "amount", "a", false, "show amount of operations in each category")
	rootCmd.AddCommand(docsCmd)
}

// writeAmounts writes the total and the amount per category, sorted by category.
func writeAmounts(b *strings.Builder, fns map[string]*fn.FnEntry) {
	fmt.Fprintf(b, "Total: %d\n", len(fns))
	categories := make(map[string]int)
	for _, entry := range fns {
		categories[string(entry.Category)]++
	}
	for _, name := range slices.Sorted(maps.Keys(categories)) {
		fmt.Fprintf(b, "%s: %d\n", name, categories[name])
	}
}

// writeDocs writes every operation, sorted by action; mandatory parameters are marked (*).
func writeDocs(b *strings.Builder, fns map[string]*fn.FnEntry) {
	for _, action := range slices.Sorted(maps.Keys(fns)) {
		entry := fns[action]
		fmt.Fprintf(b, "Action: %s\nName: %s\nDescription: %s\nCategory: %s\n", action, entry.Name, entry.Description, entry.Category)
		if len(entry.Parameters) > 0 {
			b.WriteString("Parameters:\n")
		}
		for _, p := range entry.Parameters {
			name := p.Name
			if p.Mandatory {
				name = "(*)" + name
			}
			fmt.Fprintf(b, "  - %s: %s\n", name, p.Description)
		}
		b.WriteString("\n")
	}
}
