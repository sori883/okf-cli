package okfconformance

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// このファイルは、スイートが期待と出力を比べるときに使うモデル(semantic.go、uriref.go、structure.go、
// combin.go)のユニットテスト。等しい対と等しくない対の表で、モデルそのものを検査する。

func parseDoc(t *testing.T, src string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	if len(doc.Content) == 0 {
		return nil
	}
	return doc.Content[0]
}

func parseFM(t *testing.T, src string) *yaml.Node {
	t.Helper()
	n, err := parseMapping([]byte(src))
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	return n
}

func TestCanonicalValueIdentity(t *testing.T) {
	equal := [][2]string{
		{"x", "'x'"},
		{"x", `"x"`},
		{"x", "!!str x"},
		{"x", "! x"},
		{"x", "!<tag:yaml.org,2002:str> x"},
		{"x", "|-\n  x"},
		{"x", ">-\n  x"},
		{"16", "0x10"},
		{"12", "0o14"},
		{"014", "14"},
		{"+7", "7"},
		{"16", "!!int '0x10'"},
		{"16", `!!int "16"`},
		{"42.0", "!!float 42"},
		{"1.5", "!!float 15e-1"},
		{"1.5", "1.50"},
		{".inf", "+.Inf"},
		{".nan", ".NaN"},
		{"true", "True"},
		{"true", "TRUE"},
		{"true", "!!bool true"},
		{"true", `!!bool "true"`},
		{"null", "~"},
		{"null", "NULL"},
		{"null", ""},
		{"null", "!!null ''"},
		{"yes", `"yes"`},
		{"2026-06-30", `"2026-06-30"`},
		{"{ a: 1, b: [x] }", "b:\n  - x\na: 1"},
		{"[a, b]", "- a\n- b"},
		{"{ 0x10: a }", "{ 16: a }"},
		{"!custom x", "!custom x"},
		{"!custom x", "!custom 'x'"},
	}
	unequal := [][2]string{
		{"42", "!!float 42"},
		{"1", "1.0"},
		{"1", `"1"`},
		{"0.3", "!!str 0.3"},
		{"true", `"true"`},
		{"true", "yes"},
		{"null", `"null"`},
		{"null", `""`},
		{"x", "!custom x"},
		{"!custom x", "!other x"},
		{"[a, b]", "[b, a]"},
		{"[a, b]", "[c, d]"},
		{"{ a: 1 }", "{ b: 1 }"},
		{"{ a: 1 }", "{ a: 1, b: 2 }"},
		{"{ a: 1 }", "!!set { a: 1 }"},
		{"x", `"x "`},
		{"x", `"x\n"`},
	}
	for _, p := range equal {
		if a, b := canonical(parseDoc(t, p[0])), canonical(parseDoc(t, p[1])); a != b {
			t.Errorf("%q と %q は同じ値のはず: %s / %s", p[0], p[1], a, b)
		}
	}
	for _, p := range unequal {
		if a, b := canonical(parseDoc(t, p[0])), canonical(parseDoc(t, p[1])); a == b {
			t.Errorf("%q と %q は違う値のはず: %s", p[0], p[1], a)
		}
	}
	// alias は指す先の値
	n := parseFM(t, "a: &x { k: [1, 2] }\nb: *x\nc: { k: [1, 0x2] }\n")
	a, _ := mappingValue(n, "a")
	b, _ := mappingValue(n, "b")
	c, _ := mappingValue(n, "c")
	if !sameValue(a, b) || !sameValue(b, c) {
		t.Errorf("alias とその指す先、同じ値の別の書き方は同じ値のはず")
	}
}

