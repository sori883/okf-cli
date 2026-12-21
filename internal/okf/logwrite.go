package okf

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// このファイルは log.md にエントリを 1 行足す関数を置く。okf log が使う(v0.2 の設計「okf log」、決定 D70〜D72)。
// 足す場所は okf check と同じ読み方(goldmark のトップレベルのブロック。D12)で決める(plan)。決め方は単純に
// 保ち、足した結果を読み直して、エントリが今日の節のリストの最後の項目になり、ほかのブロックは位置がずれた
// ほかは前と同じで、check の診断が増えないことを確かめてから返す(confirm)。閉じていないコードブロックの
// ように、決め方と読み方がずれる形は、この確かめで断る。

// LogEntry は log.md に足す 1 行(* **<Kind>**: <Message>)。
type LogEntry struct {
	Kind    string // 太字の語。1 語(例: Update)
	Message string // Markdown として渡したまま書く。1 行
}

// line は、箇条書きの記号の後ろに書くエントリの本文。
func (e LogEntry) line() string { return "**" + e.Kind + "**: " + e.Message }

// check は e が書けるエントリかを確かめる(D70)。Kind は 1 語(Unicode の文字と数字、-、_)。Message は空でない
// 1 行で、前後に空白とタブがなく、タブのほかの制御文字を含まない。合わなければ ErrInvalidValue。
func (e LogEntry) check() error {
	kind := func(why string) error { return fmt.Errorf("kind: %w: %s", ErrInvalidValue, why) }
	message := func(why string) error { return fmt.Errorf("message: %w: %s", ErrInvalidValue, why) }

	switch {
	case e.Kind == "":
		return kind("the kind is empty; give one word, such as Update or Creation")
	case strings.ContainsFunc(e.Kind, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' }):
		// UTF-8 でないバイトは U+FFFD と読むので、ここで断る。
		return kind(fmt.Sprintf("%q is not one word; write one word of letters, digits, - and _, such as Update or Creation", e.Kind))
	case !utf8.ValidString(e.Message):
		return message("the message is not valid UTF-8 text; type it again or save it as UTF-8, then run again")
	case e.Message == "":
		return message("the message is empty; give the text of the entry")
	case strings.ContainsAny(e.Message, "\n\r\u0085\u2028\u2029"):
		return message("the message has a line break; an entry is one line, so write the message on one line")
	}

	// ASCII でない制御文字(U+0080〜U+009F)も断る。
	if i := strings.IndexFunc(e.Message, func(r rune) bool { return unicode.IsControl(r) && r != '\t' }); i >= 0 {
		r, _ := utf8.DecodeRuneInString(e.Message[i:])

		return message(fmt.Sprintf("the message has an invisible control character (%U); remove it, then run again", r))
	}

	if strings.Trim(e.Message, " \t") != e.Message {
		return message("the message starts or ends with a space or a tab; remove it, then run again")
	}

	return nil
}

// checkLogDate は date が暦にある YYYY-MM-DD かを確かめる。
func checkLogDate(date string) error {
	if d, err := time.Parse(time.DateOnly, date); err != nil || !isoDateRe.MatchString(date) || d.Format(time.DateOnly) != date {
		return fmt.Errorf("date: %w: %q is not a calendar date written as YYYY-MM-DD", ErrInvalidValue, date)
	}

	return nil
}

// AppendLog は log.md のバイト列 src(空ならファイルがない)の、日付 date(YYYY-MM-DD)の節に e を足した
// 結果を返す(決定 D70、D71)。ファイルは読み書きしない。足すのは 1 か所の連続したバイト列だけで、
// ほかのバイトは変えない。確かめられない形なら ErrLogNotEditable、e か date が規則に合わなければ ErrInvalidValue。
func AppendLog(src []byte, date string, e LogEntry) ([]byte, error) {
	if err := checkLogDate(date); err != nil {
		return nil, err
	}

	if err := e.check(); err != nil {
		return nil, err
	}

	switch {
	case bytes.HasPrefix(src, []byte("\uFEFF")):
		return nil, notLogEditable(byteOrderMark.text().advice)
	case !utf8.Valid(src):
		return nil, notLogEditable(notUTF8.text().advice)
	}

	if _, ok := findBlock(src); ok {
		return nil, notLogEditable(`it starts with a block of lines between two "---" lines (frontmatter), which log.md cannot have; remove that block in an editor, then run again`)
	}

	o := outlineLog(src)

	p, err := o.plan(date, e)
	if err != nil {
		return nil, err
	}

	// 足すエントリ(「* 」の後ろが本文)は、後ろにある 2 桁以上字下げした行を、空行を挟んでも自分の続きとして読む。
	// 後ろの行は、今日の節の後ろか最初の日付見出しで、どちらもトップレベルのブロックの始まりなので、続きに
	// なればその見出しが消える。確かめ(confirm)でも断るが、理由を言えるので先に断る。
	if n := o.indentedLine(p.at); n > 0 {
		return nil, notLogEditable(fmt.Sprintf("line %d starts with spaces or a tab, and okf adds the entry right above it, so the line would be read as part of the entry; remove the spaces or the tab at the start of line %d, then run again, or add the entry by hand", n, n))
	}

	out := slices.Concat(src[:p.at], []byte(p.text), src[p.at:])

	if pos, ok := p.confirm(o, outlineLog(out), date, e); !ok {
		return nil, notLogEditable(fmt.Sprintf("okf could not confirm that adding the entry leaves the rest of the file as it is: the text from line %d would be read differently with the entry added, for example because a code block (```) or an HTML comment (<!--) that starts there is never closed; close it or fix that part in an editor, then run again, or add the entry by hand", o.line(pos)))
	}

	return out, nil
}

// notLogEditable は、log.md に足せない理由 why を持つ ErrLogNotEditable を返す。
func notLogEditable(why string) error { return fmt.Errorf("%w: %s", ErrLogNotEditable, why) }

// laterDateError は、最初の日付見出しが今日より後であることを表す(D71)。ErrLogNotEditable を包む。
type laterDateError struct {
	first, today string
	line         int    // first の見出しの行
	zone         string // today を数えたタイムゾーンの説明。WriteLog が書く。"" なら言わない
}

func (e *laterDateError) Error() string {
	today := e.today
	if e.zone != "" {
		today += " " + e.zone
	}

	return fmt.Sprintf("%v: the newest date heading, %s on line %d, is later than today, %s; the newest date comes first, so today's entry cannot go above it; if that date is a mistake, fix the heading in an editor, then run again",
		ErrLogNotEditable, e.first, e.line, today)
}

func (*laterDateError) Unwrap() error { return ErrLogNotEditable }

// logOutline は log.md を okf check と同じく読んだもの(D12)。blocks はトップレベルのブロック。
type logOutline struct {
	src    []byte
	blocks []ast.Node
}

func outlineLog(src []byte) logOutline {
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	o := logOutline{src: src}

	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		o.blocks = append(o.blocks, n)
	}

	return o
}

