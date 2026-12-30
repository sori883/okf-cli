package okf_test

import (
	"slices"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

var (
	reviewNow  = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	reviewSoon = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
)

const verifiedAugust = "verified: { by: \"human:alice\", at: \"2026-08-01\" }\n"

// 1 つの概念の理由(設計 3.13、決定 D77)。soon は --within 30d にあたる。
func TestReviewReasons(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		frontmatter string
		want        []okf.Reason
	}{
		{"nothing written", "", []okf.Reason{okf.ReasonNeverVerified}},
		{"verified by a human", verifiedAugust, nil},
		{"verified by a machine only", "verified: { by: \"process:nightly\", at: \"2026-08-01\" }\n", nil},
		{"expired at this instant", verifiedAugust + "stale_after: \"2026-09-01T00:00:00Z\"\n", []okf.Reason{okf.ReasonExpired}},
		{"expires a second later", verifiedAugust + "stale_after: \"2026-09-01T00:00:01Z\"\n", []okf.Reason{okf.ReasonExpiresSoon}},
		{"expires at the end of the window", verifiedAugust + "stale_after: \"2026-10-01T00:00:00Z\"\n", []okf.Reason{okf.ReasonExpiresSoon}},
		{"expires after the window", verifiedAugust + "stale_after: \"2026-10-01T00:00:01Z\"\n", nil},
		{"malformed expiry", verifiedAugust + "stale_after: soon\n", []okf.Reason{okf.ReasonMalformedExpiry}},
		{"changed after the verification", verifiedAugust + "generated: { by: \"human:bob\", at: \"2026-08-02\" }\n", []okf.Reason{okf.ReasonChanged}},
		{"verified again after the change", "generated: { by: \"human:bob\", at: \"2026-08-02\" }\nverified:\n  - { by: \"human:alice\", at: \"2026-08-01\" }\n  - { by: \"human:alice\", at: \"2026-08-03\" }\n", nil},
		{"unreadable verification time", "verified: { by: \"human:alice\", at: someday }\n", []okf.Reason{okf.ReasonNeverVerified}},
		{"every reason that applies, in order", "stale_after: \"2026-08-01\"\n", []okf.Reason{okf.ReasonExpired, okf.ReasonNeverVerified}},
		{"draft", "status: draft\n", []okf.Reason{okf.ReasonNeverVerified}},
		{"unknown status", "status: wip\n", []okf.Reason{okf.ReasonNeverVerified}},
		{"deprecated", "status: deprecated\nstale_after: \"2026-08-01\"\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{"index.md": rootIndex, "a.md": "---\ntype: Note\n" + tt.frontmatter + "---\n"})
			var got []okf.Reason
			for _, r := range b.Review(okf.Query{Now: reviewNow}, reviewSoon) {
				got = r.Reasons
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("reasons = %q, want %q", got, tt.want)
			}
		})
	}
}

// soon がゼロなら期限間近を理由にしない。
func TestReviewWithoutSoon(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Note\nstale_after: \"2026-09-02\"\n" + verifiedAugust + "---\n",
	})
	if got := b.Review(okf.Query{Now: reviewNow}, time.Time{}); len(got) != 0 {
		t.Errorf("Review = %v, want none", got)
	}
}

// 最初の理由の順に並べ、期限切れと期限間近の中は期限の早い順、残りは ID の順(設計 3.13)。
func TestReviewOrder(t *testing.T) {
	t.Parallel()
	with := func(frontmatter string) string { return "---\ntype: Note\n" + frontmatter + "---\n" }
	b := readBundle(t, map[string]string{
		"index.md":         rootIndex,
		"a-never.md":       with(""),
		"b-never-dated.md": with("stale_after: \"2027-01-01\"\n"),
		"c-changed.md":     with(verifiedAugust + "generated: { by: \"human:bob\", at: \"2026-08-02\" }\n"),
		"d-soon-late.md":   with(verifiedAugust + "stale_after: \"2026-09-20\"\n"),
		"e-soon-early.md":  with("stale_after: \"2026-09-10\"\n"),
		"f-malformed.md":   with(verifiedAugust + "stale_after: soon\n"),
		"g-expired-new.md": with(verifiedAugust + "stale_after: \"2026-08-30\"\n"),
		"h-expired-old.md": with(verifiedAugust + "stale_after: \"2026-01-01\"\n"),
		"i-expired-old.md": with(verifiedAugust + "stale_after: \"2026-01-01\"\n"),
		"j-deprecated.md":  with("status: deprecated\n"),
		"k-fine.md":        with(verifiedAugust),
	})
	want := []string{
		"h-expired-old", "i-expired-old", "g-expired-new", "f-malformed", "e-soon-early", "d-soon-late",
		"c-changed", "a-never", "b-never-dated",
	}
	var got []string
	for _, r := range b.Review(okf.Query{Now: reviewNow}, reviewSoon) {
		got = append(got, r.Concept.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// 絞り込みは okf list と同じ。status で deprecated を選んでも、見直しには出ない(決定 D77)。
func TestReviewQuery(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Note\nowner: alice\n---\n",
		"b.md":     "---\ntype: Memo\nowner: alice\ntags: [x]\n---\n",
		"c.md":     "---\ntype: Memo\nowner: alice\nstatus: deprecated\n---\n",
	})
	memo := okf.Query{Types: []string{"Memo"}, Tags: []string{"x"}, Now: reviewNow}
	memo.Filter("owner", "alice")
	deprecated := okf.Query{Now: reviewNow}
	deprecated.Filter("status", "deprecated")
	for _, tt := range []struct {
		name string
		q    okf.Query
		want int
	}{{"type, tag, and filter", memo, 1}, {"deprecated", deprecated, 0}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := b.Review(tt.q, time.Time{}); len(got) != tt.want {
				t.Errorf("Review returned %d concepts, want %d", len(got), tt.want)
			}
		})
	}
}
