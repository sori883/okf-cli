package okf_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// 値が占める範囲の決め方(D49)。期待の出力は「変えるのは値のバイト列だけ」から手で導いた。
// 末尾の改行を残すブロックスカラー(|+、>+)では、後ろの空行も値のバイト列。
// タグは値の一部なので、後ろの区切りの空白 1 つと一緒に消える(TestSetFieldKeepsCommentAfterTag が固定している)。
// その後ろに続く空白は値の外なので残る。

var valueSpanCases = []setFieldCase{
	{
		name: "keep-chomped literal with a trailing blank line", key: "status", value: "x",
		src:  "---\ntype: Reference\nstatus: |+\n  stable\n\n---\n" + setBody,
		want: "---\ntype: Reference\nstatus: \"x\"\n---\n" + setBody,
	},
	{
		name: "keep-chomped literal before another key", key: "status", value: "x",
		src:  "---\ntype: Reference\nstatus: |+\n  stable\n\n\ntitle: T\n---\n",
		want: "---\ntype: Reference\nstatus: \"x\"\ntitle: T\n---\n",
	},
	{
		name: "keep-chomped folded with a trailing blank line", key: "status", value: "x",
		src:  "---\ntype: Reference\nstatus: >+\n  stable\n\n---\n",
		want: "---\ntype: Reference\nstatus: \"x\"\n---\n",
	},
	{
		name: "keep-chomped literal, CRLF", key: "status", value: "x",
		src:  "---\r\ntype: Reference\r\nstatus: |+\r\n  stable\r\n\r\n---\r\n",
		want: "---\r\ntype: Reference\r\nstatus: \"x\"\r\n---\r\n",
	},
	{
		// 末尾の改行を残さない形では、後ろの空行は値の外。動かさない。
		name: "clipped literal keeps the blank line after it", key: "status", value: "x",
		src:  "---\ntype: Reference\nstatus: |\n  stable\n\ntitle: T\n---\n",
		want: "---\ntype: Reference\nstatus: \"x\"\n\ntitle: T\n---\n",
	},
	{
		name: "spaces between a tag and its comment", key: "status", value: "x",
		src:  "---\ntype: Reference\nstatus: !!str   # old state\n  stable\n---\n",
		want: "---\ntype: Reference\nstatus:   # old state\n  \"x\"\n---\n",
	},
	{
		name: "a tab between a tag and its comment", key: "status", value: "x",
		src:  "---\ntype: Reference\nstatus: !!str \t# old state\n  stable\n---\n",
		want: "---\ntype: Reference\nstatus: \t# old state\n  \"x\"\n---\n",
	},
}

func TestSetFieldValueSpan(t *testing.T) {
	t.Parallel()

	for _, c := range valueSpanCases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got, err := okf.SetField([]byte(c.src), c.key, c.value)
			if err != nil {
				t.Fatalf("SetField: %v", err)
			}

			if string(got) != c.want {
				t.Errorf("SetField:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// Deprecate は SetField を通すので、同じ形を同じように書き換える。
func TestDeprecateValueSpan(t *testing.T) {
	t.Parallel()

	src := "---\ntype: Reference\nstatus: |+\n  stable\n\n---\n"
	want := "---\ntype: Reference\nstatus: \"deprecated\"\n---\n"

	got, err := okf.Deprecate([]byte(src), "")
	if err != nil {
		t.Fatalf("Deprecate: %v", err)
	}

	if string(got) != want {
		t.Errorf("Deprecate:\n got %q\nwant %q", got, want)
	}
}

// 値の終わりを決められないときの文は、キーに : がないとは言わない(: は書いてある)。
func TestSetFieldRefusalNamesTheRealObstacle(t *testing.T) {
	t.Parallel()

	// : のないキー(? key だけ)には、: がないと言う。
	_, err := okf.SetField([]byte("---\ntype: Reference\n? status\n---\n"), "status", "x")
	if !errors.Is(err, okf.ErrNotEditable) || !strings.Contains(err.Error(), `without ":"`) {
		t.Errorf("key without a colon: got %v", err)
	}
}
