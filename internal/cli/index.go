package cli

import (
	"github.com/spf13/cobra"
)

// newIndexCmd は okf index を作る(設計 3.12)。
func newIndexCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	var check bool

	cmd := &cobra.Command{
		Use:   "index",
		Short: "Regenerate the index.md files",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "write nothing; print the files that would change and exit 1 if there are any")

	return cmd
}
