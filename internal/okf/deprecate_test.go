package okf_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// Deprecate の決定 D68、D69。Deprecate は SetField(status, "deprecated") の後に SetField(superseded_by, パス) を
// かけたものと同じで、両方を書けるときだけ結果を返す。パスが空なら superseded_by には触らない。
// 期待の出力は「足す行と置き換える値のほかは、コメントも空行も改行もそのまま」(D47〜D50)から手で導いた。
// 新しいキーは閉じの --- の直前(... の行があればその直前)に、status、superseded_by の順で足す(D49)。

const (
	// statusDeprecated は okf が書く status の行。
	statusDeprecated = `status: "deprecated"`
	// marginPath は置き換え先のパスの値。marginLine は okf が書く superseded_by の行。
	marginPath = "/metrics/margin.md"
	marginLine = `superseded_by: "/metrics/margin.md"`
)

// deprecateCase は Deprecate の成功のケース。path は渡すパスの値で、want は期待の出力のバイト列。
type deprecateCase struct {
	name, src, path, want string
}

// status がない: status の行を足す。パスがあり superseded_by もなければ、その後ろに superseded_by の行を足す。
var deprecateAbsentCases = []deprecateCase{
	{
		name: "the example of the design",
		src:  "---\ntype: \"Metric\"\ntitle: \"Margin (old)\"\n---\n",
		path: marginPath,
		want: "---\ntype: \"Metric\"\ntitle: \"Margin (old)\"\n" + statusDeprecated + "\n" + marginLine + "\n---\n",
	},
	{
		name: "without a replacement",
		src:  "---\ntype: Metric\ntitle: T\n---\n" + setBody,
		want: "---\ntype: Metric\ntitle: T\n" + statusDeprecated + "\n---\n" + setBody,
	},
	{
		// D69: generated と verified は変えない。
		name: "generated and verified stay",
		src:  "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Revenue\"\n" + verifyLine + "\n---\n" + setBody,
		path: marginPath,
		want: "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Revenue\"\n" + verifyLine + "\n" +
			statusDeprecated + "\n" + marginLine + "\n---\n" + setBody,
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\ntitle: T\r\n---\r\n\r\n# Body\r\n",
		path: marginPath,
		want: "---\r\ntype: Metric\r\ntitle: T\r\n" + statusDeprecated + "\r\n" + marginLine + "\r\n---\r\n\r\n# Body\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  title: T\n---\n",
		path: marginPath,
		want: "---\n  type: Metric\n  title: T\n  " + statusDeprecated + "\n  " + marginLine + "\n---\n",
	},
	{
		name: "document end marker",
		src:  "---\ntype: Metric\n...\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\n" + statusDeprecated + "\n" + marginLine + "\n...\n---\n",
	},
	{
		name: "comments and a blank line",
		src:  "---\n# about the metric\ntype: Metric   # kind\n\ntitle: T\n# last comment\n---\n",
		path: marginPath,
		want: "---\n# about the metric\ntype: Metric   # kind\n\ntitle: T\n# last comment\n" + statusDeprecated + "\n" + marginLine + "\n---\n",
	},
	{
		name: "empty frontmatter",
		src:  "---\n---\n",
		want: "---\n" + statusDeprecated + "\n---\n",
	},
	{
		// Deprecate はパスの値を渡したまま書く。ルートからのパスにするのは DeprecateConcept(D68)。
		name: "a relative path is written as given",
		src:  "---\ntype: Metric\n---\n",
		path: "margin.md",
		want: "---\ntype: Metric\n" + statusDeprecated + "\nsuperseded_by: \"margin.md\"\n---\n",
	},
	{
		name: "a path with non-ASCII characters is written as given",
		src:  "---\ntype: Metric\n---\n",
		path: "/指標/売上.md",
		want: "---\ntype: Metric\n" + statusDeprecated + "\nsuperseded_by: \"/指標/売上.md\"\n---\n",
	},
	{
		name: "a percent-encoded path is written as given",
		src:  "---\ntype: Metric\n---\n",
		path: "/metrics/gross%20margin.md",
		want: "---\ntype: Metric\n" + statusDeprecated + "\nsuperseded_by: \"/metrics/gross%20margin.md\"\n---\n",
	},
	{
		// superseded_by はその場で置き換え、status は最後に足す。行末のコメントは残す(D49)。
		name: "superseded_by is there",
		src:  "---\ntype: Metric\nsuperseded_by: old.md # planned\ntitle: T\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\n" + marginLine + " # planned\ntitle: T\n" + statusDeprecated + "\n---\n",
	},
	{
		// パスがなければ superseded_by には触らない。リストのような書き換えられない形でも残す。
		name: "superseded_by is a list and no path is given",
		src:  "---\ntype: Metric\nsuperseded_by: [a.md, b.md]\n---\n",
		want: "---\ntype: Metric\nsuperseded_by: [a.md, b.md]\n" + statusDeprecated + "\n---\n",
	},
}