// firstDate は最初の日付見出し(本文が YYYY-MM-DD のトップレベルの見出し。logViolations と同じ見方)の、
// blocks での位置とノードと本文を返す。なければ -1。
func (o logOutline) firstDate() (int, *ast.Heading, string) {
	for i, n := range o.blocks {
		if h, ok := n.(*ast.Heading); ok && h.Lines().Len() > 0 {
			if t := headingText(h, o.src); isoDateRe.MatchString(t) {
				return i, h, t
			}
		}
	}

	return -1, nil, ""
}

// sectionEnd は blocks[i] の見出しの節の終わり。節は次のトップレベルの見出し(深さも本文の有無も問わない)の
// 手前までで、その見出しの blocks での位置を返す。なければ len(blocks)。
func (o logOutline) sectionEnd(i int) int {
	for j := i + 1; j < len(o.blocks); j++ {
		if o.blocks[j].Kind() == ast.KindHeading {
			return j
		}
	}

	return len(o.blocks)
}

// offset は blocks[i] の最初の行の始まりのバイト位置。i が len(blocks) ならファイルの終わり。
func (o logOutline) offset(i int) int {
	if i == len(o.blocks) {
		return len(o.src)
	}

	return lineStart(o.src, o.blocks[i].Pos())
}

// line はバイト位置 pos の行(1 始まり)。
func (o logOutline) line(pos int) int { return 1 + countLines(o.src[:within(o.src, pos)]) }

