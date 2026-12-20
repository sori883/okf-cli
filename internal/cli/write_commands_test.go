package cli_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// init、new、set、index(設計 3.8〜3.12)のうち、ケースのディレクトリで固定しないもの。
//
// 断る場合(5.3 の new/exists、new/reserved、set/structured-key、set/bad-stale-after、set/invalid-path、
// set/unknown-id、init/flow-mapping)は、ケースではなくここに置く。設計が error の文を
// <対象>: <番兵の文>[: <理由>] の形までしか決めていない(2.2)ので、標準エラーは完全一致で比べられない。
// 終了コード 2、空の標準出力、"okf: " で始まる 1 行で番兵の文を含む標準エラー、変わらない木を確かめる
// (2.4)。2.2 が文をそのまま例に挙げた new/invalid-id だけはケースにした。

// writeBundle は書くコマンドを試すバンドル。okf index の結果と一致している。
var writeBundle = map[string]string{
	"index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"metrics/index.md":   "# Metric\n\n* [Flow](flow.md)\n* [Revenue](revenue.md) - Recognized revenue.\n",
	"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\ndescription: Recognized revenue.\n---\n",
	"metrics/flow.md":    "---\n{type: Metric, title: Flow}\n---\n",
	"README.md":          "# Readme\n",
}

// 番兵の文(設計 2.2)。
const (
	textInvalidID   = "invalid concept ID"
	textReserved    = "reserved file name"
	textExists      = "concept already exists"
	textNoConcept   = "no such concept"
	textNotEditable = "frontmatter cannot be edited in place"
	textInvalid     = "invalid value"
	textNotDir      = "not a directory"
)

// assertFailed は終了コード 2、空の標準出力、"okf: " で始まり contains のどれかを含む 1 行の標準エラーを確かめる。
// contains が空なら文の中身は確かめない(cobra が作る文など)。
func assertFailed(t *testing.T, args []string, code int, stdout, stderr string, contains ...string) {
	t.Helper()
	if code != 2 {
		t.Errorf("okf %q: exit code = %d, want 2", args, code)
	}
	if stdout != "" {
		t.Errorf("okf %q: stdout = %q, want empty", args, stdout)
	}
	if !strings.HasPrefix(stderr, "okf: ") || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Errorf("okf %q: stderr = %q, want one line starting with \"okf: \"", args, stderr)
	}
	if len(contains) > 0 && !slices.ContainsFunc(contains, func(s string) bool { return strings.Contains(stderr, s) }) {
		t.Errorf("okf %q: stderr = %q, want it to contain one of %q", args, stderr, contains)
	}
}

// assertSameTree は木が before のままであることを確かめる。
func assertSameTree(t *testing.T, root string, before map[string]entry) {
	t.Helper()
	for _, problem := range diffTrees(snapshot(t, root), before) {
		t.Errorf("tree after the run: %s", problem)
	}
}

func TestWriteCommandRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     []string
		contains []string
	}{
		// new/exists: <id>.md がすでにある(概念かどうかは問わない)。
		{"new/exists", []string{"new", "metrics/revenue", "--type", "Metric"}, []string{textExists}},
		{"new/exists with by", []string{"new", "metrics/revenue", "--type", "Metric", "--by", "human:alice"}, []string{textExists}},
		{"new/exists not a concept", []string{"new", "README", "--type", "Reference"}, []string{textExists}},
		// new/reserved: 最後の要素が index か log(D51)。
		{"new/reserved log", []string{"new", "log", "--type", "Reference"}, []string{textReserved}},
		{"new/reserved nested log", []string{"new", "metrics/log", "--type", "Metric"}, []string{textReserved}},
		{"new/reserved index in a new directory", []string{"new", "tables/index", "--type", "Table"}, []string{textReserved}},
		// new/invalid-id の残り(D51)。
		{"new/invalid-id md suffix", []string{"new", "metrics/margin.md", "--type", "Metric"}, []string{textInvalidID}},
		{"new/invalid-id leading slash", []string{"new", "/metrics/margin", "--type", "Metric"}, []string{textInvalidID}},
		{"new/invalid-id dot segment", []string{"new", "metrics/.margin", "--type", "Metric"}, []string{textInvalidID}},
		{"new/invalid-id empty", []string{"new", "", "--type", "Metric"}, []string{textInvalidID}},
		// --type は必須で、空なら 2(3.10)。--by は ParseActor の形(2.2)。
		{"new without type", []string{"new", "metrics/margin"}, nil},
		{"new with an empty type", []string{"new", "metrics/margin", "--type", ""}, nil},
		{"new with a bad actor", []string{"new", "metrics/margin", "--type", "Metric", "--by", "alice"}, []string{textInvalid}},
		{"new without an id", []string{"new", "--type", "Metric"}, nil},
		{"new with two ids", []string{"new", "a", "b", "--type", "Metric"}, nil},
		{"new now soon", []string{"new", "metrics/margin", "--type", "Metric", "--now", "soon"}, nil},
		{"new format dot", []string{"new", "metrics/margin", "--type", "Metric", "--format", "dot"}, nil},
		// set/structured-key: 構造を持つ家族(D48)。番兵は ErrNotEditable か ErrInvalidValue。
		{"set/structured-key generated", []string{"set", "metrics/revenue", "generated", "human:alice"}, []string{textNotEditable, textInvalid}},
		{"set/structured-key verified", []string{"set", "metrics/revenue", "verified", "x"}, []string{textNotEditable, textInvalid}},
		{"set/structured-key usage_window", []string{"set", "metrics/revenue", "usage_window", "x"}, []string{textNotEditable, textInvalid}},
		// set/bad-stale-after、空の type、set/invalid-path(D48、D35)。
		{"set/bad-stale-after", []string{"set", "metrics/revenue", "stale_after", "soon"}, []string{textInvalid}},
		{"set/bad-stale-after without an offset", []string{"set", "metrics/revenue", "stale_after", "2026-12-31T00:00:00"}, []string{textInvalid}},
		{"set empty type", []string{"set", "metrics/revenue", "type", ""}, []string{textInvalid}},
		{"set/invalid-path resource", []string{"set", "metrics/revenue", "resource", "my concept.md"}, []string{textInvalid}},
		{"set/invalid-path superseded_by", []string{"set", "metrics/revenue", "superseded_by", "100%.md"}, []string{textInvalid}},
		{"set/invalid-path computation", []string{"set", "metrics/revenue", "computation", "a<b>.sql"}, []string{textInvalid}},
		// フロー形式のマッピングの frontmatter(D48)。
		{"set flow mapping", []string{"set", "metrics/flow", "title", "Flow rate"}, []string{textNotEditable}},
		// set/unknown-id: ID と完全一致する概念がない(D51 はかけない)。
		{"set/unknown-id", []string{"set", "metrics/nope", "title", "X"}, []string{textNoConcept}},
		{"set/unknown-id md suffix", []string{"set", "metrics/revenue.md", "title", "X"}, []string{textNoConcept}},
		{"set/unknown-id not a concept", []string{"set", "README", "title", "X"}, []string{textNoConcept}},
		{"set/unknown-id reserved file", []string{"set", "metrics/index", "title", "X"}, []string{textNoConcept}},
		{"set with two arguments", []string{"set", "metrics/revenue", "title"}, nil},
		{"set with four arguments", []string{"set", "metrics/revenue", "title", "a", "b"}, nil},
		{"set format mermaid", []string{"set", "metrics/revenue", "title", "X", "--format", "mermaid"}, nil},
		// index の引数とフラグ(3.12)。
		{"index with an argument", []string{"index", "metrics"}, nil},
		{"index check with an argument", []string{"index", "--check", "metrics"}, nil},
		{"index format dot", []string{"index", "--format", "dot"}, nil},
		{"index now soon", []string{"index", "--now", "soon"}, nil},
		// init の引数とフラグ(3.1、3.9)。
		{"init with a dir argument and root", []string{"init", "acme", "--root", "acme"}, nil},
		{"init with two dir arguments", []string{"init", "a", "b"}, nil},
		{"init on a file", []string{"init", "README.md"}, []string{textNotDir}},
		{"init with root on a file", []string{"init", "--root", "README.md"}, []string{textNotDir}},
		{"init format dot", []string{"init", "--format", "dot"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, writeBundle)
			before := snapshot(t, root)

			code, stdout, stderr := runOKFIn(t, root, tt.args...)
			assertFailed(t, tt.args, code, stdout, stderr, tt.contains...)
			assertSameTree(t, root, before)
		})
	}
}