func TestDuplicateKeysUseKeyIdentity(t *testing.T) {
	tests := []struct {
		fm   string
		dups int
		has  string // 重複の報告に含まれるべき文字列
	}{
		{"a: 1\nb: 2\n", 0, ""},
		{"a: 1\na: 2\n", 1, `str:"a"`},
		{"a: 1\n\"a\": 2\n", 1, `str:"a"`},
		{"a: 1\n!!str a: 2\n", 1, `str:"a"`},
		{"0x10: a\n16: b\n", 1, "int:16"},
		{"True: a\ntrue: b\n", 1, "bool:true"},
		{"null: a\n~: b\n", 1, "null"},
		{"1: a\n\"1\": b\n", 0, ""},
		{"1: a\n1.0: b\n", 0, ""},
		{"? [a, b]\n: x\n? [c, d]\n: y\n", 0, ""},
		{"? [a, b]\n: x\n? [a, b]\n: y\n", 1, "seq["},
		{"? { k: 1, k: 2 }\n: x\n", 1, "<key "},
		{"g: { by: x, by: y }\n", 1, `str:"by"`},
		{"v:\n  - { by: x, by: y }\n", 1, "[0]"},
		{"a: { b: { c: 1, \"c\": 2 } }\n", 1, `str:"c"`},
	}
	for _, tt := range tests {
		got := duplicateKeys(parseFM(t, tt.fm))
		if len(got) != tt.dups {
			t.Errorf("%q の重複キー = %q、期待は %d 件", tt.fm, got, tt.dups)
			continue
		}
		if tt.has != "" && !strings.Contains(strings.Join(got, " "), tt.has) {
			t.Errorf("%q の重複キー = %q、%q を含むはず", tt.fm, got, tt.has)
		}
	}
}

func TestMappingValueUsesKeyIdentity(t *testing.T) {
	tests := []struct {
		fm, key string
		found   bool
	}{
		{"type: A\n", "type", true},
		{"\"type\": A\n", "type", true},
		{"'type': A\n", "type", true},
		{"? type\n: A\n", "type", true},
		{"!!str type: A\n", "type", true},
		{"1: A\n", "1", false},
		{"\"1\": A\n", "1", true},
		{"true: A\n", "true", false},
		{"Type: A\n", "type", false},
	}
	for _, tt := range tests {
		if _, ok := mappingValue(parseFM(t, tt.fm), tt.key); ok != tt.found {
			t.Errorf("mappingValue(%q, %q) の有無 = %v、期待は %v", tt.fm, tt.key, ok, tt.found)
		}
	}
}

func TestSpecInstant(t *testing.T) {
	for _, f := range timestampForms {
		got, ok := specInstant(parseDoc(t, f.yaml))
		if ok != f.valid {
			t.Errorf("%s(%s): 読めたか = %v、期待は %v", f.name, f.yaml, ok, f.valid)
			continue
		}
		if ok && !got.Equal(f.at) {
			t.Errorf("%s(%s) = %v、期待は %v", f.name, f.yaml, got, f.at)
		}
	}
	same := [][2]string{
		{`"2026-06-25T09:00:00Z"`, `"2026-06-25T18:00:00+09:00"`},
		{`"2026-06-25"`, `2026-06-25T00:00:00Z`},
		{`"2026-06-25T09:00:00.000Z"`, `"2026-06-25T09:00:00Z"`},
	}
	for _, p := range same {
		a, ok1 := specInstant(parseDoc(t, p[0]))
		b, ok2 := specInstant(parseDoc(t, p[1]))
		if !ok1 || !ok2 || !a.Equal(b) {
			t.Errorf("%s と %s は同じ瞬間のはず", p[0], p[1])
		}
	}
}

