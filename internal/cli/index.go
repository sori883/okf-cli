package cli

import (
	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newIndexCmd は okf index を作る(設計 3.12)。
func newIndexCmd(dir string, g *globals) *cobra.Command {
	var check bool

	cmd := &cobra.Command{
		Use:   "index",
		Short: "Regenerate the index.md files",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := bundleRoot(dir, g, nil)
			if err != nil {
				return err
			}

			if check {
				return checkIndexes(cmd, g, root)
			}

			written, err := okf.WriteIndexes(root)
			if err != nil && len(written) > 0 {
				return &partialWriteError{written: written, err: err}
			}

			if err != nil {
				return err
			}

			return writeChanged(cmd.OutOrStdout(), g, written)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "write nothing; print the files that would change and exit 1 if there are any")

	return cmd
}

// checkIndexes は作り直すと変わる index.md を出し、1 つでもあれば結果を悪くする(終了コード 1)。
func checkIndexes(cmd *cobra.Command, g *globals, root string) error {
	paths, err := okf.DiffIndexes(root)
	if err != nil {
		return err
	}

	if err := writeChanged(cmd.OutOrStdout(), g, paths); err != nil {
		return err
	}

	if len(paths) > 0 {
		return errResultBad
	}

	return nil
}
