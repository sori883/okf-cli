package cli_test

import (
	"runtime"
	"testing"
)

// テキストの出力で、制御文字を含むパスは Go の %q で引用する(設計 3.1、D61)。
// 1 行が 1 つの診断に対応することを保つ。JSON には引用をかけない。
func TestCheckQuotesControlCharacters(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("file names cannot hold tabs or newlines on Windows")
	}
	notMapping := "---\n- a\n---\n"
	base := t.TempDir()
	writeFiles(t, base, map[string]string{
		"new\nline.md": notMapping,
		"tab\there.md": notMapping,
	})

	code, stdout, stderr := runOKFIn(t, base, "check")
	want := `"new\nline.md":1: violation: invalid-frontmatter: frontmatter is not a YAML mapping` + "\n" +
		`"tab\there.md":1: violation: invalid-frontmatter: frontmatter is not a YAML mapping` + "\n" +
		"not conformant: 2 violations, 0 warnings\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Errorf("okf check: code %d, stdout %q, stderr %q; want code 1, stdout %q, empty stderr", code, stdout, stderr, want)
	}

	code, stdout, _ = runOKFIn(t, base, "check", "--format", "json")
	wantJSON := `{
  "conformant": false,
  "violations": [
    {
      "path": "new\nline.md",
      "line": 1,
      "code": "invalid-frontmatter",
      "message": "frontmatter is not a YAML mapping"
    },
    {
      "path": "tab\there.md",
      "line": 1,
      "code": "invalid-frontmatter",
      "message": "frontmatter is not a YAML mapping"
    }
  ],
  "warnings": []
}
`
	if code != 1 || stdout != wantJSON {
		t.Errorf("okf check --format json: code %d, stdout:\n%s\nwant code 1, stdout:\n%s", code, stdout, wantJSON)
	}
}
