package okf_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// ステップ 2 のレビューで見つかった読み方の誤り。

// 数値文字参照は CommonMark では 10 進数。先頭の 0 で 8 進数にしない。
func TestLinkNumericReferenceIsDecimal(t *testing.T) {
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\n---\n\n[x](&#065;.md) [y](&#x42;.md) [z](&#0;.md)\n",
	})
	c := mustConcept(t, b, "a")

	want := []string{"A.md", "B.md", "\uFFFD.md"}
	if got := linkValues(c); !slices.Equal(got, want) {
		t.Errorf("link values = %q, want %q", got, want)
	}
}

// 本文のリンクは文書の順。脚注の定義の中のリンクも、定義を書いた位置に並ぶ。
func TestLinksInFootnotesKeepDocumentOrder(t *testing.T) {
	body := "Claim[^s].\n\n[^s]: See [first](first.md).\n\nThen [second](second.md).\n"
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\n---\n\n" + body,
	})
	c := mustConcept(t, b, "a")

	want := []string{"first.md", "second.md"}
	if got := linkValues(c); !slices.Equal(got, want) {
		t.Errorf("link values = %q, want %q", got, want)
	}
}

// Computation の節の最初のフェンスのブロックは、リストや引用の中にあっても節の中にある(§10.3 規則 2)。
func TestInlineComputationNestedInSection(t *testing.T) {
	const contract = "---\ntype: Attested Computation\nruntime: duckdb\nattester: { resource: check.py }\n---\n\n"
	tests := []struct {
		name string
		body string
		want string // Code。"" なら見つからない
	}{
		{"list item", "# Computation\n\n- step:\n\n  ```sql\n  SELECT 1\n  ```\n", "SELECT 1\n"},
		{"block quote", "# Computation\n\n> ```sql\n> SELECT 2\n> ```\n", "SELECT 2\n"},
		{"nested before top level", "## Computation\n\n- ```sql\n  SELECT 3\n  ```\n\n```sql\nSELECT 4\n```\n", "SELECT 3\n"},
		{"after nested heading of the same level", "## Computation\n\n> ## Notes\n\n```sql\nSELECT 5\n```\n", ""},
		{"nested ATX heading starts the section", "- # Computation\n\n  ```sql\n  SELECT 6\n  ```\n", "SELECT 6\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := readBundle(t, map[string]string{
				"index.md": rootIndex,
				"calc.md":  contract + tt.body,
			})
			c := mustConcept(t, b, "calc")

			var got string
			if c.Computation != nil {
				got = c.Computation.Code
			}
			if got != tt.want {
				t.Errorf("Computation code = %q, want %q", got, tt.want)
			}
		})
	}
}

// 解釈できないタイムスタンプの Raw は 1 行(D59)。改行を含むスカラーも 1 行で書く。
func TestMalformedTimestampRawIsOneLine(t *testing.T) {
	tests := []struct {
		name, value string
	}{
		{"tagged literal", "!date |\n  2026-01-01\n  soon\n"},
		{"single-quoted in a list", "['a\n\n  b']\n"},
		{"tagged folded line separator", "!x \"a\\Lb\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := readBundle(t, map[string]string{
				"index.md": rootIndex,
				"a.md":     "---\ntype: Reference\nstale_after: " + tt.value + "---\n",
			})
			sa := mustConcept(t, b, "a").StaleAfter
			if sa.Valid || sa.Raw == "" {
				t.Fatalf("StaleAfter = %+v, want a malformed value", sa)
			}
			if strings.ContainsAny(sa.Raw, "\n\r\u0085\u2028\u2029") {
				t.Errorf("StaleAfter.Raw = %q, want one line", sa.Raw)
			}
		})
	}
}

func linkValues(c *okf.Concept) []string {
	var out []string
	for _, r := range c.Refs {
		if r.Via == okf.ViaLink {
			out = append(out, r.Value)
		}
	}
	return out
}
