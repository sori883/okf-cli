package okf

import (
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// このファイルは、検索の語の規則(決定 D78)を置く。文字をそろえ、続きに分け、問い合わせの語が出る場所を探す。

// fold は s を NFKC と小文字にそろえる。
func fold(s string) string { return strings.ToLower(norm.NFKC.String(s)) }

// charClass は、そろえた文字の種類。
type charClass int

const (
	separator    charClass = iota
	japanese               // 漢字、ひらがな、カタカナ、ー
	alphanumeric           // ほかの文字と数字
	combining              // 前の文字に付く
)

func classify(r rune) charClass {
	switch {
	case r < utf8.RuneSelf:
		if 'a' <= r && r <= 'z' || '0' <= r && r <= '9' {
			return alphanumeric
		}

		return separator
	case unicode.IsMark(r):
		return combining
	// 々 は unicode.Han に入るが、ー はカタカナとひらがなに共通で、どの表にも入らない。
	case r == 'ー' || unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han):
		return japanese
	case unicode.IsLetter(r) || unicode.IsDigit(r):
		return alphanumeric
	default:
		return separator
	}
}

// run は、そろえた文字列の中の、同じ種類の文字の続き。
type run struct {
	class charClass // japanese か alphanumeric
	// starts は各文字の始まりのバイト位置で、最後に続きの終わりを足したもの。結合文字は前の文字に含める。
	// 次の続きへ進むと書き換わる。
	starts []int
}

// runs は、そろえた文字列 s の続きを順に返す。
func runs(s string) iter.Seq[run] {
	return func(yield func(run) bool) {
		var r run

		for i, c := range s {
			class := classify(c)
			if class == combining {
				continue // 前の文字に付く。続きの外にあれば捨てる
			}

			if class != r.class {
				if r.class != separator {
					r.starts = append(r.starts, i)
					if !yield(r) {
						return
					}
				}

				r.class, r.starts = class, r.starts[:0]
			}

			if class != separator {
				r.starts = append(r.starts, i)
			}
		}

		if r.class != separator {
			r.starts = append(r.starts, len(s))
			yield(r)
		}
	}
}

// terms は問い合わせの語。
type terms struct {
	index map[string]int // そろえた語から、その番号(問い合わせに出る順)
	sizes []int          // 日本語の語の文字数。重複なし
}

// newTerms は問い合わせ query を語に分ける。日本語の続きは 2 文字ずつの語にし、3 文字以上なら、
// そのまま続けて出る文書を上にするために、続き全体も 1 つの語にする。
func newTerms(query string) *terms {
	t := &terms{index: map[string]int{}}
	s := fold(query)

	for r := range runs(s) {
		n := len(r.starts) - 1
		if r.class != japanese {
			t.add(s[r.starts[0]:r.starts[n]])

			continue
		}

		for _, size := range []int{min(n, 2), n} {
			for i := range n - size + 1 {
				t.add(s[r.starts[i]:r.starts[i+size]])
			}

			if !slices.Contains(t.sizes, size) {
				t.sizes = append(t.sizes, size)
			}
		}
	}

	return t
}

func (t *terms) add(term string) {
	if _, ok := t.index[term]; !ok {
		t.index[term] = len(t.index)
	}
}

// scan は、そろえた文字列 s に語が出るたびに、語の番号とバイトの範囲を hit に渡す。
// s の長さを、2 文字ずつの組と単語の数で返す。
func (t *terms) scan(s string, hit func(term, from, to int)) int {
	length := 0

	look := func(from, to int) {
		if i, ok := t.index[s[from:to]]; ok {
			hit(i, from, to)
		}
	}

	for r := range runs(s) {
		n := len(r.starts) - 1
		if r.class != japanese {
			length++

			look(r.starts[0], r.starts[n])

			continue
		}

		length += max(1, n-1)

		for _, size := range t.sizes {
			for i := range n - size + 1 {
				look(r.starts[i], r.starts[i+size])
			}
		}
	}

	return length
}
