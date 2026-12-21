package cli

import (
	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newReviseCmd は okf revise を作る(v0.2 の設計)。
func newReviseCmd(dir string, g *globals) *cobra.Command {
	return newProvenanceCmd(dir, g, okf.ReviseConcept, &cobra.Command{
		Use:   "revise <id>",
		Short: "Record a meaningful change to a concept: update generated",
	})
}
