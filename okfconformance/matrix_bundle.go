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
	{name: "concept-frontmatter-null", file: "bad.md", content: "---\nnull\n---\n"},
	{name: "concept-frontmatter-tilde", file: "bad.md", content: "---\n~\n---\n"},
	{name: "concept-frontmatter-integer", file: "bad.md", content: "---\n42\n---\n"},
	{name: "concept-frontmatter-quoted-string", file: "bad.md", content: "---\n\"type: Reference\"\n---\n"},
	{name: "non-concept-frontmatter-null", file: "notes.md", content: "---\nnull\n---\n"},
	{name: "root-index-frontmatter-null", file: "index.md", content: "---\nnull\n---\n", rootOnly: true},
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

// conformantDocuments は、frontmatter が YAML のマッピングとして読める(空のマッピングを含む)ので適合する文書。
// file は置くファイル名。
var conformantDocuments = []struct{ name, file, content string }{
	{"concept-empty-flow-mapping", "c2.md", "---\n{}\n---\n"},
	{"concept-tagged-empty-mapping", "c2.md", "---\n!!map {}\n---\n"},
	{"non-concept-empty-flow-mapping", "notes.md", "---\n{}\n---\n"},
}

// logHeadingForms は日付見出しの書き方(§9 は日付見出しのレベルや書き方を決めていない)。
var logHeadingForms = []struct {
	name string
	h    func(text string) string
}{
	{"atx-1", func(s string) string { return "# " + s + "\n" }},
	{"atx-2", func(s string) string { return "## " + s + "\n" }},
	{"atx-3", func(s string) string { return "### " + s + "\n" }},
	{"atx-4", func(s string) string { return "#### " + s + "\n" }},
	{"atx-5", func(s string) string { return "##### " + s + "\n" }},
	{"atx-6", func(s string) string { return "###### " + s + "\n" }},
	{"atx-2-closing-sequence", func(s string) string { return "## " + s + " ##\n" }},
	{"setext-1", func(s string) string { return s + "\n===\n" }},
	{"setext-2", func(s string) string { return s + "\n---\n" }},
}

// logBadDates は YYYY-MM-DD ではない日付の書き方(§9: Date headings MUST use the ISO 8601 YYYY-MM-DD form)。
var logBadDates = []struct{ name, date string }{
	{"slashes", "2026/05/22"},
	{"dots", "2026.05.22"},
	{"day-month-year", "22-05-2026"},
	{"month-without-zero-padding", "2026-5-22"},
	{"day-without-zero-padding", "2026-05-2"},
	{"two-digit-year", "26-05-22"},
	{"mixed-separators", "2026-05/22"},
}

// logDateCases は log.md の日付見出しの行列。
//   - 不正な日付 × 見出しの書き方 × 置き場所(pairwise)→ 不適合。
//   - 古い日付が先 × 見出しの書き方の組(前の見出しと後の見出しの書き方が違ってもよい)→ 不適合。
//   - 新しい日付が先 × 見出しの書き方の組 → 適合。日付でない見出しを挟んでもよい。
func logDateCases() []bundleCase {
	var cases []bundleCase
	for _, row := range pairwise(len(logBadDates), len(logHeadingForms), len(violationLocations)) {
		d, hf, loc := logBadDates[row[0]], logHeadingForms[row[1]], violationLocations[row[2]]
		files := baseBundle()
		files[loc.dir+"log.md"] = "# Log\n\n" + logHeadingForms[1].h("2026-05-23") + "\n* x\n\n" + hf.h(d.date) + "\n* y\n"
		cases = append(cases, bundleCase{
			id:     "§9/log-date/" + d.name + "/" + hf.name + "/" + loc.name,
			fx:     fixture{files: files},
			mayBad: []string{loc.dir + "log.md"},
			matrix: "log-date",
		})
	}
	for i, a := range logHeadingForms {
		b := logHeadingForms[(i+3)%len(logHeadingForms)]
		loc := violationLocations[i%len(violationLocations)]
		bad := baseBundle()
		bad[loc.dir+"log.md"] = "# Log\n\n" + a.h("2026-05-15") + "\n* x\n\n## Notes\n\n" + b.h("2026-05-22") + "\n* y\n"
		good := baseBundle()
		good[loc.dir+"log.md"] = "# Log\n\n" + a.h("2026-05-22") + "\n* x\n\n## Notes\n\n" + b.h("2026-05-15") + "\n* y\n"
		cases = append(cases,
			bundleCase{id: "§9/log-date/oldest-first/" + a.name + "/then/" + b.name + "/" + loc.name,
				fx: fixture{files: bad}, mayBad: []string{loc.dir + "log.md"}, matrix: "log-date"},
			bundleCase{id: "§9/log-date/newest-first/" + a.name + "/then/" + b.name + "/" + loc.name,
				fx: fixture{files: good}, want: true, matrix: "log-date"},
		)
	}
	return cases
}

// rootIndexVersionCases は、どの版を宣言したバンドルルートの index.md も、構造が §8・§9 に合えば適合であること(§11.1、§12)。
func rootIndexVersionCases() []bundleCase {
	var cases []bundleCase
	for _, v := range declaredVersions {
		files := baseBundle()
		files["index.md"] = "---\nokf_version: \"" + v + "\"\n---\n\n# Index\n"
		cases = append(cases, bundleCase{id: "§12/declared-version/" + v + "/is-conformant", fx: fixture{files: files}, want: true, matrix: "declared-version"})
	}
	files := baseBundle()
	delete(files, "index.md")
	cases = append(cases, bundleCase{id: "§12/declared-version/no-root-index/is-conformant", fx: fixture{files: files}, want: true, matrix: "declared-version"})
	return cases
}

func conformantDocumentCases() []bundleCase {
	var cases []bundleCase
	for _, d := range conformantDocuments {
		for _, loc := range violationLocations {
			files := baseBundle()
			files[loc.dir+d.file] = d.content
			cases = append(cases, bundleCase{id: "§11.1/frontmatter-document/" + d.name + "/" + loc.name + "/is-conformant",
				fx: fixture{files: files}, want: true, matrix: "violation-location"})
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
	type input struct {
		matrix string
		files  map[string]string
	}
	var inputs []input
	for _, c := range matrixCases() {
		inputs = append(inputs, input{c.matrix, c.fx.files})
	}
	for _, c := range currentCases {
		if c.matrix != "" {
			inputs = append(inputs, input{c.matrix, c.fx.files})
		}
	}
	for _, c := range warningCases {
		if c.matrix != "" {
			inputs = append(inputs, input{c.matrix, c.fx.files})
		}
	}
	for _, c := range inputs {
		files, ok := byMatrix[c.matrix]
		if !ok {
			files = map[string]string{"index.md": okf03Index}
			byMatrix[c.matrix] = files
			names = append(names, c.matrix)
		}
		dir := fmt.Sprintf("cell-%d/", len(files))
		for name, content := range c.files {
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
