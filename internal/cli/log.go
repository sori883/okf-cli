package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newLogCmd は okf log を作る(v0.2 の設計「okf log」)。--dir はバンドルルートからのディレクトリで、
// 作業ディレクトリからではない。
func newLogCmd(dir string, g *globals) *cobra.Command {
	var kind, logDir string

	cmd := &cobra.Command{
		Use:   "log <message>",
		Short: "Add an entry to today's section of log.md",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// --dir "" は省いたのではなく、名前のないディレクトリ。ルートは --dir を省いて表す。
			if cmd.Flags().Changed("dir") && logDir == "" {
				return fmt.Errorf("--dir: %w: the directory is empty; to write the log.md of the bundle root, leave out --dir", okf.ErrInvalidValue)
			}

			root, err := bundleRoot(dir, g, nil)
			if err != nil {
				return err
			}

			p, err := okf.WriteLog(root, logDir, okf.LogEntry{Kind: kind, Message: args[0]}, time.Time(g.now))
			if err != nil {
				return err
			}

			return writeChanged(cmd.OutOrStdout(), g, []string{p})
		},
	}

	f := cmd.Flags()
	f.StringVar(&kind, "kind", "Update", "the bold `word` before the message")
	f.StringVar(&logDir, "dir", "", "write the log.md of this bundle directory `DIR` (default: the bundle root)")

	return cmd
}
