package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newNewCmd は okf new を作る(設計 3.10)。
func newNewCmd(dir string, g *globals) *cobra.Command {
	var typ, by string

	cmd := &cobra.Command{
		Use:   "new <id>",
		Short: "Create a concept file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			nc := okf.NewConcept{Type: typ, At: time.Time(g.now)}

			// --by "" は省いたのではなく、正しくない actor。
			if cmd.Flags().Changed("by") {
				actor, err := okf.ParseActor(by)
				if err != nil {
					return err
				}

				nc.By = actor
			}

			root, err := bundleRoot(dir, g, nil)
			if err != nil {
				return err
			}

			p, err := okf.CreateConcept(root, args[0], nc)
			if err != nil {
				return err
			}

			return writeChanged(cmd.OutOrStdout(), g, []string{p})
		},
	}

	f := cmd.Flags()
	f.StringVar(&typ, "type", "", "the `type` of the concept (required)")
	f.StringVar(&by, "by", "", "write generated with this `actor` and --now")
	_ = cmd.MarkFlagRequired("type")

	return cmd
}
