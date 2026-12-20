package okf_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// SetField の決定 D47〜D50 と設計 3.11。期待の出力は「変えるのは値のバイト列だけ。キーが新しければ
// 閉じの --- の直前に 1 行足すだけ」から手で導いた。

// setBody は frontmatter の後ろの本文。--- の行を含むので、閉じの区切りを取り違えると本文が変わる。
const setBody = "\n# Body\n\nText.\n---\nMore text.\n"

// setFieldCase は SetField の成功のケース。want は期待の出力のバイト列。
type setFieldCase struct {
	name, src, key, value, want string
}

var setFieldReplaceCases = []setFieldCase{
	{
		name: "plain value", key: "title", value: "New title",
		src:  "---\ntype: Reference\ntitle: Old title\n---\n" + setBody,
		want: "---\ntype: Reference\ntitle: \"New title\"\n---\n" + setBody,
	},
	{
		name: "the type", key: "type", value: "Metric",
		src:  "---\ntype: Reference\n---\n" + setBody,
		want: "---\ntype: \"Metric\"\n---\n" + setBody,
	},
	{
		name: "double-quoted key", key: "title", value: "New",
		src:  "---\ntype: Reference\n\"title\": Old\n---\n" + setBody,
		want: "---\ntype: Reference\n\"title\": \"New\"\n---\n" + setBody,
	},
	{
		name: "single-quoted key", key: "title", value: "New",
		src:  "---\ntype: Reference\n'title': Old\n---\n",
		want: "---\ntype: Reference\n'title': \"New\"\n---\n",
	},
	{
		name: "tagged key", key: "title", value: "New",
		src:  "---\ntype: Reference\n!!str title: Old\n---\n",
		want: "---\ntype: Reference\n!!str title: \"New\"\n---\n",
	},
	{
		name: "single-quoted value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: 'Old'\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\n---\n",
	},
	{
		name: "double-quoted value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: \"Old\"\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\n---\n",
	},
	{
		// 独自のタグは値の一部。残すと文字列にならない。
		name: "custom-tagged value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: !custom Old\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\n---\n",
	},
	{
		name: "comment after the value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: Old title   # shown in lists\n---\n" + setBody,
		want: "---\ntype: Reference\ntitle: \"New\"   # shown in lists\n---\n" + setBody,
	},
	{
		name: "empty value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle:\nx-acme: kept\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\nx-acme: kept\n---\n",
	},
	{
		name: "tilde value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: ~\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\n---\n",
	},
	{
		name: "null value with a comment", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: null # unset\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\" # unset\n---\n",
	},
	{
		name: "literal block scalar", key: "description", value: "New",
		src:  "---\ntype: Reference\ndescription: |\n  line one\n  line two\ntitle: T\n---\n" + setBody,
		want: "---\ntype: Reference\ndescription: \"New\"\ntitle: T\n---\n" + setBody,
	},
	{
		name: "folded block scalar before the closing line", key: "description", value: "New",
		src:  "---\ntype: Reference\ndescription: >-\n  folded\n  text\n---\n" + setBody,
		want: "---\ntype: Reference\ndescription: \"New\"\n---\n" + setBody,
	},
	{
		// D49: 値の後ろの、キーの列にあるコメントの行と空行は値に含めない。値の中の空行は値の一部。
		name: "block scalar followed by a blank line and a comment", key: "description", value: "New",
		src:  "---\ntype: Reference\ndescription: |\n  line one\n\n  line three\n\n# about the title\ntitle: T\n---\n",
		want: "---\ntype: Reference\ndescription: \"New\"\n\n# about the title\ntitle: T\n---\n",
	},
	{
		// 最後の改行を持つ "New\n" は "New" と違う文字列なので置き換える。
		name: "block scalar that keeps a final newline", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: |\n  New\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\n---\n",
	},
	{
		name: "multi-line double-quoted value", key: "title", value: "New",
		src:  "---\ntype: Reference\ntitle: \"first\n  second\"\nx-acme: kept\n---\n",
		want: "---\ntype: Reference\ntitle: \"New\"\nx-acme: kept\n---\n",
	},
	{
		name: "multi-line plain value", key: "description", value: "New",
		src:  "---\ntype: Reference\ndescription: first\n  second\nx-acme: kept\n---\n",
		want: "---\ntype: Reference\ndescription: \"New\"\nx-acme: kept\n---\n",
	},
	{
		name: "CRLF", key: "title", value: "New",
		src:  "---\r\ntype: Reference\r\ntitle: Old # c\r\n---\r\n\r\n# Body\r\n",
		want: "---\r\ntype: Reference\r\ntitle: \"New\" # c\r\n---\r\n\r\n# Body\r\n",
	},
	{
		name: "CRLF block scalar", key: "description", value: "New",
		src:  "---\r\ntype: Reference\r\ndescription: |\r\n  a\r\n  b\r\ntitle: T\r\n---\r\n",
		want: "---\r\ntype: Reference\r\ndescription: \"New\"\r\ntitle: T\r\n---\r\n",
	},
	{
		name: "indented mapping", key: "title", value: "New",
		src:  "---\n  type: Reference\n  title: T\n---\n",
		want: "---\n  type: Reference\n  title: \"New\"\n---\n",
	},
	{
		// D48 が断るのは、設定する値にアンカーがあるときだけ。
		name: "anchor on another key", key: "title", value: "New",
		src:  "---\ntype: Reference\nx-a: &a shared\nx-b: *a\ntitle: Old\n---\n",
		want: "---\ntype: Reference\nx-a: &a shared\nx-b: *a\ntitle: \"New\"\n---\n",
	},
	{
		// D63: generated はほかのキーを変えても変わらない。
		name: "generated is kept", key: "title", value: "New",
		src:  "---\ntype: Metric\ngenerated: { by: \"human:alice\", at: \"2026-09-01T00:00:00Z\" }\ntitle: Old\n---\n",
		want: "---\ntype: Metric\ngenerated: { by: \"human:alice\", at: \"2026-09-01T00:00:00Z\" }\ntitle: \"New\"\n---\n",
	},
	{
		// D47: 今の値が文字列でなければ、同じ文字の並びでも置き換える。
		name: "integer that looks like the value", key: "x-acme-n", value: "42",
		src:  "---\ntype: Reference\nx-acme-n: 42\n---\n",
		want: "---\ntype: Reference\nx-acme-n: \"42\"\n---\n",
	},
	{
		name: "float that looks like the value", key: "okf_version", value: "0.3",
		src:  "---\nokf_version: 0.3\n---\n",
		want: "---\nokf_version: \"0.3\"\n---\n",
	},
	{
		name: "status", key: "status", value: "deprecated",
		src:  "---\ntype: Reference\nstatus: draft\n---\n",
		want: "---\ntype: Reference\nstatus: \"deprecated\"\n---\n",
	},
	{
		name: "stale_after date-time with an offset", key: "stale_after", value: "2026-12-31T00:00:00+09:00",
		src:  "---\ntype: Reference\nstale_after: \"2026-01-01\"\n---\n",
		want: "---\ntype: Reference\nstale_after: \"2026-12-31T00:00:00+09:00\"\n---\n",
	},
}

