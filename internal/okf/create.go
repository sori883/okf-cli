package okf

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// NewConcept は作る概念の中身。
type NewConcept struct {
	Type string
	By   Actor     // 空でなければ generated: { by, at } を書く
	At   time.Time // generated.at。By があるときだけ使う
}

// CreateConcept は root に <id>.md を作り、そのバンドル相対パスを返す。
// 既存のファイルは上書きしない(ErrConceptExists)。予約ファイル名は断る(ErrReservedName)。
// 親のディレクトリがなければ作る。
func CreateConcept(root, id string, nc NewConcept) (string, error) {
	if err := checkID(id); err != nil {
		return "", err
	}

	if nc.Type == "" {
		return "", fmt.Errorf("type: %w: the type is empty", ErrInvalidValue)
	}

	r, err := openRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close()

	p := id + ".md"

	undo, err := mkdirs(r, path.Dir(p))
	if err != nil {
		return "", err
	}

	err = writeFile(r, p, nc.bytes(), true)
	if errors.Is(err, fs.ErrExist) {
		err = fmt.Errorf("%s: %w", p, ErrConceptExists)
	}

	if err != nil {
		undo()

		return "", err
	}

	return p, nil
}

// bytes は作る概念のファイル。type の行と、By があれば generated の行だけ(設計 3.10、D52)。
func (nc NewConcept) bytes() []byte {
	s := "---\ntype: " + quoteYAML(nc.Type) + "\n"
	if nc.By != "" {
		at := nc.At.UTC().Truncate(time.Second).Format(time.RFC3339)
		s += "generated: { by: " + quoteYAML(string(nc.By)) + ", at: " + quoteYAML(at) + " }\n"
	}

	return []byte(s + "---\n")
}

// checkID は作る概念の ID の規則(D51)を確かめる。最後の要素が index か log なら予約名。
func checkID(id string) error {
	invalid := func(why string) error { return fmt.Errorf("%s: %w: %s", id, ErrInvalidID, why) }

	switch {
	case id == "":
		return invalid("the ID is empty")
	case strings.HasPrefix(id, "/"):
		return invalid(`starts with "/"`)
	case strings.Contains(id, `\`):
		return invalid(`contains "\"`)
	case strings.HasSuffix(id, ".md"):
		return invalid(`ends in ".md"`)
	}

	for seg := range strings.SplitSeq(id, "/") {
		switch {
		case seg == "":
			return invalid("contains an empty segment")
		case seg == "." || seg == "..":
			return invalid(fmt.Sprintf("contains a %q segment", seg))
		case strings.HasPrefix(seg, "."):
			return invalid(`contains a segment that starts with "."`)
		}
	}

	if name := path.Base(id); name == "index" || name == "log" {
		return fmt.Errorf("%s: %w", id, ErrReservedName)
	}

	return nil
}

// mkdirs は dir(バンドル相対)のディレクトリのうち、ないものを作る。途中にシンボリックリンクやファイルが
// あれば断る(Read はシンボリックリンクをたどらないので、その先に作った概念はバンドルに現れない。D01)。
// undo は作ったディレクトリを消す(書けなかったときに木を元に戻す)。
func mkdirs(r *os.Root, dir string) (undo func(), err error) {
	var created []string

	undo = func() {
		for _, d := range slices.Backward(created) {
			_ = r.Remove(d)
		}
	}

	if dir == "." {
		return undo, nil
	}

	p := ""
	for seg := range strings.SplitSeq(dir, "/") {
		p = path.Join(p, seg)

		fi, err := r.Lstat(p)

		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err = r.Mkdir(p, 0o755); err == nil {
				created = append(created, p)
			}
		case err == nil && !fi.IsDir():
			err = errors.New("not a directory")
		}

		if err != nil {
			undo()

			return nil, pathError(p, err)
		}
	}

	return undo, nil
}

// openRoot は root(シンボリックリンクを 1 回だけ解く)を os.Root として開く。
func openRoot(root string) (*os.Root, error) {
	dir, err := realDir(root)
	if err != nil {
		return nil, err
	}

	return openDir(dir)
}

// initBlock は okf init と okf index が新しく書く frontmatter のブロック(設計 3.9、3.12)。
const initBlock = "---\nokf_version: \"0.3\"\n---\n"

// Init は dir をバンドルルートにする(決定 D53)。index.md のバイト列が変わったかを返す。
// dir がなければ作る。InitWith(dir, InitOptions{}) と同じ。
func Init(dir string) (changed bool, err error) {
	return InitWith(dir, InitOptions{})
}

// InitOptions は okf init の選択肢。
type InitOptions struct {
	Timezone string // 空でなければ、ルートの index.md に x-okfcli-timezone を書く(決定 D72)
}

// InitWith は Init に選択肢 o を足したもの。InitWith(dir, InitOptions{}) は Init(dir) と同じ。
// o.Timezone があれば、okf_version と同じ 1 回の書き込みで x-okfcli-timezone を書く(決定 D72)。
// キーがないか値が欠落の形なら書き、同じ値なら何もせず、違う値なら ErrInvalidValue。
// 知らない名前と Local は ErrInvalidValue で、ディレクトリも作らない。
func InitWith(dir string, o InitOptions) (changed bool, err error) {
	if o.Timezone != "" {
		if _, err := loadZone(o.Timezone); err != nil {
			return false, fmt.Errorf("%s: %w", timezoneKey, err)
		}
	}

	r, err := openRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		//nolint:gosec // バンドルは人とほかのツールが読むディレクトリ。権限は mkdir(1) と同じく umask に任せる。
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return false, err
		}

		r, err = openRoot(dir)
	}

	if err != nil {
		return false, err
	}
	defer r.Close()

	src, exists, err := readRegular(r, "index.md")
	if err != nil {
		return false, err
	}

	// 読めないブロックの中に、すでにタイムゾーンが書かれているかもしれない。前に新しいブロックを足して隠さない。
	if why := hiddenFrontmatter(src); o.Timezone != "" && why != isConcept {
		return false, fmt.Errorf("index.md: %s: %w: %s", timezoneKey, ErrNotEditable, why.text().advice)
	}

	out, err := initIndex(src)
	if err == nil && o.Timezone != "" {
		out, err = setTimezone(out, o.Timezone)
	}

	if err != nil {
		return false, fmt.Errorf("index.md: %w", err)
	}

	if exists && bytes.Equal(out, src) {
		return false, nil
	}

	if err := writeFile(r, "index.md", out, !exists); err != nil {
		return false, err
	}

	return true, nil
}

// initIndex は okf init の後の index.md(設計 3.9 の表)。src は今の中身(なければ nil)。
func initIndex(src []byte) ([]byte, error) {
	if _, ok := findBlock(src); !ok {
		return append([]byte(initBlock), src...), nil
	}

	return declareVersion(src)
}

// declareVersion は frontmatter のブロックを持つ src に okf_version がなければ、SetField と同じ方法で
// okf_version: "0.3" を 1 行足す(§8.1、D53、D54)。あれば(値は問わない)src のまま。
// okf_version があるとは言えず、足せない形(フロー形式のマッピング、YAML として読めない)なら ErrNotEditable。
func declareVersion(src []byte) ([]byte, error) {
	fm, _, _ := splitFrontmatter(src)
	if m, _ := parseFrontmatter("", fm); m != nil && lookup(m, "okf_version") != nil {
		return src, nil
	}

	return SetField(src, "okf_version", "0.3")
}