func TestLostUnknownKeys(t *testing.T) {
	tests := []struct {
		name    string
		in, out string
		lost    int
		except  []string
	}{
		{"same", completeFM, completeFM, 0, nil},
		{"equivalent-integer-notation", "x-a: 1\n", "x-a: 0x1\n", 0, nil},
		{"known-key-changed", "title: a\nx-a: 1\n", "title: b\nx-a: 1\n", 0, nil},
		{"top-level-dropped", "x-a: 1\n", "type: A\n", 1, nil},
		{"value-changed", "x-a: 1\n", "x-a: 2\n", 1, nil},
		{"int-to-explicit-float", "x-a: 42\n", "x-a: !!float 42\n", 1, nil},
		{"string-to-tagged", "x-a: v\n", "x-a: !custom v\n", 1, nil},
		{"tag-kept", "x-a: !custom v\n", "x-a: !custom 'v'\n", 0, nil},
		{"integer-key-to-string-key", "1: a\n", "\"1\": a\n", 1, nil},
		{"complex-key-kept", "? [a, b]\n: x\n", "? [a, b]\n: x\n", 0, nil},
		{"complex-key-changed", "? [a, b]\n: x\n", "? [b, a]\n: x\n", 1, nil},
		{"explicitly-set-key-is-excepted", "x-a: 1\n", "x-a: 2\n", 0, []string{"x-a"}},
		{"except-is-top-level-only", "generated: { by: a, x-a: 1 }\n", "generated: { by: a, x-a: 2 }\n", 1, []string{"x-a"}},
		{"attester-key-dropped", "attester: { resource: /a.py, x-m: s }\n", "attester: { resource: /a.py }\n", 1, nil},
		{"list-entry-key-dropped", "sources: [{ resource: a, x-c: h }]\n", "sources: [{ resource: a }]\n", 1, nil},
		{"list-to-bare-mapping", "sources: [{ resource: a, x-c: h }]\n", "sources: { resource: a, x-c: h }\n", 0, nil},
		{"list-reordered", "sources: [{ resource: a, x-c: 1 }, { resource: b, x-c: 2 }]\n", "sources: [{ resource: b, x-c: 2 }, { resource: a, x-c: 1 }]\n", 0, nil},
		{"moved-to-other-entry", "sources: [{ resource: a, x-c: 1 }, { resource: b }]\n", "sources: [{ resource: a }, { resource: b, x-c: 1 }]\n", 1, nil},
		{"same-resource-entry-dropped", "sources: [{ id: a, resource: r, x-c: 1 }, { id: b, resource: r, x-c: 2 }]\n",
			"sources: [{ id: a, resource: r, x-c: 1 }]\n", 1, nil},
		{"same-resource-key-moved", "sources: [{ id: a, resource: r, x-c: 1 }, { id: b, resource: r }]\n",
			"sources: [{ id: a, resource: r }, { id: b, resource: r, x-c: 1 }]\n", 1, nil},
		{"one-output-cannot-explain-two-inputs", "sources: [{ resource: r, x-c: 1 }, { resource: r, x-c: 1 }]\n",
			"sources: [{ resource: r, x-c: 1 }]\n", 1, nil},
		{"verified-at-rewritten-to-the-same-instant", "verified: [{ by: \"human:a\", at: \"2026-06-25T09:00:00Z\", x-t: 1 }]\n",
			"verified: [{ by: \"human:a\", at: \"2026-06-25T18:00:00+09:00\", x-t: 1 }]\n", 0, nil},
		{"verified-at-changed-instant", "verified: [{ by: \"human:a\", at: \"2026-06-25T09:00:00Z\", x-t: 1 }]\n",
			"verified: [{ by: \"human:a\", at: \"2026-06-25T10:00:00Z\", x-t: 1 }]\n", 1, nil},
		{"nested-window-key-dropped", "sources: [{ resource: a, usage_window: { from: x, x-t: u } }]\n", "sources: [{ resource: a, usage_window: { from: x } }]\n", 1, nil},
		{"spec-key-with-tag-is-still-spec-key", "!!str title: a\nx-a: 1\n", "title: b\nx-a: 1\n", 0, nil},
	}
	for _, tt := range tests {
		if got := lostUnknownKeys(parseFM(t, tt.in), parseFM(t, tt.out), "", specSchema, tt.except...); len(got) != tt.lost {
			t.Errorf("%s: lostUnknownKeys = %q、期待は %d 件", tt.name, got, tt.lost)
		}
	}
	// ルートの index.md(すべてのキーを保つ。足すのはよい)
	in := parseFM(t, existingRootIndexFM)
	if lost := lostUnknownKeys(in, parseFM(t, existingRootIndexFM+"x-acme-generator: refimpl\n"), "", map[string][]string{}); len(lost) != 0 {
		t.Errorf("キーを足しただけのルートの index.md で失われたキー: %q", lost)
	}
	if lost := lostUnknownKeys(in, parseFM(t, strings.Replace(existingRootIndexFM, "license: CC-BY-4.0\n", "", 1)), "", map[string][]string{}); len(lost) != 1 {
		t.Errorf("license を消したルートの index.md で失われたキー: %q", lost)
	}
}

