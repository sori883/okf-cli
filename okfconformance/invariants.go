package okfconformance

import (
	"bytes"
	"io/fs"
	"os"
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
//   - 書いた概念は UTF-8(§3: Each concept is a UTF-8 Markdown file)。概念でないファイルは問わない。
//   - frontmatter を持つなら、`---` の行で始まり次の `---` の行で終わる(§4)。中身は YAML の
//     ドキュメント 1 つで、マッピング(§4、§11.1)。意味の上で重複したキーがない(§4、semantic.go のモデル)。
//   - 書いた後のバンドルが、スイート自身の構造の検査(structure.go、層 A の期待と同じモデル)に通る
//     (サブディレクトリの index.md と log.md に frontmatter がない、log.md の日付見出しが §9 に合う)。
//   - 書いたリンクの destination(エスケープと文字参照を解いた値)と、パスフィールド(§6.2)の値が、
//     URI 参照として percent-encoding されている(§6、uriref.go)。
//   - 既存ファイルを変えたなら、仕様が定義していないキーとその値が、すべての階層で残っている(§4.1)。
//     リストの要素は識別子で一対一に対応づける。
//   - バンドルルートの index.md の既存の frontmatter のキーと値が、すべて残っている(§8.1)。キーを足すのはよい。

// checkFrontmatterBytes は、frontmatter を持つべきファイルの内容 data の不変条件を確かめ、
// frontmatter のマッピングを返す。frontmatter がなければ nil。
func checkFrontmatterBytes(t *testing.T, what string, data []byte) *yaml.Node {
	t.Helper()
	fm, _, has, err := splitFrontmatter(data)
	if !has {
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
	if _, ok := mappingValue(node, "type"); ok && !utf8.Valid(data) {
		t.Errorf("%s(概念)が UTF-8 ではない(§3)", what)
	}
	return node
}

// checkModifiedConcept は SetFrontmatterField のような、既存の概念の内容 before を out に
// 変えた結果の不変条件を確かめ、out の frontmatter を返す。
// except は操作が明示的に設定したトップレベルのキー(保存の対象から外す)。
func checkModifiedConcept(t *testing.T, before, out []byte, except ...string) *yaml.Node {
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
	if lost := lostUnknownKeys(in, node, "", specSchema, except...); len(lost) > 0 {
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
// 変わった・増えたすべてのファイルと、バンドル全体の不変条件を確かめる。
// except は、操作が明示的に設定したトップレベルのキー(SetFrontmatterField の key)。
func checkBundleAfter(t *testing.T, root string, before map[string][]byte, except ...string) {
	t.Helper()
	after := bundleFiles(t, root)
	if bad := structuralViolations(after); len(bad) > 0 {
		was := structuralViolations(before)
		var added []string
		for _, b := range bad {
			if !slices.Contains(was, b) {
				added = append(added, b)
			}
		}
		if len(added) > 0 {
			t.Errorf("書いた後のバンドルが §11.1 に合わない(スイートの構造の検査): %q", added)
		}
	}
	for rel, data := range after {
		old, existed := before[rel]
		if existed && bytes.Equal(old, data) {
			continue
		}
		if !strings.HasSuffix(rel, ".md") {
			continue
		}
		node := checkFrontmatterBytes(t, rel, data)
		_, body, has, err := splitFrontmatter(data)
		if !has || err != nil {
			body = data
		}
		for _, d := range linkDestinations(body) {
			if p := writtenRefProblem(rel, d, after); p != "" {
				t.Errorf("%s のリンク先: %s(§6)", rel, p)
			}
		}
		for f, v := range pathFieldValues(node) {
			if p := writtenRefProblem(rel, v, after); p != "" {
				t.Errorf("%s の %s: %s(§6、§6.2)", rel, f, p)
			}
		}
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
		if node == nil {
			t.Errorf("%s の frontmatter が消えた", rel)
			continue
		}
		if rel == "index.md" {
			// §8.1: 既存のメタデータを保つ。仕様が定義するキーも含めて、すべてのキーと値が残っていること。
			if lost := lostUnknownKeys(in, node, "", map[string][]string{}); len(lost) > 0 {
				t.Errorf("バンドルルートの index.md の既存の frontmatter が保たれていない(§8.1): %q", lost)
			}
			continue
		}
		if lost := lostUnknownKeys(in, node, "", specSchema, except...); len(lost) > 0 {
			t.Errorf("%s を変えた後、仕様外のキーとその値が残っていない(§4.1): %q", rel, lost)
		}
	}
	if old, ok := before["index.md"]; ok {
		if _, _, has, _ := splitFrontmatter(old); has {
			if _, still := after["index.md"]; !still {
				t.Errorf("frontmatter を持つバンドルルートの index.md が消えた(§8.1)")
			}
		}
	}
}
