package okf_test

import (
	"slices"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// Bundle.List の絞り込み(設計 3.5、5.3 ステップ 2)。同じフィールドの中は OR、フィールドどうしは AND、
// Stale は Now の時点で決まる。Current はステップ 3 で確かめる(設計 5.1 規則 3)。
func TestList(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		// unverified。2026-06-01 から stale。
		"a.md": "---\ntype: Metric\ntags: [x, y]\nstatus: stable\nstale_after: \"2026-06-01\"\n---\n",
		// human-reviewed。fresh。
		"b.md": "---\ntype: Playbook\ntags: [y]\nstatus: draft\nverified:\n  - { by: \"human:alice\", at: \"2026-01-01\" }\n---\n",
		// unverified。stale_after を解釈できないので、いつでも fresh でない。
		"c.md": "---\ntype: Metric\ntags: [z]\nstatus: deprecated\nstale_after: soon\n---\n",
		// machine-confirmed。語彙外の status。
		"d.md": "---\ntype: Reference\nstatus: experimental\nverified:\n  - { by: \"process:nightly\", at: \"2026-01-01\" }\n---\n",
		// status の欠落は stable。
		"e.md": "---\ntype: Reference\n---\n",
	})
	sep := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	may := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	jun := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		q    okf.Query
		want []string
	}{
		{"empty query keeps everything", okf.Query{}, []string{"a", "b", "c", "d", "e"}},
		{"types are ORed", okf.Query{Types: []string{"Metric", "Playbook"}}, []string{"a", "b", "c"}},
		{"tags are ORed", okf.Query{Tags: []string{"x", "z"}}, []string{"a", "c"}},
		{"absent status is stable", okf.Query{Statuses: []okf.Status{okf.StatusStable}}, []string{"a", "e"}},
		{"statuses are ORed and compared raw", okf.Query{Statuses: []okf.Status{okf.StatusDeprecated, "experimental"}}, []string{"c", "d"}},
		{"tiers are ORed", okf.Query{Tiers: []okf.TrustTier{okf.HumanReviewed, okf.MachineConfirmed}}, []string{"b", "d"}},
		{"unverified tier", okf.Query{Tiers: []okf.TrustTier{okf.Unverified}}, []string{"a", "c", "e"}},
		{"stale keeps stale and malformed", okf.Query{Stale: true, Now: sep}, []string{"a", "c"}},
		{"stale depends on now", okf.Query{Stale: true, Now: may}, []string{"c"}},
		{"stale at the stale_after instant", okf.Query{Stale: true, Now: jun}, []string{"a", "c"}},
		{"now alone does not filter", okf.Query{Types: []string{"Metric"}, Now: sep}, []string{"a", "c"}},
		{"fields are ANDed", okf.Query{Types: []string{"Metric"}, Tags: []string{"y"}}, []string{"a"}},
		{"type and stale", okf.Query{Types: []string{"Metric"}, Stale: true, Now: may}, []string{"c"}},
		{"tag and tier", okf.Query{Tags: []string{"y"}, Tiers: []okf.TrustTier{okf.HumanReviewed}}, []string{"b"}},
		{"no concept matches every field", okf.Query{Types: []string{"Metric"}, Statuses: []okf.Status{okf.StatusDraft}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rows := b.List(tt.q)
			var got []string
			for _, r := range rows {
				got = append(got, r.Concept.ID)
				if len(r.Replaces) != 0 {
					t.Errorf("row %s: Replaces = %q, want none without Current", r.Concept.ID, r.Replaces)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("List(%+v) IDs = %q, want %q", tt.q, got, tt.want)
			}
		})
	}
}
