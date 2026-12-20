package okf_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// initBlock は okf init が作る frontmatter のブロック(設計 3.9)。
const initBlock = "---\nokf_version: \"0.3\"\n---\n"

// D53、設計 3.9 の表。index.md のバイト列が変わったら changed は true。ほかのファイルには触らない。
// 2 回目は何も変えず changed は false(何度流しても同じ結果)。
func TestInit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		before *string // index.md の中身。nil ならファイルがない
		after  string
	}{
		// index.md がない: ブロックだけのファイルを作る。
		{name: "no index.md", before: nil, after: initBlock},
		// frontmatter がない: 先頭にブロックを足し、本文は 1 バイトも変えない。
		{name: "no frontmatter", before: new("# Directories\n\n* [metrics](metrics/)\n"), after: initBlock + "# Directories\n\n* [metrics](metrics/)\n"},
		{name: "empty file", before: new(""), after: initBlock},
		{name: "body that starts with a blank line", before: new("\n# Acme\n"), after: initBlock + "\n# Acme\n"},
		// frontmatter はあるが okf_version がない: SetField で 1 行足す。
		{
			name:   "frontmatter without okf_version",
			before: new("---\ntitle: Acme   # the name\nlicense: CC-BY-4.0\n---\n\n# Directories\n"),
			after:  "---\ntitle: Acme   # the name\nlicense: CC-BY-4.0\nokf_version: \"0.3\"\n---\n\n# Directories\n",
		},
		{
			name:   "CRLF frontmatter without okf_version",
			before: new("---\r\ntitle: Acme\r\n---\r\n\r\n# Directories\r\n"),
			after:  "---\r\ntitle: Acme\r\nokf_version: \"0.3\"\r\n---\r\n\r\n# Directories\r\n",
		},
		{name: "empty frontmatter", before: new("---\n---\n# Acme\n"), after: initBlock + "# Acme\n"},
		{
			name:   "document end marker",
			before: new("---\ntitle: Acme\n...\n---\n"),
			after:  "---\ntitle: Acme\nokf_version: \"0.3\"\n...\n---\n",
		},
		// okf_version がある(値は問わない): 何もしない。
		{name: "okf_version 0.3", before: new("---\nokf_version: \"0.3\"\ntitle: Acme\n---\n\n# Old body\n"), after: "---\nokf_version: \"0.3\"\ntitle: Acme\n---\n\n# Old body\n"},
		{name: "okf_version 0.2", before: new("---\nokf_version: 0.2\n---\n"), after: "---\nokf_version: 0.2\n---\n"},
		{name: "unknown okf_version", before: new("---\ntitle: Acme\nokf_version: \"9.9\" # future\n---\n"), after: "---\ntitle: Acme\nokf_version: \"9.9\" # future\n---\n"},
		{name: "okf_version in a flow mapping", before: new("---\n{okf_version: \"0.3\", title: Acme}\n---\n"), after: "---\n{okf_version: \"0.3\", title: Acme}\n---\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			files := map[string]string{"metrics/revenue.md": conceptOnlyType, "README.md": "# Readme\n"}
			if tt.before != nil {
				files["index.md"] = *tt.before
			}
			writeTree(t, root, files)
			before := snapshotTree(t, root)
			want := withFiles(before, map[string]string{"index.md": tt.after})
			wantChanged := tt.before == nil || *tt.before != tt.after

			changed, err := okf.Init(root)
			if err != nil {
				t.Fatalf("Init: %v", err)
			}
			if changed != wantChanged {
				t.Errorf("Init changed = %t, want %t", changed, wantChanged)
			}
			assertTree(t, root, want)

			changed, err = okf.Init(root)
			if err != nil || changed {
				t.Errorf("Init a second time = %t, %v; want false, nil", changed, err)
			}
			assertTree(t, root, want)
		})
	}
}

// D53: okf_version があるとは言えず、足せない形の frontmatter では、何も書かず ErrNotEditable。
func TestInitNotEditable(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, index string }{
		{"flow mapping", "---\n{title: Acme}\n---\n"},
		{"invalid YAML", "---\ntitle: [unclosed\n---\n"},
		{"invalid YAML that mentions okf_version", "---\nokf_version: \"0.3\"\ntitle: [unclosed\n---\n"},
		{"sequence", "---\n- okf_version\n---\n"},
		{"scalar", "---\nokf_version\n---\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, map[string]string{"index.md": tt.index + "\n# Directories\n"})
			before := snapshotTree(t, root)

			changed, err := okf.Init(root)
			if !errors.Is(err, okf.ErrNotEditable) || changed {
				t.Errorf("Init = %t, %v; want false, ErrNotEditable", changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// ルートがディレクトリでなければ ErrNotDirectory(設計 2.2)。ファイルは変えない。
func TestInitNotADirectory(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	file := filepath.Join(base, "acme")
	if err := os.WriteFile(file, []byte("not a directory\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := okf.Init(file)
	if !errors.Is(err, okf.ErrNotDirectory) || changed {
		t.Errorf("Init(file) = %t, %v; want false, ErrNotDirectory", changed, err)
	}
	assertTree(t, base, map[string]string{"acme": "not a directory\n"})
}

// Init が書いたルートは、そのまま FindRoot が見つけ、Read が okf_version を読む。
func TestInitMakesABundleRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{"metrics/revenue.md": conceptOnlyType})
	if _, err := okf.Init(root); err != nil {
		t.Fatal(err)
	}
	got, err := okf.FindRoot(filepath.Join(root, "metrics"))
	if err != nil {
		t.Fatalf("FindRoot: %v", err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("FindRoot = %q, want %q", got, want)
	}
	if b := readRoot(t, root); b.Meta.Version != "0.3" {
		t.Errorf("okf_version = %q, want 0.3", b.Meta.Version)
	}
}
