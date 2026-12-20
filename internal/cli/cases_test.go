package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/cli"
)

// ハーネスが Env に入れる値(設計 5.2、5.1 規則 7)。
var (
	harnessNow     = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	harnessVersion = "v0.0.0-test"
)

const (
	casesDir   = "testdata/cases"
	bundlesDir = "testdata/bundles"
)

// caseFiles はケースのディレクトリに置けるもの(設計 5.2 の表)と、それがディレクトリか。
// 必須は args、stdout、code。
var caseFiles = map[string]bool{
	"args":        false,
	"bundle":      true,
	"bundle-from": false,
	"dir":         false,
	"stdout":      false,
	"stderr":      false,
	"code":        false,
	"after":       true,
}

// TestCases は testdata/cases/<command>/<case>/ をすべて流す(設計 5.2)。
func TestCases(t *testing.T) {
	t.Parallel()
	commands, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, cmd := range commands {
		if !cmd.IsDir() || strings.HasPrefix(cmd.Name(), ".") {
			continue
		}
		cases, err := os.ReadDir(filepath.Join(casesDir, cmd.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if !c.IsDir() || strings.HasPrefix(c.Name(), ".") {
				continue
			}
			n++
			dir := filepath.Join(casesDir, cmd.Name(), c.Name())
			t.Run(cmd.Name()+"/"+c.Name(), func(t *testing.T) {
				t.Parallel()
				runCase(t, dir)
			})
		}
	}
	if n == 0 {
		t.Fatalf("no cases under %s", casesDir)
	}
}

func runCase(t *testing.T, caseDir string) {
	entries, err := os.ReadDir(caseDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		wantDir, ok := caseFiles[e.Name()]
		if !ok {
			t.Fatalf("%s: unknown case file %q", caseDir, e.Name())
		}
		if e.IsDir() != wantDir {
			t.Fatalf("%s: %q has the wrong kind (directory: %t)", caseDir, e.Name(), e.IsDir())
		}
	}

	args := splitArgs(mustRead(t, caseDir, "args"))
	wantCode, err := strconv.Atoi(strings.TrimSpace(string(mustRead(t, caseDir, "code"))))
	if err != nil {
		t.Fatalf("%s/code: %v", caseDir, err)
	}
	wantStdout := mustRead(t, caseDir, "stdout")
	wantStderr, _ := optionalRead(t, caseDir, "stderr")

	// バンドルを一時ディレクトリに写す。
	work := t.TempDir()
	bundleSrc := filepath.Join(caseDir, "bundle")
	hasBundle := isDir(t, bundleSrc)
	from, hasFrom := optionalRead(t, caseDir, "bundle-from")
	switch {
	case hasBundle && hasFrom:
		t.Fatalf("%s: both bundle/ and bundle-from", caseDir)
	case hasBundle:
		copyTree(t, bundleSrc, work)
	case hasFrom:
		name := strings.TrimSpace(string(from))
		if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) {
			t.Fatalf("%s/bundle-from: bad bundle name %q", caseDir, name)
		}
		src := filepath.Join(bundlesDir, name)
		if !isDir(t, src) {
			t.Fatalf("%s/bundle-from: no bundle %s", caseDir, src)
		}
		copyTree(t, src, work)
	}

	// 作業ディレクトリ。git は空のディレクトリを持てないので、なければ作る。
	envDir := work
	if d, ok := optionalRead(t, caseDir, "dir"); ok {
		rel := filepath.FromSlash(strings.TrimSpace(string(d)))
		if !filepath.IsLocal(rel) {
			t.Fatalf("%s/dir: %q is not inside the bundle", caseDir, d)
		}
		envDir = filepath.Join(work, rel)
		if err := os.MkdirAll(envDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 期待する木は、実行前の木に after/ を重ねたもの。
	want := snapshot(t, work)
	if afterSrc := filepath.Join(caseDir, "after"); isDir(t, afterSrc) {
		for p, e := range filesUnder(t, afterSrc) {
			want[p] = e
			for d := path.Dir(p); d != "."; d = path.Dir(d) {
				want[d] = entry{kind: kindDir}
			}
		}
	}

	var stdout, stderr bytes.Buffer
	code := cli.Run(args, cli.Env{
		Dir:     envDir,
		Now:     harnessNow,
		Version: harnessVersion,
		Stdout:  &stdout,
		Stderr:  &stderr,
	})

	t.Logf("okf %q", args)
	if code != wantCode {
		t.Errorf("exit code = %d, want %d", code, wantCode)
	}
	if !bytes.Equal(stdout.Bytes(), wantStdout) {
		t.Errorf("stdout:\n%s", diffText(stdout.Bytes(), wantStdout))
	}
	if !bytes.Equal(stderr.Bytes(), wantStderr) {
		t.Errorf("stderr:\n%s", diffText(stderr.Bytes(), wantStderr))
	}
	got := snapshot(t, work)
	for _, problem := range diffTrees(got, want) {
		t.Errorf("tree after the run: %s", problem)
	}
}

// splitArgs は args のファイルを 1 行 1 引数に分ける。最後の改行は無視する。
func splitArgs(b []byte) []string {
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "\n")
}

func mustRead(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("required case file: %v", err)
	}
	return b
}

