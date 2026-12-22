package okf_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// DeprecateConcept(決定 D68、D69)。置き換え先は概念の ID で受け、ルートからのパス(先頭の /、要素ごとの
// percent-encoding、.md)で superseded_by に書く。書いた後に Read で読み直し、置き換え先が概念として解決され、
// 現在の知識(List の Current)が期待どおりになることを確かめる。断る場合は木が変わらないことを確かめる。

// deprecateBundle は概念を引退させるバンドル。old-margin は 9 月 1 日に alice が書き、9 月 2 日に bob が確かめた。
var deprecateBundle = map[string]string{
	"index.md":                "---\nokf_version: \"0.3\"\n---\n",
	"README.md":               "# Readme\n",
	"glossary.md":             "---\ntype: Reference\n---\n",
	"metrics/index.md":        "# Metric\n",
	"metrics/margin.md":       "---\ntype: \"Metric\"\ntitle: \"Margin\"\n---\n",
	"metrics/old-margin.md":   "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Margin (old)\"\n" + verifyLine + "\n---\n\n# Definition\n",
	"metrics/gross margin.md": "---\ntype: Metric\n---\n",
	"metrics/flow.md":         "---\n{type: Metric, title: Flow}\n---\n",
	"metrics/listed.md":       "---\ntype: Metric\nstatus: [stable]\n---\n",
	"metrics/listed-by.md":    "---\ntype: Metric\nsuperseded_by: [a.md]\n---\n",
}

// plainConcept は type だけの概念。
const plainConcept = "---\ntype: Metric\n---\n"

// supersededByOnly は status がなく(stable)、superseded_by が path の概念。
func supersededByOnly(path string) string {
	return "---\ntype: Metric\nsuperseded_by: " + path + "\n---\n"
}

// deprecatedPlain は plainConcept を、置き換え先のパス path(空ならなし)で引退させた結果。
func deprecatedPlain(path string) string {
	if path == "" {
		return "---\ntype: Metric\n" + statusDeprecated + "\n---\n"
	}
	return "---\ntype: Metric\n" + statusDeprecated + "\nsuperseded_by: \"" + path + "\"\n---\n"
}

// withRoot は files にバンドルルートの index.md を足した木。
func withRoot(files map[string]string) map[string]string {
	return withFiles(files, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---\n"})
}

func mustDeprecate(t *testing.T, root, id, target string) {
	t.Helper()
	changed, err := okf.DeprecateConcept(root, id, target)
	if err != nil || !changed {
		t.Fatalf("DeprecateConcept(%q, %q) = %t, %v; want true", id, target, changed, err)
	}
}

// supersededByRefs は c の superseded_by の参照。
func supersededByRefs(c *okf.Concept) []okf.Ref {
	var refs []okf.Ref
	for _, r := range c.Refs {
		if r.Via == okf.ViaSupersededBy {
			refs = append(refs, r)
		}
	}
	return refs
}

// assertReplacedBy は root を読み直し、id が deprecated で、superseded_by が概念 target に解決されることを確かめる。
func assertReplacedBy(t *testing.T, root, id, target string) {
	t.Helper()
	c := mustConcept(t, readRoot(t, root), id)
	if c.Status != okf.StatusDeprecated {
		t.Errorf("%s: status = %q, want deprecated", id, c.Status)
	}
	refs := supersededByRefs(c)
	if len(refs) != 1 || refs[0].Concept != target {
		t.Errorf("%s: superseded_by %q resolves to %+v; want the concept %q", id, c.SupersededBy, refs, target)
	}
}

// 設計の例。status と superseded_by を 1 回で書き、ほかのバイトは変えない。もう一度流しても同じ結果で、
// --superseded-by を省けば今の superseded_by を残すので、どちらも何もしない。
func TestDeprecateConcept(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, deprecateBundle)
	before := snapshotTree(t, root)

	mustDeprecate(t, root, "metrics/old-margin", "metrics/margin")
	after := withFiles(before, map[string]string{
		"metrics/old-margin.md": "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Margin (old)\"\n" + verifyLine + "\n" +
			statusDeprecated + "\n" + marginLine + "\n---\n\n# Definition\n",
	})
	assertTree(t, root, after)
	assertReplacedBy(t, root, "metrics/old-margin", "metrics/margin")

	for _, target := range []string{"metrics/margin", ""} {
		changed, err := okf.DeprecateConcept(root, "metrics/old-margin", target)
		if err != nil || changed {
			t.Errorf("DeprecateConcept a second time with %q = %t, %v; want false, nil", target, changed, err)
		}
		assertTree(t, root, after)
	}
}

