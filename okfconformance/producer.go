package okfconformance

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// producerCase は層 D のケース 1 件。
// どのケースも、操作の出力すべてを invariants.go の不変条件に通す。
// run が持つのは、その操作に固有の期待だけ。
type producerCase struct {
	id     string
	level  Level
	matrix string // 行列から作ったケースなら行列の名前
	run    func(t *testing.T, impl Producer, checker BundleChecker)
}

// existingConcept は、仕様外のキーをあらゆる階層に持つ既存の概念。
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

// completeComputation は、仕様が定義するマッピング(sources[]、sources[].usage_window、generated、
// verified[]、executor、attester、parameters[]、usage_window)のすべてに拡張キーを持つ、
// 完全な Attested Computation。フロー形式とブロック形式、複数行のスカラー、anchor と alias を含む。
const completeComputation = "---\n" +
	"type: Attested Computation\n" +
	"title: Revenue\n" +
	"x-acme-owner: finance\n" +
	"description: >\n" +
	"  Recognized revenue,\n" +
	"  folded onto one line.\n" +
	"tags: [finance, revenue]\n" +
	"status: stable\n" +
	"runtime: bigquery\n" +
	"parameters:\n" +
	"  - { name: year, type: integer, required: true, x-acme-hint: fiscal }\n" +
	"  - name: region\n" +
	"    type: string\n" +
	"    x-acme-values: [emea, apac]\n" +
	"executor:\n" +
	"  resource: /references/run.md\n" +
	"  receipt: [job_id, executed_sql]\n" +
	"  x-acme-timeout: 30s\n" +
	"attester:\n" +
	"  resource: /references/check.py\n" +
	"  x-acme-mode: strict\n" +
	"generated: { by: reference_agent/gemini-2.5-pro, at: \"2026-06-20T14:00:00Z\", x-acme-run: 42 }\n" +
	"verified:\n" +
	"  - { by: \"human:ahormati\", at: \"2026-06-25T09:00:00Z\", x-acme-ticket: FIN-1 }\n" +
	"  - { by: \"process:nightly\", at: 2026-06-26, x-acme-job: 7 }\n" +
	"stale_after: \"2026-12-31T00:00:00Z\"\n" +
	"sources:\n" +
	"  - id: rev-policy\n" +
	"    resource: https://wiki.acme/finance/revenue-recognition\n" +
	"    x-acme-confidence: 0x10\n" +
	"    usage_count: 12\n" +
	"    usage_window: { from: \"2026-05-01\", to: \"2026-05-31\", x-acme-tz: UTC }\n" +
	"  - id: dash\n" +
	"    resource: https://bi.acme.example/dash\n" +
	"    x-acme-weight: 1.5\n" +
	"usage_window: { from: \"2026-06-01T00:00:00Z\", to: \"2026-06-30T00:00:00Z\", x-acme-source: bq }\n" +
	"x-acme-meta:\n" +
	"  anchor: &shared { deep: [1, 2, 3] }\n" +
	"  alias: *shared\n" +
	"  text: |\n" +
	"    line one\n" +
	"    line two\n" +
	"---\n" +
	"\n" +
	"# Computation\n" +
	"\n" +
	"```sql\n" +
	"SELECT SUM(amount) FROM revenue WHERE fiscal_year = @year\n" +
	"```\n"

// minimalConcept は type だけの概念。
const minimalConcept = "---\ntype: Reference\n---\n"