// status がある: 値のバイトだけを "deprecated" に置き換える(D49)。行末のコメントは残す。
var deprecateReplaceCases = []deprecateCase{
	{
		name: "stable with a comment",
		src:  "---\ntype: Metric\nstatus: stable # was the main margin\n---\n" + setBody,
		path: marginPath,
		want: "---\ntype: Metric\n" + statusDeprecated + " # was the main margin\n" + marginLine + "\n---\n" + setBody,
	},
	{
		name: "draft",
		src:  "---\ntype: Metric\nstatus: draft\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\ntitle: T\n---\n",
	},
	{
		name: "double-quoted stable",
		src:  "---\ntype: Metric\nstatus: \"stable\"\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\n---\n",
	},
	{
		name: "a word outside the vocabulary",
		src:  "---\ntype: Metric\nstatus: retired\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\n---\n",
	},
	{
		name: "empty value",
		src:  "---\ntype: Metric\nstatus:\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\ntitle: T\n---\n",
	},
	{
		name: "tilde",
		src:  "---\ntype: Metric\nstatus: ~\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\n---\n",
	},
	{
		name: "block scalar",
		src:  "---\ntype: Metric\nstatus: |\n  stable\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\ntitle: T\n---\n",
	},
	{
		name: "both keys are there",
		src:  "---\ntype: Metric\nstatus: stable\nsuperseded_by: \"/metrics/old.md\"   # next\ntitle: T\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\n" + statusDeprecated + "\n" + marginLine + "   # next\ntitle: T\n---\n",
	},
	{
		name: "superseded_by before status",
		src:  "---\ntype: Metric\nsuperseded_by: old.md\nstatus: draft\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\n" + marginLine + "\n" + statusDeprecated + "\n---\n",
	},
	{
		name: "quoted keys",
		src:  "---\ntype: Metric\n\"status\": stable\n'superseded_by': old.md\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\n\"status\": \"deprecated\"\n'superseded_by': \"/metrics/margin.md\"\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\nstatus: stable\r\nsuperseded_by: old.md\r\n---\r\n",
		path: marginPath,
		want: "---\r\ntype: Metric\r\n" + statusDeprecated + "\r\n" + marginLine + "\r\n---\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  status: stable\n---\n",
		path: marginPath,
		want: "---\n  type: Metric\n  " + statusDeprecated + "\n  " + marginLine + "\n---\n",
	},
	{
		// パスがなければ superseded_by には触らない。アンカーのある値も残す。
		name: "superseded_by with an anchor and no path",
		src:  "---\ntype: Metric\nstatus: stable\nsuperseded_by: &s /metrics/old.md\nx-copy: *s\n---\n",
		want: "---\ntype: Metric\n" + statusDeprecated + "\nsuperseded_by: &s /metrics/old.md\nx-copy: *s\n---\n",
	},
	{
		// status はすでに deprecated なので書き直さない(D47)。superseded_by だけを置き換える。
		name: "already deprecated, another replacement",
		src:  "---\ntype: Metric\nstatus: deprecated\nsuperseded_by: /metrics/old.md\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\nstatus: deprecated\n" + marginLine + "\n---\n",
	},
	{
		name: "already deprecated, a replacement is added",
		src:  "---\ntype: Metric\nstatus: 'deprecated'\n---\n",
		path: marginPath,
		want: "---\ntype: Metric\nstatus: 'deprecated'\n" + marginLine + "\n---\n",
	},
}

func TestDeprecate(t *testing.T) {
	t.Parallel()
	groups := map[string][]deprecateCase{"absent": deprecateAbsentCases, "replace": deprecateReplaceCases}
	for group, cases := range groups {
		for _, tc := range cases {
			t.Run(group+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				src := []byte(tc.src)
				got, err := okf.Deprecate(src, tc.path)
				if err != nil {
					t.Fatalf("Deprecate(%q): %v", tc.path, err)
				}
				if string(src) != tc.src {
					t.Errorf("Deprecate changed its input to %q", src)
				}
				if string(got) != tc.want {
					t.Fatalf("Deprecate(%q) =\n%q\nwant\n%q", tc.path, got, tc.want)
				}
				// 2 回目は、どちらの値も同じ文字列なので何もしない(設計「もう一度流しても同じ結果」)。
				again, err := okf.Deprecate(slices.Clone(got), tc.path)
				if err != nil || !bytes.Equal(again, got) {
					t.Errorf("Deprecate a second time = %q, %v; want the first output", again, err)
				}
			})
		}
	}
}

