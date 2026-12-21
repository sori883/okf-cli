package okf_test

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// 設計 4 章のうち、段に 3 を含む決定の警告を、コードとパスと行で確かめる(設計 5.3 ステップ 3)。
// 文は、設計 2.3 が文字どおりに決めているものだけを比べる。ほかは wantDiag.Message を "" にする。
// 予約ファイルとドットファイルに not-a-concept を出さないこと、違反のあるファイルに not-a-concept を
// 重ねないことも確かめる。スイートの層 C が問う「警告が出る」ことそのものは繰り返さない。

// warningDiags は b の診断のうち、重さが Warning のものを並びのまま返す。
func warningDiags(b *okf.Bundle) []okf.Diagnostic {
	var ws []okf.Diagnostic
	for _, d := range b.Diagnostics {
		if d.Code.Severity() == okf.Warning {
			ws = append(ws, d)
		}
	}
	return ws
}

// assertWarnings は、b の警告がちょうど want であることを確かめる。want は Path、Line、Code の順に
// 並べ直してから比べる(1 つのケースに Path、Line、Code の同じ警告を 2 つ置かない)。
// 診断全体が決まった順(設計 1.2)に並ぶことも確かめる。
func assertWarnings(t *testing.T, b *okf.Bundle, want []wantDiag) {
	t.Helper()
	got := warningDiags(b)
	sorted := slices.Clone(want)
	slices.SortFunc(sorted, func(x, y wantDiag) int {
		return cmp.Or(cmp.Compare(x.Path, y.Path), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Code, y.Code))
	})
	ok := len(got) == len(sorted)
	for i := 0; ok && i < len(sorted); i++ {
		g, w := got[i], sorted[i]
		ok = g.Path == w.Path && g.Line == w.Line && g.Code == w.Code && (w.Message == "" || g.Message == w.Message)
	}
	if !ok {
		t.Errorf("warnings:%s\nwant:%s", formatDiags(got), formatWant(sorted))
	}
	if !slices.IsSortedFunc(b.Diagnostics, compareDiagnostics) {
		t.Errorf("Diagnostics are not sorted by Path, Line, Code, Message:%s", formatDiags(b.Diagnostics))
	}
}

// warnCase はバンドル 1 つと、そこから出るべき警告のすべて。files に index.md がなければ rootIndex を置く。
// concepts が nil でなければ、概念の ID もちょうどそれであること。
type warnCase struct {
	name     string
	files    map[string]string
	want     []wantDiag
	concepts []string
}

func runWarnCases(t *testing.T, tests []warnCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"index.md": rootIndex}
			maps.Copy(files, tt.files)
			b := readBundle(t, files)
			assertWarnings(t, b, tt.want)
			if tt.concepts != nil {
				assertConceptIDs(t, b, tt.concepts)
			}
		})
	}
}

func notAConcept(path, message string) wantDiag {
	return wantDiag{Path: path, Code: okf.CodeNotAConcept, Message: message}
}

func malformed(path string, line int) wantDiag {
	return wantDiag{Path: path, Line: line, Code: okf.CodeMalformedValue}
}

func unknownStatus(path string, line int, raw string) wantDiag {
	w := wantDiag{Path: path, Line: line, Code: okf.CodeUnknownValue}
	if raw != "" {
		w.Message = `status "` + raw + `" is not draft, stable, or deprecated`
	}
	return w
}

const (
	msgNoFrontmatter = "no frontmatter"
	msgNoType        = "frontmatter has no type"
	msgTypeNotString = "type is not a string"
	msgNoClosing     = "frontmatter has no closing --- line"
	msgBOM           = "file starts with a byte order mark"
	msgFileNotUTF8   = "file is not valid UTF-8"
)

