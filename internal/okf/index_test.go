package okf_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// D54、設計 3.12 の index.md の形。期待の中身は 3.12 の規則から手で導いた。

// conceptMD は type と、空でなければ title と description を持つ概念のファイル。
func conceptMD(typ, title, description string) string {
	s := "---\ntype: " + typ + "\n"
	if title != "" {
		s += "title: " + title + "\n"
	}
	if description != "" {
		s += "description: " + description + "\n"
	}
	return s + "---\n"
}

// indexCase は WriteIndexes を 1 回流し、書いたパスと結果の木を確かめる。2 回目は何も書かない。
// DiffIndexes は木を変えず、WriteIndexes が書くパスと同じものを返す。
func indexCase(t *testing.T, files, changes map[string]string) {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, files)
	before := snapshotTree(t, root)
	want := withFiles(before, changes)
	var wantPaths []string
	for p, body := range changes {
		if old, ok := before[p]; !ok || old != body {
			wantPaths = append(wantPaths, p)
		}
	}
	slices.Sort(wantPaths)

	diff, err := okf.DiffIndexes(root)
	if err != nil {
		t.Fatalf("DiffIndexes: %v", err)
	}
	if !slices.Equal(diff, wantPaths) {
		t.Errorf("DiffIndexes = %q, want %q", diff, wantPaths)
	}
	assertTree(t, root, before)

	written, err := okf.WriteIndexes(root)
	if err != nil {
		t.Fatalf("WriteIndexes: %v", err)
	}
	if !slices.Equal(written, wantPaths) {
		t.Errorf("WriteIndexes = %q, want %q", written, wantPaths)
	}
	assertTree(t, root, want)

	written, err = okf.WriteIndexes(root)
	if err != nil || len(written) != 0 {
		t.Errorf("WriteIndexes a second time = %q, %v; want nothing", written, err)
	}
	if diff, err := okf.DiffIndexes(root); err != nil || len(diff) != 0 {
		t.Errorf("DiffIndexes after WriteIndexes = %q, %v; want nothing", diff, err)
	}
	assertTree(t, root, want)
}

// 節は type ごとで type の昇順、エントリは ID の昇順(a は a-b より前。ファイル名の順なら逆)。
// 対象の子ディレクトリは最後の # Directories の節。節の間は空行 1 つ(§8 の例)。
// description がなければ " - " 以降を書かない。title がなければファイル名から .md を除いたもの(D58)。
func TestWriteIndexesSectionsAndOrder(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"index.md":           rootIndex,
		"guide.md":           conceptMD("Guide", "Overview", "Start here."),
		"log.md":             "# Log\n\n## 2026-09-01\n\n* Started.\n",
		"README.md":          "# Readme\n",
		"metrics/revenue.md": conceptMD("Metric", "Revenue", "Recognized revenue."),
		"metrics/a.md":       conceptMD("Metric", "", ""),
		"metrics/a-b.md":     conceptMD("Metric", "", ""),
		"metrics/cost.md":    conceptMD("Dimension", "Cost center", ""),
		"metrics/README.md":  "# Notes\n",
		"metrics/chart.png":  "png",
		"tables/orders.md":   conceptMD("Table", "", "One row per order."),
	}
	indexCase(t, files, map[string]string{
		"index.md": "---\nokf_version: \"0.3\"\n---\n\n" +
			"# Guide\n\n* [Overview](guide.md) - Start here.\n\n" +
			"# Directories\n\n* [metrics](metrics/)\n* [tables](tables/)\n",
		"metrics/index.md": "# Dimension\n\n* [Cost center](cost.md)\n\n" +
			"# Metric\n\n* [a](a.md)\n* [a-b](a-b.md)\n* [Revenue](revenue.md) - Recognized revenue.\n",
		"tables/index.md": "# Table\n\n* [orders](orders.md) - One row per order.\n",
	})
}

// 表示名、description、節の見出しは、改行を空白にし、\ ` * _ [ ] < > & # の前にバックスラッシュを置く。
// ほかの文字((、)、'、! など)はそのまま。空の title と description は、ないのと同じ(§11.2 規則 1)。
func TestWriteIndexesEscapesText(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"index.md": rootIndex,
		"esc/x.md": "---\ntype: \"Kind <1> & #2\"\n" +
			"title: 'R&D <x> [y] *z* _w_ #1 \\v `c` (p) ''q'' !'\n" +
			"description: \"line one\\nline_two\"\n---\n",
		"esc/a_b.md":   "---\ntype: \"Kind <1> & #2\"\n---\n",
		"esc/empty.md": "---\ntype: \"Kind <1> & #2\"\ntitle: \"\"\ndescription: \"\"\n---\n",
		"esc/null.md":  "---\ntype: \"Kind <1> & #2\"\ntitle: ~\ndescription: null\n---\n",
		"esc/two.md":   "---\ntype: \"Two\\nlines\"\ntitle: \"first\\nsecond\"\n---\n",
	}
	indexCase(t, files, map[string]string{
		"index.md": "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [esc](esc/)\n",
		"esc/index.md": "# Kind \\<1\\> \\& \\#2\n\n" +
			"* [a\\_b](a_b.md)\n" +
			"* [empty](empty.md)\n" +
			"* [null](null.md)\n" +
			"* [R\\&D \\<x\\> \\[y\\] \\*z\\* \\_w\\_ \\#1 \\\\v \\`c\\` (p) 'q' !](x.md) - line one line\\_two\n\n" +
			"# Two lines\n\n" +
			"* [first second](two.md)\n",
	})
}

