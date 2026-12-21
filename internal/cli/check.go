package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newCheckCmd は okf check を作る(設計 3.4)。
func newCheckCmd(dir string, g *globals) *cobra.Command {
	var strict bool

	cmd := &cobra.Command{
		Use:   "check [dir]",
		Short: "Check that a bundle conforms to OKF v0.3",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := bundleRoot(dir, g, args)
			if err != nil {
				return err
			}

			b, err := okf.Read(root)
			if err != nil {
				return err
			}

			// --strict では警告も結果を悪くする(設計 3.4)。
			failStrict := strict && slices.ContainsFunc(b.Diagnostics, func(d okf.Diagnostic) bool { return d.Code.Severity() == okf.Warning })

			if g.format == formatJSON {
				err = writeJSON(cmd.OutOrStdout(), checkJSON(b))
			} else {
				err = writeCheckText(cmd.OutOrStdout(), b, failStrict)
			}

			if err == nil && (!b.Conformant() || failStrict) {
				err = errResultBad
			}

			return err
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false, "exit 1 when there are warnings")

	return cmd
}

// bundleRoot はバンドルルート(設計 3.1)。位置引数(check と init)と --root はルートそのもので、
// どちらもなければ dir から上へたどって探す(D56)。
func bundleRoot(dir string, g *globals, args []string) (string, error) {
	root, given, err := givenRoot(dir, g, args)
	if err != nil || given {
		return root, err
	}

	return okf.FindRoot(dir)
}

// givenRoot は位置引数か --root で渡したルート。どちらもなければ given は false。
func givenRoot(dir string, g *globals, args []string) (root string, given bool, err error) {
	switch {
	case len(args) == 1 && g.root.set:
		return "", false, errors.New("both a dir argument and --root were given")
	case len(args) == 1:
		return inDir(dir, args[0]), true, nil
	case g.root.set:
		return inDir(dir, g.root.dir), true, nil
	default:
		return "", false, nil
	}
}

// inDir は相対パス p を dir からのパスにする。filepath.Join は .. を字面で消すので使わない
// (シンボリックリンクは okf.Read が解く)。
func inDir(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}

	return dir + string(filepath.Separator) + p
}

// writeCheckText は診断を 1 行に 1 つ、最後に要約を 1 行書く(設計 3.4)。failStrict なら、警告で
// 失敗したことを要約に付ける。
func writeCheckText(w io.Writer, b *okf.Bundle, failStrict bool) error {
	var (
		sb     strings.Builder
		counts = map[okf.Severity]int{}
	)

	for _, d := range b.Diagnostics {
		sev := d.Code.Severity()
		counts[sev]++

		loc := quoteControl(d.Path)
		if d.Line > 0 {
			loc = fmt.Sprintf("%s:%d", loc, d.Line)
		}

		fmt.Fprintf(&sb, "%s: %s: %s: %s\n", loc, sev, d.Code, quoteControl(d.Message))
	}

	verdict := "conformant"
	if !b.Conformant() {
		verdict = "not conformant"
	}

	fmt.Fprintf(&sb, "%s: %s, %s", verdict, count(counts[okf.Violation], "violation"), count(counts[okf.Warning], "warning"))

	if failStrict {
		sb.WriteString(" (failing: --strict)")
	}

	sb.WriteString("\n")

	_, err := io.WriteString(w, sb.String())

	return err
}

// count は "1 violation"、"2 violations" のように数と名詞を書く。
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

// checkResult は okf check --format json の出力。フィールドの順が JSON の順(設計 3.4)。
type checkResult struct {
	Conformant bool             `json:"conformant"`
	Violations []diagnosticJSON `json:"violations"`
	Warnings   []diagnosticJSON `json:"warnings"`
}

type diagnosticJSON struct {
	Path    string   `json:"path"`
	Line    int      `json:"line"`
	Code    okf.Code `json:"code"`
	Message string   `json:"message"`
}

func checkJSON(b *okf.Bundle) checkResult {
	r := checkResult{Conformant: b.Conformant(), Violations: []diagnosticJSON{}, Warnings: []diagnosticJSON{}}

	for _, d := range b.Diagnostics {
		j := diagnosticJSON{Path: d.Path, Line: d.Line, Code: d.Code, Message: d.Message}
		if d.Code.Severity() == okf.Violation {
			r.Violations = append(r.Violations, j)
		} else {
			r.Warnings = append(r.Warnings, j)
		}
	}

	return r
}