// D06: 先頭に BOM のある .md は概念にせず、not-a-concept(file starts with a byte order mark)。
// 予約ファイルには出さない。
func TestWarnD06ByteOrderMark(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{
		{
			name:     "concept after a BOM",
			files:    map[string]string{"a.md": "\uFEFF---\ntype: Metric\n---\n", "ok.md": conceptOnlyType},
			want:     []wantDiag{notAConcept("a.md", msgBOM)},
			concepts: []string{"ok"},
		},
		{
			name: "reserved files after a BOM",
			files: map[string]string{
				"index.md":     "\uFEFF---\nokf_version: \"0.3\"\n---\n",
				"log.md":       "\uFEFF# Log\n",
				"sub/index.md": "\uFEFF# Sub\n",
			},
			concepts: []string{},
		},
	})
}

// D07: frontmatter が正しくても本文に UTF-8 でないバイトがあれば、概念にせず not-a-concept。
// frontmatter に不正なバイトがあれば違反で、not-a-concept は重ねない。予約ファイルには出さない。
func TestWarnD07InvalidUTF8(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{
		{
			name:     "invalid byte in the body of a concept",
			files:    map[string]string{"a.md": "---\ntype: Metric\n---\n\nBody \xff.\n", "ok.md": conceptOnlyType},
			want:     []wantDiag{notAConcept("a.md", msgFileNotUTF8)},
			concepts: []string{"ok"},
		},
		{
			// frontmatter がないので文は 2 通りに読める。コードと行だけを比べる。
			name:     "invalid bytes without frontmatter",
			files:    map[string]string{"notes.md": "\xff\xfe# Notes\n"},
			want:     []wantDiag{notAConcept("notes.md", "")},
			concepts: []string{},
		},
		{
			name:     "invalid byte in the frontmatter",
			files:    map[string]string{"a.md": "---\ntype: Metric\ntitle: \xff\n---\n"},
			concepts: []string{},
		},
		{
			name: "reserved files with invalid bytes in the body",
			files: map[string]string{
				"log.md":       "# Log\n\n## 2026-05-22\n* **Update**: \xff.\n",
				"sub/index.md": "# Sub \xff\n",
			},
			concepts: []string{},
		},
	})
}

// D08: 閉じの --- の行がなければ、概念にせず not-a-concept(frontmatter has no closing --- line)。
// 予約ファイルには出さない。
func TestWarnD08UnclosedFrontmatter(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{
		{
			name: "no closing line",
			files: map[string]string{
				"eof.md":      "---\ntype: Metric\n",
				"dots.md":     "---\ntype: Metric\n...\n",
				"trailing.md": "---\ntype: Metric\n--- \n\n# Body\n",
				"leading.md":  "---\ntype: Metric\n ---\n\n# Body\n",
			},
			want: []wantDiag{
				notAConcept("dots.md", msgNoClosing),
				notAConcept("eof.md", msgNoClosing),
				notAConcept("leading.md", msgNoClosing),
				notAConcept("trailing.md", msgNoClosing),
			},
			concepts: []string{},
		},
		{
			name: "reserved files",
			files: map[string]string{
				"index.md":     "---\nokf_version: \"0.3\"\n",
				"log.md":       "---\ntitle: Log\n\n## 2026-05-22\n* x.\n",
				"sub/index.md": "---\ntitle: Sub\n\n# Sub\n",
			},
			concepts: []string{},
		},
	})
}

