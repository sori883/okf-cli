package okf

import (
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// このファイルは、frontmatter の値の形(設計 1.3、§11.2)を読む関数を置く。家族の読み手(concept_read.go)は
// YAML のノードをここを通してだけ見る。値を決める関数が、その値についての警告(設計 2.3)も出す。
// どれも alias を 1 回だけ解き、参照先の中へは再帰しない。

// reader は 1 つのファイルの frontmatter の値を読み、読みながら警告を diags に足す。
type reader struct {
	path  string  // バンドル相対パス
	lines lineMap // frontmatter の YAML の行からファイルの行へ
	diags *[]Diagnostic
}

// value は frontmatter の値のノードと、警告の文に書くその場所(stale_after、sources[0].usage_count など)。
// node は書かれたままのノード(alias なら alias のまま)で、警告の行はその行。nil ならキーがない。
type value struct {
	node *yaml.Node
	loc  string
}

// key はマッピングの値 v のキー k の値を返す。
func (v value) key(k string) value {
	loc := k
	if v.loc != "" {
		loc = v.loc + "." + k
	}

	return value{lookup(unalias(v.node), k), loc}
}

// warn は v の行に警告を 1 つ足す。
func (r *reader) warn(v value, code Code, msg string) {
	*r.diags = append(*r.diags, Diagnostic{Path: r.path, Line: r.lines.fileLine(v.node.Line), Code: code, Message: msg})
}

// malformed は v の値が want でないことを警告する(malformed-value)。
func (r *reader) malformed(v value, want string) {
	r.warn(v, CodeMalformedValue, fmt.Sprintf("%s %q is not %s", v.loc, rawValue(unalias(v.node)), want))
}

// required はエントリ e の REQUIRED のキー key の値 s があれば true。なければエントリを捨てることを
// 警告する(§11.2 規則 3)。
func (r *reader) required(e value, key, s string) bool {
	if s == "" {
		r.warn(e, CodeMissingRequiredKey, fmt.Sprintf("%s has no %s; ignored", e.loc, key))
	}

	return s != ""
}

// str は仕様が文字列と定めるフィールドの値を読む。文字列でないスカラーは値の文字を値とし(D13)、
// 空でないリストやマッピングは欠落と同じにする(設計 1.3)。どちらも警告する。
func (r *reader) str(v value) string {
	n := present(v.node)
	if n != nil && !isString(n) {
		r.malformed(v, "a string")
	}

	return stringValue(n)
}

// texts は文字列のリスト(tags、executor.receipt)を読む。1 つのスカラーは 1 要素(§11.2 規則 2、D19)。
// 欠落の形の要素は捨てる。リストやマッピングの要素は捨てて警告する(D20)。
func (r *reader) texts(v value) []string {
	var out []string

	for _, it := range items(v) {
		// 欠落の形でないスカラーの文字は空にならないので、"" は捨てた要素。
		if s := r.str(it); s != "" {
			out = append(out, s)
		}
	}

	return out
}

// mapping は値 v がマッピングなら true を返す。欠落の形でないほかの値は欠落と同じにして警告する(D21)。
func (r *reader) mapping(v value) bool {
	switch n := present(v.node); {
	case n == nil:
		return false
	case n.Kind != yaml.MappingNode:
		r.malformed(v, "a mapping")

		return false
	default:
		return true
	}
}

// entries はリストの家族の要素のうち、マッピングのものを返す。マッピングでない要素は欠落と同じ(D21)。
func (r *reader) entries(v value) []value {
	var out []value

	for _, it := range items(v) {
		if r.mapping(it) {
			out = append(out, it)
		}
	}

	return out
}

// items はリストの家族(§11.2 規則 2)の要素を、場所 loc[i] と対で返す。リストでない値は 1 要素のリスト。
func items(v value) []value {
	n := present(v.node)
	switch {
	case n == nil:
		return nil
	case n.Kind != yaml.SequenceNode:
		return []value{{v.node, v.loc + "[0]"}}
	}

	out := make([]value, len(n.Content))
	for i, c := range n.Content {
		out[i] = value{c, fmt.Sprintf("%s[%d]", v.loc, i)}
	}

	return out
}

// timestamp は §5 のタイムスタンプの値を読む。文字列でない値(数、真偽値、独自のタグ、空でないリストや
// マッピング)は、解釈できない値として 1 行のフロー形式の YAML で持つ(D59)。解釈できない値は警告する。
func (r *reader) timestamp(v value) Timestamp {
	n := present(v.node)
	if n == nil {
		return Timestamp{}
	}

	ts := Timestamp{Raw: rawValue(n)}
	if isString(n) {
		ts.Time, ts.Valid = parseTimestamp(n.Value)
	}

	if !ts.Valid {
		r.malformed(v, "an RFC 3339 date or date-time")
	}

	return ts
}

// status は実効的な status を読む(§5.4)。欠落は stable。語彙外の値は生の値のまま持ち、警告する(D15、D16)。
func (r *reader) status(v value) Status {
	n := present(v.node)
	if n == nil {
		return StatusStable
	}

	s := Status(rawValue(n))
	if !s.Known() {
		r.warn(v, CodeUnknownValue, fmt.Sprintf("status %q is not draft, stable, or deprecated", s))
	}

	return s
}

// count は負でない core schema の整数を読む。ほかの値は nil で、警告する(D17)。
func (r *reader) count(v value) *int64 {
	n := present(v.node)
	if n == nil {
		return nil
	}

	if i, ok := nonNegativeInt(n); ok {
		return &i
	}

	r.malformed(v, "a non-negative integer")

	return nil
}

// nonNegativeInt は n が int64 に収まる負でない core schema の整数なら、その値を返す。
func nonNegativeInt(n *yaml.Node) (int64, bool) {
	if n.Kind != yaml.ScalarNode {
		return 0, false
	}

	s := scalarOf(n)
	if s.kind != scalarInt {
		return 0, false
	}

	// s.text は 10 進数。
	i, err := strconv.ParseInt(s.text, 10, 64)

	return i, err == nil && i >= 0
}

// boolean は core schema の真偽値を読む。欠落は偽。ほかの値も偽で、警告する(D18)。
func (r *reader) boolean(v value) bool {
	n := present(v.node)
	if n == nil {
		return false
	}

	if n.Kind == yaml.ScalarNode {
		if s := scalarOf(n); s.kind == scalarBool {
			return s.text == "true"
		}
	}

	r.malformed(v, "a boolean")

	return false
}

// field はマッピング m のキー key の値を、欠落の正規化(present)をかけて返す。
func field(m *yaml.Node, key string) *yaml.Node {
	return present(lookup(m, key))
}

// present は値 n の alias を解き、欠落の形(§11.2 規則 1: null、""、[])なら nil を返す。
// 空のマッピング {} は欠落の形ではない(D40)。
func present(n *yaml.Node) *yaml.Node {
	n = unalias(n)
	if n == nil {
		return nil
	}

	switch n.Kind {
	case yaml.ScalarNode:
		if s := scalarOf(n); s.kind == scalarNull || s == (scalar{kind: scalarStr}) {
			return nil
		}
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			return nil
		}
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode:
	}

	return n
}

