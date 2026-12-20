package okf_test

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// ステップ 1 の決定(設計 4 章で段に 1 を含むもの)を、重さが Violation の診断で確かめる。
// 警告はステップ 3 で増えるので、診断全体の長さは見ない(設計 5.1 規則 3)。

// wantDiag は期待する違反 1 つ。Message は完全一致、Prefix は接頭辞で比べる。どちらも "" なら文を比べない。
type wantDiag struct {
	Path    string
	Line    int
	Code    okf.Code
	Message string
	Prefix  string
}

// decisionCase はバンドル 1 つと、そこから出るべき違反のすべて(診断の並びの順)。
type decisionCase struct {
	name  string
	files map[string]string
	want  []wantDiag
}

// violationDiags は b の診断のうち、重さが Violation のものを並びのまま返す。
func violationDiags(b *okf.Bundle) []okf.Diagnostic {
	var vs []okf.Diagnostic
	for _, d := range b.Diagnostics {
		if d.Code.Severity() == okf.Violation {
			vs = append(vs, d)
		}
	}
	return vs
}

// compareDiagnostics は 1.2 の Diagnostics の並び(Path、Line、Code、Message の昇順)。
func compareDiagnostics(a, b okf.Diagnostic) int {
	return cmp.Or(
		cmp.Compare(a.Path, b.Path),
		cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.Code, b.Code),
		cmp.Compare(a.Message, b.Message),
	)
}

func formatDiags(ds []okf.Diagnostic) string {
	if len(ds) == 0 {
		return "(none)"
	}
	var sb strings.Builder
	for _, d := range ds {
		fmt.Fprintf(&sb, "\n  %s:%d %s %q", d.Path, d.Line, d.Code, d.Message)
	}
	return sb.String()
}

// assertViolations は、b の違反がちょうど want であること、Conformant がそれと合うこと、
// 診断全体が決まった順に並ぶことを確かめる。
func assertViolations(t *testing.T, b *okf.Bundle, want []wantDiag) {
	t.Helper()
	got := violationDiags(b)
	ok := len(got) == len(want)
	for i := 0; ok && i < len(want); i++ {
		g, w := got[i], want[i]
		ok = g.Path == w.Path && g.Line == w.Line && g.Code == w.Code &&
			(w.Message == "" || g.Message == w.Message) &&
			strings.HasPrefix(g.Message, w.Prefix)
	}
	if !ok {
		t.Errorf("violations:%s\nwant:%s", formatDiags(got), formatWant(want))
	}
	if b.Conformant() != (len(want) == 0) {
		t.Errorf("Conformant() = %t with violations:%s", b.Conformant(), formatDiags(got))
	}
	if !slices.IsSortedFunc(b.Diagnostics, compareDiagnostics) {
		t.Errorf("Diagnostics are not sorted by Path, Line, Code, Message:%s", formatDiags(b.Diagnostics))
	}
}

func formatWant(ws []wantDiag) string {
	if len(ws) == 0 {
		return "(none)"
	}
	var sb strings.Builder
	for _, w := range ws {
		msg := "(any message)"
		switch {
		case w.Message != "":
			msg = strconv.Quote(w.Message)
		case w.Prefix != "":
			msg = fmt.Sprintf("%q...", w.Prefix)
		}
		fmt.Fprintf(&sb, "\n  %s:%d %s %s", w.Path, w.Line, w.Code, msg)
	}
	return sb.String()
}

func runDecisionCases(t *testing.T, tests []decisionCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, tt.files)
			b, err := okf.Read(root)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			assertViolations(t, b, tt.want)
		})
	}
}

const (
	msgSubIndex   = "index.md in a subdirectory has frontmatter"
	msgLog        = "log.md has frontmatter"
	msgNotUTF8    = "frontmatter is not valid UTF-8"
	prefixBadYAML = "frontmatter is not valid YAML: "
)

