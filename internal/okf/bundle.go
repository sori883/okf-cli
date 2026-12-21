package okf

import (
	"cmp"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Read は root のバンドルを 1 回走査し、すべてのファイルを解釈する。
// 内容の問題では失敗しない(Diagnostics に入れる)。error を返すのは、
// root が存在しない・ディレクトリでない場合と、読めないファイルがある場合(*ReadError)だけ。
func Read(root string) (*Bundle, error) {
	dir, err := realDir(root)
	if err != nil {
		return nil, err
	}

	r, err := openDir(dir)
	if errors.Is(err, ErrNotDirectory) {
		return nil, err
	}

	if err != nil {
		// 開けないルートも読めないディレクトリ(D03)。走査で読めないときと同じく "." と書く。
		return nil, &ReadError{Files: []FileError{fileError(".", err)}}
	}
	defer r.Close()

	fsys := r.FS()
	files, failed := scan(fsys)
	b := &Bundle{Root: dir}

	for _, p := range files {
		// 資産は読まない(§3.2 規則 3)。
		if !strings.HasSuffix(p, ".md") {
			continue
		}

		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			failed = append(failed, fileError(p, err))

			continue
		}

		b.addMarkdown(p, src)
	}

	if len(failed) > 0 {
		slices.SortFunc(failed, func(a, b FileError) int { return strings.Compare(a.Path, b.Path) })

		return nil, &ReadError{Files: failed}
	}

	slices.SortFunc(b.Diagnostics, compareDiagnostics)

	return b, nil
}

// scan はバンドルのファイル(§3.2)のバンドル相対パスを集める。名前が . で始まるもの(規則 4)、
// シンボリックリンク(D01)、通常ファイルでないもの(D02)は開かずに飛ばす。
// 読めないディレクトリは failed に入れる(D03)。
func scan(fsys fs.FS) (files []string, failed []FileError) {
	// 関数が返すのは nil と fs.SkipDir だけなので、WalkDir は nil を返す。
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			failed = append(failed, fileError(p, err))
		case p != "." && strings.HasPrefix(d.Name(), "."):
			if d.IsDir() {
				return fs.SkipDir
			}
		case d.Type().IsRegular():
			files = append(files, p)
		}

		return nil
	})

	return files, failed
}

// fileError は読めなかったパスの error を FileError にする。パスは FileError が持つので、
// *fs.PathError を外して OS の error だけを残す。
func fileError(p string, err error) FileError {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		err = pe.Err
	}

	return FileError{Path: p, Err: err}
}

// addMarkdown は .md のファイル 1 つを調べる。
func (b *Bundle) addMarkdown(p string, src []byte) {
	fm, body, ok := splitFrontmatter(src)
	if ok {
		b.addFrontmatter(p, fm)
	} else {
		body = src
	}

	if path.Base(p) == "log.md" {
		first := 1 + countLines(src[:len(src)-len(body)])
		b.Diagnostics = append(b.Diagnostics, logViolations(p, body, first)...)
	}
}

// addFrontmatter は frontmatter が YAML のマッピングか(§11.1 規則 1)と、予約ファイルが
// frontmatter を持たないか(§8、§9)を調べる。バンドルルートの index.md はバンドルのメタデータ(§8.1)。
func (b *Bundle) addFrontmatter(p string, fm []byte) {
	m, diags := parseFrontmatter(p, fm)
	b.Diagnostics = append(b.Diagnostics, diags...)

	switch name := path.Base(p); {
	case p == "index.md":
		if m != nil {
			b.Meta = readMeta(m)
		}
	case name == "index.md":
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: p, Line: 1, Code: CodeReservedFrontmatter, Message: "index.md in a subdirectory has frontmatter"})
	case name == "log.md":
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: p, Line: 1, Code: CodeReservedFrontmatter, Message: "log.md has frontmatter"})
	}
}

// compareDiagnostics は Diagnostics の並び(Path、Line、Code、Message の昇順)。
func compareDiagnostics(a, b Diagnostic) int {
	return cmp.Or(
		strings.Compare(a.Path, b.Path),
		cmp.Compare(a.Line, b.Line),
		strings.Compare(string(a.Code), string(b.Code)),
		strings.Compare(a.Message, b.Message),
	)
}

// Bundle は 1 回の走査の結果。作った後は変えない。
type Bundle struct {
	Root        string       // 絶対パス。シンボリックリンクを 1 回だけ解いた形
	Meta        Meta         // バンドルルートの index.md の frontmatter
	Concepts    []*Concept   // ID の昇順
	Edges       []Edge       // §6.4 の辺。From、To、Via の昇順。重複なし
	Diagnostics []Diagnostic // Path、Line、Code、Message の昇順
}

// Concept は ID が id の概念を返す。なければ nil。
func (b *Bundle) Concept(id string) *Concept { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// Conformant は §11.1 の意味で適合なら true(重さが Violation の診断がない)。
func (b *Bundle) Conformant() bool {
	return !slices.ContainsFunc(b.Diagnostics, func(d Diagnostic) bool { return d.Code.Severity() == Violation })
}

// Incoming は To が id の辺を、From、Via の昇順で返す。
func (b *Bundle) Incoming(id string) []Edge { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// List は q で絞り込んだ概念を ID の昇順で返す(設計 3.3 の okf list)。
func (b *Bundle) List(q Query) []Row { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// Meta はバンドルルートの index.md の frontmatter(§8.1)。欠落は ""。
type Meta struct {
	Version     string // okf_version
	Title       string
	Description string
	License     string
}

// readMeta はバンドルルートの index.md の frontmatter のマッピングから Meta を作る。
func readMeta(m *yaml.Node) Meta {
	return Meta{
		Version:     stringValue(lookup(m, "okf_version")),
		Title:       stringValue(lookup(m, "title")),
		Description: stringValue(lookup(m, "description")),
		License:     stringValue(lookup(m, "license")),
	}
}
