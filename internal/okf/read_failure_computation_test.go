package okf_test

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// D42、D03: computation がバンドルの中の読めないファイルを指せば、Read は *ReadError を返し、
// バンドルを返さない。
func TestReadUnreadableComputation(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	tests := []struct {
		name    string
		concept string // calc の .md の置き場所
		value   string // computation の値
		file    string // computation のファイルのバンドル相対パス。これを読めなくする
	}{
		{"relative path", "calc.md", "lib/calc.sql", "lib/calc.sql"},
		{"root-relative path", "sub/calc.md", "/lib/calc.sql", "lib/calc.sql"},
		{"percent-encoded path", "calc.md", "lib/my%20calc.sql", "lib/my calc.sql"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, map[string]string{
				"index.md":   rootIndex,
				tt.concept:   computationConcept("computation: "+tt.value+"\n", "# Calc\n"),
				tt.file:      "SELECT 1\n",
				"other.sql":  "SELECT 2\n",
				"check.py":   "# attester\n",
				"concept.md": conceptOnlyType,
			})
			makeUnreadable(t, root, tt.file)

			b, err := okf.Read(root)
			if b != nil {
				t.Errorf("Read returned a bundle together with the error")
			}
			re, ok := errors.AsType[*okf.ReadError](err)
			if !ok {
				t.Fatalf("Read error = %v, want a *ReadError", err)
			}
			var got []string
			for _, fe := range re.Files {
				got = append(got, fe.Path)
			}
			if !slices.Equal(got, []string{tt.file}) {
				t.Errorf("ReadError paths = %q, want %q", got, []string{tt.file})
			}
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("errors.Is(err, fs.ErrPermission) = false, want true")
			}
		})
	}
}
