package okf

import "errors"

// このファイルは概念を引退させる関数を置く。okf deprecate が使う(決定 D68、D69)。
// SetField と同じく、frontmatter のほかのバイトを変えない。generated と verified は変えない。

// Deprecate は src の frontmatter の status を "deprecated" にし、supersededBy が空でなければ superseded_by を
// supersededBy(パスの値。渡したまま書く)にした結果を返す(決定 D68)。SetField(status) の後に
// SetField(superseded_by) をかけたものと同じで、両方を書けるときだけ結果を返す。supersededBy が空なら
// superseded_by は変えない。どちらの値も今と同じ文字列なら src と同じバイト列を返す。
// 書き換えられない形なら ErrNoFrontmatter か ErrNotEditable、URI 参照でない supersededBy は ErrInvalidValue。
func Deprecate(src []byte, supersededBy string) ([]byte, error) { //nolint:revive // スタブ。引数は実装で使う。
	return nil, errors.New("not implemented")
}

// DeprecateConcept は root のバンドルの概念 id に Deprecate をかけ、ファイルを原子的に書き換える。
// target は置き換え先の概念の ID で、ルートからのパスにして superseded_by に書く(D68)。空なら今の
// superseded_by を残す。id と target は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept)。
// 自分自身と循環は ErrInvalidValue。ファイルのバイト列が変わったかを返す。
func DeprecateConcept(root, id, target string) (changed bool, err error) { //nolint:revive // スタブ。引数は実装で使う。
	return false, errors.New("not implemented")
}