var setFieldAppendCases = []setFieldCase{
	{
		name: "new key before the closing line", key: "description", value: "One line.",
		src:  "---\ntype: Reference\ntitle: T\n---\n" + setBody,
		want: "---\ntype: Reference\ntitle: T\ndescription: \"One line.\"\n---\n" + setBody,
	},
	{
		name: "CRLF", key: "title", value: "New",
		src:  "---\r\ntype: Reference\r\n---\r\n\r\n# Body\r\n",
		want: "---\r\ntype: Reference\r\ntitle: \"New\"\r\n---\r\n\r\n# Body\r\n",
	},
	{
		name: "indented mapping", key: "description", value: "New",
		src:  "---\n  type: Reference\n  title: T\n---\n",
		want: "---\n  type: Reference\n  title: T\n  description: \"New\"\n---\n",
	},
	{
		name: "document end marker", key: "title", value: "New",
		src:  "---\ntype: Reference\n...\n---\n" + setBody,
		want: "---\ntype: Reference\ntitle: \"New\"\n...\n---\n" + setBody,
	},
	{
		name: "comment before the closing line", key: "title", value: "New",
		src:  "---\ntype: Reference\n# trailing note\n---\n",
		want: "---\ntype: Reference\n# trailing note\ntitle: \"New\"\n---\n",
	},
	{
		name: "block scalar before the closing line", key: "title", value: "New",
		src:  "---\ntype: Reference\ndescription: |\n  line one\n---\n",
		want: "---\ntype: Reference\ndescription: |\n  line one\ntitle: \"New\"\n---\n",
	},
	{
		// D09: 空の frontmatter は空のマッピング。
		name: "empty frontmatter", key: "type", value: "Reference",
		src:  "---\n---\n" + setBody,
		want: "---\ntype: \"Reference\"\n---\n" + setBody,
	},
	{
		name: "nested key of the same name", key: "title", value: "New",
		src:  "---\ntype: Reference\nx-acme:\n  title: Inner\n---\n",
		want: "---\ntype: Reference\nx-acme:\n  title: Inner\ntitle: \"New\"\n---\n",
	},
	{
		name: "newline in the value", key: "description", value: "line one\nline two",
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\ndescription: \"line one\\nline two\"\n---\n",
	},
	{
		name: "quote and backslash in the value", key: "title", value: `say "hi" \o/`,
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\ntitle: \"say \\\"hi\\\" \\\\o/\"\n---\n",
	},
	{
		name: "YAML indicators in the value", key: "title", value: "[x] {y} 'z' a: b # c",
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\ntitle: \"[x] {y} 'z' a: b # c\"\n---\n",
	},
	{
		name: "value that looks like a boolean", key: "x-acme-flag", value: "true",
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\nx-acme-flag: \"true\"\n---\n",
	},
	{
		name: "stale_after date", key: "stale_after", value: "2026-12-31",
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\nstale_after: \"2026-12-31\"\n---\n",
	},
	{
		name: "percent-encoded resource", key: "resource", value: "my%20concept.md",
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\nresource: \"my%20concept.md\"\n---\n",
	},
	{
		name: "superseded_by from the root", key: "superseded_by", value: "/metrics/revenue.md#definition",
		src:  "---\ntype: Reference\nstatus: deprecated\n---\n",
		want: "---\ntype: Reference\nstatus: deprecated\nsuperseded_by: \"/metrics/revenue.md#definition\"\n---\n",
	},
	{
		name: "computation URL", key: "computation", value: "https://example.com/q.sql",
		src:  "---\ntype: Attested Computation\n---\n",
		want: "---\ntype: Attested Computation\ncomputation: \"https://example.com/q.sql\"\n---\n",
	},
	{
		// D48 の構造を持つ家族に tags は入っていない。1 つのスカラーは要素 1 つのリスト(§11.2 規則 2)。
		name: "tags as one string", key: "tags", value: "finance",
		src:  "---\ntype: Reference\n---\n",
		want: "---\ntype: Reference\ntags: \"finance\"\n---\n",
	},
}

