package cli

import (
	"github.com/spf13/cobra"
)

// newGraphCmd は okf graph を作る(設計 3.7)。
func newGraphCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	return &cobra.Command{
		Use:   "graph",
		Short: "Print the bundle graph",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}
}
