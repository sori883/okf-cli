package okf_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// conceptOnlyType は type だけの概念。
const conceptOnlyType = "---\ntype: Reference\n---\n"

// brokenYAML は YAML として読めない frontmatter を持つ .md。読めば invalid-frontmatter の違反になる。
const brokenYAML = "---\ntype: [unclosed\n---\n"

// skipUnlessPermissionsApply は、ファイルの権限で読めなくできない環境でテストを飛ばす(設計 5.1 規則 8)。
func skipUnlessPermissionsApply(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("permissions do not apply on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read any file")
	}
}

// makeUnreadable は base の下の rel を読めなくし、後で戻す(t.TempDir が消せるように)。
func makeUnreadable(t *testing.T, base, rel string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, fi.Mode().Perm()) })
}

// symlinkOrSkip は link を target へのシンボリックリンクにする。作れない環境ではテストを飛ばす。
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symbolic links here: %v", err)
	}
}

func TestReadRootMissing(t *testing.T) {
	t.Parallel()
	b, err := okf.Read(filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Read(missing root) error = %v, want fs.ErrNotExist", err)
	}
	if b != nil {
		t.Errorf("Read(missing root) returned a bundle with the error")
	}
}

func TestReadRootIsFile(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeTree(t, base, map[string]string{"index.md": rootIndex})

	b, err := okf.Read(filepath.Join(base, "index.md"))
	if !errors.Is(err, okf.ErrNotDirectory) {
		t.Fatalf("Read(file) error = %v, want ErrNotDirectory", err)
	}
	if b != nil {
		t.Errorf("Read(file) returned a bundle with the error")
	}
}

// D03: 読めないファイルやディレクトリがあれば、Read は判定の途中の結果を返さず *ReadError を返す。
// ReadError は読めなかったものをバンドル相対パスの昇順で並べる。
func TestReadUnreadable(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	clean := map[string]string{
		"index.md":               rootIndex,
		"log.md":                 "# Log\n\n## 2026-05-22\n* **Initialization**: Created the bundle.\n",
		"README.md":              "# About\n",
		"metrics/index.md":       "# Metric\n\n* [Revenue](revenue.md)\n",
		"metrics/revenue.md":     "---\ntype: Metric\ntitle: Revenue\n---\n",
		"images/logo.png":        "PNG",
		"a.md":                   conceptOnlyType,
		"a/x.md":                 conceptOnlyType,
		"b.md":                   conceptOnlyType,
		"references/run-book.md": "# Run book\n",
	}
	tests := []struct {
		name       string
		unreadable []string
		want       []string // ReadError.Files の Path
	}{
		{name: "concept", unreadable: []string{"metrics/revenue.md"}, want: []string{"metrics/revenue.md"}},
		{name: "md without frontmatter", unreadable: []string{"README.md"}, want: []string{"README.md"}},
		{name: "root index.md", unreadable: []string{"index.md"}, want: []string{"index.md"}},
		{name: "subdirectory index.md", unreadable: []string{"metrics/index.md"}, want: []string{"metrics/index.md"}},
		{name: "log.md", unreadable: []string{"log.md"}, want: []string{"log.md"}},
		{name: "directory", unreadable: []string{"metrics"}, want: []string{"metrics"}},
		{name: "directory holding only assets", unreadable: []string{"images"}, want: []string{"images"}},
		{
			// 走査の順(a/x.md、a.md、b.md)ではなく、パスの文字列の昇順。
			name:       "several files in path order",
			unreadable: []string{"b.md", "a/x.md", "a.md"},
			want:       []string{"a.md", "a/x.md", "b.md"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, clean)
			for _, rel := range tt.unreadable {
				makeUnreadable(t, root, rel)
			}

			b, err := okf.Read(root)
			if b != nil {
				t.Errorf("Read returned a bundle together with the error")
			}
			var re *okf.ReadError
			if !errors.As(err, &re) {
				t.Fatalf("Read error = %v, want a *ReadError", err)
			}
			var got []string
			for _, fe := range re.Files {
				got = append(got, fe.Path)
				if !errors.Is(fe.Err, fs.ErrPermission) {
					t.Errorf("FileError %q: Err = %v, want fs.ErrPermission", fe.Path, fe.Err)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ReadError paths = %q, want %q", got, tt.want)
			}
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("errors.Is(err, fs.ErrPermission) = false; ReadError must unwrap to the files' errors")
			}
		})
	}
}

