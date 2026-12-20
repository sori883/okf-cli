package okf_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// D03: 読めないディレクトリはルートそのものでも *ReadError。パスはバンドルルートを表す "."。
func TestReadUnreadableRoot(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	base := t.TempDir()
	writeTree(t, base, map[string]string{"bundle/a.md": conceptOnlyType})
	makeUnreadable(t, base, "bundle")

	b, err := okf.Read(filepath.Join(base, "bundle"))
	if b != nil {
		t.Errorf("Read returned a bundle together with the error")
	}
	var re *okf.ReadError
	if !errors.As(err, &re) {
		t.Fatalf("Read error = %v, want a *ReadError", err)
	}
	if len(re.Files) != 1 || re.Files[0].Path != "." || !errors.Is(re.Files[0].Err, fs.ErrPermission) {
		t.Errorf("ReadError.Files = %+v, want one entry for \".\" with fs.ErrPermission", re.Files)
	}
}
