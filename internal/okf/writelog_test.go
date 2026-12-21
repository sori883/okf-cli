package okf_test

import (
	"cmp"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// WriteLog(決定 D70〜D72)。書くファイルの場所、日付のタイムゾーン、断る場合に木が変わらないこと、
// 書き込みの安全(D55)を確かめる。足し方そのものは appendlog_test.go が確かめる。

// logNow は WriteLog の時刻。UTC では 9 月 10 日、日本時間(UTC+9)では 9 月 11 日。
var logNow = time.Date(2026, 9, 10, 20, 0, 0, 0, time.UTC)

// logBundle は log.md を書くバンドル。違反も警告もない。
var logBundle = map[string]string{
	"index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md)\n",
	"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\n---\n",
	"README.md":          "# Readme\n",
}

// newLog は、date の見出しに logX だけを持つ新しい log.md。
func newLog(date string) string { return "# Update Log\n\n## " + date + "\n" + entryX }

// timezoneIndex は、frontmatter の x-okfcli-timezone の行が line のルートの index.md。
func timezoneIndex(line string) string {
	return "---\nokf_version: \"0.3\"\n" + line + "\n---\n\n# Directories\n\n* [metrics](metrics/)\n"
}

// bundleWith は writeTree に渡す、logBundle に files を重ねたもの。値が "" のファイルは除く
// (/ で終わるキーは writeTree の空のディレクトリ)。
func bundleWith(files map[string]string) map[string]string {
	out := maps.Clone(logBundle)
	for p, body := range files {
		if body == "" && !strings.HasSuffix(p, "/") {
			delete(out, p)
			continue
		}
		out[p] = body
	}
	return out
}

// log.md がなければ作り、そのバンドル相対パスを返す。dir は "" ならルートで、末尾の / は 1 つまで受ける。
// ディレクトリは作らない。
func TestWriteLogCreatesTheFile(t *testing.T) {
	t.Parallel()
	tests := []struct{ dir, want string }{
		{"", "log.md"}, // ルート
		{"metrics", "metrics/log.md"},
		{"metrics/", "metrics/log.md"},
		{"a/b", "a/b/log.md"},
		{"概念", "概念/log.md"},
	}
	for _, tt := range tests {
		t.Run("dir "+tt.dir, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, bundleWith(map[string]string{"a/b/": "", "概念/": ""}))
			before := snapshotTree(t, root)

			p, err := okf.WriteLog(root, tt.dir, logX, logNow)
			if err != nil {
				t.Fatalf("WriteLog(%q): %v", tt.dir, err)
			}
			if p != tt.want {
				t.Errorf("WriteLog(%q) = %q, want %q", tt.dir, p, tt.want)
			}
			assertTree(t, root, withFiles(before, map[string]string{tt.want: newLog("2026-09-10")}))
			if b := readRoot(t, root); !b.Conformant() {
				t.Errorf("the bundle is not conformant after WriteLog:%s", formatDiags(b.Diagnostics))
			}
		})
	}
}

// 今ある log.md には足す(AppendLog と同じ)。ほかのファイルは変えない。
func TestWriteLogAppends(t *testing.T) {
	t.Parallel()
	const older = "# Update Log\n\n## 2026-09-01\n* **Creation**: Revenue を作った\n"
	tests := []struct {
		name, dir, path, before, after string
	}{
		{"new day", "", "log.md", older, "# Update Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* **Creation**: Revenue を作った\n"},
		{"same day", "", "log.md", newLog("2026-09-10"), newLog("2026-09-10") + entryX},
		{"subdirectory", "metrics", "metrics/log.md", older, "# Update Log\n\n## 2026-09-10\n" + entryX + "\n## 2026-09-01\n* **Creation**: Revenue を作った\n"},
		{"CRLF", "", "log.md", "# Log\r\n\r\n## 2026-09-01\r\n* a\r\n", "# Log\r\n\r\n## 2026-09-10\r\n* **Update**: x\r\n\r\n## 2026-09-01\r\n* a\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			files := map[string]string{"log.md": older}
			files[tt.path] = tt.before
			writeTree(t, root, bundleWith(files))
			before := snapshotTree(t, root)

			p, err := okf.WriteLog(root, tt.dir, logX, logNow)
			if err != nil || p != tt.path {
				t.Fatalf("WriteLog(%q) = %q, %v; want %q", tt.dir, p, err, tt.path)
			}
			assertTree(t, root, withFiles(before, map[string]string{tt.path: tt.after}))
		})
	}
}

// 同じ引数で 2 回流すと 2 行足す。
func TestWriteLogTwice(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, logBundle)
	for range 2 {
		if _, err := okf.WriteLog(root, "", logX, logNow); err != nil {
			t.Fatalf("WriteLog: %v", err)
		}
	}
	if got, want := readFile(t, root, "log.md"), newLog("2026-09-10")+entryX; got != want {
		t.Errorf("log.md = %q, want %q", got, want)
	}
}

