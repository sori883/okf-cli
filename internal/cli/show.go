package cli

import (
	"github.com/spf13/cobra"
)

// newShowCmd は okf show を作る(設計 3.6)。
func newShowCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	var computation bool

	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show one concept in detail",
		Args:  cobra.ExactArgs(1),
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}
	cmd.Flags().BoolVar(&computation, "computation", false, "show the Attested Computation contract and its computation")

	return cmd
}
