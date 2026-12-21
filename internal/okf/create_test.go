package okf_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// 書き込みのテストが共有する、ファイルの木の比べ方。

// dirEntry は snapshotTree がディレクトリに付ける値。
const dirEntry = "<directory>"

// snapshotTree は root の下のすべて(ドットファイルとディレクトリを含む)を、/ 区切りの相対パスから
// 中身への写像にする。ディレクトリは dirEntry。一時ファイルの残りもこれで見つかる(D55)。
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			tree[rel] = dirEntry
		case d.Type().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			tree[rel] = string(b)
		default:
			tree[rel] = "<" + d.Type().String() + ">"
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// withFiles は木 tree に files を書いた後の木を返す。親のディレクトリも足す。tree は変えない。
func withFiles(tree, files map[string]string) map[string]string {
	out := maps.Clone(tree)
	for p, body := range files {
		out[p] = body
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			out[d] = dirEntry
		}
	}
	return out
}

// assertTree は root の木が want とちょうど同じであることを確かめる。
func assertTree(t *testing.T, root string, want map[string]string) {
	t.Helper()
	got := snapshotTree(t, root)
	paths := slices.Sorted(maps.Keys(withFiles(got, want)))
	for _, p := range paths {
		g, inGot := got[p]
		w, inWant := want[p]
		switch {
		case !inGot:
			t.Errorf("missing %s", p)
		case !inWant:
			t.Errorf("unexpected %s = %q", p, g)
		case g != w:
			t.Errorf("%s =\n%q\nwant\n%q", p, g, w)
		}
	}
}

// readFile は root の下の rel の中身を返す。
func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// createRoot は概念を作るバンドル。どの ID の作成とも重ならない既存のファイルを持つ。
// ルートの index.md は置かない(大文字小文字を区別しないファイルシステムでは Index.md と重なる)。
var createRoot = map[string]string{
	"metrics/index.md":   "# Metric\n\n* [Revenue](revenue.md) - Recognized revenue.\n",
	"metrics/revenue.md": "---\ntype: Metric\ntitle: Revenue\ndescription: Recognized revenue.\n---\n",
	"README.md":          "# Readme\n",
}

// D51: ID の規則に合わない ID は ErrInvalidID で断り、ファイルもディレクトリも作らない。
func TestCreateConceptInvalidID(t *testing.T) {
	t.Parallel()
	ids := []string{
		"",
		"/metrics/margin",  // / で始まる
		"metrics//margin",  // 空の要素
		"metrics/",         // 最後の要素が空
		".",                // . の要素
		"./margin",         // . の要素
		"metrics/./margin", // . の要素
		"..",               // .. の要素
		"../margin",        // .. の要素
		"new/../margin",    // .. の要素(new/ も作らない)
		"metrics/..",       // .. の要素
		".hidden",          // . で始まる要素
		"new/.drafts/x",    // . で始まる要素
		`new\margin`,       // \ を含む
		"margin.md",        // .md で終わる
		"new/margin.md",    // .md で終わる
		"index.md",         // .md で終わる(最後の要素は index ではない)
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, createRoot)
			before := snapshotTree(t, root)

			p, err := okf.CreateConcept(root, id, okf.NewConcept{Type: "Reference"})
			if !errors.Is(err, okf.ErrInvalidID) {
				t.Errorf("CreateConcept(%q) = %q, %v; want ErrInvalidID", id, p, err)
			}
			assertTree(t, root, before)
		})
	}
}

// D51、§3.1: 最後の要素が index か log の ID は ErrReservedName で断り、ディレクトリも作らない(設計 5.3)。
func TestCreateConceptReservedName(t *testing.T) {
	t.Parallel()
	// metrics/index.md はあるので、予約名と既存のファイルのどちらで断るかが決まらない metrics/index は使わない。
	for _, id := range []string{"index", "log", "metrics/log", "new/sub/index", "new/log"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, createRoot)
			before := snapshotTree(t, root)

			p, err := okf.CreateConcept(root, id, okf.NewConcept{Type: "Reference"})
			if !errors.Is(err, okf.ErrReservedName) {
				t.Errorf("CreateConcept(%q) = %q, %v; want ErrReservedName", id, p, err)
			}
			assertTree(t, root, before)
		})
	}
}

// <id>.md がすでにあれば、概念かどうかに関係なく ErrConceptExists で断り、元のバイト列を残す(設計 2.2)。
func TestCreateConceptExists(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"metrics/revenue", "README"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, createRoot)
			before := snapshotTree(t, root)

			p, err := okf.CreateConcept(root, id, okf.NewConcept{Type: "Reference", By: "human:alice", At: decisionNow})
			if !errors.Is(err, okf.ErrConceptExists) {
				t.Errorf("CreateConcept(%q) = %q, %v; want ErrConceptExists", id, p, err)
			}
			assertTree(t, root, before)
		})
	}
}