// D69: generated と verified を変えない。引退は内容の変更ではないので、信頼のティアも変わらない。
func TestDeprecateConceptKeepsProvenance(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, deprecateBundle)
	const id = "metrics/old-margin"
	was := mustConcept(t, readRoot(t, root), id)
	if was.Tier != okf.HumanReviewed || was.Generated == nil || len(was.Verified) != 1 {
		t.Fatalf("the bundle is not as this test expects: %+v", was)
	}

	mustDeprecate(t, root, id, "metrics/margin")
	c := mustConcept(t, readRoot(t, root), id)
	if c.Status != okf.StatusDeprecated {
		t.Errorf("status = %q, want deprecated", c.Status)
	}
	if c.Generated == nil || *c.Generated != *was.Generated {
		t.Errorf("generated = %+v, want %+v", c.Generated, was.Generated)
	}
	if !slices.Equal(c.Verified, was.Verified) {
		t.Errorf("verified = %+v, want %+v", c.Verified, was.Verified)
	}
	if c.Tier != was.Tier {
		t.Errorf("tier = %s, want %s", c.Tier, was.Tier)
	}
}

// 引退させた概念は現在の知識から外れ、置き換え先の行の Replaces に入る(設計の okf list --current の例、D45)。
// 置き換え先が deprecated でも、その先が現在の概念なら断らない。置き換え先なしなら、外れるだけ。
func TestDeprecateConceptCurrentKnowledge(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, withRoot(map[string]string{
		"metrics/margin.md":       plainConcept,
		"metrics/net.md":          plainConcept,
		"metrics/old-margin.md":   plainConcept,
		"metrics/older-margin.md": plainConcept,
	}))

	mustDeprecate(t, root, "metrics/old-margin", "metrics/margin")
	assertRows(t, readRoot(t, root), currentOnly, []wantRow{
		{"metrics/margin", []string{"metrics/old-margin"}},
		{"metrics/net", nil},
		{"metrics/older-margin", nil},
	})

	mustDeprecate(t, root, "metrics/older-margin", "metrics/old-margin")
	assertRows(t, readRoot(t, root), currentOnly, []wantRow{
		{"metrics/margin", []string{"metrics/old-margin", "metrics/older-margin"}},
		{"metrics/net", nil},
	})

	mustDeprecate(t, root, "metrics/net", "")
	assertRows(t, readRoot(t, root), currentOnly, []wantRow{
		{"metrics/margin", []string{"metrics/old-margin", "metrics/older-margin"}},
	})
	if got := readFile(t, root, "metrics/older-margin.md"); got != deprecatedPlain("/metrics/old-margin.md") {
		t.Errorf("metrics/older-margin.md = %q, want %q", got, deprecatedPlain("/metrics/old-margin.md"))
	}
}

