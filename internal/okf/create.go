package okf

import "time"

// NewConcept は作る概念の中身。
type NewConcept struct {
	Type string
	By   Actor     // 空でなければ generated: { by, at } を書く
	At   time.Time // generated.at。By があるときだけ使う
}

// CreateConcept は root に <id>.md を作り、そのバンドル相対パスを返す。
// 既存のファイルは上書きしない(ErrConceptExists)。予約ファイル名は断る(ErrReservedName)。
func CreateConcept(root, id string, nc NewConcept) (path string, err error) { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	panic("not implemented")
}

// Init は dir をバンドルルートにする(決定 D53)。index.md のバイト列が変わったかを返す。
func Init(dir string) (changed bool, err error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