// not-a-concept の文は理由ごとに決まっている(設計 2.3)。frontmatter がない、type がない
// (欠落の形と空の frontmatter の D09 を含む)、type が文字列でない(D14)。行は 0。
func TestWarnNotAConceptReasons(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "reasons",
		files: map[string]string{
			"plain.md":     "# Plain\n",
			"title.md":     "---\ntitle: T\n---\n",
			"empty-str.md": "---\ntype: \"\"\ntitle: T\n---\n",
			"empty.md":     "---\n---\n",
			"comment.md":   "---\n# only a comment\n\n---\n",
			"list.md":      "---\ntype: [Metric]\n---\n",
			"block.md":     "---\ntype:\n  - Metric\n---\n",
			"map.md":       "---\ntype: {name: Metric}\n---\n",
			"ok.md":        conceptOnlyType,
		},
		want: []wantDiag{
			notAConcept("plain.md", msgNoFrontmatter),
			notAConcept("title.md", msgNoType),
			notAConcept("empty-str.md", msgNoType),
			notAConcept("empty.md", msgNoType),
			notAConcept("comment.md", msgNoType),
			notAConcept("list.md", msgTypeNotString),
			notAConcept("block.md", msgTypeNotString),
			notAConcept("map.md", msgTypeNotString),
		},
		concepts: []string{"ok"},
	}})
}

// D13: 文字列のフィールドに文字列でないスカラー(独自のタグを含む)があれば malformed-value。行は値の行。
// 引用符と !!str の付いた値は文字列なので警告しない。
func TestWarnD13NonStringScalars(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "string fields",
		files: map[string]string{
			"a.md":       "---\ntype: 2026\nruntime: 3\ntitle: true\ndescription: 1.50\n---\n",
			"b.md":       "---\ntype: Reference\ntitle: !custom x\n---\n",
			"strings.md": "---\ntype: \"2026\"\ntitle: \"true\"\ndescription: !!str 1.50\n---\n",
		},
		want: []wantDiag{
			malformed("a.md", 2),
			malformed("a.md", 3),
			malformed("a.md", 4),
			malformed("a.md", 5),
			malformed("b.md", 3),
		},
		concepts: []string{"a", "b", "strings"},
	}})
}

// D15: status が文字列でなければ unknown-value(malformed-value ではない)。生の値は 1 行のフロー形式の YAML。
func TestWarnD15StatusNotString(t *testing.T) {
	t.Parallel()
	doc := func(status string) string { return "---\ntype: Reference\nstatus: " + status + "\n---\n" }
	runWarnCases(t, []warnCase{{
		name: "status values",
		files: map[string]string{
			"list.md":    doc("[stable]"),
			"bool.md":    doc("true"),
			"number.md":  doc("3"),
			"mapping.md": doc("{state: stable}"),
		},
		want: []wantDiag{
			unknownStatus("list.md", 3, "[stable]"),
			unknownStatus("bool.md", 3, "true"),
			unknownStatus("number.md", 3, "3"),
			unknownStatus("mapping.md", 3, ""),
		},
	}})
}

// D16: status が語彙外の文字列なら unknown-value。語彙の値、欠落、欠落の形には出さない。
func TestWarnD16UnknownStatus(t *testing.T) {
	t.Parallel()
	doc := func(status string) string { return "---\ntype: Reference\nstatus: " + status + "\n---\n" }
	runWarnCases(t, []warnCase{{
		name: "status values",
		files: map[string]string{
			"odd.md":        doc("experimental"),
			"case.md":       doc("Stable"),
			"draft.md":      doc("draft"),
			"stable.md":     doc("stable"),
			"deprecated.md": doc("deprecated"),
			"empty.md":      doc(`""`),
			"null.md":       doc("null"),
			"absent.md":     conceptOnlyType,
		},
		want: []wantDiag{
			unknownStatus("odd.md", 3, "experimental"),
			unknownStatus("case.md", 3, "Stable"),
		},
	}})
}