// D68: 置き換え先は、ルートからのパス(先頭の /、ID の要素ごとの percent-encoding、.md)で書く。
// 引退させる概念がどのディレクトリにあっても同じパス。
func TestDeprecateConceptWritesTheReplacementPath(t *testing.T) {
	t.Parallel()
	files := withRoot(map[string]string{
		"glossary.md":             plainConcept,
		"old-glossary.md":         plainConcept,
		"metrics/margin.md":       plainConcept,
		"metrics/old-margin.md":   plainConcept,
		"metrics/gross margin.md": plainConcept,
		"tables/orders.md":        plainConcept,
	})
	tests := []struct{ name, id, target, path string }{
		{"same directory", "metrics/old-margin", "metrics/margin", "/metrics/margin.md"},
		{"a space in the ID", "metrics/old-margin", "metrics/gross margin", "/metrics/gross%20margin.md"},
		{"from another directory", "tables/orders", "metrics/margin", "/metrics/margin.md"},
		{"root-level concepts", "old-glossary", "glossary", "/glossary.md"},
		{"to a root-level concept", "metrics/old-margin", "glossary", "/glossary.md"},
		{"from a root-level concept", "old-glossary", "metrics/margin", "/metrics/margin.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, files)
			before := snapshotTree(t, root)

			mustDeprecate(t, root, tt.id, tt.target)
			assertTree(t, root, withFiles(before, map[string]string{tt.id + ".md": deprecatedPlain(tt.path)}))
			assertReplacedBy(t, root, tt.id, tt.target)
		})
	}
}

// ID にパスで特別な意味を持つ文字(%、#、?、空白)や ASCII でない文字があっても、書いたパスは読み直すと
// その概念に解決される。パスのバイト列は固定しない(percent-encoding する文字の範囲は決めない)が、
// ルートからのパスで、.md で終わること(D68)。
func TestDeprecateConceptRoundTrip(t *testing.T) {
	t.Parallel()
	targets := []string{
		"指標/売上",
		"売上",
		"metrics/100%",
		"metrics/a%20b",
		"metrics/50% off",
		"metrics/q#1",
		"metrics/what?",
		"metrics/[draft]",
		"metrics/a:b",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, withRoot(map[string]string{
				"metrics/old.md": plainConcept,
				target + ".md":   plainConcept,
			}))

			mustDeprecate(t, root, "metrics/old", target)
			assertReplacedBy(t, root, "metrics/old", target)
			b := readRoot(t, root)
			if p := mustConcept(t, b, "metrics/old").SupersededBy; !strings.HasPrefix(p, "/") || !strings.HasSuffix(p, ".md") {
				t.Errorf("superseded_by = %q, want a path from the root that ends in .md", p)
			}
			assertRows(t, b, currentOnly, []wantRow{{target, []string{"metrics/old"}}})

			after := snapshotTree(t, root)
			changed, err := okf.DeprecateConcept(root, "metrics/old", target)
			if err != nil || changed {
				t.Errorf("DeprecateConcept a second time = %t, %v; want false, nil", changed, err)
			}
			assertTree(t, root, after)
		})
	}
}

// 断る場合は、番兵の error を返し、木を変えない。id と置き換え先は Read が見つけた概念の ID と完全一致で探す。
// status と superseded_by は 1 回の書き込みで書くので、superseded_by を書けなければ status も書かない。
func TestDeprecateConceptRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id, target string
		want             error
	}{
		{"unknown id", "metrics/nope", "metrics/margin", okf.ErrNoConcept},
		{"id with the md suffix", "metrics/old-margin.md", "metrics/margin", okf.ErrNoConcept},
		{"id of a file that is not a concept", "README", "", okf.ErrNoConcept},
		{"id of a reserved file", "index", "", okf.ErrNoConcept},
		{"id of a reserved file in a directory", "metrics/index", "metrics/margin", okf.ErrNoConcept},
		{"unknown target", "metrics/old-margin", "metrics/nope", okf.ErrNoConcept},
		{"target of a file that is not a concept", "metrics/old-margin", "README", okf.ErrNoConcept},
		{"target of a reserved file", "metrics/old-margin", "metrics/index", okf.ErrNoConcept},
		{"target with the md suffix", "metrics/old-margin", "metrics/margin.md", okf.ErrNoConcept},
		{"target written as a path", "metrics/old-margin", "/metrics/margin", okf.ErrNoConcept},
		{"target is the concept itself", "metrics/old-margin", "metrics/old-margin", okf.ErrInvalidValue},
		// okf set が断る形(D48)。
		{"flow mapping frontmatter", "metrics/flow", "", okf.ErrNotEditable},
		{"flow mapping frontmatter with a target", "metrics/flow", "metrics/margin", okf.ErrNotEditable},
		{"status is a list", "metrics/listed", "metrics/margin", okf.ErrNotEditable},
		// status は書けるが superseded_by を書けない。status だけが変わった状態を残さない。
		{"superseded_by is a list", "metrics/listed-by", "metrics/margin", okf.ErrNotEditable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, deprecateBundle)
			before := snapshotTree(t, root)

			changed, err := okf.DeprecateConcept(root, tt.id, tt.target)
			if !errors.Is(err, tt.want) || changed {
				t.Errorf("DeprecateConcept(%q, %q) = %t, %v; want false and %v", tt.id, tt.target, changed, err, tt.want)
			}
			assertTree(t, root, before)
		})
	}
}

