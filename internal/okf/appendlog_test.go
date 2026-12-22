package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// AppendLog(決定 D70、D71。v0.2 の設計「今の log.md の形ごとの書き方」)。出力はバイト列で比べ、
// 成功したものは checkAppendedLog で性質(1 か所の挿入、今日の節がリスト 1 つ、check の診断が増えない)も確かめる。

// logDate は表のテストの今日。
const logDate = "2026-09-10"

// logX は表のテストで足すエントリ。
var logX = okf.LogEntry{Kind: "Update", Message: "x"}

// entryX は logX の行(LF)。
const entryX = "* **Update**: x\n"

// appendLogCase は、src に logDate の logX を足すと want になるケース。
type appendLogCase struct {
	name, src, want string
}

// assertAppendLog は AppendLog(src, date, e) が want を返し、入力を変えず、checkAppendedLog の性質を持つことを確かめる。
func assertAppendLog(t *testing.T, src, date string, e okf.LogEntry, want string) {
	t.Helper()
	in := []byte(src)
	got, err := okf.AppendLog(in, date, e)
	if string(in) != src {
		t.Errorf("AppendLog changed its input to %q", in)
	}
	if err != nil {
		t.Fatalf("AppendLog(%q, %s, %+v): %v", src, date, e, err)
	}
	if string(got) != want {
		t.Fatalf("AppendLog(%q, %s, %+v) =\n%q\nwant\n%q", src, date, e, got, want)
	}
	checkAppendedLog(t, []byte(src), got, date, e)
}

func runAppendLogCases(t *testing.T, cases []appendLogCase) {
	t.Helper()
	t.Parallel()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertAppendLog(t, tc.src, logDate, logX, tc.want)
		})
	}
}

// log.md がない(空のバイト列): # Update Log、今日の日付の見出し、エントリの順で作る。
func TestAppendLogNewFile(t *testing.T) {
	t.Parallel()
	const want = "# Update Log\n\n## 2026-09-10\n" + entryX
	for name, src := range map[string][]byte{"empty": {}, "nil": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := okf.AppendLog(src, logDate, logX)
			if err != nil || string(got) != want {
				t.Errorf("AppendLog(%q) = %q, %v; want %q", src, got, err, want)
			}
		})
	}
	// 設計の例。
	assertAppendLog(t, "", "2026-09-10", okf.LogEntry{Kind: "Update", Message: "Revenue の定義に返金の扱いを足した"},
		"# Update Log\n\n## 2026-09-10\n* **Update**: Revenue の定義に返金の扱いを足した\n")
}