// すでに deprecated で、置き換え先も同じ文字列なら、書き方を問わず何もしない(D47)。パスがなければ
// superseded_by は見ない。
func TestDeprecateUnchanged(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, src, path string }{
		{"plain", "---\ntype: Metric\nstatus: deprecated\n---\n" + setBody, ""},
		{"double-quoted, with the replacement", "---\ntype: Metric\nstatus: \"deprecated\"\nsuperseded_by: \"/metrics/margin.md\"\n---\n", marginPath},
		{"plain, with comments", "---\ntype: Metric\nstatus: deprecated # since 2026\nsuperseded_by: /metrics/margin.md # moved\n---\n", marginPath},
		{"single-quoted", "---\ntype: Metric\nstatus: 'deprecated'\nsuperseded_by: '/metrics/margin.md'\n---\n", marginPath},
		{"tagged as a string", "---\ntype: Metric\nstatus: !!str deprecated\n---\n", ""},
		{"any superseded_by without a path", "---\ntype: Metric\nstatus: deprecated\nsuperseded_by: [a.md, b.md]\n---\n", ""},
		{"CRLF", "---\r\ntype: Metric\r\nstatus: deprecated\r\nsuperseded_by: /metrics/margin.md\r\n---\r\n", marginPath},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := okf.Deprecate([]byte(tt.src), tt.path)
			if err != nil || string(got) != tt.src {
				t.Errorf("Deprecate(%q) = %q, %v; want the input unchanged", tt.path, got, err)
			}
		})
	}
}

// 断る場合は、番兵の error を返し、結果を返さない。superseded_by を書けなければ、status だけなら書けても
// 何も返さない(設計「status だけが変わった状態は残りません」)。
func TestDeprecateRefuses(t *testing.T) {
	t.Parallel()
	const concept = "---\ntype: Metric\nstatus: stable\n---\n"
	invalidValue := []error{okf.ErrInvalidValue}
	tests := []struct {
		name, src, path string
		want            []error
	}{
		// frontmatter のブロックがない(okf set と同じ)。
		{"no frontmatter", "# Title\n", marginPath, noFrontmatter},
		{"empty input", "", "", noFrontmatter},
		{"byte order mark", "\uFEFF---\ntype: Metric\n---\n", "", noFrontmatter},
		{"no closing line", "---\ntype: Metric\n", "", noFrontmatter},
		// okf set が断る形(D48)。
		{"flow mapping frontmatter", "---\n{type: Metric, status: stable}\n---\n", "", notEditable},
		{"flow mapping frontmatter with a path", "---\n{type: Metric}\n---\n", marginPath, notEditable},
		{"invalid YAML", "---\ntype: [unclosed\n---\n", "", notEditable},
		{"not a mapping", "---\n- type\n---\n", "", notEditable},
		{"duplicate status", "---\ntype: Metric\nstatus: stable\nstatus: draft\n---\n", "", notEditable},
		{"duplicate superseded_by", "---\ntype: Metric\nsuperseded_by: a.md\nsuperseded_by: b.md\n---\n", marginPath, notEditable},
		{"status is a flow list", "---\ntype: Metric\nstatus: [stable]\n---\n", "", notEditable},
		{"status is a block list", "---\ntype: Metric\nstatus:\n  - stable\n---\n", marginPath, notEditable},
		{"status is a mapping", "---\ntype: Metric\nstatus: { value: stable }\n---\n", "", notEditable},
		{"status has an anchor", "---\ntype: Metric\nstatus: &s stable\nx-copy: *s\n---\n", "", notEditable},
		{"status deprecated with an anchor", "---\ntype: Metric\nstatus: &s deprecated\nx-copy: *s\n---\n", "", notEditable},
		// status は書けるが superseded_by を書けない。1 回の書き込みなので、どちらも書かない。
		{"superseded_by is a list", "---\ntype: Metric\nsuperseded_by: [a.md]\n---\n", marginPath, notEditable},
		{"superseded_by is a block mapping", "---\ntype: Metric\nstatus: stable\nsuperseded_by:\n  path: a.md\n---\n", marginPath, notEditable},
		{"superseded_by has an anchor", "---\ntype: Metric\nstatus: stable\nsuperseded_by: &p /metrics/old.md\nx-copy: *p\n---\n", marginPath, notEditable},
		// パスの値は URI 参照として正しいこと(D35、okf set と同じ)。
		{"path with a space", concept, "/metrics/gross margin.md", invalidValue},
		{"path with a bad percent-encoding", concept, "/metrics/100%.md", invalidValue},
		{"path with a newline", concept, "/a\nb.md", invalidValue},
		{"path with a double quote", concept, `/a"b.md`, invalidValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := []byte(tt.src)
			got, err := okf.Deprecate(in, tt.path)
			assertRefused(t, got, err, tt.want)
			if string(in) != tt.src {
				t.Errorf("Deprecate changed its input")
			}
		})
	}
}
