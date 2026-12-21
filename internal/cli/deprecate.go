package cli

import (
	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newDeprecateCmd は okf deprecate を作る(v0.2 の設計、決定 D68、D69)。
func newDeprecateCmd(dir string, g *globals) *cobra.Command {
	var target string

	cmd := &cobra.Command{
		Use:   "deprecate <id>",
		Short: "Retire a concept: set status to deprecated and, with --superseded-by, name the concept that replaces it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := bundleRoot(dir, g, nil)
			if err != nil {
				return err
			}

			id := args[0]

			changed, err := okf.DeprecateConcept(root, id, target)
			if err != nil {
				return err
			}

			// 概念のファイルは ID に .md を付けたもの(ID はファイルのパスから最後の .md を除いたもの)。
			return writeChanged(cmd.OutOrStdout(), g, changedPath(changed, id+".md"))
		},
	}

	cmd.Flags().StringVar(&target, "superseded-by", "", "the `ID` of the concept that replaces this one")

	return cmd
}
