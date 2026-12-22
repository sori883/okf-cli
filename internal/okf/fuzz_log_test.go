package okf_test

import (
	"bufio"
	"bytes"
	"cmp"
	"html"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"

	"github.com/sori883/okf-cli/internal/okf"
)

// AppendLog の性質(決定 D70、D71)。表のテストとファズが共有する。見出しの読み方は okf check と同じ
// (D12): goldmark で読み、トップレベルの見出し(ATX と Setext)だけを見て、本文はインラインの書式を除いた文字。

// logDateRe は日付見出しの本文の形(§9)。
var logDateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// logHeadingTexts は Markdown の data のトップレベルの見出しの本文を、上から順に返す。
func logHeadingTexts(data []byte) []string {
	var hs []string
	for _, h := range topHeadings(data) {
		hs = append(hs, logHeadingText(h, data))
	}
	return hs
}

// topHeadings は data のトップレベルの見出しのノード。行のない見出し(## だけ)は除く(okf check と同じ)。
func topHeadings(data []byte) []*ast.Heading {
	doc := goldmark.DefaultParser().Parse(text.NewReader(data))
	var hs []*ast.Heading
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Lines().Len() > 0 {
			hs = append(hs, h)
		}
	}
	return hs
}

// logHeadingText は見出しの本文を、読み手に見える文字で返す。強調やリンクの書式を外し、エスケープと
// 文字参照を解く(D12)。
func logHeadingText(h *ast.Heading, src []byte) string {
	var b bytes.Buffer
	w := bufio.NewWriter(&b)
	for n := h.FirstChild(); n != nil; n = nextInline(n, h) {
		switch n := n.(type) {
		case *ast.Text:
			if n.IsRaw() {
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

// nextInline は top の子孫を前順にたどったときの n の次。再帰しない。
func nextInline(n, top ast.Node) ast.Node {
	if c := n.FirstChild(); c != nil {
		return c
	}
	for ; n != top; n = n.Parent() {
		if s := n.NextSibling(); s != nil {
			return s
		}
	}
	return nil
}

// firstDate は見出しの本文の並びのうち、最初の YYYY-MM-DD を返す。なければ ""。
func firstDate(hs []string) string {
	for _, h := range hs {
		if logDateRe.MatchString(h) {
			return h
		}
	}
	return ""
}

// diagKey は、行を除いた診断。足した行で後ろの行の番号はずれるので、行は比べない。
type diagKey struct {
	Code    okf.Code
	Message string
}

// logDiagCounts は data を log.md として 1 つだけ置いたバンドルを Read し、log.md の診断を数える。
func logDiagCounts(t *testing.T, data []byte) map[diagKey]int {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, map[string]string{"log.md": string(data)})
	b, err := okf.Read(root)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	counts := map[diagKey]int{}
	for _, d := range b.Diagnostics {
		if d.Path == "log.md" {
			counts[diagKey{d.Code, d.Message}]++
		}
	}
	return counts
}

// assertLogDiagsDoNotGrow は、足した後の log.md の診断が、足す前より増えないことを確かめる
// (設計「足した後のファイルに check の違反が増えないことを確かめてから書きます」)。
func assertLogDiagsDoNotGrow(t *testing.T, src, out []byte) {
	t.Helper()
	before, after := logDiagCounts(t, src), logDiagCounts(t, out)
	byCodeAndMessage := func(a, b diagKey) int { return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.Message, b.Message)) }
	for _, k := range slices.SortedFunc(maps.Keys(after), byCodeAndMessage) {
		if after[k] > before[k] {
			t.Errorf("diagnostic %s %q: %d after adding the entry, %d before:\n%q\n->\n%q", k.Code, k.Message, after[k], before[k], src, out)
		}
	}
}

// validLogDate は date が YYYY-MM-DD の形の、暦にある日付なら true。
func validLogDate(date string) bool {
	d, err := time.Parse(time.DateOnly, date)
	return err == nil && logDateRe.MatchString(date) && d.Format(time.DateOnly) == date
}

// validLogKind は kind が 1 語(Unicode の文字と数字、-、_ だけ)なら true。
func validLogKind(kind string) bool {
	return kind != "" && utf8.ValidString(kind) && !strings.ContainsFunc(kind, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	})
}