// lineStart は src のバイト位置 pos を含む行の始まり。
func lineStart(src []byte, pos int) int {
	return bytes.LastIndexByte(src[:within(src, pos)], '\n') + 1
}

// indentedLine は、src のバイト位置 at(行の始まりか、ファイルの終わり)から後ろで、最初の空行でない行が
// 2 桁以上字下げされていれば、その行(1 始まり)を返す。なければ 0。
func (o logOutline) indentedLine(at int) int {
	for start := at; start < len(o.src); {
		end := len(o.src)
		if i := bytes.IndexByte(o.src[start:], '\n'); i >= 0 {
			end = start + i + 1
		}

		if line := o.src[start:end]; !util.IsBlank(line) {
			if w, _ := util.IndentWidth(line, 0); w >= 2 {
				return o.line(start)
			}

			return 0
		}

		start = end
	}

	return 0
}

// within は pos を src の範囲 [0, len(src)] に収める。goldmark のノードの位置(Pos)は、タブの字下げを仮想の
// 空白として数えるので、行の外やファイルの外を指すことがある。
func within(src []byte, pos int) int { return min(max(pos, 0), len(src)) }

// contentEnd は b の最後の空行でない行の終わり(行末の後ろ。行末のない最後の行なら len(b))。空行だけなら 0。
// 空行の見方は goldmark と同じ(空白、タブ、CR などだけの行)。
func contentEnd(b []byte) int {
	for end := len(b); end > 0; {
		start := bytes.LastIndexByte(b[:end-1], '\n') + 1
		if !util.IsBlank(b[start:end]) {
			return end
		}

		end = start
	}

	return 0
}

// lineEnding は足す行の改行(D50)。ファイルの最初の行が CRLF で終わるなら CRLF、ほかは LF。
func lineEnding(src []byte) string {
	if i := bytes.IndexByte(src, '\n'); i > 0 && src[i-1] == '\r' {
		return "\r\n"
	}

	return "\n"
}

// logPlan は log.md に今日のエントリを足す 1 か所の挿入(D70)。足した後のファイルは src[:at] + text + src[at:]。
// ほかは、読み直して確かめる(confirm)ための期待。足した後のトップレベルのブロックは、src のブロックの
// index 番目の前に added の種類のブロックを入れたもので、today 番目が今日の日付見出し。grown が 0 以上なら、
// src の grown 番目のブロック(今日の節のリスト)に項目が 1 つ増える。足したエントリの行は marker で始まる。
type logPlan struct {
	at     int
	text   string
	index  int
	added  []ast.NodeKind
	today  int
	grown  int
	marker byte
}

