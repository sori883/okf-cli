package okf

import "errors"

// ErrNotDirectory は、ルートとして渡したパスがディレクトリでないことを表す。
var ErrNotDirectory = errors.New("not a directory")

// FindRoot は dir から上へたどり、閉じた frontmatter のブロックを持つ index.md がある
// 最も近いディレクトリを返す。なければ dir(絶対パス)を返す(決定 D56)。
func FindRoot(dir string) (string, error) {
	return "", nil // not implemented
}
