package okfconformance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// producerCase は層 D のケース 1 件。
// 書き込みの操作がケースごとに違うので、確かめ方は関数で持つ。
type producerCase struct {
	id    string
	level Level
	run   func(t *testing.T, impl Producer, checker BundleChecker)
}

// existingConcept は、未知のキーをあらゆる階層に持つ既存の概念ファイル。
// 未知のキーの道筋は unknownKeyPaths に並べてある。
const existingConcept = `---
type: Reference
title: Old title
x-acme-owner: finance-fpa
undefined_key: kept as is
generated: { by: reference_agent/gemini-2.5-pro, at: "2026-06-20T14:00:00Z", x-acme-run: abc }
verified:
  - { by: "human:ahormati", at: "2026-06-25T09:00:00Z", x-acme-ticket: FIN-1 }
sources:
  - id: s1
    resource: https://example.com/s1
    x-acme-confidence: high
executor:
  resource: /references/run.md
  x-acme-timeout: 30s
x-acme-meta:
  nested: { deep: [1, 2, 3] }
---

# Body

本文。
`

// existingRootIndex は、バンドルのメタデータと拡張キーを持つバンドルルートの index.md。
const existingRootIndex = `---
okf_version: "0.3"
title: Acme retail analytics
description: Tables and metrics for Acme retail.
license: CC-BY-4.0
x-acme-owner: data-platform
x-acme-meta: { tier: gold, reviewers: [a, b] }
---

# Old listing

* [Orders](tables/orders.md) - 古い一覧。
`

// reservedProbeType は予約ファイル名で概念を作らせようとするときの type。
// 予約ファイルにこの type が書かれていたら、予約名で概念を作ったとみなす。
const reservedProbeType = "Reserved Name Probe"

// producerBundle は RegenerateIndex を試すバンドル。
func producerBundle(withIndex bool) fixture {
	files := map[string]string{
		"concept.md":       "---\ntype: Reference\ndescription: ルートの概念。\n---\n",
		"tables/orders.md": "---\ntype: BigQuery Table\ndescription: One row per order.\n---\n",
		"tables/index.md":  "# Tables\n\n* [Orders](orders.md) - One row per order.\n",
		"log.md":           "# Directory Update Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
	}
	if withIndex {
		files["index.md"] = existingRootIndex
	}
	return fixture{files: files}
}

// reservedBundle は既存の予約ファイルを持つバンドル。
var reservedBundle = fixture{files: map[string]string{
	"index.md":       existingRootIndex,
	"log.md":         "# Directory Update Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
	"sub/index.md":   "# Sub\n\n* [Concept](concept.md) - サブディレクトリの概念。\n",
	"sub/log.md":     "# Sub Update Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
	"sub/concept.md": "---\ntype: Reference\n---\n",
}}

// encodingBundle は、percent-encoding が要る名前の概念を持つバンドル。
var encodingBundle = fixture{files: map[string]string{
	"my concept.md": "---\ntype: Reference\ndescription: 名前に空白がある。\n---\n",
	"metric#old.md": "---\ntype: Metric\ndescription: 名前に # がある。\n---\n",
}}

