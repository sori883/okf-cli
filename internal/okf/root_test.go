package okf_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// rootIndex は閉じた frontmatter のブロックを持つ index.md。
const rootIndex = "---\nokf_version: \"0.3\"\n---\n\n# Directories\n"

// writeTree は base の下に files を作る。キーは / 区切りの相対パスで、/ で終わるキーは空のディレクトリ。
func writeTree(t *testing.T, base string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(base, filepath.FromSlash(name))
		if name[len(name)-1] == '/' {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// assertSameDir は got が絶対パスで、want と同じディレクトリであることを確かめる。
// シンボリックリンクを解くかどうかは問わない(macOS の一時ディレクトリは /var -> /private/var)。
func assertSameDir(t *testing.T, got, want string) {
	t.Helper()
	if !filepath.IsAbs(got) {
		t.Fatalf("FindRoot = %q, want an absolute path to %q", got, want)
	}
	gi, err := os.Stat(got)
	if err != nil {
		t.Fatalf("FindRoot = %q: %v", got, err)
	}
	wi, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(gi, wi) {
		t.Fatalf("FindRoot = %q, want %q", got, want)
	}
}

func TestFindRoot(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files map[string]string
		dir   string // FindRoot に渡すディレクトリ。一時ディレクトリからの相対
		want  string // 期待するルート。一時ディレクトリからの相対
	}{
		{
			name:  "dir itself is the root",
			files: map[string]string{"index.md": rootIndex},
			dir:   ".",
			want:  ".",
		},
		{
			name:  "parent is the root",
			files: map[string]string{"index.md": rootIndex, "metrics/revenue.md": "---\ntype: Metric\n---\n"},
			dir:   "metrics",
			want:  ".",
		},
		{
			name:  "several levels up",
			files: map[string]string{"index.md": rootIndex, "a/b/c/": ""},
			dir:   "a/b/c",
			want:  ".",
		},
		{
			name:  "nested bundles pick the nearest",
			files: map[string]string{"index.md": rootIndex, "inner/index.md": rootIndex, "inner/x/": ""},
			dir:   "inner/x",
			want:  "inner",
		},
		{
			name:  "index.md without frontmatter is skipped",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "# Metric\n\n* [Revenue](revenue.md)\n"},
			dir:   "sub",
			want:  ".",
		},
		{
			name:  "index.md with an unclosed frontmatter is skipped",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "---\nokf_version: \"0.3\"\n\n# Directories\n"},
			dir:   "sub",
			want:  ".",
		},
		{
			name:  "a ... line does not close the frontmatter",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "---\nokf_version: \"0.3\"\n...\n# Directories\n"},
			dir:   "sub",
			want:  ".",
		},
		{
			name:  "a first line other than exactly --- is not a frontmatter",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "--- \nokf_version: \"0.3\"\n---\n"},
			dir:   "sub",
			want:  ".",
		},
		{
			// D06: the first line is not exactly ---.
			name:  "index.md starting with a byte order mark is skipped",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "\uFEFF---\nokf_version: \"0.3\"\n---\n"},
			dir:   "sub",
			want:  ".",
		},
		{
			name:  "index.md that is a directory is skipped",
			files: map[string]string{"index.md": rootIndex, "sub/index.md/": ""},
			dir:   "sub",
			want:  ".",
		},
		{
			// D56: whether the block is valid YAML does not matter.
			name:  "frontmatter that is not valid YAML still marks the root",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "---\n: [unclosed\n---\n"},
			dir:   "sub",
			want:  "sub",
		},
		{
			// D09: an empty block is a closed block.
			name:  "empty frontmatter marks the root",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "---\n---\n"},
			dir:   "sub",
			want:  "sub",
		},
		{
			// D05: LF and CRLF both end a line.
			name:  "CRLF delimiters mark the root",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "---\r\nokf_version: \"0.3\"\r\n---\r\n"},
			dir:   "sub",
			want:  "sub",
		},
		{
			name:  "closing line at the end of the file without a newline",
			files: map[string]string{"index.md": rootIndex, "sub/index.md": "---\nokf_version: \"0.3\"\n---"},
			dir:   "sub",
			want:  "sub",
		},
		{
			name:  "no index.md anywhere returns dir",
			files: map[string]string{"a/b/": ""},
			dir:   "a/b",
			want:  "a/b",
		},
		{
			name:  "only index.md files without frontmatter returns dir",
			files: map[string]string{"index.md": "# Directories\n", "a/index.md": "# A\n"},
			dir:   "a",
			want:  "a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			writeTree(t, base, tt.files)
			got, err := okf.FindRoot(filepath.Join(base, filepath.FromSlash(tt.dir)))
			if err != nil {
				t.Fatalf("FindRoot: %v", err)
			}
			assertSameDir(t, got, filepath.Join(base, filepath.FromSlash(tt.want)))
		})
	}
}

func TestFindRootRelativeDir(t *testing.T) {
	// t.Chdir は t.Parallel と併用できない。
	base := t.TempDir()
	writeTree(t, base, map[string]string{"index.md": rootIndex, "sub/": ""})
	t.Chdir(filepath.Join(base, "sub"))

	got, err := okf.FindRoot(".")
	if err != nil {
		t.Fatalf("FindRoot: %v", err)
	}
	assertSameDir(t, got, base)
}

func TestFindRootRelativeDirNotFound(t *testing.T) {
	base := t.TempDir()
	writeTree(t, base, map[string]string{"sub/": ""})
	t.Chdir(base)

	got, err := okf.FindRoot("sub")
	if err != nil {
		t.Fatalf("FindRoot: %v", err)
	}
	assertSameDir(t, got, filepath.Join(base, "sub"))
}

func TestFindRootMissingDir(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeTree(t, base, map[string]string{"index.md": rootIndex})

	_, err := okf.FindRoot(filepath.Join(base, "missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("FindRoot(missing dir) error = %v, want fs.ErrNotExist", err)
	}
}

func TestFindRootDirIsFile(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeTree(t, base, map[string]string{"index.md": rootIndex, "file.md": "---\ntype: Metric\n---\n"})

	_, err := okf.FindRoot(filepath.Join(base, "file.md"))
	if !errors.Is(err, okf.ErrNotDirectory) {
		t.Fatalf("FindRoot(file) error = %v, want ErrNotDirectory", err)
	}
}

// D56: an unreadable index.md on the way up stops the search with an error,
// instead of skipping it and picking the bundle above.
func TestFindRootUnreadableIndex(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("permissions do not apply on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read any file")
	}
	tests := []struct {
		name       string
		unreadable string // 読めなくする index.md
		dir        string
	}{
		{name: "in dir itself", unreadable: "mid/index.md", dir: "mid"},
		{name: "in an ancestor", unreadable: "mid/index.md", dir: "mid/leaf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			writeTree(t, base, map[string]string{
				"index.md":     rootIndex,
				"mid/index.md": rootIndex,
				"mid/leaf/":    "",
			})
			p := filepath.Join(base, filepath.FromSlash(tt.unreadable))
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o644) })

			got, err := okf.FindRoot(filepath.Join(base, filepath.FromSlash(tt.dir)))
			if err == nil {
				t.Fatalf("FindRoot = %q, nil; want an error for the unreadable %s", got, tt.unreadable)
			}
		})
	}
}
