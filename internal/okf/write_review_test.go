package okf_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// 第三者レビューで見つかった、書き込みの欠陥。

// タグとスカラーの中身の間のコメントは、値ではないので残す(D49)。タグは取り除く。
func TestSetFieldKeepsCommentAfterTag(t *testing.T) {
	t.Parallel()

	cases := []struct{ src, want string }{
		{
			src:  "---\ntitle: !!str # keep\n  Old\ntype: X\n---\n",
			want: "---\ntitle: # keep\n  \"New\"\ntype: X\n---\n",
		},
		{
			src:  "---\ntitle: !custom\n  Old\n---\n",
			want: "---\ntitle: \"New\"\n---\n",
		},
	}

	for _, tc := range cases {
		got, err := okf.SetField([]byte(tc.src), "title", "New")
		if err != nil {
			t.Errorf("SetField(%q): %v", tc.src, err)

			continue
		}

		if string(got) != tc.want {
			t.Errorf("SetField(%q) =\n%q\nwant\n%q", tc.src, got, tc.want)
		}
	}
}

// 非特定タグ ! の付いたキーは YAML 1.2 では文字列だが、yaml.v3 はタグを捨てて core schema で読む。
// 同じ文字列のキーを足すと重複キーになりうるので断る。
func TestSetFieldRefusesKeyWithNonSpecificTag(t *testing.T) {
	t.Parallel()

	for _, src := range []string{
		"---\n! true: old\n---\n",
		"---\ntype: X\n! true: old\n---\n",
	} {
		got, err := okf.SetField([]byte(src), "true", "new")
		if !errors.Is(err, okf.ErrNotEditable) {
			t.Errorf("SetField(%q) = %q, %v; want ErrNotEditable", src, got, err)
		}
	}
}

// 閉じの --- の後に改行のないルートの index.md も、ブロックはバイト列のまま残す(§8.1)。
// 本文がなければ改行を足さない。
func TestWriteIndexesKeepsRootBlockWithoutFinalNewline(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---"})

	diff, err := okf.DiffIndexes(root)
	if err != nil || len(diff) != 0 {
		t.Errorf("DiffIndexes = %q, %v; want nothing", diff, err)
	}

	written, err := okf.WriteIndexes(root)
	if err != nil || len(written) != 0 {
		t.Errorf("WriteIndexes = %q, %v; want nothing", written, err)
	}
}

// 大文字と小文字を区別しないファイルシステムでは、概念 Index.md と index.md は同じファイル。
// index.md を書くと概念が消えるので、書かずに断る。
func TestIndexDoesNotOverwriteCaseVariantConcept(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	concept := "---\ntype: Metric\ntitle: Index\n---\nBody.\n"
	writeTree(t, root, map[string]string{
		"index.md":         rootIndex,
		"metrics/Index.md": concept,
	})

	if _, err := os.Lstat(filepath.Join(root, "metrics", "INDEX.md")); err != nil {
		t.Skip("the file system is case-sensitive")
	}

	if diff, err := okf.DiffIndexes(root); err == nil {
		t.Errorf("DiffIndexes = %q, nil; want an error", diff)
	}

	if written, err := okf.WriteIndexes(root); err == nil {
		t.Errorf("WriteIndexes = %q, nil; want an error", written)
	}

	if got, err := os.ReadFile(filepath.Join(root, "metrics", "Index.md")); err != nil || string(got) != concept {
		t.Errorf("metrics/Index.md = %q, %v; want it unchanged", got, err)
	}
}

// okf init も、index.md と大文字小文字だけが違うファイルを index.md として書き換えない。
func TestInitDoesNotRewriteCaseVariant(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	concept := "---\ntype: Metric\n---\n"
	writeTree(t, dir, map[string]string{"Index.md": concept})

	if _, err := os.Lstat(filepath.Join(dir, "INDEX.md")); err != nil {
		t.Skip("the file system is case-sensitive")
	}

	if changed, err := okf.Init(dir); err == nil {
		t.Errorf("Init = %v, nil; want an error", changed)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "Index.md" {
		t.Errorf("entries after Init = %v, %v; want only Index.md", entries, err)
	}

	if got, err := os.ReadFile(filepath.Join(dir, "Index.md")); err != nil || string(got) != concept {
		t.Errorf("Index.md = %q, %v; want it unchanged", got, err)
	}
}
