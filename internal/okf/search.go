package okf

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// BM25 の定数。順位を決める値はここだけに置く(決定 D79)。
const (
	bm25K1 = 1.2  // 同じ語が何度も出るときの伸び
	bm25B  = 0.75 // 長い概念を下げる強さ
	// labelWeight は、ID、題名、説明、タグを、本文の何回分として数えるか。
	labelWeight = 3
)

// Hit は検索に当たった概念 1 つ。
type Hit struct {
	Row

	Match string // 当たった箇所。説明にも本文にも当たっていなければ ""
}

// SearchResult は Search の結果。
type SearchResult struct {
	Hits             []Hit // 点数の高い順。同点は ID の順
	HiddenDeprecated int   // 当たったが、HideDeprecated で除いた概念の数
}

// Search は、q で絞り込んだ概念のうち、text の語を 1 つでも含むものを返す(設計 3.14)。
// 検索できる語がなければ ErrNoSearchWords。Current のとき、置き換え先の点数は、自分と、置き換えた概念の
// 点数のうち高いほう。
func (b *Bundle) Search(q Query, text string) (*SearchResult, error) {
	t := newTerms(text)
	if len(t.index) == 0 {
		return nil, fmt.Errorf("%q: %w", text, ErrNoSearchWords)
	}

	found := t.rank(b.Concepts)
	rows, hidden := b.rows(q, func(c *Concept) bool { return found[c].score > 0 })

	score := func(r Row) float64 {
		s := found[r.Concept].score
		for _, id := range r.Replaces {
			s = max(s, found[b.Concept(id)].score)
		}

		return s
	}
	// rows は ID の昇順なので、同点の概念は ID の順に残る。
	slices.SortStableFunc(rows, func(x, y Row) int { return cmp.Compare(score(y), score(x)) })

	hits := make([]Hit, len(rows))
	for i, r := range rows {
		hits[i] = Hit{Row: r, Match: t.excerpt(found[r.Concept].line)}
	}

	return &SearchResult{Hits: hits, HiddenDeprecated: hidden}, nil
}

// NotSearched は、概念でないので Search が見ない .md のファイルの数を返す。予約ファイルは数えない(決定 D80)。
func (b *Bundle) NotSearched() int {
	n := 0

	for _, why := range b.notConcepts {
		if why != reservedFile {
			n++
		}
	}

	return n
}

// document は、1 つの概念に語が出た回数と、そこから決まるもの。
type document struct {
	counts []int  // 語の番号ごとの、出た回数。本文のほかは labelWeight 倍で数える
	length int    // terms.scan が返す長さの和。counts と同じ重みを掛ける
	line   string // 説明と本文の行のうち、違う語を最も多く含む最初のもの。前後の空白は除く
	score  float64
}

// rank は、語を 1 つでも含む概念に BM25 の点数を付ける。語の珍しさと平均の長さは concepts の全体で数える。
func (t *terms) rank(concepts []*Concept) map[*Concept]document {
	var (
		docs    = make([]document, len(concepts))
		holders = make([]int, len(t.index)) // 語の番号ごとの、その語を含む概念の数
		total   = 0
	)

	for i, c := range concepts {
		docs[i] = t.read(c)
		total += docs[i].length

		for term, n := range docs[i].counts {
			if n > 0 {
				holders[term]++
			}
		}
	}

	average := float64(total) / float64(len(docs))
	found := map[*Concept]document{}

	for i, d := range docs {
		for term, n := range d.counts {
			if n == 0 {
				continue
			}

			tf, df := float64(n), float64(holders[term])
			idf := math.Log(1 + (float64(len(docs))-df+0.5)/(df+0.5))
			d.score += idf * tf * (bm25K1 + 1) / (tf + bm25K1*(1-bm25B+bm25B*float64(d.length)/average))
		}

		if d.score > 0 {
			found[concepts[i]] = d
		}
	}

	return found
}

// read は c に出る語を数える。項目や行をまたいで続きをつなげないように、項目と行ごとに読む。
func (t *terms) read(c *Concept) document {
	var (
		d     = document{counts: make([]int, len(t.index))}
		seen  = make([]int, len(t.index)) // 語の番号ごとの、最後に出た文字列の番号
		texts = 0
	)

	// count は s を数え、s に出る違う語の数を返す。
	count := func(s string, weight int) int {
		texts++

		kinds := 0
		length := t.scan(fold(s), func(term, _, _ int) {
			d.counts[term] += weight

			if seen[term] != texts {
				seen[term] = texts
				kinds++
			}
		})
		d.length += weight * length

		return kinds
	}

	count(c.ID, labelWeight)
	count(c.Title, labelWeight)

	for _, tag := range c.Tags {
		count(tag, labelWeight)
	}

	most := 0
	lines := func(s string, weight int) {
		for line := range strings.SplitSeq(s, "\n") {
			if kinds := count(line, weight); kinds > most {
				most, d.line = kinds, strings.TrimSpace(line)
			}
		}
	}

	lines(c.Description, labelWeight)
	lines(c.Body, 1)

	return d
}