// tricky は、意味で比べないと区別できない仕様外のキーと値を持つ概念。
// 明示的なタグ、整数・真偽値・複合のキー、同じ resource で id の違う sources のエントリ、
// 同じ瞬間を違う書き方で書いた verified の事象を含む。
const trickyConcept = "---\n" +
	"type: Reference\n" +
	"\"description\": Old description written with a quoted key\n" +
	"!!str x-acme-owner: tagged key\n" +
	"x-acme-int: 42\n" +
	"x-acme-float: !!float 42\n" +
	"x-acme-str: !!str 0.3\n" +
	"x-acme-tagged: !custom value\n" +
	"x-acme-hex: 0x10\n" +
	"? [a, b]\n" +
	": complex key\n" +
	"1: integer key\n" +
	"\"1\": string key\n" +
	"True: boolean key\n" +
	"sources:\n" +
	"  - { id: a, resource: https://example.com/same, x-acme-k: from-a }\n" +
	"  - { id: b, resource: https://example.com/same, x-acme-k: from-b }\n" +
	"  - { resource: https://example.com/same, x-acme-k: without-id }\n" +
	"verified:\n" +
	"  - { by: \"human:a\", at: \"2026-06-25T09:00:00Z\", x-acme-t: first }\n" +
	"  - { by: \"human:a\", at: \"2026-06-25T18:00:00+09:00\", x-acme-t: second }\n" +
	"parameters:\n" +
	"  - { name: y, type: integer, x-acme-p: one }\n" +
	"  - { name: z, type: integer, x-acme-p: two }\n" +
	"---\n"

// setFieldInputs は SetFrontmatterField に渡す既存ファイル。
var setFieldInputs = []struct{ name, src string }{
	{"concept-with-extension-keys", existingConcept},
	{"complete-attested-computation", completeComputation},
	{"minimal-concept", minimalConcept},
	{"tricky-keys-and-entries", trickyConcept},
}

// setFieldKeys は設定するキー。既存のキーの置き換えと、新しいキーの追加。
// x-acme-owner は入力によっては既存の拡張キー(置き換えると、そのキーは保存の対象から外れる)。
var setFieldKeys = []string{"title", "description", "x-acme-new", "x-acme-owner"}

// setFieldValues は設定する文字列の値。どれも、数値や真偽値に見えない値。
var setFieldValues = []struct{ name, value string }{
	{"plain", "New value"},
	{"utf-8", "売上の定義"},
	{"yaml-indicators", "a: b # c [d] {e} 'f' \"g\""},
	{"multi-line", "line one\nline two"},
}

// numberLikeValues は、数値や真偽値に見える値(§4 の SHOULD)。
var numberLikeValues = []string{"0.3", "42", "true", "false", "0x1F", "1e3", "null"}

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

// rootIndexWithoutVersion は、okf_version を持たず、メタデータと拡張キーだけを持つバンドルルートの index.md。
const rootIndexWithoutVersion = `---
title: Acme without version
x-acme-owner: data-platform
---

# Index
`

// reservedProbeType は予約ファイル名で概念を作らせようとするときの type。
const reservedProbeType = "Reserved Name Probe"

// producerBundles は層 D の操作を試すバンドル。どれも、操作の前は適合する。
var producerBundles = []struct {
	name string
	fx   fixture
}{
	{"with-root-index-and-reserved-files", fixture{files: map[string]string{
		"index.md":             existingRootIndex,
		"log.md":               "# Directory Update Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
		"concept.md":           "---\ntype: Reference\ndescription: ルートの概念。\n---\n",
		"tables/orders.md":     "---\ntype: BigQuery Table\ndescription: One row per order.\n---\n",
		"tables/index.md":      "# Tables\n\n* [Orders](orders.md) - One row per order.\n",
		"tables/log.md":        "# Tables Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
		"calc/revenue.md":      completeComputation,
		"ext.md":               existingConcept,
		"deep/a/b/leaf.md":     "---\ntype: Reference\n---\n",
		"deep/a/b/log.md":      "# Leaf Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
		"references/run.md":    "# Run\n",
		"references/check.py":  "# 資産\n",
		"metrics/売上.md":        "---\ntype: Metric\ndescription: 売上。\n---\n",
		"my concept.md":        "---\ntype: Reference\ndescription: 名前に空白がある。\n---\n",
		"metric#old.md":        "---\ntype: Metric\ndescription: 名前に # がある。\n---\n",
		"tables/with space.md": "---\ntype: Reference\n---\n",
		"100%.md":              "---\ntype: Reference\n---\n",
		"a%20b.md":             "---\ntype: Reference\n---\n",
		"c++.md":               "---\ntype: Reference\n---\n",
		"what?.md":             "---\ntype: Reference\n---\n",
		"refs/source.md":       "---\ntype: Reference\nresource: \"../my%20concept.md\"\n---\n",
	}}},
	{"root-index-without-version", fixture{files: map[string]string{
		"index.md":     rootIndexWithoutVersion,
		"concept.md":   "---\ntype: Reference\n---\n",
		"sub/a%25b.md": "---\ntype: Reference\n---\n",
		"sub/x y#z.md": "---\ntype: Reference\n---\n",
		"sub/log.md":   "# Sub Log\n\n## 2026-05-23\n\n* x\n\n## 2026-05-22\n\n* y\n",
	}}},
	{"without-root-index", fixture{files: map[string]string{
		"concept.md":       "---\ntype: Reference\ndescription: ルートの概念。\n---\n",
		"tables/orders.md": "---\ntype: BigQuery Table\ndescription: One row per order.\n---\n",
		"tables/index.md":  "# Tables\n\n* [Orders](orders.md) - One row per order.\n",
		"log.md":           "# Directory Update Log\n\n## 2026-05-22\n* **Creation**: Created.\n",
		"my concept.md":    "---\ntype: Reference\n---\n",
		"metric#old.md":    "---\ntype: Metric\n---\n",
	}}},
	{"empty", fixture{}},
}

