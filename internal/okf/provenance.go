package okf

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// このファイルは来歴(generated と verified)を書き換える関数を置く。okf verify と okf revise が使う。
// どちらも SetField と同じく、frontmatter のほかのバイトを変えない。時刻は秒までの UTC で書く(D52)。
// 書き換えた後に frontmatter を読み直し、そのキーの値だけが意図した値になったことを確かめる(edit.go)。

// Verify は src の frontmatter の verified を、1 つの事象 { by, at } にした結果を返す(決定 D64、D65)。
// 今の値がリストでも 1 つのマッピングでも、1 行のマッピングに置き換える。前の事象は残さない。
// 今の事象がちょうど 1 つで、同じ by と at なら src と同じバイト列を返す。
// at が generated.at より前なら ErrBeforeGenerated。書き換えられない形なら ErrNotEditable。
func Verify(src []byte, by Actor, at time.Time) ([]byte, error) {
	const key = "verified"

	ev, err := newEvent(by, at)
	if err != nil {
		return nil, err
	}

	d, err := openFrontmatter(src)
	if err != nil {
		return nil, err
	}

	if aliasKey(d.m) {
		return nil, errAliasKey
	}

	// 同じ事象がすでにあっても、current にならない事象は書いたことにしない(D65)。
	if err := ev.notBeforeGenerated(d.m); err != nil {
		return nil, err
	}

	i := keyIndex(d.m, key)
	if i < 0 {
		s, err := d.appendKey(key, ev.text())
		if err != nil {
			return nil, err
		}

		return d.rewrite(key, len(d.m.Content), ev.node(), s)
	}

	v := d.m.Content[i+1]

	// 同じ事象がすでに 1 つだけあれば、書くものがない。値がどの形でも何もしない(D64)。
	switch {
	case ev.isOnly(v):
		return slices.Clone(src), nil
	case v.Kind == yaml.AliasNode:
		return nil, notEditable(key, whyAlias)
	case v.Anchor != "":
		return nil, notEditable(key, whyAnchor)
	}

	s, err := d.replaceVerified(i, ev.text())
	if err != nil {
		return nil, err
	}

	return d.rewrite(key, i, ev.node(), s)
}

// replaceVerified は、トップレベルの index 番目のキー verified の値を、1 行の値 text に置き換える書き換えを
// 返す。値の行末のコメントは残し、値の後ろの空行とコメントの行は動かさない(D49)。
func (d *editor) replaceVerified(index int, text string) (splice, error) {
	const key = "verified"

	from, to, err := d.verifiedSpan(index)
	if err != nil {
		return splice{}, err
	}

	// キーの : と値の間。同じ行なら値だけを置き換える。行が変わるなら : の直後から置き換えて 1 行にする。
	// 間にコメントやタグがあれば、その行き先を決めずに断る。
	gap := gapStart(d.fm, from)
	colon := gap > 0 && d.fm[gap-1] == ':'

	switch {
	case multiline(d.fm[gap:from]) && !colon:
		return splice{}, notEditable(key, "a comment or a tag stands between the key and its value; move it to another line, then run again")
	case multiline(d.fm[gap:from]):
		return splice{from: gap, to: to, text: " " + text}, nil
	case from == to && !colon:
		return splice{}, notEditable(key, whyNoColon)
	case gap == from && colon:
		text = " " + text
	}

	return splice{from: from, to: to, text: text}, nil
}

// verifiedSpan は、トップレベルの index 番目のキー verified の値が占める範囲 [from, to) を返す。
// 範囲が値のバイト列そのものだと確かめられない形と、置き換えると値の外のものが変わる形は断る。
func (d *editor) verifiedSpan(index int) (from, to int, err error) {
	const key = "verified"

	v := d.m.Content[index+1]

	if v.Kind == yaml.ScalarNode {
		// 欠落の形(null、""。§11.2 規則 1)は事象を持たない。ほかのスカラーは事象でも欠落でもないので断る。
		if present(v) != nil {
			return 0, 0, notEditable(key, fmt.Sprintf("the value %q is neither one event nor a list of events; remove the value, then run again", rawValue(v)))
		}

		// タグと値の間のコメントと、ブロックスカラーのヘッダーのコメントは、行き先を決めずに断る。
		sp, ok := scalarSpan(d.fm, d.indent, v)
		if !ok || len(sp.head)+len(sp.tail) > 0 {
			return 0, 0, notEditable(key, whyNoExtent)
		}

		return sp.from, sp.to, nil
	}

	switch {
	case holds(v, isAnchored):
		// 値の中のアンカーは、ほかの場所の alias が参照しているかもしれない。
		return 0, 0, notEditable(key, whyAnchor)
	case holds(v, isAlias):
		// 参照先が値の外にあるので、値の範囲を単独で読み直して確かめられない。
		return 0, 0, notEditable(key, whyAlias)
	}

	from, to, ok := collectionSpan(d.fm, v, d.indent, d.valueLimit(index))

	switch {
	case !ok:
		// 複数行のフロー形式もここで断る(collectionSpan は 1 行のフロー形式だけを見つける)。
		return 0, 0, notEditable(key, whyNoExtent)
	case commentLine(d.fm[from:to]):
		// 事象の行の行末のコメントは値と一緒に消す。コメントだけの行は、消すのか残すのかを決めずに断る。
		return 0, 0, notEditable(key, "the value has a comment line inside it, which the rewrite would delete; move or remove the comment, then run again")
	}

	return from, to, nil
}

