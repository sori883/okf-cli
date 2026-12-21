package cli

import (
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// このファイルは list、show、graph のテキストと JSON に共通の書き方(設計 3.1)を置く。

// table はテキストの表。tabwriter で列を揃え、最後の列は埋めない。各行の前に indent を付ける。
type table struct {
	tw     *tabwriter.Writer
	indent string
}

func newTable(w io.Writer, indent string) *table {
	return &table{tw: tabwriter.NewWriter(w, 0, 8, 2, ' ', 0), indent: indent}
}

// row は 1 行を書く。セルは呼び出し側が cell などで整えたもの。
func (t *table) row(cells ...string) {
	_, _ = io.WriteString(t.tw, t.indent+strings.Join(cells, "\t")+"\n")
}

func (t *table) flush() error { return t.tw.Flush() }

// cell は値 1 つを表のセルにする。空は "-"、制御文字を含む値は Go の %q で引用する(D61)。
func cell(s string) string {
	if s == "" {
		return "-"
	}

	return quoteControl(s)
}

// formatTime は UTC の RFC 3339 で書く。秒の小数は 0 でなければ残す。
func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// timestampCell はタイムスタンプのセル。解釈できない値は malformed "<生の値>"。
func timestampCell(t okf.Timestamp) string {
	switch {
	case t.Raw == "":
		return "-"
	case !t.Valid:
		return "malformed " + strconv.Quote(t.Raw)
	default:
		return formatTime(t.Time)
	}
}

// yesNo は真偽値のセル。
func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

// attestableCell は attestable のセル。attest できなければ欠けた条件を並べる。
func attestableCell(a okf.Attestation) string {
	if a.Attestable {
		return "yes"
	}

	return "no (missing: " + strings.Join(a.Missing, ", ") + ")"
}

// timestampJSON は JSON のタイムスタンプ。欠落なら全体が null、解釈できなければ time が null(設計 3.1)。
type timestampJSON struct {
	Raw  string  `json:"raw"`
	Time *string `json:"time"`
}

func newTimestampJSON(t okf.Timestamp) *timestampJSON {
	if t.Raw == "" {
		return nil
	}

	j := &timestampJSON{Raw: t.Raw}
	if t.Valid {
		s := formatTime(t.Time)
		j.Time = &s
	}

	return j
}

// list は JSON のリストを null にしない(設計 3.1)。
func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}

	return s
}
