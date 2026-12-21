package okf

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// このファイルは、frontmatter の値の形(設計 1.3、§11.2)を読む関数を置く。家族の読み手(concept_read.go)は
// YAML のノードをここを通してだけ見る。どれも alias を 1 回だけ解き、参照先の中へは再帰しない。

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

// mapping は n が(alias を解いて)マッピングならそれを、ほかは nil を返す。
func mapping(n *yaml.Node) *yaml.Node {
	if n = present(n); n != nil && n.Kind == yaml.MappingNode {
		return n
	}

	return nil
}

// isString は n が core schema で文字列になるスカラーなら true。
func isString(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && scalarOf(n).kind == scalarStr
}

// items はリストの家族(§11.2 規則 2)の要素を返す。リストでない値は 1 要素のリスト。
func items(n *yaml.Node) []*yaml.Node {
	n = present(n)
	switch {
	case n == nil:
		return nil
	case n.Kind != yaml.SequenceNode:
		return []*yaml.Node{n}
	}

	out := make([]*yaml.Node, len(n.Content))
	for i, c := range n.Content {
		out[i] = unalias(c)
	}

	return out
}

// entries はリストの家族の要素のうち、マッピングのものを返す。マッピングでない要素は欠落と同じ(D21)。
func entries(n *yaml.Node) []*yaml.Node {
	var out []*yaml.Node

	for _, it := range items(n) {
		if m := mapping(it); m != nil {
			out = append(out, m)
		}
	}

	return out
}

// texts は文字列のリスト(tags、executor.receipt)を読む。1 つのスカラーは 1 要素(§11.2 規則 2、D19)。
// 欠落の形の要素と、リストやマッピングの要素は捨てる(D20)。
func texts(n *yaml.Node) []string {
	var out []string

	for _, it := range items(n) {
		if it = present(it); it != nil && it.Kind == yaml.ScalarNode {
			out = append(out, stringValue(it))
		}
	}

	return out
}

// readTimestamp は §5 のタイムスタンプの値を読む。文字列でない値(数、真偽値、独自のタグ、空でないリストや
// マッピング)は、解釈できない値として 1 行のフロー形式の YAML で持つ(D59)。
func readTimestamp(n *yaml.Node) Timestamp {
	switch n = present(n); {
	case n == nil:
		return Timestamp{}
	case isString(n):
		t, ok := parseTimestamp(n.Value)

		return Timestamp{Raw: n.Value, Time: t, Valid: ok}
	default:
		return Timestamp{Raw: flowYAML(n)}
	}
}

// readStatus は実効的な status を読む(§5.4)。欠落は stable。文字列でない値は 1 行のフロー形式の YAML(D15)。
func readStatus(n *yaml.Node) Status {
	switch n = present(n); {
	case n == nil:
		return StatusStable
	case isString(n):
		return Status(n.Value)
	default:
		return Status(flowYAML(n))
	}
}

// readCount は負でない core schema の整数を読む。ほかの値は nil(D17)。
func readCount(n *yaml.Node) *int64 {
	n = present(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return nil
	}

	s := scalarOf(n)
	if s.kind != scalarInt {
		return nil
	}

	// s.text は 10 進数。int64 に収まらない値も読まない。
	i, err := strconv.ParseInt(s.text, 10, 64)
	if err != nil || i < 0 {
		return nil
	}

	return &i
}

// isTrue は n が core schema の真偽値の真なら true。ほかの値は偽(D18)。
func isTrue(n *yaml.Node) bool {
	n = present(n)

	return n != nil && n.Kind == yaml.ScalarNode && scalarOf(n) == scalar{kind: scalarBool, text: "true"}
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