// Revise は src の frontmatter の generated.by を by に、generated.at を at にした結果を返す(決定 D66、D67)。
// verified は変えない。同じ by と at なら src と同じバイト列を返す。
// at が今の generated.at より前なら ErrBeforeGenerated。書き換えられない形なら ErrNotEditable。
func Revise(src []byte, by Actor, at time.Time) ([]byte, error) {
	const key = "generated"

	ev, err := newEvent(by, at)
	if err != nil {
		return nil, err
	}

	d, err := openFrontmatter(src)
	if err != nil {
		return nil, err
	}

	if aliasKey(d.m) {
		return nil, errAliasKey
	}

	i := keyIndex(d.m, key)
	if i < 0 {
		s, err := d.appendKey(key, ev.text())
		if err != nil {
			return nil, err
		}

		return d.rewrite(key, len(d.m.Content), ev.node(), s)
	}

	edits, want, err := d.reviseGenerated(i, ev)
	if err != nil {
		return nil, err
	}

	if len(edits) == 0 {
		return slices.Clone(src), nil
	}

	return d.rewrite(key, i, want, edits...)
}

// reviseGenerated は、トップレベルの index 番目のキー generated のマッピングの by と at を ev の値にする
// 書き換えと、書き換えた後の generated を返す。置き換えるのは by と at の値のバイトだけで、今の値が同じ
// 文字列なら書き直さない(D47 と同じ)。ないキーは、フロー形式なら最後の値の直後に、ブロックなら最後の
// キーの行の後ろに足す。1 行のフロー形式とブロックのマッピングのほかは断る。
func (d *editor) reviseGenerated(index int, ev event) ([]splice, *yaml.Node, error) {
	const key = "generated"

	g := d.m.Content[index+1]

	switch {
	case g.Kind == yaml.AliasNode:
		return nil, nil, notEditable(key, whyAlias)
	case g.Anchor != "":
		return nil, nil, notEditable(key, whyAnchor)
	case g.Kind != yaml.MappingNode:
		return nil, nil, notEditable(key, `the value is not a mapping with by and at; remove the generated line or write it by hand as { by: "...", at: "..." }, then run again`)
	case g.Style&yaml.TaggedStyle != 0:
		return nil, nil, notEditable(key, "the value has a tag (!...); remove the tag, then run again")
	case holds(g, isAlias):
		// alias のキーが by や at と同じキーかは決めない。値の範囲も、単独で読み直して確かめられない。
		return nil, nil, notEditable(key, whyAlias)
	}

	// 複数行のフロー形式もここで断る(collectionSpan は 1 行のフロー形式だけを見つける)。
	from, to, ok := collectionSpan(d.fm, g, d.indent, d.valueLimit(index))
	if !ok {
		return nil, nil, notEditable(key, whyNoExtent)
	}

	flow := g.Style&yaml.FlowStyle != 0

	if err := ev.notBeforeOwn(g); err != nil {
		return nil, nil, err
	}

	want := *g
	want.Content = slices.Clone(g.Content)

	if len(g.Content) == 0 {
		return []splice{{from: from, to: to, text: ev.text()}}, ev.node(), nil
	}

	// ブロックのマッピングの字下げは、最初のキーの列。
	indent := at(d.fm, g.Line, g.Column).col

	var (
		edits []splice
		added []string
	)

	for _, f := range ev.fields() {
		i := ownKey(g, f.key)
		if i < 0 {
			added = append(added, f.key+": "+quoteYAML(f.value))
			want.Content = append(want.Content, keyNode(f.key), stringNode(f.value))

			continue
		}

		v := g.Content[i+1]

		switch {
		case v.Kind != yaml.ScalarNode:
			return nil, nil, notEditable(key+"."+f.key, "the value is a list or a mapping, not a single value; write a single value by hand")
		case v.Anchor != "":
			return nil, nil, notEditable(key+"."+f.key, whyAnchor)
		case isString(v) && v.Value == f.value:
			continue
		}

		s, why := d.replaceField(v, indent, flow, quoteYAML(f.value))
		if why != "" {
			return nil, nil, notEditable(key+"."+f.key, why)
		}

		edits = append(edits, s)
		want.Content[i+1] = stringNode(f.value)
	}

	switch {
	case len(added) == 0:
	case flow:
		// 閉じの } の手前の空白の前。
		end := to - 1
		for end > from && (d.fm[end-1] == ' ' || d.fm[end-1] == '\t') {
			end--
		}

		edits = append(edits, splice{from: end, to: end, text: ", " + strings.Join(added, ", ")})
	default:
		prefix := d.eol + strings.Repeat(" ", indent)
		edits = append(edits, splice{from: to, to: to, text: prefix + strings.Join(added, prefix)})
	}

	return edits, &want, nil
}

