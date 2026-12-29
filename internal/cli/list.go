package cli

import (
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newListCmd は okf list を作る(設計 3.5)。
func newListCmd(dir string, g *globals) *cobra.Command {
	var q okf.Query

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the concepts of a bundle",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := readBundle(dir, g)
			if err != nil {
				return err
			}

			q.Now = time.Time(g.now)

			rows := b.List(q)
			if g.format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), listJSON(rows, q.Now))
			}

			return writeListText(cmd.OutOrStdout(), rows, q.Now, q.Current)
		},
	}
	addListFilters(cmd, &q)

	return cmd
}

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
// review と search は、これにフィールドを足した行を出す。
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

func newListRowJSON(r okf.Row, now time.Time) listRowJSON {
	c := r.Concept

	return listRowJSON{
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

func listJSON(rows []okf.Row, now time.Time) any {
	out := make([]listRowJSON, len(rows))
	for i, r := range rows {
		out[i] = newListRowJSON(r, now)
	}

	return struct {
		Concepts []listRowJSON `json:"concepts"`
	}{out}
}
