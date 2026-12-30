package okf

import (
	"errors"
	"fmt"
	"strings"
)

// ReadError は読めなかったファイルの一覧(決定 D03)。
type ReadError struct {
	Files []FileError // Path の昇順
}

// FileError は読めなかったファイルかディレクトリ 1 つ。
type FileError struct {
	Path string // バンドル相対パス
	Err  error
}

// Error は読めなかったファイルを 1 行に 1 つ並べた文を返す。
func (e *ReadError) Error() string {
	lines := make([]string, len(e.Files))
	for i, f := range e.Files {
		lines[i] = fmt.Sprintf("cannot read %s: %v", f.Path, f.Err)
	}

	return strings.Join(lines, "\n")
}

// Unwrap は各ファイルの error を返す。
func (e *ReadError) Unwrap() []error {
	errs := make([]error, len(e.Files))
	for i, f := range e.Files {
		errs[i] = f.Err
	}

	return errs
}

// 番兵の error(設計 2.2)。テストは文ではなく errors.Is で確かめる。
var (
	// ErrNotDirectory は、ルートとして渡したパスがディレクトリでないことを表す。
	ErrNotDirectory = errors.New("not a directory")
	// ErrInvalidID は、作る概念の ID が規則(決定 D51)に合わないことを表す。
	ErrInvalidID = errors.New("invalid concept ID")
	// ErrReservedName は、作る概念の ID の最後の要素が index か log であることを表す。
	ErrReservedName = errors.New("reserved file name")
	// ErrConceptExists は、作る概念のファイルがすでにあることを表す。
	ErrConceptExists = errors.New("concept already exists")
	// ErrNoSearchWords は、問い合わせに検索できる語(決定 D78)がないことを表す。
	ErrNoSearchWords = errors.New("no words to search for")
	// ErrNoConcept は、指定した ID の概念がないことを表す。
	ErrNoConcept = errors.New("no such concept")
	// ErrNoFrontmatter は、入力に frontmatter のブロックがないことを表す。
	ErrNoFrontmatter = errors.New("no frontmatter")
	// ErrNotEditable は、値のバイトだけを置き換えられない形であることを表す(決定 D48、D53)。
	ErrNotEditable = errors.New("frontmatter cannot be edited in place")
	// ErrInvalidValue は、値が規則に合わないことを表す。
	ErrInvalidValue = errors.New("invalid value")
	// ErrBeforeGenerated は、書く時刻が今の generated.at より前であることを表す(決定 D65、D66)。
	ErrBeforeGenerated = errors.New("time is before generated.at")
	// ErrLogNotEditable は、ほかのバイトや日付の順を崩さずにはエントリを足せない形の log.md であることを
	// 表す(決定 D70、D71)。
	ErrLogNotEditable = errors.New("log cannot be edited in place")
)
