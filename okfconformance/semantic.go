package okfconformance

import (
	"fmt"
	"math"
	"math/big"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

// このファイルは「仕様上の意味」で比べるための補助。スイートは表記ではなく意味を比べる。
//
//   - YAML の値は、YAML 1.2 core schema で解決した型と値で比べる(`1` と `0x1` は同じ整数、
//     `'x'` と `"x"` と `x` は同じ文字列、マッピングのキーの順は問わない)。
//   - Markdown のリンクは、CommonMark(GFM の表と脚注)で読んで destination を取り出して比べる。
//
// 表記そのもの(引用符を付けたか、行を書き換えなかったか)は、SHOULD のケースだけが問う。

// core schema の plain スカラーの解決規則(YAML 1.2.2 §10.3.2)。
var (
	coreNull  = regexp.MustCompile(`^(null|Null|NULL|~|)$`)
	coreBool  = regexp.MustCompile(`^(true|True|TRUE|false|False|FALSE)$`)
	coreInt10 = regexp.MustCompile(`^[-+]?[0-9]+$`)
	coreInt8  = regexp.MustCompile(`^0o[0-7]+$`)
	coreInt16 = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	coreFloat = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)
	coreInf   = regexp.MustCompile(`^[-+]?(\.inf|\.Inf|\.INF)$`)
	coreNaN   = regexp.MustCompile(`^(\.nan|\.NaN|\.NAN)$`)
)

// canonical は YAML のノードを、core schema で解決した意味の正規形の文字列にする。
// 2 つのノードの正規形が等しければ、意味が等しい。
func canonical(n *yaml.Node) string {
	if n == nil {
		return "null"
	}
	n = deref(n)
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return "null"
		}
		return canonical(n.Content[0])
	case yaml.SequenceNode:
		parts := make([]string, len(n.Content))
		for i, c := range n.Content {
			parts[i] = canonical(c)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case yaml.MappingNode:
		parts := make([]string, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			parts = append(parts, canonical(n.Content[i])+":"+canonical(n.Content[i+1]))
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ",") + "}"
	case yaml.ScalarNode:
		return canonicalScalar(n)
	}
	return fmt.Sprintf("?%d", n.Kind)
}

func canonicalScalar(n *yaml.Node) string {
	quoted := n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0
	tag := ""
	if n.Style&yaml.TaggedStyle != 0 {
		tag = n.Tag
	}
	switch tag {
	case "!!str":
		return strconv.Quote(n.Value)
	case "", "!!int", "!!float", "!!bool", "!!null":
		// core schema で解決する
	default:
		return "!" + tag + ":" + strconv.Quote(n.Value)
	}
	if quoted && tag == "" {
		return strconv.Quote(n.Value)
	}
	v := n.Value
	switch {
	case coreNull.MatchString(v):
		return "null"
	case coreBool.MatchString(v):
		return "bool:" + strings.ToLower(v)
	case coreInt10.MatchString(v):
		i, _ := new(big.Int).SetString(strings.TrimPrefix(v, "+"), 10)
		return "int:" + i.String()
	case coreInt8.MatchString(v):
		i, _ := new(big.Int).SetString(v[2:], 8)
		return "int:" + i.String()
	case coreInt16.MatchString(v):
		i, _ := new(big.Int).SetString(v[2:], 16)
		return "int:" + i.String()
	case coreFloat.MatchString(v):
		f, _ := strconv.ParseFloat(v, 64)
		return "float:" + strconv.FormatFloat(f, 'g', -1, 64)
	case coreInf.MatchString(v):
		if strings.HasPrefix(v, "-") {
			return "float:" + strconv.FormatFloat(math.Inf(-1), 'g', -1, 64)
		}
		return "float:" + strconv.FormatFloat(math.Inf(1), 'g', -1, 64)
	case coreNaN.MatchString(v):
		return "float:NaN"
	}
	return strconv.Quote(v)
}

// sameValue は 2 つの YAML の値が core schema の意味で同じかを返す。
func sameValue(a, b *yaml.Node) bool { return canonical(a) == canonical(b) }

func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// markdown は §4.2 の方言(CommonMark と GFM の表と脚注)のパーサ。
var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Footnote))

// linkDestinations は Markdown の本文にある、OKF のリンク(§6.1: `[text](target)` と参照スタイル)の
// destination を、書かれたとおりの文字列で返す。画像、自動リンク、生の HTML はリンクではない。
func linkDestinations(body []byte) []string {
	doc := markdown.Parser().Parse(text.NewReader(body))
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := n.(*ast.Link); ok && entering {
			out = append(out, string(l.Destination))
		}
		return ast.WalkContinue, nil
	})
	return out
}

// destinationPath は destination を URI 参照として読み、フラグメントとクエリを除いた
// パスを percent-encoding を解いた形で返す。URI 参照として読めなければ ok が false。
func destinationPath(dest string) (p string, ok bool) {
	u, err := url.Parse(dest)
	if err != nil || strings.ContainsAny(dest, " \t\n") {
		return "", false
	}
	return u.Path, true
}
