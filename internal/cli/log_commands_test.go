package cli_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// okf log と okf init --timezone(決定 D70〜D72)のうち、ケースのディレクトリで固定しないもの。
//
// 断る場合は、write_commands_test.go と同じ理由でここに置く。error の文は <対象>: <番兵の文>[: <理由>] の
// 形までしか決まっていないので、標準エラーは完全一致で比べない。終了コード 2、空の標準出力、"okf: " で
// 始まる 1 行で番兵の文を含む標準エラー、変わらない木を確かめる(設計 2.4)。

// textLogNotEditable は ErrLogNotEditable の文(D70、D71)。
const textLogNotEditable = "log cannot be edited in place"

// logFiles は okf log を試すバンドル。違反はない(README.md は not-a-concept の警告)。
var logFiles = map[string]string{
	"index.md":         "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"metrics/index.md": "# Metric\n\n* [Revenue](revenue.md)\n",
	"metrics/revenue.md": "---\ntype: \"Metric\"\ngenerated: { by: \"human:alice\", at: \"2026-09-01T00:00:00Z\" }\n" +
		"title: \"Revenue\"\n---\n",
	"log.md":    "# Update Log\n\n## 2026-09-01\n* **Creation**: Revenue を作った\n",
	"README.md": "# Readme\n",
}

// olderLog は logFiles の log.md の 9 月 1 日の節。
const olderLog = "\n## 2026-09-01\n* **Creation**: Revenue を作った\n"

// timezoneIndex は、frontmatter の x-okfcli-timezone の行が line のルートの index.md。
func timezoneIndex(line string) string {
	return "---\nokf_version: \"0.3\"\n" + line + "\n---\n\n# Directories\n\n* [metrics](metrics/)\n"
}

// logFilesWith は logFiles に files を重ねたもの。
func logFilesWith(files map[string]string) map[string]string {
	out := maps.Clone(logFiles)
	maps.Copy(out, files)
	return out
}

func TestLogCommandRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		files    map[string]string // logFiles に重ねる
		args     []string
		contains []string
	}{
		// 文はちょうど 1 つ。改行、前後の空白、空の文は断る(D70)。
		{"no message", nil, []string{"log"}, nil},
		{"two messages", nil, []string{"log", "a", "b"}, nil},
		{"empty message", nil, []string{"log", ""}, []string{textInvalid}},
		{"message with a newline", nil, []string{"log", "a\nb"}, []string{textInvalid}},
		{"message with a trailing space", nil, []string{"log", "x "}, []string{textInvalid}},
		// --kind は 1 語。--kind "" は省いたのではなく、空の語。
		{"kind of two words", nil, []string{"log", "x", "--kind", "two words"}, []string{textInvalid}},
		{"empty kind", nil, []string{"log", "x", "--kind", ""}, []string{textInvalid}},
		// --dir は今あるディレクトリだけ。--dir "" は省いたのではない(ルートは --dir を省いて表す)。
		{"dir that does not exist", nil, []string{"log", "x", "--dir", "nope"}, []string{textInvalid}},
		{"empty dir", nil, []string{"log", "x", "--dir", ""}, nil},
		{"dir outside the bundle", nil, []string{"log", "x", "--dir", "../x"}, []string{textInvalid}},
		{"dir that is a file", nil, []string{"log", "x", "--dir", "README.md"}, []string{textInvalid}},
		// D70、D71: 足せない log.md。ハーネスの今は 2026-09-01T00:00:00Z。
		{"log.md with frontmatter", map[string]string{"log.md": "---\ntitle: Log\n---\n\n## 2026-09-01\n* a\n"}, []string{"log", "x"}, []string{textLogNotEditable}},
		{"first heading in the future", map[string]string{"log.md": "# Update Log\n\n## 2026-09-02\n* a\n"}, []string{"log", "x"}, []string{textLogNotEditable}},
		{"paragraph in today's section", map[string]string{"log.md": "# Log\n\n## 2026-09-01\nDid things.\n"}, []string{"log", "x"}, []string{textLogNotEditable}},
		// D72: 読めないタイムゾーンは断る。黙って UTC にしない。
		{"unknown time zone", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "Mars/Olympus"`)}, []string{"log", "x"}, []string{textInvalid}},
		{"Local time zone", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "Local"`)}, []string{"log", "x"}, []string{textInvalid}},
		{"time zone that is not a string", map[string]string{"index.md": timezoneIndex("x-okfcli-timezone: 9")}, []string{"log", "x"}, []string{textInvalid}},
		// フラグ。
		{"log format dot", nil, []string{"log", "x", "--format", "dot"}, nil},
		{"log now soon", nil, []string{"log", "x", "--now", "soon"}, nil},
		// okf init --timezone(D72)。読めない名前では何も作らない。--timezone "" は省いたのではない。
		{"init unknown time zone", nil, []string{"init", "--timezone", "Mars/Olympus"}, []string{textInvalid}},
		{"init unknown time zone in a new dir", nil, []string{"init", "acme", "--timezone", "Mars/Olympus"}, []string{textInvalid}},
		{"init Local time zone", nil, []string{"init", "--timezone", "Local"}, []string{textInvalid}},
		{"init empty time zone", nil, []string{"init", "--timezone", ""}, nil},
		{"init other time zone", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "UTC"`)}, []string{"init", "--timezone", "Asia/Tokyo"}, []string{textInvalid}},
		{"init flow mapping", map[string]string{"index.md": "---\n{okf_version: \"0.3\", title: Acme}\n---\n"}, []string{"init", "--timezone", "Asia/Tokyo"}, []string{textNotEditable}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, logFilesWith(tt.files))
			before := snapshot(t, root)

			code, stdout, stderr := runOKFIn(t, root, tt.args...)
			assertFailed(t, tt.args, code, stdout, stderr, tt.contains...)
			assertSameTree(t, root, before)
		})
	}
}

// logAndCheck は dir で okf log(args)を流し、終了コード 0、標準出力 wantStdout、空の標準エラーを確かめる。
// 流す前に okf check が 0 で終わるバンドル(root)なら、流した後も 0 で終わることを確かめる
// (設計「足した後のファイルに check の違反が増えないことを確かめてから書きます」)。
func logAndCheck(t *testing.T, dir, root, wantStdout string, args ...string) {
	t.Helper()
	before, _, _ := runOKFIn(t, dir, "check", "--root", root)
	run(t, dir, 0, wantStdout, args...)
	if after, stdout, _ := runOKFIn(t, dir, "check", "--root", root); before == 0 && after != 0 {
		t.Errorf("okf check = %d after okf %q, 0 before:\n%s", after, args, stdout)
	}
}

// 同じ引数で 2 回流すと 2 行足す。どちらもファイルのパスを出す(設計「流すたびに 1 つの記録」)。
func TestLogTwice(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, logFiles)
	for range 2 {
		logAndCheck(t, root, root, "log.md\n", "log", "Revenue の定義に返金の扱いを足した", "--now", "2026-09-10")
	}
	want := "# Update Log\n\n## 2026-09-10\n" +
		"* **Update**: Revenue の定義に返金の扱いを足した\n" +
		"* **Update**: Revenue の定義に返金の扱いを足した\n" + olderLog
	if got := readOut(t, root, "log.md"); got != want {
		t.Errorf("log.md =\n%q\nwant\n%q", got, want)
	}
}

// --root がなければ Env.Dir から上へたどってルートを見つける。--dir は作業ディレクトリからではなく
// ルートからのディレクトリで、省けばルートの log.md。出すパスはルートからのもの。
func TestLogFindsTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	acme := map[string]string{}
	for p, body := range logFiles {
		acme["acme/"+p] = body
	}
	writeFiles(t, base, acme)
	root := filepath.Join(base, "acme")
	metrics := filepath.Join(root, "metrics")

	logAndCheck(t, metrics, root, "log.md\n", "log", "a", "--now", "2026-09-10")
	logAndCheck(t, metrics, root, "metrics/log.md\n", "log", "b", "--dir", "metrics", "--now", "2026-09-10")
	logAndCheck(t, base, root, "log.md\n", "--root", "acme", "log", "c", "--now", "2026-09-10")
	logAndCheck(t, base, root, "metrics/log.md\n", "log", "d", "--root", "acme", "--dir", "metrics/", "--now", "2026-09-10")

	for p, want := range map[string]string{
		"acme/log.md":         "# Update Log\n\n## 2026-09-10\n* **Update**: a\n* **Update**: c\n" + olderLog,
		"acme/metrics/log.md": "# Update Log\n\n## 2026-09-10\n* **Update**: b\n* **Update**: d\n",
	} {
		if got := readOut(t, base, p); got != want {
			t.Errorf("%s =\n%q\nwant\n%q", p, got, want)
		}
	}
	for _, p := range []string{"log.md", "acme/metrics/metrics"} {
		if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(p))); err == nil {
			t.Errorf("okf log made %s", p)
		}
	}
}

// D72: タイムゾーンが効くのは okf log の見出しだけ。verify の時刻は UTC のまま書く。--now の日付だけの値は
// UTC の 0 時なので、UTC より西のタイムゾーンでは前の日の見出しになる。
func TestLogTimeZoneOnlyAffectsTheHeading(t *testing.T) {
	t.Parallel()
	t.Run("Tokyo", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeFiles(t, root, logFilesWith(map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "Asia/Tokyo"`)}))

		run(t, root, 0, "metrics/revenue.md\n", "verify", "metrics/revenue", "--by", "human:bob", "--now", "2026-09-10T20:00:00Z")
		logAndCheck(t, root, root, "log.md\n", "log", "Revenue を確かめた", "--now", "2026-09-10T20:00:00Z")

		const verified = "verified: { by: \"human:bob\", at: \"2026-09-10T20:00:00Z\" }\n"
		if got := readOut(t, root, "metrics/revenue.md"); !strings.Contains(got, verified) {
			t.Errorf("metrics/revenue.md = %q, want the line %q", got, verified)
		}
		if got, want := readOut(t, root, "log.md"), "# Update Log\n\n## 2026-09-11\n* **Update**: Revenue を確かめた\n"+olderLog; got != want {
			t.Errorf("log.md =\n%q\nwant\n%q", got, want)
		}
	})
	t.Run("New York with a date", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeFiles(t, root, logFilesWith(map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "America/New_York"`)}))

		logAndCheck(t, root, root, "log.md\n", "log", "x", "--now", "2026-09-10")
		if got, want := readOut(t, root, "log.md"), "# Update Log\n\n## 2026-09-09\n* **Update**: x\n"+olderLog; got != want {
			t.Errorf("log.md =\n%q\nwant\n%q", got, want)
		}
	})
}

// 設計の okf init acme --timezone Asia/Tokyo。同じ値でもう一度流しても、--timezone なしで流しても何も変えない。
// その後の okf log はそのタイムゾーンの日付を書き、バンドルは違反も警告もない。
func TestInitTimezoneThenLog(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	root := filepath.Join(base, "acme")

	run(t, base, 0, "index.md\n", "init", "acme", "--timezone", "Asia/Tokyo")
	run(t, base, 0, "", "init", "acme", "--timezone", "Asia/Tokyo")
	run(t, base, 0, "{\n  \"changed\": []\n}\n", "init", "acme", "--timezone", "Asia/Tokyo", "--format", "json")
	run(t, base, 0, "", "init", "acme")
	logAndCheck(t, base, root, "log.md\n", "--root", "acme", "log", "Initialized the bundle", "--kind", "Initialization", "--now", "2026-09-10T20:00:00Z")

	for p, want := range map[string]string{
		"acme/index.md": "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\"\n---\n",
		"acme/log.md":   "# Update Log\n\n## 2026-09-11\n* **Initialization**: Initialized the bundle\n",
	} {
		if got := readOut(t, base, p); got != want {
			t.Errorf("%s =\n%q\nwant\n%q", p, got, want)
		}
	}
	run(t, base, 0, "conformant: 0 violations, 0 warnings\n", "check", "acme")
}
