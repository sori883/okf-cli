package okfconformance

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// このファイルは、層 D でプロデューサが書いた結果を検査するための補助。
// YAML の解釈は go.yaml.in/yaml/v3 に任せる(YAML パーサは自作しない)。

// lineContent は改行(LF または CRLF)を除いた行の中身を返す。
func lineContent(line []byte) string {
	s := strings.TrimSuffix(string(line), "\n")
	return strings.TrimSuffix(s, "\r")
}

// splitFrontmatter は §4 の区切りの規則で、ファイルの内容を frontmatter と本文に分ける。
// 行の区切りは LF と CRLF のどちらも受け入れる。
// ファイルが `---` の行で始まらなければ ok が false。閉じの行がなければ error。
func splitFrontmatter(src []byte) (fm []byte, body []byte, ok bool, err error) {
	lines := bytes.SplitAfter(src, []byte("\n"))
	if len(lines) == 0 || lineContent(lines[0]) != "---" {
		return nil, src, false, nil
	}
	offset := len(lines[0])
	for _, line := range lines[1:] {
		if lineContent(line) == "---" {
			return src[len(lines[0]):offset], src[offset+len(line):], true, nil
		}
		offset += len(line)
	}
	return nil, nil, true, errors.New("frontmatter を閉じる `---` の行がない")
}

// frontmatterLines は frontmatter の行(改行を除く)を返す。
func frontmatterLines(fm []byte) []string {
	var out []string
	for line := range bytes.Lines(fm) {
		out = append(out, lineContent(line))
	}
	return out
}

// parseMapping は frontmatter を YAML として読み、ただ 1 つのドキュメントで、
// そのトップレベルがマッピングであることを確かめて、そのノードを返す。
func parseMapping(fm []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(fm))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("frontmatter が YAML のマッピングではない")
	}
	var extra yaml.Node
	switch err := dec.Decode(&extra); {
	case errors.Is(err, io.EOF):
	case err != nil:
		return nil, err
	default:
		return nil, errors.New("frontmatter に 2 つ目の YAML ドキュメントがある")
	}
	return doc.Content[0], nil
}

// duplicateKeys は node の下のすべての階層で、重複したマッピングのキーを返す。
// go.yaml.in/yaml/v3 は yaml.Node に読むときには重複キーを誤りにしないので、自分で調べる。
func duplicateKeys(node *yaml.Node) []string {
	var dups []string
	var walk func(n *yaml.Node, path string)
	walk = func(n *yaml.Node, path string) {
		switch n.Kind {
		case yaml.DocumentNode, yaml.SequenceNode:
			for i, c := range n.Content {
				walk(c, fmt.Sprintf("%s[%d]", path, i))
			}
		case yaml.MappingNode:
			seen := map[string]bool{}
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := n.Content[i].Value
				if seen[k] {
					dups = append(dups, path+"."+k)
				}
				seen[k] = true
				walk(n.Content[i+1], path+"."+k)
			}
		}
	}
	walk(node, "")
	return dups
}

// mappingValue はマッピングのノードからキー key の値のノードを返す。
func mappingValue(m *yaml.Node, key string) (*yaml.Node, bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

// isQuoted はスカラーが引用符(シングルかダブル)で書かれているかを返す。
func isQuoted(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0
}

// sameValue は 2 つの YAML の値が同じかを返す。
// 表記の違い(引用符の種類、フロー形式とブロック形式)は無視し、
// スカラーは解決後の型(文字列かどうかなど)と値の文字列で比べる。マッピングのキーの順は問わない。
func sameValue(a, b *yaml.Node) bool {
	a, b = deref(a), deref(b)
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case yaml.ScalarNode:
		return a.Tag == b.Tag && a.Value == b.Value
	case yaml.SequenceNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := range a.Content {
			if !sameValue(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	case yaml.MappingNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := 0; i+1 < len(a.Content); i += 2 {
			bv, ok := mappingValue(b, a.Content[i].Value)
			if !ok || !sameValue(a.Content[i+1], bv) {
				return false
			}
		}
		return true
	}
	return false
}

func deref(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// unknownKeyPaths は existingConcept の中の、仕様が定義していないキーへの道筋。
// 各要素は (親の道筋, キー)。親の道筋の "[]" はリストのどれかの要素を表す。
var unknownKeyPaths = []struct {
	parent []string
	key    string
}{
	{nil, "x-acme-owner"},
	{nil, "undefined_key"},
	{nil, "x-acme-meta"},
	{[]string{"generated"}, "x-acme-run"},
	{[]string{"verified", "[]"}, "x-acme-ticket"},
	{[]string{"sources", "[]"}, "x-acme-confidence"},
	{[]string{"executor"}, "x-acme-timeout"},
}

// findUnknownKey は root から parent をたどった先のマッピングで key の値を探し、
// want と同じ値があれば true を返す。リストは、要素 1 つのマッピングとしても受け入れる(§5.2、§11.2)。
func findUnknownKey(root *yaml.Node, parent []string, key string, want *yaml.Node) bool {
	if len(parent) == 0 {
		v, ok := mappingValue(root, key)
		return ok && sameValue(v, want)
	}
	if parent[0] == "[]" {
		items := []*yaml.Node{root}
		if root.Kind == yaml.SequenceNode {
			items = root.Content
		}
		for _, it := range items {
			if findUnknownKey(it, parent[1:], key, want) {
				return true
			}
		}
		return false
	}
	next, ok := mappingValue(root, parent[0])
	return ok && findUnknownKey(deref(next), parent[1:], key, want)
}

// lookupUnknownKey は findUnknownKey と同じたどり方で、元のファイルでの値を返す。
func lookupUnknownKey(root *yaml.Node, parent []string, key string) (*yaml.Node, bool) {
	if len(parent) == 0 {
		return mappingValue(root, key)
	}
	if parent[0] == "[]" {
		items := []*yaml.Node{root}
		if root.Kind == yaml.SequenceNode {
			items = root.Content
		}
		for _, it := range items {
			if v, ok := lookupUnknownKey(it, parent[1:], key); ok {
				return v, true
			}
		}
		return nil, false
	}
	next, ok := mappingValue(root, parent[0])
	if !ok {
		return nil, false
	}
	return lookupUnknownKey(deref(next), parent[1:], key)
}
