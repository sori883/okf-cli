package cli

import (
	"github.com/spf13/cobra"
)

// newListCmd は okf list を作る(設計 3.5)。
func newListCmd(dir string, g *globals) *cobra.Command { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	var (
		types, tags, statuses, tiers []string
		stale, current               bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the concepts of a bundle",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			panic("not implemented")
		},
	}

	f := cmd.Flags()
	f.StringArrayVar(&types, "type", nil, "keep concepts of this `type` (repeatable)")
	f.StringArrayVar(&tags, "tag", nil, "keep concepts with this `tag` (repeatable)")
	f.StringArrayVar(&statuses, "status", nil, "keep concepts with this `status` (repeatable)")
	f.StringArrayVar(&tiers, "tier", nil, "keep concepts in this trust `tier`: unverified, machine-confirmed, or human-reviewed (repeatable)")
	f.BoolVar(&stale, "stale", false, "keep concepts that are not fresh at --now")
	f.BoolVar(&current, "current", false, "keep current knowledge and follow superseded_by")

	return cmd
}
