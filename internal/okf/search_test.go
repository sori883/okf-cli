package okf_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sori883/okf-cli/internal/okf"
)

func search(t *testing.T, b *okf.Bundle, q okf.Query, text string) *okf.SearchResult {
	t.Helper()
	r, err := b.Search(q, text)
	if err != nil {
		t.Fatalf("Search(%q): %v", text, err)
	}
	return r
}

func hitIDs(r *okf.SearchResult) []string {
	var ids []string
	for _, h := range r.Hits {
		ids = append(ids, h.Concept.ID)
	}
	return ids
}

// noteWith は本文だけを持つ概念。
func noteWith(body string) string { return "---\ntype: Note\n---\n\n" + body + "\n" }

// 語が当たるか(決定 D78)。表記の違いはそろえ、言い換えと語幹はそろえない。
func TestSearchWords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		body, query string
		want        bool
	}{
		{"ＫＰＩを見る", "kpi", true},
		{"kpi を見る", "ＫＰＩ", true},
		{"Revenue report", "revenue", true},
		{"ｻｰﾊﾞｰの手順", "サーバー", true},
		{"サーバーの手順", "ｻｰﾊﾞｰ", true},
		{"か\u3099いよう", "がい", true},
		{"がいよう", "か\u3099い", true},
		{"サーバの手順", "サーバー", true},
		{"売上計上の基準", "計上", true},
		{"売上KPIの定義", "kpi", true},
		{"2026年の計画", "2026", true},
		{"fiscal_year", "year", true},
		{"税金の区分", "税", true},
		{"課税の区分", "税", true},
		{"税", "税", true},
		{"東京都の税", "京都", true},
		{"人々の話", "人々", true},
		{"見積の話", "みつもり", false},
		{"売上の話", "収益", false},
		{"revenue", "rev", false},
		{"売り上げ。計画", "げ計", false},
	}
	for _, tt := range tests {
		t.Run(tt.body+"/"+tt.query, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{"index.md": rootIndex, "a.md": noteWith(tt.body)})
			if got := len(search(t, b, okf.Query{}, tt.query).Hits) == 1; got != tt.want {
				t.Errorf("%q in %q: match = %t, want %t", tt.query, tt.body, got, tt.want)
			}
		})
	}
}

// 検索するのは ID、題名、説明、タグ、本文。ほかの frontmatter と予約ファイルは検索しない。
func TestSearchFields(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":       "---\nokf_version: \"0.3\"\n---\n\n監査\n",
		"log.md":         "# 2026-08-01\n\n* 監査\n",
		"audit-guide.md": noteWith("手順。"),
		"body.md":        noteWith("監査の話。"),
		"description.md": "---\ntype: Note\ndescription: 監査の説明\n---\n",
		"other.md":       "---\ntype: 監査\nowner: 監査\n---\n",
		"tag.md":         "---\ntype: Note\ntags: [x, 監査]\n---\n",
		"title.md":       "---\ntype: Note\ntitle: 監査の題名\n---\n",
	})
	got := hitIDs(search(t, b, okf.Query{}, "監査"))
	slices.Sort(got)
	if want := []string{"body", "description", "tag", "title"}; !slices.Equal(got, want) {
		t.Errorf("監査: got %q, want %q", got, want)
	}
	if got, want := hitIDs(search(t, b, okf.Query{}, "guide")), []string{"audit-guide"}; !slices.Equal(got, want) {
		t.Errorf("guide: got %q, want %q", got, want)
	}
}