var existingRootIndexFM = func() string {
	fm, _, _, _ := splitFrontmatter([]byte(existingRootIndex))
	return string(fm)
}()

func TestMatchBipartite(t *testing.T) {
	// 貪欲に割り当てると 1 つ余る形
	got := matchBipartite([][]int{{0, 1}, {0}}, 2)
	if !slices.Equal(got, []int{1, 0}) {
		t.Errorf("matchBipartite = %v、期待は [1 0]", got)
	}
	if got := matchBipartite([][]int{{0}, {0}}, 1); slices.Contains(got, -1) == false {
		t.Errorf("出力 1 つで入力 2 つを説明できてしまう: %v", got)
	}
}

func TestResolveDestinationAndURIRefs(t *testing.T) {
	dests := []struct{ md, want string }{
		{"[x](my%20concept.md)", "my%20concept.md"},
		{"[x](my&#32;concept.md)", "my concept.md"},
		{"[x](a&amp;b.md)", "a&b.md"},
		{"[x](a\\#b.md)", "a#b.md"},
		{"[x](<a b.md>)", "a b.md"},
		{"[x][r]\n\n[r]: my&#32;concept.md", "my concept.md"},
	}
	for _, d := range dests {
		got := linkDestinations([]byte(d.md))
		if len(got) != 1 || got[0] != d.want {
			t.Errorf("linkDestinations(%q) = %q、期待は %q", d.md, got, d.want)
		}
	}
	files := map[string][]byte{"my concept.md": nil, "100%.md": nil, "a#b.md": nil, "q?.md": nil, "a%20b.md": nil, "sub/x.md": nil}
	tests := []struct {
		from, v string
		ok      bool
	}{
		{"c.md", "my%20concept.md", true},
		{"c.md", "my concept.md", false},
		{"c.md", "100%25.md", true},
		{"c.md", "100%.md", false},
		{"c.md", "a%23b.md", true},
		{"c.md", "a#b.md", false},
		{"c.md", "q%3F.md", true},
		{"c.md", "q?.md", false},
		{"c.md", "a%2520b.md", true},
		{"c.md", "a%20b.md", false},
		{"c.md", "sub/x.md#frag", true},
		{"sub/y.md", "x.md?view=1", true},
		{"c.md", "a{b}.md", false},
		{"c.md", "https://example.com/a%20b", true},
		{"c.md", "%E6%A6%82.md", true},
		{"c.md", "概.md", true},
		{"c.md", "a#b#c.md", false},
	}
	for _, tt := range tests {
		if p := writtenRefProblem(tt.from, tt.v, files); (p == "") != tt.ok {
			t.Errorf("writtenRefProblem(%q, %q) = %q、期待は ok=%v", tt.from, tt.v, p, tt.ok)
		}
	}
	// スイート自身の解決は、resolveCases の期待をすべて満たす
	for _, c := range resolveCases {
		got := resolveRef(c.from, c.ref)
		if got.Kind != c.want.Kind || (got.Kind == ResolvedInBundle && got.Path != c.want.Path) {
			t.Errorf("%s: resolveRef(%q, %q) = %+v、期待は %+v", c.id, c.from, c.ref, got, c.want)
		}
	}
	// パスフィールドの値の取り出し
	fm := parseFM(t, "resource: a b.md\nsources: [{ resource: x y }]\nexecutor: { resource: e.md }\nattester: { resource: t.py }\ncomputation: c.sql\nsuperseded_by: s.md\n")
	got := pathFieldValues(fm)
	want := map[string]string{"resource": "a b.md", "executor.resource": "e.md", "attester.resource": "t.py", "computation": "c.sql", "superseded_by": "s.md"}
	if len(got) != len(want) {
		t.Errorf("pathFieldValues = %v、期待は %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("pathFieldValues[%s] = %q、期待は %q", k, got[k], v)
		}
	}
}

