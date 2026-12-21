package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// 仕様にあるのにスイートが問わない規則(設計 5.1 規則 9)。
//
// §5.4: "Consumers that filter results to current knowledge SHOULD follow it, and give the replacement concept."
// スイートの層 B2 は ID の集合しか見ないので、置き換え先が元々結果に含まれるかと区別できず、問わない
// (okfconformance/README.md の対応表)。アプリでは、置き換え先の行の Replaces と、置き換え先を外す
// 絞り込みをかけたときに置き換え先が返ることで観測できる。
func TestSpecGapCurrentGivesTheReplacement(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":                rootIndex,
		"metrics/gross-margin.md": "---\ntype: Metric\n---\n",
		"metrics/margin.md":       "---\ntype: Metric\ntags: [legacy]\nstatus: deprecated\nsuperseded_by: /metrics/gross-margin.md\n---\n",
	})
	want := []wantRow{{"metrics/gross-margin", []string{"metrics/margin"}}}
	assertRows(t, b, okf.Query{Current: true}, want)
	// legacy のタグを持つのは deprecated の概念だけ。置き換え先はタグに合わなくても返る。
	assertRows(t, b, okf.Query{Current: true, Tags: []string{"legacy"}}, want)
}
