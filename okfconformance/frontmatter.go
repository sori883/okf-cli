package okfconformance

import (
	"bytes"
	"errors"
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
