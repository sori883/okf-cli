package okf

import (
	"archive/zip"
	"bytes"
	_ "embed" // zoneinfo.zip を埋め込む
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// このファイルは、ログの日付のタイムゾーン(決定 D72)を読み書きする関数を置く。タイムゾーンはバンドルルートの
// index.md の x-okfcli-timezone で、効くのは okf log の日付の見出しだけ。

// timezoneKey はバンドルのタイムゾーンを書くキー。
const timezoneKey = "x-okfcli-timezone"

// zoneinfo は IANA のタイムゾーンのデータ。Go 1.27.3 の lib/time/zoneinfo.zip(tzdata 2026c)の写しで、
// sha256 は b2d18a7c8fa8142097a48c99609fb3c92db5ee98bc740294e57eab8ae9f94779。
// time.LoadLocation は OS のデータを先に読み、環境変数 ZONEINFO も読む。そのため、受ける名前が OS で変わる
// (大文字と小文字を区別しないファイルシステムでは asia/tokyo も受ける)。どの OS でも同じ名前を受けて同じ
// 日付を出すように、このデータだけを読む(v0.2 の設計「ログの日付のタイムゾーン」)。
//
//go:embed zoneinfo.zip
var zoneinfo []byte

// loadZone は IANA の名前 name のタイムゾーンを、埋め込んだデータだけから読む。名前は完全一致で探す。
// 知らない名前と Local は ErrInvalidValue。
func loadZone(name string) (*time.Location, error) {
	if name == "Local" {
		return nil, fmt.Errorf(`%w: "Local" means the time zone set on each computer, so the log dates would differ from person to person; use an IANA name such as Asia/Tokyo`, ErrInvalidValue)
	}

	z, err := zip.NewReader(bytes.NewReader(zoneinfo), int64(len(zoneinfo)))
	if err != nil {
		return nil, fmt.Errorf("the embedded time zone data: %w", err)
	}

	near := ""

	for _, f := range z.File {
		switch {
		case f.Name == name:
			return readZone(f)
		case strings.EqualFold(f.Name, name):
			near = f.Name
		}
	}

	if near != "" {
		return nil, fmt.Errorf("%w: %q is not a time zone okf knows; names match letter case exactly, so write %s", ErrInvalidValue, name, near)
	}

	return nil, fmt.Errorf("%w: %q is not a time zone okf knows; use an IANA name such as Asia/Tokyo, America/New_York, or UTC", ErrInvalidValue, name)
}

// readZone は埋め込んだデータの 1 つのタイムゾーン f を読む。
func readZone(f *zip.File) (*time.Location, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("the embedded time zone data: %w", err)
	}

	data, err := io.ReadAll(rc)
	if err = errors.Join(err, rc.Close()); err != nil {
		return nil, fmt.Errorf("the embedded time zone data: %w", err)
	}

	return time.LoadLocationFromTZData(f.Name, data)
}

// bundleZone は r のバンドルのタイムゾーン(D72)。ルートの index.md の frontmatter の x-okfcli-timezone で、
// index.md も frontmatter もキーもないか、値が欠落の形(§11.2 規則 1)なら UTC で、set は false。読めない値は
// 黙って UTC にせず ErrInvalidValue で断る。frontmatter が読めないときも、キーがあるかを決められないので断る。
func bundleZone(r *os.Root) (loc *time.Location, set bool, err error) {
	src, exists, err := readRegular(r, "index.md")

	switch {
	case err != nil:
		return nil, false, err
	case !exists:
		return time.UTC, false, nil
	}

	unreadable := func(why notConcept) error {
		return fmt.Errorf("index.md: %w: okf reads the time zone of the log dates from %s in this file, but %s", ErrInvalidValue, timezoneKey, why.text().advice)
	}

	if why := hiddenFrontmatter(src); why != isConcept {
		return nil, false, unreadable(why)
	}

	b, ok := findBlock(src)
	if !ok {
		return time.UTC, false, nil
	}

	m, _ := parseFrontmatter("", src[b.start:b.end])
	if m == nil {
		return nil, false, unreadable(badFrontmatter)
	}

	v := field(m, timezoneKey)
	if v == nil {
		return time.UTC, false, nil
	}

	if !isString(v) {
		return nil, false, fmt.Errorf("index.md: %s: %w: %s is not the name of a time zone; write a name such as %s", timezoneKey, ErrInvalidValue, rawValue(v), strconv.Quote("Asia/Tokyo"))
	}

	loc, err = loadZone(v.Value)
	if err != nil {
		return nil, false, fmt.Errorf("index.md: %s: %w", timezoneKey, err)
	}

	return loc, true, nil
}

// setTimezone は frontmatter のブロックを持つ src の x-okfcli-timezone を name にした結果を返す(D72)。
// キーがないか値が欠落の形なら SetField と同じく書き、同じ文字列なら src のまま、違う値(読めない値、文字列で
// ない値も)なら ErrInvalidValue。書いた日付の見出しがその値に従っているかもしれないので、書き換えない。
func setTimezone(src []byte, name string) ([]byte, error) {
	fm, _, _ := splitFrontmatter(src)

	// 読めない frontmatter は、SetField が ErrNotEditable で断る。
	if m, _ := parseFrontmatter("", fm); m != nil {
		switch v := field(m, timezoneKey); {
		case v == nil:
		case isString(v) && v.Value == name:
			return src, nil
		default:
			now := rawValue(v)
			if isString(v) {
				now = strconv.Quote(now)
			}

			return nil, fmt.Errorf("%s: %w: index.md already sets %s to %s, and okf init does not change it, because the dates already in the log may follow it; to change it, edit that line in index.md by hand", timezoneKey, ErrInvalidValue, timezoneKey, now)
		}
	}

	return SetField(src, timezoneKey, name)
}

// hiddenFrontmatter は、index.md の中身 src が、frontmatter を書こうとしたのに okf にはブロックとして読めない形
// (先頭の BOM の後ろに --- の行がある、--- で始まって閉じの行がない)なら、その理由を返す。ほかは isConcept。
// その中に x-okfcli-timezone が書かれているかもしれないので、タイムゾーンを読むときも書くときも断る。
func hiddenFrontmatter(src []byte) notConcept {
	_, ok := findBlock(src)

	switch {
	case bytes.HasPrefix(src, []byte("\uFEFF")) && opensFrontmatter(src[len("\uFEFF"):]):
		return byteOrderMark
	case !ok && opensFrontmatter(src):
		return unclosedFrontmatter
	}

	return isConcept
}
