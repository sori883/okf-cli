package okf

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// excerptWidth は、当たった箇所として出す文字数の上限。
const excerptWidth = 80

// excerpt は行 line を書かれたまま返す。excerptWidth 文字を超えるなら、違う語を最も多く含むところの周りだけを
// 残し、省いた側に … を付ける。
func (t *terms) excerpt(line string) string {
	if utf8.RuneCountInString(line) <= excerptWidth {
		return line
	}

	folded, pieces := align(line)
	from, to := t.densest(folded, pieces)
	last := len(pieces) - 1

	start := max(0, min(from-(excerptWidth-(to-from))/2, pieces[last].char-excerptWidth))
	i := sort.Search(last, func(i int) bool { return pieces[i].char >= start })
	// 1 つの単位だけで excerptWidth 文字を超えるときも、その単位は出す。
	j := max(i+1, sort.Search(last, func(j int) bool { return pieces[j+1].char > pieces[i].char+excerptWidth }))

	out := line[pieces[i].at:pieces[j].at]
	if i > 0 {
		out = "…" + out
	}

	if j < last {
		out += "…"
	}

	return out
}

// piece は、行の途中で切らない単位の始まりの位置。
type piece struct {
	at     int // 行のバイト
	char   int // 行の文字
	folded int // そろえた行のバイト
}

// align は、そろえた line と、line を途中で切らない単位に分けた位置を返す。そろえると文字数が変わる(㍿ は 4 文字)
// ので、そろえた行の位置は、単位ごとに line の位置へ戻す。最後の要素は line の終わり。
func align(line string) (string, []piece) {
	var (
		p      piece
		pieces []piece
		folded strings.Builder
	)

	for p.at < len(line) {
		pieces = append(pieces, p)
		s := firstPiece(line[p.at:])
		folded.WriteString(fold(s))

		p = piece{at: p.at + len(s), char: p.char + utf8.RuneCountInString(s), folded: folded.Len()}
	}

	return folded.String(), append(pieces, p)
}

// firstPiece は s の始まりの単位を返す。正規化がまたがない境界までで、正規化で前の文字と合わさらない
// 結合文字(異体字セレクタなど)も含める。
func firstPiece(s string) string {
	n := norm.NFKC.NextBoundaryInString(s, true)

	for n < len(s) {
		if r, _ := utf8.DecodeRuneInString(s[n:]); !unicode.IsMark(r) {
			break
		}

		n += norm.NFKC.NextBoundaryInString(s[n:], true)
	}

	return s[:n]
}

// densest は、align が返した行のうち、違う語を最も多く含む excerptWidth 文字以内の、最初の範囲を返す。
// 範囲は語で始まり、語で終わる。1 つの語が excerptWidth 文字を超えるときは、その語の範囲を返す。
func (t *terms) densest(folded string, pieces []piece) (from, to int) {
	type span struct{ term, from, to int } // from と to は行の文字

	var hits []span

	t.scan(folded, func(term, from, to int) {
		i := sort.Search(len(pieces), func(i int) bool { return pieces[i].folded > from }) - 1
		j := sort.Search(len(pieces), func(j int) bool { return pieces[j].folded >= to })
		hits = append(hits, span{term, pieces[i].char, pieces[j].char})
	})
	slices.SortStableFunc(hits, func(x, y span) int { return cmp.Compare(x.from, y.from) })

	var (
		first, kinds, most int
		inside             = make([]int, len(t.index)) // いまの範囲 hits[first:i+1] にある、語ごとの数
	)

	for i, h := range hits {
		if inside[h.term]++; inside[h.term] == 1 {
			kinds++
		}

		for ; first < i && h.to-hits[first].from > excerptWidth; first++ {
			if inside[hits[first].term]--; inside[hits[first].term] == 0 {
				kinds--
			}
		}

		if kinds > most {
			most, from, to = kinds, hits[first].from, h.to
		}
	}

	return from, to
}
