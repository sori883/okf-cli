package cli_test

import "testing"

// --by に空の文字列を明示的に渡したら、--by を省いたのとは違い、正しくない actor として断る(3.10)。
func TestNewRefusesEmptyBy(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, writeBundle)
	before := snapshot(t, root)

	args := []string{"new", "metrics/margin", "--type", "Metric", "--by", ""}
	code, stdout, stderr := runOKFIn(t, root, args...)
	assertFailed(t, args, code, stdout, stderr, textInvalid)
	assertSameTree(t, root, before)
}