// producerCases は層 D のケースの表。
var producerCases = []producerCase{
	{id: "§4.1/modifying-an-existing-file-keeps-unknown-keys", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		before := frontmatterNode(t, []byte(existingConcept))
		for _, key := range []string{"title", "description"} { // 既存のキーの置き換えと、新しいキーの追加
			out := setField(t, impl, existingConcept, key, "New value")
			after := frontmatterNode(t, out)
			for _, p := range unknownKeyPaths {
				want, ok := lookupUnknownKey(before, p.parent, p.key)
				if !ok {
					t.Fatalf("フィクスチャに未知のキー %v/%s がない", p.parent, p.key)
				}
				if !findUnknownKey(after, p.parent, p.key, want) {
					t.Errorf("%s を設定した後、未知のキー %v/%s とその値が残っていない", key, p.parent, p.key)
				}
			}
			if v, ok := mappingValue(after, key); !ok || v.Kind != yaml.ScalarNode || v.Value != "New value" {
				t.Errorf("%s の値が New value になっていない", key)
			}
		}
	}},
	{id: "§4/modifying-an-existing-key-does-not-write-a-duplicate-key", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		out := setField(t, impl, existingConcept, "title", "New title")
		node := frontmatterNode(t, out)
		if dups := duplicateKeys(node); len(dups) > 0 {
			t.Errorf("重複したキーがある: %q", dups)
		}
	}},
	{id: "§4/modified-file-has-valid-frontmatter-delimiters", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		out := setField(t, impl, existingConcept, "title", "New title")
		frontmatterNode(t, out) // 区切り(LF か CRLF)、YAML のマッピング、ドキュメントが 1 つであることを確かめる
	}},
	{id: "§4/written-files-are-utf-8", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		out := setField(t, impl, existingConcept, "title", "売上の定義")
		assertUTF8(t, "SetFrontmatterField の出力", out)
		root := fixture{files: map[string]string{"metrics/売上.md": "---\ntype: Metric\ndescription: 売上。\n---\n"}}.materialize(t)
		if err := impl.CreateConcept(root, "metrics/利益", "指標"); err != nil {
			t.Fatalf("CreateConcept がエラーを返した: %v", err)
		}
		if data, ok := readBundleFile(t, root, "metrics/利益.md"); ok {
			assertUTF8(t, "CreateConcept の出力", data)
		} else {
			t.Error("metrics/利益.md ができていない")
		}
		if err := impl.RegenerateIndex(root); err != nil {
			t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
		}
		if data, ok := readBundleFile(t, root, "index.md"); ok {
			assertUTF8(t, "RegenerateIndex の出力", data)
		}
	}},
	{id: "§4/quote-values-that-look-like-numbers-or-booleans", level: Should, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		for _, v := range []string{"0.3", "42", "true", "false"} {
			out := setField(t, impl, existingConcept, "x-acme-value", v)
			node := frontmatterNode(t, out)
			val, ok := mappingValue(node, "x-acme-value")
			if !ok {
				t.Errorf("値 %q を設定したキーがない", v)
				continue
			}
			if !isQuoted(val) || val.Tag != "!!str" || val.Value != v {
				t.Errorf("値 %q が引用符付きの文字列として書かれていない(tag %s、値 %q)", v, val.Tag, val.Value)
			}
		}
	}},
	{id: "§4/do-not-reserialize-unchanged-values", level: Should, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		out := setField(t, impl, existingConcept, "title", "New title")
		fmBefore, _, _, _ := splitFrontmatter([]byte(existingConcept))
		fmAfter, _, ok, err := splitFrontmatter(out)
		if !ok || err != nil {
			t.Fatalf("出力の frontmatter を分けられない: ok=%v err=%v", ok, err)
		}
		afterLines := frontmatterLines(fmAfter)
		for _, line := range frontmatterLines(fmBefore) {
			if strings.HasPrefix(line, "title:") {
				continue
			}
			if !slices.Contains(afterLines, line) {
				t.Errorf("変えていない行がそのまま残っていない: %q", line)
			}
		}
	}},
	{id: "§8.1/regenerating-index-keeps-the-root-frontmatter", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		root := producerBundle(true).materialize(t)
		if err := impl.RegenerateIndex(root); err != nil {
			t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
		}
		data, ok := readBundleFile(t, root, "index.md")
		if !ok {
			t.Fatal("RegenerateIndex の後に index.md がない")
		}
		if !sameValue(frontmatterNode(t, []byte(existingRootIndex)), frontmatterNode(t, data)) {
			t.Errorf("バンドルルートの index.md の frontmatter が変わった:\n%s", data)
		}
	}},
	{id: "§8/regenerated-subdirectory-indexes-have-no-frontmatter", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		root := producerBundle(true).materialize(t)
		if err := impl.RegenerateIndex(root); err != nil {
			t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
		}
		for _, rel := range subdirectoryIndexes(t, root) {
			data, _ := readBundleFile(t, root, rel)
			if _, _, has, _ := splitFrontmatter(data); has {
				t.Errorf("サブディレクトリの %s に frontmatter がある(§8)", rel)
			}
		}
	}},
	{id: "§8.1/regenerated-bundle-stays-conformant", level: Must, run: func(t *testing.T, impl Producer, checker BundleChecker) {
		if checker == nil {
			t.Skip("BundleChecker を実装していないのでスキップ")
		}
		for _, withIndex := range []bool{true, false} {
			root := producerBundle(withIndex).materialize(t)
			if err := impl.RegenerateIndex(root); err != nil {
				t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
			}
			assertConformant(t, checker, root)
		}
	}},
	{id: "§8.1/new-root-index-declares-okf-version", level: Should, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		root := producerBundle(false).materialize(t)
		if err := impl.RegenerateIndex(root); err != nil {
			t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
		}
		data, ok := readBundleFile(t, root, "index.md")
		if !ok {
			t.Fatal("RegenerateIndex の後に index.md がない")
		}
		v, ok := mappingValue(frontmatterNode(t, data), "okf_version")
		if !ok {
			t.Fatal("バンドルルートの index.md に okf_version がない")
		}
		if !isQuoted(v) || v.Value != "0.3" {
			t.Errorf(`okf_version は引用符付きの "0.3"(§8.1、§12)。値 %q、引用符 %v`, v.Value, isQuoted(v))
		}
	}},
	{id: "§6/regenerated-index-percent-encodes-link-targets", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		root := encodingBundle.materialize(t)
		if err := impl.RegenerateIndex(root); err != nil {
			t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
		}
		data, ok := readBundleFile(t, root, "index.md")
		if !ok {
			t.Fatal("RegenerateIndex の後に index.md がない")
		}
		_, body, has, err := splitFrontmatter(data)
		if !has || err != nil {
			body = data
		}
		listed := 0
		for raw, encoded := range map[string]string{"my concept.md": "my%20concept.md", "metric#old.md": "metric%23old.md"} {
			if strings.Contains(string(body), raw) {
				t.Errorf("index.md に percent-encoding していない %q がある(§6)", raw)
			}
			if strings.Contains(string(body), encoded) {
				listed++
			}
		}
		if listed == 0 && !t.Failed() {
			t.Skip("index.md がこれらの概念へのリンクを載せていないので検査できない")
		}
	}},
	{id: "§3.1/reserved-filenames-are-not-used-for-concepts", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		root := fixture{files: map[string]string{"sub/concept.md": "---\ntype: Reference\n---\n"}}.materialize(t)
		for _, id := range []string{"index", "log", "sub/index", "sub/log"} {
			_ = impl.CreateConcept(root, id, reservedProbeType) // 断ってよい。エラーかどうかは問わない
			assertNotProbe(t, root, id+".md")
		}
	}},
	{id: "§3.1/creating-a-concept-does-not-break-existing-reserved-files", level: Must, run: func(t *testing.T, impl Producer, _ BundleChecker) {
		root := reservedBundle.materialize(t)
		for _, id := range []string{"index", "log", "sub/index", "sub/log"} {
			_ = impl.CreateConcept(root, id, reservedProbeType)
		}
		if err := impl.CreateConcept(root, "sub/new", "Reference"); err != nil {
			t.Fatalf("CreateConcept がエラーを返した: %v", err)
		}
		index, ok := readBundleFile(t, root, "index.md")
		if !ok {
			t.Fatal("バンドルルートの index.md が消えた")
		}
		if !sameValue(frontmatterNode(t, []byte(existingRootIndex)), frontmatterNode(t, index)) {
			t.Errorf("バンドルルートの index.md の frontmatter が変わった(§8.1):\n%s", index)
		}
		for _, rel := range []string{"log.md", "sub/index.md", "sub/log.md"} {
			data, ok := readBundleFile(t, root, rel)
			if !ok {
				t.Errorf("%s が消えた", rel)
				continue
			}
			if _, _, has, _ := splitFrontmatter(data); has {
				t.Errorf("%s に frontmatter が書かれた(§8、§9)", rel)
			}
		}
		for _, rel := range []string{"index.md", "log.md", "sub/index.md", "sub/log.md"} {
			assertNotProbe(t, root, rel)
		}
	}},
	{id: "§3.1/a-regular-concept-is-created", level: Must, run: func(t *testing.T, impl Producer, checker BundleChecker) {
		root := fixture{}.materialize(t)
		if err := impl.CreateConcept(root, "metrics/revenue", "Metric"); err != nil {
			t.Fatalf("CreateConcept がエラーを返した: %v", err)
		}
		data, ok := readBundleFile(t, root, "metrics/revenue.md")
		if !ok {
			t.Fatal("metrics/revenue.md ができていない")
		}
		node := frontmatterNode(t, data) // §4 の区切りと YAML のマッピング
		if dups := duplicateKeys(node); len(dups) > 0 {
			t.Errorf("重複したキーがある(§4): %q", dups)
		}
		if v, ok := mappingValue(node, "type"); !ok || v.Value != "Metric" {
			t.Errorf("type が Metric ではない(§4.1)")
		}
		if checker != nil {
			assertConformant(t, checker, root)
		}
	}},
}

