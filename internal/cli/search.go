package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newSearchCmd は okf search を作る(設計 3.14)。
func newSearchCmd(dir string, g *globals) *cobra.Command {
	var (
		q     okf.Query
		limit = limitValue(10)
	)

	cmd := &cobra.Command{
		Use:   "search <word>...",
		Short: "Search the concepts of a bundle",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := readBundle(dir, g)
			if err != nil {
				return err
			}

			q.Now = time.Time(g.now)

			r, err := b.Search(q, strings.Join(args, " "))
			if err != nil {
				return err
			}

			shown := r.Hits[:min(len(r.Hits), int(limit))]

			if g.format == formatJSON {
				err = writeJSON(cmd.OutOrStdout(), searchJSON(r, shown, b.NotSearched(), q.Now))
			} else {
				err = writeSearchText(cmd.OutOrStdout(), shown, len(r.Hits), q.Now)
			}

			if err != nil {
				return err
			}

			return writeUnseen(cmd.ErrOrStderr(), r.HiddenDeprecated, b.NotSearched())
		},
	}
	cmd.Flags().Var(&limit, "limit", "show at most this `number` of concepts")
	addListFilters(cmd, &q)

	return cmd
}

// limitValue は --limit の値。1 以上だけを、フラグを読むときに受ける。
type limitValue int

func (v *limitValue) String() string { return strconv.Itoa(int(*v)) }

func (v *limitValue) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return errors.New("want a number of 1 or more")
	}

	*v = limitValue(n)

	return nil
}

func (*limitValue) Type() string { return "int" }

// writeSearchText は概念ごとに、順位と ID と題名、状態、置き換えた概念、当たった箇所を書く。2 行目からは
// ID の位置に字下げする。最後の行は件数。
func writeSearchText(w io.Writer, shown []okf.Hit, total int, now time.Time) error {
	var sb strings.Builder

	for i, h := range shown {
		c, rank := h.Concept, strconv.Itoa(i+1)
		lines := []string{
			cell(c.ID) + "  " + cell(c.Title),
			fmt.Sprintf("%s, %s, %s", cell(string(c.Status)), c.Freshness(now), c.Tier),
		}

		if len(h.Replaces) > 0 {
			lines = append(lines, "replaces "+cell(strings.Join(h.Replaces, ", ")))
		}

		if h.Match != "" {
			lines = append(lines, cell(h.Match))
		}

		indent := "\n" + strings.Repeat(" ", len(rank)+2)
		sb.WriteString(rank + "  " + strings.Join(lines, indent) + "\n")
	}

	fmt.Fprintf(&sb, "%d of %d matches\n", len(shown), total)

	_, err := io.WriteString(w, sb.String())

	return err
}

// writeUnseen は、「見つからない」と「探していない」を区別できるように、出していないものの件数を書く(決定 D80)。
func writeUnseen(w io.Writer, hidden, notSearched int) error {
	var sb strings.Builder

	if hidden > 0 {
		fmt.Fprintf(&sb, "okf: not shown: %s (use --include-deprecated)\n", count(hidden, "deprecated concept"))
	}

	if notSearched > 0 {
		fmt.Fprintf(&sb, "okf: not searched: %s without usable frontmatter (see okf check)\n", count(notSearched, "file"))
	}

	_, err := io.WriteString(w, sb.String())

	return err
}

// searchRowJSON は okf search --format json の 1 行(設計 3.14)。
type searchRowJSON struct {
	listRowJSON

	Match string `json:"match"`
}

func searchJSON(r *okf.SearchResult, shown []okf.Hit, notSearched int, now time.Time) any {
	out := make([]searchRowJSON, len(shown))
	for i, h := range shown {
		out[i] = searchRowJSON{newListRowJSON(h.Row, now), h.Match}
	}

	return struct {
		Total            int             `json:"total"`
		HiddenDeprecated int             `json:"hidden_deprecated"`
		NotSearched      int             `json:"not_searched"`
		Concepts         []searchRowJSON `json:"concepts"`
	}{len(r.Hits), r.HiddenDeprecated, notSearched, out}
}
