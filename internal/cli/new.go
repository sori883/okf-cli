package cli

import (
	"github.com/spf13/cobra"
)

// newNewCmd は okf new を作る(設計 3.10)。
func newNewCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	var typ, by string

	cmd := &cobra.Command{
		Use:   "new <id>",
		Short: "Create a concept file",
		Args:  cobra.ExactArgs(1),
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}

	f := cmd.Flags()
	f.StringVar(&typ, "type", "", "the `type` of the concept (required)")
	f.StringVar(&by, "by", "", "write generated with this `actor` and --now")

	return cmd
}
