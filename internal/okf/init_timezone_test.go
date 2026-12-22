package okf_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// okf init --timezone(決定 D72)。ルートの index.md の x-okfcli-timezone を、キーがなければ足し、同じ値が
// あれば何もせず、違う値があれば断る。okf_version は Init と同じに扱い、2 つのキーは 1 回の書き込みで書く。

// tokyo は InitWith で書くタイムゾーン。
var tokyo = okf.InitOptions{Timezone: "Asia/Tokyo"}

// tokyoBlock は、index.md がないときに InitWith(tokyo) が作るファイル。
const tokyoBlock = "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\"\n---\n"

// InitOptions{} の InitWith は Init と同じ(D53 の表)。同じ木から始めて、同じ木、同じ changed、同じ番兵になる。
func TestInitWithoutOptionsIsInit(t *testing.T) {
	t.Parallel()
	indexes := map[string]*string{
		"no index.md":                     nil,
		"no frontmatter":                  new("# Directories\n\n* [metrics](metrics/)\n"),
		"frontmatter without okf_version": new("---\ntitle: Acme   # the name\n---\n\n# Directories\n"),
		"CRLF":                            new("---\r\ntitle: Acme\r\n---\r\n\r\n# Directories\r\n"),
		"okf_version":                     new("---\nokf_version: \"0.3\"\ntitle: Acme\n---\n"),
		"timezone already":                new("---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"UTC\"\n---\n"),
		"flow mapping":                    new("---\n{title: Acme}\n---\n"),
		"invalid YAML":                    new("---\ntitle: [unclosed\n---\n"),
	}
	for name, index := range indexes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"metrics/revenue.md": conceptOnlyType}
			if index != nil {
				files["index.md"] = *index
			}
			viaInit, viaInitWith := t.TempDir(), t.TempDir()
			writeTree(t, viaInit, files)
			writeTree(t, viaInitWith, files)

			wantChanged, wantErr := okf.Init(viaInit)
			changed, err := okf.InitWith(viaInitWith, okf.InitOptions{})
			if changed != wantChanged || !sameSentinel(err, wantErr) {
				t.Errorf("InitWith = %t, %v; Init = %t, %v", changed, err, wantChanged, wantErr)
			}
			assertTree(t, viaInitWith, snapshotTree(t, viaInit))
		})
	}
}

// sameSentinel は a と b が、どちらも nil か、同じ番兵を包んだ error なら true。
func sameSentinel(a, b error) bool {
	for _, s := range []error{okf.ErrNotEditable, okf.ErrNotDirectory, okf.ErrInvalidValue} {
		if errors.Is(a, s) != errors.Is(b, s) {
			return false
		}
	}
	return (a == nil) == (b == nil)
}

