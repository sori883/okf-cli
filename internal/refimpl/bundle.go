// Package refimpl は okfconformance のスイートが正しいかを確かめるための参照実装。
//
// このパッケージはスイートのテストを流すためだけにある。製品のコードではなく、
// リポジトリのほかのコードはこのパッケージを import しない。README.md を参照。
package refimpl

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Impl は okfconformance の 5 つの層のインターフェースをすべて満たす。
type Impl struct{}

// New は参照実装を返す。
func New() *Impl { return &Impl{} }

// bundle はバンドルの中の読んでよいファイルの一覧(§3.2 規則 4、5)。
type bundle struct {
	root  string
	files map[string]bool // バンドル相対パス(区切りは /)の通常ファイル
	dirs  map[string]bool
}

// scan は root の下を走査する。`.` で始まる名前と、シンボリックリンクは飛ばす。
// 参照実装はバンドルの中を指すシンボリックリンクもたどらない(スイートはこれを問わない)。
func scan(root string) (*bundle, error) {
	b := &bundle{root: root, files: map[string]bool{}, dirs: map[string]bool{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			b.dirs[rel] = true
		case d.Type().IsRegular():
			b.files[rel] = true
		}
		return nil
	})
	return b, err
}

// read はバンドルの中のファイルを読む。一覧にないファイル(バンドルの外、ドットパス、
// シンボリックリンク、大文字小文字の違うパス)は読まない。
func (b *bundle) read(rel string) ([]byte, bool) {
	if !b.files[rel] {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Join(b.root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, false
	}
	return data, true
}

// mdFiles はバンドルの中の .md ファイル。
func (b *bundle) mdFiles() []string {
	var out []string
	for f := range b.files {
		if strings.HasSuffix(f, ".md") {
			out = append(out, f)
		}
	}
	return out
}

func isReserved(rel string) bool {
	base := path.Base(rel)
	return base == "index.md" || base == "log.md"
}

// splitFrontmatter は §4 の区切りでファイルを分ける。
// has は 1 行目がちょうど `---` か。閉じの行がなければ err。
func splitFrontmatter(src []byte) (fm, body []byte, has bool, err error) {
	lines := bytes.SplitAfter(src, []byte("\n"))
	if string(bytes.TrimRight(lines[0], "\n")) != "---" {
		return nil, src, false, nil
	}
	off := len(lines[0])
	for _, l := range lines[1:] {
		if string(bytes.TrimRight(l, "\n")) == "---" {
			return src[len(lines[0]):off], src[off+len(l):], true, nil
		}
		off += len(l)
	}
	return nil, nil, true, errors.New("frontmatter is not closed")
}

// parseFrontmatter は frontmatter をマッピングのノードにする。空ならキーのないマッピング。
func parseFrontmatter(fm []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("frontmatter is not a mapping")
	}
	return doc.Content[0], nil
}

// get はマッピングからキーの値を返す。
func get(m *yaml.Node, key string) *yaml.Node {
	m = deref(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return deref(m.Content[i+1])
		}
	}
	return nil
}

// deref は alias をたどる。
func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// absent は §11.2 規則 1: null、空文字列、空リストは欠落と同じ。
func absent(n *yaml.Node) bool {
	switch {
	case n == nil:
		return true
	case n.Kind == yaml.ScalarNode:
		return n.Tag == "!!null" || n.Value == ""
	case n.Kind == yaml.SequenceNode:
		return len(n.Content) == 0
	}
	return false
}

// scalar はスカラーの値を返す。欠落かスカラーでなければ ok が false。
func scalar(n *yaml.Node) (string, bool) {
	if absent(n) || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Value, true
}

// list は §11.2 規則 2: 1 つの値は要素 1 つのリスト。
func list(n *yaml.Node) []*yaml.Node {
	if absent(n) {
		return nil
	}
	if n.Kind == yaml.SequenceNode {
		out := make([]*yaml.Node, len(n.Content))
		for i, c := range n.Content {
			out[i] = deref(c)
		}
		return out
	}
	return []*yaml.Node{n}
}

// parseTimestamp は §5 の 2 つの形式だけを受け入れる。引用符の有無は問わない
// (YAML のノードの元の文字列を使う)。
func parseTimestamp(n *yaml.Node) (time.Time, bool) {
	v, ok := scalar(n)
	if !ok {
		return time.Time{}, false
	}
	if fullDate.MatchString(v) {
		t, err := time.Parse(time.DateOnly, v)
		return t, err == nil
	}
	if m := dateTime.FindStringSubmatch(v); m != nil {
		// RFC 3339 の time-numoffset: 時は 00–23、分は 00–59
		if m[2] != "" && (m[2][1:3] > "23" || m[2][4:6] > "59") {
			return time.Time{}, false
		}
		t, err := time.Parse(time.RFC3339Nano, strings.ToUpper(v))
		return t, err == nil
	}
	return time.Time{}, false
}