func badDate(path string, line int, heading string) wantDiag {
	return wantDiag{Path: path, Line: line, Code: okf.CodeLogDateFormat, Message: fmt.Sprintf("date heading %q is not YYYY-MM-DD", heading)}
}

func duplicateKey(path string, line int, key string) wantDiag {
	w := wantDiag{Path: path, Line: line, Code: okf.CodeDuplicateKey}
	if key != "" {
		w.Message = fmt.Sprintf("duplicate key %q", key)
	}
	return w
}

// D05: LF と CRLF を行末とする。CR だけは行末ではない。
func TestCheckD05LineEndings(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{
			name:  "CRLF delimiters around a valid mapping",
			files: map[string]string{"a.md": "---\r\ntype: Metric\r\ntitle: A\r\n---\r\n\r\n# A\r\n"},
		},
		{
			name:  "CRLF delimiters around invalid YAML",
			files: map[string]string{"a.md": "---\r\ntype: [unclosed\r\n---\r\n"},
			want:  []wantDiag{{Path: "a.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Prefix: prefixBadYAML}},
		},
		{
			name:  "CRLF opening line and LF closing line",
			files: map[string]string{"a.md": "---\r\ntype: [unclosed\n---\n"},
			want:  []wantDiag{{Path: "a.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Prefix: prefixBadYAML}},
		},
		{
			name:  "subdirectory index.md with CRLF frontmatter",
			files: map[string]string{"sub/index.md": "---\r\ntitle: Sub\r\n---\r\n\r\n# Sub\r\n"},
			want:  []wantDiag{{Path: "sub/index.md", Line: 1, Code: okf.CodeReservedFrontmatter, Message: msgSubIndex}},
		},
		{
			name:  "log.md with CRLF frontmatter",
			files: map[string]string{"log.md": "---\r\ntitle: Log\r\n---\r\n\r\n## 2026-05-22\r\n"},
			want:  []wantDiag{{Path: "log.md", Line: 1, Code: okf.CodeReservedFrontmatter, Message: msgLog}},
		},
		{
			name:  "duplicate key line counts CRLF lines",
			files: map[string]string{"a.md": "---\r\ntype: Metric\r\ntitle: A\r\ntitle: B\r\n---\r\n"},
			want:  []wantDiag{duplicateKey("a.md", 4, "title")},
		},
		{
			name:  "log heading line and text with CRLF",
			files: map[string]string{"log.md": "# Log\r\n\r\n## 2026/05/22\r\n* **Update**: x.\r\n"},
			want:  []wantDiag{badDate("log.md", 3, "2026/05/22")},
		},
		{
			name: "a lone CR does not end a line",
			files: map[string]string{
				"a.md":         "---\rtype: [unclosed\r---\r",
				"sub/index.md": "---\rtitle: Sub\r---\r",
			},
		},
	})
}

// D06: 先頭に BOM があると最初の行が --- ちょうどではないので、frontmatter はない。
func TestCheckD06ByteOrderMark(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{name: "concept with invalid YAML after a BOM", files: map[string]string{"a.md": "\uFEFF---\ntype: [unclosed\n---\n"}},
		{name: "root index.md with invalid YAML after a BOM", files: map[string]string{"index.md": "\uFEFF---\nokf_version: [\n---\n"}},
		{name: "subdirectory index.md with a mapping after a BOM", files: map[string]string{"sub/index.md": "\uFEFF---\ntitle: Sub\n---\n"}},
		{name: "log.md with a mapping after a BOM", files: map[string]string{"log.md": "\uFEFF---\ntitle: Log\n---\n"}},
	})
}

