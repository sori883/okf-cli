package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/cli"
)

// runOKF は一時ディレクトリを作業ディレクトリにして okf を流す。
func runOKF(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = cli.Run(args, cli.Env{
		Dir:     t.TempDir(),
		Now:     harnessNow,
		Version: harnessVersion,
		Stdout:  &out,
		Stderr:  &errOut,
	})
	return code, out.String(), errOut.String()
}

// 引数とフラグの誤りは終了コード 2 で、標準出力は空、標準エラーは "okf: " で始まる(設計 2.4、3.1)。
// 文の中身は cobra が作るので確かめない(5.1 規則 2)。
func TestUsageErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
	}{
		{"unknown command", []string{"nosuchcommand"}},
		{"unknown flag on the root", []string{"--nosuchflag"}},
		{"unknown flag on a command", []string{"version", "--nosuchflag"}},
		{"format yaml", []string{"version", "--format", "yaml"}},
		{"format yaml before the command", []string{"--format", "yaml", "version"}},
		{"format dot is only for graph", []string{"version", "--format", "dot"}},
		{"format mermaid is only for graph", []string{"version", "--format", "mermaid"}},
		{"now soon", []string{"version", "--now", "soon"}},
		{"now soon before the command", []string{"--now", "soon", "version"}},
		// D24: --now takes only the two forms of ParseTimestamp (D22).
		{"now with a lowercase t and z", []string{"version", "--now", "2026-09-01t00:00:00z"}},
		{"now with a space separator", []string{"version", "--now", "2026-09-01 00:00:00Z"}},
		{"now with a leap second", []string{"version", "--now", "2026-06-30T23:59:60Z"}},
		{"now without an offset", []string{"version", "--now", "2026-09-01T00:00:00"}},
		{"version extra", []string{"version", "extra"}},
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

func TestUsageAccepted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
	}{
		{"help", []string{"--help"}},
		{"help of a command", []string{"version", "--help"}},
		// D24: the two forms of ParseTimestamp.
		{"now as a date-time", []string{"version", "--now", "2026-09-01T00:00:00Z"}},
		{"now as a full-date", []string{"version", "--now", "2026-09-01"}},
		{"now before the command", []string{"--now", "2026-09-01T09:00:00+09:00", "version"}},
		{"format text", []string{"version", "--format", "text"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, _, stderr := runOKF(t, tt.args...)
			if code != 0 {
				t.Errorf("okf %q: exit code = %d, want 0 (stderr %q)", tt.args, code, stderr)
			}
		})
	}
}
