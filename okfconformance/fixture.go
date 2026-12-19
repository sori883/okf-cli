package okfconformance

import (
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"
)

// bundlesFS はフィクスチャのバンドルを埋め込んだもの。
// go:embed で埋め込むので、スイートを別のパッケージから Run しても読める。
// `.` で始まるファイル、シンボリックリンク、バンドル外のファイルは
// 埋め込みでは扱いにくいので、fixture の files / outside / symlinks で
// テストの中で組み立てる。
//
//go:embed testdata/bundles
var bundlesFS embed.FS

// bundlesDir は bundlesFS の中でのバンドル置き場。
const bundlesDir = "testdata/bundles"

// fixture はテスト 1 件に使うバンドルの組み立て方。
type fixture struct {
	// dir は testdata/bundles/<dir> をバンドルの中身として使う。空なら使わない。
	dir string
	// files はバンドルの中に追加で書くファイル(バンドル相対パス → 内容)。
	files map[string]string
	// outside はバンドルの外(バンドルルートの親ディレクトリ)に書くファイル。
	// キーは親ディレクトリからの相対パス。
	outside map[string]string
	// symlinks はバンドルの中に作るシンボリックリンク(リンクのバンドル相対パス → リンク先)。
	// リンク先はリンクのあるディレクトリからの相対パスで書く。
	symlinks map[string]string
}

// bundleRootName は一時ディレクトリの中でのバンドルルートの名前。
// バンドルの外のファイルを置けるように、一時ディレクトリそのものは使わない。
const bundleRootName = "bundle"

// materialize は fixture を t.TempDir() の下に書き出し、バンドルルートのパスを返す。
func (f fixture) materialize(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, bundleRootName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("バンドルルートを作れない: %v", err)
	}
	if f.dir != "" {
		copyEmbedded(t, path.Join(bundlesDir, f.dir), root)
	}
	for rel, content := range f.files {
		writeFile(t, root, rel, content)
	}
	for rel, content := range f.outside {
		writeFile(t, base, rel, content)
	}
	for rel, target := range f.symlinks {
		link := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatalf("ディレクトリを作れない: %v", err)
		}
		if err := os.Symlink(filepath.FromSlash(target), link); err != nil {
			t.Skipf("この環境ではシンボリックリンクを作れないためスキップ: %v", err)
		}
	}
	return root
}

// copyEmbedded は埋め込みのディレクトリ src を OS のディレクトリ dst に複製する。
func copyEmbedded(t *testing.T, src, dst string) {
	t.Helper()
	err := fs.WalkDir(bundlesFS, src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.FromSlash(src), filepath.FromSlash(p))
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := bundlesFS.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("フィクスチャ %s を複製できない: %v", src, err)
	}
}

// writeFile は base からの相対パス rel に content を書く。
func writeFile(t *testing.T, base, rel, content string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("ディレクトリを作れない: %v", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("ファイル %s を書けない: %v", rel, err)
	}
}

// readBundleFile はバンドル相対パスのファイルを読む。なければ ok が false。
func readBundleFile(t *testing.T, root, rel string) (data []byte, ok bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return nil, false
	}
	if err != nil {
		t.Fatalf("%s を読めない: %v", rel, err)
	}
	return data, true
}