// replaceField は、generated のマッピングの値であるスカラー v を、1 行の値 text に置き換える書き換えを返す。
// indent はブロックのマッピングの字下げ。flow は 1 行のフロー形式のマッピング。
// 書き換えられなければ、理由の文を返す(空なら書き換えられる)。
func (d *editor) replaceField(v *yaml.Node, indent int, flow bool, text string) (splice, string) {
	if !flow {
		return replaceScalar(d.fm, indent, v, text)
	}

	// フロー形式の中の、タグの付いた値と何も書いていない値は、範囲を決めずに断る。
	if v.Style&yaml.TaggedStyle != 0 || v.Style == 0 && v.Value == "" {
		return splice{}, whyNoExtent
	}

	c := at(d.fm, v.Line, v.Column)
	from := c.pos
	to := c.flowScalarEnd(v)

	// 範囲だけをフロー形式の中で単独で読み直し、v と同じ値で、コメントを含まないことを確かめる。
	doc := parseDocument(slices.Concat([]byte("["), d.fm[from:to], []byte("]")))
	if doc == nil || len(doc.Content[0].Content) != 1 || !sameNode(v, doc.Content[0].Content[0]) || holds(doc, hasComment) {
		return splice{}, whyNoExtent
	}

	return splice{from: from, to: to, text: text}, ""
}

// event は書く来歴の 1 組。verified の事象と、generated の by と at。
type event struct {
	by string
	at time.Time // 秒までの UTC(D52)
}

// newEvent は by と at を、書ける値か確かめて event にする。
func newEvent(by Actor, at time.Time) (event, error) {
	if !utf8.ValidString(string(by)) {
		return event{}, fmt.Errorf("%w: the actor is not valid UTF-8", ErrInvalidValue)
	}

	if _, err := ParseActor(string(by)); err != nil {
		return event{}, err
	}

	at = at.UTC().Truncate(time.Second)
	// RFC 3339 は 0000 年から 9999 年まで。
	if y := at.Year(); y < 0 || y > 9999 {
		return event{}, fmt.Errorf("%w: the year %d cannot be written as an RFC 3339 date-time", ErrInvalidValue, y)
	}

	return event{by: string(by), at: at}, nil
}

func (e event) atText() string { return e.at.Format(time.RFC3339) }

// pair はマッピングに書く 1 つのキーと値。
type pair struct{ key, value string }

// fields は書く順の by と at。
func (e event) fields() []pair {
	return []pair{{"by", e.by}, {"at", e.atText()}}
}

// text は okf が書く 1 行のマッピング(§5.2 の例の形。okf new --by と同じ)。
func (e event) text() string {
	return "{ by: " + quoteYAML(e.by) + ", at: " + quoteYAML(e.atText()) + " }"
}

// node は text を yaml.v3 が読んだときのノード。
func (e event) node() *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Tag: "!!map"}
	for _, f := range e.fields() {
		n.Content = append(n.Content, keyNode(f.key), stringNode(f.value))
	}

	return n
}

// isOnly は verified の値 v の事象がちょうど 1 つ(1 つのマッピングか、要素が 1 つのリスト)で、その by と
// at が e と同じ文字列なら true(D64)。引用符の有無とキーの順は問わない。
func (e event) isOnly(v *yaml.Node) bool {
	if v.Kind == yaml.SequenceNode && len(v.Content) == 1 {
		v = unalias(v.Content[0])
	}

	if v.Kind != yaml.MappingNode {
		return false
	}

	for _, f := range e.fields() {
		if i := ownKey(v, f.key); i < 0 || !isString(v.Content[i+1]) || v.Content[i+1].Value != f.value {
			return false
		}
	}

	return true
}