// init/flow-mapping: okf_version があるとは言えず、足せない形の frontmatter では何も書かず 2(3.9、D53)。
func TestInitNotEditable(t *testing.T) {
	t.Parallel()
	for name, index := range map[string]string{
		"flow-mapping":   "---\n{title: Acme}\n---\n\n# Directories\n",
		"invalid YAML":   "---\ntitle: [unclosed\n---\n",
		"not a mapping":  "---\n- okf_version\n---\n",
		"flow with body": "---\n{title: Acme, license: CC-BY-4.0}\n---\n# Acme\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"index.md": index, "metrics/revenue.md": "---\ntype: Metric\n---\n"})
			before := snapshot(t, root)

			args := []string{"init"}
			code, stdout, stderr := runOKFIn(t, root, args...)
			assertFailed(t, args, code, stdout, stderr, textNotEditable)
			assertSameTree(t, root, before)
		})
	}
}

// run は okf を流し、終了コード、標準出力、空の標準エラーを確かめる。
func run(t *testing.T, dir string, wantCode int, wantStdout string, args ...string) {
	t.Helper()
	code, stdout, stderr := runOKFIn(t, dir, args...)
	if code != wantCode || stdout != wantStdout || stderr != "" {
		t.Errorf("okf %q = %d, stdout %q, stderr %q; want %d, stdout %q, no stderr", args, code, stdout, stderr, wantCode, wantStdout)
	}
}

// readOut は base の下の rel の中身を返す。
func readOut(t *testing.T, base, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// new、set、index は、--root がなければ Env.Dir から上へたどってルートを見つける(3.1)。
// 出すパスはどれもバンドル相対で、ID も作業ディレクトリではなくルートからのもの。
// --root の相対パスは Env.Dir から。
func TestWriteCommandsFindTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeFiles(t, base, map[string]string{
		"acme/index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
		"acme/metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md)\n",
		"acme/metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\n---\n",
	})
	metrics := filepath.Join(base, "acme", "metrics")

	run(t, metrics, 0, "metrics/margin.md\n", "new", "metrics/margin", "--type", "Metric")
	run(t, metrics, 0, "metrics/margin.md\n", "set", "metrics/margin", "title", "Gross margin")
	run(t, metrics, 0, "", "set", "metrics/margin", "title", "Gross margin")
	run(t, metrics, 1, "metrics/index.md\n", "index", "--check")
	run(t, metrics, 0, "metrics/index.md\n", "index")
	run(t, metrics, 0, "", "index", "--check")

	run(t, base, 0, "tables/orders.md\n", "new", "tables/orders", "--type", "Table", "--root", "acme")
	run(t, base, 0, "tables/orders.md\n", "set", "--root", "acme", "tables/orders", "description", "One row per order.")
	run(t, base, 0, "index.md\ntables/index.md\n", "index", "--root", "acme")
	run(t, base, 0, "deep/a/leaf.md\n", "--root", "acme", "new", "deep/a/leaf", "--type", "Reference")

	want := map[string]string{
		"acme/index.md":           "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n* [tables](tables/)\n",
		"acme/metrics/index.md":   "# Metric\n\n* [Gross margin](margin.md)\n* [Revenue](revenue.md)\n",
		"acme/metrics/margin.md":  "---\ntype: \"Metric\"\ntitle: \"Gross margin\"\n---\n",
		"acme/tables/orders.md":   "---\ntype: \"Table\"\ndescription: \"One row per order.\"\n---\n",
		"acme/tables/index.md":    "# Table\n\n* [orders](orders.md) - One row per order.\n",
		"acme/deep/a/leaf.md":     "---\ntype: \"Reference\"\n---\n",
		"acme/metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\n---\n",
	}
	for p, body := range want {
		if got := readOut(t, base, p); got != body {
			t.Errorf("%s = %q, want %q", p, got, body)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "index.md")); err == nil {
		t.Errorf("a write command created index.md above the bundle root")
	}
}

