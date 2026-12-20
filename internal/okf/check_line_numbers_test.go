package okf_test

import "testing"

// D05: ファイルの行末は LF と CRLF だけ。YAML 1.2 は CR だけも行末とするが、
// 診断の行はファイルの行で数える(D10 の行は 2 つ目のキーのファイルの行)。
func TestCheckD05LineNumbersCountOnlyLineFeeds(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{
			name:  "lone CR between keys",
			files: map[string]string{"a.md": "---\ntype: Metric\rtitle: A\rtitle: B\n---\n"},
			want:  []wantDiag{duplicateKey("a.md", 2, "title")},
		},
		{
			name:  "CRLF and lone CR together",
			files: map[string]string{"a.md": "---\r\ntype: Metric\r\r\ntitle: A\r\ntitle: B\r\n---\r\n"},
			want:  []wantDiag{duplicateKey("a.md", 4, "title")},
		},
	})
}
