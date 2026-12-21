package okf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// このファイルは、frontmatter を書き換える関数(SetField、Verify、Revise)に共通の部品を置く。
// どの関数も、書き換える場所を決め(splice)、書き換えた後の frontmatter を読み直して、意図した 1 つの
// キーの値だけが意図した値になったことを確かめてから返す(rewrite)。この比較はコメントを見ないので、
// 消す範囲は、その範囲だけを単独で読み直して、置き換える値のバイト列そのものであることを先に確かめる
// (readsAs)。どちらかを確かめられない形は ErrNotEditable。

// editor は書き換える frontmatter。位置はどれも fm の中のバイトの位置。
type editor struct {
	src    []byte
	b      block
	fm     []byte     // 区切りの行を除いた frontmatter の YAML
	m      *yaml.Node // トップレベルのマッピング
	indent int        // トップレベルのマッピングの字下げ
	eol    string     // ファイルの改行(D50)
}

// splice は fm の [from, to) を text に置き換える。
type splice struct {
	from, to int
	text     string
}

// openFrontmatter は src の frontmatter を、書き換えられる形(D48)か確かめて読む。
func openFrontmatter(src []byte) (*editor, error) {
	b, ok := findBlock(src)
	if !ok {
		return nil, ErrNoFrontmatter
	}

	fm := src[b.start:b.end]

	m, diags := parseFrontmatter("", fm)
	if m == nil {
		return nil, fmt.Errorf("%w: %s; fix the frontmatter by hand, then run again", ErrNotEditable, diags[0].Message)
	}

	if m.Style&yaml.FlowStyle != 0 {
		return nil, fmt.Errorf("%w: the whole frontmatter is written inside { }; rewrite it by hand with one key per line", ErrNotEditable)
	}

	return &editor{src: src, b: b, fm: fm, m: m, indent: topIndent(fm, m), eol: b.eol(src)}, nil
}

// rewrite は edits をかけた src を返す。返す前に frontmatter を読み直し、ブロックの範囲が同じで、
// トップレベルのキーと値と並びが前と同じで、index 番目のキー key の値(新しいキーなら最後に足した組)
// だけが want であることを確かめる。場所の決め方が yaml.v3 の読み方とずれる入力を、壊した結果にせず断るため。
func (d *editor) rewrite(key string, index int, want *yaml.Node, edits ...splice) ([]byte, error) {
	// 同じ位置の書き換えは、渡した順のまま。
	slices.SortStableFunc(edits, func(a, b splice) int { return a.from - b.from })

	out := slices.Clone(d.src[:d.b.start])
	pos := 0

	for _, e := range edits {
		if e.from < pos || e.to < e.from || e.to > len(d.fm) {
			return nil, fmt.Errorf("%s: %w: okf could not work out separate places to rewrite; nothing was written; edit the value by hand", key, ErrNotEditable)
		}

		out = append(append(out, d.fm[pos:e.from]...), e.text...)
		pos = e.to
	}

	out = append(out, d.fm[pos:]...)
	end := len(out)
	out = append(out, d.src[d.b.end:]...)

	if b, ok := findBlock(out); !ok || b.start != d.b.start || b.end != end || !sameExcept(d.m, out[b.start:b.end], index, key, want) {
		return nil, fmt.Errorf("%s: %w: okf could not confirm that only this value would change; nothing was written; edit the value by hand", key, ErrNotEditable)
	}

	return out, nil
}

// sameExcept は書き換えた frontmatter の YAML fm が 1 つのマッピングとして読め、before と同じキーと値を
// 同じ順に持ち、index 番目のキー key の値(新しいキーなら最後に足した組)だけが want であることを確かめる。
func sameExcept(before *yaml.Node, fm []byte, index int, key string, want *yaml.Node) bool {
	after, _ := parseFrontmatter("", fm)
	if after == nil || after.Style != before.Style || len(after.Content) != max(len(before.Content), index+2) {
		return false
	}

	for i := range before.Content {
		if i != index+1 && !sameNode(before.Content[i], after.Content[i]) {
			return false
		}
	}

	k := unalias(after.Content[index])

	return isString(k) && k.Value == key && sameNode(want, after.Content[index+1])
}

// stringNode は okf が書く文字列(二重引用符のスカラー。D47)を yaml.v3 が読んだときのノード。
func stringNode(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Style: yaml.DoubleQuotedStyle, Tag: "!!str", Value: s}
}

// keyNode は okf が書く引用符なしのキーを yaml.v3 が読んだときのノード。
func keyNode(key string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
}