// 置き換えは元のファイルの権限を保つ(D55)。
func TestWriteLogKeepsPermissions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("permissions do not apply on Windows")
	}
	root := t.TempDir()
	writeTree(t, root, bundleWith(map[string]string{"log.md": newLog("2026-09-01")}))
	p := filepath.Join(root, "log.md")
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := okf.WriteLog(root, "", logX, logNow); err != nil {
		t.Fatalf("WriteLog: %v", err)
	}
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Errorf("log.md mode = %v, want 0600", got)
	}
}

// D72: 見出しの日付は now をバンドルのタイムゾーンで見た日付。タイムゾーンはルートの index.md の
// frontmatter の x-okfcli-timezone(IANA の名前)で、ないか欠落の形なら UTC。サブディレクトリの log.md も
// ルートの index.md で決め、サブディレクトリの index.md は見ない。now の持つタイムゾーンは使わない。
func TestWriteLogTimeZone(t *testing.T) {
	t.Parallel()
	jst := time.FixedZone("JST", 9*60*60)
	tests := []struct {
		name  string
		files map[string]string // logBundle に重ねる。"" はファイルを除く
		now   time.Time
		want  string
	}{
		{"no index.md", map[string]string{"index.md": ""}, logNow, "2026-09-10"},
		{"index.md without frontmatter", map[string]string{"index.md": "# Directories\n\n* [metrics](metrics/)\n"}, logNow, "2026-09-10"},
		{"no key", nil, logNow, "2026-09-10"},
		{"Tokyo", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "Asia/Tokyo"`)}, logNow, "2026-09-11"},
		{"plain Tokyo", map[string]string{"index.md": timezoneIndex("x-okfcli-timezone: Asia/Tokyo")}, logNow, "2026-09-11"},
		{"UTC", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "UTC"`)}, logNow, "2026-09-10"},
		{"New York", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "America/New_York"`)}, time.Date(2026, 9, 10, 2, 0, 0, 0, time.UTC), "2026-09-09"},
		// 日本時間の 0 時の前後。
		{"just before midnight in Tokyo", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "Asia/Tokyo"`)}, time.Date(2026, 9, 10, 14, 59, 59, 0, time.UTC), "2026-09-10"},
		{"midnight in Tokyo", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: "Asia/Tokyo"`)}, time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC), "2026-09-11"},
		// now のタイムゾーンは使わない(UTC で 9 月 10 日 20 時)。
		{"now in another zone", nil, time.Date(2026, 9, 11, 5, 0, 0, 0, jst), "2026-09-10"},
		// 欠落の形(§11.2 規則 1)は、キーがないのと同じ。
		{"empty value", map[string]string{"index.md": timezoneIndex("x-okfcli-timezone:")}, logNow, "2026-09-10"},
		{"tilde", map[string]string{"index.md": timezoneIndex("x-okfcli-timezone: ~")}, logNow, "2026-09-10"},
		{"null", map[string]string{"index.md": timezoneIndex("x-okfcli-timezone: null")}, logNow, "2026-09-10"},
		{"empty string", map[string]string{"index.md": timezoneIndex(`x-okfcli-timezone: ""`)}, logNow, "2026-09-10"},
	}
	for _, tt := range tests {
		for _, dir := range []string{"", "metrics"} {
			t.Run(tt.name+" in "+cmp.Or(dir, "the root"), func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				writeTree(t, root, bundleWith(tt.files))
				before := snapshotTree(t, root)

				p, err := okf.WriteLog(root, dir, logX, tt.now)
				if err != nil {
					t.Fatalf("WriteLog: %v", err)
				}
				assertTree(t, root, withFiles(before, map[string]string{p: newLog(tt.want)}))
			})
		}
	}
	t.Run("subdirectory index.md", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeTree(t, root, bundleWith(map[string]string{
			"index.md":         timezoneIndex(`x-okfcli-timezone: "Asia/Tokyo"`),
			"metrics/index.md": "---\nx-okfcli-timezone: \"America/New_York\"\n---\n\n# Metric\n",
		}))
		if _, err := okf.WriteLog(root, "metrics", logX, logNow); err != nil {
			t.Fatalf("WriteLog: %v", err)
		}
		if got, want := readFile(t, root, "metrics/log.md"), newLog("2026-09-11"); got != want {
			t.Errorf("metrics/log.md = %q, want %q", got, want)
		}
	})
}

// D72: 読めないタイムゾーンの値は ErrInvalidValue で断り、黙って UTC にしない。何も書かない。
// Local はマシンごとに違うので断る。
func TestWriteLogTimeZoneRefuses(t *testing.T) {
	t.Parallel()
	lines := []string{
		`x-okfcli-timezone: "Mars/Olympus"`,
		`x-okfcli-timezone: "Local"`,
		`x-okfcli-timezone: "asia tokyo"`,
		"x-okfcli-timezone: 9",
		"x-okfcli-timezone: [Asia/Tokyo]",
		"x-okfcli-timezone: {a: b}",
		"x-okfcli-timezone: true",
	}
	logs := []struct{ name, log string }{{"no log.md", ""}, {"log.md", newLog("2026-09-01")}}
	for _, line := range lines {
		for _, l := range logs {
			t.Run(line+" with "+l.name, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				writeTree(t, root, bundleWith(map[string]string{"index.md": timezoneIndex(line), "log.md": l.log}))
				before := snapshotTree(t, root)

				p, err := okf.WriteLog(root, "", logX, logNow)
				if !errors.Is(err, okf.ErrInvalidValue) {
					t.Errorf("WriteLog = %q, %v; want ErrInvalidValue", p, err)
				}
				assertTree(t, root, before)
			})
		}
	}
	// ルートの index.md の frontmatter が YAML のマッピングとして読めなければ、UTC にせず断る(番兵は問わない)。
	for name, index := range map[string]string{
		"invalid YAML":  "---\nx-okfcli-timezone: [unclosed\n---\n",
		"not a mapping": "---\n- Asia/Tokyo\n---\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, bundleWith(map[string]string{"index.md": index}))
			before := snapshotTree(t, root)

			if p, err := okf.WriteLog(root, "", logX, logNow); err == nil {
				t.Errorf("WriteLog = %q, nil; want an error", p)
			}
			assertTree(t, root, before)
		})
	}
}

// D71: 最初の日付の見出しが、バンドルのタイムゾーンで見た今日より後なら ErrLogNotEditable。
// タイムゾーンを西へ変えた直後は、今日が最新の見出しより前になる(設計「ログの日付のタイムゾーン」)。
func TestWriteLogDateOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, index, log string
		now              time.Time
	}{
		{"later heading in Tokyo", timezoneIndex(`x-okfcli-timezone: "Asia/Tokyo"`), newLog("2026-09-12"), logNow},
		{"later heading in UTC", logBundle["index.md"], newLog("2026-09-11"), logNow},
		{"moved west", timezoneIndex(`x-okfcli-timezone: "America/New_York"`), newLog("2026-09-10"), time.Date(2026, 9, 10, 2, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, bundleWith(map[string]string{"index.md": tt.index, "log.md": tt.log}))
			before := snapshotTree(t, root)

			p, err := okf.WriteLog(root, "", logX, tt.now)
			if !errors.Is(err, okf.ErrLogNotEditable) {
				t.Errorf("WriteLog = %q, %v; want ErrLogNotEditable", p, err)
			}
			assertTree(t, root, before)
		})
	}
}

// 断る log.md の形とエントリ(D70)。木は変えない。
func TestWriteLogRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		log  string // "" ならファイルがない
		e    okf.LogEntry
		want error
	}{
		{"frontmatter", "---\ntitle: Log\n---\n\n## 2026-09-10\n* a\n", logX, okf.ErrLogNotEditable},
		{"paragraph today", "# Log\n\n## 2026-09-10\nDid things.\n", logX, okf.ErrLogNotEditable},
		{"empty message", "", okf.LogEntry{Kind: "Update", Message: ""}, okf.ErrInvalidValue},
		{"newline in the message", newLog("2026-09-01"), okf.LogEntry{Kind: "Update", Message: "a\nb"}, okf.ErrInvalidValue},
		{"two words", "", okf.LogEntry{Kind: "two words", Message: "x"}, okf.ErrInvalidValue},
		{"empty kind", newLog("2026-09-01"), okf.LogEntry{Kind: "", Message: "x"}, okf.ErrInvalidValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, bundleWith(map[string]string{"log.md": tt.log}))
			before := snapshotTree(t, root)

			p, err := okf.WriteLog(root, "", tt.e, logNow)
			if !errors.Is(err, tt.want) {
				t.Errorf("WriteLog = %q, %v; want %v", p, err, tt.want)
			}
			assertTree(t, root, before)
		})
	}
}

// dir はバンドルにあるディレクトリだけ。okf log はディレクトリを作らない。形は okf new の ID と同じ規則
// (D51: / で始まらない、\ と空の要素と . と .. と . で始まる要素を含まない)で、末尾の / は 1 つまで。
// "." も断る(ルートは dir を省いて表す)。どれも ErrInvalidValue で、木は変えない。
func TestWriteLogDirRefuses(t *testing.T) {
	t.Parallel()
	dirs := []string{
		"nope",
		"metrics/nope",
		"README.md",
		"metrics/revenue.md",
		"/metrics",
		`metrics\sub`,
		"metrics//",
		"metrics//sub",
		"./metrics",
		"metrics/.",
		".",
		"..",
		"../x",
		"metrics/..",
		".hidden",
		"metrics/.drafts",
	}
	for _, dir := range dirs {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, bundleWith(map[string]string{".hidden/": "", "metrics/.drafts/": "", "metrics/sub/": ""}))
			before := snapshotTree(t, root)

			p, err := okf.WriteLog(root, dir, logX, logNow)
			if !errors.Is(err, okf.ErrInvalidValue) {
				t.Errorf("WriteLog(%q) = %q, %v; want ErrInvalidValue", dir, p, err)
			}
			assertTree(t, root, before)
		})
	}
}

// シンボリックリンクはたどらない(D01)。dir がシンボリックリンクのディレクトリ、log.md がシンボリックリンクか
// 通常のファイルでないなら断る(番兵は問わない)。木もリンクの先も変えない。
func TestWriteLogSymbolicLinks(t *testing.T) {
	t.Parallel()
	t.Run("directory link inside the bundle", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeTree(t, root, logBundle)
		symlinkOrSkip(t, filepath.Join(root, "metrics"), filepath.Join(root, "linked"))
		before := snapshotTree(t, root)

		if p, err := okf.WriteLog(root, "linked", logX, logNow); err == nil {
			t.Errorf("WriteLog through a directory link = %q, nil; want an error", p)
		}
		assertTree(t, root, before)
	})
	t.Run("directory link outside the bundle", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		root := filepath.Join(base, "acme")
		writeTree(t, base, map[string]string{"outside/notes.txt": "notes\n", "acme/index.md": logBundle["index.md"]})
		symlinkOrSkip(t, filepath.Join(base, "outside"), filepath.Join(root, "linked"))
		before := snapshotTree(t, base)

		if p, err := okf.WriteLog(root, "linked", logX, logNow); err == nil {
			t.Errorf("WriteLog through a directory link = %q, nil; want an error", p)
		}
		assertTree(t, base, before)
	})
	t.Run("log.md links to a file", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		root := filepath.Join(base, "acme")
		writeTree(t, base, map[string]string{"outside.md": newLog("2026-09-01"), "acme/index.md": logBundle["index.md"]})
		symlinkOrSkip(t, filepath.Join(base, "outside.md"), filepath.Join(root, "log.md"))
		before := snapshotTree(t, base)

		if p, err := okf.WriteLog(root, "", logX, logNow); err == nil {
			t.Errorf("WriteLog over a link = %q, nil; want an error", p)
		}
		assertTree(t, base, before)
	})
	t.Run("dangling log.md link", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		root := filepath.Join(base, "acme")
		writeTree(t, base, map[string]string{"acme/index.md": logBundle["index.md"]})
		symlinkOrSkip(t, filepath.Join(base, "outside.md"), filepath.Join(root, "log.md"))
		before := snapshotTree(t, base)

		if p, err := okf.WriteLog(root, "", logX, logNow); err == nil {
			t.Errorf("WriteLog over a dangling link = %q, nil; want an error", p)
		}
		assertTree(t, base, before)
	})
	t.Run("log.md is a directory", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeTree(t, root, bundleWith(map[string]string{"log.md/": ""}))
		before := snapshotTree(t, root)

		if p, err := okf.WriteLog(root, "", logX, logNow); err == nil {
			t.Errorf("WriteLog over a directory = %q, nil; want an error", p)
		}
		assertTree(t, root, before)
	})
}

// 書き込みが失敗したら、元のファイルのバイト列が残り、一時ファイルも作りかけのファイルも残らない(D55)。
func TestWriteLogWriteFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	tests := []struct {
		name, readOnly, dir string
		files               map[string]string
	}{
		{"existing root log.md", ".", "", map[string]string{"log.md": newLog("2026-09-01")}},
		{"new root log.md", ".", "", nil},
		{"existing subdirectory log.md", "metrics", "metrics", map[string]string{"metrics/log.md": newLog("2026-09-01")}},
		{"new subdirectory log.md", "metrics", "metrics", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, bundleWith(tt.files))
			before := snapshotTree(t, root)
			makeReadOnly(t, root, tt.readOnly)

			p, err := okf.WriteLog(root, tt.dir, logX, logNow)
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("WriteLog = %q, %v; want an error wrapping fs.ErrPermission", p, err)
			}
			assertTree(t, root, before)
		})
	}
}

// ルートがなければ fs.ErrNotExist(Read と同じ)。
func TestWriteLogWithoutRoot(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "nope")
	if p, err := okf.WriteLog(root, "", logX, logNow); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("WriteLog = %q, %v; want fs.ErrNotExist", p, err)
	}
}