// producerCases は層 D のケースの表。
var producerCases = concat(setFieldCases(), createCases(), regenerateCases())

// setFieldCases は SetFrontmatterField の行列(入力 × キー × 値)と、SHOULD のケース。
func setFieldCases() []producerCase {
	var cases []producerCase
	for _, in := range setFieldInputs {
		for _, key := range setFieldKeys {
			for _, v := range setFieldValues {
				in, key, v := in, key, v
				cases = append(cases, producerCase{
					id:     "§4.1/set-field/" + in.name + "/" + key + "/" + v.name,
					level:  Must,
					matrix: "set-field",
					run: func(t *testing.T, impl Producer, _ BundleChecker) {
						out := setField(t, impl, in.src, key, v.value)
						node := checkModifiedConcept(t, []byte(in.src), out, key)
						if node == nil {
							return
						}
						got, ok := mappingValue(node, key)
						if !ok || canonical(got) != strCanon(v.value) {
							t.Errorf("%s の値が文字列 %q になっていない: %s", key, v.value, canonical(got))
						}
					},
				})
			}
		}
		in := in
		cases = append(cases,
			producerCase{id: "§4/quote-values-that-look-like-numbers-or-booleans/" + in.name, level: Should, matrix: "set-field",
				run: func(t *testing.T, impl Producer, _ BundleChecker) {
					for _, v := range numberLikeValues {
						out := setField(t, impl, in.src, "x-acme-value", v)
						node := checkModifiedConcept(t, []byte(in.src), out, "x-acme-value")
						if node == nil {
							continue
						}
						got, ok := mappingValue(node, "x-acme-value")
						if !ok || canonical(got) != strCanon(v) || !isQuoted(got) {
							t.Errorf("値 %q が引用符付きの文字列として書かれていない(§4 SHOULD): %s", v, canonical(got))
						}
					}
				}},
			producerCase{id: "§4/do-not-reserialize-unchanged-values/" + in.name, level: Should, matrix: "set-field",
				run: func(t *testing.T, impl Producer, _ BundleChecker) {
					out := setField(t, impl, in.src, "title", "New title")
					checkModifiedConcept(t, []byte(in.src), out, "title")
					fmBefore, _, _, _ := splitFrontmatter([]byte(in.src))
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
		)
	}
	return cases
}

// createIDs は CreateConcept で作る概念。
var createIDs = []struct{ name, id, typ string }{
	{"root", "new-concept", "Metric"},
	{"subdirectory", "metrics/revenue", "Metric"},
	{"deep", "deep/a/b/c/leaf", "Reference"},
	{"utf-8-path", "概念/利益", "指標"},
	{"attested-computation", "calc/new", "Attested Computation"},
	{"type-that-looks-like-a-number", "kinds/numeric", "2026"},
	{"type-that-looks-like-a-boolean", "kinds/boolean", "true"},
	{"type-with-yaml-indicators", "kinds/indicators", "Kind: #1 [x]"},
}

// reservedIDs は予約ファイル名になる ID(§3.1)。
var reservedIDs = []string{"index", "log", "tables/index", "tables/log", "deep/a/b/index", "deep/a/b/log", "fresh/index", "fresh/log"}

func createCases() []producerCase {
	var cases []producerCase
	for _, b := range producerBundles {
		b := b
		for _, c := range createIDs {
			c := c
			cases = append(cases, producerCase{
				id: "§3.1/create-concept/" + b.name + "/" + c.name, level: Must, matrix: "create-concept",
				run: func(t *testing.T, impl Producer, checker BundleChecker) {
					root := b.fx.materialize(t)
					before := bundleFiles(t, root)
					if err := impl.CreateConcept(root, c.id, c.typ); err != nil {
						t.Fatalf("CreateConcept がエラーを返した: %v", err)
					}
					checkBundleAfter(t, root, before)
					data, ok := readBundleFile(t, root, c.id+".md")
					if !ok {
						t.Fatalf("%s.md ができていない", c.id)
					}
					node := checkFrontmatterBytes(t, c.id+".md", data)
					if v, ok := mappingValue(node, "type"); !ok || canonical(v) != strCanon(c.typ) {
						t.Errorf("type が %q ではない(§4.1)", c.typ)
					}
					if checker != nil {
						assertConformant(t, checker, root)
					}
				},
			})
		}
		cases = append(cases, producerCase{
			id: "§3.1/reserved-filenames-are-not-used-for-concepts/" + b.name, level: Must, matrix: "create-concept",
			run: func(t *testing.T, impl Producer, checker BundleChecker) {
				root := b.fx.materialize(t)
				for _, id := range reservedIDs {
					before := bundleFiles(t, root)
					_ = impl.CreateConcept(root, id, reservedProbeType) // 断ってよい
					checkBundleAfter(t, root, before)
					assertNotProbe(t, root, id+".md")
				}
				if checker != nil {
					assertConformant(t, checker, root)
				}
			},
		})
	}
	return cases
}

func regenerateCases() []producerCase {
	var cases []producerCase
	for _, b := range producerBundles {
		b := b
		_, hadIndex := b.fx.files["index.md"]
		cases = append(cases, producerCase{
			id: "§8.1/regenerate-index/" + b.name, level: Must, matrix: "regenerate-index",
			run: func(t *testing.T, impl Producer, checker BundleChecker) {
				root := b.fx.materialize(t)
				before := bundleFiles(t, root)
				if err := impl.RegenerateIndex(root); err != nil {
					t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
				}
				checkBundleAfter(t, root, before)
				if checker != nil {
					assertConformant(t, checker, root)
				}
			},
		})
		if !hadIndex {
			cases = append(cases, producerCase{
				id: "§8.1/new-root-index-declares-okf-version/" + b.name, level: Should, matrix: "regenerate-index",
				run: func(t *testing.T, impl Producer, _ BundleChecker) {
					root := b.fx.materialize(t)
					if err := impl.RegenerateIndex(root); err != nil {
						t.Fatalf("RegenerateIndex がエラーを返した: %v", err)
					}
					data, ok := readBundleFile(t, root, "index.md")
					if !ok {
						t.Fatal("RegenerateIndex の後にバンドルルートの index.md がない")
					}
					node := checkFrontmatterBytes(t, "index.md", data)
					v, ok := mappingValue(node, "okf_version")
					if !ok {
						t.Fatal("バンドルルートの index.md に okf_version がない")
					}
					if !isQuoted(v) || v.Value != "0.3" {
						t.Errorf(`okf_version は引用符付きの "0.3"(§8.1、§12)。値 %q、引用符 %v`, v.Value, isQuoted(v))
					}
				},
			})
		}
	}
	return cases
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

// assertNotProbe は、rel が予約名の概念(type が reservedProbeType)として書かれていないことを確かめる。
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

// isQuoted はスカラーが引用符(シングルかダブル)で書かれているかを返す。
func isQuoted(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0
}

func firstLine(b []byte) string {
	s, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSuffix(s, "\r")
}