// D17: usage_count がタグのない引用符付きの数字、小数、負の数なら malformed-value。
// 文は設計 2.3 の例の形(<場所> "<生の値>" is not a non-negative integer)。core schema のタグに従う値には出さない。
func TestWarnD17UsageCount(t *testing.T) {
	t.Parallel()
	msg := func(i, raw string) string {
		return "sources[" + i + `].usage_count "` + raw + `" is not a non-negative integer`
	}
	runWarnCases(t, []warnCase{{
		name: "usage_count values",
		files: map[string]string{
			"a.md": "---\ntype: Reference\nsources:\n" +
				"  - { id: quoted, resource: https://example.com/a, usage_count: \"5\" }\n" +
				"  - { id: float, resource: https://example.com/b, usage_count: 1.5 }\n" +
				"  - { id: negative, resource: https://example.com/c, usage_count: -3 }\n" +
				"  - { id: tagged, resource: https://example.com/d, usage_count: !!int \"5\" }\n" +
				"  - { id: plain, resource: https://example.com/e, usage_count: 7 }\n" +
				"---\n",
		},
		want: []wantDiag{
			{Path: "a.md", Line: 4, Code: okf.CodeMalformedValue, Message: msg("0", "5")},
			{Path: "a.md", Line: 5, Code: okf.CodeMalformedValue, Message: msg("1", "1.5")},
			{Path: "a.md", Line: 6, Code: okf.CodeMalformedValue, Message: msg("2", "-3")},
		},
	}})
}

// D18: parameters[].required がタグのない引用符付きの "true" なら malformed-value。!!bool "true" には出さない。
func TestWarnD18Required(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "required values",
		files: map[string]string{
			"a.md": "---\ntype: Reference\nparameters:\n" +
				"  - { name: quoted, type: string, required: \"true\" }\n" +
				"  - { name: tagged, type: string, required: !!bool \"true\" }\n" +
				"  - { name: plain, type: string, required: true }\n" +
				"  - { name: absent, type: string }\n" +
				"---\n",
		},
		want: []wantDiag{malformed("a.md", 4)},
	}})
}

// D20: tags の要素がリストかマッピングなら malformed-value。スカラーの tags は 1 つのタグで、警告しない。
func TestWarnD20TagElements(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "tag elements",
		files: map[string]string{
			"list.md":    "---\ntype: Reference\ntags: [a, [b], e]\n---\n",
			"mapping.md": "---\ntype: Reference\ntags: [a, {c: d}]\n---\n",
			"scalar.md":  "---\ntype: Reference\ntags: finance, sales\n---\n",
		},
		want: []wantDiag{malformed("list.md", 3), malformed("mapping.md", 3)},
	}})
}

// D21: マッピングを期待する値に、欠落の形でないスカラーや空でないリストがあれば malformed-value。
func TestWarnD21NotAMapping(t *testing.T) {
	t.Parallel()
	doc := func(line string) string { return "---\ntype: Reference\n" + line + "\n---\n" }
	runWarnCases(t, []warnCase{{
		name: "fields and entries",
		files: map[string]string{
			"exec-scalar.md":    doc("executor: /run.md"),
			"exec-list.md":      doc("executor: [/run.md]"),
			"attester.md":       doc("attester: /check.py"),
			"window.md":         doc("usage_window: 2026\n" + strings.TrimSuffix(oneSource, "\n")),
			"source-entry.md":   doc("sources: [https://example.com/a, { id: b, resource: https://example.com/b }]"),
			"verified-entry.md": doc(`verified: ["human:alice"]`),
			"param-entry.md":    doc("parameters: [year, { name: month, type: integer }]"),
			"absent.md":         doc("executor: []"),
		},
		want: []wantDiag{
			malformed("exec-scalar.md", 3),
			malformed("exec-list.md", 3),
			malformed("attester.md", 3),
			malformed("window.md", 3),
			malformed("source-entry.md", 3),
			malformed("verified-entry.md", 3),
			malformed("param-entry.md", 3),
		},
	}})
}

// oneSource は usage_window が効く sources のエントリ 1 つ(2 行)。
const oneSource = "sources:\n  - { id: s, resource: https://example.com/s }\n"

