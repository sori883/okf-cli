package okf_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// D55: 置き換えは同じディレクトリの一時ファイルに書いて rename する。失敗したら一時ファイルを消し、
// 元のファイルを残す。新しいファイルは O_CREATE|O_EXCL で作る。ディレクトリを読み取り専用にして
// 書き込みを失敗させる(設計 5.3。権限の効かない環境では飛ばす、5.1 規則 8)。

// makeReadOnly は base の下のディレクトリ rel を読み取り専用にし、後で戻す(t.TempDir が消せるように)。
func makeReadOnly(t *testing.T, base, rel string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.Chmod(p, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
}

// restoreWritable は base の下のディレクトリ rel を書けるように戻す。
func restoreWritable(t *testing.T, base, rel string) {
	t.Helper()
	if err := os.Chmod(filepath.Join(base, filepath.FromSlash(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
}

// safetyRoot は書き込みを失敗させるバンドル。
var safetyRoot = map[string]string{
	"index.md":           "---\ntitle: Acme\n---\n",
	"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\n---\n\n# Definition\n",
	"tables/orders.md":   "---\ntype: Table\n---\n",
	"tables/index.md":    "# Old\n",
}

func TestSetConceptFieldWriteFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	root := t.TempDir()
	writeTree(t, root, safetyRoot)
	before := snapshotTree(t, root)
	makeReadOnly(t, root, "metrics")

	changed, err := okf.SetConceptField(root, "metrics/revenue", "title", "Recognized revenue")
	if !errors.Is(err, fs.ErrPermission) || changed {
		t.Errorf("SetConceptField = %t, %v; want false and an error wrapping fs.ErrPermission", changed, err)
	}
	assertTree(t, root, before)
}

func TestCreateConceptWriteFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	for _, id := range []string{"metrics/margin", "metrics/new/margin"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, safetyRoot)
			before := snapshotTree(t, root)
			makeReadOnly(t, root, "metrics")

			p, err := okf.CreateConcept(root, id, okf.NewConcept{Type: "Metric", By: "human:alice", At: decisionNow})
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("CreateConcept(%q) = %q, %v; want an error wrapping fs.ErrPermission", id, p, err)
			}
			assertTree(t, root, before)
		})
	}
}

func TestInitWriteFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	tests := []struct {
		name  string
		files map[string]string
	}{
		{"index.md to add a line to", map[string]string{"index.md": "---\ntitle: Acme\n---\n\n# Body\n"}},
		{"index.md to prepend a block to", map[string]string{"index.md": "# Body\n"}},
		{"no index.md", map[string]string{"metrics/revenue.md": conceptOnlyType}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			root := filepath.Join(base, "acme")
			writeTree(t, root, tt.files)
			before := snapshotTree(t, base)
			makeReadOnly(t, base, "acme")

			changed, err := okf.Init(root)
			if !errors.Is(err, fs.ErrPermission) || changed {
				t.Errorf("Init = %t, %v; want false and an error wrapping fs.ErrPermission", changed, err)
			}
			assertTree(t, base, before)
		})
	}
}

// okf index が途中で失敗したら、置き換え済みのファイルのパスと error を返す。置き換えていないファイルは
// 元のまま、一時ファイルは残らない。書けるように戻してもう一度流すと、残りを書いて収束する(D55)。
func TestWriteIndexesPartialFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	root := t.TempDir()
	writeTree(t, root, safetyRoot)
	before := snapshotTree(t, root)
	final := withFiles(before, map[string]string{
		"index.md":         "---\ntitle: Acme\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n* [tables](tables/)\n",
		"metrics/index.md": "# Metric\n\n* [Revenue](revenue.md)\n",
		"tables/index.md":  "# Table\n\n* [orders](orders.md)\n",
	})
	changedPaths := []string{"index.md", "metrics/index.md", "tables/index.md"}
	makeReadOnly(t, root, "tables")

	written, err := okf.WriteIndexes(root)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("WriteIndexes = %q, %v; want an error wrapping fs.ErrPermission", written, err)
	}
	if slices.Contains(written, "tables/index.md") {
		t.Errorf("WriteIndexes reports tables/index.md as written: %q", written)
	}
	if !slices.IsSorted(written) {
		t.Errorf("WriteIndexes = %q, want ascending paths", written)
	}
	// 返したパスは書き換え済み、ほかは元のまま。
	partial := before
	for _, p := range written {
		if !slices.Contains(changedPaths, p) {
			t.Errorf("WriteIndexes reports %q, which needs no change", p)
			continue
		}
		partial = withFiles(partial, map[string]string{p: final[p]})
	}
	assertTree(t, root, partial)

	restoreWritable(t, root, "tables")
	rest, err := okf.WriteIndexes(root)
	if err != nil {
		t.Fatalf("WriteIndexes after restoring permissions: %v", err)
	}
	var wantRest []string
	for _, p := range changedPaths {
		if !slices.Contains(written, p) {
			wantRest = append(wantRest, p)
		}
	}
	if !slices.Equal(rest, wantRest) {
		t.Errorf("WriteIndexes after restoring permissions = %q, want %q", rest, wantRest)
	}
	assertTree(t, root, final)
}