// D68: 循環を断る(ErrInvalidValue)。実効の置き換え先(渡した ID、省いたときは今の superseded_by が指す概念)から、
// status を見ずに superseded_by をたどり、引退させる概念に戻るか、同じ概念に 2 度当たれば循環。
// superseded_by の相対パスは、読むときと同じく解決してたどる。
func TestDeprecateConceptRefusesCycles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id, target string
		files            map[string]string
	}{
		{
			name: "back through a deprecated target", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": deprecatedBy("/a.md")},
		},
		{
			// 今は deprecated でない先も、後で deprecated にすると循環になる。
			name: "back through a stable target", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": supersededByOnly("/a.md")},
		},
		{
			name: "back through a draft target, written as a relative path", id: "metrics/a", target: "metrics/b",
			files: map[string]string{
				"metrics/a.md": plainConcept,
				"metrics/b.md": "---\ntype: Metric\nstatus: draft\nsuperseded_by: a.md\n---\n",
			},
		},
		{
			name: "three concepts", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": deprecatedBy("/c.md"), "c.md": deprecatedBy("/a.md")},
		},
		{
			name: "three concepts in two directories", id: "metrics/a", target: "metrics/b",
			files: map[string]string{
				"metrics/a.md": plainConcept,
				"metrics/b.md": deprecatedBy("../tables/c.md"),
				"tables/c.md":  supersededByOnly("../metrics/a.md"),
			},
		},
		{
			name: "a loop that does not pass the concept", id: "a", target: "t",
			files: map[string]string{"a.md": plainConcept, "t.md": deprecatedBy("/u.md"), "u.md": deprecatedBy("/t.md")},
		},
		{
			name: "a target that names itself", id: "a", target: "t",
			files: map[string]string{"a.md": plainConcept, "t.md": supersededByOnly("/t.md")},
		},
		{
			name: "no target, the present superseded_by leads back", id: "a", target: "",
			files: map[string]string{"a.md": supersededByOnly("/b.md"), "b.md": supersededByOnly("/a.md")},
		},
		{
			name: "no target, the present superseded_by names the concept itself", id: "a", target: "",
			files: map[string]string{"a.md": supersededByOnly("/a.md")},
		},
		{
			name: "no target, the present superseded_by leads into a loop", id: "a", target: "",
			files: map[string]string{"a.md": supersededByOnly("/t.md"), "t.md": deprecatedBy("/u.md"), "u.md": supersededByOnly("/t.md")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, withRoot(tt.files))
			before := snapshotTree(t, root)

			changed, err := okf.DeprecateConcept(root, tt.id, tt.target)
			if !errors.Is(err, okf.ErrInvalidValue) || changed {
				t.Errorf("DeprecateConcept(%q, %q) = %t, %v; want false and ErrInvalidValue", tt.id, tt.target, changed, err)
			}
			assertTree(t, root, before)
		})
	}
}

