package okf_test

import (
	"slices"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// listIDs は q で絞った概念の ID。
func listIDs(b *okf.Bundle, q okf.Query) []string {
	var ids []string
	for _, r := range b.List(q) {
		ids = append(ids, r.Concept.ID)
	}
	return ids
}

// Query.Filter は frontmatter のトップレベルのキーで絞る(決定 D75)。
func TestQueryFilter(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":  rootIndex,
		"alias.md":  "---\ntype: Note\nauthor: &a alice\nowner: *a\n---\n",
		"deep.md":   "---\ntype: Note\nowner: { name: alice }\n---\n",
		"empty.md":  "---\ntype: Note\nowner: \"\"\nflag: true\n---\n",
		"list.md":   "---\ntype: Note\nowner: [bob, alice]\ntags: [x]\n---\n",
		"number.md": "---\ntype: Note\npriority: 014\nflag: \"true\"\n---\n",
		"old.md":    "---\ntype: Memo\nowner: alice\nstatus: deprecated\n---\n",
		"quoted.md": "---\ntype: Memo\nowner: \"alice\"\nstatus: stable\nnote: a=b\n---\n",
	})
	type kv struct{ key, value string }
	tests := []struct {
		name    string
		filters []kv
		want    []string
	}{
		{"scalar, alias, and list element", []kv{{"owner", "alice"}}, []string{"alias", "list", "old", "quoted"}},
		{"same key is ORed", []kv{{"priority", "014"}, {"priority", "x"}}, []string{"number"}},
		{"different keys are ANDed", []kv{{"owner", "alice"}, {"note", "a=b"}}, []string{"quoted"}},
		{"whole value, case-sensitive", []kv{{"owner", "Alice"}, {"owner", "ali"}}, nil},
		{"number is compared as written", []kv{{"priority", "14"}}, nil},
		{"quoting does not matter", []kv{{"flag", "true"}}, []string{"empty", "number"}},
		{"absent key", []kv{{"nope", "alice"}}, nil},
		{"nested key is not reached", []kv{{"owner.name", "alice"}}, nil},
		{"type is the type filter", []kv{{"type", "Memo"}}, []string{"old", "quoted"}},
		{"tags is the tag filter", []kv{{"tags", "x"}}, []string{"list"}},
		{"absent status is stable", []kv{{"status", "stable"}, {"type", "Memo"}, {"type", "Note"}}, []string{"alias", "deep", "empty", "list", "number", "quoted"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var q okf.Query
			for _, f := range tt.filters {
				q.Filter(f.key, f.value)
			}
			if got := listIDs(b, q); !slices.Equal(got, tt.want) {
				t.Errorf("filters %v: got %q, want %q", tt.filters, got, tt.want)
			}
		})
	}
}

// status を Filter で選ぶと、Statuses と同じく HideDeprecated に勝つ(決定 D74、D75)。
// Statuses と Filter の status は OR。
func TestQueryFilterStatusIsStatuses(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"draft.md": "---\ntype: Note\nstatus: draft\n---\n",
		"new.md":   "---\ntype: Note\n---\n",
		"old.md":   "---\ntype: Note\nstatus: deprecated\n---\n",
	})
	q := okf.Query{HideDeprecated: true, Statuses: []okf.Status{okf.StatusDraft}}
	q.Filter("status", "deprecated")
	if got, want := listIDs(b, q), []string{"draft", "old"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Query.Fresh は Now の時点で fresh な概念だけを残す(決定 D76)。
func TestQueryFresh(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"bad.md":   "---\ntype: Note\nstale_after: soon\n---\n",
		"date.md":  "---\ntype: Note\nstale_after: \"2026-06-01\"\n---\n",
		"none.md":  "---\ntype: Note\n---\n",
	})
	at := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name string
		now  time.Time
		want []string
	}{
		{"just before stale_after", at.Add(-time.Second), []string{"date", "none"}},
		{"at stale_after", at, []string{"none"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := listIDs(b, okf.Query{Fresh: true, Now: tt.now}); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
