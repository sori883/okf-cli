package okf_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// 現在の知識への絞り込み(Query.Current、設計 3.5 の --current の手順)を、決定 D44、D45、Row.Replaces の中身、
// ほかの絞り込みとの組み合わせで確かめる(設計 5.3 ステップ 3)。スイートの層 B2 が問うこと
// (deprecated と語彙外の status を除き、stable と欠落を残す)は繰り返さない。

// wantRow は List の 1 行の期待。Replaces が nil なら空であること。
type wantRow struct {
	ID       string
	Replaces []string
}

func formatRows(rows []wantRow) string {
	if len(rows) == 0 {
		return "(none)"
	}
	var sb strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&sb, "\n  %s replaces %q", r.ID, r.Replaces)
	}
	return sb.String()
}

// assertRows は b.List(q) の行が、並びも含めてちょうど want であることを確かめる。
func assertRows(t *testing.T, b *okf.Bundle, q okf.Query, want []wantRow) {
	t.Helper()
	var got []wantRow
	for _, r := range b.List(q) {
		got = append(got, wantRow{ID: r.Concept.ID, Replaces: r.Replaces})
	}
	ok := len(got) == len(want)
	for i := 0; ok && i < len(want); i++ {
		ok = got[i].ID == want[i].ID && slices.Equal(got[i].Replaces, want[i].Replaces)
	}
	if !ok {
		t.Errorf("List(%+v):%s\nwant:%s", q, formatRows(got), formatRows(want))
	}
}

// deprecatedBy は superseded_by が target の deprecated な概念。
func deprecatedBy(target string) string {
	return "---\ntype: Metric\nstatus: deprecated\nsuperseded_by: " + target + "\n---\n"
}

// withStatus は status が s の概念。
func withStatus(s string) string {
	return "---\ntype: Metric\nstatus: " + s + "\n---\n"
}

var currentOnly = okf.Query{Current: true}

// D44: draft は現在の知識に入り、deprecated の置き換え先にもなる。
func TestCurrentD44Draft(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"draft.md": withStatus("draft"),
		"old.md":   deprecatedBy("draft.md"),
		"plan.md":  withStatus("draft"),
	})
	assertRows(t, b, currentOnly, []wantRow{{"draft", []string{"old"}}, {"plan", nil}})
}

// D45: deprecated の概念を順にたどり、最初に現れた現在の概念を置き換え先とする。循環、存在しない先、
// 概念でない先、語彙外の status の先では置き換え先なし。置き換え先の行は 1 つで、Replaces は ID の昇順。
// どのケースにも置き換えと関係のない stable な概念 z を置く。
func TestCurrentD45SupersededBy(t *testing.T) {
	t.Parallel()
	z := wantRow{"z", nil}
	tests := []struct {
		name  string
		files map[string]string
		want  []wantRow
	}{
		{
			name:  "chain of deprecated concepts",
			files: map[string]string{"a.md": deprecatedBy("b.md"), "b.md": deprecatedBy("c.md"), "c.md": conceptOnlyType},
			want:  []wantRow{{"c", []string{"a", "b"}}, z},
		},
		{
			// c は draft なので現在の概念。c の superseded_by は deprecated でないのでたどらない(D39)。
			name: "first current concept ends the chain",
			files: map[string]string{
				"a.md": deprecatedBy("b.md"),
				"b.md": deprecatedBy("c.md"),
				"c.md": "---\ntype: Metric\nstatus: draft\nsuperseded_by: d.md\n---\n",
				"d.md": conceptOnlyType,
			},
			want: []wantRow{{"c", []string{"a", "b"}}, {"d", nil}, z},
		},
		{
			name: "root and relative paths across directories",
			files: map[string]string{
				"old/b.md": deprecatedBy("../new/c.md"),
				"old/a.md": deprecatedBy("/new/c.md"),
				"new/c.md": conceptOnlyType,
			},
			want: []wantRow{{"new/c", []string{"old/a", "old/b"}}, z},
		},
		{
			name:  "cycle",
			files: map[string]string{"a.md": deprecatedBy("b.md"), "b.md": deprecatedBy("a.md")},
			want:  []wantRow{z},
		},
		{
			name:  "concept that supersedes itself",
			files: map[string]string{"a.md": deprecatedBy("a.md")},
			want:  []wantRow{z},
		},
		{
			name:  "missing target",
			files: map[string]string{"a.md": deprecatedBy("gone.md"), "b.md": deprecatedBy("c.md"), "c.md": deprecatedBy("gone.md")},
			want:  []wantRow{z},
		},
		{
			name:  "deprecated target without superseded_by",
			files: map[string]string{"a.md": deprecatedBy("b.md"), "b.md": withStatus("deprecated")},
			want:  []wantRow{z},
		},
		{
			name: "targets that are not concepts",
			files: map[string]string{
				"a.md":          deprecatedBy("README.md"),
				"README.md":     "# Readme\n",
				"b.md":          deprecatedBy("notes.md"),
				"notes.md":      "---\ntitle: Notes\n---\n",
				"c.md":          deprecatedBy("data.csv"),
				"data.csv":      "a,b\n",
				"d.md":          deprecatedBy("sub/index.md"),
				"sub/index.md":  "# Sub\n",
				"e.md":          deprecatedBy("sub/"),
				"f.md":          deprecatedBy("https://example.com/z.md"),
				"g.md":          deprecatedBy("../z.md"),
				"h.md":          deprecatedBy("my concept.md"), // 空白を含む値は unresolved(D35)
				"my concept.md": conceptOnlyType,
			},
			want: []wantRow{{"my concept", nil}, z},
		},
		{
			name:  "target with an unknown status",
			files: map[string]string{"a.md": deprecatedBy("b.md"), "b.md": withStatus("experimental")},
			want:  []wantRow{z},
		},
		{
			name:  "chain that reaches a status that is not a string",
			files: map[string]string{"a.md": deprecatedBy("b.md"), "b.md": deprecatedBy("c.md"), "c.md": withStatus("[stable]")},
			want:  []wantRow{z},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"index.md": rootIndex, "z.md": conceptOnlyType}
			maps.Copy(files, tt.files)
			assertRows(t, readBundle(t, files), currentOnly, tt.want)
		})
	}
}

