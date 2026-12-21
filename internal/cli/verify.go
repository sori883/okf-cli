package cli

import (
	"github.com/spf13/cobra"
)

// newVerifyCmd は okf verify を作る(v0.2 の設計)。
func newVerifyCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う。
	var by string

	cmd := &cobra.Command{
		Use:   "verify <id>",
		Short: "Record that a concept was checked: add an event to verified",
		Args:  cobra.ExactArgs(1),
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}

	cmd.Flags().StringVar(&by, "by", "", "the `actor` to record (required)")
	_ = cmd.MarkFlagRequired("by")

	return cmd
}
