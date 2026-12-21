package okf

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// SetField は src の frontmatter のトップレベルのキー key に文字列 value を設定した結果を返す。
// 変えるのは値のバイト列だけ(キーが新しければ 1 行足すだけ)。決定 D47〜D50。
// 値は二重引用符のスカラーで書く。今の値が同じ文字列なら src と同じバイト列を返す。
func SetField(src []byte, key, value string) ([]byte, error) {
	if err := checkField(key, value); err != nil {
		return nil, err
	}

	d, err := openFrontmatter(src)
	if err != nil {
		return nil, err
	}

	e, err := d.planEdit(key, value)
	if err != nil {
		return nil, err
	}

	if e.none {
		return slices.Clone(src), nil
	}

	return d.rewrite(key, e.index, stringNode(value), e.splice)
}

// structuredKeys は値が構造を持つ家族のキー。okf set では書かない(D48)。
var structuredKeys = []string{"generated", "verified", "sources", "parameters", "executor", "attester", "usage_window"}

// topPathFields はトップレベルのパスフィールド(§6.2)。値は URI 参照でなければならない(D35)。
var topPathFields = []string{"resource", "superseded_by", "computation"}

// structuredHint は、構造を持つ家族のキー key を okf set が書かない理由と、代わりにすること。
func structuredHint(key string) string {
	switch key {
	case "verified":
		return "okf set does not write verified; use okf verify"
	case "generated":
		return "okf set does not write generated; use okf revise"
	default:
		return "okf set writes a single value, and this key holds a list or a mapping; edit the value by hand"
	}
}

// checkField は設定するキーと値が規則に合うかを確かめる(D48、設計 2.2)。
func checkField(key, value string) error {
	invalid := func(why string) error { return fmt.Errorf("%s: %w: %s", key, ErrInvalidValue, why) }

	switch {
	case !utf8.ValidString(key) || !utf8.ValidString(value):
		return fmt.Errorf("%w: not valid UTF-8", ErrInvalidValue)
	case slices.Contains(structuredKeys, key):
		return fmt.Errorf("%s: %w: %s", key, ErrNotEditable, structuredHint(key))
	case key == "type" && value == "":
		return invalid("the type is empty")
	case key == "stale_after" && value != "":
		if _, err := ParseTimestamp(value); err != nil {
			return invalid(fmt.Sprintf("%q is not an RFC 3339 date or date-time", value))
		}
	case slices.Contains(topPathFields, key) && !isURIReference(value):
		return invalid(fmt.Sprintf("%q is not a percent-encoded URI reference", value))
	}

	return nil
}

// edit はトップレベルのキーに文字列を設定する書き換え。
type edit struct {
	splice

	index int  // 値を置くキーの、マッピングの Content での位置
	none  bool // 今の値が同じ文字列なので変えない
}

// planEdit はトップレベルのマッピングの key に value を設定する書き換えを決める。
func (d *editor) planEdit(key, value string) (edit, error) {
	i := keyIndex(d.m, key)
	if i < 0 {
		s, err := d.appendKey(key, quoteYAML(value))

		return edit{splice: s, index: len(d.m.Content)}, err
	}

	v := d.m.Content[i+1]
	cur := unalias(v)

	switch {
	case v.Anchor != "":
		return edit{}, notEditable(key, whyAnchor)
	case cur.Kind != yaml.ScalarNode:
		return edit{}, notEditable(key, "the value is a list or a mapping, and okf writes a single value here; edit the value by hand")
	case isString(cur) && cur.Value == value:
		return edit{none: true}, nil
	}

	s, ok := replaceScalar(d.fm, d.indent, v, quoteYAML(value))
	if !ok {
		return edit{}, notEditable(key, whyNoColon)
	}

	return edit{splice: s, index: i}, nil
}

// keyIndex はトップレベルのマッピング m で、core schema で文字列 key になるキーの Content での位置を返す。
// なければ -1。重複キーは parseFrontmatter が断っているので、あっても 1 つ。
func keyIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := unalias(m.Content[i]); isString(k) && k.Value == key {
			return i
		}
	}

	return -1
}

// nonSpecificKey は、非特定タグ ! の付いたトップレベルのキーで、書いた文字が key のものがあれば true。
// YAML 1.2 ではそのキーは文字列だが、yaml.v3 はタグを捨てて core schema で読む(! true は真偽値)ので、
// keyIndex では見つからない。
func nonSpecificKey(fm []byte, m *yaml.Node, key string) bool {
	for i := 0; i < len(m.Content); i += 2 {
		if k := m.Content[i]; k.Kind == yaml.ScalarNode && k.Value == key {
			c := at(fm, k.Line, k.Column)
			if c.peek() == '!' && (&cursor{src: fm, pos: c.pos + 1}).blankz() {
				return true
			}
		}
	}

	return false
}

// topIndent はトップレベルのマッピングの字下げ(yaml.v3 の parser.indent。マッピングの始まりの列)。
// タグかアンカーの付いたマッピングでは、ノードの位置はタグかアンカーなので、その後ろの最初のトークンの列。
// キーがなければ 0。
func topIndent(fm []byte, m *yaml.Node) int {
	if len(m.Content) == 0 {
		return 0
	}

	c := at(fm, m.Line, m.Column)
	tag, anchor := m.Style&yaml.TaggedStyle != 0, m.Anchor != ""

	for tag && c.peek() == '!' || anchor && c.peek() == '&' {
		tag, anchor = tag && c.peek() != '!', anchor && c.peek() != '&'

		for !c.blankz() {
			c.next()
		}

		c.skipSpace()
	}

	return c.col
}

