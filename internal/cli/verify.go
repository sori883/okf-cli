package cli

import (
	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newVerifyCmd は okf verify を作る(v0.2 の設計)。
func newVerifyCmd(dir string, g *globals) *cobra.Command {
	return newProvenanceCmd(dir, g, okf.VerifyConcept, &cobra.Command{
		Use:   "verify <id>",
		Short: "Record that a concept was checked: add an event to verified",
	})
}