// 最初の日付の見出しが今日: その節のリストの最後の項目として、リストの最後の行の次の行に足す。
// リストの記号(*、-、+)は今のリストに合わせる。節に何もなければ見出しの次の行に足す。
// 節は次のトップレベルの見出し(深さは問わない)かファイルの終わりまで。
func TestAppendLogToday(t *testing.T) {
	runAppendLogCases(t, []appendLogCase{
		{
			name: "design example",
			src:  "# Update Log\n\n## 2026-09-10\n* **Update**: A\n\n## 2026-09-01\n* **Creation**: B\n",
			want: "# Update Log\n\n## 2026-09-10\n* **Update**: A\n" + entryX + "\n## 2026-09-01\n* **Creation**: B\n",
		},
		{name: "several items", src: "# Log\n\n## 2026-09-10\n* a\n* b\n* c\n", want: "# Log\n\n## 2026-09-10\n* a\n* b\n* c\n" + entryX},
		{name: "dash list", src: "# Log\n\n## 2026-09-10\n- a\n- b\n", want: "# Log\n\n## 2026-09-10\n- a\n- b\n- **Update**: x\n"},
		{name: "plus list", src: "# Log\n\n## 2026-09-10\n+ a\n", want: "# Log\n\n## 2026-09-10\n+ a\n+ **Update**: x\n"},
		{name: "list at the end without a final newline", src: "# Log\n\n## 2026-09-10\n* a", want: "# Log\n\n## 2026-09-10\n* a\n" + entryX},
		{name: "blank lines after the list at the end", src: "# Log\n\n## 2026-09-10\n* a\n\n\n", want: "# Log\n\n## 2026-09-10\n* a\n" + entryX + "\n\n"},
		{name: "loose list", src: "# Log\n\n## 2026-09-10\n* a\n\n* b\n", want: "# Log\n\n## 2026-09-10\n* a\n\n* b\n" + entryX},
		{name: "item with a continuation line", src: "# Log\n\n## 2026-09-10\n* a\n  more about a\n", want: "# Log\n\n## 2026-09-10\n* a\n  more about a\n" + entryX},
		{name: "nested list", src: "# Log\n\n## 2026-09-10\n* a\n  - b\n", want: "# Log\n\n## 2026-09-10\n* a\n  - b\n" + entryX},
		// 節に何もない。
		{name: "empty section before an older one", src: "# Log\n\n## 2026-09-10\n\n## 2026-09-01\n* a\n", want: "# Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n"},
		{name: "heading directly followed by an older one", src: "# Log\n\n## 2026-09-10\n## 2026-09-01\n* a\n", want: "# Log\n\n## 2026-09-10\n" + entryX + "## 2026-09-01\n* a\n"},
		{name: "heading at the end", src: "# Log\n\n## 2026-09-10\n", want: "# Log\n\n## 2026-09-10\n" + entryX},
		{name: "heading at the end without a final newline", src: "# Log\n\n## 2026-09-10", want: "# Log\n\n## 2026-09-10\n" + entryX},
		// 見出しの見つけ方は okf check と同じ(D12)。
		{name: "Setext heading", src: "Log\n===\n\n2026-09-10\n----------\n* a\n", want: "Log\n===\n\n2026-09-10\n----------\n* a\n" + entryX},
		{name: "emphasized date", src: "# Log\n\n## *2026-09-10*\n* a\n", want: "# Log\n\n## *2026-09-10*\n* a\n" + entryX},
		// 見るのは最初の日付の見出しだけ。同じ日付の 2 つ目には足さない。
		{
			name: "same date twice",
			src:  "# Log\n\n## 2026-09-10\n* a\n\n## 2026-09-10\n* b\n",
			want: "# Log\n\n## 2026-09-10\n* a\n" + entryX + "\n## 2026-09-10\n* b\n",
		},
		// 節を閉じるのは、深さを問わない次のトップレベルの見出し。
		{
			name: "section closed by a shallower heading",
			src:  "## 2026-09-10\n* a\n\n# Archive\n\n## 2026-08-01\n* b\n",
			want: "## 2026-09-10\n* a\n" + entryX + "\n# Archive\n\n## 2026-08-01\n* b\n",
		},
		// D50: 足す行の改行は、ファイルの最初の行の改行に合わせる。
		{name: "CRLF", src: "# Log\r\n\r\n## 2026-09-10\r\n* a\r\n", want: "# Log\r\n\r\n## 2026-09-10\r\n* a\r\n* **Update**: x\r\n"},
		{name: "CRLF without a final newline", src: "# Log\r\n\r\n## 2026-09-10\r\n* a", want: "# Log\r\n\r\n## 2026-09-10\r\n* a\r\n* **Update**: x\r\n"},
		{name: "first line ends in LF", src: "# Log\n\r\n## 2026-09-10\r\n* a\r\n", want: "# Log\n\r\n## 2026-09-10\r\n* a\r\n" + entryX},
	})
}

