package okf_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/sori883/okf-cli/internal/okf"
)

// Deprecate のファズ(v0.2 の設計「どんな入力でも、壊れた frontmatter を書かない」)。
// frontmatter の読み方の道具は fuzz_setfield_test.go と fuzz_provenance_test.go のものを使う。

// deprecateSeeds は Deprecate のファズの種。Verify と Revise の種に足す。
var deprecateSeeds = []string{
	"---\ntype: \"Metric\"\ntitle: \"Margin (old)\"\n---\n",
	"---\ntype: Metric\nstatus: stable # was the main margin\nsuperseded_by: old.md # planned\n---\n\n# Body\n---\n",
	"---\r\ntype: Metric\r\nstatus: draft\r\n---\r\n",
	"---\n  type: Metric\n  status: \"stable\"\n---\n",
	"---\ntype: Metric\nstatus: deprecated\nsuperseded_by: /metrics/margin.md\n---\n",
	"---\ntype: Metric\nstatus: 'deprecated'\n...\n---\n",
	"---\ntype: Metric\nstatus: [stable]\nsuperseded_by: {path: a.md}\n---\n",
	"---\ntype: Metric\nstatus: &s stable\nx-copy: *s\n---\n",
	"---\ntype: Metric\nx: &p /a.md\nsuperseded_by: *p\nstatus:\n---\n",
	"---\ntype: Metric\nx: &d deprecated\nstatus: *d\ny: &p /metrics/margin.md\nsuperseded_by: *p\n---\n",
	"---\ntype: Metric\nstatus: |\n  stable\n\n# about\nsuperseded_by: >-\n  a.md\ntitle: T\n---\n",
	"---\n{type: Metric, status: stable}\n---\n",
	"---\ntype: Metric\nstatus: a\nstatus: b\n---\n",
	"---\n\"status\": ~\n'superseded_by': \"\"\n---\n",
}

// deprecateSeedPaths は種のパスの値。空(置き換え先なし)、ルートからのパス、相対パス、URI 参照でない値。
var deprecateSeedPaths = []string{"", "/metrics/margin.md", "/metrics/gross%20margin.md", "margin.md", "/指標/売上.md", "a b.md", "100%.md", "/a\nb.md"}

// FuzzDeprecate は Deprecate の不変条件を確かめる(D68、D69)。断るときは番兵の error だけを返し、結果を
// 返さない。成功したら、出力の frontmatter が 1 つのマッピングとして読め、本文が変わらず、status と
// superseded_by のほかのトップレベルのキーと値と並びが変わらず(generated と verified を含む)、status が
// 文字列 deprecated で、パスを渡したら superseded_by がその文字列、渡さなければ superseded_by が前と同じ。
// 足すキーは最後に status、superseded_by の順。今の値が同じ文字列なら書き直さない(D47)。2 回かけても同じ。
func FuzzDeprecate(f *testing.F) {
	srcs := slices.Concat(provenanceSeeds, deprecateSeeds)
	for _, s := range srcs {
		for _, p := range deprecateSeedPaths {
			f.Add([]byte(s), p)
		}
	}

	f.Fuzz(func(t *testing.T, src []byte, path string) {
		if fuzzSkip(src, path, "") {
			t.Skip()
		}
		in := slices.Clone(src)
		out, err := okf.Deprecate(in, path)
		if !bytes.Equal(in, src) {
			t.Fatalf("Deprecate changed its input")
		}
		if err != nil {
			if !errors.Is(err, okf.ErrNoFrontmatter) && !errors.Is(err, okf.ErrNotEditable) && !errors.Is(err, okf.ErrInvalidValue) {
				t.Fatalf("Deprecate(%q, %q) error %v is none of ErrNoFrontmatter, ErrNotEditable, ErrInvalidValue", src, path, err)
			}
			if out != nil {
				t.Fatalf("returned %q with the error %v", out, err)
			}
			return
		}

		before, after := parseBeforeAndAfter(t, src, out)

		// 書くキーと値。パスがなければ superseded_by は書かない。
		written := []writtenField{{"status", "deprecated"}}
		if path != "" {
			written = append(written, writtenField{"superseded_by", path})
		}
		assertDeprecated(t, before, after, written, out)

		again, err := okf.Deprecate(out, path)
		if err != nil || !bytes.Equal(again, out) {
			t.Errorf("Deprecate a second time = %q, %v; want the first output %q", again, err, out)
		}
	})
}