// D72: キーがなければ、okf set が新しいキーを足す場所(D49)に x-okfcli-timezone: "<名前>" の 1 行を足す。
// okf_version がなければ、Init と同じくそれも足す。ほかのバイトと改行(D50)は変えない。2 回目は何もしない。
func TestInitWithTimezone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		before *string // index.md の中身。nil ならファイルがない
		after  string
	}{
		{name: "no index.md", before: nil, after: tokyoBlock},
		{name: "empty file", before: new(""), after: tokyoBlock},
		{name: "no frontmatter", before: new("# Acme\n\n* [metrics](metrics/)\n"), after: tokyoBlock + "# Acme\n\n* [metrics](metrics/)\n"},
		{name: "empty frontmatter", before: new("---\n---\n# Acme\n"), after: tokyoBlock + "# Acme\n"},
		{
			name:   "frontmatter without okf_version",
			before: new("---\ntitle: Acme   # the name\nlicense: CC-BY-4.0\n---\n\n# Directories\n"),
			after:  "---\ntitle: Acme   # the name\nlicense: CC-BY-4.0\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\"\n---\n\n# Directories\n",
		},
		{
			name:   "okf_version",
			before: new("---\nokf_version: \"0.3\"\ntitle: Acme\n---\n\n# Old body\n"),
			after:  "---\nokf_version: \"0.3\"\ntitle: Acme\nx-okfcli-timezone: \"Asia/Tokyo\"\n---\n\n# Old body\n",
		},
		{
			name:   "CRLF",
			before: new("---\r\ntitle: Acme\r\n---\r\n\r\n# Directories\r\n"),
			after:  "---\r\ntitle: Acme\r\nokf_version: \"0.3\"\r\nx-okfcli-timezone: \"Asia/Tokyo\"\r\n---\r\n\r\n# Directories\r\n",
		},
		{
			name:   "document end marker",
			before: new("---\ntitle: Acme\n...\n---\n"),
			after:  "---\ntitle: Acme\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\"\n...\n---\n",
		},
		// 同じ値がすでにある(書き方は問わない)。okf_version だけを足す。
		{
			name:   "same value without okf_version",
			before: new("---\nx-okfcli-timezone: Asia/Tokyo\n---\n"),
			after:  "---\nx-okfcli-timezone: Asia/Tokyo\nokf_version: \"0.3\"\n---\n",
		},
		// 欠落の形(§11.2 規則 1)は、その値を置き換える。行末のコメントは残す(D49)。
		{
			name:   "empty value",
			before: new("---\nokf_version: \"0.3\"\nx-okfcli-timezone:\n---\n"),
			after:  "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\"\n---\n",
		},
		{
			name:   "tilde with a comment",
			before: new("---\nokf_version: \"0.3\"\nx-okfcli-timezone: ~ # set later\ntitle: Acme\n---\n"),
			after:  "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\" # set later\ntitle: Acme\n---\n",
		},
		{
			name:   "empty string",
			before: new("---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"\"\n---\n"),
			after:  "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"Asia/Tokyo\"\n---\n",
		},
		{
			name:   "missing value without okf_version",
			before: new("---\nx-okfcli-timezone: ~\n---\n"),
			after:  "---\nx-okfcli-timezone: \"Asia/Tokyo\"\nokf_version: \"0.3\"\n---\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			files := map[string]string{"metrics/revenue.md": conceptOnlyType, "README.md": "# Readme\n"}
			if tt.before != nil {
				files["index.md"] = *tt.before
			}
			writeTree(t, root, files)
			want := withFiles(snapshotTree(t, root), map[string]string{"index.md": tt.after})

			changed, err := okf.InitWith(root, tokyo)
			if err != nil || !changed {
				t.Fatalf("InitWith = %t, %v; want true, nil", changed, err)
			}
			assertTree(t, root, want)

			changed, err = okf.InitWith(root, tokyo)
			if err != nil || changed {
				t.Errorf("InitWith a second time = %t, %v; want false, nil", changed, err)
			}
			assertTree(t, root, want)
		})
	}
}