// 相対 URL は、パスの要素ごとに unreserved の文字、!$'*+,;=@、ASCII でない文字を残し、ほかを
// percent-encoding する。16 進は大文字(RFC 3986 2.1)。ディレクトリのエントリも同じ。
func TestWriteIndexesEncodesURLs(t *testing.T) {
	t.Parallel()
	ref := conceptMD("Reference", "", "")
	files := map[string]string{
		"index.md":                     rootIndex,
		"enc/my file.md":               ref,
		"enc/a#b.md":                   ref,
		"enc/100%.md":                  ref,
		"enc/r&d.md":                   ref,
		"enc/f(x).md":                  ref,
		"enc/[draft].md":               ref,
		"enc/a+b@c'd!e$f,g;h=i~j-k.md": ref,
		"enc/売上.md":                    ref,
		"my dir/x.md":                  ref,
	}
	indexCase(t, files, map[string]string{
		"index.md": "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [enc](enc/)\n* [my dir](my%20dir/)\n",
		"enc/index.md": "# Reference\n\n" +
			"* [100%](100%25.md)\n" +
			"* [\\[draft\\]](%5Bdraft%5D.md)\n" +
			"* [a\\#b](a%23b.md)\n" +
			"* [a+b@c'd!e$f,g;h=i~j-k](a+b@c'd!e$f,g;h=i~j-k.md)\n" +
			"* [f(x)](f%28x%29.md)\n" +
			"* [my file](my%20file.md)\n" +
			"* [r\\&d](r%26d.md)\n" +
			"* [売上](売上.md)\n",
		"my dir/index.md": "# Reference\n\n* [x](x.md)\n",
	})
}

// 対象はルートと、その下(深さを問わない)に概念を持つディレクトリ。概念が孫にしかない
// ディレクトリも # Directories だけの index.md を持つ。概念のないディレクトリの index.md には触らず、
// なければ作らない。. で始まるディレクトリはバンドルの一部ではない(§3.2)。
func TestWriteIndexesTargets(t *testing.T) {
	t.Parallel()
	ref := conceptMD("Reference", "", "")
	files := map[string]string{
		"index.md":               rootIndex,
		"deep/a/leaf.md":         ref,
		"deep/notes.txt":         "notes\n",
		"references/index.md":    "# Hand written\n\n* [Runbook](runbook.txt)\n",
		"references/runbook.txt": "run\n",
		"notes/readme.md":        "# Not a concept\n",
		"assets/logo.svg":        "<svg/>\n",
		".drafts/x.md":           ref,
		"deep/.hidden/y.md":      ref,
	}
	indexCase(t, files, map[string]string{
		"index.md":        "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [deep](deep/)\n",
		"deep/index.md":   "# Directories\n\n* [a](a/)\n",
		"deep/a/index.md": "# Reference\n\n* [leaf](leaf.md)\n",
	})
}

// 手で書いたサブディレクトリの index.md も上書きする(D54。frontmatter があっても)。
func TestWriteIndexesOverwritesSubdirectoryIndexes(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"index.md":           rootIndex + "\n* [metrics](metrics/)\n",
		"metrics/index.md":   "---\ntitle: Hand made\n---\n# Metrics\n\n* [Old](old.md) - gone\n",
		"metrics/revenue.md": conceptMD("Metric", "Revenue", ""),
	}
	indexCase(t, files, map[string]string{
		"metrics/index.md": "# Metric\n\n* [Revenue](revenue.md)\n",
	})
}