// validLogMessage は message が、空でなく、前後に空白とタブがなく、タブのほかの制御文字(U+0000〜U+001F、
// U+007F、U+0085)と行の区切り(U+2028、U+2029)を含まない UTF-8 なら true。
func validLogMessage(message string) bool {
	return message != "" && utf8.ValidString(message) &&
		strings.Trim(message, " \t") == message &&
		!strings.ContainsFunc(message, func(r rune) bool {
			return r != '\t' && (r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029)
		})
}

// lineBounds は data の pos を含む行の、行末(LF と、その前の CR)を除いた範囲。
func lineBounds(data []byte, pos int) (start, end int) {
	start = bytes.LastIndexByte(data[:pos], '\n') + 1
	end = len(data)
	if i := bytes.IndexByte(data[pos:], '\n'); i >= 0 {
		end = pos + i
	}
	if end > start && data[end-1] == '\r' {
		end--
	}
	return start, end
}

// todaysLastItem は out の最初の日付見出しの節(次のトップレベルの見出しまで)が、順序なしのリスト 1 つ
// だけであることを確かめ、その最後の項目の行の範囲を返す。最後の項目は 1 行の段落 1 つでなければならない。
func todaysLastItem(t *testing.T, out []byte, date string) (start, end int) {
	t.Helper()
	doc := goldmark.DefaultParser().Parse(text.NewReader(out))
	var heading ast.Node
	for n := doc.FirstChild(); n != nil && heading == nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Lines().Len() > 0 && logDateRe.MatchString(logHeadingText(h, out)) {
			heading = h
		}
	}
	if heading == nil {
		t.Fatalf("no date heading after adding the entry:\n%q", out)
	}
	var blocks []ast.Node
	for n := heading.NextSibling(); n != nil && n.Kind() != ast.KindHeading; n = n.NextSibling() {
		blocks = append(blocks, n)
	}
	list, ok := firstOf(blocks).(*ast.List)
	if len(blocks) != 1 || !ok || list.IsOrdered() {
		t.Fatalf("the section of %s is not one bullet list after adding the entry:\n%q", date, out)
	}
	item := list.LastChild()
	para := item.FirstChild()
	if item.ChildCount() != 1 || para == nil || para.Lines().Len() != 1 {
		t.Fatalf("the last item of the section of %s is not one line:\n%q", date, out)
	}
	return lineBounds(out, para.Lines().At(0).Start)
}

func firstOf(ns []ast.Node) ast.Node {
	if len(ns) == 0 {
		return nil
	}
	return ns[0]
}

// checkAppendedLog は、AppendLog(src, date, e) の成功した出力 out が D70、D71 の性質を持つことを確かめる。
//   - 断るべき入力ではない: src は BOM で始まらない UTF-8 で frontmatter のブロックを持たず、e と date は規則に合う。
//   - out は src に 1 か所の連続したバイト列を足したもの。
//   - out の最初の日付見出しの節は順序なしのリスト 1 つで、最後の項目は足したバイト列の中の
//     1 行 <* か - か +> **<Kind>**: <Message> だけ。
//   - トップレベルの見出しの本文は、src が空なら Update Log と date、src の最初の日付見出しが date なら src と同じ、
//     そうでなければ src のものに date を 1 つ足したもの。src の最初の日付見出しは date より後ではない(D71)。
//   - log.md の診断は増えない。
func checkAppendedLog(t *testing.T, src, out []byte, date string, e okf.LogEntry) {
	t.Helper()
	if bytes.HasPrefix(src, []byte("\uFEFF")) || !utf8.Valid(src) {
		t.Errorf("AppendLog succeeded on an input with a byte order mark or bytes that are not UTF-8:\n%q", src)
	}
	if _, _, ok := splitFrontmatterBlock(src); ok {
		t.Errorf("AppendLog succeeded on an input with frontmatter:\n%q", src)
	}
	if !validLogDate(date) || !validLogKind(e.Kind) || !validLogMessage(e.Message) {
		t.Errorf("AppendLog succeeded with date %q, kind %q, message %q", date, e.Kind, e.Message)
	}

	// 1 か所の連続した挿入。挿入の位置 i は [lo, hi] のどれでもよい(同じバイトが続くと決まらない)。
	n := len(out) - len(src)
	if n <= 0 {
		t.Fatalf("output is not longer than the input:\n%q\n->\n%q", src, out)
	}
	p := 0
	for p < len(src) && src[p] == out[p] {
		p++
	}
	s := 0
	for s < len(src) && src[len(src)-1-s] == out[len(out)-1-s] {
		s++
	}
	if p+s < len(src) {
		t.Fatalf("output is not the input with one inserted run of bytes:\n%q\n->\n%q", src, out)
	}
	lo, hi := len(src)-s, p

	hsrc, hout := logHeadingTexts(src), logHeadingTexts(out)
	first := firstDate(hsrc)
	switch {
	case len(src) == 0:
		// 新しいファイルは # Update Log と今日の見出し。
		if !slices.Equal(hout, []string{"Update Log", date}) {
			t.Errorf("headings of a new log = %q, want [\"Update Log\" %q]:\n%q", hout, date, out)
		}
	case first > date:
		t.Errorf("AppendLog added %s above the later date heading %s (D71):\n%q", date, first, src)
	case first == date:
		if !slices.Equal(hout, hsrc) {
			t.Errorf("headings changed from %q to %q:\n%q", hsrc, hout, out)
		}
	default:
		k := 0
		for k < len(hsrc) && k < len(hout) && hsrc[k] == hout[k] {
			k++
		}
		if len(hout) != len(hsrc)+1 || hout[k] != date || !slices.Equal(hout[k+1:], hsrc[k:]) {
			t.Errorf("headings changed from %q to %q, want one %s added:\n%q", hsrc, hout, date, out)
		}
	}
	if got := firstDate(hout); got != date {
		t.Errorf("first date heading after adding the entry = %q, want %s:\n%q", got, date, out)
	}

	start, end := todaysLastItem(t, out, date)
	line := string(out[start:end])
	body := "**" + e.Kind + "**: " + e.Message
	if line != "* "+body && line != "- "+body && line != "+ "+body {
		t.Errorf("last item of the section of %s = %q, want \"* %s\" (or - or +):\n%q", date, line, body, out)
	}
	if max(lo, end-n) > min(hi, start) {
		t.Errorf("the last item %q is not inside the inserted bytes:\n%q\n->\n%q", line, src, out)
	}

	assertLogDiagsDoNotGrow(t, src, out)
}