func optionalRead(t *testing.T, dir, name string) ([]byte, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return []byte{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return b, true
}

func isDir(t *testing.T, p string) bool {
	t.Helper()
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return fi.IsDir()
}

type entryKind int

const (
	kindFile entryKind = iota
	kindDir
	kindOther // シンボリックリンク、FIFO など
)

func (k entryKind) String() string {
	switch k {
	case kindFile:
		return "file"
	case kindDir:
		return "directory"
	default:
		return "non-regular file"
	}
}

type entry struct {
	kind entryKind
	data []byte
}

// filesUnder は src の下の通常ファイルを、/ 区切りの相対パスで返す。ドットファイルも含む。
// testdata にシンボリックリンクなどは置かない(設計 5.1 規則 8。Go のテストで作る)。
// ディレクトリは返さない(git は空のディレクトリを持てないので、空のディレクトリは木にないのと同じ)。
func filesUnder(t *testing.T, src string) map[string]entry {
	t.Helper()
	files := map[string]entry{}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: testdata must hold only regular files", p)
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = entry{kind: kindFile, data: b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// copyTree は src の通常ファイルを dst に写す。ディレクトリはファイルの親として作る。
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	for rel, e := range filesUnder(t, src) {
		p := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, e.data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// snapshot は root の下のすべて(ドットファイル、ディレクトリを含む)を、/ 区切りの相対パスで返す。
func snapshot(t *testing.T, root string) map[string]entry {
	t.Helper()
	tree := map[string]entry{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			tree[rel] = entry{kind: kindDir}
		case d.Type().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			tree[rel] = entry{kind: kindFile, data: b}
		default:
			tree[rel] = entry{kind: kindOther}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// diffTrees は got と want の違いを、パスの昇順で文にして返す。
func diffTrees(got, want map[string]entry) []string {
	var paths []string
	for p := range got {
		paths = append(paths, p)
	}
	for p := range want {
		if _, ok := got[p]; !ok {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	var problems []string
	for _, p := range paths {
		g, inGot := got[p]
		w, inWant := want[p]
		switch {
		case !inGot:
			problems = append(problems, fmt.Sprintf("missing %s %s", w.kind, p))
		case !inWant:
			problems = append(problems, fmt.Sprintf("unexpected %s %s", g.kind, p))
		case g.kind != w.kind:
			problems = append(problems, fmt.Sprintf("%s is a %s, want a %s", p, g.kind, w.kind))
		case g.kind == kindFile && !bytes.Equal(g.data, w.data):
			problems = append(problems, fmt.Sprintf("%s:\n%s", p, diffText(g.data, w.data)))
		}
	}
	return problems
}

// diffText は got と want を、最初に違う行を示して並べる。
func diffText(got, want []byte) string {
	gl := strings.SplitAfter(string(got), "\n")
	wl := strings.SplitAfter(string(want), "\n")
	line := 0
	for line < len(gl) && line < len(wl) && gl[line] == wl[line] {
		line++
	}
	return fmt.Sprintf("first difference at line %d\n--- got\n%s\n--- want\n%s", line+1, quoteLines(got), quoteLines(want))
}

// quoteLines は行ごとに %q で書く。空白、CR、末尾の改行の違いが見えるようにする。
func quoteLines(b []byte) string {
	if len(b) == 0 {
		return "(empty)"
	}
	var sb strings.Builder
	for _, l := range strings.SplitAfter(string(b), "\n") {
		if l == "" {
			continue
		}
		sb.WriteString(strconv.Quote(l))
		sb.WriteByte('\n')
	}
	return sb.String()
}
