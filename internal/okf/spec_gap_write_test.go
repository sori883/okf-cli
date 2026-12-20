package okf_test

import (
	"strings"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// 仕様にあるのにスイートが問わない規則のうち、書く側のもの(設計 5.1 規則 9、5.3 ステップ 4)。

// §8: "Entries SHOULD include the `description` from the frontmatter of the linked concept."
// スイートは index.md の本文の形を問わない(okfconformance/README.md の §8 の行)。
// description を持つ概念のエントリは、その description を含む。
func TestSpecGapIndexEntriesIncludeTheDescription(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"index.md":           rootIndex,
		"overview.md":        "---\ntype: Guide\ndescription: Where to start in this bundle.\n---\n",
		"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\ndescription: Recognized revenue for a fiscal year.\n---\n",
		"tables/orders.md":   "---\ntype: Table\ndescription: One row per order.\n---\n",
	})
	if _, err := okf.WriteIndexes(root); err != nil {
		t.Fatalf("WriteIndexes: %v", err)
	}
	for file, desc := range map[string]string{
		"index.md":         "Where to start in this bundle.",
		"metrics/index.md": "Recognized revenue for a fiscal year.",
		"tables/index.md":  "One row per order.",
	} {
		if got := readFile(t, root, file); !strings.Contains(got, desc) {
			t.Errorf("%s does not include the description %q:\n%s", file, desc, got)
		}
	}
}

// §5: "Producers SHOULD use the date-time form for `generated.at` and `verified[].at`"
// スイートの Producer は generated を書かないので問わない(okfconformance/README.md の §5 の行)。
// 日付の境目ちょうどの時刻でも、date の形("2026-09-01")ではなく date-time の形で書く。
func TestSpecGapGeneratedAtIsADateTime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if _, err := okf.CreateConcept(root, "metrics/margin", okf.NewConcept{Type: "Metric", By: "human:alice", At: at}); err != nil {
		t.Fatalf("CreateConcept: %v", err)
	}
	c := mustConcept(t, readRoot(t, root), "metrics/margin")
	if c.Generated == nil {
		t.Fatal("generated is missing")
	}
	raw := c.Generated.At.Raw
	parsed, err := okf.ParseTimestamp(raw)
	if !strings.Contains(raw, "T") || err != nil || !parsed.Equal(at) {
		t.Errorf("generated.at = %q, want a date-time for %s", raw, at.Format(time.RFC3339))
	}
}
