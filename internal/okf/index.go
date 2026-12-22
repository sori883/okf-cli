package okf

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DiffIndexes は WriteIndexes が書き換える index.md のバンドル相対パスを昇順で返す。何も書かない。
func DiffIndexes(root string) ([]string, error) {
	r, files, err := planIndexes(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.path
	}

	return paths, nil
}

// WriteIndexes は index.md を作り直し(決定 D54)、内容の変わったファイルのパスを昇順で返す。
// ファイルごとに原子的に置き換える。途中で失敗したら、それまでに置き換えたファイルのパスと error を返す(決定 D55)。
func WriteIndexes(root string) (written []string, err error) {
	r, files, err := planIndexes(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	for _, f := range files {
		if err := writeFile(r, f.path, f.data, false); err != nil {
			return written, err
		}

		written = append(written, f.path)
	}

	return written, nil
}

// indexFile は作り直すと中身の変わる index.md。
type indexFile struct {
	path string
	data []byte
}

// planIndexes は作り直すと中身の変わる index.md を、パスの昇順で返す。r はバンドルルート。
func planIndexes(root string) (*os.Root, []indexFile, error) {
	b, err := Read(root)
	if err != nil {
		return nil, nil, err
	}

	r, err := openDir(b.Root)
	if err != nil {
		return nil, nil, err
	}

	var files []indexFile

	for _, d := range indexDirs(b.Concepts) {
		p := path.Join(d.path, "index.md")

		old, _, err := readRegular(r, p)
		if err != nil {
			_ = r.Close()

			return nil, nil, err
		}

		data := []byte(d.body())
		if d.path == "." {
			data = rootIndex(old, data)
		}

		if !bytes.Equal(data, old) {
			files = append(files, indexFile{path: p, data: data})
		}
	}

	slices.SortFunc(files, func(a, b indexFile) int { return strings.Compare(a.path, b.path) })

	return r, files, nil
}

// indexDir は index.md を作り直すディレクトリ(D54): バンドルルートと、その下(深さを問わない)に
// 概念を持つディレクトリ。
type indexDir struct {
	path     string     // バンドル相対。ルートは "."
	concepts []*Concept // 直下の概念。ID の昇順
	subdirs  []string   // 直下の、作り直す子ディレクトリの名前。昇順
}

// indexDirs は作り直すディレクトリを集める。concepts は ID の昇順。
func indexDirs(concepts []*Concept) []*indexDir {
	dirs := map[string]*indexDir{".": {path: "."}}

	var add func(p string) *indexDir

	add = func(p string) *indexDir {
		if d, ok := dirs[p]; ok {
			return d
		}

		d := &indexDir{path: p}
		dirs[p] = d
		parent := add(path.Dir(p))
		parent.subdirs = append(parent.subdirs, path.Base(p))

		return d
	}

	for _, c := range concepts {
		d := add(path.Dir(c.Path))
		d.concepts = append(d.concepts, c)
	}

	out := make([]*indexDir, 0, len(dirs))
	for _, d := range dirs {
		slices.Sort(d.subdirs)
		out = append(out, d)
	}

	return out
}

// body は index.md の本文(設計 3.12)。type ごとの節を type の昇順に、エントリを ID の昇順に並べ、
// 子ディレクトリがあれば最後に # Directories の節を置く。節の間は空行 1 つ。エントリがなければ ""。
func (d *indexDir) body() string {
	byType := map[string][]string{}
	for _, c := range d.concepts {
		byType[c.Type] = append(byType[c.Type], conceptEntry(c))
	}

	var sections []string

	for _, typ := range slices.Sorted(maps.Keys(byType)) {
		sections = append(sections, section(indexText(typ), byType[typ]))
	}

	if len(d.subdirs) > 0 {
		entries := make([]string, len(d.subdirs))
		for i, name := range d.subdirs {
			entries[i] = "* [" + indexText(name) + "](" + encodeSegment(name) + "/)"
		}

		sections = append(sections, section("Directories", entries))
	}

	return strings.Join(sections, "\n")
}

// section は見出し heading とエントリの節。
func section(heading string, entries []string) string {
	return "# " + heading + "\n\n" + strings.Join(entries, "\n") + "\n"
}

// conceptEntry は概念のエントリ。表示名は title、なければファイル名から .md を除いたもの(D58)。
// description がなければ " - " 以降を書かない(§8 の SHOULD)。
func conceptEntry(c *Concept) string {
	name := c.Title
	if name == "" {
		name = path.Base(c.ID)
	}

	e := "* [" + indexText(name) + "](" + encodeSegment(path.Base(c.Path)) + ")"
	if c.Description != "" {
		e += " - " + indexText(c.Description)
	}

	return e
}

// indexEscaper は表示名、description、節の見出しに書く文字のエスケープ(設計 3.12)。改行は空白にする。
var indexEscaper = strings.NewReplacer(
	"\r\n", " ", "\n", " ", "\r", " ",
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`,
	"<", `\<`, ">", `\>`, "&", `\&`, "#", `\#`,
)

// indexText は s を index.md の 1 行の文字にする。UTF-8 でないバイト(ファイル名にありうる)は U+FFFD にする。
func indexText(s string) string {
	return indexEscaper.Replace(strings.ToValidUTF8(s, "\uFFFD"))
}

// encodeSegment はパスの要素 1 つを相対 URL にする(設計 3.12)。unreserved の文字、!$'*+,;=@、ASCII でない
// 文字を残し、ほかのバイトを percent-encoding する。16 進は大文字(RFC 3986 2.1)。UTF-8 でないバイトと、
// ASCII でない制御文字(U+0080〜U+009F。そのまま書くと URI 参照でなくなる。D35)も percent-encoding する。
func encodeSegment(s string) string {
	var b strings.Builder

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])

		switch {
		case keepInURL(r), r >= utf8.RuneSelf && (r != utf8.RuneError || size != 1) && !unicode.IsControl(r):
			b.WriteString(s[i : i+size])
		default:
			for _, c := range []byte(s[i : i+size]) {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}

		i += size
	}

	return b.String()
}

// keepInURL は相対 URL に percent-encoding せずに書く ASCII の文字。
func keepInURL(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || strings.ContainsRune("-._~!$'*+,;=@", r)
}

// rootIndex はバンドルルートの index.md。old は今の中身(なければ nil)。今の frontmatter のブロックは
// 区切りの行も含めてバイト列のまま残し(§8.1)、okf_version がなく足せる形なら 1 行だけ足す(D54)。
// ブロックがなければ作る。本文があれば、ブロックの後に空行を 1 つ置く。
func rootIndex(old []byte, body []byte) []byte {
	head, eol := []byte(initBlock), "\n"

	if b, ok := findBlock(old); ok {
		head, eol = old[:b.bodyStart], b.eol(old)
		if withVersion, err := declareVersion(head); err == nil {
			head = withVersion
		}
	}

	if len(body) == 0 {
		return head
	}

	// 閉じの --- の行に改行がなければ、本文の前に足す。
	if !bytes.HasSuffix(head, []byte("\n")) {
		head = append(slices.Clip(head), eol...)
	}

	return slices.Concat(head, []byte("\n"), body)
}
