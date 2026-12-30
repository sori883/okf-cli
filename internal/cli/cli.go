// Package cli is the okf command line.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// Env はプロセスから受け取るもの。テストはこれを差し替えて、同じプロセスの中でコマンドを流す。
type Env struct {
	Dir     string    // 作業ディレクトリ。ルートの発見と相対パスの基準
	Now     time.Time // --now がないときの現在時刻
	Version string    // okf version が出す版
	Stdout  io.Writer
	Stderr  io.Writer
}

// errResultBad は「調べた結果が悪い」(check の違反など)。終了コード 1 にする(設計 2.4)。
var errResultBad = errors.New("result is bad")

// globals は永続フラグの値。値の検査はフラグを読むときに済ませる(設計 3.1)。
type globals struct {
	root   rootValue
	format formatValue
	now    timeValue
}

// Run は args(プログラム名を除く)を実行し、終了コードを返す。os.Exit は呼ばない。
func Run(args []string, env Env) int {
	if args == nil {
		args = []string{} // cobra は nil の args を os.Args[1:] と読み替える
	}

	cmd := newRootCmd(env)
	cmd.SetArgs(args)

	err := cmd.Execute()
	if err != nil && !errors.Is(err, errResultBad) {
		for _, line := range errorLines(err) {
			_, _ = fmt.Fprintf(env.Stderr, "okf: %s\n", line)
		}
	}

	return exitCode(err)
}

// errorLines は標準エラーに出す行(設計 2.4)。1 つの error に 1 行で、*okf.ReadError だけは
// 読めなかったファイルごとに 1 行。途中で失敗した書き込みは、置き換え済みのファイルの行を先に出す。
// 制御文字があれば引用する(D61)。
func errorLines(err error) []string {
	if pw, ok := errors.AsType[*partialWriteError](err); ok {
		lines := make([]string, len(pw.written))
		for i, p := range pw.written {
			lines[i] = "already written: " + quoteControl(p)
		}

		return append(lines, errorLines(pw.err)...)
	}

	re, ok := errors.AsType[*okf.ReadError](err)
	if !ok {
		return []string{quoteControl(err.Error())}
	}

	lines := make([]string, len(re.Files))
	for i, f := range re.Files {
		lines[i] = fmt.Sprintf("cannot read %s: %s", quoteControl(f.Path), quoteControl(f.Err.Error()))
	}

	return lines
}

// newRootCmd は永続フラグ(--root、--format、--now)を持つルートのコマンドを作る。
func newRootCmd(env Env) *cobra.Command {
	g := globals{format: formatText}

	root := &cobra.Command{
		Use:   "okf",
		Short: "Read, check, and write Open Knowledge Format v0.3 bundles",
		// 文は Run が "okf: " を付けて 1 行で出す。
		SilenceErrors:      true,
		SilenceUsage:       true,
		DisableSuggestions: true,
		// cobra の既定の completion は知らないシェルでも使い方を出して 0 で終わるので、自前の completion を置く。
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)

	f := root.PersistentFlags()
	f.Var(&g.root, "root", "bundle root `DIR` (default: the nearest ancestor with an index.md that has frontmatter)")
	f.Var(&g.format, "format", "output `format`: text or json (graph also takes dot and mermaid)")
	f.Var(&g.now, "now", "current `time`, an RFC 3339 date-time or date (default: the system clock)")
	// 既定の表示を空にするため、Env.Now はフラグを登録した後に入れる。
	g.now = timeValue(env.Now)

	graph := newGraphCmd(env.Dir, &g)
	root.AddCommand(newVersionCmd(env.Version, &g))
	root.AddCommand(newCheckCmd(env.Dir, &g))
	root.AddCommand(newListCmd(env.Dir, &g))
	root.AddCommand(newReviewCmd(env.Dir, &g))
	root.AddCommand(newSearchCmd(env.Dir, &g))
	root.AddCommand(newShowCmd(env.Dir, &g))
	root.AddCommand(graph)
	root.AddCommand(newInitCmd(env.Dir, &g))
	root.AddCommand(newNewCmd(env.Dir, &g))
	root.AddCommand(newSetCmd(env.Dir, &g))
	root.AddCommand(newIndexCmd(env.Dir, &g))
	root.AddCommand(newVerifyCmd(env.Dir, &g))
	root.AddCommand(newReviseCmd(env.Dir, &g))
	root.AddCommand(newDeprecateCmd(env.Dir, &g))
	root.AddCommand(newLogCmd(env.Dir, &g))
	root.AddCommand(newCompletionCmd())

	// --format の値は、コマンドがその値を使うかに関係なく、流す前に検査する(設計 3.1)。
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		formats := []formatValue{formatText, formatJSON}
		if cmd == graph {
			formats = append(formats, formatDot, formatMermaid)
		}

		if !slices.Contains(formats, g.format) {
			return fmt.Errorf("%s does not support --format %s", cmd.Name(), g.format)
		}

		return nil
	}

	return root
}

// readBundle は読むコマンド(list、review、search、show、graph)のバンドルを読む。ルートは --root か、dir から上へたどって探す(設計 3.1)。
func readBundle(dir string, g *globals) (*okf.Bundle, error) {
	root, err := bundleRoot(dir, g, nil)
	if err != nil {
		return nil, err
	}

	return okf.Read(root)
}

// exitCode は error を終了コードにする(nil は 0、errResultBad は 1、ほかは 2)。
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errResultBad):
		return 1
	default:
		return 2
	}
}

// rootValue は --root の値。空の値でも「渡した」ことを残す。渡したかどうかで、ルートを探すか、
// 位置引数とぶつかるかが決まる(設計 3.1)。
type rootValue struct {
	dir string
	set bool
}

func (v *rootValue) String() string { return v.dir }

func (v *rootValue) Set(s string) error {
	v.dir, v.set = s, true

	return nil
}

func (*rootValue) Type() string { return "string" }

// formatValue は --format の値。どのコマンドも受けない値は、フラグを読むときに断る。
// コマンドごとに受ける値はルートのコマンドが流す前に確かめる(設計 3.1)。
type formatValue string

const (
	formatText    formatValue = "text"
	formatJSON    formatValue = "json"
	formatDot     formatValue = "dot"
	formatMermaid formatValue = "mermaid"
)

func (v *formatValue) String() string { return string(*v) }

func (v *formatValue) Set(s string) error {
	switch f := formatValue(s); f {
	case formatText, formatJSON, formatDot, formatMermaid:
		*v = f

		return nil
	default:
		return errors.New("want text, json, dot, or mermaid")
	}
}

func (*formatValue) Type() string { return "format" }

// timeValue は --now の値。okf.ParseTimestamp の 2 つの形だけを受ける(D24)。
type timeValue time.Time

func (v *timeValue) String() string {
	t := time.Time(*v)
	if t.IsZero() {
		return ""
	}

	return t.Format(time.RFC3339Nano)
}

func (v *timeValue) Set(s string) error {
	t, err := okf.ParseTimestamp(s)
	if err != nil {
		return err
	}

	*v = timeValue(t)

	return nil
}

func (*timeValue) Type() string { return "time" }

// quoteControl は s が制御文字(U+0000〜U+001F、U+007F)を含むとき、s を Go の %q で引用する(D61)。
// テキストの出力の 1 行が 1 つのものに対応することを保つ。
func quoteControl(s string) string {
	if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return strconv.Quote(s)
	}

	return s
}

// writeJSON は v を 1 つの JSON のオブジェクトとして出す(設計 3.1)。
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)

	return enc.Encode(v)
}
