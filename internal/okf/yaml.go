package okf

import (
	"errors"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// scalar は YAML のスカラーを YAML 1.2 core schema で解釈した値(設計 1.3)。
// core schema で同じ値になるスカラーは == で等しい。
type scalar struct {
	kind scalarKind
	tag  string // scalarOther のときの明示的なタグ
	// text は正規の表記。int は 10 進数、float は strconv の 'g'、bool は true か false、
	// str と scalarOther は書かれた値。
	text string
}

type scalarKind int

const (
	scalarNull scalarKind = iota
	scalarBool
	scalarInt
	scalarFloat
	scalarStr
	// scalarOther は core schema の外の明示的なタグ(!!timestamp、!custom など)の値と、
	// core schema のタグの型として読めない値(!!int x)。文字列ではない。
	scalarOther
)

// coreTags は型を決める明示的な core schema のタグ。
var coreTags = map[string]scalarKind{
	"!!null":  scalarNull,
	"!!bool":  scalarBool,
	"!!int":   scalarInt,
	"!!float": scalarFloat,
	"!!str":   scalarStr,
}

// scalarOf はスカラーの n を解釈する。明示的なタグは引用符より強い(!!int "5" は 5)。
// タグのない引用符付きのスカラーとブロックスカラーは文字列、タグのない引用符なしのスカラーは
// core schema の規則で型を決める。yaml.v3 は YAML 1.1 の流儀で Tag を付ける(014 を 8 進数、
// 2026-06-30 をタイムスタンプ)ので、タグのないスカラーの Tag は見ずに元の文字列を読み直す。
func scalarOf(n *yaml.Node) scalar {
	if n.Style&yaml.TaggedStyle != 0 {
		tag := n.ShortTag()
		if kind, ok := coreTags[tag]; ok {
			if s, ok := parseScalar(kind, n.Value); ok {
				return s
			}
		}

		return scalar{kind: scalarOther, tag: tag, text: n.Value}
	}

	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return scalar{kind: scalarStr, text: n.Value}
	}

	for _, kind := range []scalarKind{scalarNull, scalarBool, scalarInt, scalarFloat} {
		if s, ok := parseScalar(kind, n.Value); ok {
			return s
		}
	}

	return scalar{kind: scalarStr, text: n.Value}
}

// parseScalar は v を core schema の kind の値として読む。
func parseScalar(kind scalarKind, v string) (scalar, bool) {
	switch kind {
	case scalarNull:
		return scalar{kind: kind}, slices.Contains([]string{"", "~", "null", "Null", "NULL"}, v)
	case scalarBool:
		switch v {
		case "true", "True", "TRUE":
			return scalar{kind: kind, text: "true"}, true
		case "false", "False", "FALSE":
			return scalar{kind: kind, text: "false"}, true
		}
	case scalarInt:
		if i, ok := coreInt(v); ok {
			return scalar{kind: kind, text: i.String()}, true
		}
	case scalarFloat:
		if f, ok := coreFloat(v); ok {
			return scalar{kind: kind, text: strconv.FormatFloat(f, 'g', -1, 64)}, true
		}
	case scalarStr:
		return scalar{kind: kind, text: v}, true
	case scalarOther:
	}

	return scalar{}, false
}

var (
	decimalRe = regexp.MustCompile(`^[-+]?[0-9]+$`)
	octalRe   = regexp.MustCompile(`^0o[0-7]+$`)
	hexRe     = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	floatRe   = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)
	infRe     = regexp.MustCompile(`^[-+]?\.(inf|Inf|INF)$`)
	nanRe     = regexp.MustCompile(`^\.(nan|NaN|NAN)$`)
)

// coreInt は core schema の整数を読む。先頭の 0 は 8 進数ではなく 10 進数(014 は 14)。
func coreInt(v string) (*big.Int, bool) {
	base, digits := 10, v

	switch {
	case octalRe.MatchString(v):
		base, digits = 8, v[2:]
	case hexRe.MatchString(v):
		base, digits = 16, v[2:]
	case !decimalRe.MatchString(v):
		return nil, false
	}

	return new(big.Int).SetString(digits, base)
}

// coreFloat は core schema の浮動小数点数を読む。範囲を超える値は ±Inf。
func coreFloat(v string) (float64, bool) {
	switch {
	case infRe.MatchString(v):
		if v[0] == '-' {
			return math.Inf(-1), true
		}

		return math.Inf(1), true
	case nanRe.MatchString(v):
		return math.NaN(), true
	case floatRe.MatchString(v):
		f, err := strconv.ParseFloat(v, 64)

		return f, err == nil || errors.Is(err, strconv.ErrRange)
	}

	return 0, false
}

// unalias は alias なら参照先のノードを返す。参照先は alias ではないので 1 回で足りる。
func unalias(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}

	return n
}

// lookup はマッピング m のキー key の値を返す。なければ nil。
// 仕様のキーは、core schema で文字列になるスカラーのキーとだけ照合する(設計 1.3)。
func lookup(m *yaml.Node, key string) *yaml.Node {
	want := scalar{kind: scalarStr, text: key}

	for i := 0; i+1 < len(m.Content); i += 2 {
		k := unalias(m.Content[i])
		if k.Kind == yaml.ScalarNode && scalarOf(k) == want {
			return m.Content[i+1]
		}
	}

	return nil
}

// stringValue は、仕様が文字列と定めるフィールドの値を返す。欠落の形(§11.2 規則 1)、
// リスト、マッピングは ""。文字列でないスカラーは書かれた文字で、core schema の外の
// 明示的なタグがあれば前に付ける(D13)。
func stringValue(n *yaml.Node) string {
	n = unalias(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}

	switch s := scalarOf(n); s.kind {
	case scalarNull:
		return ""
	case scalarOther:
		return s.tag + " " + n.Value
	case scalarBool, scalarInt, scalarFloat, scalarStr:
	}

	return n.Value
}
