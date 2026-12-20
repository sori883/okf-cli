package cli

import (
	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newInitCmd は okf init を作る(設計 3.9)。ルートは dir、なければ --root、それもなければ作業ディレクトリで、
// 上へたどらない。
func newInitCmd(dir string, g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "init [dir]",
		Short: "Make a directory the root of a bundle",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, given, err := givenRoot(dir, g, args)
			if err != nil {
				return err
			}

			if !given {
				root = dir
			}

			changed, err := okf.Init(root)
			if err != nil {
				return err
			}

			return writeChanged(cmd.OutOrStdout(), g, changedPath(changed, "index.md"))
		},
	}
}