// plan は date の e を足す場所を決める(設計「今の log.md の形ごとの書き方」、D70、D71)。
func (o logOutline) plan(date string, e LogEntry) (logPlan, error) {
	eol := lineEnding(o.src)
	item := func(marker byte) string { return string(marker) + " " + e.line() + eol }
	section := []ast.NodeKind{ast.KindHeading, ast.KindList}

	if len(o.src) == 0 {
		return logPlan{
			text:  "# Update Log" + eol + eol + "## " + date + eol + item('*'),
			added: append([]ast.NodeKind{ast.KindHeading}, section...), today: 1, grown: -1, marker: '*',
		}, nil
	}

	j, h, first := o.firstDate()

	switch {
	case j < 0:
		// ファイルを改行で終え、空行で終わっていなければ空行を足して、最後に今日の節を足す。
		n := len(o.blocks)

		return logPlan{
			at: len(o.src), text: o.closing(eol) + "## " + date + eol + item('*'),
			index: n, added: section, today: n, grown: -1, marker: '*',
		}, nil
	case first > date:
		return logPlan{}, &laterDateError{first: first, today: date, line: o.line(h.Pos())}
	case first < date:
		// 最初の日付見出しの行の始まりに、同じ深さの ATX の見出し、エントリ、空行を足す。
		marker := o.bulletMarker(j)

		return logPlan{
			at: o.offset(j), text: strings.Repeat("#", h.Level) + " " + date + eol + item(marker) + eol,
			index: j, added: section, today: j, grown: -1, marker: marker,
		}, nil
	}

	// 今日の節が空なら見出しの、リスト 1 つならその最後の行の、次の行に足す。
	end := o.sectionEnd(j)
	at := contentEnd(o.src[:o.offset(end)])
	p := logPlan{at: at, today: j, grown: -1, marker: '*'}

	sec := o.blocks[j+1 : end]
	l, list := bulletList(firstOf(sec))

	switch {
	case len(sec) == 0:
		p.index, p.added = j+1, []ast.NodeKind{ast.KindList}
	case len(sec) == 1 && list:
		p.grown, p.marker = j+1, l.Marker
	default:
		return logPlan{}, o.notOneList(h, date, sec)
	}

	p.text = item(p.marker)
	if o.src[at-1] != '\n' { // 見出しの行は空行でないので at > 0
		p.text = eol + p.text
	}

	return p, nil
}

// bulletList は n が順序なしのリストなら、そのリストを返す。
func bulletList(n ast.Node) (*ast.List, bool) {
	l, ok := n.(*ast.List)

	return l, ok && !l.IsOrdered()
}

// firstOf は ns の最初のノード。空なら nil。
func firstOf(ns []ast.Node) ast.Node {
	if len(ns) == 0 {
		return nil
	}

	return ns[0]
}

// closing は、ファイルの最後に今日の節を足す前に置くもの。最後の行を改行で終え、空行で終わっていなければ
// 空行を足す。
func (o logOutline) closing(eol string) string {
	s := ""
	if !bytes.HasSuffix(o.src, []byte("\n")) {
		s = eol
	}

	if contentEnd(o.src) == len(o.src) {
		s += eol
	}

	return s
}

// bulletMarker は blocks[j] の見出しの節にある、最初の順序なしのリストの記号。なければ *。
func (o logOutline) bulletMarker(j int) byte {
	for _, n := range o.blocks[j+1 : o.sectionEnd(j)] {
		if l, ok := bulletList(n); ok {
			return l.Marker
		}
	}

	return '*'
}

// notOneList は、今日の見出し h の節 sec が空でも順序なしのリスト 1 つでもないときの ErrLogNotEditable。
// 妨げの最初のブロックの行と、それが何かを言う。
func (o logOutline) notOneList(h *ast.Heading, date string, sec []ast.Node) error {
	in, what := sec[0], blockName(sec[0])
	next := "move it under another heading or remove it, then run again, or add the entry by hand"

	// 最初がリストなら、妨げはその次。
	if l, ok := bulletList(sec[0]); ok {
		in, what = sec[1], blockName(sec[1])

		if l2, ok := bulletList(sec[1]); ok && l2.Marker != l.Marker {
			what = fmt.Sprintf(`a second list, because its items start with "%c", not "%c"`, l2.Marker, l.Marker)
			next = fmt.Sprintf(`start every item of today's section with "%c", then run again`, l.Marker)
		}
	}

	return notLogEditable(fmt.Sprintf("the section under today's heading, %s on line %d, can hold only one bulleted list (lines starting with *, - or +), but line %d has %s; %s",
		date, o.line(h.Pos()), o.line(in.Pos()), what, next))
}