// 設計 3.5 の --current の手順: ほかの絞り込みに合う概念のうち現在のものを残し、ほかの絞り込みに合う
// deprecated の概念の置き換え先を、ほかの絞り込みに合わなくても加える。
func TestCurrentWithOtherFilters(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":   rootIndex,
		"m/new.md":   "---\ntype: Metric\ntags: [finance]\nstale_after: \"2026-12-31\"\n---\n",
		"r/old.md":   "---\ntype: Report\ntags: [finance]\nstatus: deprecated\nsuperseded_by: /m/new.md\nstale_after: \"2026-01-01\"\n---\n",
		"r/draft.md": "---\ntype: Report\ntags: [ops]\nstatus: draft\n---\n",
		"r/odd.md":   "---\ntype: Report\ntags: [finance]\nstatus: experimental\n---\n",
		"r/gone.md":  "---\ntype: Report\nstatus: deprecated\nsuperseded_by: missing.md\n---\n",
		"t/orders.md": "---\ntype: Table\ntags: [sales]\nstatus: deprecated\nsuperseded_by: orders-v2.md\n" +
			"verified: { by: \"human:bob\", at: \"2026-06-01T00:00:00Z\" }\n---\n",
		"t/orders-v2.md": "---\ntype: Table\ntags: [sales]\n---\n",
	})
	newReplacesOld := wantRow{"m/new", []string{"r/old"}}
	ordersV2 := wantRow{"t/orders-v2", []string{"t/orders"}}
	tests := []struct {
		name string
		q    okf.Query
		want []wantRow
	}{
		{"no other filter", currentOnly, []wantRow{newReplacesOld, {"r/draft", nil}, ordersV2}},
		{"replacement of another type is added", okf.Query{Current: true, Types: []string{"Report"}}, []wantRow{newReplacesOld, {"r/draft", nil}}},
		{"replacement that matches is one row", okf.Query{Current: true, Tags: []string{"finance"}}, []wantRow{newReplacesOld}},
		{"fresh replacement of a stale concept", okf.Query{Current: true, Stale: true, Now: decisionNow}, []wantRow{newReplacesOld}},
		{"unverified replacement of a human-reviewed concept", okf.Query{Current: true, Tiers: []okf.TrustTier{okf.HumanReviewed}}, []wantRow{ordersV2}},
		{"status deprecated keeps only replacements", okf.Query{Current: true, Statuses: []okf.Status{okf.StatusDeprecated}}, []wantRow{newReplacesOld, ordersV2}},
		{"status draft", okf.Query{Current: true, Statuses: []okf.Status{okf.StatusDraft}}, []wantRow{{"r/draft", nil}}},
		{"unknown status is never current", okf.Query{Current: true, Statuses: []okf.Status{"experimental"}}, nil},
		{"deprecated concept that fails a filter is not followed", okf.Query{Current: true, Types: []string{"Table"}, Tags: []string{"finance"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertRows(t, b, tt.q, tt.want)
		})
	}
}

// Replaces に入るのは、ほかの絞り込みに合い、手順 2 でたどった deprecated の概念だけ。
// 設計 3.5 の手順 3「その行を置き換え先とした deprecated の概念」を、手順 2 でたどった概念と読む
// (§5.4 は絞り込んだ結果について置き換え先を返すとする)。たどる途中の deprecated の概念には、
// ほかの絞り込みをかけない(D45)。
func TestCurrentReplacesListsOnlyMatchedConcepts(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"m/new.md": "---\ntype: Metric\ntags: [finance]\n---\n",
		"m/old.md": deprecatedBy("new.md"),
		"m/mid.md": deprecatedBy("new.md"),
		"r/old.md": "---\ntype: Report\nstatus: deprecated\nsuperseded_by: /m/mid.md\n---\n",
	})
	tests := []struct {
		name string
		q    okf.Query
		want []wantRow
	}{
		{"no other filter", currentOnly, []wantRow{{"m/new", []string{"m/mid", "m/old", "r/old"}}}},
		{"through a deprecated concept of another type", okf.Query{Current: true, Types: []string{"Report"}}, []wantRow{{"m/new", []string{"r/old"}}}},
		{"no deprecated concept matches", okf.Query{Current: true, Tags: []string{"finance"}}, []wantRow{{"m/new", nil}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertRows(t, b, tt.q, tt.want)
		})
	}
}
