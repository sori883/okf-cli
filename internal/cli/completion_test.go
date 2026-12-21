package cli_test

import (
	"testing"
)

// okf completion <shell> は補完のスクリプトを標準出力に出して 0 で終わる(設計 5.3 ステップ 5)。
// 中身は cobra が作るので確かめない(設計 5.1 規則 2)。
func TestCompletionPrintsScript(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := runOKFIn(t, t.TempDir(), "completion", shell)
			if code != 0 {
				t.Errorf("okf completion %s: exit code = %d, want 0", shell, code)
			}
			if stdout == "" {
				t.Errorf("okf completion %s: stdout is empty, want a script", shell)
			}
			if stderr != "" {
				t.Errorf("okf completion %s: stderr = %q, want empty", shell, stderr)
			}
		})
	}
}

// 知らないシェルは引数の誤りなので 2 で終わり、標準出力には何も出さない(設計 2.4)。
func TestCompletionUnknownShell(t *testing.T) {
	t.Parallel()
	code, stdout, _ := runOKFIn(t, t.TempDir(), "completion", "tcsh")
	if code != 2 {
		t.Errorf("okf completion tcsh: exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Errorf("okf completion tcsh: stdout = %q, want empty", stdout)
	}
}
