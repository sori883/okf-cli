package okfconformance

// このファイルはスイート自身の自己検査。実装がなくても意味のあるテストとして残る。
// ケースの名前、フィクスチャ、期待値の表、付録 A の写し、README の対応表が
// 互いに食い違っていないことを確かめる。

import (
	"bufio"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// specPath はリポジトリにある仕様書。パッケージのディレクトリからの相対パス。
const specPath = "../.docs/okf-v0.3/SPEC.md"

// caseIDPattern はケースの名前の形。節番号(または AppendixA)と、短い説明。
var caseIDPattern = regexp.MustCompile(`^(§[0-9]+(\.[0-9]+)*|AppendixA)/[A-Za-z0-9][A-Za-z0-9._:/\-]*$`)

// allCaseIDs は全層のケースの名前を層ごとに返す。
func allCaseIDs() map[string][]string {
	ids := map[string][]string{}
	for _, c := range bundleCases {
		ids[layerBundle] = append(ids[layerBundle], c.id)
	}
	for _, c := range consumerCases {
		ids[layerConsumer] = append(ids[layerConsumer], c.id)
	}
	for _, c := range resolveCases {
		ids[layerConsumer] = append(ids[layerConsumer], c.id)
	}
	for _, c := range warningCases {
		ids[layerWarning] = append(ids[layerWarning], c.id)
	}
	for _, c := range currentCases {
		ids[layerCurrent] = append(ids[layerCurrent], c.id)
	}
	for _, c := range producerCases {
		ids[layerProducer] = append(ids[layerProducer], c.id)
	}
	return ids
}

func TestCaseIDsHaveSectionAndAreUnique(t *testing.T) {
	for layer, ids := range allCaseIDs() {
		seen := map[string]bool{}
		for _, id := range ids {
			if !caseIDPattern.MatchString(id) {
				t.Errorf("%s: ケース名 %q が「§<節>/<説明>」の形ではない", layer, id)
			}
			if seen[id] {
				t.Errorf("%s: ケース名 %q が重複している", layer, id)
			}
			seen[id] = true
		}
		if len(ids) == 0 {
			t.Errorf("%s: ケースがない", layer)
		}
	}
}

func TestCaseSectionsExistInSpec(t *testing.T) {
	spec := readSpec(t)
	headings := map[string]bool{}
	re := regexp.MustCompile(`^#{2,3} ([0-9]+(\.[0-9]+)*)\.? `)
	for _, line := range strings.Split(spec, "\n") {
		if m := re.FindStringSubmatch(line); m != nil {
			headings[m[1]] = true
		}
	}
	for layer, ids := range allCaseIDs() {
		for _, id := range ids {
			sec, _, _ := strings.Cut(id, "/")
			if sec == "AppendixA" {
				continue
			}
			if num := strings.TrimPrefix(sec, "§"); !headings[num] {
				t.Errorf("%s: ケース %q の節 %s は仕様書の見出しにない", layer, id, sec)
			}
		}
	}
}

func TestCaseLevelsAreSet(t *testing.T) {
	valid := []Level{Must, Should}
	for _, c := range consumerCases {
		if !slices.Contains(valid, c.level) {
			t.Errorf("層 B のケース %q の level が %q", c.id, c.level)
		}
	}
	for _, c := range producerCases {
		if !slices.Contains(valid, c.level) {
			t.Errorf("層 D のケース %q の level が %q", c.id, c.level)
		}
	}
}

// usedFixtureDirs はケースが使う埋め込みのフィクスチャのディレクトリ。
func usedFixtureDirs() map[string]bool {
	used := map[string]bool{}
	for _, c := range bundleCases {
		used[c.fx.dir] = true
	}
	for _, c := range consumerCases {
		used[c.fx.dir] = true
	}
	for _, c := range warningCases {
		used[c.fx.dir] = true
	}
	for _, c := range currentCases {
		used[c.fx.dir] = true
	}
	delete(used, "")
	return used
}

func TestFixtureDirsExistAndAreUsed(t *testing.T) {
	used := usedFixtureDirs()
	for dir := range used {
		info, err := fs.Stat(bundlesFS, path.Join(bundlesDir, dir))
		if err != nil || !info.IsDir() {
			t.Errorf("フィクスチャ %q が埋め込まれていない: %v", dir, err)
		}
	}
	// 埋め込んだバンドルのうち、どのケースも使わないものがないこと。
	// conformance/ の下は 1 つずつが 1 つのバンドル。
	var bundles []string
	entries, err := fs.ReadDir(bundlesFS, bundlesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "conformance" {
			sub, err := fs.ReadDir(bundlesFS, path.Join(bundlesDir, "conformance"))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range sub {
				bundles = append(bundles, "conformance/"+s.Name())
			}
			continue
		}
		bundles = append(bundles, e.Name())
	}
	for _, b := range bundles {
		if !used[b] {
			t.Errorf("フィクスチャ %q をどのケースも使っていない", b)
		}
	}
}

func TestFixturesAreReadableAndMaterialize(t *testing.T) {
	for dir := range usedFixtureDirs() {
		root := fixture{dir: dir}.materialize(t)
		err := fs.WalkDir(bundlesFS, path.Join(bundlesDir, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			want, err := bundlesFS.ReadFile(p)
			if err != nil {
				return err
			}
			rel := strings.TrimPrefix(p, path.Join(bundlesDir, dir)+"/")
			got, ok := readBundleFile(t, root, rel)
			if !ok || string(got) != string(want) {
				t.Errorf("%s/%s が一時ディレクトリに正しく書かれていない", dir, rel)
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s を走査できない: %v", dir, err)
		}
	}
}

func TestMaterializeOutsideAndSymlinks(t *testing.T) {
	root := fixture{
		files:    map[string]string{"in.md": "in"},
		outside:  map[string]string{"out/x.md": "out"},
		symlinks: map[string]string{"link.md": "../out/x.md"},
	}.materialize(t)
	if filepath.Base(root) != bundleRootName {
		t.Errorf("バンドルルートの名前 = %q", filepath.Base(root))
	}
	if b, err := os.ReadFile(filepath.Join(root, "..", "out", "x.md")); err != nil || string(b) != "out" {
		t.Errorf("バンドルの外のファイルがない: %v", err)
	}
	target, err := os.Readlink(filepath.Join(root, "link.md"))
	if err != nil || filepath.ToSlash(target) != "../out/x.md" {
		t.Errorf("シンボリックリンク = %q, %v", target, err)
	}
}

// fixtureHasFile は fixture にバンドル相対パス rel のファイルがあるかを返す。
func fixtureHasFile(fx fixture, rel string) bool {
	if _, ok := fx.files[rel]; ok {
		return true
	}
	if fx.dir == "" {
		return false
	}
	_, err := fs.Stat(bundlesFS, path.Join(bundlesDir, fx.dir, rel))
	return err == nil
}

func TestExpectationsReferToFilesInTheFixture(t *testing.T) {
	for _, c := range consumerCases {
		for _, e := range c.expect {
			for _, id := range e.conceptIDs() {
				if !fixtureHasFile(c.fx, id+".md") {
					t.Errorf("ケース %q の期待が参照する %q.md がフィクスチャにない", c.id, id)
				}
			}
		}
	}
	for _, c := range bundleCases {
		for _, f := range c.mayBad {
			if !fixtureHasFile(c.fx, f) {
				t.Errorf("ケース %q の違反ファイル %q がフィクスチャにない", c.id, f)
			}
		}
		if c.want && len(c.mayBad) > 0 {
			t.Errorf("ケース %q は適合なのに違反ファイルがある", c.id)
		}
		if !c.want && len(c.mayBad) == 0 {
			t.Errorf("ケース %q は不適合なのに違反ファイルがない", c.id)
		}
	}
	for _, c := range currentCases {
		for _, id := range slices.Concat(c.included, c.excluded) {
			if !fixtureHasFile(c.fx, id+".md") {
				t.Errorf("ケース %q が参照する %q.md がフィクスチャにない", c.id, id)
			}
		}
	}
	for _, c := range warningCases {
		for _, w := range slices.Concat(c.want, c.notWant) {
			if !fixtureHasFile(c.fx, w.File) {
				t.Errorf("ケース %q の警告のファイル %q がフィクスチャにない", c.id, w.File)
			}
		}
	}
}

func TestExpectationTablesHaveNoContradictions(t *testing.T) {
	// 同じケースの中で、同じ概念に食い違う期待を書いていないこと。
	for _, c := range consumerCases {
		seen := map[string]expectation{}
		for _, e := range c.expect {
			var key string
			switch v := e.(type) {
			case tierIs:
				key = "tier:" + v.id
			case freshIs:
				key = "fresh:" + v.id
			case attestableIs:
				key = "attestable:" + v.id
			case statusIs:
				key = "status:" + v.id
			case computationIs:
				key = "computation:" + v.id
			default:
				continue
			}
			if prev, ok := seen[key]; ok && prev != e {
				t.Errorf("ケース %q に %s の食い違う期待がある", c.id, key)
			}
			seen[key] = e
		}
		for _, e := range c.expect {
			if cs, ok := e.(conceptSet); ok {
				for _, other := range c.expect {
					if nc, ok := other.(notConcepts); ok {
						for _, id := range nc {
							if slices.Contains(cs, id) {
								t.Errorf("ケース %q で %q が概念でもあり概念でもない", c.id, id)
							}
						}
					}
				}
			}
		}
	}
}

func TestAppendixATableNowsAreInTheTablePeriod(t *testing.T) {
	from := mustTime("2026-06-15T00:00:00Z")
	to := mustTime("2026-12-31T00:00:00Z")
	n := 0
	for _, c := range consumerCases {
		if !strings.HasPrefix(c.id, "AppendixA/table-at-") {
			continue
		}
		n++
		if c.now.Before(from) || !c.now.Before(to) {
			t.Errorf("ケース %q の now %s は付録 A の表の条件(2026-06-15 以降、2026-12-31 より前)を満たさない", c.id, c.now)
		}
		want := "AppendixA/table-at-" + c.now.UTC().Format(time.RFC3339)
		if c.id != want {
			t.Errorf("ケース名 %q と now %s が合わない", c.id, c.now)
		}
	}
	if n < 3 {
		t.Errorf("付録 A の表のケースが %d 件しかない", n)
	}
	if defaultNow.Before(from) || !defaultNow.Before(to) {
		t.Errorf("defaultNow %s は付録 A の表の条件を満たさない", defaultNow)
	}
}

// TestAppendixAFixtureMatchesSpec は付録 A のフィクスチャが仕様書の写しと同じであることを確かめる。
func TestAppendixAFixtureMatchesSpec(t *testing.T) {
	spec := readSpec(t)
	_, appendix, ok := strings.Cut(spec, "## Appendix A")
	if !ok {
		t.Fatal("仕様書に Appendix A がない")
	}
	appendix, _, _ = strings.Cut(appendix, "## Appendix B")
	for _, name := range []string{"index.md", "metrics/income-statement.md", "computations/revenue.md", "computations/profit.md"} {
		want, ok := codeBlockAfter(appendix, "`"+name+"`")
		if !ok {
			t.Errorf("仕様書の付録 A に %s のコードブロックがない", name)
			continue
		}
		got, err := bundlesFS.ReadFile(path.Join(bundlesDir, "appendix-a", name))
		if err != nil {
			t.Errorf("フィクスチャに %s がない: %v", name, err)
			continue
		}
		if string(got) != want {
			t.Errorf("フィクスチャの %s が仕様書の付録 A と違う\n--- フィクスチャ\n%s\n--- 仕様書\n%s", name, got, want)
		}
	}
}

// codeBlockAfter は text の中で、marker で始まる行の次にあるフェンスドコードブロックの中身を返す。
func codeBlockAfter(text, marker string) (string, bool) {
	sc := bufio.NewScanner(strings.NewReader(text))
	state, fence := 0, ""
	var b strings.Builder
	for sc.Scan() {
		line := sc.Text()
		switch state {
		case 0:
			if strings.HasPrefix(line, marker) {
				state = 1
			}
		case 1:
			if strings.HasPrefix(line, "```") {
				fence = line
				state = 2
			}
		case 2:
			if line == fence {
				return b.String(), true
			}
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return "", false
}

func readReadme(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("README.md を読めない: %v", err)
	}
	return string(data)
}

// TestReadmeListsEveryCase: 手で書いたケースは 1 件ずつ、行列から作ったケースは行列の名前を、README.md に載せる。
func TestReadmeListsEveryCase(t *testing.T) {
	readme := readReadme(t)
	inMatrix := map[string]bool{}
	for _, m := range matrixNames() {
		for _, id := range generatedIDs(m) {
			inMatrix[id] = true
		}
		if !strings.Contains(readme, "`matrix:"+m+"`") {
			t.Errorf("行列 %q が README.md にない(`matrix:%s` と書く)", m, m)
		}
	}
	for layer, ids := range allCaseIDs() {
		for _, id := range ids {
			if inMatrix[id] {
				continue
			}
			if !strings.Contains(readme, "`"+id+"`") {
				t.Errorf("%s: ケース %q が README.md の対応表にない", layer, id)
			}
		}
	}
}

func TestSplitFrontmatter(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantFM   string
		wantBody string
		wantOK   bool
		wantErr  bool
	}{
		{name: "frontmatter-and-body", src: "---\ntype: A\n---\nbody\n", wantFM: "type: A\n", wantBody: "body\n", wantOK: true},
		{name: "no-frontmatter", src: "# Title\n", wantBody: "# Title\n"},
		{name: "leading-blank-line", src: "\n---\ntype: A\n---\n", wantBody: "\n---\ntype: A\n---\n"},
		{name: "trailing-space-on-first-line", src: "--- \ntype: A\n---\n", wantBody: "--- \ntype: A\n---\n"},
		{name: "indented-delimiter-does-not-close", src: "---\nd: |\n  ---\ntype: A\n---\nb", wantFM: "d: |\n  ---\ntype: A\n", wantBody: "b", wantOK: true},
		{name: "closes-at-the-first-delimiter", src: "---\na: 1\n---\nx\n---\n", wantFM: "a: 1\n", wantBody: "x\n---\n", wantOK: true},
		{name: "closing-line-at-end-of-file", src: "---\na: 1\n---", wantFM: "a: 1\n", wantBody: "", wantOK: true},
		{name: "unclosed", src: "---\na: 1\n", wantOK: true, wantErr: true},
		{name: "crlf", src: "---\r\ntype: A\r\n---\r\nbody\r\n", wantFM: "type: A\r\n", wantBody: "body\r\n", wantOK: true},
		{name: "crlf-closing-only", src: "---\ntype: A\n---\r\nbody\n", wantFM: "type: A\n", wantBody: "body\n", wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body, ok, err := splitFrontmatter([]byte(tt.src))
			if ok != tt.wantOK || (err != nil) != tt.wantErr {
				t.Fatalf("ok=%v err=%v、期待は ok=%v err=%v", ok, err, tt.wantOK, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if string(fm) != tt.wantFM || string(body) != tt.wantBody {
				t.Errorf("fm=%q body=%q、期待は fm=%q body=%q", fm, body, tt.wantFM, tt.wantBody)
			}
		})
	}
}

func TestParseMappingAndDuplicateKeys(t *testing.T) {
	tests := []struct {
		name     string
		fm       string
		wantErr  bool
		wantDups []string
	}{
		{name: "mapping", fm: "type: A\ntags: [a]\n"},
		{name: "sequence-is-not-a-mapping", fm: "- a\n", wantErr: true},
		{name: "scalar-is-not-a-mapping", fm: "text\n", wantErr: true},
		{name: "syntax-error", fm: "a: [b\n", wantErr: true},
		{name: "second-document", fm: "a: 1\n---\nb: 2\n", wantErr: true},
		{name: "explicit-document-end-only", fm: "a: 1\n...\n"},
		{name: "top-level-duplicate", fm: "a: 1\na: 2\n", wantDups: []string{".a"}},
		{name: "nested-duplicate", fm: "g: { by: x, by: y }\n", wantDups: []string{".g.by"}},
		{name: "duplicate-in-list-item", fm: "v:\n  - { by: x, by: y }\n", wantDups: []string{".v[0].by"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node, err := parseMapping([]byte(tt.fm))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v、期待は wantErr=%v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got := duplicateKeys(node); !slices.Equal(got, tt.wantDups) {
				t.Errorf("重複キー = %q、期待は %q", got, tt.wantDups)
			}
		})
	}
}

func TestSameValueAndUnknownKeyLookup(t *testing.T) {
	parse := func(src string) *yaml.Node {
		t.Helper()
		n, err := parseMapping([]byte(src))
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		return n
	}
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"flow-and-block", "m: { a: 1, b: [x] }\n", "m:\n  b:\n    - x\n  a: 1\n", true},
		{"quote-styles", "m: 'x'\n", "m: \"x\"\n", true},
		{"string-and-int-differ", "m: \"1\"\n", "m: 1\n", false},
		{"different-values", "m: [1, 2]\n", "m: [2, 1]\n", false},
		{"core-schema-integers", "m: [1, 0o14, 0x10]\n", "m: [0x1, 12, 16]\n", true},
		{"yaml11-octal-is-decimal", "m: 014\n", "m: 14\n", true},
		{"bool-spellings", "m: True\n", "m: true\n", true},
		{"yes-is-a-string", "m: yes\n", "m: \"yes\"\n", true},
		{"null-spellings", "m: ~\n", "m: null\n", true},
		{"alias-is-its-value", "a: &x { k: 1 }\nm: *x\n", "a: { k: 1 }\nm: { k: 1 }\n", true},
		{"literal-block", "m: |\n  x\n", "m: \"x\\n\"\n", true},
		{"int-and-float-differ", "m: 1\n", "m: 1.0\n", false},
		{"missing-key", "m: { a: 1 }\n", "m: { b: 1 }\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameValue(parse(tt.a), parse(tt.b)); got != tt.want {
				t.Errorf("sameValue = %v、期待は %v", got, tt.want)
			}
		})
	}
	// lostUnknownKeys: 仕様外のキーの値が意味の上で変わらなければ失われていない
	lostTests := []struct {
		name    string
		in, out string
		lost    int
	}{
		{"same", completeFM, completeFM, 0},
		{"equivalent-integer-notation", "x-a: 1\n", "x-a: 0x1\n", 0},
		{"known-key-changed", "title: a\nx-a: 1\n", "title: b\nx-a: 1\n", 0},
		{"top-level-dropped", "x-a: 1\n", "type: A\n", 1},
		{"value-changed", "x-a: 1\n", "x-a: 2\n", 1},
		{"attester-key-dropped", "attester: { resource: /a.py, x-m: s }\n", "attester: { resource: /a.py }\n", 1},
		{"list-entry-key-dropped", "sources: [{ resource: a, x-c: h }]\n", "sources: [{ resource: a }]\n", 1},
		{"list-to-bare-mapping", "sources: [{ resource: a, x-c: h }]\n", "sources: { resource: a, x-c: h }\n", 0},
		{"list-reordered", "sources: [{ resource: a, x-c: 1 }, { resource: b, x-c: 2 }]\n", "sources: [{ resource: b, x-c: 2 }, { resource: a, x-c: 1 }]\n", 0},
		{"moved-to-other-entry", "sources: [{ resource: a, x-c: 1 }, { resource: b }]\n", "sources: [{ resource: a }, { resource: b, x-c: 1 }]\n", 1},
		{"nested-window-key-dropped", "sources: [{ resource: a, usage_window: { from: x, x-t: u } }]\n", "sources: [{ resource: a, usage_window: { from: x } }]\n", 1},
	}
	for _, tt := range lostTests {
		t.Run("lost/"+tt.name, func(t *testing.T) {
			if got := lostUnknownKeys(parse(tt.in), parse(tt.out), "", specSchema); len(got) != tt.lost {
				t.Errorf("lostUnknownKeys = %q、期待は %d 件", got, tt.lost)
			}
		})
	}
}

var completeFM = func() string {
	fm, _, _, _ := splitFrontmatter([]byte(completeComputation))
	return string(fm)
}()

func mustSplit(t *testing.T, src string) []byte {
	t.Helper()
	fm, _, ok, err := splitFrontmatter([]byte(src))
	if !ok || err != nil {
		t.Fatalf("frontmatter を分けられない: ok=%v err=%v", ok, err)
	}
	return fm
}

func readSpec(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Skipf("仕様書 %s を読めないのでスキップ: %v", specPath, err)
	}
	return string(data)
}
