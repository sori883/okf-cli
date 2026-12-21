package cli

import (
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// このファイルは init、new、set、index、verify、revise、deprecate、log に共通の出力(設計 3.8)と、verify と revise に共通の
// 作り(v0.2 の設計)を置く。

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

// newProvenanceCmd は、概念の来歴を --by と --now で書き換えるコマンド(verify、revise)を cmd から作る。
// --by は必須で、形は okf new --by と同じ。環境変数などの既定は置かない(v0.2 の設計「共通の決まり」)。
func newProvenanceCmd(
	dir string, g *globals,
	record func(root, id string, by okf.Actor, at time.Time) (bool, error),
	cmd *cobra.Command,
) *cobra.Command {
	var by string

	cmd.Args = cobra.ExactArgs(1)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		actor, err := okf.ParseActor(by)
		if err != nil {
			return err
		}

		root, err := bundleRoot(dir, g, nil)
		if err != nil {
			return err
		}

		id := args[0]

		changed, err := record(root, id, actor, time.Time(g.now))
		if err != nil {
			return err
		}

		// 概念のファイルは ID に .md を付けたもの(ID はファイルのパスから最後の .md を除いたもの)。
		return writeChanged(cmd.OutOrStdout(), g, changedPath(changed, id+".md"))
	}

	cmd.Flags().StringVar(&by, "by", "", "the `actor` to record (required)")
	_ = cmd.MarkFlagRequired("by")

	return cmd
}