// 新しいキーの書き方(設計 3.11): 英字で始まり英数字と _ - . だけからなり、core schema で文字列になる
// キーは引用符なし。ほかは二重引用符。
func setFieldKeyCases() []setFieldCase {
	keys := []struct {
		name, key, written string
	}{
		{"letters digits and punctuation", "x-acme.owner_2", `x-acme.owner_2`},
		{"Yes is a string in the core schema", "Yes", `Yes`},
		{"true is a boolean", "true", `"true"`},
		{"True is a boolean", "True", `"True"`},
		{"null", "null", `"null"`},
		{"NULL", "NULL", `"NULL"`},
		{"starts with a digit", "1st", `"1st"`},
		{"starts with a hyphen", "-x", `"-x"`},
		{"contains a space", "my key", `"my key"`},
		{"contains a slash", "a/b", `"a/b"`},
	}
	cases := make([]setFieldCase, len(keys))
	for i, k := range keys {
		cases[i] = setFieldCase{
			name: k.name, key: k.key, value: "v",
			src:  "---\ntype: Reference\n---\n",
			want: "---\ntype: Reference\n" + k.written + ": \"v\"\n---\n",
		}
	}
	return cases
}

func TestSetFieldReplacesTheValue(t *testing.T) { runSetFieldCases(t, setFieldReplaceCases) }

func TestSetFieldAppendsAKey(t *testing.T) { runSetFieldCases(t, setFieldAppendCases) }

func TestSetFieldKeyQuoting(t *testing.T) { runSetFieldCases(t, setFieldKeyCases()) }

// runSetFieldCases は、出力が want とバイト列で一致し、2 回かけても同じで、入力を変えないことを確かめる。
func runSetFieldCases(t *testing.T, cases []setFieldCase) {
	t.Helper()
	t.Parallel()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			src := []byte(tc.src)
			out, err := okf.SetField(src, tc.key, tc.value)
			if err != nil {
				t.Fatalf("SetField(%q, %q): %v", tc.key, tc.value, err)
			}
			if string(src) != tc.src {
				t.Errorf("SetField changed its input to %q", src)
			}
			if string(out) != tc.want {
				t.Fatalf("SetField(%q, %q) =\n%q\nwant\n%q", tc.key, tc.value, out, tc.want)
			}
			again, err := okf.SetField(out, tc.key, tc.value)
			if err != nil || !bytes.Equal(again, out) {
				t.Errorf("SetField a second time = %q, %v; want the first output unchanged", again, err)
			}
		})
	}
}