func TestLogDateProblems(t *testing.T) {
	tests := []struct {
		body string
		bad  int
	}{
		{"# Log\n\n## 2026-05-22\n\n## 2026-05-15\n", 0},
		{"## 2026-05-15\n\n## 2026-05-22\n", 1},
		{"### 2026/05/22\n", 1},
		{"2026.05.22\n===\n", 1},
		{"## 1.2.3\n", 0},
		{"26-05-22\n---\n", 1},
		{"## 10.12.01\n", 0},
		{"## 2026-05/22\n", 1},
		{"## Notes\n\n## Week 3\n", 0},
		{"# 2026-05-22 #\n\n###### 2026-05-15\n", 0},
		{"# 2026-05-15\n\nx\n\n2026-05-22\n---\n", 1},
		{"```\n## 2026/05/22\n```\n", 0},
	}
	for _, tt := range tests {
		if got := logDateProblems([]byte(tt.body)); len(got) != tt.bad {
			t.Errorf("logDateProblems(%q) = %q、期待は %d 件", tt.body, got, tt.bad)
		}
	}
}

// TestStructuralCheckerAgreesWithLayerA は、層 D の不変条件に使うスイート自身の構造の検査が、
// 層 A のすべてのケースの期待と一致することを確かめる(層 D の検査が層 A と別の規則にならないように)。
func TestStructuralCheckerAgreesWithLayerA(t *testing.T) {
	for _, c := range bundleCases {
		root := c.fx.materialize(t)
		got := structuralViolations(bundleFiles(t, root))
		if c.want && len(got) > 0 {
			t.Errorf("%s: 適合のはずだが、構造の検査は %q を違反とした", c.id, got)
		}
		if !c.want {
			if len(got) == 0 {
				t.Errorf("%s: 不適合のはずだが、構造の検査は違反を見つけない", c.id)
			}
			for _, f := range got {
				if !slices.Contains(c.mayBad, f) {
					t.Errorf("%s: 構造の検査の違反 %q は不適合の原因ではない(%q)", c.id, f, c.mayBad)
				}
			}
		}
	}
}

func TestPairwiseCoversEveryPair(t *testing.T) {
	for _, sizes := range [][]int{{2, 3}, {3, 8, 4, 3, 1}, {3, 8, 4, 3, 3}, {7, 9, 3}, {2, 2, 2, 2}} {
		rows := pairwise(sizes...)
		for a := range sizes {
			for b := a + 1; b < len(sizes); b++ {
				for va := range sizes[a] {
					for vb := range sizes[b] {
						found := false
						for _, r := range rows {
							if r[a] == va && r[b] == vb {
								found = true
								break
							}
						}
						if !found {
							t.Errorf("pairwise(%v) に次元 %d=%d と次元 %d=%d の組がない", sizes, a, va, b, vb)
						}
					}
				}
			}
		}
		if again := pairwise(sizes...); !slices.EqualFunc(rows, again, slices.Equal) {
			t.Errorf("pairwise(%v) が決定論的でない", sizes)
		}
	}
	if got := len(product(2, 3, 4)); got != 24 {
		t.Errorf("product(2,3,4) の行数 = %d", got)
	}
}