// 読めなくても、バンドルの一部でないもの(§3.2 規則 4)と、どの computation からも指されない資産は
// 読まないので、Read は失敗しない(D03、設計 5.3)。
func TestReadSkipsUnreadableFilesItDoesNotRead(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	clean := map[string]string{
		"index.md":              rootIndex,
		"metrics/revenue.md":    "---\ntype: Metric\ntitle: Revenue\n---\n\nSee [the data](../references/data.csv).\n",
		"references/data.csv":   "year,revenue\n",
		".draft.md":             conceptOnlyType,
		".drafts/next.md":       conceptOnlyType,
		"metrics/.wip/notes.md": conceptOnlyType,
	}
	tests := []struct {
		name       string
		unreadable string
	}{
		{"asset that no computation names", "references/data.csv"},
		{"dot file", ".draft.md"},
		{"dot directory", ".drafts"},
		{"md in a dot directory", ".drafts/next.md"},
		{"nested dot directory", "metrics/.wip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, clean)
			makeUnreadable(t, root, tt.unreadable)

			b, err := okf.Read(root)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if got := violationDiags(b); len(got) != 0 {
				t.Errorf("violations = %+v, want none", got)
			}
		})
	}
}

// D01: シンボリックリンクは、バンドルの中を指すものも含めて、ファイルもディレクトリもたどらない。
// ループするリンク、外へ出るリンク、行き先のないリンクで Read は失敗しない。
func TestReadDoesNotFollowSymlinks(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	root := filepath.Join(base, "bundle")
	writeTree(t, base, map[string]string{
		"bundle/index.md":   rootIndex,
		"bundle/concept.md": conceptOnlyType,
		"bundle/sub/bad.md": brokenYAML, // 違反はこのファイルだけ
		"outside/bad.md":    brokenYAML,
	})
	links := map[string]string{
		"loop":         ".",                 // バンドル自身へのループ
		"sub/up":       "..",                // 親へのループ
		"ping.md":      "pong.md",           // 解決できないループ
		"pong.md":      "ping.md",           //
		"dangling.md":  "missing.md",        // 行き先がない
		"out":          "../outside",        // バンドルの外のディレクトリ
		"out.md":       "../outside/bad.md", // バンドルの外のファイル
		"alias.md":     "sub/bad.md",        // バンドルの中のファイル
		"linked-sub":   "sub",               // バンドルの中のディレクトリ
		"sub/alias.md": "bad.md",            // 同じディレクトリの中のファイル
	}
	for link, target := range links {
		symlinkOrSkip(t, target, filepath.Join(root, filepath.FromSlash(link)))
	}

	b, err := okf.Read(root)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	assertViolations(t, b, []wantDiag{
		{Path: "sub/bad.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Prefix: "frontmatter is not valid YAML: "},
	})
}

// D01: ルートのパスそのものはシンボリックリンクでもよく、1 回だけ解決して読む。
func TestReadSymlinkedRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeTree(t, base, map[string]string{
		"real/index.md":   rootIndex,
		"real/concept.md": conceptOnlyType,
		"real/sub/bad.md": brokenYAML,
	})
	link := filepath.Join(base, "link")
	symlinkOrSkip(t, "real", link)

	b, err := okf.Read(link)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	assertViolations(t, b, []wantDiag{
		{Path: "sub/bad.md", Line: 1, Code: okf.CodeInvalidFrontmatter, Prefix: "frontmatter is not valid YAML: "},
	})
	if !filepath.IsAbs(b.Root) {
		t.Fatalf("Bundle.Root = %q, want an absolute path", b.Root)
	}
	gi, err := os.Stat(b.Root)
	if err != nil {
		t.Fatalf("Bundle.Root = %q: %v", b.Root, err)
	}
	wi, err := os.Stat(filepath.Join(base, "real"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(gi, wi) {
		t.Errorf("Bundle.Root = %q, want the directory the link points to", b.Root)
	}
}
