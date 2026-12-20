package okfconformance

import "fmt"

// このファイルは層 A の行列。
//
//   - violation-location: §11.1 の違反の種類 × 置き場所(ルート、サブディレクトリ、深い階層)。
//     違反はほかに違反のない基準のバンドルに 1 つだけ入れる。ほかの違反が合否を決めることはない。
//   - yaml-form: YAML 1.2 として正しいさまざまな書き方の frontmatter が、どの階層でも適合のままであること。

// baseBundle は、ルート、サブディレクトリ、深い階層のそれぞれに、概念と予約ファイルを持つ適合するバンドル。
func baseBundle() map[string]string {
	return map[string]string{
		"index.md":            okf03Index,
		"log.md":              "# Log\n\n## 2026-05-22\n* **Update**: x.\n\n## 2026-05-15\n* **Creation**: x.\n",
		"c.md":                conceptOnly,
		"README.md":           "# Readme\n",
		"sub/index.md":        "# Sub\n\n* [C](c.md)\n",
		"sub/log.md":          "# Sub Log\n\n## 2026-05-22\n* **Update**: x.\n",
		"sub/c.md":            conceptOnly,
		"sub/deeper/index.md": "# Deeper\n",
		"sub/deeper/log.md":   "# Deeper Log\n\n## 2026-05-22\n* **Update**: x.\n",
		"sub/deeper/c.md":     conceptOnly,
	}
}

// violationKinds は §11.1 の違反の種類。content は違反のあるファイルの内容、
// file は置くファイル名(ディレクトリの中での名前)。rootOnly / subOnly は置ける場所の制限。
var violationKinds = []struct {
	name, file, content string
	rootOnly, subOnly   bool
}{
	{name: "concept-yaml-syntax-error", file: "bad.md", content: "---\ntype: [unclosed\n---\n"},
	{name: "concept-frontmatter-sequence", file: "bad.md", content: "---\n- type: Reference\n---\n"},
	{name: "concept-frontmatter-scalar", file: "bad.md", content: "---\njust text\n---\n"},
	{name: "concept-undefined-alias", file: "bad.md", content: "---\ntype: *missing\n---\n"},
	{name: "non-concept-yaml-syntax-error", file: "notes.md", content: "---\ntitle: [unclosed\n---\n"},
	{name: "non-concept-frontmatter-sequence", file: "notes.md", content: "---\n- a\n---\n"},
	{name: "index-with-frontmatter", file: "index.md", content: "---\ntitle: x\n---\n\n# Index\n", subOnly: true},
	{name: "root-index-yaml-syntax-error", file: "index.md", content: "---\nokf_version: [\n---\n", rootOnly: true},
	{name: "root-index-frontmatter-sequence", file: "index.md", content: "---\n- okf_version\n---\n", rootOnly: true},
	{name: "log-with-frontmatter", file: "log.md", content: "---\ntitle: x\n---\n\n## 2026-05-22\n* x\n"},
	{name: "log-with-empty-mapping-frontmatter", file: "log.md", content: "---\n{}\n---\n\n## 2026-05-22\n* x\n"},
	{name: "log-date-with-slashes", file: "log.md", content: "# Log\n\n## 2026/05/22\n* x\n"},
	{name: "log-date-with-dots", file: "log.md", content: "# Log\n\n## 2026.05.22\n* x\n"},
	{name: "log-date-day-month-year", file: "log.md", content: "# Log\n\n## 22-05-2026\n* x\n"},
	{name: "log-date-without-zero-padding", file: "log.md", content: "# Log\n\n## 2026-5-22\n* x\n"},
	{name: "log-dates-oldest-first", file: "log.md", content: "# Log\n\n## 2026-05-15\n* x\n\n## 2026-05-22\n* y\n"},
	{name: "log-dates-out-of-order-later", file: "log.md", content: "# Log\n\n## 2026-05-22\n* x\n\n## 2026-04-01\n* y\n\n## 2026-05-01\n* z\n"},
}

var violationLocations = []struct{ name, dir string }{
	{"root", ""},
	{"subdirectory", "sub/"},
	{"deep", "sub/deeper/"},
}

func violationCases() []bundleCase {
	cases := []bundleCase{{id: "§11.1/violation-location/base-bundle/is-conformant", fx: mbundle(baseBundle()), want: true, matrix: "violation-location"}}
	for _, k := range violationKinds {
		for _, loc := range violationLocations {
			if (k.rootOnly && loc.dir != "") || (k.subOnly && loc.dir == "") {
				continue
			}
			files := baseBundle()
			files[loc.dir+k.file] = k.content
			cases = append(cases, bundleCase{
				id:     "§11.1/violation-location/" + k.name + "/" + loc.name,
				fx:     fixture{files: files},
				mayBad: []string{loc.dir + k.file},
				matrix: "violation-location",
			})
		}
	}
	return cases
}

func yamlFormBundleCases() []bundleCase {
	var cases []bundleCase
	for _, f := range yamlForms {
		for _, loc := range violationLocations {
			files := baseBundle()
			files[loc.dir+"form.md"] = "---\n" + f.fm + "---\n"
			cases = append(cases, bundleCase{
				id:     "§4/yaml-form/" + f.name + "/" + loc.name + "/is-conformant",
				fx:     fixture{files: files},
				want:   true,
				matrix: "yaml-form",
			})
		}
	}
	return cases
}

// consumerMatrixInputCases は、層 B の行列の入力が、層 A でもすべて適合であることを確かめる。
// 行列 1 つにつき 1 件。各セルのバンドルを cell-<n>/ に置き、ルートの index.md だけを残す
// (サブディレクトリの index.md は frontmatter を持てない)。層 B の行列が受理を期待する YAML や
// Markdown を、層 A が拒否する実装はここで見つかる。
func consumerMatrixInputCases() []bundleCase {
	byMatrix := map[string]map[string]string{}
	var names []string
	for _, c := range matrixCases() {
		files, ok := byMatrix[c.matrix]
		if !ok {
			files = map[string]string{"index.md": okf03Index}
			byMatrix[c.matrix] = files
			names = append(names, c.matrix)
		}
		dir := fmt.Sprintf("cell-%d/", len(files))
		for name, content := range c.fx.files {
			if name == "index.md" {
				continue
			}
			files[dir+name] = content
		}
	}
	cases := make([]bundleCase, 0, len(names))
	for _, n := range names {
		cases = append(cases, bundleCase{
			id:     "§11.1/consumer-matrix-inputs-are-conformant/" + n,
			fx:     fixture{files: byMatrix[n]},
			want:   true,
			matrix: "matrix-inputs",
		})
	}
	return cases
}