// 規則に合う ID は <id>.md を作り、そのバンドル相対パスを返す。親のディレクトリがなければ作る。
// 予約名は最後の要素が index か log ちょうどのときだけ(D04: 大文字小文字を区別する)。
// 中身は type の行だけで、値は二重引用符のスカラー(設計 3.10)。改行は LF(D50)。index.md は更新しない。
func TestCreateConcept(t *testing.T) {
	t.Parallel()
	ids := []string{
		"margin",
		"metrics/margin",
		"deep/a/b/leaf",
		"Index",
		"LOG",
		"index/notes",
		"logs",
		"my concept",
		"metric#old",
		"report.md.x",
		"概念/利益",
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, createRoot)
			before := snapshotTree(t, root)

			p, err := okf.CreateConcept(root, id, okf.NewConcept{Type: "Reference"})
			if err != nil {
				t.Fatalf("CreateConcept(%q): %v", id, err)
			}
			if want := id + ".md"; p != want {
				t.Errorf("CreateConcept(%q) path = %q, want %q", id, p, want)
			}
			assertTree(t, root, withFiles(before, map[string]string{id + ".md": "---\ntype: \"Reference\"\n---\n"}))
		})
	}
}

// type は数や真偽値に見えても二重引用符のスカラーで書く(設計 3.10、D47)。
func TestCreateConceptQuotesTheType(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{"2026", "true", "null", "0.3"} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			if _, err := okf.CreateConcept(root, "kinds/k", okf.NewConcept{Type: typ}); err != nil {
				t.Fatal(err)
			}
			if got, want := readFile(t, root, "kinds/k.md"), "---\ntype: \""+typ+"\"\n---\n"; got != want {
				t.Errorf("kinds/k.md = %q, want %q", got, want)
			}
		})
	}
}

// D52: By があれば generated: { by, at } を書く。at は At を秒までの UTC の date-time にしたもの。
func TestCreateConceptGenerated(t *testing.T) {
	t.Parallel()
	jst := time.FixedZone("JST", 9*60*60)
	tests := []struct {
		name string
		at   time.Time
		want string // generated.at の書き方
	}{
		{"utc", time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), "2026-09-01T00:00:00Z"},
		{"offset and fraction", time.Date(2026, 10, 2, 9, 30, 15, 250_000_000, jst), "2026-10-02T00:30:15Z"},
		{"previous day in UTC", time.Date(2026, 10, 2, 8, 0, 0, 0, jst), "2026-10-01T23:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			p, err := okf.CreateConcept(root, "metrics/margin", okf.NewConcept{Type: "Metric", By: "human:alice", At: tt.at})
			if err != nil {
				t.Fatal(err)
			}
			if p != "metrics/margin.md" {
				t.Errorf("path = %q, want metrics/margin.md", p)
			}
			want := "---\ntype: \"Metric\"\ngenerated: { by: \"human:alice\", at: \"" + tt.want + "\" }\n---\n"
			if got := readFile(t, root, "metrics/margin.md"); got != want {
				t.Errorf("metrics/margin.md =\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// By がなければ At を使わず、generated を書かない(設計 1.2、3.10)。
func TestCreateConceptWithoutByIgnoresAt(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := okf.CreateConcept(root, "metrics/margin", okf.NewConcept{Type: "Metric", At: decisionNow}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, root, "metrics/margin.md"); got != "---\ntype: \"Metric\"\n---\n" {
		t.Errorf("metrics/margin.md = %q, want only the type line", got)
	}
}

// 作った概念は、そのまま Read が概念として見つける(作ったファイルの ID と type)。
func TestCreateConceptIsReadBack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, createRoot)
	ids := []string{"metrics/margin", "my concept", "概念/利益", "Index"}
	for _, id := range ids {
		if _, err := okf.CreateConcept(root, id, okf.NewConcept{Type: "Kind: #1 [x]", By: "process:nightly", At: decisionNow}); err != nil {
			t.Fatalf("CreateConcept(%q): %v", id, err)
		}
	}
	b := readRoot(t, root)
	for _, id := range ids {
		c := mustConcept(t, b, id)
		if c.Type != "Kind: #1 [x]" {
			t.Errorf("%s: type = %q, want %q", id, c.Type, "Kind: #1 [x]")
		}
		if c.Generated == nil || c.Generated.By != "process:nightly" || !c.Generated.At.Valid || !c.Generated.At.Time.Equal(decisionNow) {
			t.Errorf("%s: generated = %+v, want by process:nightly at %s", id, c.Generated, decisionNow)
		}
	}
	if !b.Conformant() {
		t.Errorf("the bundle is not conformant after CreateConcept:%s", formatDiags(b.Diagnostics))
	}
	for _, d := range b.Diagnostics {
		if strings.HasPrefix(d.Path, "metrics/margin") || d.Path == "Index.md" {
			t.Errorf("diagnostic on a created concept: %+v", d)
		}
	}
}
