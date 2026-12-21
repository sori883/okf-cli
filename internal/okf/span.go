package okf

import (
	"bytes"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// このファイルは、frontmatter の YAML の中で、値が占めるバイト範囲を求める(D49)。
// yaml.v3 のノードは値の始まり(行と列)しか持たない。終わりは、候補の範囲を単独で読み直して、
// 同じ値になることを確かめて決める(readsAs)。行末は yaml.v3 と同じく CRLF、CR、LF、NEL、LS、PS。

// cursor は YAML の文字の位置。col は行の中の 0 始まりの文字の数(yaml.v3 の mark.column)。
type cursor struct {
	src []byte
	pos int
	col int
}

// at は yaml.v3 の行と列(どちらも 1 始まり)の位置に置いた cursor を返す。
func at(src []byte, line, col int) *cursor {
	c := &cursor{src: src}
	for l := 1; l < line && c.pos < len(c.src); {
		if c.breakLen() > 0 {
			l++
		}

		c.next()
	}

	for c.col < col-1 && !c.end() && c.breakLen() == 0 {
		c.next()
	}

	return c
}

func (c *cursor) end() bool { return c.pos >= len(c.src) }

// peek は今の位置のバイト。終わりでは 0。
func (c *cursor) peek() byte { return c.byteAt(c.pos) }

func (c *cursor) byteAt(i int) byte {
	if i >= len(c.src) {
		return 0
	}

	return c.src[i]
}

// breakLen は今の位置の行末のバイト数。行末でなければ 0。
func (c *cursor) breakLen() int {
	rest := c.src[c.pos:]
	for _, br := range yamlBreaks {
		if bytes.HasPrefix(rest, br) {
			return len(br)
		}
	}

	return 0
}

func (c *cursor) blank() bool { return c.peek() == ' ' || c.peek() == '\t' }

// blankz は今の位置が空白、行末、終わりのどれかなら true(yaml.v3 の is_blankz)。
func (c *cursor) blankz() bool { return c.blank() || c.breakLen() > 0 || c.end() }

// next は 1 文字(行末なら行末全体)進む。終わりでは進まない。
func (c *cursor) next() {
	if c.end() {
		return
	}

	if n := c.breakLen(); n > 0 {
		c.pos += n
		c.col = 0

		return
	}

	_, n := utf8.DecodeRune(c.src[c.pos:])
	c.pos += n
	c.col++
}

// skipLine は行末の手前まで進む。
func (c *cursor) skipLine() {
	for !c.end() && c.breakLen() == 0 {
		c.next()
	}
}

// span はトップレベルの値が src の中で占める範囲 [from, to) と、置き換えるときに残すもの。
// 新しい値は head + (字下げ) + 値 + tail と書き、値は col 列目から始まる。
type span struct {
	from, to int
	head     []byte // タグと中身の間にコメントがあるときの、その間のバイト列(タグと、その後ろの区切りの空白 1 つを除く)
	tail     []byte // ブロックスカラーのヘッダーの行末コメント
	col      int
}

// scalarSpan は、字下げ indent(yaml.v3 の parser.indent)のブロックのマッピングの値であるスカラー v の span を返す。
// 何も書いていない値(title:)は from == to で、yaml.v3 はその位置を : の直後とする。
//
// 終わりは、候補の位置までの範囲を単独で読み直して決め、その範囲が v と同じ値になることを確かめる(readsAs)。
// 残すコメント(head、tail)のない範囲は、コメントを含まないことも確かめる。確かめられなければ ok は false。
// alias は参照先が範囲の外にあるので、何も書いていない値は範囲が空なので、確かめない。
func scalarSpan(src []byte, indent int, v *yaml.Node) (s span, ok bool) {
	c := at(src, v.Line, v.Column)
	s = span{from: c.pos, col: c.col}
	col := c.col
	// yaml.v3 は非特定タグ ! を捨て、TaggedStyle を付けない。ノードの位置はどちらもタグ。
	tagged := v.Style&yaml.TaggedStyle != 0 || c.peek() == '!'

	if tagged {
		for !c.blankz() {
			c.next()
		}
	}

	// 引用符もブロックの指示子もない空のスカラーは、書いた文字がない(title:)か、タグだけ(title: !!str)。
	if v.Kind == yaml.ScalarNode && v.Style&^yaml.TaggedStyle == 0 && v.Value == "" {
		s.to = c.pos

		return s, true
	}

	if tagged {
		tagEnd := c.pos
		c.skipSpace()

		if gap := src[tagEnd:c.pos]; bytes.IndexByte(gap, '#') >= 0 {
			// タグは、後ろの区切りの空白 1 つと一緒に取り除く。残りの空白は値の外なので残す。
			if gap[0] == ' ' || gap[0] == '\t' {
				gap = gap[1:]
			}

			s.head, s.col = gap, c.col
		}
	}

	if v.Kind == yaml.AliasNode {
		c.next()

		for isAnchorChar(c.peek()) {
			c.next()
		}

		s.to = c.pos

		return s, true
	}

	// ブロックスカラーのヘッダーの行末コメント。中身の行があれば、置き換えた値の後ろに残す。
	header, comment := c.pos, []byte(nil)
	if v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		header, comment = c.blockHeader()
	}

	// 引用符のスカラーの終わりは、閉じの引用符の後ろ。ほかは、候補のうち、そこまでを単独で読んだ値が
	// v の値の長さに届く最初のもの(候補を後ろへ進めても読んだ値は短くならないので、二分探索で探す)。
	var to int

	if v.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
		to = c.quotedEnd()
	} else {
		ends := c.ends(v.Style)

		i := sort.Search(len(ends), func(i int) bool {
			got, _ := readAlone(src, s.from, ends[i], indent, col)

			return got == nil || got.Kind != yaml.ScalarNode || len(got.Value) >= len(v.Value)
		})
		if i == len(ends) {
			return s, false
		}

		to = ends[i]
	}

	tail := to > header && bytes.IndexByte(comment, '#') >= 0
	if !readsAs(src, s.from, to, indent, col, v, len(s.head) > 0 || tail) {
		return s, false
	}

	if s.to = to; tail {
		s.tail = comment
	}

	return s, true
}

