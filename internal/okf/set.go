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

	b, ok := findBlock(src)
	if !ok {
		return nil, ErrNoFrontmatter
	}

	fm := src[b.start:b.end]

	m, diags := parseFrontmatter("", fm)
	if m == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotEditable, diags[0].Message)
	}

	if m.Style&yaml.FlowStyle != 0 {
		return nil, fmt.Errorf("%w: the frontmatter is a flow mapping", ErrNotEditable)
	}

	e, err := planEdit(fm, m, key, value, b.eol(src))
	if err != nil {
		return nil, err
	}

	if e.none {
		return slices.Clone(src), nil
	}

	out := slices.Concat(src[:b.start+e.from], []byte(e.text), src[b.start+e.to:])
	if !sameExcept(m, out[b.start:b.end+len(out)-len(src)], e.index, key, value) {
		return nil, fmt.Errorf("%w: the value could not be replaced without changing other values", ErrNotEditable)
	}

	return out, nil
}

// structuredKeys は値が構造を持つ家族のキー。okf set では書かない(D48)。
var structuredKeys = []string{"generated", "verified", "sources", "parameters", "executor", "attester", "usage_window"}

// topPathFields はトップレベルのパスフィールド(§6.2)。値は URI 参照でなければならない(D35)。
var topPathFields = []string{"resource", "superseded_by", "computation"}

// checkField は設定するキーと値が規則に合うかを確かめる(D48、設計 2.2)。
func checkField(key, value string) error {
	invalid := func(why string) error { return fmt.Errorf("%s: %w: %s", key, ErrInvalidValue, why) }

	switch {
	case !utf8.ValidString(key) || !utf8.ValidString(value):
		return fmt.Errorf("%w: not valid UTF-8", ErrInvalidValue)
	case slices.Contains(structuredKeys, key):
		return fmt.Errorf("%s: %w: the value is structured", key, ErrNotEditable)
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

// edit は frontmatter の YAML の中の 1 か所の書き換え。[from, to) を text で置き換える。
type edit struct {
	from, to int
	text     string
	index    int  // 値を置くキーの、マッピングの Content での位置
	none     bool // 今の値が同じ文字列なので変えない
}

// planEdit はトップレベルのマッピング m の key に value を設定する書き換えを決める。eol はファイルの改行。
func planEdit(fm []byte, m *yaml.Node, key, value, eol string) (edit, error) {
	indent := topIndent(fm, m)

	i := keyIndex(m, key)
	if i < 0 {
		if nonSpecificKey(fm, m, key) {
			return edit{}, fmt.Errorf("%s: %w: a key with the non-specific tag ! may be the same key", key, ErrNotEditable)
		}

		line := strings.Repeat(" ", indent) + yamlKey(key) + ": " + quoteYAML(value) + eol
		at := appendAt(fm)

		return edit{from: at, to: at, text: line, index: len(m.Content)}, nil
	}

	v := m.Content[i+1]
	cur := unalias(v)

	switch {
	case v.Anchor != "":
		return edit{}, fmt.Errorf("%s: %w: the value has an anchor", key, ErrNotEditable)
	case cur.Kind != yaml.ScalarNode:
		return edit{}, fmt.Errorf("%s: %w: the value is a list or a mapping", key, ErrNotEditable)
	case isString(cur) && cur.Value == value:
		return edit{none: true}, nil
	}

	sp := valueSpan(fm, indent, v)
	text := quoteYAML(value) + string(sp.tail)

	// 次の行に書いたブロックスカラーの指示子はマッピングの列にも置けるが、引用符のスカラーは置けない。
	if pad := indent + 1 - sp.col; pad > 0 {
		text = strings.Repeat(" ", pad) + text
	}

	text = string(sp.head) + text

	if sp.from == sp.to {
		// 何も書いていない値は : の直後に空白を挟んで足す。: がなければ(? key だけのキー)足す場所がない。
		if sp.from == 0 || fm[sp.from-1] != ':' {
			return edit{}, fmt.Errorf("%s: %w: the key has no value indicator", key, ErrNotEditable)
		}

		text = " " + text
	}

	return edit{from: sp.from, to: sp.to, text: text, index: i}, nil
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

// sameExcept は書き換えた frontmatter の YAML fm が 1 つのマッピングとして読め、before と同じキーと値を
// 同じ順に持ち、index 番目のキーの値(新しいキーなら最後に足した組)だけが二重引用符の文字列 value で
// あることを確かめる。値の範囲の求め方が yaml.v3 の読み方とずれる入力を、壊した結果にせず断るため。
func sameExcept(before *yaml.Node, fm []byte, index int, key, value string) bool {
	after, _ := parseFrontmatter("", fm)
	if after == nil || len(after.Content) != max(len(before.Content), index+2) {
		return false
	}

	for i := range before.Content {
		if i != index+1 && !sameNode(before.Content[i], after.Content[i]) {
			return false
		}
	}

	k, v := unalias(after.Content[index]), after.Content[index+1]

	return isString(k) && k.Value == key && v.Style == yaml.DoubleQuotedStyle && v.Value == value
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
	b, err := Read(root)
	if err != nil {
		return false, err
	}

	c := b.Concept(id)
	if c == nil {
		return false, fmt.Errorf("%s: %w", id, ErrNoConcept)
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

	out, err := SetField(src, key, value)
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