// blockName は、今日の節に置けないブロック n を、仕様や Markdown を知らない人に分かる言葉で言う。
func blockName(n ast.Node) string {
	switch n := n.(type) {
	case *ast.List:
		if n.IsOrdered() {
			return "a numbered list"
		}

		return "a second list"
	case *ast.Paragraph, *ast.TextBlock:
		return "a paragraph of text"
	case *ast.FencedCodeBlock:
		return "a code block (``` or ~~~)"
	case *ast.CodeBlock:
		return "a code block (a line indented by four spaces or a tab)"
	case *ast.Blockquote:
		return "a quote (a line starting with >)"
	case *ast.ThematicBreak:
		return "a horizontal line (---, *** or ___)"
	case *ast.HTMLBlock:
		return "HTML or an HTML comment"
	case *ast.LinkReferenceDefinition:
		return "a link definition ([name]: address)"
	default:
		return "text that is not a list item"
	}
}

// confirm は、足した後のファイル n が p のとおりかを確かめる。違えば ok は false で、pos は違いの近くの src の
// バイト位置。確かめることは次のとおり。
//   - frontmatter のブロックができていない。
//   - src のトップレベルのブロックは、位置が足したバイト数だけずれたほかは同じ木のまま(grown のリストは
//     項目が 1 つ増えるだけ)で、index 番目の前に added のブロックが入っている。
//   - 最初の日付見出しが today 番目の date で、その節は marker の順序なしのリスト 1 つ。最後の項目は 1 行の
//     段落 1 つで、その行は足したバイト列の中の marker + " " + e.line()。
//   - check の診断(日付見出しの違反)が増えていない。
func (p logPlan) confirm(o, n logOutline, date string, e LogEntry) (pos int, ok bool) {
	if _, ok := findBlock(n.src); ok {
		return p.at, false
	}

	move := func(pos int) int {
		if pos >= p.at {
			return pos + len(p.text)
		}

		return pos
	}

	for k, b := range o.blocks {
		after := k
		if k >= p.index {
			after += len(p.added)
		}

		same := after < len(n.blocks)

		switch {
		case !same:
		case k == p.grown:
			same = grownList(b, o.src, n.blocks[after], n.src)
		default:
			same = slices.EqualFunc(shape(b, o.src, move), shape(n.blocks[after], n.src, nil), sameShape)
		}

		if !same {
			return b.Pos(), false
		}
	}

	if len(n.blocks) != len(o.blocks)+len(p.added) {
		return p.at, false
	}

	for i, kind := range p.added {
		if n.blocks[p.index+i].Kind() != kind {
			return p.at, false
		}
	}

	j, _, d := n.firstDate()

	return p.at, j == p.today && d == date && p.lastItem(n, e) && !moreLogViolations(o.src, n.src)
}

// grownList は、足した後のリスト b が、足す前のリスト a の項目を同じ位置に同じ形で持ち、その後ろに項目を
// 1 つだけ足したものなら true。足す場所は a の後ろなので、a の項目の位置はずれない。
func grownList(a ast.Node, asrc []byte, b ast.Node, bsrc []byte) bool {
	if b.Kind() != ast.KindList || b.ChildCount() != a.ChildCount()+1 {
		return false
	}

	for x, y := a.FirstChild(), b.FirstChild(); x != nil; x, y = x.NextSibling(), y.NextSibling() {
		if !slices.EqualFunc(shape(x, asrc, nil), shape(y, bsrc, nil), sameShape) {
			return false
		}
	}

	return true
}