// ends は、今の位置から始まる、引用符のないスカラーかブロックスカラー(書き方は style)の終わりの候補を、
// 前から順に返す。
//   - ブロックスカラー(| か >): 指示子の後ろ(今の位置)と、その後ろの各行の行末の手前。
//   - 引用符のないスカラー: 各行の、コメントの手前の最後の空白でない文字の後ろ。
func (c *cursor) ends(style yaml.Style) (ends []int) {
	if style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		for ends = append(ends, c.pos); !c.end(); {
			c.skipLine()

			if c.end() {
				break
			}

			c.next()
			c.skipLine()
			ends = append(ends, c.pos)
		}

		return ends
	}

	for !c.end() {
		end, blank := -1, true

		for !c.end() && c.breakLen() == 0 && (c.peek() != '#' || !blank) {
			blank = c.blank()
			c.next()

			if !blank {
				end = c.pos
			}
		}

		if end >= 0 {
			ends = append(ends, end)
		}

		c.skipLine()
		c.next()
	}

	return ends
}

// blockHeader は | か > とその指示子(+、-、字下げの数字)の後ろまで進め、その位置と、そこから行末までの
// バイト列を返す。cursor は指示子の後ろに残る。
func (c *cursor) blockHeader() (header int, rest []byte) {
	c.next()

	for range 2 {
		if ch := c.peek(); ch == '+' || ch == '-' || '1' <= ch && ch <= '9' {
			c.next()
		}
	}

	end := &cursor{src: c.src, pos: c.pos}
	end.skipLine()

	return c.pos, c.src[c.pos:end.pos]
}