// init の位置引数(なければ --root、それもなければ Env.Dir)はルートそのもので、上へたどらない。
// ディレクトリがなければ作る(3.9)。
func TestInitDoesNotSearchUpward(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	const parent = "---\nokf_version: \"0.3\"\ntitle: Parent\n---\n"
	writeFiles(t, base, map[string]string{"index.md": parent, "sub/notes.txt": "notes\n"})
	sub := filepath.Join(base, "sub")

	run(t, sub, 0, "index.md\n", "init")
	run(t, base, 0, "index.md\n", "init", "a/b")
	run(t, base, 0, "index.md\n", "init", "--root", "c")
	run(t, sub, 0, "index.md\n", "init", "../d")
	run(t, sub, 0, "", "init")
	run(t, sub, 0, "", "init", ".")

	const block = "---\nokf_version: \"0.3\"\n---\n"
	for p, body := range map[string]string{
		"index.md":     parent,
		"sub/index.md": block,
		"a/b/index.md": block,
		"c/index.md":   block,
		"d/index.md":   block,
	} {
		if got := readOut(t, base, p); got != body {
			t.Errorf("%s = %q, want %q", p, got, body)
		}
	}
}

// --by の generated.at は --now(なければ Env.Now)を秒までの UTC で書いたもの(3.10、D52)。
func TestNewGeneratedAt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		now  []string
		want string
	}{
		{"Env.Now", nil, "2026-09-01T00:00:00Z"},
		{"date-time with an offset", []string{"--now", "2026-10-02T09:30:15.25+09:00"}, "2026-10-02T00:30:15Z"},
		{"date", []string{"--now", "2026-10-02"}, "2026-10-02T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, writeBundle)
			args := append([]string{"new", "metrics/margin", "--type", "Metric", "--by", "process:nightly"}, tt.now...)
			run(t, root, 0, "metrics/margin.md\n", args...)
			want := "---\ntype: \"Metric\"\ngenerated: { by: \"process:nightly\", at: \"" + tt.want + "\" }\n---\n"
			if got := readOut(t, root, "metrics/margin.md"); got != want {
				t.Errorf("metrics/margin.md = %q, want %q", got, want)
			}
		})
	}
}

// json は {"changed": [...]} で、何も変わらなければ []。index --check も同じ形(3.1、3.8、3.12)。
func TestWriteCommandsJSON(t *testing.T) {
	t.Parallel()
	const (
		none   = "{\n  \"changed\": []\n}\n"
		margin = "{\n  \"changed\": [\n    \"metrics/margin.md\"\n  ]\n}\n"
		index  = "{\n  \"changed\": [\n    \"metrics/index.md\"\n  ]\n}\n"
	)
	root := t.TempDir()
	writeFiles(t, root, writeBundle)

	run(t, root, 0, none, "init", "--format", "json")
	run(t, root, 0, none, "index", "--check", "--format", "json")
	run(t, root, 0, none, "index", "--format", "json")
	run(t, root, 0, margin, "new", "metrics/margin", "--type", "Metric", "--format", "json")
	run(t, root, 0, none, "set", "metrics/margin", "type", "Metric", "--format", "json")
	run(t, root, 0, margin, "set", "metrics/margin", "title", "A <b> & c", "--format", "json")
	run(t, root, 1, index, "index", "--check", "--format", "json")
	run(t, root, 0, index, "index", "--format", "json")
	run(t, root, 0, none, "index", "--check", "--format", "json")
}

