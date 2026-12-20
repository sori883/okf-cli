package okfconformance

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// このファイルは層 D の不変条件。プロデューサのどの操作の、どの出力にも同じ検査をかける。
// 個別のケースは、その操作に固有の期待だけを持つ。
//
// 不変条件:
//   - 書いたファイルは UTF-8(§4)。
//   - frontmatter を持つなら、`---` の行で始まり次の `---` の行で終わる(§4)。中身は YAML の
//     ドキュメント 1 つで、マッピング(§4、§11.1)。重複したキーがない(§4)。
//   - 予約ファイルのうち、サブディレクトリの index.md と、すべての log.md は frontmatter を持たない(§8、§9)。
//   - 書いた Markdown のリンクの destination に空白がない(§6: percent-encoding する)。
//   - 既存ファイルを変えたなら、仕様が定義していないキーとその値が、すべての階層で残っている(§4.1)。
//   - バンドルルートの index.md の既存の frontmatter が保たれている(§8.1)。

// specSchema は仕様が定義するキーを、マッピングの道筋ごとに並べたもの。
// 道筋の "" はトップレベル、"x[]" はリスト x の要素(1 つのマッピングでもよい、§11.2 規則 2)。
// 自己検査で、仕様書の YAML の例に出てくるキーがすべてここにあることを確かめる。
var specSchema = map[string][]string{
	"": {"type", "title", "description", "resource", "tags", "sources", "usage_window", "generated", "verified",
		"status", "superseded_by", "stale_after", "runtime", "parameters", "computation", "executor", "attester"},
	"sources[]":              {"id", "resource", "title", "author", "usage_count", "last_modified", "usage_window"},
	"sources[].usage_window": {"from", "to"},
	"usage_window":           {"from", "to"},
	"generated":              {"by", "at"},
	"verified[]":             {"by", "at"},
	"parameters[]":           {"name", "type", "required"},
	"executor":               {"resource", "receipt"},
	"attester":               {"resource"},
}

// rootIndexSchema はバンドルルートの index.md の frontmatter のキー(§8.1)。
var rootIndexSchema = map[string][]string{
	"": {"okf_version", "title", "description", "license"},
}

// listIdentity はリストの要素を対応づけるキー(順序に意味はないので、位置では対応づけない)。
var listIdentity = map[string][]string{
	"sources[]":    {"resource"},
	"verified[]":   {"by", "at"},
	"parameters[]": {"name"},
}

func schemaHas(schema map[string][]string, p, key string) bool {
	return slices.Contains(schema[p], key)
}

func join(p, key string) string {
	if p == "" {
		return key
	}
	return p + "." + key
}

// items はリストのフィールドの要素。1 つのマッピングは要素 1 つのリスト(§11.2 規則 2)。
func items(n *yaml.Node) []*yaml.Node {
	n = deref(n)
	switch {
	case n == nil:
		return nil
	case n.Kind == yaml.SequenceNode:
		return n.Content
	case n.Kind == yaml.MappingNode:
		return []*yaml.Node{n}
	}
	return nil
}

// lostUnknownKeys は、in のマッピングにある仕様外のキー(すべての階層)のうち、out で
// 同じ値のまま残っていないものの道筋を返す。仕様が定義するキーの値は比べない。
func lostUnknownKeys(in, out *yaml.Node, p string, schema map[string][]string) []string {
	in, out = deref(in), deref(out)
	if in == nil || in.Kind != yaml.MappingNode {
		return nil
	}
	var lost []string
	for i := 0; i+1 < len(in.Content); i += 2 {
		key, val := in.Content[i].Value, in.Content[i+1]
		var got *yaml.Node
		if out != nil && out.Kind == yaml.MappingNode {
			got, _ = mappingValue(out, key)
		}
		switch {
		case !schemaHas(schema, p, key):
			if got == nil || !sameValue(val, got) {
				lost = append(lost, join(p, key))
			}
		case schema[join(p, key)] != nil:
			lost = append(lost, lostUnknownKeys(val, got, join(p, key), schema)...)
		case schema[join(p, key)+"[]"] != nil:
			lp := join(p, key) + "[]"
			for _, it := range items(val) {
				if len(lostUnknownKeys(it, nil, lp, schema)) == 0 {
					continue // 仕様外のキーを持たない要素
				}
				found := false
				for _, cand := range items(got) {
					if sameIdentity(it, cand, listIdentity[lp]) && len(lostUnknownKeys(it, cand, lp, schema)) == 0 {
						found = true
						break
					}
				}
				if !found {
					lost = append(lost, lp+" の要素の仕様外のキー")
				}
			}
		}
	}
	return lost
}

func sameIdentity(a, b *yaml.Node, keys []string) bool {
	for _, k := range keys {
		av, aok := mappingValue(deref(a), k)
		bv, bok := mappingValue(deref(b), k)
		if aok != bok || (aok && !sameValue(av, bv)) {
			return false
		}
	}
	return true
}

// checkFrontmatterBytes は、frontmatter を持つべきファイルの内容 data の不変条件を確かめ、
// frontmatter のマッピングを返す。frontmatter がなければ nil。
func checkFrontmatterBytes(t *testing.T, what string, data []byte) *yaml.Node {
	t.Helper()
	if !utf8.Valid(data) {
		t.Errorf("%s が UTF-8 ではない(§4)", what)
	}
	fm, body, has, err := splitFrontmatter(data)
	if !has {
		checkBodyLinks(t, what, data)
		return nil
	}
	if err != nil {
		t.Errorf("%s の frontmatter の区切りが正しくない(§4): %v", what, err)
		return nil
	}
	node, err := parseMapping(fm)
	if err != nil {
		t.Errorf("%s の frontmatter が YAML のドキュメント 1 つのマッピングではない(§4): %v\n%s", what, err, fm)
		return nil
	}
	if dups := duplicateKeys(node); len(dups) > 0 {
		t.Errorf("%s に重複したキーがある(§4): %q", what, dups)
	}
	checkBodyLinks(t, what, body)
	return node
}