// 順位(決定 D79)。重みを変えても変わらない、はっきりした例だけを見る。
func TestSearchOrder(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("予定を確かめる。", 100)
	tests := []struct {
		name, query string
		filler      string // 並べたいもののほかに置く 8 つの概念の本文
		files       map[string]string
		want        []string // 先頭から
	}{
		{"unbroken word first", "売上計上", "予定。", map[string]string{
			"a.md": noteWith("売上の話。計上の話。"), "b.md": noteWith("売上計上の話。別の話。"),
		}, []string{"b", "a"}},
		{"unbroken word of three characters first", "東京都", "予定。", map[string]string{
			"a.md": noteWith("東京と京都の話。"), "b.md": noteWith("東京都の話と予定。"),
		}, []string{"b", "a"}},
		{"rare word first", "売上 計上", "売上のこと。", map[string]string{
			"a.md": noteWith("売上のこと。"), "b.md": noteWith("計上のこと。"),
		}, []string{"b", "a"}},
		{"more of the words first", "売上 計上", "予定。", map[string]string{
			"a.md": noteWith("売上のこと。"), "b.md": noteWith("売上、計上。"),
		}, []string{"b", "a"}},
		{"shorter concept first", "監査", "予定。", map[string]string{
			"a.md": noteWith("監査。" + long), "b.md": noteWith("監査。"),
		}, []string{"b", "a"}},
		{"more frequent first", "監査", "予定。", map[string]string{
			"a.md": noteWith("監査、予定、確認、手順。"), "b.md": noteWith("監査、監査、監査、手順。"),
		}, []string{"b", "a"}},
		{"title before body", "監査", "予定。", map[string]string{
			"a.md": "---\ntype: Note\ntitle: 予定\n---\n\n監査\n", "b.md": "---\ntype: Note\ntitle: 監査\n---\n\n予定\n",
		}, []string{"b", "a"}},
		{"tie goes to the ID", "監査", "予定。", map[string]string{
			"b.md": noteWith("監査。"), "a.md": noteWith("監査。"), "c.md": noteWith("監査。"),
		}, []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.files["index.md"] = rootIndex
			for i := range 8 {
				tt.files[fmt.Sprintf("z/filler%d.md", i)] = noteWith(tt.filler)
			}
			got := hitIDs(search(t, readBundle(t, tt.files), okf.Query{}, tt.query))
			if len(got) < len(tt.want) || !slices.Equal(got[:len(tt.want)], tt.want) {
				t.Errorf("%s: order = %q, want it to start with %q", tt.query, got, tt.want)
			}
		})
	}
}

// 語の珍しさはバンドル全体で数えるので、絞り込んでも残った概念の順は変わらない(決定 D79)。
// Note だけで数えると 計上 のほうがありふれた語になり、x が先になる。
func TestSearchFilterKeepsOrder(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"index.md": rootIndex,
		"x.md":     noteWith("売上のこと。"),
		"y.md":     noteWith("計上のこと。"),
		"z.md":     noteWith("計上。" + strings.Repeat("予定を確かめる。", 50)),
	}
	for i := range 8 {
		files[fmt.Sprintf("memo%d.md", i)] = "---\ntype: Memo\n---\n\n売上のこと。\n"
	}
	got := hitIDs(search(t, readBundle(t, files), okf.Query{Types: []string{"Note"}}, "売上 計上"))
	if len(got) != 3 || slices.Index(got, "y") > slices.Index(got, "x") {
		t.Errorf("order = %q, want all three with y before x", got)
	}
}

// deprecated の扱い(決定 D74、D80、設計 3.14)。
func TestSearchDeprecated(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"gone.md":  "---\ntype: Memo\nstatus: deprecated\n---\n\n監査の古い手順。\n",
		"new.md":   "---\ntype: Note\n---\n\n新しい手順。\n",
		"old.md":   "---\ntype: Note\nstatus: deprecated\nsuperseded_by: new.md\n---\n\n監査の手順。\n",
	})
	tests := []struct {
		name       string
		q          okf.Query
		want       []string
		wantHidden int
	}{
		{"hidden and counted", okf.Query{HideDeprecated: true}, nil, 2},
		{"only hidden concepts that fit the filters count", okf.Query{HideDeprecated: true, Types: []string{"Memo"}}, nil, 1},
		{"requested status", okf.Query{HideDeprecated: true, Statuses: []okf.Status{okf.StatusDeprecated}}, []string{"gone", "old"}, 0},
		{"included", okf.Query{}, []string{"gone", "old"}, 0},
		{"current gives the replacement", okf.Query{HideDeprecated: true, Current: true}, []string{"new"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := search(t, b, tt.q, "監査")
			got := hitIDs(r)
			slices.Sort(got)
			if !slices.Equal(got, tt.want) || r.HiddenDeprecated != tt.wantHidden {
				t.Errorf("got %q with %d hidden, want %q with %d hidden", got, r.HiddenDeprecated, tt.want, tt.wantHidden)
			}
		})
	}

	t.Run("replacement row", func(t *testing.T) {
		t.Parallel()
		r := search(t, b, okf.Query{Current: true}, "監査")
		if len(r.Hits) != 1 || !slices.Equal(r.Hits[0].Replaces, []string{"old"}) || r.Hits[0].Match != "" {
			t.Errorf("Hits = %+v, want one row that replaces old, with no match", r.Hits)
		}
	})
}

// 置き換え先の点数は、置き換えた概念の点数より低くならない(設計 3.14)。
func TestSearchReplacementTakesTheHigherScore(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     noteWith("監査。" + strings.Repeat("予定を確かめる。", 50)),
		"new.md":   noteWith("新しい手順。"),
		"old.md":   "---\ntype: Note\ntitle: 監査\nstatus: deprecated\nsuperseded_by: new.md\n---\n\n監査。\n",
	})
	if got, want := hitIDs(search(t, b, okf.Query{Current: true}, "監査")), []string{"new", "a"}; !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// 検索できる語のない問い合わせは断る。