// テキストの出力のパスに制御文字があれば Go の %q で引用する(3.1、D61)。JSON にはかけない。
func TestWriteCommandsQuoteControlCharacters(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("file names cannot hold a tab on Windows")
	}
	root := t.TempDir()
	writeFiles(t, root, writeBundle)

	run(t, root, 0, "\"notes/a\\tb.md\"\n", "new", "notes/a\tb", "--type", "Reference")
	run(t, root, 0, "{\n  \"changed\": [\n    \"notes/a\\tb.md\"\n  ]\n}\n", "set", "notes/a\tb", "title", "Tab", "--format", "json")
	if got := readOut(t, root, "notes/a\tb.md"); got != "---\ntype: \"Reference\"\ntitle: \"Tab\"\n---\n" {
		t.Errorf("notes/a\\tb.md = %q", got)
	}
}

// okf index が途中で失敗したら、終了コード 2 で標準出力は空。標準エラーには、置き換え済みのファイルを
// "okf: already written: <path>" で 1 行ずつ昇順に出し、最後に error の行を 1 つ出す。
// もう一度流すと残りを書いて収束する(2.4、D55)。権限の効かない環境では飛ばす(5.1 規則 8)。
func TestIndexPartialFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("permissions do not apply on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write any directory")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"index.md":           "---\nokf_version: \"0.3\"\n---\n",
		"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\n---\n",
		"tables/orders.md":   "---\ntype: Table\n---\n",
		"tables/index.md":    "# Old\n",
	})
	final := map[string]string{
		"index.md":         "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n* [tables](tables/)\n",
		"metrics/index.md": "# Metric\n\n* [Revenue](revenue.md)\n",
		"tables/index.md":  "# Table\n\n* [orders](orders.md)\n",
	}
	before := snapshot(t, root)
	tables := filepath.Join(root, "tables")
	if err := os.Chmod(tables, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(tables, 0o755) })

	code, stdout, stderr := runOKFIn(t, root, "index")
	if code != 2 || stdout != "" {
		t.Errorf("okf index = %d, stdout %q; want 2 and no stdout", code, stdout)
	}
	lines := strings.SplitAfter(stderr, "\n")
	if len(lines) < 2 || lines[len(lines)-1] != "" {
		t.Fatalf("stderr = %q, want lines ending in a newline", stderr)
	}
	lines = lines[:len(lines)-1]
	var written []string
	for _, l := range lines[:len(lines)-1] {
		p, ok := strings.CutPrefix(strings.TrimSuffix(l, "\n"), "okf: already written: ")
		if !ok {
			t.Errorf("stderr line %q, want \"okf: already written: <path>\"", l)
			continue
		}
		written = append(written, p)
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "okf: ") || strings.HasPrefix(last, "okf: already written: ") {
		t.Errorf("last stderr line %q, want the error", last)
	}
	if !slices.IsSorted(written) || slices.Contains(written, "tables/index.md") {
		t.Errorf("already written = %q, want ascending paths without tables/index.md", written)
	}
	// 出したパスは書き換え済み、ほかは元のまま。
	got := snapshot(t, root)
	for p, e := range before {
		if slices.Contains(written, p) {
			continue
		}
		if g, ok := got[p]; !ok || g.kind != e.kind || string(g.data) != string(e.data) {
			t.Errorf("%s changed although it is not reported as written", p)
		}
	}
	for p := range got {
		if _, ok := before[p]; !ok && !slices.Contains(written, p) {
			t.Errorf("unexpected %s after the failed run", p)
		}
	}
	for _, p := range written {
		if want, ok := final[p]; !ok || string(got[p].data) != want {
			t.Errorf("%s = %q after the failed run, want %q", p, got[p].data, want)
		}
	}

	if err := os.Chmod(tables, 0o755); err != nil {
		t.Fatal(err)
	}
	var rest []string
	for _, p := range slices.Sorted(maps.Keys(final)) {
		if !slices.Contains(written, p) {
			rest = append(rest, p+"\n")
		}
	}
	run(t, root, 0, strings.Join(rest, ""), "index")
	for p, body := range final {
		if got := readOut(t, root, p); got != body {
			t.Errorf("%s = %q, want %q", p, got, body)
		}
	}
}