// D47: 今の値が同じ文字列なら、ファイルを変えない(書き方は問わない)。
func TestSetFieldSameStringIsUnchanged(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, src, key, value string }{
		{"double-quoted", "---\ntype: Reference\ntitle: \"New\"\n---\n" + setBody, "title", "New"},
		{"plain", "---\ntype: Reference\ntitle: New\n---\n", "title", "New"},
		{"single-quoted with a comment", "---\ntype: Reference\ntitle: 'New' # c\n---\n", "title", "New"},
		{"tagged as a string", "---\ntype: Reference\ntitle: !!str New\n---\n", "title", "New"},
		{"quoted key", "---\ntype: Reference\n\"title\": New\n---\n", "title", "New"},
		{"block scalar", "---\ntype: Reference\ndescription: |-\n  line one\n  line two\n---\n", "description", "line one\nline two"},
		{"escaped newline", "---\ntype: Reference\ndescription: \"line one\\nline two\"\n---\n", "description", "line one\nline two"},
		{"string that looks like a number", "---\nokf_version: \"0.3\"\n---\n", "okf_version", "0.3"},
		{"CRLF", "---\r\ntype: Reference\r\ntitle: New\r\n---\r\n", "title", "New"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, err := okf.SetField([]byte(tt.src), tt.key, tt.value)
			if err != nil || string(out) != tt.src {
				t.Errorf("SetField(%q, %q) = %q, %v; want the input unchanged", tt.key, tt.value, out, err)
			}
		})
	}
}

