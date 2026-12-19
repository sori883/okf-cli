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
}

// warningCases は層 C のケースの表。すべて SHOULD。
var warningCases = []warningCase{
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
