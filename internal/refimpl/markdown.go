package refimpl

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var (
	fullDate   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	dateTime   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[Tt]\d{2}:\d{2}:\d{2}(\.\d+)?(?:[Zz]|([+-]\d{2}:\d{2}))$`)
	uriScheme  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]*:`)
	dateLike   = regexp.MustCompile(`^(?:[0-9]{4}[-/.][0-9]{1,2}[-/.][0-9]{1,2}|[0-9]{1,2}[-/.][0-9]{1,2}[-/.][0-9]{4}|[0-9]{2}[-/][0-9]{2}[-/][0-9]{2})$`)
	mdPipeline = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Footnote))
)

// parseBody は本文を CommonMark(GFM の表と脚注つき)として読む(§4.2)。
func parseBody(body []byte) ast.Node {
	return mdPipeline.Parser().Parse(text.NewReader(body))
}

// links は本文のリンク先(インラインと参照スタイル)を返す。
// コードの中やウィキリンクはリンクにならない(goldmark が CommonMark どおりに扱う)。
func links(body []byte) []string {
	var out []string
	_ = ast.Walk(parseBody(body), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := n.(*ast.Link); ok && entering {
			// CommonMark: destination のバックスラッシュエスケープと文字参照を解く
			d := util.UnescapePunctuations(append([]byte(nil), l.Destination...))
			d = util.ResolveNumericReferences(d)
			d = util.ResolveEntityNames(d)
			out = append(out, string(d))
		}
		return ast.WalkContinue, nil
	})
	return out
}

// inlineText は見出しなどの子の文字列をつなげる。
func inlineText(n ast.Node, src []byte) string {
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
	return strings.TrimSpace(b.String())
}

// isATX は見出しが ATX 見出し(# で始まる)か。
func isATX(h *ast.Heading, src []byte) bool {
	if h.Lines().Len() == 0 {
		return true // 中身のない ATX 見出し
	}
	start := h.Lines().At(0).Start
	lineStart := bytes.LastIndexByte(src[:start], '\n') + 1
	return strings.HasPrefix(strings.TrimLeft(string(src[lineStart:start]), " "), "#")
}

// inlineComputation は §10.3 規則 2: Computation という ATX 見出しのセクションの、
// 最初のフェンスドコードブロック。セクションは同じか上のレベルの見出しで終わる。
func inlineComputation(body []byte) (string, bool) {
	doc := parseBody(body)
	level := 0
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			if level > 0 && h.Level <= level {
				return "", false
			}
			if level == 0 && isATX(h, body) && inlineText(h, body) == "Computation" {
				level = h.Level
			}
			continue
		}
		if level == 0 {
			continue
		}
		if fc, ok := n.(*ast.FencedCodeBlock); ok {
			var b strings.Builder
			for i := 0; i < fc.Lines().Len(); i++ {
				seg := fc.Lines().At(i)
				b.Write(seg.Value(body))
			}
			return b.String(), true
		}
	}
	return "", false
}

// badLogHeadings は log.md の、日付に見えるが YYYY-MM-DD ではない見出し(§9)。
// 日付見出しかどうかを仕様は定義していないので、日付らしい見出しだけを見る。
func badLogHeadings(body []byte) []string {
	var bad []string
	prev := ""
	doc := parseBody(body)
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			txt := inlineText(h, body)
			if dateLike.MatchString(txt) && !fullDate.MatchString(txt) {
				bad = append(bad, txt)
			}
			if fullDate.MatchString(txt) {
				// 新しい日付が先(§9)。YYYY-MM-DD は文字列の順が日付の順。
				if prev != "" && txt > prev {
					bad = append(bad, txt)
				}
				prev = txt
			}
		}
	}
	return bad
}