// logFuzzSeeds は AppendLog のファズの種(log.md の形)。
var logFuzzSeeds = []string{
	"",
	"# Update Log\n",
	"# Update Log\n\n## 2026-09-10\n* **Update**: A\n\n## 2026-09-01\n* **Creation**: B\n",
	"# Update Log\n\n## 2026-09-01\n* **Creation**: B\n",
	"# Log\n\n## 2026-09-10\n- a\n- b\n",
	"# Log\r\n\r\n## 2026-09-01\r\n* a\r\n",
	"# Log\n\n## 2026-09-10\n* a",
	"Log\n===\n\n2026-09-01\n----------\n* a\n",
	"# Log\n\n```\n## 2026-09-20\n```\n",
	"---\ntitle: Log\n---\n\n## 2026-09-10\n* a\n",
	"# Log\n\n## 2026-09-20\n* a\n\n## 2026-09-01\n* b\n",
	"# Log\n\n## 2026-09-10\nDid things.\n",
	"# Log\n\n## 2026-09-01\n* a\n\n## 2026-09-05\n* b\n",
	"\uFEFF# Log\n",
}

var (
	logFuzzDates    = []string{"2026-09-10", "2026-09-01", "2026-09-20", "2024-02-29", "2026-02-30", "soon"}
	logFuzzKinds    = []string{"Update", "Creation", "更新", "Re-check", "two words"}
	logFuzzMessages = []string{"x", "[Revenue](metrics/revenue.md) の定義を直した", "`okf` *a* b\tc", "a\nb", " x"}
)

// FuzzAppendLog は AppendLog の性質(checkAppendedLog)を確かめる。断ったときは panic しないことだけを見る。
func FuzzAppendLog(f *testing.F) {
	for i, s := range logFuzzSeeds {
		for j, date := range logFuzzDates {
			f.Add([]byte(s), date, logFuzzKinds[(i+j)%len(logFuzzKinds)], logFuzzMessages[(i+j)%len(logFuzzMessages)])
		}
	}

	f.Fuzz(func(t *testing.T, src []byte, date, kind, message string) {
		e := okf.LogEntry{Kind: kind, Message: message}
		in := slices.Clone(src)
		out, err := okf.AppendLog(in, date, e)
		if !bytes.Equal(in, src) {
			t.Fatalf("AppendLog changed its input")
		}
		if err != nil {
			return
		}
		checkAppendedLog(t, src, out, date, e)
	})
}