// skipSpace は空白、コメント、行末を飛ばす(タグと中身の間)。
func (c *cursor) skipSpace() {
	for {
		switch {
		case c.blank():
			c.next()
		case c.peek() == '#':
			c.skipLine()
		case c.breakLen() > 0:
			c.next()
		default:
			return
		}
	}
}

// isAnchorChar は yaml.v3 が alias の名前に使う文字(is_alpha)。
func isAnchorChar(b byte) bool {
	return '0' <= b && b <= '9' || 'A' <= b && b <= 'Z' || 'a' <= b && b <= 'z' || b == '_' || b == '-'
}

// quotedEnd は引用符で始まるスカラーの、閉じの引用符の後ろの位置を返す(yaml_parser_scan_flow_scalar)。
func (c *cursor) quotedEnd() int {
	q := c.peek()
	c.next()

	for !c.end() {
		switch ch := c.peek(); {
		case q == '\'' && ch == '\'' && c.byteAt(c.pos+1) == '\'':
			c.next()
			c.next()
		case ch == q:
			c.next()

			return c.pos
		case q == '"' && ch == '\\':
			c.next()
			c.next()
		default:
			c.next()
		}
	}

	return c.pos
}

// docMarker は行頭の --- か ... の後に空白か行末が続くとき true。
func (c *cursor) docMarker() bool {
	rest := c.src[c.pos:]
	if !bytes.HasPrefix(rest, []byte("---")) && !bytes.HasPrefix(rest, []byte("...")) {
		return false
	}

	return (&cursor{src: c.src, pos: c.pos + 3}).blankz()
}

// collectionSpan は、字下げ indent のブロックのマッピングの値であるリストかマッピング v が src の中で
// 占める範囲 [from, to) を返す。limit は値が越えない位置。フロー形式は、始まりと同じ行の閉じの括弧の
// 後ろまで。ブロック形式は limit より前の、空でもコメントだけでもない最後の行の行末の手前まで(後ろの
// 空行とコメントの行は値に含めない。D49)。
//
// 終わりは yaml.v3 の字句解析をなぞって決めない。候補の範囲を単独で読み直し、v と同じ値になることを
// 確かめる(readsAs)。ならなければ ok は false。alias を含む値は、参照先が範囲の外にあって単独では
// 読めないので、呼ぶ前に断る。
func collectionSpan(src []byte, v *yaml.Node, indent, limit int) (from, to int, ok bool) {
	c := at(src, v.Line, v.Column)
	if c.pos >= limit {
		return 0, 0, false
	}

	from, col := c.pos, c.col
	c.src = src[:limit]

	if v.Style&yaml.FlowStyle == 0 {
		to = c.lastContent()

		return from, to, readsAs(src, from, to, indent, col, v, true)
	}

	closer := byte(']')
	if v.Kind == yaml.MappingNode {
		closer = '}'
	}

	// 閉じの括弧の候補を左から試す。値の途中までが v と同じ値に読めることはないので、最初に読めた候補が終わり。
	for tries := 0; !c.end() && c.breakLen() == 0 && tries < maxFlowClosers; {
		ch := c.peek()
		c.next()

		if ch != closer {
			continue
		}

		tries++

		if readsAs(src, from, c.pos, indent, col, v, false) {
			return from, c.pos, true
		}
	}

	return 0, 0, false
}

// maxFlowClosers は、フロー形式の値の終わりとして試す閉じの括弧の数の上限。超える値は断る。
const maxFlowClosers = 256

// readsAs は src の [from, to) が、字下げ indent のブロックのマッピングの値 v のバイト列そのものかを確かめる。
// その範囲だけを単独で読み直し(readAlone)、v と同じ値になれば true。comments でなければ、範囲がコメントを
// 含まないことも確かめる(読み直しの比較はコメントを見ないので、値と一緒にコメントを消さないため)。
// col は from の列。
func readsAs(src []byte, from, to, indent, col int, v *yaml.Node, comments bool) bool {
	got, doc := readAlone(src, from, to, indent, col)

	return got != nil && sameNode(v, got) && (comments || !holds(doc, hasComment))
}