// lastItem は、n の today 番目の見出しの節が p.marker の順序なしのリスト 1 つで、その最後の項目が 1 行の
// 段落 1 つで、その行が足したバイト列の中の p.marker + " " + e.line() なら true。
func (p logPlan) lastItem(n logOutline, e LogEntry) bool {
	if n.sectionEnd(p.today) != p.today+2 {
		return false
	}

	l, ok := n.blocks[p.today+1].(*ast.List)
	if !ok || l.IsOrdered() || l.Marker != p.marker {
		return false
	}

	item := l.LastChild()
	if item.ChildCount() != 1 || item.FirstChild().Lines().Len() != 1 {
		return false
	}

	start := lineStart(n.src, item.FirstChild().Lines().At(0).Start)

	end := len(n.src)
	if i := bytes.IndexByte(n.src[start:], '\n'); i >= 0 {
		end = start + i
	}

	line := bytes.TrimSuffix(n.src[start:end], []byte("\r"))

	return string(line) == string(p.marker)+" "+e.line() && start >= p.at && end <= p.at+len(p.text)
}

// moreLogViolations は、after の log.md の日付見出しの違反(Code と Message の組。行は足した行でずれるので
// 比べない)が、before より増えていれば true。
func moreLogViolations(before, after []byte) bool {
	type key struct {
		code Code
		msg  string
	}

	count := map[key]int{}
	for _, d := range logViolations("", before, 1) {
		count[key{d.Code, d.Message}]++
	}

	for _, d := range logViolations("", after, 1) {
		k := key{d.Code, d.Message}
		if count[k] == 0 {
			return true
		}

		count[k]--
	}

	return false
}

// nodeShape は、ブロックの木を比べるときの 1 つのブロック。行の範囲は足した後のファイルでの位置で、行末
// (LF、CR)を除く。ファイルの最後の行に改行を足しても、同じ行は同じ形になるように。ノードの位置(Pos)は
// 比べない。goldmark はタブの字下げを仮想の空白として数えるので、Pos は行の外を指すことがあり、ファイルの
// 最後の行に改行があるかでも変わる。ブロックの境目が動けば、子の数か行の範囲が変わる。
type nodeShape struct {
	kind     ast.NodeKind
	children int
	lines    [][2]int
	info     string // フェンスのコードブロックの情報文字列。行の範囲に入らないので、別に比べる
}

func sameShape(a, b nodeShape) bool {
	return a.kind == b.kind && a.children == b.children && a.info == b.info && slices.Equal(a.lines, b.lines)
}

// shape は top の木のブロック(インラインは除く)を前順に並べる。move は src の位置を足した後の位置に写す
// (nil なら写さない)。行の範囲は、始まりがずれるときだけ、終わりも同じだけずらす。
func shape(top ast.Node, src []byte, move func(int) int) []nodeShape {
	if move == nil {
		move = func(pos int) int { return pos }
	}

	var out []nodeShape

	for n := top; n != nil; n = nextBlock(n, top) {
		s := nodeShape{kind: n.Kind()}

		if f, ok := n.(*ast.FencedCodeBlock); ok && f.Info != nil {
			s.info = string(f.Info.Value(src))
		}

		for c := n.FirstChild(); c != nil && c.Type() == ast.TypeBlock; c = c.NextSibling() {
			s.children++
		}

		for i := range n.Lines().Len() {
			seg := n.Lines().At(i)

			stop := seg.Stop
			for stop > seg.Start && (src[stop-1] == '\n' || src[stop-1] == '\r') {
				stop--
			}

			d := move(seg.Start) - seg.Start
			s.lines = append(s.lines, [2]int{seg.Start + d, stop + d})
		}

		out = append(out, s)
	}

	return out
}

// nextBlock は top の木のブロックを前順にたどったときの n の次で、なければ nil。インラインの子には入らない。
// 深く入れ子にした Markdown でもスタックを使い切らないよう、再帰しない。
func nextBlock(n, top ast.Node) ast.Node {
	if c := n.FirstChild(); c != nil && c.Type() == ast.TypeBlock {
		return c
	}

	return nextSkipping(n, top)
}

