package okf

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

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
	t, failed := scan(fsys)
	b := &Bundle{Root: dir, notConcepts: map[string]notConcept{}}

	for _, p := range t.files {
		// 資産は読まない(§3.2 規則 3)。
		if !strings.HasSuffix(p, ".md") {
			continue
		}

		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			failed = append(failed, fileError(p, err))

			continue
		}

		if c := b.addMarkdown(p, src); c != nil {
			b.Concepts = append(b.Concepts, c)
		}
	}

	for _, c := range b.Concepts {
		if err := readComputationFile(fsys, t, c); err != nil {
			failed = append(failed, *err)
		}
	}

	if len(failed) > 0 {
		slices.SortFunc(failed, func(a, b FileError) int { return strings.Compare(a.Path, b.Path) })

		return nil, &ReadError{Files: failed}
	}

	b.link(t)
	slices.SortFunc(b.Diagnostics, compareDiagnostics)

	return b, nil
}

// tree はバンドルの中身(§3.2)。パスはバンドル相対で、バンドルルートは ""。
type tree struct {
	files []string        // 通常ファイル。走査の順
	paths map[string]bool // ファイルとディレクトリのパス。値はディレクトリなら true
}

// isFile は p がバンドルの通常ファイルなら true。
func (t tree) isFile(p string) bool {
	dir, ok := t.paths[p]

	return ok && !dir
}

// scan はバンドルのファイルとディレクトリ(§3.2)を集める。名前が . で始まるもの(規則 4)、
// シンボリックリンク(D01)、通常ファイルでもディレクトリでもないもの(D02)は開かずに飛ばす。
// 読めないディレクトリは failed に入れる(D03)。
func scan(fsys fs.FS) (t tree, failed []FileError) {
	t.paths = map[string]bool{}
	// 関数が返すのは nil と fs.SkipDir だけなので、WalkDir は nil を返す。
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			failed = append(failed, fileError(p, err))
		case p != "." && strings.HasPrefix(d.Name(), "."):
			if d.IsDir() {
				return fs.SkipDir
			}
		case d.IsDir():
			t.paths[strings.TrimPrefix(p, ".")] = true
		case d.Type().IsRegular():
			t.files = append(t.files, p)
			t.paths[p] = false
		}

		return nil
	})

	return t, failed
}

// readComputationFile は Attested Computation の computation フィールドが指すファイルを読む
// (§10.3 規則 1)。バンドルの通常ファイルでなければ読まず、見つからないままにする(D42)。
func readComputationFile(fsys fs.FS, t tree, c *Concept) *FileError {
	i := slices.IndexFunc(c.Refs, func(r Ref) bool { return r.Via == ViaComputation })
	if c.Type != attestedComputation || i < 0 {
		return nil
	}

	target := c.Refs[i].Target
	if target.Kind != ResolvedInBundle || !t.isFile(target.Path) {
		return nil
	}

	code, err := fs.ReadFile(fsys, target.Path)
	if err != nil {
		fe := fileError(target.Path, err)

		return &fe
	}

	c.Computation = &Computation{Path: target.Path, Code: string(code)}

	return nil
}

// link は概念を ID の順に並べ、参照の先(Exists、Concept)と Attestation を埋め、辺を作る。
func (b *Bundle) link(t tree) {
	slices.SortFunc(b.Concepts, func(x, y *Concept) int { return strings.Compare(x.ID, y.ID) })

	ids := make(map[string]string, len(b.Concepts)) // 概念のファイルのパスから ID
	for _, c := range b.Concepts {
		ids[c.Path] = c.ID
	}

	for _, c := range b.Concepts {
		c.Attestation = attestation(c)

		for i := range c.Refs {
			r := &c.Refs[i]
			if r.Target.Kind == ResolvedInBundle {
				_, r.Exists = t.paths[r.Target.Path]
				r.Concept = ids[r.Target.Path]
			}
		}
	}

	b.Edges = edges(b.Concepts)
}

// fileError は読めなかったパスの error を FileError にする。パスは FileError が持つので、
// *fs.PathError を外して OS の error だけを残す。
func fileError(p string, err error) FileError {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		err = pe.Err
	}

	return FileError{Path: p, Err: err}
}