// D07: frontmatter のブロックに UTF-8 でないバイトがあれば違反。本文だけなら違反ではない。
func TestCheckD07InvalidUTF8(t *testing.T) {
	t.Parallel()
	notUTF8 := func(path string) []wantDiag {
		return []wantDiag{{Path: path, Line: 1, Code: okf.CodeInvalidFrontmatter, Message: msgNotUTF8}}
	}
	runDecisionCases(t, []decisionCase{
		{name: "invalid byte in a value", files: map[string]string{"a.md": "---\ntype: Metric\ntitle: \xff\n---\n"}, want: notUTF8("a.md")},
		{name: "invalid byte in a comment", files: map[string]string{"a.md": "---\ntype: Metric\n# \xfe\n---\n"}, want: notUTF8("a.md")},
		{name: "truncated sequence in a key", files: map[string]string{"a.md": "---\ntype: Metric\nx-\xc3: 1\n---\n"}, want: notUTF8("a.md")},
		{name: "root index.md", files: map[string]string{"index.md": "---\nokf_version: \"0.3\"\ntitle: \xff\n---\n"}, want: notUTF8("index.md")},
		{name: "invalid byte in the body only", files: map[string]string{"a.md": "---\ntype: Metric\n---\n\nBody \xff.\n"}},
		{name: "md without frontmatter", files: map[string]string{"notes.md": "\xff\xfe# Notes\n"}},
		{name: "log.md body", files: map[string]string{"log.md": "# Log\n\n## 2026-05-22\n* **Update**: \xff.\n"}},
		{name: "subdirectory index.md body", files: map[string]string{"sub/index.md": "# Sub \xff\n"}},
	})
}

// D08: 閉じの --- の行がなければ frontmatter はない。違反にならない。
func TestCheckD08UnclosedFrontmatter(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{name: "end of file", files: map[string]string{"a.md": "---\ntype: [unclosed\n"}},
		{name: "a ... line does not close", files: map[string]string{"a.md": "---\ntype: [unclosed\n...\n"}},
		{name: "trailing space on the closing line", files: map[string]string{"a.md": "---\ntype: [unclosed\n--- \n"}},
		{name: "leading space on the closing line", files: map[string]string{"a.md": "---\ntype: [unclosed\n ---\n"}},
		{name: "root index.md", files: map[string]string{"index.md": "---\nokf_version: [\n"}},
		{name: "subdirectory index.md", files: map[string]string{"sub/index.md": "---\ntitle: Sub\n\n# Sub\n"}},
		{name: "log.md", files: map[string]string{"log.md": "---\ntitle: Log\n\n## 2026-05-22\n* x.\n"}},
	})
}

// D09: 空の frontmatter(区切りの行が続く、コメントと空行だけ)は空のマッピングとして適合する。
// frontmatter を持てないサブディレクトリの index.md と log.md では違反。
func TestCheckD09EmptyFrontmatter(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{name: "delimiters only", files: map[string]string{"a.md": "---\n---\n"}},
		{name: "comment and blank lines only", files: map[string]string{"a.md": "---\n# only a comment\n\n---\n\n# A\n"}},
		{name: "lines of spaces only", files: map[string]string{"a.md": "---\n  \n\n---\n"}},
		{name: "root index.md", files: map[string]string{"index.md": "---\n---\n\n# Directories\n"}},
		{
			name:  "subdirectory index.md",
			files: map[string]string{"sub/index.md": "---\n---\n\n# Sub\n"},
			want:  []wantDiag{{Path: "sub/index.md", Line: 1, Code: okf.CodeReservedFrontmatter, Message: msgSubIndex}},
		},
		{
			name:  "root log.md with a comment only",
			files: map[string]string{"log.md": "---\n# c\n---\n\n## 2026-05-22\n* x.\n"},
			want:  []wantDiag{{Path: "log.md", Line: 1, Code: okf.CodeReservedFrontmatter, Message: msgLog}},
		},
		{
			name:  "subdirectory log.md",
			files: map[string]string{"sub/log.md": "---\n---\n"},
			want:  []wantDiag{{Path: "sub/log.md", Line: 1, Code: okf.CodeReservedFrontmatter, Message: msgLog}},
		},
	})
}