// D23: usage_window の片方の端が欠落か不正なら malformed-value。エントリの欠落の形の期間には出さない。
func TestWarnD23UsageWindow(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "windows",
		files: map[string]string{
			"entry.md": "---\ntype: Reference\n" +
				"usage_window: { from: \"2026-06-01\", to: \"2026-06-30\" }\n" +
				"sources:\n" +
				"  - { id: half, resource: https://example.com/a, usage_window: { from: \"2026-01-01\" } }\n" +
				"  - { id: bad, resource: https://example.com/b, usage_window: { from: \"2026-01-01\", to: soon } }\n" +
				"  - { id: absent, resource: https://example.com/c, usage_window: [] }\n" +
				"---\n",
			"top-half.md": "---\ntype: Reference\nusage_window: { to: \"2026-06-30\" }\n" + oneSource + "---\n",
			"top-bad.md":  "---\ntype: Reference\nusage_window: { from: \"2026-06-01\", to: 20260630 }\n" + oneSource + "---\n",
		},
		want: []wantDiag{
			malformed("entry.md", 5),
			malformed("entry.md", 6),
			malformed("top-half.md", 3),
			malformed("top-bad.md", 3),
		},
	}})
}

// D25: generated が欠落の形でなく、at がない・解釈できない、またはマッピングでなければ malformed-value。
// generated: [] と generated: null は欠落なので出さない。
func TestWarnD25GeneratedUnusable(t *testing.T) {
	t.Parallel()
	doc := func(generated string) string { return "---\ntype: Reference\ngenerated: " + generated + "\n---\n" }
	runWarnCases(t, []warnCase{{
		name: "generated values",
		files: map[string]string{
			"no-at.md":      doc("{ by: agent/1 }"),
			"bad-at.md":     doc("{ by: agent/1, at: soon }"),
			"int-at.md":     doc("{ by: agent/1, at: 20260101 }"),
			"scalar.md":     doc("agent/1"),
			"list.md":       doc("[agent/1]"),
			"empty-list.md": doc("[]"),
			"null.md":       doc("null"),
		},
		want: []wantDiag{
			malformed("no-at.md", 3),
			malformed("bad-at.md", 3),
			malformed("int-at.md", 3),
			malformed("scalar.md", 3),
			malformed("list.md", 3),
		},
	}})
}

// D26: generated.by がなければ missing-required-key(generated has no by)。行は generated のエントリの行。
func TestWarnD26GeneratedWithoutBy(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "generated without by",
		files: map[string]string{
			"a.md": "---\ntype: Reference\ngenerated: { at: \"2026-07-01T00:00:00Z\" }\n---\n",
		},
		want: []wantDiag{{Path: "a.md", Line: 3, Code: okf.CodeMissingRequiredKey, Message: "generated has no by"}},
	}})
}

// 家族がすべてそろった概念には、拡張キー、未知の type、壊れたリンクがあっても警告を出さない。
// 警告は設計 2.3 の場面だけ(設計 2.1)。
func TestWarnCompleteConcept(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "attested computation with every family",
		files: map[string]string{
			"computations/revenue.md": "---\n" +
				"type: Attested Computation\n" +
				"title: Revenue for fiscal year\n" +
				"description: Recognized revenue for a fiscal year.\n" +
				"resource: https://bi.example/revenue\n" +
				"tags: [finance, revenue]\n" +
				"status: stable\n" +
				"runtime: bigquery\n" +
				"parameters:\n" +
				"  - { name: year, type: integer, required: true, x-acme-note: fiscal }\n" +
				"executor:\n" +
				"  resource: /references/run-on-bq.md\n" +
				"  receipt: [job_id, executed_sql, result]\n" +
				"attester:\n" +
				"  resource: /references/sql-equality.py\n" +
				"generated: { by: reference_agent/gemini-2.5-pro, at: \"2026-06-20T14:00:00Z\", x-acme-run: 7 }\n" +
				"verified:\n" +
				"  - { by: \"human:ahormati\", at: \"2026-06-25T09:00:00Z\" }\n" +
				"  - { by: \"process:finance-nightly\", at: \"2026-06-26T02:00:00Z\" }\n" +
				"stale_after: \"2026-12-31T00:00:00Z\"\n" +
				"sources:\n" +
				"  - id: rev-policy\n" +
				"    resource: https://wiki.acme/finance/revenue-recognition\n" +
				"    title: Revenue recognition policy\n" +
				"    author: \"team:finance-fpa\"\n" +
				"    usage_count: 5000\n" +
				"    last_modified: \"2026-04-02\"\n" +
				"    usage_window: { from: \"2026-05-01\", to: \"2026-05-31\" }\n" +
				"usage_window: { from: \"2026-06-01\", to: \"2026-06-30\" }\n" +
				"x-acme-owner: finance\n" +
				"---\n\n" +
				"# Computation\n\n```sql\nSELECT 1\n```\n\nSee [orders](../tables/orders.md).\n",
			"references/sql-equality.py": "# attester\n",
			"metrics/margin.md": "---\ntype: Business Metric\nstatus: deprecated\nsuperseded_by: ../computations/revenue.md\n" +
				"verified: { by: \"human:alice\", at: \"2026-06-25T09:00:00Z\" }\n---\n",
		},
		concepts: []string{"computations/revenue", "metrics/margin"},
	}})
}