// isString は n が core schema で文字列になるスカラーなら true。
func isString(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && scalarOf(n).kind == scalarStr
}

// rawValue は値の生の表し方。文字列は値そのもの、ほかは 1 行のフロー形式の YAML(D15、D59)。
func rawValue(n *yaml.Node) string {
	if isString(n) {
		return n.Value
	}

	return flowYAML(n)
}

// flowYAML は n を 1 行のフロー形式の YAML で書く(D15、D59)。alias は参照先をたどらず *名前 のまま書く。
func flowYAML(n *yaml.Node) string {
	out, err := yaml.Marshal(flowCopy(n))
	if err != nil {
		// 書けない値も「解釈できない値」のまま持つ。空の Raw は欠落を意味するので、タグを返す。
		return n.ShortTag()
	}

	return strings.TrimSuffix(string(out), "\n")
}

// flowCopy は n の木(Content だけ。alias の参照先は含めない)を、コメントのないフロー形式に写す。
func flowCopy(n *yaml.Node) *yaml.Node {
	c := *n
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""

	switch n.Kind {
	case yaml.SequenceNode, yaml.MappingNode:
		c.Style = yaml.FlowStyle
		c.Content = make([]*yaml.Node, len(n.Content))

		for i, child := range n.Content {
			c.Content[i] = flowCopy(child)
		}
	case yaml.ScalarNode:
		// ブロックスカラーはフローの中に書けない。改行を含む値は、改行をエスケープする二重引用符で
		// 書く(ほかの書き方では改行がそのまま出て、1 行にならない。D59)。それ以外は書き手に選ばせる。
		c.Style &^= yaml.LiteralStyle | yaml.FoldedStyle
		if strings.ContainsAny(n.Value, "\n\r\u0085\u2028\u2029") {
			c.Style = c.Style&^yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle
		}
	case yaml.DocumentNode, yaml.AliasNode:
	}

	return &c
}
