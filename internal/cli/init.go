package cli

import (
	"github.com/spf13/cobra"
)

// newInitCmd は okf init を作る(設計 3.9)。
func newInitCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	return &cobra.Command{
		Use:   "init [dir]",
		Short: "Make a directory the root of a bundle",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}
}
