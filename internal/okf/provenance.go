package okf

import "time"

// このファイルは来歴(generated と verified)を書き換える関数を置く。okf verify と okf revise が使う。
// どちらも SetField と同じく、frontmatter のほかのバイトを変えない。時刻は秒までの UTC で書く(D52)。

// Verify は src の frontmatter の verified を、1 つの事象 { by, at } にした結果を返す(決定 D64、D65)。
// 今の値がリストでも 1 つのマッピングでも、1 行のマッピングに置き換える。前の事象は残さない。
// 今の事象がちょうど 1 つで、同じ by と at なら src と同じバイト列を返す。
// at が generated.at より前なら ErrBeforeGenerated。書き換えられない形なら ErrNotEditable。
func Verify(src []byte, by Actor, at time.Time) ([]byte, error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う。

// Revise は src の frontmatter の generated.by を by に、generated.at を at にした結果を返す(決定 D66、D67)。
// verified は変えない。同じ by と at なら src と同じバイト列を返す。
// at が今の generated.at より前なら ErrBeforeGenerated。書き換えられない形なら ErrNotEditable。
func Revise(src []byte, by Actor, at time.Time) ([]byte, error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う。

// VerifyConcept は root のバンドルの概念 id に Verify をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept)。
// ファイルのバイト列が変わったかを返す。
func VerifyConcept(root, id string, by Actor, at time.Time) (changed bool, err error) { //nolint:revive // スタブ。引数は実装で使う。
	panic("not implemented")
}

// ReviseConcept は root のバンドルの概念 id に Revise をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept)。
// ファイルのバイト列が変わったかを返す。
func ReviseConcept(root, id string, by Actor, at time.Time) (changed bool, err error) { //nolint:revive // スタブ。引数は実装で使う。
	panic("not implemented")
}
