package okf

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// ErrNotDirectory は、ルートとして渡したパスがディレクトリでないことを表す。
var ErrNotDirectory = errors.New("not a directory")

// FindRoot は dir から上へたどり、閉じた frontmatter のブロックを持つ index.md がある
// 最も近いディレクトリを返す。なければ dir(絶対パス)を返す(決定 D56)。
//
// 返すパスはシンボリックリンクを解いた形で、上へのたどり方も実際のディレクトリの親に従う。
func FindRoot(dir string) (string, error) {
	// filepath.Abs は .. を字面で消すので、シンボリックリンクを解く前には使わない。
	if !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}

		dir = wd + string(filepath.Separator) + dir
	}

	start, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}

	for d := start; ; d = filepath.Dir(d) {
		r, err := os.OpenRoot(d)
		if err != nil {
			if d == start {
				return "", openDirError(d, err)
			}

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

// openDirError は os.OpenRoot(dir) が返した err を、dir がディレクトリでなければ ErrNotDirectory にする。
// os.OpenRoot はファイルを渡すと番兵でない error を返すので、親から種類を見る。
func openDirError(dir string, err error) error {
	parent := filepath.Dir(dir)
	if parent == dir {
		return err
	}

	r, perr := os.OpenRoot(parent)
	if perr != nil {
		return err
	}
	defer r.Close()

	if fi, lerr := r.Lstat(filepath.Base(dir)); lerr == nil && !fi.IsDir() {
		return fmt.Errorf("%s: %w", dir, ErrNotDirectory)
	}

	return err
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
	start := -1
	off := 0

	for line := range bytes.Lines(src) {
		content := lineContent(line)

		switch {
		case start < 0:
			if string(content) != "---" {
				return nil, nil, false
			}

			start = len(line)
		case string(content) == "---":
			return src[start:off], src[off+len(line):], true
		}

		off += len(line)
	}

	return nil, nil, false
}

// lineContent は行末(LF か CRLF。D05)を除いた行を返す。CR だけは行末ではない。
func lineContent(line []byte) []byte {
	if l, ok := bytes.CutSuffix(line, []byte("\n")); ok {
		return bytes.TrimSuffix(l, []byte("\r"))
	}

	return line
}