// writtenField はトップレベルに書くキーと値。
type writtenField struct{ key, value string }

// assertDeprecated は、トップレベルで変わったのが written のキーの値だけで、ないキーは最後に written の順で
// 足したことを確かめる。書いた値は written の文字列で、今の値が同じ文字列なら前のノードのまま(D47)。
func assertDeprecated(t *testing.T, before, after *yaml.Node, written []writtenField, out []byte) {
	t.Helper()
	at := map[string]int{} // 書くキーの、after の Content での位置
	var added []writtenField
	for _, w := range written {
		switch idx := keyIndexes(before, w.key); len(idx) {
		case 0:
			added = append(added, w)
		case 1:
			at[w.key] = idx[0]
		default:
			t.Fatalf("succeeded with the key %q written %d times (D48):\n%s", w.key, len(idx), out)
		}
	}
	if len(after.Content) != len(before.Content)+2*len(added) {
		t.Fatalf("output has %d keys, want %d:\n%s", len(after.Content)/2, len(before.Content)/2+len(added), out)
	}
	for i, w := range added {
		at[w.key] = len(before.Content) + 2*i
	}

	for i := 0; i < len(before.Content); i += 2 {
		if !sameNode(before.Content[i], after.Content[i]) {
			t.Errorf("top-level key %q changed:\n%s", before.Content[i].Value, out)
		}
		if k, ok := stringValue(before.Content[i]); ok && slices.ContainsFunc(written, func(w writtenField) bool { return w.key == k }) {
			continue
		}
		if !sameNode(before.Content[i+1], after.Content[i+1]) {
			t.Errorf("the value of the top-level key %q changed:\n%s", before.Content[i].Value, out)
		}
	}

	for _, w := range written {
		i := at[w.key]
		if k, ok := stringValue(after.Content[i]); !ok || k != w.key {
			t.Errorf("output key = %q (string %t), want %q:\n%s", after.Content[i].Value, ok, w.key, out)
		}
		cur := after.Content[i+1]
		if got, ok := stringValue(unaliased(cur)); !ok || got != w.value {
			t.Errorf("%s = %q (string %t), want %q:\n%s", w.key, cur.Value, ok, w.value, out)
		}
		if i >= len(before.Content) {
			if cur.Style != yaml.DoubleQuotedStyle {
				t.Errorf("added %s is not a double-quoted scalar (D47):\n%s", w.key, out)
			}
			continue
		}
		old := before.Content[i+1]
		switch o := unaliased(old); {
		case old.Anchor != "":
			t.Errorf("succeeded on a value of %s with an anchor (D48):\n%s", w.key, out)
		case (o.Kind == yaml.SequenceNode || o.Kind == yaml.MappingNode) && len(o.Content) > 0:
			t.Errorf("succeeded on a value of %s that is a list or a mapping (D48):\n%s", w.key, out)
		}
		// alias の値は参照先の値で比べる(okf set と同じ)。
		if s, ok := stringValue(unaliased(old)); ok && s == w.value {
			if !sameNode(old, cur) {
				t.Errorf("Deprecate rewrote %s, which already is %q (D47):\n%s", w.key, w.value, out)
			}
		} else if cur.Style != yaml.DoubleQuotedStyle {
			t.Errorf("written %s is not a double-quoted scalar (D47):\n%s", w.key, out)
		}
	}
}

// unaliased は n が alias ならその参照先を返す。
func unaliased(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return n.Alias
	}
	return n
}