// 最初の日付の見出しが今日より前: その見出しの行の始まりに、今日の節(見出し、エントリ、空行)を足す。
// 見出しの深さはその見出しに合わせ(Setext なら同じ深さの ATX)、記号はその節のリストの記号(なければ *)。
func TestAppendLogNewDay(t *testing.T) {
	runAppendLogCases(t, []appendLogCase{
		{
			name: "design example",
			src:  "# Update Log\n\n## 2026-09-01\n* **Creation**: Revenue を作った\n",
			want: "# Update Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* **Creation**: Revenue を作った\n",
		},
		{name: "dash list", src: "# Log\n\n## 2026-09-01\n- a\n", want: "# Log\n\n## 2026-09-10\n- **Update**: x\n\n## 2026-09-01\n- a\n"},
		{name: "plus list", src: "# Log\n\n## 2026-09-01\n+ a\n", want: "# Log\n\n## 2026-09-10\n+ **Update**: x\n\n## 2026-09-01\n+ a\n"},
		// 記号を取るのは最初の日付の節のリストだけ。
		{
			name: "first date section without a list",
			src:  "# Log\n\n## 2026-09-01\n\n## 2026-08-01\n- a\n",
			want: "# Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n\n## 2026-08-01\n- a\n",
		},
		// 前の日の節の形は問わない(断るのは今日の節の形だけ)。
		{
			name: "first date section with a paragraph",
			src:  "# Log\n\n## 2026-09-01\nCreated the bundle.\n",
			want: "# Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\nCreated the bundle.\n",
		},
		{name: "level 3", src: "# Log\n\n### 2026-09-01\n* a\n", want: "# Log\n\n### 2026-09-10\n" + entryX + "\n### 2026-09-01\n* a\n"},
		{name: "level 1", src: "# 2026-09-01\n* a\n", want: "# 2026-09-10\n" + entryX + "\n# 2026-09-01\n* a\n"},
		{name: "Setext level 2", src: "Log\n===\n\n2026-09-01\n----------\n* a\n", want: "Log\n===\n\n## 2026-09-10\n" + entryX + "\n2026-09-01\n----------\n* a\n"},
		{name: "Setext level 1", src: "2026-09-01\n==========\n* a\n", want: "# 2026-09-10\n" + entryX + "\n2026-09-01\n==========\n* a\n"},
		{name: "closing sequence", src: "# Log\n\n## 2026-09-01 ##\n* a\n", want: "# Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01 ##\n* a\n"},
		// 最初の日付の見出しより前のバイトはそのまま。
		{
			name: "text before the first heading",
			src:  "Notes about this log.\n\n## 2026-09-01\n* a\n",
			want: "Notes about this log.\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n",
		},
		{
			name: "paragraph directly before the heading",
			src:  "# Log\nIntro.\n## 2026-09-01\n* a\n",
			want: "# Log\nIntro.\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n",
		},
		{
			name: "heading that is not a date comes first",
			src:  "# Log\n\n## Notes\nSee README.\n\n## 2026-09-01\n* a\n",
			want: "# Log\n\n## Notes\nSee README.\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n",
		},
		// YYYY-MM-DD でない日付の見出しは日付の見出しではない(違反のまま残る)。
		{
			name: "date heading that is not YYYY-MM-DD comes first",
			src:  "# Log\n\n## 2026/09/20\n* a\n\n## 2026-09-01\n* b\n",
			want: "# Log\n\n## 2026/09/20\n* a\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* b\n",
		},
		// コード、リスト、引用の中の見出しは見出しではない(D12)。
		{
			name: "later date in a code block",
			src:  "# Log\n\n```\n## 2026-09-20\n```\n\n## 2026-09-01\n* a\n",
			want: "# Log\n\n```\n## 2026-09-20\n```\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n",
		},
		{
			name: "later date in a list",
			src:  "# Log\n\n- ## 2026-09-20\n\n## 2026-09-01\n* a\n",
			want: "# Log\n\n- ## 2026-09-20\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n",
		},
		{
			name: "later date in a block quote",
			src:  "# Log\n\n> ## 2026-09-20\n\n## 2026-09-01\n* a\n",
			want: "# Log\n\n> ## 2026-09-20\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n",
		},
		// 見るのは最初の日付の見出しだけ。後ろの日付の順の違反は残る。
		{
			name: "later date further down",
			src:  "# Log\n\n## 2026-09-01\n* a\n\n## 2026-09-20\n* b\n",
			want: "# Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n\n## 2026-09-20\n* b\n",
		},
		{name: "CRLF", src: "# Log\r\n\r\n## 2026-09-01\r\n* a\r\n", want: "# Log\r\n\r\n## 2026-09-10\r\n* **Update**: x\r\n\r\n## 2026-09-01\r\n* a\r\n"},
	})
}

