package okf

import (
	"bytes"
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// parseBody は概念の本文を、CommonMark と GFM の表と脚注で読む(§4.2)。
func parseBody(src []byte) ast.Node {
	md := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Footnote))

	return md.Parser().Parse(text.NewReader(src))
}

// bodyLinks は本文のリンク(§6.1。インラインと参照スタイル)の destination を文書の順に返す。
// 画像、自動リンク、HTML、コードの中、脚注のラベルはリンクではない。参照されない脚注の定義は描かれない
// ので、その中のリンクも数えない。
func bodyLinks(doc ast.Node) []string {
	type link struct {
		at   int // リンクを含むブロックの、ソースの中の位置
		dest string
	}

	var links []link

	for n := doc.FirstChild(); n != nil; {
		switch l := n.(type) {
		case *ast.Image:
			// 画像の説明の中に書いたリンクも、リンクとして描かれない。
			n = nextSkipping(n, doc)

			continue
		case *ast.Link:
			links = append(links, link{blockStart(l), decodeDestination(l.Destination)})
		}

		n = nextNode(n, doc)
	}

	// goldmark は脚注の定義を文書の最後に移す。ブロックのソースの位置で並べ直して、書いた順に戻す。
	slices.SortStableFunc(links, func(a, b link) int { return cmp.Compare(a.at, b.at) })

	out := make([]string, len(links))
	for i, l := range links {
		out[i] = l.dest
	}

	return out
}

// blockStart は n を含むブロック(段落、見出し、表のセルなど、ソースの行を持つもの)の、ソースの中の
// 始まり。インラインのノードはソースの位置を持たないので、ブロックで測る。
func blockStart(n ast.Node) int {
	for ; n != nil; n = n.Parent() {
		if n.Type() == ast.TypeBlock && n.Lines().Len() > 0 {
			return n.Lines().At(0).Start
		}
	}

	return 0
}

// charRefRe は CommonMark の文字参照 1 つ。グループは順に 10 進数、16 進数、名前。
var charRefRe = regexp.MustCompile(`^&(?:#([0-9]{1,7})|#[xX]([0-9a-fA-F]{1,6})|([A-Za-z][A-Za-z0-9]{0,31}));`)

// decodeDestination はリンクの destination のバックスラッシュエスケープと文字参照を解く。
// 1 回の走査で解くので、エスケープした & や、参照が作った & をもう一度解かない(\&amp; は &amp;)。
func decodeDestination(d []byte) string {
	var out []byte

	for i := 0; i < len(d); {
		if d[i] == '\\' && i+1 < len(d) && util.IsPunct(d[i+1]) {
			out = append(out, d[i+1])
			i += 2

			continue
		}

		if m := charRefRe.FindSubmatch(d[i:]); m != nil {
			out = appendCharRef(out, m)
			i += len(m[0])

			continue
		}

		out = append(out, d[i])
		i++
	}

	return string(out)
}

// appendCharRef は文字参照 m(charRefRe の一致)が表す文字を足す。数値は 10 進数か 16 進数で、
// 0 と Unicode のスカラー値でない数は U+FFFD にする。名前が HTML5 にない参照は、そのまま残す。
func appendCharRef(out []byte, m [][]byte) []byte {
	switch {
	case m[1] != nil:
		return utf8.AppendRune(out, numericRef(m[1], 10))
	case m[2] != nil:
		return utf8.AppendRune(out, numericRef(m[2], 16))
	}

	if e, ok := util.LookUpHTML5EntityByName(string(m[3])); ok {
		return append(out, e.Characters...)
	}

	return append(out, m[0]...)
}

// numericRef は数値文字参照の数字を文字にする。
func numericRef(digits []byte, base int) rune {
	v, err := strconv.ParseUint(string(digits), base, 32)
	if err != nil || v > unicode.MaxRune {
		return utf8.RuneError
	}

	return util.ToValidRune(rune(v))
}

// inlineComputation は本文の Computation の節の、最初のフェンスのブロックを返す(§10.3 規則 2、D43)。
// 節は文字が Computation に完全一致する ATX の見出しで始まり、同じか上のレベルの見出しで終わる。
// 見出しもブロックも、リストや引用の中にあっても文書の順に数える。最初の節にブロックがなければ
// 見つからない(後の節は探さない)。脚注の定義は描かれる位置が節の外なので、節に入れない。
func inlineComputation(doc ast.Node, src []byte) *Computation {
	level := 0 // 節の見出しのレベル。0 なら節の外

	for n := doc.FirstChild(); n != nil; n = nextNode(n, doc) {
		switch n := n.(type) {
		case *east.FootnoteList:
			return nil
		case *ast.Heading:
			if level > 0 && n.Level <= level {
				return nil
			}

			if level == 0 && isATX(n, src) && headingText(n, src) == "Computation" {
				level = n.Level
			}
		case *ast.FencedCodeBlock:
			if level > 0 {
				var code bytes.Buffer

				lines := n.Lines()
				for i := range lines.Len() {
					seg := lines.At(i)
					code.Write(seg.Value(src))
				}

				return &Computation{Code: code.String()}
			}
		}
	}

	return nil
}

// isATX は見出し h が ATX の見出しなら true。ATX の見出しの文字の前は、同じ行の # と空白。
// Setext の見出しの文字の前は、行の始まりか、リストや引用の印と空白。
func isATX(h *ast.Heading, src []byte) bool {
	if h.Lines().Len() == 0 {
		return false
	}

	before := bytes.TrimRight(src[:h.Lines().At(0).Start], " \t")

	return len(before) > 0 && before[len(before)-1] == '#'
}
