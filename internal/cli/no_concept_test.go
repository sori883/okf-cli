package cli_test

import (
	"strings"
	"testing"
)

// 概念でない ID を渡したときの標準エラー(決定 D73)。set、verify、revise、show は同じ文を出す。
// 文の全体は固定しない。"okf: <id>: no such concept: " の後ろに理由が続くことと、4 つのコマンドの文が
// 同じことを確かめる。理由ごとの中身は internal/okf のテストが確かめる。

// notConceptFiles は、概念でない .md を理由ごとに持つバンドル。
var notConceptFiles = map[string]string{
	"index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md)\n",
	"metrics/revenue.md": "---\ntype: \"Metric\"\ngenerated: { by: \"human:alice\", at: \"2026-09-01T00:00:00Z\" }\ntitle: \"Revenue\"\n---\n",
	"metrics/yaml.md":    "---\ntype: Metric\ntitle: [unclosed\n---\n",
	"metrics/bom.md":     "\uFEFF---\ntype: Metric\n---\n",
	"metrics/open.md":    "---\ntype: Metric\ntitle: Open\n",
	"metrics/none.md":    "# Just text\n",
	"metrics/notype.md":  "---\ntitle: No type\n---\n",
}

// conceptCommands は、ID で概念を探す 4 つのコマンドの引数。
func conceptCommands(id string) map[string][]string {
	return map[string][]string{
		"set":    {"set", id, "title", "New"},
		"verify": {"verify", id, "--by", "human:bob"},
		"revise": {"revise", id, "--by", "human:alice"},
		"show":   {"show", id},
	}
}

// noConceptLines は commands を流し、どれも終了コード 2、空の標準出力、"okf: " で始まる 1 行の標準エラーで、
// 木を変えないことを確かめて、コマンドごとの標準エラーを返す。
func noConceptLines(t *testing.T, commands map[string][]string) map[string]string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, notConceptFiles)
	before := snapshot(t, root)

	lines := map[string]string{}
	for name, args := range commands {
		code, stdout, stderr := runOKFIn(t, root, args...)
		assertFailed(t, args, code, stdout, stderr, textNoConcept)
		lines[name] = stderr
	}
	assertSameTree(t, root, before)
	return lines
}

func TestNoConceptCommandsSayWhy(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"index", "metrics/index", "metrics/yaml", "metrics/bom", "metrics/open", "metrics/none", "metrics/notype"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			lines := noConceptLines(t, conceptCommands(id))
			want := lines["set"]
			prefix := "okf: " + id + ": no such concept: "
			if !strings.HasPrefix(want, prefix) || !strings.Contains(strings.TrimPrefix(want, prefix), id+".md") {
				t.Errorf("okf set: stderr = %q; want %q followed by a reason that names %s.md", want, prefix, id)
			}
			for name, line := range lines {
				if line != want {
					t.Errorf("okf %s: stderr = %q; want the same line as okf set, %q", name, line, want)
				}
			}
		})
	}
}

// <id>.md というファイルがなければ、4 つのコマンドの文は今のまま。
func TestNoConceptCommandsWithoutAFile(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"metrics/nope", "nope", "metrics"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			want := "okf: " + id + ": no such concept\n"
			for name, line := range noConceptLines(t, conceptCommands(id)) {
				if line != want {
					t.Errorf("okf %s: stderr = %q, want %q", name, line, want)
				}
			}
		})
	}
}

// .md を付けた ID には、set、verify、revise が付けない形を案内する。show の文はステップ 2 のケース
// show/unknown-id が固定しているので、ここでは確かめない。
func TestNoConceptCommandsSuggestTheIDWithoutTheSuffix(t *testing.T) {
	t.Parallel()
	const id = "metrics/revenue.md"
	commands := conceptCommands(id)
	delete(commands, "show")

	lines := noConceptLines(t, commands)
	want := lines["set"]
	prefix := "okf: " + id + ": no such concept: "
	if !strings.HasPrefix(want, prefix) || !strings.Contains(strings.ReplaceAll(strings.TrimPrefix(want, prefix), id, ""), "metrics/revenue") {
		t.Errorf("okf set: stderr = %q; want %q followed by a hint that gives metrics/revenue", want, prefix)
	}
	for name, line := range lines {
		if line != want {
			t.Errorf("okf %s: stderr = %q; want the same line as okf set, %q", name, line, want)
		}
	}
}
