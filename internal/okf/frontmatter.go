package okf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// parseFrontmatter は p の frontmatter(区切りの行を除いた中身 fm)を、1 つの YAML の
// マッピングとして読む(§4、§11.1 規則 1)。読めなければ nil と違反を返す。
// 空の frontmatter は空のマッピング(D09)。重複キーのあるマッピングは、どちらの値を
// 読むか決められないので nil にする(D10)。
func parseFrontmatter(p string, fm []byte) (*yaml.Node, []Diagnostic) {
	invalid := func(msg string) []Diagnostic {
		return []Diagnostic{{Path: p, Line: 1, Code: CodeInvalidFrontmatter, Message: msg}}
	}

	if !utf8.Valid(fm) {
		return nil, invalid("frontmatter is not valid UTF-8")
	}

	dec := yaml.NewDecoder(bytes.NewReader(fm))

	var doc yaml.Node

	switch err := dec.Decode(&doc); {
	case errors.Is(err, io.EOF):
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	case err != nil:
		return nil, invalid("frontmatter is not valid YAML: " + err.Error())
	}

	var next yaml.Node

	switch err := dec.Decode(&next); {
	case err == nil:
		return nil, invalid("frontmatter has more than one YAML document")
	case !errors.Is(err, io.EOF):
		return nil, invalid("frontmatter is not valid YAML: " + err.Error())
	}

	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil, invalid("frontmatter is not a YAML mapping")
	}

	if dups := duplicateKeys(m); len(dups) > 0 {
		lines := newLineMap(fm)
		ds := make([]Diagnostic, len(dups))

		for i, k := range dups {
			ds[i] = Diagnostic{
				Path:    p,
				Line:    lines.fileLine(k.Line),
				Code:    CodeDuplicateKey,
				Message: fmt.Sprintf("duplicate key %q", unalias(k).Value),
			}
		}

		return nil, ds
	}

	return m, nil
}

// duplicateKeys は、どの階層のマッピングでも、core schema で同じ値になるスカラーのキーの
// 2 つ目以降を返す(D10)。複合キーは比べない。
//
// Content だけをたどり、alias の参照先(Alias)はたどらない。参照先は定義した場所で調べるので
// 見落としはなく、自分自身を含む alias(a: &x [*x])でも止まる。
func duplicateKeys(n *yaml.Node) []*yaml.Node {
	var dups []*yaml.Node

	if n.Kind == yaml.MappingNode {
		seen := map[scalar]bool{}

		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if v := unalias(k); v.Kind == yaml.ScalarNode {
				s := scalarOf(v)
				if seen[s] {
					dups = append(dups, k)
				}

				seen[s] = true
			}
		}
	}

	for _, c := range n.Content {
		dups = append(dups, duplicateKeys(c)...)
	}

	return dups
}

// lineMap は frontmatter の YAML の行(yaml.v3 の Node.Line)ごとに、その行が始まるファイルの行を持つ。
// YAML は CR だけも行末とするが、ファイルの行末は LF と CRLF だけ(D05)。
type lineMap []int

// yamlBreaks は yaml.v3 が行末として数えるバイト列。CRLF を CR より先に置く。
// NEL、LS、PS は YAML 1.2 では行末ではないが、yaml.v3 は YAML 1.1 の流儀で数えるので、
// Node.Line に合わせて入れる。
var yamlBreaks = [][]byte{[]byte("\r\n"), []byte("\r"), []byte("\n"), []byte("\u0085"), []byte("\u2028"), []byte("\u2029")}

func newLineMap(fm []byte) lineMap {
	// YAML の 1 行目は、ファイルの 2 行目(開きの --- の次)。
	line := 2
	lines := lineMap{line}

	for i := 0; i < len(fm); {
		j := slices.IndexFunc(yamlBreaks, func(br []byte) bool { return bytes.HasPrefix(fm[i:], br) })
		if j < 0 {
			i++

			continue
		}

		br := yamlBreaks[j]
		line += countLines(br)
		lines = append(lines, line)
		i += len(br)
	}

	return lines
}

// fileLine は YAML の行 yamlLine(1 始まり)のファイルの行を返す。
func (m lineMap) fileLine(yamlLine int) int {
	return m[min(max(yamlLine, 1), len(m))-1]
}

// countLines は b の中の行末(LF)を数える。
func countLines(b []byte) int {
	return bytes.Count(b, []byte("\n"))
}
