package cli

import (
	"github.com/spf13/cobra"
)

// newSetCmd は okf set を作る(設計 3.11)。
func newSetCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	return &cobra.Command{
		Use:   "set <id> <key> <value>",
		Short: "Set a top-level frontmatter key of a concept to a string",
		Args:  cobra.ExactArgs(3),
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}
}