// 同じ値がすでにあり okf_version もあれば、何もしない(書き方は問わない)。
func TestInitWithSameTimezone(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		`x-okfcli-timezone: "Asia/Tokyo"`,
		"x-okfcli-timezone: Asia/Tokyo",
		"x-okfcli-timezone: 'Asia/Tokyo'",
		"x-okfcli-timezone: Asia/Tokyo # JST",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n" + line + "\n---\n\n# Directories\n"})
			before := snapshotTree(t, root)

			changed, err := okf.InitWith(root, tokyo)
			if err != nil || changed {
				t.Errorf("InitWith = %t, %v; want false, nil", changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// 書くタイムゾーンは IANA の名前。UTC も名前の 1 つ。
func TestInitWithUTC(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "acme")
	changed, err := okf.InitWith(root, okf.InitOptions{Timezone: "UTC"})
	if err != nil || !changed {
		t.Fatalf("InitWith = %t, %v; want true, nil", changed, err)
	}
	if got, want := readFile(t, root, "index.md"), "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"UTC\"\n---\n"; got != want {
		t.Errorf("index.md = %q, want %q", got, want)
	}
}

// ディレクトリがなければ作る(Init と同じ)。
func TestInitWithTimezoneMakesTheDirectory(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	changed, err := okf.InitWith(filepath.Join(base, "a", "acme"), tokyo)
	if err != nil || !changed {
		t.Fatalf("InitWith = %t, %v; want true, nil", changed, err)
	}
	assertTree(t, base, map[string]string{"a": dirEntry, "a/acme": dirEntry, "a/acme/index.md": tokyoBlock})
}

// D72: 違う値がすでにあれば ErrInvalidValue で断る(読めない値、文字列でない値も違う値)。okf_version が
// なくても、何も書かない。
func TestInitWithOtherTimezone(t *testing.T) {
	t.Parallel()
	for name, index := range map[string]string{
		"UTC":                     "---\nokf_version: \"0.3\"\nx-okfcli-timezone: \"UTC\"\n---\n",
		"other case":              "---\nokf_version: \"0.3\"\nx-okfcli-timezone: asia/tokyo\n---\n",
		"unknown name":            "---\nokf_version: \"0.3\"\nx-okfcli-timezone: Mars/Olympus\n---\n",
		"number":                  "---\nokf_version: \"0.3\"\nx-okfcli-timezone: 9\n---\n",
		"boolean":                 "---\nokf_version: \"0.3\"\nx-okfcli-timezone: true\n---\n",
		"list":                    "---\nokf_version: \"0.3\"\nx-okfcli-timezone: [Asia/Tokyo]\n---\n",
		"mapping":                 "---\nokf_version: \"0.3\"\nx-okfcli-timezone: {a: b}\n---\n",
		"UTC without okf_version": "---\nx-okfcli-timezone: UTC\n---\n\n# Directories\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, map[string]string{"index.md": index})
			before := snapshotTree(t, root)

			changed, err := okf.InitWith(root, tokyo)
			if !errors.Is(err, okf.ErrInvalidValue) || changed {
				t.Errorf("InitWith = %t, %v; want false, ErrInvalidValue", changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// キーを足せない形の frontmatter では、何も書かず ErrNotEditable(D53 と同じ)。okf_version があっても、
// なくても同じ。
func TestInitWithTimezoneNotEditable(t *testing.T) {
	t.Parallel()
	for name, index := range map[string]string{
		"flow mapping":                  "---\n{title: Acme}\n---\n",
		"flow mapping with okf_version": "---\n{okf_version: \"0.3\", title: Acme}\n---\n",
		"invalid YAML":                  "---\ntitle: [unclosed\n---\n",
		"invalid YAML with okf_version": "---\nokf_version: \"0.3\"\ntitle: [unclosed\n---\n",
		"sequence":                      "---\n- okf_version\n---\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, map[string]string{"index.md": index + "\n# Directories\n"})
			before := snapshotTree(t, root)

			changed, err := okf.InitWith(root, tokyo)
			if !errors.Is(err, okf.ErrNotEditable) || changed {
				t.Errorf("InitWith = %t, %v; want false, ErrNotEditable", changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// D72: 読めない名前(知らない名前、マシンごとに違う Local)は ErrInvalidValue で、何も作らない。
// ディレクトリがなければ、作らないまま。
func TestInitWithBadTimezone(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"Mars/Olympus", "Local", "asia tokyo", "+09:00"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := okf.InitOptions{Timezone: name}

			base := t.TempDir()
			changed, err := okf.InitWith(filepath.Join(base, "acme"), o)
			if !errors.Is(err, okf.ErrInvalidValue) || changed {
				t.Errorf("InitWith on a new directory = %t, %v; want false, ErrInvalidValue", changed, err)
			}
			if _, err := os.Lstat(filepath.Join(base, "acme")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("InitWith made the directory: Lstat = %v", err)
			}

			root := t.TempDir()
			writeTree(t, root, map[string]string{"index.md": "# Acme\n"})
			before := snapshotTree(t, root)
			changed, err = okf.InitWith(root, o)
			if !errors.Is(err, okf.ErrInvalidValue) || changed {
				t.Errorf("InitWith on a bundle = %t, %v; want false, ErrInvalidValue", changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// InitWith が書いたタイムゾーンを WriteLog が使う(設計の okf init acme --timezone Asia/Tokyo)。
func TestInitWithTimezoneThenWriteLog(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "acme")
	if _, err := okf.InitWith(root, tokyo); err != nil {
		t.Fatalf("InitWith: %v", err)
	}
	if _, err := okf.WriteLog(root, "", logX, logNow); err != nil {
		t.Fatalf("WriteLog: %v", err)
	}
	if got, want := readFile(t, root, "log.md"), newLog("2026-09-11"); got != want {
		t.Errorf("log.md = %q, want %q", got, want)
	}
	if b := readRoot(t, root); !b.Conformant() || len(b.Diagnostics) != 0 {
		t.Errorf("diagnostics after init and log:%s", formatDiags(b.Diagnostics))
	}
}
