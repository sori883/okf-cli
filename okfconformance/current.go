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
	// strict なら、結果は included と mayInclude の和に含まれなければならない(それ以外の ID、
	// 概念でないファイル、除かれるべき概念を結果に入れてはならない)。
	strict     bool
	mayInclude []string // 含めても除いてもよい概念(draft。§5.4 は draft を current とも not current とも書いていない)
	matrix     string
}

// currentCases は層 B2 のケースの表。すべて MUST。
// draft の扱いと、superseded_by をたどって置き換え先を加えるかどうかは問わない。
var currentCases = append(currentMatrixCases(), handCurrentCases...)

// handCurrentCases は手で書いた層 B2 のケース。
var handCurrentCases = []currentCase{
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
			if tc.strict {
				for _, id := range got {
					if !slices.Contains(tc.included, id) && !slices.Contains(tc.mayInclude, id) {
						t.Errorf("結果の %q は現在の知識ではない(概念でないか、status が current でない。§3.1、§5.4)。結果: %q", id, got)
					}
				}
			}
		})
	}
}

// currentNonConcepts は、層 B2 の行列のバンドルに置く、概念でないファイル(§3.1、§3.2)。
var currentNonConcepts = map[string]string{
	"sub/index.md":  "# Sub\n",
	"log.md":        "# Log\n\n## 2026-06-01\n\n* x\n",
	"README.md":     "# Readme\n",
	"notype.md":     "---\ntitle: x\nstatus: stable\n---\n",
	"asset.md.txt":  conceptOnly,
	"sub/log.md":    "# Log\n",
	"nested/x.json": "{}",
}

// currentMatrixCases は §5.4 の status の値の同値類(statusValues)を層 B2 に掛けた行列。
// 対照の stable な概念と、deprecated から superseded_by で指される置き換え先の概念と、概念でないファイルを置き、
// 結果の集合を厳密に確かめる(draft だけは含めても除いてもよい)。
func currentMatrixCases() []currentCase {
	var cases []currentCase
	for _, st := range statusValues {
		for _, sup := range []bool{false, true} {
			files := map[string]string{
				"s.md":       fmDoc("", "type: Reference", kv("status", st.yaml), map[bool]string{true: "superseded_by: r.md", false: ""}[sup]),
				"control.md": conceptOnly,
				"r.md":       fmDoc("", "type: Reference", "status: stable"),
			}
			for k, v := range currentNonConcepts {
				files[k] = v
			}
			tc := currentCase{
				id:       "§5.4/current-knowledge/status-" + st.name + map[bool]string{true: "/with-superseded-by", false: ""}[sup],
				fx:       mbundle(files),
				included: []string{"control", "r"},
				strict:   true,
				matrix:   "current-knowledge",
			}
			switch st.class {
			case "current":
				tc.included = append(tc.included, "s")
			case "draft":
				tc.mayInclude = []string{"s"}
			default:
				tc.excluded = []string{"s"}
			}
			cases = append(cases, tc)
		}
	}
	return cases
}
