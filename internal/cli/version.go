package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newVersionCmd は okf version を作る(設計 3.3)。
func newVersionCmd(version string, g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the okf version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if g.format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), struct {
					Version string `json:"version"`
				}{version})
			}

			_, err := fmt.Fprintf(cmd.OutOrStdout(), "okf %s\n", version)

			return err
		},
	}
}
