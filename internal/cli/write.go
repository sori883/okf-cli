package cli

import (
	"io"
	"strings"
)

// このファイルは init、new、set、index に共通の出力(設計 3.8)を置く。

// changedJSON は書くコマンドの JSON の出力。
type changedJSON struct {
	Changed []string `json:"changed"`
}

// writeChanged はバイト列の変わったファイルのバンドル相対パス(昇順)を、1 行に 1 つ出す。
// 何も変わらなければ何も出さない。json は {"changed": [...]}。
func writeChanged(w io.Writer, g *globals, paths []string) error {
	if g.format == formatJSON {
		return writeJSON(w, changedJSON{Changed: list(paths)})
	}

	var sb strings.Builder
	for _, p := range paths {
		sb.WriteString(quoteControl(p) + "\n")
	}

	_, err := io.WriteString(w, sb.String())

	return err
}

// changedPath は changed なら p だけの、そうでなければ空の一覧。
func changedPath(changed bool, p string) []string {
	if !changed {
		return nil
	}

	return []string{p}
}

// partialWriteError は、途中で失敗するまでに置き換えたファイルがある書き込みの error(設計 2.4、D55)。
// 標準エラーには、置き換えたファイルを 1 行ずつ出してから error の行を出す。
type partialWriteError struct {
	written []string
	err     error
}

func (e *partialWriteError) Error() string { return e.err.Error() }

func (e *partialWriteError) Unwrap() error { return e.err }