// 予約ファイルとドットファイルには not-a-concept を出さない(§3.1、§3.2 規則 4)。
// 予約ファイル名は大文字小文字を区別するので(D04)、Index.md と LOG.md には出す。資産には出さない。
// 大文字小文字を区別しないファイルシステムでも名前がぶつからないよう、Index.md と LOG.md は別のディレクトリに置く。
func TestWarnReservedAndDotFiles(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "files without frontmatter",
		files: map[string]string{
			"index.md":       "# Bundle\n",
			"log.md":         "# Log\n",
			"sub/index.md":   "# Sub\n",
			"sub/log.md":     "# Log\n",
			".hidden.md":     "# Hidden\n",
			".dir/notes.md":  "# Notes\n",
			"sub/.notes.md":  "# Notes\n",
			"data.csv":       "a,b\n",
			"notes.MD":       "# Notes\n",
			"other/Index.md": "# Other\n",
			"other/LOG.md":   "# Log\n",
		},
		want: []wantDiag{
			notAConcept("other/Index.md", msgNoFrontmatter),
			notAConcept("other/LOG.md", msgNoFrontmatter),
		},
		concepts: []string{},
	}})
}

// frontmatter に違反があるファイルは概念にせず、type がなくても not-a-concept を重ねない(設計 2.3)。
func TestWarnNotStackedOnViolations(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"index.md":       rootIndex,
		"yaml.md":        brokenYAML,
		"sequence.md":    "---\n- a\n---\n",
		"dup.md":         "---\ntitle: A\ntitle: B\n---\n",
		"dup-typed.md":   "---\ntype: Metric\ntype: Report\n---\n",
		"documents.md":   "---\ntype: Metric\n--- \ntitle: A\n---\n",
		"utf8.md":        "---\ntitle: \xff\n---\n",
		"utf8-typed.md":  "---\ntype: Metric\ntitle: \xff\n---\n",
		"sub/index.md":   "---\ntitle: Sub\n---\n",
		"log.md":         "---\ntitle: Log\n---\n",
		"sub/log.md":     "---\ntype: Metric\n---\n",
		"other/index.md": "---\ntype: Metric\n---\n",
	}
	b := readBundle(t, files)
	// 前提: index.md を除くどのファイルにも違反がある。
	violating := map[string]bool{}
	for _, d := range violationDiags(b) {
		violating[d.Path] = true
	}
	for p := range files {
		if p != "index.md" && !violating[p] {
			t.Errorf("%s: no violation; the case needs one", p)
		}
	}
	assertWarnings(t, b, nil)
	assertConceptIDs(t, b, []string{})
}
