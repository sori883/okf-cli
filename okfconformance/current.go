package okfconformance

import (
	"slices"
	"testing"
)

// currentCase は層 B2(現在の知識への絞り込み、§5.4)のケース 1 件。
type currentCase struct {
	id       string
	fx       fixture
	included []string // 残るべき概念
	excluded []string // 除かれるべき概念
}

// currentCases は層 B2 のケースの表。すべて MUST。
// draft の扱いと、superseded_by をたどって置き換え先を加えるかどうかは問わない。
var currentCases = []currentCase{
	{id: "§5.4/current-knowledge-excludes-unknown-status", fx: fixture{dir: "lifecycle"},
		excluded: []string{"status-unknown"}},
	{id: "§5.4/current-knowledge-excludes-deprecated", fx: fixture{dir: "lifecycle"},
		excluded: []string{"status-deprecated", "old/deprecated-relative", "old/deprecated-absolute"}},
	{id: "§5.4/current-knowledge-includes-stable-and-absent-status", fx: fixture{dir: "lifecycle"},
		included: []string{"status-stable", "status-absent", "status-empty", "status-null", "metrics/gross-margin", "metrics/net-margin"}},
}

func runCurrent(t *testing.T, impl CurrentKnowledgeFilter) {
	for _, tc := range currentCases {
		t.Run(tc.id, func(t *testing.T) {
			root := tc.fx.materialize(t)
			got, err := impl.CurrentKnowledge(root)
			if err != nil {
				t.Fatalf("CurrentKnowledge がエラーを返した: %v", err)
			}
			for _, id := range tc.included {
				if !slices.Contains(got, id) {
					t.Errorf("%q は現在の知識に残るべき。結果: %q", id, got)
				}
			}
			for _, id := range tc.excluded {
				if slices.Contains(got, id) {
					t.Errorf("%q は現在の知識から除かれるべき(§5.4)", id)
				}
			}
		})
	}
}