// 断る場合ごとの番兵の error(設計 2.2、D48)。
func TestSetFieldRefusals(t *testing.T) {
	t.Parallel()
	const concept = "---\ntype: Reference\ntitle: Old\n---\n"
	tests := []struct {
		name, src, key, value string
		want                  error
	}{
		// frontmatter のブロックがない(§4、D06、D08)。
		{"empty input", "", "title", "New", okf.ErrNoFrontmatter},
		{"no frontmatter", "# Title\n\nText.\n", "title", "New", okf.ErrNoFrontmatter},
		{"byte order mark", "\uFEFF" + concept, "title", "New", okf.ErrNoFrontmatter},
		{"no closing line", "---\ntype: Reference\ntitle: Old\n", "title", "New", okf.ErrNoFrontmatter},
		{"opening line with a trailing space", "--- \ntype: Reference\n---\n", "title", "New", okf.ErrNoFrontmatter},
		{"text before the opening line", "Text\n" + concept, "title", "New", okf.ErrNoFrontmatter},

		// D48: YAML のマッピングとして読めない。
		{"invalid YAML", "---\ntype: [unclosed\n---\n", "title", "New", okf.ErrNotEditable},
		{"sequence", "---\n- a\n- b\n---\n", "title", "New", okf.ErrNotEditable},
		{"scalar", "---\njust text\n---\n", "title", "New", okf.ErrNotEditable},
		{"null document", "---\nnull\n---\n", "title", "New", okf.ErrNotEditable},
		{"two documents", "---\ntype: Reference\n...\ntitle: Old\n---\n", "description", "New", okf.ErrNotEditable},
		{"invalid UTF-8", "---\ntype: Reference\ntitle: \xff\n---\n", "description", "New", okf.ErrNotEditable},
		// D48: トップレベルがフロー形式のマッピング。
		{"flow mapping, existing key", "---\n{type: Reference, title: Old}\n---\n", "title", "New", okf.ErrNotEditable},
		{"flow mapping, new key", "---\n{type: Reference}\n---\n", "description", "New", okf.ErrNotEditable},
		// D48: 値にアンカーがある。
		{"anchor", "---\ntype: Reference\ntitle: &t Old\n---\n", "title", "New", okf.ErrNotEditable},
		{"anchor with an alias", "---\ntype: Reference\ntitle: &t Old\nx-acme: *t\n---\n", "title", "New", okf.ErrNotEditable},
		// D48: キーが重複している(core schema で同じキー)。
		{"duplicate key", "---\ntype: Reference\ntitle: A\ntitle: B\n---\n", "title", "New", okf.ErrNotEditable},
		{"duplicate key written two ways", "---\ntype: Reference\ntitle: A\n\"title\": B\n---\n", "title", "New", okf.ErrNotEditable},
		// D48: 今の値がリストかマッピング。
		{"flow list", "---\ntype: Reference\ntags: [a, b]\n---\n", "tags", "c", okf.ErrNotEditable},
		{"block list", "---\ntype: Reference\ntags:\n  - a\n---\n", "tags", "c", okf.ErrNotEditable},
		{"block mapping", "---\ntype: Reference\nx-acme:\n  k: v\n---\n", "x-acme", "v", okf.ErrNotEditable},
		{"flow mapping value", "---\ntype: Reference\nx-acme: {k: v}\n---\n", "x-acme", "v", okf.ErrNotEditable},

		// D48、設計 2.2: 値が規則に合わない。
		{"empty type", concept, "type", "", okf.ErrInvalidValue},
		{"empty type on a file without type", "---\ntitle: Old\n---\n", "type", "", okf.ErrInvalidValue},
		{"stale_after word", concept, "stale_after", "soon", okf.ErrInvalidValue},
		{"stale_after month 13", concept, "stale_after", "2026-13-01", okf.ErrInvalidValue},
		{"stale_after without an offset", concept, "stale_after", "2026-09-01T00:00:00", okf.ErrInvalidValue},
		{"stale_after lowercase t and z", concept, "stale_after", "2026-09-01t00:00:00z", okf.ErrInvalidValue}, // D22
		{"stale_after replacing a valid value", "---\ntype: Reference\nstale_after: \"2026-01-01\"\n---\n", "stale_after", "next week", okf.ErrInvalidValue},
		// D48、D35: トップレベルのパスフィールドの値は URI 参照として正しいこと。
		{"resource with a space", concept, "resource", "my concept.md", okf.ErrInvalidValue},
		{"superseded_by with a bad percent-encoding", concept, "superseded_by", "100%.md", okf.ErrInvalidValue},
		{"computation with a double quote", concept, "computation", `query"1".sql`, okf.ErrInvalidValue},
		{"resource with angle brackets", concept, "resource", "a<b>.md", okf.ErrInvalidValue},
		{"resource with a backslash", concept, "resource", `a\b.md`, okf.ErrInvalidValue},
		{"resource with a caret", concept, "resource", "a^b.md", okf.ErrInvalidValue},
		{"resource with a backquote", concept, "resource", "a`b.md", okf.ErrInvalidValue},
		{"resource with braces", concept, "resource", "a{b}.md", okf.ErrInvalidValue},
		{"resource with a bar", concept, "resource", "a|b.md", okf.ErrInvalidValue},
		{"resource with a tab", concept, "resource", "a\tb.md", okf.ErrInvalidValue},
		{"superseded_by with a newline", concept, "superseded_by", "a\nb.md", okf.ErrInvalidValue},
		{"replacing an existing resource", "---\ntype: Reference\nresource: ok.md\n---\n", "resource", "not ok.md", okf.ErrInvalidValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := []byte(tt.src)
			out, err := okf.SetField(src, tt.key, tt.value)
			if !errors.Is(err, tt.want) {
				t.Errorf("SetField(%q, %q) = %q, %v; want %v", tt.key, tt.value, out, err, tt.want)
			}
			if string(src) != tt.src {
				t.Errorf("SetField changed its input to %q", src)
			}
		})
	}
}

// D48: 構造を持つ家族のキーは、今の値がなくても断る。番兵は ErrNotEditable か ErrInvalidValue
// (設計 2.2 の表はどちらの行にもこの場合を挙げていないので、どちらかは問わない)。
func TestSetFieldRefusesStructuredKeys(t *testing.T) {
	t.Parallel()
	keys := []string{"generated", "verified", "sources", "parameters", "executor", "attester", "usage_window"}
	srcs := map[string]string{
		"absent":         "---\ntype: Reference\n---\n",
		"string present": "---\ntype: Reference\nKEY: old\n---\n",
	}
	for _, key := range keys {
		for name, src := range srcs {
			t.Run(key+"/"+name, func(t *testing.T) {
				t.Parallel()
				in := bytes.ReplaceAll([]byte(src), []byte("KEY"), []byte(key))
				out, err := okf.SetField(in, key, "value")
				if !errors.Is(err, okf.ErrNotEditable) && !errors.Is(err, okf.ErrInvalidValue) {
					t.Errorf("SetField(%q) = %q, %v; want ErrNotEditable or ErrInvalidValue", key, out, err)
				}
			})
		}
	}
}