// ルートの frontmatter のブロックは区切りの行も含めてバイト列のまま残し(§8.1 の MUST)、後に空行を 1 つ置く。
// 本文の改行は LF。okf_version のないブロックマッピングには、SetField と同じ方法で 1 行だけ足す。
// 足せない形(フロー形式のマッピング)はそのまま残す。ブロックがなければ作る。
func TestWriteIndexesRootFrontmatter(t *testing.T) {
	t.Parallel()
	const body = "\n# Directories\n\n* [metrics](metrics/)\n"
	tests := []struct {
		name  string
		index *string
		want  string
	}{
		{
			name:  "kept with comments",
			index: new("---\n# bundle metadata\nokf_version: \"0.3\"   # pinned\ntitle: Acme\nx-acme-owner: finance\n---\n# Old\n"),
			want:  "---\n# bundle metadata\nokf_version: \"0.3\"   # pinned\ntitle: Acme\nx-acme-owner: finance\n---\n" + body,
		},
		{
			name:  "kept with CRLF",
			index: new("---\r\nokf_version: \"0.3\"\r\ntitle: Acme\r\n---\r\n\r\n# Old\r\n"),
			want:  "---\r\nokf_version: \"0.3\"\r\ntitle: Acme\r\n---\r\n" + body,
		},
		{
			name:  "okf_version added",
			index: new("---\ntitle: Acme # name\nlicense: CC-BY-4.0\n---\n"),
			want:  "---\ntitle: Acme # name\nlicense: CC-BY-4.0\nokf_version: \"0.3\"\n---\n" + body,
		},
		{
			name:  "okf_version added with CRLF",
			index: new("---\r\ntitle: Acme\r\n---\r\n"),
			want:  "---\r\ntitle: Acme\r\nokf_version: \"0.3\"\r\n---\r\n" + body,
		},
		{
			name:  "okf_version added before the document end marker",
			index: new("---\ntitle: Acme\n...\n---\n"),
			want:  "---\ntitle: Acme\nokf_version: \"0.3\"\n...\n---\n" + body,
		},
		{
			name:  "okf_version added to an empty block",
			index: new("---\n---\n"),
			want:  "---\nokf_version: \"0.3\"\n---\n" + body,
		},
		{
			name:  "older okf_version kept",
			index: new("---\nokf_version: 0.2\n---\n"),
			want:  "---\nokf_version: 0.2\n---\n" + body,
		},
		{
			name:  "flow mapping kept",
			index: new("---\n{title: Acme}\n---\n"),
			want:  "---\n{title: Acme}\n---\n" + body,
		},
		{
			name:  "no block",
			index: new("# Acme\n\n* [metrics](metrics/)\n"),
			want:  "---\nokf_version: \"0.3\"\n---\n" + body,
		},
		{
			name:  "no index.md",
			index: nil,
			want:  "---\nokf_version: \"0.3\"\n---\n" + body,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md)\n",
				"metrics/revenue.md": conceptMD("Metric", "Revenue", ""),
			}
			if tt.index != nil {
				files["index.md"] = *tt.index
			}
			indexCase(t, files, map[string]string{"index.md": tt.want})
		})
	}
}

// 概念が 1 つもなければ、ルートの index.md は本文を持たない。3.12 は「frontmatter の後に空行を 1 つ」とも
// 「エントリがなければ本文を書かない(frontmatter だけ)」とも言うので、末尾の空行の有無は固定しない。
func TestWriteIndexesEmptyBundle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"index.md":        "---\nokf_version: \"0.3\"\ntitle: Empty\n---\n\n# Directories\n\n* [old](old/)\n",
		"notes/readme.md": "# Not a concept\n",
		"notes/index.md":  "# Notes\n",
	})
	before := snapshotTree(t, root)

	written, err := okf.WriteIndexes(root)
	if err != nil {
		t.Fatalf("WriteIndexes: %v", err)
	}
	if !slices.Equal(written, []string{"index.md"}) {
		t.Errorf("WriteIndexes = %q, want [index.md]", written)
	}
	got := snapshotTree(t, root)
	const block = "---\nokf_version: \"0.3\"\ntitle: Empty\n---\n"
	if idx := got["index.md"]; idx != block && idx != block+"\n" {
		t.Errorf("index.md = %q, want the frontmatter block alone (optionally followed by one blank line)", idx)
	}
	delete(got, "index.md")
	delete(before, "index.md")
	if !maps.Equal(got, before) {
		t.Errorf("WriteIndexes changed files other than index.md")
	}
	if written, err := okf.WriteIndexes(root); err != nil || len(written) != 0 {
		t.Errorf("WriteIndexes a second time = %q, %v; want nothing", written, err)
	}
}

// 作った index.md は、どの概念にも違反を足さず、ルートの okf_version を Read が読む。
// サブディレクトリの index.md に frontmatter がないので reserved-frontmatter にならない。
func TestWriteIndexesKeepsTheBundleConformant(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"index.md":           "# Old\n",
		"metrics/index.md":   "---\ntitle: Hand made\n---\n",
		"metrics/revenue.md": conceptMD("Metric", "Revenue", "Recognized revenue."),
		"a/b/c.md":           conceptMD("Reference", "", ""),
	})
	if _, err := okf.WriteIndexes(root); err != nil {
		t.Fatal(err)
	}
	b := readRoot(t, root)
	if !b.Conformant() {
		t.Errorf("not conformant after WriteIndexes:%s", formatDiags(b.Diagnostics))
	}
	if b.Meta.Version != "0.3" {
		t.Errorf("okf_version = %q, want 0.3", b.Meta.Version)
	}
	for _, d := range b.Diagnostics {
		if strings.HasSuffix(d.Path, "index.md") {
			t.Errorf("diagnostic on a written index.md: %+v", d)
		}
	}
}
