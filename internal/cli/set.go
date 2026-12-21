package cli

import (
	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newSetCmd は okf set を作る(設計 3.11)。
func newSetCmd(dir string, g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "set <id> <key> <value>",
		Short: "Set a top-level frontmatter key of a concept to a string",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := bundleRoot(dir, g, nil)
			if err != nil {
				return err
			}

			id := args[0]

			changed, err := okf.SetConceptField(root, id, args[1], args[2])
			if err != nil {
				return err
			}

			// 概念のファイルは ID に .md を付けたもの(ID はファイルのパスから最後の .md を除いたもの)。
			return writeChanged(cmd.OutOrStdout(), g, changedPath(changed, id+".md"))
		},
	}
}