// appendKey は、トップレベルにないキー key を、値を text として 1 行足す書き換えを返す(D49)。
func (d *editor) appendKey(key, text string) (splice, error) {
	if nonSpecificKey(d.fm, d.m, key) {
		return splice{}, fmt.Errorf("%s: %w: a key written with the tag ! may already be this key; edit the file by hand", key, ErrNotEditable)
	}

	at := appendAt(d.fm)

	return splice{from: at, to: at, text: strings.Repeat(" ", d.indent) + yamlKey(key) + ": " + text + d.eol}, nil
}

// valueLimit は、トップレベルの index 番目のキーの値が越えない位置。次のキーの行の始まり、
// 最後のキーなら新しいキーを足す位置。
func (d *editor) valueLimit(index int) int {
	if index+2 < len(d.m.Content) {
		return at(d.fm, d.m.Content[index+2].Line, 1).pos
	}

	return appendAt(d.fm)
}

// replaceScalar は、字下げ indent のブロックのマッピングの値であるスカラー v を、1 行の値 text に
// 置き換える書き換えを返す(D49)。書き換えられなければ、理由の文 why を返す(空なら書き換えられる)。
// 理由は、置き換える範囲が v のバイト列そのものだと確かめられない(whyNoEnd)か、置く場所がない(whyNoColon)。
func replaceScalar(fm []byte, indent int, v *yaml.Node, text string) (s splice, why string) {
	sp, ok := scalarSpan(fm, indent, v)
	if !ok {
		return splice{}, whyNoEnd
	}

	text += string(sp.tail)

	// 次の行に書いたブロックスカラーの指示子はマッピングの列にも置けるが、ほかの値は置けない。
	if pad := indent + 1 - sp.col; pad > 0 {
		text = strings.Repeat(" ", pad) + text
	}

	text = string(sp.head) + text

	if sp.from == sp.to {
		// 何も書いていない値は : の直後に空白を挟んで足す。: がなければ(? key だけのキー)足す場所がない。
		if sp.from == 0 || fm[sp.from-1] != ':' {
			return splice{}, whyNoColon
		}

		text = " " + text
	}

	return splice{from: sp.from, to: sp.to, text: text}, ""
}

// scalarSpan は valueSpan の結果を、その範囲を単独で読み直して確かめてから返す(readsAs)。
// 残すコメント(head、tail)のない範囲は、コメントを含まないことも確かめる。
// alias は参照先が範囲の外にあるので、何も書いていない値は範囲が空なので、確かめない。
func scalarSpan(fm []byte, indent int, v *yaml.Node) (span, bool) {
	sp := valueSpan(fm, indent, v)
	if v.Kind == yaml.AliasNode || sp.from == sp.to {
		return sp, true
	}

	col := at(fm, v.Line, v.Column).col

	return sp, readsAs(fm, sp.from, sp.to, indent, col, v, len(sp.head)+len(sp.tail) > 0)
}

// parseDocument は text を 1 つの YAML の文書として読む。読めなければ nil。
func parseDocument(text []byte) *yaml.Node {
	dec := yaml.NewDecoder(bytes.NewReader(text))

	var doc, next yaml.Node
	if err := dec.Decode(&doc); err != nil || len(doc.Content) != 1 {
		return nil
	}

	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		return nil
	}

	return &doc
}

// holds は n の木(alias の参照先は含めない)のどこかに is のノードがあれば true。
func holds(n *yaml.Node, is func(*yaml.Node) bool) bool {
	return is(n) || slices.ContainsFunc(n.Content, func(c *yaml.Node) bool { return holds(c, is) })
}

func isAnchored(n *yaml.Node) bool { return n.Anchor != "" }

func isAlias(n *yaml.Node) bool { return n.Kind == yaml.AliasNode }

func hasComment(n *yaml.Node) bool { return n.HeadComment+n.LineComment+n.FootComment != "" }

// aliasKey は、マッピング m に alias のキーがあれば true。
func aliasKey(m *yaml.Node) bool {
	for i := 0; i < len(m.Content); i += 2 {
		if isAlias(m.Content[i]) {
			return true
		}
	}

	return false
}

// ownKey は、マッピング m に書かれたキーのうち、core schema で文字列 key になるスカラーの Content での
// 位置を返す。なければ -1。alias のキーはたどらない。
func ownKey(m *yaml.Node, key string) int {
	want := scalar{kind: scalarStr, text: key}

	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i]; k.Kind == yaml.ScalarNode && scalarOf(k) == want {
			return i
		}
	}

	return -1
}
