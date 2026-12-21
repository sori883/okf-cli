package okf_test

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/sori883/okf-cli/internal/okf"
)

// splitFrontmatterBlock は data を frontmatter の中身(区切りの行を除く)と、閉じの行の後ろに分ける。
// 最初の行がちょうど --- で、次にちょうど --- の行があるときだけ ok(§4)。行末は LF と CRLF(D05)。
func splitFrontmatterBlock(data []byte) (fm, rest []byte, ok bool) {
	line, next, found := cutLine(data)
	if !found || string(line) != "---" {
		return nil, nil, false
	}
	start := next
	for pos := start; pos < len(data); {
		line, after, _ := cutLine(data[pos:])
		if string(line) == "---" {
			return data[start:pos], data[pos+after:], true
		}
		pos += after
	}
	return nil, nil, false
}

// cutLine は b の最初の行を、行末を除いて返す。next は次の行の始まり。found は行末があったか。
func cutLine(b []byte) (line []byte, next int, found bool) {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return b, len(b), false
	}
	return bytes.TrimSuffix(b[:i], []byte("\r")), i + 1, true
}

// parseMapping は frontmatter の中身 fm を 1 つの YAML のマッピングとして読む。空なら空のマッピング(D09)。
func parseMapping(fm []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(fm))
	var doc yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	} else if err != nil {
		return nil, err
	}
	var next yaml.Node
	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one document")
	}
	if len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil, errors.New("not a mapping")
	}
	return m, nil
}

// core schema(YAML 1.2.2 の 10.3)で文字列にならない、引用符なしのスカラーの形。
var (
	coreNull  = regexp.MustCompile(`^(~|null|Null|NULL|)$`)
	coreBool  = regexp.MustCompile(`^(true|True|TRUE|false|False|FALSE)$`)
	coreInt   = regexp.MustCompile(`^([-+]?[0-9]+|0o[0-7]+|0x[0-9a-fA-F]+)$`)
	coreFloat = regexp.MustCompile(`^([-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?|[-+]?\.(inf|Inf|INF)|\.(nan|NaN|NAN))$`)
)

// isString はスカラー n が設計 1.3 の規則で文字列かを返す。明示的なタグはタグで、タグのない
// 引用符付きのスカラーとブロックスカラーは文字列、タグのない引用符なしのスカラーは core schema で決める。
// yaml.v3 の YAML 1.1 の読み方(014、2026-06-30、0b1)には頼らない。alias はたどらない。
func isString(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	switch {
	case n.Style&yaml.TaggedStyle != 0:
		return n.ShortTag() == "!!str"
	case n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return true
	default:
		v := n.Value
		return !coreNull.MatchString(v) && !coreBool.MatchString(v) && !coreInt.MatchString(v) && !coreFloat.MatchString(v)
	}
}

// stringValue は n が文字列のスカラーならその値を返す。
func stringValue(n *yaml.Node) (string, bool) {
	if !isString(n) {
		return "", false
	}
	return n.Value, true
}

// keyIndexes は m のトップレベルのキーのうち、文字列 key と同じキーの位置(Content の偶数の添字)を返す。
func keyIndexes(m *yaml.Node, key string) []int {
	var idx []int
	for i := 0; i+1 < len(m.Content); i += 2 {
		if v, ok := stringValue(m.Content[i]); ok && v == key {
			idx = append(idx, i)
		}
	}
	return idx
}

// topLevelString は data の frontmatter のトップレベルのキー key の値が文字列なら、その値を返す。
func topLevelString(t *testing.T, data []byte, key string) (string, bool) {
	t.Helper()
	fm, _, ok := splitFrontmatterBlock(data)
	if !ok {
		t.Fatalf("no frontmatter block in %q", data)
	}
	m, err := parseMapping(fm)
	if err != nil {
		t.Fatalf("frontmatter of %q: %v", data, err)
	}
	idx := keyIndexes(m, key)
	if len(idx) != 1 {
		t.Fatalf("key %q occurs %d times in %q", key, len(idx), data)
	}
	return stringValue(m.Content[idx[0]+1])
}

