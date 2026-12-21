package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// D12: 日付見出しかは見出しの本文(インラインの書式を除いた文字)で決める。
// 強調やエスケープで書いた日付も日付見出しで、文の見出しも本文で書く。
func TestCheckD12LogHeadingText(t *testing.T) {
	t.Parallel()
	runDecisionCases(t, []decisionCase{
		{
			name:  "strong emphasis around a date that is not YYYY-MM-DD",
			files: map[string]string{"log.md": "# Log\n\n## **2026/05/22**\n* x.\n"},
			want:  []wantDiag{badDate("log.md", 3, "2026/05/22")},
		},
		{
			name:  "emphasized YYYY-MM-DD dates take part in the order",
			files: map[string]string{"log.md": "# Log\n\n## *2026-05-01*\n* x.\n\n## 2026\\-05\\-10\n* y.\n"},
			want: []wantDiag{{
				Path: "log.md", Line: 6, Code: okf.CodeLogDateOrder,
				Message: `date heading "2026-05-10" comes after the older "2026-05-01"`,
			}},
		},
	})
}
