package okf

import (
	"errors"
	"time"
)

// このファイルは log.md にエントリを 1 行足す関数を置く。okf log が使う(v0.2 の設計「okf log」)。

// errNotImplemented はステップ 8 のスタブが返す error。
var errNotImplemented = errors.New("not implemented")

// LogEntry は log.md に足す 1 行(* **<Kind>**: <Message>)。
type LogEntry struct {
	Kind    string // 太字の語。1 語(例: Update)
	Message string // Markdown として渡したまま書く。1 行
}

// AppendLog は log.md のバイト列 src(空ならファイルがない)の、日付 date(YYYY-MM-DD)の節に e を足した
// 結果を返す(決定 D70、D71)。ファイルは読み書きしない。足すのは 1 か所の連続したバイト列だけで、
// ほかのバイトは変えない。確かめられない形なら ErrLogNotEditable、e か date が規則に合わなければ ErrInvalidValue。
func AppendLog(src []byte, date string, e LogEntry) ([]byte, error) { //nolint:revive // スタブ。引数は実装で使う。
	return nil, errNotImplemented
}

// WriteLog は root のバンドルのディレクトリ dir(バンドル相対。"" はバンドルルート)の log.md に、now を
// バンドルのタイムゾーン(ルートの index.md の x-okfcli-timezone。なければ UTC)で見た日付の節として e を
// 足す(決定 D70〜D72)。書いたファイルのバンドル相対パスを返す。
func WriteLog(root, dir string, e LogEntry, now time.Time) (path string, err error) { //nolint:revive // スタブ。引数は実装で使う。
	return "", errNotImplemented
}
