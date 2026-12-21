package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// ステップ 3 の外部レビューで見つけた穴(設計 5.1 規則 4 により、凍結した表を伸ばさず新しいファイルに書く)。

// D13 はバンドルルートの index.md の frontmatter(§8.1)にもかかる。文字列でないスカラーとリスト・マッピングは
// malformed-value。サブディレクトリの index.md は違反なので、値を読まず警告もしない。
func TestWarnRootMetadataNotString(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "root index.md",
		files: map[string]string{
			"index.md": "---\nokf_version: 0.3\ntitle: [Acme]\ndescription: \"Tables.\"\nlicense: !custom x\n---\n",
		},
		want: []wantDiag{
			{Path: "index.md", Line: 2, Code: okf.CodeMalformedValue, Message: `okf_version "0.3" is not a string`},
			malformed("index.md", 3),
			malformed("index.md", 5),
		},
	}})
}

// 値が alias なら、警告の行は alias を書いた行(設計 2.3 の「値の行」「エントリの行」)。アンカーを定義した行ではない。
func TestWarnAliasLine(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "aliased values and entries",
		files: map[string]string{
			"a.md": "---\ntype: Reference\nx-date: &bad soon\nx-src: &src { id: s }\n" +
				"stale_after: *bad\nsources:\n  - *src\n---\n",
		},
		want: []wantDiag{
			{Path: "a.md", Line: 5, Code: okf.CodeMalformedValue, Message: `stale_after "soon" is not an RFC 3339 date or date-time`},
			{Path: "a.md", Line: 7, Code: okf.CodeMissingRequiredKey, Message: "sources[0] has no resource; ignored"},
		},
	}})
}

// REQUIRED のキーがなくて捨てるエントリでも、ほかの値の問題を同じ回に警告する(1 回の check で直す箇所がすべてわかる)。
func TestWarnIgnoredEntryValues(t *testing.T) {
	t.Parallel()
	runWarnCases(t, []warnCase{{
		name: "entries without a required key",
		files: map[string]string{
			"a.md": "---\ntype: Reference\n" +
				"sources: [{ id: s, usage_count: -1 }]\n" +
				"parameters: [{ name: p, required: \"true\" }]\n" +
				"---\n",
		},
		want: []wantDiag{
			{Path: "a.md", Line: 3, Code: okf.CodeMalformedValue, Message: `sources[0].usage_count "-1" is not a non-negative integer`},
			{Path: "a.md", Line: 3, Code: okf.CodeMissingRequiredKey, Message: "sources[0] has no resource; ignored"},
			{Path: "a.md", Line: 4, Code: okf.CodeMalformedValue, Message: `parameters[0].required "true" is not a boolean`},
			{Path: "a.md", Line: 4, Code: okf.CodeMissingRequiredKey, Message: "parameters[0] has no type; ignored"},
		},
	}, {
		// verified の事象は by と at の 2 つが REQUIRED。欠けたキーをすべて警告する。
		name: "verified events",
		files: map[string]string{
			"a.md": "---\ntype: Reference\nverified:\n  - { by: \"human:a\" }\n  - { at: soon }\n---\n",
		},
		want: []wantDiag{
			{Path: "a.md", Line: 4, Code: okf.CodeMissingRequiredKey, Message: "verified[0] has no at; ignored"},
			{Path: "a.md", Line: 5, Code: okf.CodeMalformedValue, Message: `verified[1].at "soon" is not an RFC 3339 date or date-time`},
			{Path: "a.md", Line: 5, Code: okf.CodeMissingRequiredKey, Message: "verified[1] has no by; ignored"},
		},
	}})
}