// notBeforeGenerated は、e の時刻がトップレベルのマッピング m の generated.at より前でないことを確かめる
// (D65)。読み方は信頼のティアの計算(reader.trust)と同じ。generated が欠落の形なら比べない。欠落の形で
// ないのに at を解釈できなければ、current かを決められないので断る。
func (e event) notBeforeGenerated(m *yaml.Node) error {
	g := field(m, "generated")
	if g == nil {
		return nil
	}

	if g.Kind != yaml.MappingNode {
		return fmt.Errorf("generated: %w: the value is not a mapping with at, so okf cannot tell whether this check comes after the last change; fix generated by hand", ErrInvalidValue)
	}

	return e.notBefore(field(g, "at"))
}

// notBeforeOwn は、e の時刻が generated のマッピング g に書かれた at より前でないことを確かめる(D66)。
// at のキーがなければ比べない。あるのに解釈できなければ、時刻を戻すかを決められないので断る。
func (e event) notBeforeOwn(g *yaml.Node) error {
	i := ownKey(g, "at")
	if i < 0 {
		return nil
	}

	return e.notBefore(g.Content[i+1])
}

// notBefore は、e の時刻が generated.at の値 n より前でないことを確かめる。比べるのは書く値(秒までの UTC)。
func (e event) notBefore(n *yaml.Node) error {
	const want = "a date (2026-09-01) or a date-time (2026-09-01T00:00:00Z)"

	if n == nil {
		return fmt.Errorf("generated.at: %w: generated has no at, so okf cannot compare the time with the last change; add at by hand, as %s", ErrInvalidValue, want)
	}

	if !isString(n) {
		return fmt.Errorf("generated.at: %w: %q is not %s; fix it by hand", ErrInvalidValue, rawValue(n), want)
	}

	t, ok := parseTimestamp(n.Value)
	if !ok {
		return fmt.Errorf("generated.at: %w: %q is not %s; fix it by hand", ErrInvalidValue, n.Value, want)
	}

	if e.at.Before(t) {
		return fmt.Errorf("%w: %s is earlier than the last change, %s; use a time at or after it", ErrBeforeGenerated, e.atText(), n.Value)
	}

	return nil
}

// errAliasKey は、トップレベルに alias のキーがあることを表す。そのキーが verified や generated と同じキーかを
// 決めずに断る。
var errAliasKey = fmt.Errorf("%w: a top-level key is written as an alias (*name), so okf cannot tell which key it is; edit the file by hand", ErrNotEditable)

// 断る理由の文。仕様や YAML を知らない人にも、ファイルの何が妨げで、次に何をすればよいかが分かるように
// 書く。どれも 1 行で、<キー>: <番兵の文>: の後ろに続く。
const (
	whyAlias    = "the value uses an alias (*name) to reuse a value written elsewhere; write the value out here by hand"
	whyAnchor   = "the value is marked with an anchor (&name), so another place in the file may reuse it; remove the anchor or edit the value by hand"
	whyNoColon  = `the key is written without ":" and a value; write it as "key: value" by hand`
	whyNoEnd    = "okf cannot tell where the value ends; rewrite the value on one line by hand, then run again"
	whyNoExtent = "okf cannot tell where the value ends (for example, a [ ] or { } value written over several lines); write it on one line or edit it by hand"
)

// notEditable は、キー key の値を書き換えられない理由 why を持つ ErrNotEditable を返す。
func notEditable(key, why string) error {
	return fmt.Errorf("%s: %w: %s", key, ErrNotEditable, why)
}

// VerifyConcept は root のバンドルの概念 id に Verify をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept)。
// ファイルのバイト列が変わったかを返す。
func VerifyConcept(root, id string, by Actor, at time.Time) (changed bool, err error) {
	return editConcept(root, id, func(_ *Bundle, _ *Concept, src []byte) ([]byte, error) { return Verify(src, by, at) })
}

// ReviseConcept は root のバンドルの概念 id に Revise をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept)。
// ファイルのバイト列が変わったかを返す。
func ReviseConcept(root, id string, by Actor, at time.Time) (changed bool, err error) {
	return editConcept(root, id, func(_ *Bundle, _ *Concept, src []byte) ([]byte, error) { return Revise(src, by, at) })
}