// 日付の見出しがない: ファイルが改行で終わるようにし、空行(すでに空行で終わるなら足さない)、
// ## <今日>、エントリの順にファイルの最後に足す。
func TestAppendLogNoDateHeading(t *testing.T) {
	const section = "## 2026-09-10\n" + entryX
	runAppendLogCases(t, []appendLogCase{
		{name: "title only", src: "# Update Log\n", want: "# Update Log\n\n" + section},
		{name: "title without a final newline", src: "# Update Log", want: "# Update Log\n\n" + section},
		{name: "ends with a blank line", src: "# Update Log\n\n", want: "# Update Log\n\n" + section},
		{name: "ends with two blank lines", src: "# Update Log\n\n\n", want: "# Update Log\n\n\n" + section},
		{name: "text only", src: "Notes.\n", want: "Notes.\n\n" + section},
		{name: "headings that are not dates", src: "# Log\n\n## Notes\n- n\n", want: "# Log\n\n## Notes\n- n\n\n" + section},
		{name: "date heading that is not YYYY-MM-DD", src: "# Log\n\n## 2026/09/01\n* a\n", want: "# Log\n\n## 2026/09/01\n* a\n\n" + section},
		{name: "date in a code block only", src: "# Log\n\n```\n## 2026-09-20\n```\n", want: "# Log\n\n```\n## 2026-09-20\n```\n\n" + section},
		{name: "date in a list only", src: "# Log\n\n- ## 2026-09-20\n", want: "# Log\n\n- ## 2026-09-20\n\n" + section},
		{name: "date in a block quote only", src: "# Log\n\n> ## 2026-09-20\n", want: "# Log\n\n> ## 2026-09-20\n\n" + section},
		{name: "CRLF", src: "# Log\r\n", want: "# Log\r\n\r\n## 2026-09-10\r\n* **Update**: x\r\n"},
		{name: "CRLF without a final newline", src: "# Log\r\nNotes.", want: "# Log\r\nNotes.\r\n\r\n## 2026-09-10\r\n* **Update**: x\r\n"},
	})
}

// 同じ引数で 2 回かけると 2 行足す。2 行目は 1 行目の後ろ(設計「流すたびに 1 つの記録」)。
func TestAppendLogTwice(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"new file":   "",
		"today":      "# Log\n\n## 2026-09-10\n* a\n",
		"older day":  "# Log\n\n## 2026-09-01\n* a\n",
		"no heading": "# Log\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			once, err := okf.AppendLog([]byte(src), logDate, logX)
			if err != nil {
				t.Fatalf("AppendLog: %v", err)
			}
			twice, err := okf.AppendLog(once, logDate, logX)
			if err != nil {
				t.Fatalf("AppendLog a second time: %v", err)
			}
			checkAppendedLog(t, once, twice, logDate, logX)
			// 2 回目は、1 回目に足した行の次の行に、同じ行をもう 1 つ足す。
			if want := insertAfterEntry(t, once); string(twice) != want {
				t.Errorf("AppendLog a second time =\n%q\nwant\n%q", twice, want)
			}
		})
	}
}

// insertAfterEntry は once の最初の entryX の行の次に、entryX をもう 1 つ足したもの。
func insertAfterEntry(t *testing.T, once []byte) string {
	t.Helper()
	s := string(once)
	for i := 0; i+len(entryX) <= len(s); i++ {
		if (i == 0 || s[i-1] == '\n') && s[i:i+len(entryX)] == entryX {
			return s[:i+len(entryX)] + entryX + s[i+len(entryX):]
		}
	}
	t.Fatalf("no %q line in %q", entryX, once)
	return ""
}

// 前の日付の見出しの順の違反は、足した後も同じ 1 つだけ(check の違反が増えない)。
func TestAppendLogKeepsAnOldViolation(t *testing.T) {
	t.Parallel()
	const (
		src  = "# Log\n\n## 2026-09-01\n* a\n\n## 2026-09-05\n* b\n"
		want = "# Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* a\n\n## 2026-09-05\n* b\n"
	)
	assertAppendLog(t, src, logDate, logX, want)
	root := t.TempDir()
	writeTree(t, root, map[string]string{"log.md": want})
	assertViolations(t, readRoot(t, root), []wantDiag{{
		Path: "log.md", Line: 9, Code: okf.CodeLogDateOrder,
		Message: `date heading "2026-09-05" comes after the older "2026-09-01"`,
	}})
}

