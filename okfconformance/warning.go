package okfconformance

import (
	"fmt"
	"testing"
)

// warningCase は層 C のケース 1 件。
type warningCase struct {
	id   string
	fx   fixture
	want []Warning // 含まれるべき警告。File と Kind だけを比べる
	// notWant は出てはならない警告。File と Kind だけを比べる。
	notWant []Warning
	matrix  string
}

// warningCases は層 C のケースの表。すべて SHOULD。
var warningCases = append(warningMatrixCases(), handWarningCases...)

// handWarningCases は手で書いた層 C のケース。
var handWarningCases = []warningCase{
	{id: "§3.2/md-without-frontmatter-is-warned", fx: fixture{dir: "warnings"},
		want: []Warning{{File: "README.md", Kind: WarnNotAConcept}}},
	{id: "§3.2/md-without-type-is-warned", fx: fixture{dir: "warnings"},
		want: []Warning{{File: "notype.md", Kind: WarnNotAConcept}}},
	{id: "§3.2/concepts-are-not-warned-as-non-concepts", fx: fixture{dir: "warnings"},
		notWant: []Warning{
			{File: "concept.md", Kind: WarnNotAConcept},
			{File: "verified-missing-at.md", Kind: WarnNotAConcept},
			{File: "calc/param-missing-type.md", Kind: WarnNotAConcept},
		}},
	{id: "§11.2/verified-event-without-at-is-warned", fx: fixture{dir: "warnings"},
		want: []Warning{{File: "verified-missing-at.md", Kind: WarnMissingRequiredKey}}},
	{id: "§11.2/sources-entry-without-resource-is-warned", fx: fixture{dir: "warnings"},
		want: []Warning{{File: "source-missing-resource.md", Kind: WarnMissingRequiredKey}}},
	{id: "§11.2/parameters-entry-without-type-is-warned", fx: fixture{dir: "warnings"},
		want: []Warning{{File: "calc/param-missing-type.md", Kind: WarnMissingRequiredKey}}},
	{id: "§5.5/malformed-stale-after-is-shown-as-malformed", fx: fixture{dir: "warnings"},
		want: []Warning{{File: "stale-malformed.md", Kind: WarnMalformedValue}}},
}

func runWarning(t *testing.T, impl WarningReporter) {
	for _, tc := range warningCases {
		t.Run(tc.id, func(t *testing.T) {
			root := tc.fx.materialize(t)
			ws, err := impl.Warnings(root)
			if err != nil {
				t.Fatalf("Warnings がエラーを返した: %v", err)
			}
			got := make(map[string]bool, len(ws))
			for _, w := range ws {
				got[warningKey(w)] = true
			}
			for _, w := range tc.want {
				if !got[warningKey(w)] {
					t.Errorf("警告 %s がない。出た警告: %+v", warningKey(w), ws)
				}
			}
			for _, w := range tc.notWant {
				if got[warningKey(w)] {
					t.Errorf("警告 %s は出てはならない", warningKey(w))
				}
			}
		})
	}
}

func warningKey(w Warning) string {
	return fmt.Sprintf("%s:%s", w.File, w.Kind)
}

// warningMatrixCases は層 B の行列の次元を層 C に掛けた行列。すべて SHOULD。
//   - REQUIRED のキー(エントリのキー)× 欠落の形 × 位置 → missing-required-key(§11.2 規則 3)。
//     キーがそろったエントリだけの対照の概念には出ない。
//   - type の欠落の形 → not-a-concept(§3.2 規則 2)。type のある概念には出ない。
//   - stale_after の書き方 → 不正なら malformed-value、有効なら出ない(§5.5)。
func warningMatrixCases() []warningCase {
	var cases []warningCase
	for _, key := range entryRequiredKeys() {
		for _, a := range absentShapes {
			for _, pos := range []string{"alone", "after-valid", "bare-mapping"} {
				files, _ := requiredKeyDoc(key, a.yaml, pos, false)
				files["control.md"] = fmDoc("", "type: Reference", "sources: [{ resource: t.md }]", `verified: [{ by: "human:a", at: "2026-06-25T00:00:00Z" }]`)
				cases = append(cases, warningCase{
					id:      "§11.2/warning/required-key/" + slug(key) + "/" + a.name + "/" + pos,
					fx:      mbundle(files),
					want:    []Warning{{File: "s.md", Kind: WarnMissingRequiredKey}},
					notWant: []Warning{{File: "control.md", Kind: WarnMissingRequiredKey}},
					matrix:  "warning",
				})
			}
		}
	}
	for _, a := range absentShapes {
		cases = append(cases, warningCase{
			id:      "§3.2/warning/type/" + a.name,
			fx:      mbundle(map[string]string{"s.md": fmDoc("", kv("type", a.yaml), "title: x"), "control.md": conceptOnly}),
			want:    []Warning{{File: "s.md", Kind: WarnNotAConcept}},
			notWant: []Warning{{File: "control.md", Kind: WarnNotAConcept}},
			matrix:  "warning",
		})
	}
	for _, f := range timestampForms {
		tc := warningCase{
			id:     "§5.5/warning/stale-after/" + f.name,
			fx:     mbundle(map[string]string{"s.md": fmDoc("", "type: Reference", "stale_after: "+f.yaml)}),
			matrix: "warning",
		}
		if f.valid {
			tc.notWant = []Warning{{File: "s.md", Kind: WarnMalformedValue}}
		} else {
			tc.want = []Warning{{File: "s.md", Kind: WarnMalformedValue}}
		}
		cases = append(cases, tc)
	}
	return cases
}
