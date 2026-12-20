package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// Bundle.Meta はバンドルルートの index.md の frontmatter(§8.1、設計 1.2)。欠落は ""。
// 仕様のキーは core schema で文字列になるキーとだけ照合し(設計 1.3)、文字列でないスカラーは
// 書かれた文字を値とする(D13)。欠落の形とリスト・マッピングは "" にする(§11.2 規則 1、設計 1.3)。
func TestReadMeta(t *testing.T) {
	t.Parallel()
	index := func(frontmatter string) map[string]string {
		return map[string]string{"index.md": "---\n" + frontmatter + "---\n\n# Directories\n"}
	}
	tests := []struct {
		name  string
		files map[string]string
		want  okf.Meta
	}{
		{
			name:  "all keys with an extension key",
			files: index("okf_version: \"0.3\"\ntitle: Acme\ndescription: Tables and metrics.\nlicense: CC-BY-4.0\nx-acme-owner: data\n"),
			want:  okf.Meta{Version: "0.3", Title: "Acme", Description: "Tables and metrics.", License: "CC-BY-4.0"},
		},
		{name: "no index.md", files: map[string]string{"a.md": conceptOnlyType}},
		{name: "index.md without frontmatter", files: map[string]string{"index.md": "# Directories\n"}},
		{name: "empty frontmatter", files: index("")},
		{
			name:  "quoted, tagged, and aliased keys and values",
			files: index("\"title\": &t Acme\n!!str description: *t\n'license': !!str MIT\n"),
			want:  okf.Meta{Title: "Acme", Description: "Acme", License: "MIT"},
		},
		{
			name:  "scalars that are not strings keep their characters",
			files: index("okf_version: 0.30\ntitle: 2026\ndescription: true\nlicense: !custom x\n"),
			want:  okf.Meta{Version: "0.30", Title: "2026", Description: "true", License: "!custom x"},
		},
		{name: "absent shapes", files: index("okf_version: ~\ntitle: null\ndescription: \"\"\nlicense: []\n")},
		{name: "lists and mappings", files: index("okf_version: [\"0.3\"]\ntitle: {en: Acme}\n")},
		{name: "keys that are not strings", files: index("!!int 1: x\n? [title]\n: Acme\n")},
		{
			name:  "subdirectory index.md is not bundle metadata",
			files: map[string]string{"sub/index.md": "---\ntitle: Sub\n---\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, tt.files)
			b, err := okf.Read(root)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if b.Meta != tt.want {
				t.Errorf("Meta = %+v, want %+v", b.Meta, tt.want)
			}
		})
	}
}
