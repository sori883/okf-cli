package okfconformance

import (
	"slices"
	"testing"
)

// bundleCase は層 A(§11.1)のケース 1 件。
type bundleCase struct {
	id   string // "§<節>/<名前>"
	fx   fixture
	want bool // 適合なら true
	// mayBad は不適合のときに Violations に出てよいファイル。
	// Violations は任意。入っていれば、そのファイルがすべて mayBad に含まれることを確かめる。
	// 違反をすべて列挙することは求めない(最初の違反で止まる検証器も正しい)。
	mayBad []string
	// matrix は行列から作ったケースなら行列の名前(matrix_bundle.go)。
	matrix string
}

// badYAML はバンドルの外やドットファイルに置く、YAML として解釈できない frontmatter。
const badYAML = "---\ntype: [unclosed\n---\n"

// bundleCases は層 A のケースの表。
var bundleCases = concat([]bundleCase{
	// 適合するバンドル
	{id: "§11.1/minimal-concept-with-only-type", fx: fixture{dir: "minimal"}, want: true},
	{id: "§11.1/appendix-a-bundle", fx: fixture{dir: "appendix-a"}, want: true},
	{id: "§11.1/discovery-bundle-with-non-concepts", fx: fixture{dir: "discovery"}, want: true},
	{id: "§11.1/non-concept-md-files-do-not-affect-conformance", fx: fixture{dir: "conformance/ok-non-concepts"}, want: true},
	{id: "§11.1/unknown-type-keys-status-and-broken-links-stay-conformant", fx: fixture{dir: "conformance/ok-tolerant"}, want: true},
	{id: "§11.1/empty-bundle-without-index", fx: fixture{}, want: true},
	{id: "§8/root-index-with-bundle-metadata-and-extension-keys", fx: fixture{dir: "conformance/ok-reserved-files"}, want: true},
	{id: "§9/log-with-iso-date-headings", fx: fixture{dir: "conformance/ok-reserved-files"}, want: true},
	{id: "§3.2/dot-files-are-not-part-of-the-bundle", fx: fixture{
		files: map[string]string{
			"concept.md":           "---\ntype: Reference\n---\n",
			".hidden.md":           badYAML,
			".drafts/draft.md":     badYAML,
			"sub/.wip/wip.md":      badYAML,
			"sub/.github/index.md": "---\ntitle: ドットディレクトリの中の index.md はバンドルの外\n---\n",
		},
	}, want: true},
	{id: "§3.2/symlinks-out-of-the-root-are-not-followed", fx: fixture{
		files:    map[string]string{"concept.md": "---\ntype: Reference\n---\n"},
		outside:  map[string]string{"outside/bad.md": badYAML, "outside-dir/bad.md": badYAML},
		symlinks: map[string]string{"linked.md": "../outside/bad.md", "linked-dir": "../outside-dir"},
	}, want: true},
	{id: "§3.2/files-above-the-root-are-not-read", fx: fixture{
		files:   map[string]string{"concept.md": "---\ntype: Reference\n---\n"},
		outside: map[string]string{"stray.md": badYAML, "index.md": "---\ntitle: バンドルの外\n---\n"},
	}, want: true},

	// §11.2 の 4 規則に当たる値や、警告の対象があっても適合のまま
	{id: "§11.2/warnings-do-not-make-the-bundle-non-conformant", fx: fixture{dir: "warnings"}, want: true},
	{id: "§11.2/trust-fixture-stays-conformant", fx: fixture{dir: "trust"}, want: true},
	{id: "§11.2/lifecycle-fixture-stays-conformant", fx: fixture{dir: "lifecycle"}, want: true},
	{id: "§11.2/values-fixture-stays-conformant", fx: fixture{dir: "values"}, want: true},
	{id: "§11.2/attestation-fixture-stays-conformant", fx: fixture{dir: "attestation"}, want: true},
	{id: "§11.2/unknown-keys-fixture-stays-conformant", fx: fixture{dir: "unknown-keys"}, want: true},
	{id: "§11.2/links-fixture-stays-conformant", fx: fixture{dir: "links"}, want: true},
	{id: "§12/unknown-okf-version-stays-conformant", fx: fixture{dir: "future-version"}, want: true},

	// 適合しないバンドル
	{id: "§4/frontmatter-with-yaml-syntax-error", fx: fixture{dir: "conformance/ng-yaml-syntax"}, mayBad: []string{"concept.md"}},
	{id: "§4/frontmatter-that-is-a-sequence", fx: fixture{dir: "conformance/ng-frontmatter-sequence"}, mayBad: []string{"concept.md"}},
	{id: "§4/frontmatter-that-is-a-scalar", fx: fixture{dir: "conformance/ng-frontmatter-scalar"}, mayBad: []string{"concept.md"}},
	{id: "§11.1/non-concept-md-with-invalid-frontmatter", fx: fixture{dir: "conformance/ng-non-concept-bad-yaml"}, mayBad: []string{"README.md"}},
	{id: "§11.1/bundle-with-several-invalid-files", fx: fixture{dir: "conformance/ng-multiple"}, mayBad: []string{"a.md", "sub/b.md", "sub/index.md"}},
	{id: "§8.1/root-index-with-invalid-yaml", fx: fixture{dir: "conformance/ng-root-index-bad-yaml"}, mayBad: []string{"index.md"}},
	{id: "§8.1/root-index-frontmatter-that-is-not-a-mapping", fx: fixture{dir: "conformance/ng-root-index-not-mapping"}, mayBad: []string{"index.md"}},
	{id: "§8/subdirectory-index-with-frontmatter", fx: fixture{dir: "conformance/ng-sub-index-frontmatter"}, mayBad: []string{"sub/index.md"}},
	{id: "§9/root-log-with-frontmatter", fx: fixture{dir: "conformance/ng-root-log-frontmatter"}, mayBad: []string{"log.md"}},
	{id: "§9/subdirectory-log-with-frontmatter", fx: fixture{dir: "conformance/ng-sub-log-frontmatter"}, mayBad: []string{"sub/log.md"}},
	{id: "§9/log-date-heading-with-slashes", fx: fixture{dir: "conformance/ng-log-date-slash"}, mayBad: []string{"log.md"}},
	{id: "§9/log-date-heading-in-day-month-year-order", fx: fixture{dir: "conformance/ng-log-date-dmy"}, mayBad: []string{"log.md"}},
	{id: "§9/log-date-heading-without-zero-padding", fx: fixture{dir: "conformance/ng-log-date-unpadded"}, mayBad: []string{"log.md"}},
	{id: "§9/log-dates-not-newest-first", fx: fixture{dir: "conformance/ng-log-oldest-first"}, mayBad: []string{"log.md"}},
	{id: "§9/subdirectory-log-dates-not-newest-first", fx: fixture{dir: "conformance/ng-sub-log-oldest-first"}, mayBad: []string{"sub/log.md"}},
}, violationCases(), conformantDocumentCases(), logDateCases(), rootIndexVersionCases(), yamlFormBundleCases(), consumerMatrixInputCases())

func runBundle(t *testing.T, impl BundleChecker) {
	for _, tc := range bundleCases {
		t.Run(tc.id, func(t *testing.T) {
			root := tc.fx.materialize(t)
			rep, err := impl.CheckBundle(root)
			if err != nil {
				t.Fatalf("CheckBundle がエラーを返した: %v", err)
			}
			if rep.Conformant != tc.want {
				t.Fatalf("Conformant = %v、期待は %v(Violations: %+v)", rep.Conformant, tc.want, rep.Violations)
			}
			if tc.want {
				if len(rep.Violations) != 0 {
					t.Errorf("適合なのに Violations がある: %+v", rep.Violations)
				}
				return
			}
			got := violationFiles(rep.Violations)
			for _, f := range got {
				if !slices.Contains(tc.mayBad, f) {
					t.Errorf("違反のファイル %q は不適合の原因ではない。原因になりうるのは %q", f, tc.mayBad)
				}
			}
		})
	}
}

func violationFiles(vs []Violation) []string {
	files := make([]string, 0, len(vs))
	for _, v := range vs {
		files = append(files, v.File)
	}
	return sortedSet(files)
}

// sortedSet は重複を除いて並べた写しを返す。
func sortedSet(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return slices.Compact(out)
}