// D68: 循環でなければ断らない。たどる途中で概念を指さない superseded_by(存在しない先、概念でない先、URL、
// リスト)に当たれば、そこで止める。--superseded-by を省けば今の superseded_by は、概念を指さない値も、
// 相対パスも、書かれたまま残す。
func TestDeprecateConceptAccepts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id, target string
		files            map[string]string
		want             string // id のファイルの期待の中身
	}{
		{
			name: "a deprecated target whose chain ends at a current concept", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": deprecatedBy("/c.md"), "c.md": plainConcept},
			want:  deprecatedPlain("/b.md"),
		},
		{
			name: "a target whose superseded_by names a missing file", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": supersededByOnly("/gone.md")},
			want:  deprecatedPlain("/b.md"),
		},
		{
			name: "a target whose superseded_by names a file that is not a concept", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": supersededByOnly("/README.md"), "README.md": "# Readme\n"},
			want:  deprecatedPlain("/b.md"),
		},
		{
			name: "a target whose superseded_by is a URL", id: "a", target: "b",
			files: map[string]string{"a.md": plainConcept, "b.md": supersededByOnly("https://example.com/a.md")},
			want:  deprecatedPlain("/b.md"),
		},
		{
			// 今の superseded_by は置き換えるので、たどらない。
			name: "the present superseded_by names the concept itself, and a target is given", id: "a", target: "b",
			files: map[string]string{"a.md": supersededByOnly("/a.md"), "b.md": plainConcept},
			want:  "---\ntype: Metric\nsuperseded_by: \"/b.md\"\n" + statusDeprecated + "\n---\n",
		},
		{
			name: "no target, the present superseded_by names a missing file", id: "a", target: "",
			files: map[string]string{"a.md": supersededByOnly("/gone.md")},
			want:  "---\ntype: Metric\nsuperseded_by: /gone.md\n" + statusDeprecated + "\n---\n",
		},
		{
			name: "no target, the present superseded_by names a file that is not a concept", id: "a", target: "",
			files: map[string]string{"a.md": supersededByOnly("/README.md"), "README.md": "# Readme\n"},
			want:  "---\ntype: Metric\nsuperseded_by: /README.md\n" + statusDeprecated + "\n---\n",
		},
		{
			name: "no target, the present superseded_by is a relative path to a current concept", id: "metrics/a", target: "",
			files: map[string]string{"metrics/a.md": supersededByOnly("margin.md"), "metrics/margin.md": plainConcept},
			want:  "---\ntype: Metric\nsuperseded_by: margin.md\n" + statusDeprecated + "\n---\n",
		},
		{
			name: "no target, the present superseded_by is a list", id: "a", target: "",
			files: map[string]string{"a.md": supersededByOnly("[b.md]"), "b.md": plainConcept},
			want:  "---\ntype: Metric\nsuperseded_by: [b.md]\n" + statusDeprecated + "\n---\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, withRoot(tt.files))
			before := snapshotTree(t, root)

			mustDeprecate(t, root, tt.id, tt.target)
			after := withFiles(before, map[string]string{tt.id + ".md": tt.want})
			assertTree(t, root, after)

			changed, err := okf.DeprecateConcept(root, tt.id, tt.target)
			if err != nil || changed {
				t.Errorf("DeprecateConcept a second time = %t, %v; want false, nil", changed, err)
			}
			assertTree(t, root, after)
		})
	}
}

// ルートがなければ fs.ErrNotExist(Read と同じ)。
func TestDeprecateConceptWithoutRoot(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "nope")
	if changed, err := okf.DeprecateConcept(root, "metrics/old-margin", "metrics/margin"); !errors.Is(err, fs.ErrNotExist) || changed {
		t.Errorf("DeprecateConcept = %t, %v; want false and fs.ErrNotExist", changed, err)
	}
}

// 書き込みが失敗したら、元のファイルのバイト列が残り、一時ファイルが残らない(D55)。
func TestDeprecateConceptWriteFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	root := t.TempDir()
	writeTree(t, root, deprecateBundle)
	before := snapshotTree(t, root)
	makeReadOnly(t, root, "metrics")

	changed, err := okf.DeprecateConcept(root, "metrics/old-margin", "metrics/margin")
	if !errors.Is(err, fs.ErrPermission) || changed {
		t.Errorf("DeprecateConcept = %t, %v; want false and an error wrapping fs.ErrPermission", changed, err)
	}
	assertTree(t, root, before)
}
