package cli_test

import (
	"strings"
	"testing"
)

// list、review、search の新しい引数とフラグの誤りは終了コード 2 で、標準出力は空、標準エラーは "okf: " で
// 始まる(設計 3.5、3.13、3.14)。文は cobra が作るものがあるので確かめない(設計 5.1 規則 2)。
func TestFindCommandUsageErrors(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"list", "--stale", "--fresh"},
		{"list", "--filter", "owner"},
		{"list", "--filter", "owner="},
		{"list", "--filter", "=alice"},
		{"review", "a"},
		{"review", "--within", "30"},
		{"review", "--within", "0d"},
		{"review", "--within", "-1d"},
		{"review", "--within", "1.5d"},
		{"review", "--within", "36501d"},
		{"review", "--within", "99999999999999999999d"},
		{"review", "--within", "2w"},
		{"review", "--format", "dot"},
		{"search"},
		{"search", "!?"},
		{"search", "a", "--limit", "0"},
		{"search", "a", "--limit", "-1"},
		{"search", "a", "--limit", "x"},
		{"search", "a", "--stale", "--fresh"},
		{"search", "a", "--current", "--include-deprecated"},
		{"search", "a", "--format", "mermaid"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"index.md": "---\nokf_version: \"0.3\"\n---\n",
				"a.md":     "---\ntype: Reference\n---\n",
			})
			code, stdout, stderr := runOKFIn(t, dir, args...)
			if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "okf: ") {
				t.Errorf("okf %q: code = %d, stdout = %q, stderr = %q; want 2, empty, and a line that starts with \"okf: \"", args, code, stdout, stderr)
			}
		})
	}
}

// --within の両端の値は受ける。
func TestReviewWithinLimits(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"1d", "36500d"} {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---\n"})
		if code, _, stderr := runOKFIn(t, dir, "review", "--within", v); code != 0 || stderr != "" {
			t.Errorf("--within %s: code = %d, stderr = %q, want 0 and empty", v, code, stderr)
		}
	}
}