// WriteLog は root のバンドルのディレクトリ dir(バンドル相対。"" はバンドルルート)の log.md に、now を
// バンドルのタイムゾーン(ルートの index.md の x-okfcli-timezone。なければ UTC)で見た日付の節として e を
// 足す(決定 D70〜D72)。書いたファイルのバンドル相対パスを返す。log.md がなければ作る。ディレクトリは作らない。
func WriteLog(root, dir string, e LogEntry, now time.Time) (string, error) {
	if err := e.check(); err != nil {
		return "", err
	}

	r, err := openRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close()

	p, err := logPath(r, dir)
	if err != nil {
		return "", err
	}

	loc, set, err := bundleZone(r)
	if err != nil {
		return "", err
	}

	src, exists, err := readRegular(r, p)
	if err != nil {
		return "", err
	}

	out, err := AppendLog(src, now.In(loc).Format(time.DateOnly), e)
	if le, ok := errors.AsType[*laterDateError](err); ok {
		// 西のタイムゾーンに変えた直後にも起きるので、今日を数えたタイムゾーンを言う(設計「ログの日付のタイムゾーン」)。
		le.zone = "in UTC (index.md sets no " + timezoneKey + ")"
		if set {
			le.zone = "in " + loc.String() + ", the time zone that " + timezoneKey + " in index.md sets"
		}
	}

	if err != nil {
		return "", fmt.Errorf("%s: %w", p, err)
	}

	if err := writeFile(r, p, out, !exists); err != nil {
		return "", err
	}

	return p, nil
}

// logPath は okf log の dir(バンドル相対のディレクトリ。"" はルート)を確かめ、書く log.md のバンドル相対パスを
// 返す。dir は今あるディレクトリだけで、形は okf new の ID と同じ規則(D51)、末尾の / は 1 つまで。"." も断る
// (ルートは dir を省いて表す)。シンボリックリンクはたどらない(D01)。どれも ErrInvalidValue。
func logPath(r *os.Root, dir string) (string, error) {
	if dir == "" {
		return "log.md", nil
	}

	invalid := func(why string) error { return fmt.Errorf("%s: %w: %s", dir, ErrInvalidValue, why) }
	d := strings.TrimSuffix(dir, "/")

	switch {
	case d == ".":
		return "", invalid(`"." is the bundle root; to write the log.md of the bundle root, leave out the directory`)
	case d == "" || strings.HasPrefix(d, "/"):
		return "", invalid(`the directory starts with "/"; write it from the bundle root without the leading "/", such as metrics`)
	case strings.Contains(d, `\`):
		return "", invalid(`the directory contains "\"; separate directories with "/", such as metrics/sales`)
	}

	for seg := range strings.SplitSeq(d, "/") {
		switch {
		case seg == "":
			return "", invalid(`the directory has an empty part ("//"); separate directories with one "/", such as metrics/sales`)
		case seg == "." || seg == "..":
			return "", invalid(fmt.Sprintf(`the directory has a %q part; write the directory from the bundle root, such as metrics`, seg))
		case strings.HasPrefix(seg, "."):
			return "", invalid(`names that start with "." are not part of the bundle, so okf does not write a log there; give a directory of the bundle`)
		}
	}

	p := ""
	for seg := range strings.SplitSeq(d, "/") {
		p = path.Join(p, seg)
		fi, err := r.Lstat(p)

		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "", invalid(fmt.Sprintf("there is no directory %s in the bundle, and okf log does not make directories; check the name, or make the directory first", p))
		case err != nil:
			return "", pathError(p, err)
		case fi.Mode()&fs.ModeSymlink != 0:
			return "", invalid(p + " is a symbolic link, which okf does not follow; give a directory of the bundle itself")
		case !fi.IsDir():
			return "", invalid(p + " is a file, not a directory; give the directory that holds the log")
		}

		if err := checkEntryName(r, p); err != nil {
			return "", err
		}
	}

	return path.Join(d, "log.md"), nil
}
