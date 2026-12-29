package okf_test

import (
	"slices"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// Query.HideDeprecated は deprecated の概念を除く(決定 D74)。語彙外の status は除かない。
// Statuses か Current があるときは効かない。
func TestListHideDeprecated(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"draft.md": "---\ntype: Metric\nstatus: draft\n---\n",
		"new.md":   "---\ntype: Reference\n---\n",
		"odd.md":   "---\ntype: Metric\nstatus: experimental\n---\n",
		"old.md":   "---\ntype: Metric\nstatus: deprecated\nsuperseded_by: new.md\n---\n",
	})
	tests := []struct {
		name string
		q    okf.Query
		want []string
	}{
		{"alone", okf.Query{HideDeprecated: true}, []string{"draft", "new", "odd"}},
		{"with a type, does not follow superseded_by", okf.Query{HideDeprecated: true, Types: []string{"Metric"}}, []string{"draft", "odd"}},
		{"a requested status wins", okf.Query{HideDeprecated: true, Statuses: []okf.Status{okf.StatusDeprecated}}, []string{"old"}},
		{"a requested status wins among others", okf.Query{HideDeprecated: true, Statuses: []okf.Status{okf.StatusDeprecated, okf.StatusDraft}}, []string{"draft", "old"}},
		{"current still follows superseded_by", okf.Query{HideDeprecated: true, Current: true, Types: []string{"Metric"}}, []string{"draft", "new"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, r := range b.List(tt.q) {
				got = append(got, r.Concept.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("List(%+v) = %q, want %q", tt.q, got, tt.want)
			}
		})
	}
}
