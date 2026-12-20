package okfconformance

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

// このファイルは、§11.1 のバンドル適合をスイート自身が判定する補助(層 A の期待のモデル)。
// 層 D は、プロデューサが書いた後のバンドルにこれを共通の不変条件として通す(実装が BundleChecker を
// 持たなくても、書いたファイルが §8・§9 に合うかを確かめるため)。
// 自己検査(TestStructuralCheckerAgreesWithLayerA)で、層 A のすべてのケースの期待と一致することを確かめる。

var (
	isoDateHeading = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// dateLikeHeading は「日付だとはっきりわかる」見出し: 4 桁の年が先頭か末尾にあり、区切りが - か / か . のもの
	// (`2026/05/22`、`2026.05.22`、`22-05-2026`)と、2 桁の数字 3 つを - か / で区切ったもの(`26-05-22`)。
	// ドット区切りで 4 桁の年のないもの(`1.2.3`、`10.12.01`)は版番号と区別できないので、日付見出しとはみなさない。
	dateLikeHeading = regexp.MustCompile(`^(?:[0-9]{4}[-/.][0-9]{1,2}[-/.][0-9]{1,2}|[0-9]{1,2}[-/.][0-9]{1,2}[-/.][0-9]{4}|[0-9]{2}[-/][0-9]{2}[-/][0-9]{2})$`)
)

// logDateProblems は log.md の本文の、§9 に合わない日付見出しを返す。
//
// 日付見出しの認識: 見出し(ATX のどのレベルも、Setext も)の文字列が「日付だとはっきりわかる」形
// (dateLikeHeading)なら日付見出し。§9 は日付見出しのレベルや書き方を決めていないので、
// レベルと書き方では区別しない。そのうえで、
//   - YYYY-MM-DD でない日付見出しは不適合(Date headings MUST use the ISO 8601 YYYY-MM-DD form)。
//   - YYYY-MM-DD の日付見出しどうしで、古い日付の後に新しい日付があれば不適合(newest date first)。
//
// 日付でない見出し(`# Log`、`## Notes`)、存在しない日付、同じ日付の繰り返しは問わない(README を参照)。
func logDateProblems(body []byte) []string {
	doc := markdown.Parser().Parse(text.NewReader(body))
	var bad []string
	prev := ""
	// log.md の見出し(文書の直下のブロック)だけを見る。引用やリストの中の見出しは log の見出しではない。
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		txt := strings.TrimSpace(plainText(h, body))
		switch {
		case isoDateHeading.MatchString(txt):
			if prev != "" && txt > prev {
				bad = append(bad, txt+" は "+prev+" より新しい(新しい日付が先)")
			}
			prev = txt
		case dateLikeHeading.MatchString(txt):
			bad = append(bad, txt+" は YYYY-MM-DD ではない")
		}
	}
	return bad
}

// plainText はインラインの子の文字列をつなげる。
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := c.(type) {
		case *ast.Text:
			b.Write(v.Segment.Value(src))
		case *ast.String:
			b.Write(v.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// isEmptyYAML は frontmatter が空の YAML ドキュメント(空、空白、コメントだけ)かを返す。
func isEmptyYAML(fm []byte) bool {
	var doc yaml.Node
	return yaml.Unmarshal(fm, &doc) == nil && doc.Kind == 0
}

// structuralViolations は、バンドルのファイル(バンドル相対パス → 内容。ドットパスは含めない)のうち、
// §11.1 に反するファイルを返す。
//
//   - frontmatter を持つ .md は、frontmatter が 1 つのドキュメントの YAML のマッピング(§4、§11.1 規則 1)。
//     空の frontmatter(`---` の次がすぐ `---`)は仕様が結果を定めていないので問わない。閉じのない frontmatter も問わない。
//   - サブディレクトリの index.md は frontmatter を持たない(§8)。
//   - log.md は frontmatter を持たず(§9)、日付見出しが logDateProblems に合う。
func structuralViolations(files map[string][]byte) []string {
	var bad []string
	for rel, data := range files {
		if !strings.HasSuffix(rel, ".md") {
			continue
		}
		fm, body, has, err := splitFrontmatter(data)
		if err != nil {
			has, body = false, data
		}
		ok := true
		if has && !isEmptyYAML(fm) {
			if _, err := parseMapping(fm); err != nil {
				ok = false
			}
		}
		switch base := path.Base(rel); {
		case base == "log.md":
			if has || len(logDateProblems(body)) > 0 {
				ok = false
			}
		case base == "index.md" && path.Dir(rel) != ".":
			if has {
				ok = false
			}
		}
		if !ok {
			bad = append(bad, rel)
		}
	}
	slices.Sort(bad)
	return bad
}
