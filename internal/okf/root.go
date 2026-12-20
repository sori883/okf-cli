package okf

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// FindRoot は dir から上へたどり、閉じた frontmatter のブロックを持つ index.md がある
// 最も近いディレクトリを返す。なければ dir(絶対パス)を返す(決定 D56)。
//
// 返すパスはシンボリックリンクを解いた形で、上へのたどり方も実際のディレクトリの親に従う。
func FindRoot(dir string) (string, error) {
	start, err := realDir(dir)
	if err != nil {
		return "", err
	}

	for d := start; ; d = filepath.Dir(d) {
		r, err := openDir(d)
		if err != nil {
			return "", err
		}

		found, err := hasRootIndex(r)
		_ = r.Close()

		if err != nil {
			return "", err
		}

		if found {
			return d, nil
		}

		if filepath.Dir(d) == d {
			return start, nil
		}
	}
}

// realDir は dir を絶対パスにし、シンボリックリンクを解く。
func realDir(dir string) (string, error) {
	// filepath.Abs は .. を字面で消すので、シンボリックリンクを解く前には使わない。
	if !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}

		dir = wd + string(filepath.Separator) + dir
	}

	return filepath.EvalSymlinks(dir)
}

// openDir は dir(シンボリックリンクを解いたパス)を os.Root として開く。dir がディレクトリでなければ
// 開かずに ErrNotDirectory を返す。FIFO は開くと書き手が来るまで止まるので、種類は開く前に親から見る。
func openDir(dir string) (*os.Root, error) {
	if parent := filepath.Dir(dir); parent != dir {
		if r, err := os.OpenRoot(parent); err == nil {
			fi, err := r.Lstat(filepath.Base(dir))
			_ = r.Close()

			if err == nil && !fi.IsDir() {
				return nil, fmt.Errorf("%s: %w", dir, ErrNotDirectory)
			}
		}
	}

	return os.OpenRoot(dir)
}

// hasRootIndex は r の index.md が閉じた frontmatter のブロックを持つかを返す。
// 読めない index.md は飛ばさずに error にする(D56)。
func hasRootIndex(r *os.Root) (bool, error) {
	// 名前は一覧で完全一致を見る。大文字小文字を区別しないファイルシステムでも Index.md を拾わない(D04)。
	d, err := r.Open(".")
	if err != nil {
		return false, fmt.Errorf("%s: %w", r.Name(), err)
	}

	entries, err := d.ReadDir(-1)
	_ = d.Close()

	if err != nil {
		return false, fmt.Errorf("%s: %w", r.Name(), err)
	}

	i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == "index.md" })
	// ディレクトリ、シンボリックリンク(D01)、FIFO などの index.md はバンドルのファイルではない。
	if i < 0 || !entries[i].Type().IsRegular() {
		return false, nil
	}

	src, err := r.ReadFile("index.md")
	if err != nil {
		return false, fmt.Errorf("%s: %w", r.Name(), err)
	}

	_, _, ok := splitFrontmatter(src)

	return ok, nil
}

// splitFrontmatter は src の先頭の frontmatter のブロック(§4)を切り出す。
// 最初の行がちょうど "---" で、後にちょうど "---" の行があるときだけ ok。
// yaml は区切りの行を除いた中身、body は閉じの行の後ろ。
func splitFrontmatter(src []byte) (yaml, body []byte, ok bool) {
	b, ok := findBlock(src)
	if !ok {
		return nil, nil, false
	}

	return src[b.start:b.end], src[b.bodyStart:], true
}

// block は src の先頭の frontmatter のブロックの位置。src[start:end] が区切りの行を除いた中身、
// src[end:bodyStart] が閉じの行。
type block struct {
	start, end, bodyStart int
}

// findBlock は src の先頭の frontmatter のブロック(§4)を探す。
func findBlock(src []byte) (block, bool) {
	start := -1
	off := 0

	for line := range bytes.Lines(src) {
		content := lineContent(line)

		switch {
		case start < 0:
			if string(content) != "---" {
				return block{}, false
			}

			start = len(line)
		case string(content) == "---":
			return block{start: start, end: off, bodyStart: off + len(line)}, true
		}

		off += len(line)
	}

	return block{}, false
}

// eol はブロックを持つ src の改行(開きの行の行末。D50)。
func (b block) eol(src []byte) string {
	if bytes.HasSuffix(src[:b.start], []byte("\r\n")) {
		return "\r\n"
	}

	return "\n"
}

// opensFrontmatter は src の最初の行がちょうど "---" なら true。閉じの行があるかは問わない。
func opensFrontmatter(src []byte) bool {
	line := src
	if i := bytes.IndexByte(src, '\n'); i >= 0 {
		line = src[:i+1]
	}

	return string(lineContent(line)) == "---"
}

// lineContent は行末(LF か CRLF。D05)を除いた行を返す。CR だけは行末ではない。
func lineContent(line []byte) []byte {
	if l, ok := bytes.CutSuffix(line, []byte("\n")); ok {
		return bytes.TrimSuffix(l, []byte("\r"))
	}

	return line
}
