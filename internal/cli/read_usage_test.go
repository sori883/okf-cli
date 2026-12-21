package cli_test

import (
	"strings"
	"testing"
)

// list、show、graph の引数とフラグの誤りは終了コード 2 で、標準出力は空、標準エラーは "okf: " で始まる
// (設計 2.4、3.1、3.5〜3.7)。設計は文を決めていないか、cobra が文を作るので、文は確かめない
// (設計 5.1 規則 2)。そのため、5.3 の list/bad-tier と list/dot-format はケースではなくここに置く。
// バンドルには概念 a があるので、誤りのほかに終了コード 2 になる理由はない。
func TestReadCommandUsageErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
	}{
		{"list with an unknown tier", []string{"list", "--tier", "bad"}},
		{"list with a tier in another case", []string{"list", "--tier", "Unverified"}},
		{"list with an unknown tier among known ones", []string{"list", "--tier", "unverified", "--tier", "trusted"}},
		{"list format dot", []string{"list", "--format", "dot"}},
		{"list format mermaid", []string{"list", "--format", "mermaid"}},
		{"list format yaml", []string{"list", "--format", "yaml"}},
		{"list extra argument", []string{"list", "a"}},
		{"list now soon", []string{"list", "--now", "soon"}},
		{"show format dot", []string{"show", "a", "--format", "dot"}},
		{"show format mermaid", []string{"show", "a", "--format", "mermaid"}},
		{"show computation format dot", []string{"show", "a", "--computation", "--format", "dot"}},
		{"show without an id", []string{"show"}},
		{"show with two ids", []string{"show", "a", "a"}},
		{"graph format yaml", []string{"graph", "--format", "yaml"}},
		{"graph extra argument", []string{"graph", "a"}},
		{"graph now soon", []string{"graph", "--now", "soon"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"index.md": "---\nokf_version: \"0.3\"\n---\n",
				"a.md":     "---\ntype: Reference\n---\n",
			})
			code, stdout, stderr := runOKFIn(t, dir, tt.args...)
			if code != 2 {
				t.Errorf("okf %q: exit code = %d, want 2", tt.args, code)
			}
			if stdout != "" {
				t.Errorf("okf %q: stdout = %q, want empty", tt.args, stdout)
			}
			if !strings.HasPrefix(stderr, "okf: ") {
				t.Errorf("okf %q: stderr = %q, want it to start with \"okf: \"", tt.args, stderr)
			}
		})
	}
}