// D35: パスフィールドの値の ASCII でない文字は、そのまま受け入れる(IRI)。値は書いた文字列のまま読める。
func TestSetFieldAcceptsNonASCIIPaths(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"resource", "superseded_by", "computation"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			const value = "/metrics/売上.md"
			out, err := okf.SetField([]byte("---\ntype: Reference\n---\n"), key, value)
			if err != nil {
				t.Fatalf("SetField(%q, %q): %v", key, value, err)
			}
			if got, ok := topLevelString(t, out, key); !ok || got != value {
				t.Errorf("%s = %q (string %t), want %q", key, got, ok, value)
			}
		})
	}
}

// setConceptRoot は SetConceptField を試すバンドル。
var setConceptRoot = map[string]string{
	"index.md":           rootIndex,
	"metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md)\n",
	"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue # shown in lists\n---\n\n# Definition\n",
	"report.md.md":       "---\ntype: Reference\n---\n",
	"README.md":          "# Readme\n",
}

// SetConceptField は概念のファイルに SetField をかけて書き換え、変わったかを返す(設計 1.2)。
// 同じ値なら書かず、changed は false。ほかのファイルは変えず、一時ファイルも残さない(D55)。
func TestSetConceptField(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, setConceptRoot)
	before := snapshotTree(t, root)

	changed, err := okf.SetConceptField(root, "metrics/revenue", "title", "Recognized revenue")
	if err != nil || !changed {
		t.Fatalf("SetConceptField = %t, %v; want true, nil", changed, err)
	}
	after := withFiles(before, map[string]string{
		"metrics/revenue.md": "---\ntype: Metric\ntitle: \"Recognized revenue\" # shown in lists\n---\n\n# Definition\n",
	})
	assertTree(t, root, after)

	changed, err = okf.SetConceptField(root, "metrics/revenue", "title", "Recognized revenue")
	if err != nil || changed {
		t.Errorf("SetConceptField with the same value = %t, %v; want false, nil", changed, err)
	}
	assertTree(t, root, after)
}

// ID は Read が見つけた概念の ID と完全一致で探す。report.md.md の概念の ID は report.md(設計 1.2、D51)。
func TestSetConceptFieldDoubleMDSuffix(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, setConceptRoot)
	before := snapshotTree(t, root)

	changed, err := okf.SetConceptField(root, "report.md", "title", "Report")
	if err != nil || !changed {
		t.Fatalf("SetConceptField(report.md) = %t, %v; want true, nil", changed, err)
	}
	assertTree(t, root, withFiles(before, map[string]string{"report.md.md": "---\ntype: Reference\ntitle: \"Report\"\n---\n"}))
}

// 概念でない ID は ErrNoConcept。ID の規則 D51 はかけないので ErrInvalidID ではない(設計 1.2)。
// 断ったときは何も書かない。
func TestSetConceptFieldNoConcept(t *testing.T) {
	t.Parallel()
	ids := []string{
		"metrics/nope",
		"metrics/revenue.md",
		"README",
		"index",
		"metrics/index",
		"",
		"/metrics/revenue",
		"./metrics/revenue",
		"metrics/../metrics/revenue",
		"Metrics/Revenue",
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, setConceptRoot)
			before := snapshotTree(t, root)

			changed, err := okf.SetConceptField(root, id, "title", "New")
			if !errors.Is(err, okf.ErrNoConcept) || errors.Is(err, okf.ErrInvalidID) || changed {
				t.Errorf("SetConceptField(%q) = %t, %v; want false, ErrNoConcept", id, changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// SetField が断る値は、ファイルを変えずに同じ番兵で断る。
func TestSetConceptFieldRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		key, value string
		want       error
	}{
		{"type", "", okf.ErrInvalidValue},
		{"stale_after", "soon", okf.ErrInvalidValue},
		{"resource", "my concept.md", okf.ErrInvalidValue},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, setConceptRoot)
			before := snapshotTree(t, root)

			changed, err := okf.SetConceptField(root, "metrics/revenue", tt.key, tt.value)
			if !errors.Is(err, tt.want) || changed {
				t.Errorf("SetConceptField(%q, %q) = %t, %v; want false, %v", tt.key, tt.value, changed, err, tt.want)
			}
			assertTree(t, root, before)
		})
	}
}