// --kind は 1 語(Unicode の文字と数字、-、_)。文は Markdown として渡したまま書く。
func TestAppendLogWritesTheEntryAsGiven(t *testing.T) {
	t.Parallel()
	entries := []okf.LogEntry{
		{Kind: "Creation", Message: "x"},
		{Kind: "Deprecation", Message: "x"},
		{Kind: "Initialization", Message: "x"},
		{Kind: "更新", Message: "x"},
		{Kind: "Re-check", Message: "x"},
		{Kind: "snake_case", Message: "x"},
		{Kind: "v2", Message: "x"},
		{Kind: "Update", Message: "[Revenue](metrics/revenue.md) の定義を直した"},
		{Kind: "Update", Message: "`okf set` で title を変えた"},
		{Kind: "Update", Message: "*emphasis* and **strong**"},
		{Kind: "Update", Message: "a\tb"},
		{Kind: "Update", Message: "<b>html</b> &amp; entities"},
		{Kind: "Update", Message: `back\slash`},
		{Kind: "Update", Message: "100% done #1"},
	}
	for _, e := range entries {
		t.Run(e.Kind+" "+e.Message, func(t *testing.T) {
			t.Parallel()
			line := "* **" + e.Kind + "**: " + e.Message + "\n"
			assertAppendLog(t, "", logDate, e, "# Update Log\n\n## 2026-09-10\n"+line)
			assertAppendLog(t, "# Log\n\n## 2026-09-10\n* a\n", logDate, e, "# Log\n\n## 2026-09-10\n* a\n"+line)
		})
	}
}

// 日付は暦にある YYYY-MM-DD ならどれでもよい。
func TestAppendLogDates(t *testing.T) {
	t.Parallel()
	for _, date := range []string{"2024-02-29", "2026-01-01", "2026-12-31"} {
		t.Run(date, func(t *testing.T) {
			t.Parallel()
			assertAppendLog(t, "# Update Log\n", date, logX, "# Update Log\n\n## "+date+"\n"+entryX)
		})
	}
}

// 断る形(D70、D71)。ErrLogNotEditable で、入力を変えない。
func TestAppendLogNotEditable(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, src string }{
		// D71: 最初の日付の見出しが今日より後。
		{"first date heading is later", "# Log\n\n## 2026-09-11\n* a\n"},
		{"later first date before an earlier one", "# Log\n\n## 2026-09-20\n* a\n\n## 2026-09-01\n* b\n"},
		{"later Setext date", "2026-09-11\n----------\n* a\n"},
		{"later emphasized date", "# Log\n\n## **2026-09-11**\n* a\n"},
		// log.md は frontmatter を持てない(§9)。
		{"frontmatter", "---\ntitle: Log\n---\n\n## 2026-09-10\n* a\n"},
		{"empty frontmatter", "---\n---\n# Log\n"},
		{"frontmatter only", "---\n---\n"},
		{"CRLF frontmatter", "---\r\ntitle: Log\r\n---\r\n# Log\r\n"},
		// BOM と UTF-8 でないバイト。
		{"byte order mark", "\uFEFF# Log\n\n## 2026-09-01\n* a\n"},
		{"byte order mark only", "\uFEFF"},
		{"not UTF-8 in an older section", "# Log\n\n## 2026-09-01\n* caf\xe9\n"},
		{"not UTF-8 in today's section", "# Log\n\n## 2026-09-10\n* caf\xe9\n"},
		// 今日の節が順序なしのリスト 1 つでない。
		{"paragraph", "# Log\n\n## 2026-09-10\nDid things.\n"},
		{"paragraph before the list", "# Log\n\n## 2026-09-10\nIntro.\n\n* a\n"},
		{"paragraph after the list", "# Log\n\n## 2026-09-10\n* a\n\nOutro.\n"},
		{"two lists", "# Log\n\n## 2026-09-10\n* a\n- b\n"},
		{"ordered list", "# Log\n\n## 2026-09-10\n1. a\n"},
		{"code block", "# Log\n\n## 2026-09-10\n```\nx\n```\n"},
		{"list and a code block", "# Log\n\n## 2026-09-10\n* a\n\n```\nx\n```\n"},
		{"block quote", "# Log\n\n## 2026-09-10\n> a\n"},
		{"thematic break after the list", "# Log\n\n## 2026-09-10\n* a\n\n***\n"},
		{"HTML block before the list", "# Log\n\n## 2026-09-10\n<!-- note -->\n\n* a\n"},
		// 足した結果を確かめられない形。
		{"list followed by a Setext date without a blank line", "# Log\n\n## 2026-09-10\n* a\n2026-09-01\n----------\n* b\n"},
		{"unclosed code fence at the end", "# Log\n\n```\nnotes\n"},
		{"unclosed HTML comment at the end", "# Log\n\n<!--\nnotes\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := []byte(tt.src)
			got, err := okf.AppendLog(in, logDate, logX)
			assertRefused(t, got, err, []error{okf.ErrLogNotEditable})
			if string(in) != tt.src {
				t.Errorf("AppendLog changed its input")
			}
		})
	}
}

