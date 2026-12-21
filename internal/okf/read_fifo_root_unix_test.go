//go:build unix

package okf_test

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// ルートとして FIFO を渡すと ErrNotDirectory(設計 2.2)。FIFO を開くと書き手が来るまで止まるので、
// 開かずに返ることも確かめる(D02)。
func TestRootIsFIFO(t *testing.T) {
	t.Parallel()
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skipf("cannot create a FIFO here: %v", err)
	}

	calls := map[string]func() error{
		"Read":     func() error { _, err := okf.Read(fifo); return err },
		"FindRoot": func() error { _, err := okf.FindRoot(fifo); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			done := make(chan error, 1)
			go func() { done <- call() }()
			select {
			case err := <-done:
				if !errors.Is(err, okf.ErrNotDirectory) {
					t.Errorf("%s(fifo) error = %v, want ErrNotDirectory", name, err)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("%s(fifo) did not return within 10s; it seems to have opened the FIFO", name)
			}
		})
	}
}
