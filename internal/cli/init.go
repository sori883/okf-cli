package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newInitCmd は okf init を作る(設計 3.9)。ルートは dir、なければ --root、それもなければ作業ディレクトリで、
// 上へたどらない。--timezone はルートの index.md に x-okfcli-timezone を書く(決定 D72)。
func newInitCmd(dir string, g *globals) *cobra.Command {
	var timezone string

	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Make a directory the root of a bundle",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// --timezone "" は省いたのではなく、名前のないタイムゾーン。
			if cmd.Flags().Changed("timezone") && timezone == "" {
				return fmt.Errorf("--timezone: %w: the time zone is empty; give an IANA name such as Asia/Tokyo, or leave out --timezone", okf.ErrInvalidValue)
			}

			root, given, err := givenRoot(dir, g, args)
			if err != nil {
				return err
			}

			if !given {
				root = dir
			}

			changed, err := okf.InitWith(root, okf.InitOptions{Timezone: timezone})
			if err != nil {
				return err
			}

			return writeChanged(cmd.OutOrStdout(), g, changedPath(changed, "index.md"))
		},
	}

	cmd.Flags().StringVar(&timezone, "timezone", "", "write x-okfcli-timezone, the IANA time `zone` of the log dates")

	return cmd
}