// checkBodyLinks は、書いた Markdown のリンクの destination に空白がないことを確かめる(§6)。
func checkBodyLinks(t *testing.T, what string, body []byte) {
	t.Helper()
	for _, d := range linkDestinations(body) {
		if strings.ContainsAny(d, " \t") {
			t.Errorf("%s のリンク先 %q が percent-encoding されていない(§6)", what, d)
		}
	}
}

// checkModifiedConcept は SetFrontmatterField のような、既存の概念の内容 before を out に
// 変えた結果の不変条件を確かめ、out の frontmatter を返す。
func checkModifiedConcept(t *testing.T, before, out []byte) *yaml.Node {
	t.Helper()
	node := checkFrontmatterBytes(t, "書き換えた概念", out)
	if node == nil {
		if _, _, has, _ := splitFrontmatter(out); !has {
			t.Errorf("書き換えた概念に frontmatter がない(§4)")
		}
		return nil
	}
	fmBefore, _, _, _ := splitFrontmatter(before)
	in, err := parseMapping(fmBefore)
	if err != nil {
		t.Fatalf("入力の frontmatter が読めない(スイートの誤り): %v", err)
	}
	if lost := lostUnknownKeys(in, node, "", specSchema); len(lost) > 0 {
		t.Errorf("既存のファイルを変えた後、仕様外のキーとその値が残っていない(§4.1): %q", lost)
	}
	return node
}

// bundleFiles はバンドルの中の通常ファイル(ドットパスを除く)の内容。
func bundleFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = data
		return nil
	})
	if err != nil {
		t.Fatalf("バンドルを走査できない: %v", err)
	}
	return out
}

// checkBundleAfter は、プロデューサの操作の前のバンドル before と、後のバンドル root について、
// 変わった・増えたすべてのファイルの不変条件を確かめる。
func checkBundleAfter(t *testing.T, root string, before map[string][]byte) {
	t.Helper()
	after := bundleFiles(t, root)
	for rel, data := range after {
		old, existed := before[rel]
		if existed && bytes.Equal(old, data) {
			continue
		}
		if !strings.HasSuffix(rel, ".md") {
			continue
		}
		base := path.Base(rel)
		isRootIndex := rel == "index.md"
		if (base == "index.md" && !isRootIndex) || base == "log.md" {
			if !utf8.Valid(data) {
				t.Errorf("%s が UTF-8 ではない(§4)", rel)
			}
			if _, _, has, _ := splitFrontmatter(data); has {
				t.Errorf("%s に frontmatter がある(§8、§9)", rel)
			}
			checkBodyLinks(t, rel, data)
			continue
		}
		node := checkFrontmatterBytes(t, rel, data)
		if !existed {
			continue
		}
		fmOld, _, has, err := splitFrontmatter(old)
		if !has || err != nil {
			continue
		}
		in, err := parseMapping(fmOld)
		if err != nil {
			continue
		}
		if isRootIndex {
			if node == nil || !sameValue(in, node) {
				t.Errorf("バンドルルートの index.md の既存の frontmatter が保たれていない(§8.1)")
			}
			continue
		}
		if node == nil {
			t.Errorf("%s の frontmatter が消えた", rel)
			continue
		}
		if lost := lostUnknownKeys(in, node, "", specSchema); len(lost) > 0 {
			t.Errorf("%s を変えた後、仕様外のキーとその値が残っていない(§4.1): %q", rel, lost)
		}
	}
	for rel, data := range after {
		if old, existed := before[rel]; (existed && bytes.Equal(old, data)) || !strings.HasSuffix(rel, ".md") {
			continue
		}
		_, body, has, err := splitFrontmatter(data)
		if !has || err != nil {
			body = data
		}
		checkLinkEncoding(t, rel, body, after)
	}
	if old, ok := before["index.md"]; ok {
		if _, _, has, _ := splitFrontmatter(old); has {
			if _, still := after["index.md"]; !still {
				t.Errorf("frontmatter を持つバンドルルートの index.md が消えた(§8.1)")
			}
		}
	}
}

// checkLinkEncoding は、書いたリンクの destination が、percent-encoding の要る文字(`#`、`?`、`%`、空白)を
// 含むファイル名を、そのままの文字で指していないことを確かめる(§6)。
// そのまま書くと、`#` はフラグメント、`?` はクエリ、`%` はエスケープとして読まれ、別のファイルを指す。
func checkLinkEncoding(t *testing.T, rel string, body []byte, files map[string][]byte) {
	t.Helper()
	for _, d := range linkDestinations(body) {
		if !strings.ContainsAny(d, "#?% ") || strings.Contains(d, "://") {
			continue
		}
		naive := path.Clean(path.Join(path.Dir(rel), d))
		if strings.HasPrefix(d, "/") {
			naive = path.Clean(strings.TrimPrefix(d, "/"))
		}
		if _, ok := files[naive]; ok {
			t.Errorf("%s のリンク先 %q は、ファイル名 %s を percent-encoding せずに書いている(§6)", rel, d, naive)
		}
	}
}
