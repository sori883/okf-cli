package okf

import (
	"bufio"
	"bytes"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

var (
	isoDateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// dateShapeRe は日付だとはっきりわかる形(D12)。4 桁の年が先頭か末尾にあり、-、/、. で
	// 区切った 3 つの数字と、2 桁の数字 3 つを - か / で区切ったもの。ドットで区切って 4 桁の年の
	// ないもの(1.2.3、10.12.01)は版番号と区別できないので入れない。
	dateShapeRe = regexp.MustCompile(`^([0-9]{4}[-/.][0-9]{1,2}[-/.][0-9]{1,2}|[0-9]{1,2}[-/.][0-9]{1,2}[-/.][0-9]{4}|[0-9]{2}[-/][0-9]{2}[-/][0-9]{2})$`)
)

// logViolations は p(log.md)の本文 body の日付見出しが §9 に合うかを調べる。first は body の
// 1 行目のファイルの行。見るのはトップレベルの見出し(ATX と Setext)だけで、リスト、引用、
// コードの中は見ない。日付でない見出し、存在しない日付、同じ日付の繰り返しは違反にしない(D12)。
func logViolations(p string, body []byte, first int) []Diagnostic {
	doc := goldmark.DefaultParser().Parse(text.NewReader(body))

	var (
		ds   []Diagnostic
		prev string // 直前の YYYY-MM-DD の見出し
	)

	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Lines().Len() == 0 {
			continue
		}

		heading := headingText(h, body)
		line := first + countLines(body[:h.Lines().At(0).Start])

		switch {
		case isoDateRe.MatchString(heading):
			// 新しい日付が先(§9)。YYYY-MM-DD は文字列の順が日付の順。
			if heading > prev && prev != "" {
				ds = append(ds, Diagnostic{
					Path: p, Line: line, Code: CodeLogDateOrder,
					Message: fmt.Sprintf("date heading %q comes after the older %q", heading, prev),
				})
			}

			prev = heading
		case dateShapeRe.MatchString(heading):
			ds = append(ds, Diagnostic{
				Path: p, Line: line, Code: CodeLogDateFormat,
				Message: fmt.Sprintf("date heading %q is not YYYY-MM-DD", heading),
			})
		}
	}

	return ds
}

// headingText は見出しの本文を、読み手に見える文字で返す(D12 の「本文」)。強調やリンクの書式を外し、
// エスケープと文字参照を解く。解き方は goldmark の HTML の書き出しに任せ、その HTML を文字に戻す。
func headingText(h *ast.Heading, src []byte) string {
	var b bytes.Buffer

	w := bufio.NewWriter(&b)

	for n := h.FirstChild(); n != nil; n = nextNode(n, h) {
		switch n := n.(type) {
		case *ast.Text:
			if n.IsRaw() { // コードスパンの中身はそのまま
				gmhtml.DefaultWriter.RawWrite(w, n.Value(src))
			} else {
				gmhtml.DefaultWriter.Write(w, n.Value(src))
			}

			if n.SoftLineBreak() || n.HardLineBreak() {
				_ = w.WriteByte('\n')
			}
		case *ast.AutoLink:
			gmhtml.DefaultWriter.RawWrite(w, n.Label(src))
		}
	}

	_ = w.Flush()

	return strings.TrimSpace(html.UnescapeString(b.String()))
}

// nextNode は top の子孫を前順にたどったときの n の次で、なければ nil。深く入れ子にした
// Markdown でもスタックを使い切らないよう、再帰しない。
func nextNode(n, top ast.Node) ast.Node {
	if c := n.FirstChild(); c != nil {
		return c
	}

	return nextSkipping(n, top)
}

// nextSkipping は n の子孫を飛ばした、前順の次で、なければ nil。
func nextSkipping(n, top ast.Node) ast.Node {
	for ; n != top; n = n.Parent() {
		if s := n.NextSibling(); s != nil {
			return s
		}
	}

	return nil
}
