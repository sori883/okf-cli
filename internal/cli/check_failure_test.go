package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/cli"
)

// runOKFIn は dir を作業ディレクトリにして okf を流す。
func runOKFIn(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = cli.Run(args, cli.Env{
		Dir:     dir,
		Now:     harnessNow,
		Version: harnessVersion,
		Stdout:  &out,
		Stderr:  &errOut,
	})
	return code, out.String(), errOut.String()
}

// writeFiles は base の下に files を作る。キーは / 区切りの相対パス。
func writeFiles(t *testing.T, base string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(base, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// checkBundle は違反も警告もないバンドル。bundle/ の下に置く。
var checkBundle = map[string]string{
	"bundle/index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"bundle/metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md) - Recognized revenue.\n",
	"bundle/metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\ndescription: Recognized revenue.\n---\n",
	"bundle/a.md":               "---\ntype: Reference\n---\n",
	"bundle/a/x.md":             "---\ntype: Reference\n---\n",
	"bundle/b.md":               "---\ntype: Reference\n---\n",
}

// 読めないファイルがあれば、結果を出さずに終了コード 2。標準エラーには、読めなかったものを
// バンドル相対パスの昇順で 1 行ずつ "okf: cannot read <path>: " に続けて出す(設計 2.4、D03)。
// OS の文は版や環境で変わるので比べない(設計 5.1 規則 2)。
func TestCheckUnreadable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("permissions do not apply on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read any file")
	}
	scenarios := []struct {
		name       string
		unreadable []string // bundle/ からの相対パス
		want       []string
	}{
		{name: "one file", unreadable: []string{"metrics/revenue.md"}, want: []string{"metrics/revenue.md"}},
		{name: "several files", unreadable: []string{"b.md", "a/x.md", "a.md"}, want: []string{"a.md", "a/x.md", "b.md"}},
		{name: "directory", unreadable: []string{"metrics"}, want: []string{"metrics"}},
	}
	invocations := []struct {
		name string
		dir  string // 作業ディレクトリ。一時ディレクトリからの相対
		args []string
	}{
		{name: "dir argument", dir: ".", args: []string{"check", "bundle"}},
		{name: "root flag", dir: ".", args: []string{"check", "--root", "bundle"}},
		{name: "discovered root", dir: "bundle", args: []string{"check"}},
		{name: "json", dir: "bundle", args: []string{"check", "--format", "json"}},
	}
	for _, sc := range scenarios {
		for _, inv := range invocations {
			t.Run(sc.name+"/"+inv.name, func(t *testing.T) {
				t.Parallel()
				base := t.TempDir()
				writeFiles(t, base, checkBundle)
				for _, rel := range sc.unreadable {
					p := filepath.Join(base, "bundle", filepath.FromSlash(rel))
					fi, err := os.Stat(p)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(p, 0); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(p, fi.Mode().Perm()) })
				}

				code, stdout, stderr := runOKFIn(t, filepath.Join(base, inv.dir), inv.args...)
				if code != 2 {
					t.Errorf("okf %q: exit code = %d, want 2", inv.args, code)
				}
				if stdout != "" {
					t.Errorf("okf %q: stdout = %q, want empty", inv.args, stdout)
				}
				lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
				if !strings.HasSuffix(stderr, "\n") || len(lines) != len(sc.want) {
					t.Fatalf("okf %q: stderr = %q, want one line for each of %q", inv.args, stderr, sc.want)
				}
				for i, p := range sc.want {
					prefix := "okf: cannot read " + p + ": "
					if !strings.HasPrefix(lines[i], prefix) || len(lines[i]) == len(prefix) {
						t.Errorf("okf %q: stderr line %d = %q, want %q followed by the OS error", inv.args, i+1, lines[i], prefix)
					}
				}
			})
		}
	}
}

// ルートがない、ディレクトリでないときは終了コード 2(設計 3.4)。文は OS が作る部分を含むので、
// 接頭辞と、番兵の文(設計 2.2)だけを確かめる。
func TestCheckRootErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     []string
		contains string // 標準エラーに含まれる文。"" なら確かめない
	}{
		{name: "missing dir argument", args: []string{"check", "missing"}},
		{name: "missing root flag", args: []string{"check", "--root", "missing"}},
		{name: "dir argument is a file", args: []string{"check", "file.md"}, contains: "not a directory"},
		{name: "root flag is a file", args: []string{"check", "--root", "file.md"}, contains: "not a directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			writeFiles(t, base, map[string]string{"file.md": "---\ntype: Reference\n---\n"})

			code, stdout, stderr := runOKFIn(t, base, tt.args...)
			if code != 2 {
				t.Errorf("okf %q: exit code = %d, want 2", tt.args, code)
			}
			if stdout != "" {
				t.Errorf("okf %q: stdout = %q, want empty", tt.args, stdout)
			}
			if !strings.HasPrefix(stderr, "okf: ") || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
				t.Errorf("okf %q: stderr = %q, want one line starting with \"okf: \"", tt.args, stderr)
			}
			if !strings.Contains(stderr, tt.contains) {
				t.Errorf("okf %q: stderr = %q, want it to contain %q", tt.args, stderr, tt.contains)
			}
		})
	}
}

// check が受けない引数とフラグは終了コード 2(設計 3.1、3.4)。文は cobra が作るので確かめない。
func TestCheckUsageErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
	}{
		{"two dir arguments", []string{"check", "a", "b"}},
		{"format dot is only for graph", []string{"check", "--format", "dot"}},
		{"format mermaid is only for graph", []string{"check", "--format", "mermaid"}},
		{"format yaml", []string{"check", "--format", "yaml"}},
		{"unknown flag", []string{"check", "--nosuchflag"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := runOKF(t, tt.args...)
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
