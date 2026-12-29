package cli

import (
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newListCmd は okf list を作る(設計 3.5)。
func newListCmd(dir string, g *globals) *cobra.Command {
	var (
		types, tags, statuses []string
		tiers                 tierList
		stale, current        bool
		includeDeprecated     bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the concepts of a bundle",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := readBundle(dir, g)
			if err != nil {
				return err
			}

			now := time.Time(g.now)
			q := okf.Query{
				Types: types, Tags: tags, Tiers: tiers, Stale: stale, Current: current, Now: now,
				HideDeprecated: !includeDeprecated,
			}
			for _, s := range statuses {
				q.Statuses = append(q.Statuses, okf.Status(s))
			}

			rows := b.List(q)
			if g.format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), listJSON(rows, now))
			}

			return writeListText(cmd.OutOrStdout(), rows, now, current)
		},
	}

	f := cmd.Flags()
	f.StringArrayVar(&types, "type", nil, "keep concepts of this `type` (repeatable)")
	f.StringArrayVar(&tags, "tag", nil, "keep concepts with this `tag` (repeatable)")
	f.StringArrayVar(&statuses, "status", nil, "keep concepts with this `status` (repeatable)")
	f.Var(&tiers, "tier", "keep concepts in this trust `tier`: unverified, machine-confirmed, or human-reviewed (repeatable)")
	f.BoolVar(&stale, "stale", false, "keep concepts that are not fresh at --now")
	f.BoolVar(&current, "current", false, "keep current knowledge and follow superseded_by")
	f.BoolVar(&includeDeprecated, "include-deprecated", false, "keep deprecated concepts, which are left out unless --status is given")
	cmd.MarkFlagsMutuallyExclusive("current", "include-deprecated")

	return cmd
}

// tierList は --tier の値。信頼のティアの 3 つの値だけを、フラグを読むときに受ける(設計 3.5)。
type tierList []okf.TrustTier

func (l *tierList) String() string {
	s := make([]string, len(*l))
	for i, t := range *l {
		s[i] = string(t)
	}

	return strings.Join(s, ",")
}

func (l *tierList) Set(s string) error {
	t := okf.TrustTier(s)
	if !slices.Contains([]okf.TrustTier{okf.Unverified, okf.MachineConfirmed, okf.HumanReviewed}, t) {
		return errors.New("want unverified, machine-confirmed, or human-reviewed")
	}

	*l = append(*l, t)

	return nil
}

func (*tierList) Type() string { return "tier" }

// writeListText は概念を 1 行に 1 つ書く。--current のときだけ REPLACES の列を足す。
func writeListText(w io.Writer, rows []okf.Row, now time.Time, current bool) error {
	t := newTable(w, "")

	header := []string{"ID", "TYPE", "STATUS", "TIER", "FRESHNESS", "ATTESTABLE"}
	if current {
		header = append(header, "REPLACES")
	}

	t.row(header...)

	for _, r := range rows {
		c := r.Concept

		cells := []string{
			cell(c.ID), cell(c.Type), cell(string(c.Status)), string(c.Tier),
			string(c.Freshness(now)), yesNo(c.Attestation.Attestable),
		}
		if current {
			cells = append(cells, cell(strings.Join(r.Replaces, ", ")))
		}

		t.row(cells...)
	}

	return t.flush()
}

// listRowJSON は okf list --format json の 1 行。フィールドの順が JSON の順(設計 3.5)。
type listRowJSON struct {
	ID           string         `json:"id"`
	Path         string         `json:"path"`
	Type         string         `json:"type"`
	Title        string         `json:"title"`
	Description  string         `json:"description"`
	Tags         []string       `json:"tags"`
	Status       okf.Status     `json:"status"`
	StatusKnown  bool           `json:"status_known"`
	SupersededBy string         `json:"superseded_by"`
	Tier         okf.TrustTier  `json:"tier"`
	Freshness    okf.Freshness  `json:"freshness"`
	StaleAfter   *timestampJSON `json:"stale_after"`
	Attestable   bool           `json:"attestable"`
	Replaces     []string       `json:"replaces"`
}

func listJSON(rows []okf.Row, now time.Time) any {
	out := make([]listRowJSON, len(rows))
	for i, r := range rows {
		c := r.Concept
		out[i] = listRowJSON{
			ID:           c.ID,
			Path:         c.Path,
			Type:         c.Type,
			Title:        c.Title,
			Description:  c.Description,
			Tags:         list(c.Tags),
			Status:       c.Status,
			StatusKnown:  c.Status.Known(),
			SupersededBy: c.SupersededBy,
			Tier:         c.Tier,
			Freshness:    c.Freshness(now),
			StaleAfter:   newTimestampJSON(c.StaleAfter),
			Attestable:   c.Attestation.Attestable,
			Replaces:     list(r.Replaces),
		}
	}

	return struct {
		Concepts []listRowJSON `json:"concepts"`
	}{out}
}
