//go:build unix

package okf_test

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// D02: 通常ファイルでないもの(FIFO など)は無視する。FIFO を開くと書き手が来るまで止まるので、
// Read が開かずに返ることも確かめる。
func TestReadIgnoresFIFOs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"index.md":   rootIndex,
		"concept.md": conceptOnlyType,
		"sub/bad.md": brokenYAML, // 違反はこのファイルだけ
	})
	for _, name := range []string{"pipe.md", "sub/index.md", "log.md", "data.csv"} {
		if err := syscall.Mkfifo(filepath.Join(root, filepath.FromSlash(name)), 0o644); err != nil {
			t.Skipf("cannot create a FIFO here: %v", err)
		}
	}

	type result struct {
		b   *okf.Bundle
		err error
	}
	done := make(chan result, 1)
	go func() {
		b, err := okf.Read(root)
		done <- result{b, err}
	}()
	var r result
	select {
	case r = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Read did not return within 10s; it seems to have opened a FIFO")
	}
	if r.err != nil {
		t.Fatalf("Read: %v", r.err)
	}
	assertViolations(t, r.b, []wantDiag{
		{Path: "sub/bad.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Prefix: prefixBadYAML},
	})
}
