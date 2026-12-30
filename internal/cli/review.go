package cli

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newReviewCmd は okf review を作る(設計 3.13)。
func newReviewCmd(dir string, g *globals) *cobra.Command {
	var (
		q      okf.Query
		within daysValue
	)

	cmd := &cobra.Command{
		Use:   "review",
		Short: "List the concepts that need a review",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := readBundle(dir, g)
			if err != nil {
				return err
			}

			q.Now = time.Time(g.now)

			var soon time.Time
			if within > 0 {
				soon = q.Now.AddDate(0, 0, int(within))
			}

			reviews := b.Review(q, soon)
			if g.format == formatJSON {
				return writeJSON(cmd.OutOrStdout(), reviewJSON(reviews, q.Now))
			}

			return writeReviewText(cmd.OutOrStdout(), reviews)
		},
	}
	addFilters(cmd, &q)
	cmd.Flags().Var(&within, "within", "also list concepts that expire within this many days, as `Nd` (1d to 36500d)")

	return cmd
}

// maxDays は --within の上限の日数。
const maxDays = 36500

// daysValue は --within の値。0 はフラグがないことを表す。
type daysValue int

func (v *daysValue) String() string {
	if *v == 0 {
		return ""
	}

	return strconv.Itoa(int(*v)) + "d"
}

func (v *daysValue) Set(s string) error {
	digits, ok := strings.CutSuffix(s, "d")

	// ParseUint は、Atoi と違って符号を断る。
	n, err := strconv.ParseUint(digits, 10, 16)
	if !ok || err != nil || n < 1 || n > maxDays {
		return errors.New("want a number of days from 1d to 36500d")
	}

	*v = daysValue(n)

	return nil
}

func (*daysValue) Type() string { return "days" }

// writeReviewText は概念を 1 行に 1 つ、理由と期限と一緒に書く。
func writeReviewText(w io.Writer, reviews []okf.Review) error {
	t := newTable(w, "")
	t.row("ID", "REASON", "STALE_AFTER")

	for _, r := range reviews {
		reasons := make([]string, len(r.Reasons))
		for i, reason := range r.Reasons {
			reasons[i] = strings.ReplaceAll(string(reason), "-", " ")
		}

		t.row(cell(r.Concept.ID), strings.Join(reasons, ", "), timestampCell(r.Concept.StaleAfter))
	}

	return t.flush()
}

// reviewRowJSON は okf review --format json の 1 行(設計 3.13)。
type reviewRowJSON struct {
	listRowJSON

	Reasons []okf.Reason `json:"reasons"`
}

func reviewJSON(reviews []okf.Review, now time.Time) any {
	out := make([]reviewRowJSON, len(reviews))
	for i, r := range reviews {
		out[i] = reviewRowJSON{newListRowJSON(okf.Row{Concept: r.Concept}, now), r.Reasons}
	}

	return struct {
		Concepts []reviewRowJSON `json:"concepts"`
	}{out}
}
