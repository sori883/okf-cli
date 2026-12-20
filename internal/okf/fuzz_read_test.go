package okf_test

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// fuzzReadNames は FuzzRead が 1 つだけ置くファイルの名前。which で選ぶ。
var fuzzReadNames = []string{
	"concept.md",
	"index.md",
	"log.md",
	"sub/index.md",
	"sub/log.md",
	"sub/concept.md",
	".hidden.md", // バンドルの一部ではない(§3.2 規則 4)
	"asset.txt",  // 資産。中身を読まない
}

var allCodes = []okf.Code{
	okf.CodeInvalidFrontmatter,
	okf.CodeDuplicateKey,
	okf.CodeReservedFrontmatter,
	okf.CodeLogDateFormat,
	okf.CodeLogDateOrder,
	okf.CodeNotAConcept,
	okf.CodeMissingRequiredKey,
	okf.CodeMalformedValue,
	okf.CodeUnknownValue,
}

// FuzzRead は、ファイルが 1 つだけのバンドルで、どんな内容でも Read がパニックせず、
// error を返さないことを確かめる(設計 5.3)。あわせて、診断がそのファイルを指し、
// 行がファイルの中にあり、決まった順に並び、Conformant が違反の有無と合うことを確かめる。
func FuzzRead(f *testing.F) {
	seeds := []string{
		"",
		"---\n",
		"---\n---\n",
		"---\ntype: Metric\n---\n",
		"---\r\ntype: Metric\r\n---\r\n",
		"\uFEFF---\ntype: Metric\n---\n",
		"---\ntype: [unclosed\n---\n",
		"---\ntype: Metric\n",
		"---\n- a\n---\n",
		"---\nnull\n---\n",
		"---\ntype: Metric\ntitle: \xff\n---\n",
		"---\ntype: Metric\ntitle: A\ntitle: B\n---\n",
		"---\ntype: Metric\n--- \ntitle: A\n---\n",
		"---\ntype: Metric\n...\ntitle: A\n---\n",
		"---\ntype: *missing\n---\n",
		"---\na: &x [*x]\n---\n",                  // 自分自身を含む alias
		"---\na: &x {k: *x}\ntype: Metric\n---\n", // 自分自身を含むマッピング
		"---\n? [a, b]\n: 1\n? [a, b]\n: 2\n---\n",
		"---\n014: a\n14: b\n---\n",
		"---\ntype: !custom x\ntags: !!str 5\n---\n",
		"# Log\n\n## 2026-05-15\n\n## 2026-05-22\n\n## 2026/05/01\n\n## 2026-02-30\n",
		"# Log\n\n2026/05/22\n---\n\n- ## 2026/05/22\n\n> ## 2026/05/22\n",
		"---\rtype: Metric\r---\r",
		"\x00\x01\x02",
	}
	for _, s := range seeds {
		for which := range fuzzReadNames {
			f.Add(uint8(which), []byte(s))
		}
	}

	f.Fuzz(func(t *testing.T, which uint8, content []byte) {
		name := fuzzReadNames[int(which)%len(fuzzReadNames)]
		root := t.TempDir()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}

		b, err := okf.Read(root)
		if err != nil {
			t.Fatalf("Read(%s = %q): %v", name, content, err)
		}
		if b == nil {
			t.Fatalf("Read(%s = %q) returned a nil bundle without an error", name, content)
		}

		notBundleMarkdown := path.Base(name)[0] == '.' || path.Ext(name) != ".md"
		if notBundleMarkdown && len(b.Diagnostics) != 0 {
			t.Errorf("%s is not a markdown file of the bundle, but has diagnostics:%s", name, formatDiags(b.Diagnostics))
		}
		lines := bytes.Count(content, []byte("\n")) + 1
		violation := false
		for _, d := range b.Diagnostics {
			if d.Path != name {
				t.Errorf("diagnostic path %q, want %q (the only file)", d.Path, name)
			}
			if d.Line < 0 || d.Line > lines {
				t.Errorf("diagnostic line %d is outside the file (%d lines): %+v", d.Line, lines, d)
			}
			if !slices.Contains(allCodes, d.Code) {
				t.Errorf("unknown diagnostic code %q", d.Code)
			}
			switch d.Code.Severity() {
			case okf.Violation:
				violation = true
			case okf.Warning:
			default:
				t.Errorf("code %q has severity %q", d.Code, d.Code.Severity())
			}
		}
		if b.Conformant() == violation {
			t.Errorf("Conformant() = %t with diagnostics:%s", b.Conformant(), formatDiags(b.Diagnostics))
		}
		if !slices.IsSortedFunc(b.Diagnostics, compareDiagnostics) {
			t.Errorf("Diagnostics are not sorted:%s", formatDiags(b.Diagnostics))
		}
	})
}