// readAlone は src の [from, to) だけを、字下げ indent のブロックのマッピングの値として同じ列 col に置いて
// 読み、その値と文書を返す。1 つのキーの値として読めなければ nil。
func readAlone(src []byte, from, to, indent, col int) (v, doc *yaml.Node) {
	head := strings.Repeat(" ", indent) + "k:"

	// キーと同じ行に書いた値は同じ行に、次の行からの値は次の行に置く。
	if gap := gapStart(src, from); multiline(src[gap:from]) {
		head += "\n" + strings.Repeat(" ", col)
	} else {
		head += strings.Repeat(" ", max(col-len(head), 1))
	}

	// 最後の行は行末まで読む(行末のないブロックスカラーは別の値になる)。
	end := &cursor{src: src, pos: to}
	doc = parseDocument(slices.Concat([]byte(head), src[from:to+end.breakLen()]))

	if doc == nil || doc.Content[0].Kind != yaml.MappingNode || len(doc.Content[0].Content) != 2 {
		return nil, nil
	}

	return doc.Content[0].Content[1], doc
}

// gapStart は、pos の手前に続く空白と行末の始まりの位置を返す。
func gapStart(src []byte, pos int) int {
	for {
		n := 0

		for _, s := range append([][]byte{[]byte(" "), []byte("\t")}, yamlBreaks...) {
			if bytes.HasSuffix(src[:pos], s) {
				n = len(s)

				break
			}
		}

		if n == 0 {
			return pos
		}

		pos -= n
	}
}

// commentLine は b が、コメントだけの行を含めば true。
func commentLine(b []byte) bool {
	for c := (&cursor{src: b}); !c.end(); c.next() {
		start := c.pos
		c.skipLine()

		if bytes.HasPrefix(bytes.TrimLeft(b[start:c.pos], " \t"), []byte("#")) {
			return true
		}
	}

	return false
}

// isFlowIndicator は、フロー形式の中で引用符のないスカラーを終わらせる文字。
func isFlowIndicator(b byte) bool {
	return b == ',' || b == '[' || b == ']' || b == '{' || b == '}'
}

// valueIndicator は今の位置の : が、フロー形式の中で値の指示子なら true。
func (c *cursor) valueIndicator() bool {
	next := &cursor{src: c.src, pos: c.pos + 1}

	return c.peek() == ':' && (next.blankz() || isFlowIndicator(next.peek()))
}

// flowScalarEnd は、1 行のフロー形式のマッピングの値である、タグのないスカラー v の後ろの位置を返す。
// c は v の始まり。
func (c *cursor) flowScalarEnd(v *yaml.Node) int {
	if v.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
		return c.quotedEnd()
	}

	end := c.pos

	for !c.end() && c.breakLen() == 0 && !isFlowIndicator(c.peek()) && !c.valueIndicator() {
		if c.peek() == '#' && end < c.pos {
			break
		}

		blank := c.blank()
		c.next()

		if !blank {
			end = c.pos
		}
	}

	return end
}

// lastContent は、今の位置から src の終わりまでの、空でもコメントだけでもない最後の行の、行末の手前の位置を返す。
func (c *cursor) lastContent() int {
	to := c.pos

	for !c.end() {
		start := c.pos
		c.skipLine()

		if line := bytes.TrimLeft(c.src[start:c.pos], " \t"); len(line) > 0 && line[0] != '#' {
			to = c.pos
		}

		c.next()
	}

	return to
}

// multiline は b が行末を含めば true。
func multiline(b []byte) bool {
	for c := (&cursor{src: b}); !c.end(); c.next() {
		if c.breakLen() > 0 {
			return true
		}
	}

	return false
}
