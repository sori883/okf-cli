package cli

import "github.com/spf13/cobra"

// newCheckCmd は okf check を作る(設計 3.4)。
func newCheckCmd() *cobra.Command {
	var strict bool

	cmd := &cobra.Command{
		Use:   "check [dir]",
		Short: "Check that a bundle conforms to OKF v0.3",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false, "exit 1 when there are warnings")

	return cmd
}