// 文、--kind、日付が規則に合わなければ ErrInvalidValue(D70)。文は 1 行で、前後の空白と制御文字を断る。
func TestAppendLogInvalidValue(t *testing.T) {
	t.Parallel()
	const src = "# Log\n\n## 2026-09-01\n* a\n"
	tests := []struct {
		name string
		date string
		e    okf.LogEntry
	}{
		{"empty message", logDate, okf.LogEntry{Kind: "Update", Message: ""}},
		{"leading space", logDate, okf.LogEntry{Kind: "Update", Message: " x"}},
		{"trailing space", logDate, okf.LogEntry{Kind: "Update", Message: "x "}},
		{"leading tab", logDate, okf.LogEntry{Kind: "Update", Message: "\tx"}},
		{"trailing tab", logDate, okf.LogEntry{Kind: "Update", Message: "x\t"}},
		{"spaces only", logDate, okf.LogEntry{Kind: "Update", Message: "  "}},
		{"newline", logDate, okf.LogEntry{Kind: "Update", Message: "a\nb"}},
		{"trailing newline", logDate, okf.LogEntry{Kind: "Update", Message: "x\n"}},
		{"carriage return", logDate, okf.LogEntry{Kind: "Update", Message: "a\rb"}},
		{"NUL", logDate, okf.LogEntry{Kind: "Update", Message: "a\x00b"}},
		{"escape", logDate, okf.LogEntry{Kind: "Update", Message: "a\x1bb"}},
		{"DEL", logDate, okf.LogEntry{Kind: "Update", Message: "a\x7fb"}},
		{"NEL", logDate, okf.LogEntry{Kind: "Update", Message: "a\u0085b"}},
		{"line separator", logDate, okf.LogEntry{Kind: "Update", Message: "a\u2028b"}},
		{"paragraph separator", logDate, okf.LogEntry{Kind: "Update", Message: "a\u2029b"}},
		{"message not UTF-8", logDate, okf.LogEntry{Kind: "Update", Message: "caf\xe9"}},
		{"empty kind", logDate, okf.LogEntry{Kind: "", Message: "x"}},
		{"two words", logDate, okf.LogEntry{Kind: "two words", Message: "x"}},
		{"bold kind", logDate, okf.LogEntry{Kind: "**x**", Message: "x"}},
		{"colon in the kind", logDate, okf.LogEntry{Kind: "a:b", Message: "x"}},
		{"dot in the kind", logDate, okf.LogEntry{Kind: "a.b", Message: "x"}},
		{"space around the kind", logDate, okf.LogEntry{Kind: " Update", Message: "x"}},
		{"newline in the kind", logDate, okf.LogEntry{Kind: "Up\ndate", Message: "x"}},
		{"kind not UTF-8", logDate, okf.LogEntry{Kind: "caf\xe9", Message: "x"}},
		{"date without zero padding", "2026-9-1", logX},
		{"date that does not exist", "2026-02-30", logX},
		{"February 29 of a common year", "2026-02-29", logX},
		{"date-time", "2026-09-10T00:00:00Z", logX},
		{"not a date", "soon", logX},
		{"empty date", "", logX},
		{"date with a space", " 2026-09-10", logX},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := okf.AppendLog([]byte(src), tt.date, tt.e)
			assertRefused(t, got, err, []error{okf.ErrInvalidValue})
		})
	}
	// 表の値が規則の外であることを、ファズと同じ判定で確かめる(表の誤りを防ぐ)。
	for _, tt := range tests {
		if validLogDate(tt.date) && validLogKind(tt.e.Kind) && validLogMessage(tt.e.Message) {
			t.Errorf("%s: the date %q, kind %q and message %q are all valid", tt.name, tt.date, tt.e.Kind, tt.e.Message)
		}
	}
}
