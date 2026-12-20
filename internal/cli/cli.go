// Package cli is the okf command line.
package cli

import (
	"io"
	"time"

	"github.com/spf13/cobra"
)

// Env はプロセスから受け取るもの。テストはこれを差し替えて、同じプロセスの中でコマンドを流す。
type Env struct {
	Dir     string    // 作業ディレクトリ。ルートの発見と相対パスの基準
	Now     time.Time // --now がないときの現在時刻
	Version string    // okf version が出す版
	Stdout  io.Writer
	Stderr  io.Writer
}

// Run は args(プログラム名を除く)を実行し、終了コードを返す。os.Exit は呼ばない。
func Run(args []string, env Env) int {
	return 0 // not implemented
}

// newRootCmd は永続フラグ(--root、--format、--now)を持つルートのコマンドを作る。
func newRootCmd(env Env) *cobra.Command {
	panic("not implemented")
}

// exitCode は error を終了コードにする(nil は 0、errResultBad は 1、ほかは 2)。
func exitCode(err error) int {
	panic("not implemented")
}