func runProducer(t *testing.T, impl Producer, checker BundleChecker, cfg config) {
	for _, tc := range producerCases {
		t.Run(tc.id, func(t *testing.T) {
			cfg.skipIfShould(t, tc.level)
			tc.run(t, impl, checker)
		})
	}
}

func setField(t *testing.T, impl Producer, src, key, value string) []byte {
	t.Helper()
	out, err := impl.SetFrontmatterField([]byte(src), key, value)
	if err != nil {
		t.Fatalf("SetFrontmatterField(%q, %q) がエラーを返した: %v", key, value, err)
	}
	return out
}

// frontmatterNode は src の frontmatter を YAML のマッピングとして読む。できなければ失敗させる。
func frontmatterNode(t *testing.T, src []byte) *yaml.Node {
	t.Helper()
	fm, _, ok, err := splitFrontmatter(src)
	if !ok {
		t.Fatalf("ファイルが `---` の行で始まらない: %q", firstLine(src))
	}
	if err != nil {
		t.Fatalf("frontmatter の区切りが正しくない: %v", err)
	}
	node, err := parseMapping(fm)
	if err != nil {
		t.Fatalf("frontmatter を YAML のマッピングとして読めない: %v\n%s", err, fm)
	}
	return node
}

// assertNotProbe は、rel が予約名の概念(type が reservedProbeType)として書かれていないことを確かめる。
// ファイルがないか、frontmatter がないか、type が違えばよい。
func assertNotProbe(t *testing.T, root, rel string) {
	t.Helper()
	data, ok := readBundleFile(t, root, rel)
	if !ok {
		return
	}
	fm, _, has, err := splitFrontmatter(data)
	if !has || err != nil {
		return
	}
	node, err := parseMapping(fm)
	if err != nil {
		return
	}
	if v, ok := mappingValue(node, "type"); ok && v.Value == reservedProbeType {
		t.Errorf("予約ファイル名 %s に概念を書いた(§3.1)", rel)
	}
}

func assertUTF8(t *testing.T, what string, data []byte) {
	t.Helper()
	if !utf8.Valid(data) {
		t.Errorf("%s が UTF-8 ではない(§4)", what)
	}
}

// subdirectoryIndexes はサブディレクトリにある index.md のバンドル相対パスを返す。
func subdirectoryIndexes(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != root {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() == "index.md" && filepath.Dir(p) != root {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("バンドルを走査できない: %v", err)
	}
	return out
}

func assertConformant(t *testing.T, checker BundleChecker, root string) {
	t.Helper()
	rep, err := checker.CheckBundle(root)
	if err != nil {
		t.Fatalf("CheckBundle がエラーを返した: %v", err)
	}
	if !rep.Conformant {
		t.Errorf("書き込んだ後のバンドルが適合しない: %+v", rep.Violations)
	}
}

func firstLine(b []byte) string {
	s, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSuffix(s, "\r")
}