// D10: core schema で同じ値になるスカラーのキーが同じマッピングにあれば、どの階層でも違反。
// 行は 2 つ目のキーの行。複合キーは比べない。key が "" の行は文を比べない(書き方の違うキー)。
func TestCheckD10DuplicateKeys(t *testing.T) {
	t.Parallel()
	fm := func(lines ...string) map[string]string {
		return map[string]string{"a.md": "---\n" + strings.Join(lines, "\n") + "\n---\n"}
	}
	runDecisionCases(t, []decisionCase{
		{name: "same key twice", files: fm("type: Metric", "title: A", "title: B"), want: []wantDiag{duplicateKey("a.md", 4, "title")}},
		{name: "plain and double-quoted", files: fm("type: Metric", "title: A", `"title": B`), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{name: "plain and single-quoted", files: fm("type: Metric", "'title': A", "title: B"), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{name: "plain and !!str", files: fm("type: Metric", "title: A", "!!str title: B"), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{
			name:  "nested block mapping",
			files: fm("type: Metric", "generated:", "  by: human:a", `  at: "2026-06-20T00:00:00Z"`, "  by: human:b"),
			want:  []wantDiag{duplicateKey("a.md", 6, "by")},
		},
		{name: "flow mapping", files: fm("type: Metric", "generated: { by: human:a, by: human:b }"), want: []wantDiag{duplicateKey("a.md", 3, "by")}},
		{
			name:  "mapping in a list entry",
			files: fm("type: Metric", "sources:", "  - id: a", "    resource: https://example.com/a", "    id: b"),
			want:  []wantDiag{duplicateKey("a.md", 6, "id")},
		},
		{
			name:  "md without type",
			files: map[string]string{"notes.md": "---\ntitle: A\ntitle: B\n---\n"},
			want:  []wantDiag{duplicateKey("notes.md", 3, "title")},
		},
		{
			name:  "root index.md",
			files: map[string]string{"index.md": "---\nokf_version: \"0.3\"\nokf_version: \"0.3\"\n---\n"},
			want:  []wantDiag{duplicateKey("index.md", 3, "okf_version")},
		},
		// core schema(YAML 1.2)で同じ値になるキー。
		{name: "leading zero is decimal", files: fm("type: Metric", "014: a", "14: b"), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{name: "hexadecimal and decimal", files: fm("type: Metric", "0x10: a", "16: b"), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{name: "true and True", files: fm("type: Metric", "true: a", "True: b"), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{name: "!!str 1 and quoted 1", files: fm("type: Metric", "!!str 1: a", `"1": b`), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		{name: `!!int "5" and 5`, files: fm("type: Metric", `!!int "5": a`, "5: b"), want: []wantDiag{duplicateKey("a.md", 4, "")}},
		// 同じではないキー。
		{name: "integer and string", files: fm("type: Metric", "1: a", `"1": b`)},
		{name: "integer and string in a flow mapping", files: fm("type: Metric", `x: {1: a, "1": b}`)},
		{name: "compound keys are not compared", files: fm("type: Metric", "? [a, b]", ": 1", "? [a, b]", ": 2")},
		{name: "same key in different mappings", files: fm("type: Metric", "executor:", "  resource: /a.md", "attester:", "  resource: /b.py")},
	})
}

// D12: log.md の見出しは、スイートの README「判断が要った箇所」の読み方で日付見出しを決める。
// 日付でない見出し、存在しない日付、同じ日付の繰り返し、リスト・引用・コードの中の見出しは違反にしない。
// どのケースも最後に YYYY-MM-DD でない日付見出しを 1 つ置き、検査そのものが働いていることを確かめる。
func TestCheckD12LogHeadings(t *testing.T) {
	t.Parallel()
	log := func(lines ...string) map[string]string {
		return map[string]string{"log.md": strings.Join(lines, "\n") + "\n"}
	}
	runDecisionCases(t, []decisionCase{
		{
			name:  "heading that is not a date",
			files: log("# Log", "", "## 2026-05-22", "* x.", "", "## Notes", "* y.", "", "## 2026-05-15", "* z.", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 12, "2026/05/01")},
		},
		{
			name:  "date that does not exist",
			files: log("# Log", "", "## 2026-02-30", "* x.", "", "## 2026/02/01"),
			want:  []wantDiag{badDate("log.md", 6, "2026/02/01")},
		},
		{
			name:  "same date twice",
			files: log("# Log", "", "## 2026-05-22", "* x.", "", "## 2026-05-22", "* y.", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 9, "2026/05/01")},
		},
		{
			name:  "version numbers are not dates",
			files: log("# Log", "", "## 1.2.3", "* x.", "", "## 10.12.01", "* y.", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 9, "2026/05/01")},
		},
		{
			name:  "heading in a list item",
			files: log("# Log", "", "- ## 2026/05/22", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 5, "2026/05/01")},
		},
		{
			name:  "heading in a block quote",
			files: log("# Log", "", "> ## 2026/05/22", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 5, "2026/05/01")},
		},
		{
			name:  "heading in a fenced code block",
			files: log("# Log", "", "```", "## 2026/05/22", "```", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 7, "2026/05/01")},
		},
		{
			name:  "heading in an indented code block",
			files: log("# Log", "", "    ## 2026/05/22", "", "## 2026/05/01"),
			want:  []wantDiag{badDate("log.md", 5, "2026/05/01")},
		},
	})
}

// frontmatter は 1 つの YAML の文書でなければならない(§4、設計 2.3)。
func TestCheckFrontmatterWithSeveralDocuments(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{
			// "--- " は区切りの行ではない(ちょうど --- ではない)が、YAML では文書の始まり。
			name:  "document start marker inside the block",
			files: map[string]string{"a.md": "---\ntype: Metric\n--- \ntitle: A\n---\n"},
			want:  []wantDiag{{Path: "a.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Message: "frontmatter has more than one YAML document"}},
		},
		{
			// YAML 1.2 では 2 つ目の文書、yaml.v3 では構文誤り。どちらでも 1 つのマッピングではない。
			name:  "content after a document end marker",
			files: map[string]string{"a.md": "---\ntype: Metric\n...\ntitle: A\n---\n"},
			want:  []wantDiag{{Path: "a.md", Line: 1, Code: okf.CodeInvalidFrontmatter}},
		},
	})
}

// 診断は Path、Line、Code、Message の昇順に並ぶ(設計 1.2)。Path は文字列の順で、走査の順ではない。
// Line は数の順。同じ行の違反は Message の順。
func TestCheckDiagnosticOrder(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{{
		name: "violations across files and lines",
		files: map[string]string{
			"z.md":         "---\n- a\n---\n",
			"a.md":         "---\ntype: Metric\nx: {b: 1, b: 2, a: 1, a: 2}\nk1: v\nk2: v\nk3: v\nk4: v\nk5: v\nk6: v\nk1: w\n---\n",
			"a/x.md":       brokenYAML,
			"a-b.md":       "---\ntitle: A\ntitle: B\n---\n",
			"log.md":       "# Log\n\n## 2026.05.22\n\n## 2026-05-01\n\n## 2026-05-10\n",
			"sub/index.md": "---\ntitle: Sub\n---\n",
		},
		want: []wantDiag{
			duplicateKey("a-b.md", 3, "title"),
			duplicateKey("a.md", 3, "a"),
			duplicateKey("a.md", 3, "b"),
			duplicateKey("a.md", 10, "k1"),
			{Path: "a/x.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Prefix: prefixBadYAML},
			badDate("log.md", 3, "2026.05.22"),
			{Path: "log.md", Line: 7, Code: okf.CodeLogDateOrder, Message: `date heading "2026-05-10" comes after the older "2026-05-01"`},
			{Path: "sub/index.md", Line: 1, Code: okf.CodeReservedFrontmatter, Message: msgSubIndex},
			{Path: "z.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Message: "frontmatter is not a YAML mapping"},
		},
	}})
}