// addMarkdown は .md のファイル 1 つを調べ、概念(§3.2 規則 1)ならそれを返す。概念でなければ、その理由を
// 覚え(D73)、not-a-concept の警告にする。予約ファイル(§3.1)と、frontmatter に違反のあるファイルには
// 警告を出さない(設計 2.3)。
func (b *Bundle) addMarkdown(p string, src []byte) *Concept {
	var m *yaml.Node

	fm, body, ok := splitFrontmatter(src)
	if ok {
		m = b.addFrontmatter(p, fm)
	} else {
		body = src
	}

	name := path.Base(p)
	if name == "log.md" {
		first := 1 + countLines(src[:len(src)-len(body)])
		b.Diagnostics = append(b.Diagnostics, logViolations(p, body, first)...)
	}

	var why notConcept

	switch {
	case name == "index.md" || name == "log.md":
		why = reservedFile
	case ok && m == nil:
		why = badFrontmatter
	default:
		why = whyNotConcept(src, m)
	}

	if why != isConcept {
		b.notConcepts[p] = why

		if msg := why.text().warning; msg != "" {
			b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: p, Code: CodeNotAConcept, Message: msg})
		}

		return nil
	}

	return b.reader(p, fm).concept(m, fm, body)
}

// reader は p の frontmatter fm の値を読み、警告を b.Diagnostics に足す reader を返す。
func (b *Bundle) reader(p string, fm []byte) *reader {
	return &reader{path: p, lines: newLineMap(fm), diags: &b.Diagnostics}
}

// whyNotConcept は、予約ファイルでなく frontmatter に違反のない .md が概念でない理由を返す。m は frontmatter の
// マッピングで、frontmatter のブロックがなければ nil。概念なら isConcept。
func whyNotConcept(src []byte, m *yaml.Node) notConcept {
	switch {
	case bytes.HasPrefix(src, []byte("\uFEFF")):
		return byteOrderMark // D06
	case !utf8.Valid(src):
		return notUTF8 // D07。frontmatter の不正なバイトは違反なので、ここに来るのは本文だけ
	case m == nil && opensFrontmatter(src):
		return unclosedFrontmatter // D08
	case m == nil:
		return noFrontmatter
	}

	switch typ := field(m, "type"); {
	case typ == nil:
		return noType
	case typ.Kind != yaml.ScalarNode:
		return typeNotString // D14
	}

	return isConcept
}

// addFrontmatter は frontmatter が YAML のマッピングか(§11.1 規則 1)と、予約ファイルが
// frontmatter を持たないか(§8、§9)を調べ、読めたマッピングを返す。バンドルルートの index.md は
// バンドルのメタデータ(§8.1)。
func (b *Bundle) addFrontmatter(p string, fm []byte) *yaml.Node {
	m, diags := parseFrontmatter(p, fm)
	b.Diagnostics = append(b.Diagnostics, diags...)

	switch name := path.Base(p); {
	case p == "index.md":
		if m != nil {
			b.Meta = b.reader(p, fm).meta(m)
		}
	case name == "index.md":
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: p, Line: 1, Code: CodeReservedFrontmatter, Message: "index.md in a subdirectory has frontmatter"})
	case name == "log.md":
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: p, Line: 1, Code: CodeReservedFrontmatter, Message: "log.md has frontmatter"})
	}

	return m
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

	notConcepts map[string]notConcept // 概念でない .md のファイルのパスから、その理由(D73)
}

// Concept は ID が id の概念を返す。なければ nil。
func (b *Bundle) Concept(id string) *Concept {
	i, ok := slices.BinarySearchFunc(b.Concepts, id, func(c *Concept, id string) int { return strings.Compare(c.ID, id) })
	if !ok {
		return nil
	}

	return b.Concepts[i]
}

// Conformant は §11.1 の意味で適合なら true(重さが Violation の診断がない)。
func (b *Bundle) Conformant() bool {
	return !slices.ContainsFunc(b.Diagnostics, func(d Diagnostic) bool { return d.Code.Severity() == Violation })
}

// Incoming は To が id の辺を、From、Via の昇順で返す。
// Edges は From、To、Via の順なので、To で絞れば From、Via の順に並ぶ。
func (b *Bundle) Incoming(id string) []Edge {
	var in []Edge

	for _, e := range b.Edges {
		if e.To == id {
			in = append(in, e)
		}
	}

	return in
}

// Meta はバンドルルートの index.md の frontmatter(§8.1)。欠落は ""。
type Meta struct {
	Version     string // okf_version
	Title       string
	Description string
	License     string
}

// meta はバンドルルートの index.md の frontmatter のマッピング m から Meta を作る。どのキーも文字列なので、
// 概念の文字列のフィールドと同じに読んで警告する(D13)。
func (r *reader) meta(m *yaml.Node) Meta {
	top := value{node: m}

	return Meta{
		Version:     r.str(top.key("okf_version")),
		Title:       r.str(top.key("title")),
		Description: r.str(top.key("description")),
		License:     r.str(top.key("license")),
	}
}