func TestSearchWithoutWords(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{"index.md": rootIndex, "a.md": noteWith("監査。")})
	for _, text := range []string{"", " \t", "!?", "、。「」"} {
		if _, err := b.Search(okf.Query{}, text); !errors.Is(err, okf.ErrNoSearchWords) {
			t.Errorf("Search(%q): error = %v, want ErrNoSearchWords", text, err)
		}
	}
}

// 当たった箇所(設計 3.14)。
func TestSearchMatch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, src, query, want string
	}{
		{"line with the most words", noteWith("売上の話。\n\n  売上と計上の話。\n\n売上と計上の別の話。"), "売上 計上", "売上と計上の話。"},
		{"description before body", "---\ntype: Note\ndescription: 監査の説明\n---\n\n監査の本文\n", "監査", "監査の説明"},
		{"as written", noteWith("ｻｰﾊﾞｰとＫＰＩ"), "サーバー", "ｻｰﾊﾞｰとＫＰＩ"},
		{"title only", "---\ntype: Note\ntitle: 監査\n---\n\n本文\n", "監査", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{"index.md": rootIndex, "a.md": tt.src})
			r := search(t, b, okf.Query{}, tt.query)
			if len(r.Hits) != 1 || r.Hits[0].Match != tt.want {
				t.Errorf("Hits = %+v, want one hit with Match %q", r.Hits, tt.want)
			}
		})
	}
}

// 80 文字を超える行は、当たった語の周りだけを、書かれたまま出す。
func TestSearchMatchCutsLongLines(t *testing.T) {
	t.Parallel()
	left, right := strings.Repeat("ｶﾞあ", 100), strings.Repeat("いか\u3099", 100)
	for _, tt := range []struct {
		name, line        string
		cutLeft, cutRight bool
	}{
		{"middle", left + "監査" + right, true, true},
		{"start", "監査" + right, false, true},
		{"end", left + "監査", true, false},
		{"exactly 80", "監査" + strings.Repeat("あ", 78), false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{"index.md": rootIndex, "a.md": noteWith(tt.line)})
			r := search(t, b, okf.Query{}, "監査")
			if len(r.Hits) != 1 {
				t.Fatalf("Hits = %+v, want one", r.Hits)
			}
			got := r.Hits[0].Match
			inner := strings.TrimSuffix(strings.TrimPrefix(got, "…"), "…")
			if strings.HasPrefix(got, "…") != tt.cutLeft || strings.HasSuffix(got, "…") != tt.cutRight {
				t.Errorf("Match = %q: wrong ellipses", got)
			}
			if n := utf8.RuneCountInString(inner); n > 80 || !strings.Contains(inner, "監査") || !strings.Contains(tt.line, inner) {
				t.Errorf("Match = %q (%d characters), want at most 80 characters of the line around the word", got, n)
			}
		})
	}
}

// 概念でない .md を数える。予約ファイルと資産は数えない(決定 D80)。
func TestNotSearched(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":     rootIndex,
		"sub/index.md": "# Sub\n",
		"log.md":       "# 2026-08-01\n",
		"a.md":         conceptOnlyType,
		"plain.md":     "監査\n",
		"broken.md":    "---\ntype: [\n---\n",
		"no-type.md":   "---\ntitle: x\n---\n",
		"asset.txt":    "監査\n",
	})
	if got := b.NotSearched(); got != 3 {
		t.Errorf("NotSearched = %d, want 3", got)
	}
}

// どんな本文と問い合わせでもパニックせず、当たった箇所は正しい UTF-8 の、本文の一部になる。
func FuzzSearch(f *testing.F) {
	f.Add("売上計上の話。", "売上計上")
	f.Add("ｻｰﾊﾞｰ か\u3099 ㍿ ﬁ", "サーバー が 株式 fi")
	f.Add(strings.Repeat("a\u0301", 200)+" x", "x á")
	f.Fuzz(func(t *testing.T, body, query string) {
		if !utf8.ValidString(body) {
			t.Skip("not a concept (D07)")
		}
		b := readBundle(t, map[string]string{"index.md": rootIndex, "a.md": noteWith(body)})
		r, err := b.Search(okf.Query{}, query)
		if err != nil {
			if !errors.Is(err, okf.ErrNoSearchWords) {
				t.Fatal(err)
			}
			return
		}
		for _, h := range r.Hits {
			inner := strings.TrimSuffix(strings.TrimPrefix(h.Match, "…"), "…")
			if !utf8.ValidString(h.Match) || !strings.Contains(body, inner) {
				t.Errorf("Match = %q is not part of %q", h.Match, body)
			}
		}
	})
}