// appendAt は新しいキーの行を置く位置。YAML の文書の終わりの印 ... の行があればその行の始まり、
// なければ frontmatter の終わり(閉じの --- の行の始まり)。行末は YAML と同じく数える(単独の CR も行末)。
func appendAt(fm []byte) int {
	for c := (&cursor{src: fm}); !c.end(); {
		if bytes.HasPrefix(fm[c.pos:], []byte("...")) && c.docMarker() {
			return c.pos
		}

		c.skipLine()
		c.next()
	}

	return len(fm)
}

// sameNode は a と b が同じ YAML の値か(位置とコメントは比べない。alias は名前で比べる)。
func sameNode(a, b *yaml.Node) bool {
	if a.Kind != b.Kind || a.Style != b.Style || a.Tag != b.Tag || a.Value != b.Value || a.Anchor != b.Anchor || len(a.Content) != len(b.Content) {
		return false
	}

	for i := range a.Content {
		if !sameNode(a.Content[i], b.Content[i]) {
			return false
		}
	}

	return true
}

// plainKeyRe は引用符なしで書くキーの形(設計 3.11)。
var plainKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*$`)

// yamlKey は新しいキーの書き方。英字で始まり英数字と _ - . だけからなり、core schema で文字列になる
// キーは引用符なし、ほかは二重引用符(設計 3.11)。
func yamlKey(key string) string {
	if plainKeyRe.MatchString(key) && isString(&yaml.Node{Kind: yaml.ScalarNode, Value: key}) {
		return key
	}

	return quoteYAML(key)
}

// quoteYAML は s を YAML の二重引用符のスカラーで書く(D47)。" と \ と、YAML の印字できる文字
// (c-printable。yaml.v3 は BOM も除く)でない文字をエスケープする。yaml.v3 が行末とする NEL、LS、PS も
// エスケープするので、書いた値は常に 1 行。
func quoteYAML(s string) string {
	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case printable(r):
			b.WriteRune(r)
		default:
			b.WriteString(escapeRune(r))
		}
	}

	b.WriteByte('"')

	return b.String()
}

// printable は r をエスケープせずに二重引用符の中に書けるとき true。
func printable(r rune) bool {
	switch {
	case r == 0x2028 || r == 0x2029 || r == 0xFEFF:
		return false
	case 0x20 <= r && r <= 0x7E, 0xA0 <= r && r <= 0xD7FF, 0xE000 <= r && r <= 0xFFFD, 0x10000 <= r && r <= 0x10FFFF:
		return true
	}

	return false
}

// shortEscapes は YAML の 1 文字のエスケープ。
var shortEscapes = map[rune]string{
	0x00: `\0`, 0x07: `\a`, 0x08: `\b`, 0x09: `\t`, 0x0A: `\n`, 0x0B: `\v`, 0x0C: `\f`, 0x0D: `\r`, 0x1B: `\e`,
	0x85: `\N`, 0x2028: `\L`, 0x2029: `\P`,
}

// escapeRune は r の YAML のエスケープ。16 進は大文字。
func escapeRune(r rune) string {
	switch e, ok := shortEscapes[r]; {
	case ok:
		return e
	case r <= 0xFF:
		return fmt.Sprintf(`\x%02X`, r)
	case r <= 0xFFFF:
		return fmt.Sprintf(`\u%04X`, r)
	default:
		return fmt.Sprintf(`\U%08X`, r)
	}
}

// SetConceptField は root のバンドルの概念 id に SetField をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept。ID の規則 D51 はかけない)。
// ファイルのバイト列が変わったかを返す。
func SetConceptField(root, id, key, value string) (changed bool, err error) {
	return editConcept(root, id, func(_ *Bundle, _ *Concept, src []byte) ([]byte, error) { return SetField(src, key, value) })
}

// editConcept は root のバンドルの概念 id のファイルに rewrite をかけ、変わっていれば原子的に書き換える(D55)。
// rewrite は、読んだバンドル b と概念 c と、c のファイルのバイト列 src を受ける。ファイルのバイト列が変わったかを返す。
func editConcept(root, id string, rewrite func(b *Bundle, c *Concept, src []byte) ([]byte, error)) (changed bool, err error) {
	b, err := Read(root)
	if err != nil {
		return false, err
	}

	c, err := b.Find(id)
	if err != nil {
		return false, err
	}

	r, err := openDir(b.Root)
	if err != nil {
		return false, err
	}
	defer r.Close()

	src, err := r.ReadFile(c.Path)
	if err != nil {
		return false, pathError(c.Path, err)
	}

	out, err := rewrite(b, c, src)
	if err != nil {
		return false, fmt.Errorf("%s: %w", c.Path, err)
	}

	if bytes.Equal(out, src) {
		return false, nil
	}

	if err := writeFile(r, c.Path, out, false); err != nil {
		return false, err
	}

	return true, nil
}
