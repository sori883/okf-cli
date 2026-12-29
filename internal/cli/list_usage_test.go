package cli_test

import (
	"strings"
	"testing"
)

// --current は deprecated を除き、--include-deprecated は出す。両方を渡すと終了コード 2(決定 D74)。
// 文は cobra が作るので確かめない(設計 5.1 規則 2)。
func TestListCurrentWithIncludeDeprecated(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"index.md": "---\nokf_version: \"0.3\"\n---\n",
		"a.md":     "---\ntype: Reference\n---\n",
	})
	code, stdout, stderr := runOKFIn(t, dir, "list", "--current", "--include-deprecated")
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "okf: ") {
		t.Errorf("stderr = %q, want it to start with \"okf: \"", stderr)
	}
}