// sameNode は a と b が同じ YAML の値か(位置とコメントは見ない)。alias は名前で比べる。
func sameNode(a, b *yaml.Node) bool {
	if a.Kind != b.Kind || a.Style != b.Style || a.Tag != b.Tag || a.Value != b.Value || a.Anchor != b.Anchor || len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !sameNode(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}

// structuredKeys は D48 で okf set が断る、構造を持つ家族のキー。
var structuredKeys = []string{"generated", "verified", "sources", "parameters", "executor", "attester", "usage_window"}

// nonSpecificTag は非特定のタグ(! の後に空白、<、終わり)。
var nonSpecificTag = regexp.MustCompile(`!(\s|<|$)`)

// fuzzSkip は、yaml.v3 の既知の限界(%YAML の指示、キーの ! タグ、NEL・LS・PS を行末とする)に
// 結果が左右される入力と、YAML の暗黙のキーの長さの上限を超えるキーを飛ばす。どちらにも固定しない。
// UTF-8 でないキーと値は、YAML の文字列として書けないので飛ばす。
func fuzzSkip(src []byte, key, value string) bool {
	all := string(src) + key + value
	return !utf8.ValidString(key) || !utf8.ValidString(value) || len(key) > 128 ||
		strings.ContainsAny(all, "\u0085\u2028\u2029") ||
		bytes.Contains(src, []byte("\n%")) ||
		nonSpecificTag.Match(src)
}

// FuzzSetField は SetField の不変条件を確かめる(設計 5.3)。断るときは番兵の error だけを返す
// (設計 2.2。SetField は I/O をしない)。成功したら、出力の frontmatter が 1 つのマッピングとして読め、
// そのキーの値が渡した文字列で、ほかのトップレベルのキーと値と並びが変わらず、本文も変わらず、
// 2 回かけても同じ。D48 で断るべき入力で成功しないこと。
func FuzzSetField(f *testing.F) {
	srcs := []string{
		"",
		"---\n---\n",
		"---\ntype: Reference\n---\n",
		"---\ntype: Reference\ntitle: Old # c\n---\n\n# Body\n",
		"---\r\ntype: Reference\r\ntitle: Old\r\n---\r\n",
		"---\n  type: Reference\n  title: T\n---\n",
		"---\ntype: Reference\n...\n---\n",
		"---\ntype: Reference\ndescription: |\n  a\n\n  b\n\n# c\ntitle: T\n---\n",
		"---\ntype: Reference\ntitle: \"first\n  second\"\n---\n",
		"---\ntype: Reference\n\"title\": Old\n!!str x-acme-owner: o\n1: one\n\"1\": str\n? [a, b]\n: complex\n---\n",
		"---\ntype: Reference\nx-a: &a shared\nx-b: *a\ntags: [a, b]\nx-m:\n  title: inner\n---\n",
		"---\ntype: Reference\ntitle: &t Old\n---\n",
		"---\ntype: Reference\ntitle: A\ntitle: B\n---\n",
		"---\n{type: Reference}\n---\n",
		"---\ntype: [unclosed\n---\n",
		"---\ntype: Reference\nx: 014\n2026-06-30: date key\n0b1: bin\n---\n",
		"---\ntype: Reference\ngenerated: { by: \"human:a\", at: \"2026-06-20T14:00:00Z\" }\nstale_after: \"2026-12-31\"\n---\n",
		"\uFEFF---\ntype: Reference\n---\n",
	}
	keys := []string{"title", "description", "type", "stale_after", "resource", "x-acme-owner", "1", "true", "2026-06-30", "my key", "generated", ""}
	values := []string{"New", "", "line one\nline two", "a: b # c [d] {e} 'f' \"g\"", `back\slash`, "0.3", "売上", "\t\r\x01", "2026-12-31", "soon"}
	for i, s := range srcs {
		f.Add([]byte(s), keys[i%len(keys)], values[i%len(values)])
	}
	for _, k := range keys {
		for _, v := range values {
			f.Add([]byte(srcs[3]), k, v)
		}
	}

	f.Fuzz(func(t *testing.T, src []byte, key, value string) {
		if fuzzSkip(src, key, value) {
			t.Skip()
		}
		in := slices.Clone(src)
		out, err := okf.SetField(in, key, value)
		if !bytes.Equal(in, src) {
			t.Fatalf("SetField changed its input")
		}
		if err != nil {
			if !errors.Is(err, okf.ErrNoFrontmatter) && !errors.Is(err, okf.ErrNotEditable) && !errors.Is(err, okf.ErrInvalidValue) {
				t.Fatalf("SetField(%q, %q, %q) error %v is none of ErrNoFrontmatter, ErrNotEditable, ErrInvalidValue", src, key, value, err)
			}
			return
		}

		fmBefore, restBefore, ok := splitFrontmatterBlock(src)
		if !ok {
			t.Fatalf("SetField(%q) succeeded on an input without a frontmatter block", src)
		}
		fmAfter, restAfter, ok := splitFrontmatterBlock(out)
		if !ok {
			t.Fatalf("output %q has no frontmatter block", out)
		}
		if !bytes.Equal(restBefore, restAfter) {
			t.Errorf("body changed: %q -> %q", restBefore, restAfter)
		}
		before, err := parseMapping(fmBefore)
		if err != nil {
			t.Fatalf("SetField(%q) succeeded, but the input frontmatter is not one mapping (D48): %v", src, err)
		}
		after, err := parseMapping(fmAfter)
		if err != nil {
			t.Fatalf("output frontmatter %q is not one mapping: %v", fmAfter, err)
		}
		// alias のキー(*k: v)が key と同じキーかは決めないので、固定しない。
		for i := 0; i < len(before.Content); i += 2 {
			if before.Content[i].Kind == yaml.AliasNode {
				t.Skip("alias key")
			}
		}

		// D48 で断るべき入力。
		switch {
		case before.Style&yaml.FlowStyle != 0:
			t.Errorf("SetField(%q) succeeded on a flow mapping (D48)", src)
		case slices.Contains(structuredKeys, key):
			t.Errorf("SetField succeeded on the structured key %q (D48)", key)
		case key == "type" && value == "":
			t.Errorf("SetField succeeded with an empty type (D48)")
		}
		if _, perr := okf.ParseTimestamp(value); key == "stale_after" && value != "" && perr != nil {
			t.Errorf("SetField succeeded with the unparseable stale_after %q (D48)", value)
		}
		idx := keyIndexes(before, key)
		if len(idx) > 1 {
			t.Errorf("SetField(%q) succeeded with the key %q written %d times (D48)", src, key, len(idx))
		}
		if len(idx) == 1 {
			v := before.Content[idx[0]+1]
			if v.Anchor != "" {
				t.Errorf("SetField(%q) succeeded on a value with an anchor (D48)", src)
			}
			if (v.Kind == yaml.SequenceNode || v.Kind == yaml.MappingNode) && len(v.Content) > 0 {
				t.Errorf("SetField(%q) succeeded on a value that is a list or a mapping (D48)", src)
			}
			// D47: 今の値が同じ文字列なら変えない。
			if cur, ok := stringValue(v); ok && cur == value && !bytes.Equal(out, src) {
				t.Errorf("SetField(%q, %q) rewrote a value that already is that string:\n%s", key, value, out)
			}
		}

		// 変わるのは、そのキーの値だけ(既存のキー)か、最後に足した 1 つの組だけ(新しいキー)。
		at := len(before.Content)
		wantLen := len(before.Content) + 2
		if len(idx) == 1 {
			at, wantLen = idx[0], len(before.Content)
		}
		if len(after.Content) != wantLen {
			t.Fatalf("output has %d keys, want %d:\n%s", len(after.Content)/2, wantLen/2, out)
		}
		for i := 0; i < len(before.Content); i += 2 {
			if i == at {
				continue
			}
			if !sameNode(before.Content[i], after.Content[i]) || !sameNode(before.Content[i+1], after.Content[i+1]) {
				t.Errorf("top-level key %q or its value changed:\n%s", before.Content[i].Value, out)
			}
		}
		if at < len(before.Content) && !sameNode(before.Content[at], after.Content[at]) {
			t.Errorf("the key itself changed: %q -> %q", before.Content[at].Value, after.Content[at].Value)
		}
		if k, ok := stringValue(after.Content[at]); !ok || k != key {
			t.Errorf("output key = %q (string %t), want %q", after.Content[at].Value, ok, key)
		}
		got, ok := stringValue(after.Content[at+1])
		if !ok || got != value {
			t.Errorf("output value of %q = %q (string %t), want %q:\n%s", key, after.Content[at+1].Value, ok, value, out)
		}
		// D47: 書いた値は二重引用符のスカラー。今の値が同じ文字列で書かなかったときだけ、元の書き方が残る。
		if !bytes.Equal(out, src) && after.Content[at+1].Style != yaml.DoubleQuotedStyle {
			t.Errorf("written value of %q is not a double-quoted scalar:\n%s", key, out)
		}

		again, err := okf.SetField(out, key, value)
		if err != nil || !bytes.Equal(again, out) {
			t.Errorf("SetField a second time = %q, %v; want the first output %q", again, err, out)
		}
	})
}
