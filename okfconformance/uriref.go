package okfconformance

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.yaml.in/yaml/v3"
)

// このファイルは、リンク先とパスフィールドの値(§6 の URI 参照)を、スイートが読むための補助。
// 層 D の検査(プロデューサが書いた値が percent-encoding されているか)と自己検査が使う。
//
// Markdown のリンク先は、goldmark が取り出した destination に、CommonMark が定める
// バックスラッシュエスケープと文字参照の解決をかけた値で見る(`[x](my&#32;concept.md)` の
// destination は `my concept.md`)。書かれたとおりの表記では見ない。

// markdown は §4.2 の方言(CommonMark と GFM の表と脚注)のパーサ。
var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Footnote))

// linkDestinations は Markdown の本文にある、OKF のリンク(§6.1: `[text](target)` と参照スタイル)の
// destination を、CommonMark の規則でエスケープと文字参照を解いた値で返す。
// 画像、自動リンク、生の HTML はリンクではない。
func linkDestinations(body []byte) []string {
	doc := markdown.Parser().Parse(text.NewReader(body))
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := n.(*ast.Link); ok && entering {
			out = append(out, resolveDestination(l.Destination))
		}
		return ast.WalkContinue, nil
	})
	return out
}

// resolveDestination は CommonMark の link destination の、バックスラッシュエスケープと
// 文字参照(数値と名前)を解く。percent-encoding はそのまま残す(URI 参照の一部)。
func resolveDestination(raw []byte) string {
	b := append([]byte(nil), raw...)
	b = util.UnescapePunctuations(b)
	b = util.ResolveNumericReferences(b)
	b = util.ResolveEntityNames(b)
	return string(b)
}

// uriScheme は §6 規則 1 の URI スキーム(RFC 3986 の scheme ":")。
var uriScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]*:`)

// uriRefSyntaxProblem は、値が RFC 3986 の URI 参照として書けていない理由を返す。問題がなければ ""。
// §6: 空白やほかの予約された文字は percent-encoding しなければならない。
// ASCII の範囲で URI 参照に現れてはならない文字(空白、制御文字、`"<>\^`+"`"+`{|}`)、
// 16 進数 2 桁が続かない `%`、2 つ目の `#` を問題とする。
// ASCII 以外の文字は問わない(IRI として書くかどうかを仕様は明記していない)。
func uriRefSyntaxProblem(v string) string {
	hashes := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c >= 0x80:
		case c <= 0x20 || c == 0x7f:
			return fmt.Sprintf("%q に空白か制御文字がある", v)
		case strings.IndexByte("\"<>\\^`{|}", c) >= 0:
			return fmt.Sprintf("%q に URI 参照に書けない文字 %q がある", v, c)
		case c == '%':
			if i+2 >= len(v) || !isHex(v[i+1]) || !isHex(v[i+2]) {
				return fmt.Sprintf("%q の %% の後に 16 進数 2 桁がない", v)
			}
		case c == '#':
			hashes++
			if hashes > 1 {
				return fmt.Sprintf("%q に # が 2 つある(2 つ目の # は percent-encoding する)", v)
			}
		}
	}
	return ""
}

func isHex(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}

// resolveRef はスイート自身の §6 の解決。from は値を含むファイルのバンドル相対パス。
// 自己検査で、resolveCases と resolveMatrixCases の期待をすべて満たすことを確かめる。
func resolveRef(from, ref string) Resolution {
	if uriScheme.MatchString(ref) || strings.HasPrefix(ref, "//") {
		return Resolution{Kind: ResolvedURL}
	}
	ref, _, _ = strings.Cut(ref, "#")
	ref, _, _ = strings.Cut(ref, "?")
	var stack []string
	if strings.HasPrefix(ref, "/") {
		ref = ref[1:]
	} else if dir := path.Dir(from); dir != "." {
		stack = strings.Split(dir, "/")
	}
	if ref == "" {
		return Resolution{Kind: ResolvedInBundle, Path: from}
	}
	for _, seg := range strings.Split(ref, "/") {
		if dec, err := url.PathUnescape(seg); err == nil {
			seg = dec
		}
		switch seg {
		case "", ".":
		case "..":
			if len(stack) == 0 {
				return Resolution{Kind: ResolvedExternal}
			}
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, seg)
		}
	}
	return Resolution{Kind: ResolvedInBundle, Path: strings.Join(stack, "/")}
}

// writtenRefProblem は、プロデューサがファイル from に書いた URI 参照 v(リンクの destination を
// 解いた値、またはパスフィールドの値)の問題を返す。問題がなければ ""。
//
//  1. RFC 3986 の URI 参照として書けている(uriRefSyntaxProblem)。
//  2. 値を「percent-encoding も #・? の区切りもない、ただのパス」として読むとバンドルの実在のファイル F を
//     指すのに、§6 で解決すると F にならない、ということがない。これは、F の名前に含まれる
//     `#`、`?`、`%`(や `%20` のような並び)を percent-encoding せずに書いた、ということ。
func writtenRefProblem(from, v string, files map[string][]byte) string {
	if p := uriRefSyntaxProblem(v); p != "" {
		return p
	}
	r := resolveRef(from, v)
	if r.Kind == ResolvedURL {
		return ""
	}
	literal := path.Join(path.Dir(from), v)
	if strings.HasPrefix(v, "/") {
		literal = path.Clean(strings.TrimPrefix(v, "/"))
	}
	if _, ok := files[literal]; ok && (r.Kind != ResolvedInBundle || r.Path != literal) {
		return fmt.Sprintf("%q はファイル %s の名前を percent-encoding せずに書いている(§6 で解決すると %q)", v, literal, r.Path)
	}
	return ""
}

// pathFieldValues は frontmatter のパスフィールド(§6.2)のうち、URI 参照として検査する値を返す。
// `sources[].resource` はスコープ記述子(§5.1)でもよく、そのときはパスではないので含めない。
func pathFieldValues(fm *yaml.Node) map[string]string {
	out := map[string]string{}
	str := func(n *yaml.Node) (string, bool) {
		n = deref(n)
		if n == nil || n.Kind != yaml.ScalarNode || scalarTag(n) != "!!str" || n.Value == "" {
			return "", false
		}
		return n.Value, true
	}
	for _, f := range []string{"resource", "superseded_by", "computation"} {
		if v, ok := mappingValue(fm, f); ok {
			if s, ok := str(v); ok {
				out[f] = s
			}
		}
	}
	for _, f := range []string{"executor", "attester"} {
		if m, ok := mappingValue(fm, f); ok {
			if v, ok := mappingValue(m, "resource"); ok {
				if s, ok := str(v); ok {
					out[f+".resource"] = s
				}
			}
		}
	}
	return out
}