// 何も変えない書き込みは、何も書かないので読み取り専用のバンドルでも成功する(D47、D53、D54)。
func TestNoOpWritesNeedNoPermission(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
		"metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md)\n",
		"metrics/revenue.md": "---\ntype: Metric\ntitle: \"Revenue\"\n---\n",
	})
	before := snapshotTree(t, root)
	makeReadOnly(t, root, ".")
	makeReadOnly(t, root, "metrics")

	if changed, err := okf.SetConceptField(root, "metrics/revenue", "title", "Revenue"); err != nil || changed {
		t.Errorf("SetConceptField with the same value = %t, %v; want false, nil", changed, err)
	}
	if changed, err := okf.Init(root); err != nil || changed {
		t.Errorf("Init on a bundle root = %t, %v; want false, nil", changed, err)
	}
	if diff, err := okf.DiffIndexes(root); err != nil || len(diff) != 0 {
		t.Errorf("DiffIndexes = %q, %v; want nothing", diff, err)
	}
	if written, err := okf.WriteIndexes(root); err != nil || len(written) != 0 {
		t.Errorf("WriteIndexes = %q, %v; want nothing", written, err)
	}
	assertTree(t, root, before)
}

// 新しいファイルは O_CREATE|O_EXCL で作るので、<id>.md の名前のシンボリックリンクをたどって
// 外のファイルを作ったり書いたりしない。既存のディレクトリも上書きしない(D55)。
func TestCreateConceptDoesNotOverwrite(t *testing.T) {
	t.Parallel()
	t.Run("dangling symbolic link", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		root := filepath.Join(base, "acme")
		writeTree(t, root, map[string]string{"index.md": rootIndex})
		symlinkOrSkip(t, filepath.Join(base, "outside.md"), filepath.Join(root, "metrics", "margin.md"))

		p, err := okf.CreateConcept(root, "metrics/margin", okf.NewConcept{Type: "Metric"})
		if err == nil {
			t.Errorf("CreateConcept over a symbolic link = %q, nil; want an error", p)
		}
		if _, err := os.Lstat(filepath.Join(base, "outside.md")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("CreateConcept wrote through the symbolic link: Lstat(outside.md) = %v", err)
		}
	})
	t.Run("symbolic link to a file", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		root := filepath.Join(base, "acme")
		writeTree(t, base, map[string]string{"outside.md": "outside\n", "acme/index.md": rootIndex})
		symlinkOrSkip(t, filepath.Join(base, "outside.md"), filepath.Join(root, "metrics", "margin.md"))

		p, err := okf.CreateConcept(root, "metrics/margin", okf.NewConcept{Type: "Metric"})
		if err == nil {
			t.Errorf("CreateConcept over a symbolic link = %q, nil; want an error", p)
		}
		if got := readFile(t, base, "outside.md"); got != "outside\n" {
			t.Errorf("outside.md = %q, want it unchanged", got)
		}
	})
	t.Run("directory", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeTree(t, root, map[string]string{"index.md": rootIndex, "metrics/margin.md/": ""})
		before := snapshotTree(t, root)

		p, err := okf.CreateConcept(root, "metrics/margin", okf.NewConcept{Type: "Metric"})
		if err == nil {
			t.Errorf("CreateConcept over a directory = %q, nil; want an error", p)
		}
		assertTree(t, root, before)
	})
}
