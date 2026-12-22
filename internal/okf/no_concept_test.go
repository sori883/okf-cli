package okf_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// 概念でない ID を渡したときの error の文(決定 D73)。<id>.md というファイルがあるのに概念でないときは、
// "<id>: no such concept" の後ろに理由と次にすることが続く。ファイルがなければ文は今のまま。
// 文の全体は固定しない。番兵、形(<id>: <番兵の文>: <理由>)、ファイルのパス、理由ごとの目印の語だけを確かめる。

// notConceptBundle は、概念でない .md を理由ごとに 1 つずつ持つバンドル。
var notConceptBundle = map[string]string{
	"index.md":            "---\nokf_version: \"0.3\"\n---\n",
	"log.md":              "# Update Log\n",
	"metrics/index.md":    "# Metric\n",
	"metrics/revenue.md":  "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Revenue\"\n---\n",
	"metrics/yaml.md":     "---\ntype: Metric\ntitle: [unclosed\n---\n",
	"metrics/dup.md":      "---\ntype: Metric\ntype: Table\n---\n",
	"metrics/list.md":     "---\n- Metric\n---\n",
	"metrics/bom.md":      "\uFEFF---\ntype: Metric\n---\n",
	"metrics/latin1.md":   "---\ntype: Metric\n---\n\ncaf\xe9\n",
	"metrics/open.md":     "---\ntype: Metric\ntitle: Open\n",
	"metrics/none.md":     "# Just text\n",
	"metrics/notype.md":   "---\ntitle: No type\n---\n",
	"metrics/typelist.md": "---\ntype: [Metric]\n---\n",
	"notes.md/keep.txt":   "a directory named like a concept file\n",
}

// notConceptCase は、<id>.md があるのに概念でない ID と、理由の文に入っているはずの目印の語。
type notConceptCase struct {
	name, id string
	marks    []string
}

var notConceptCases = []notConceptCase{
	{"root index", "index", []string{"index.md"}},
	{"index of a directory", "metrics/index", []string{"metrics/index.md"}},
	{"log", "log", []string{"log.md"}},
	{"frontmatter is not valid YAML", "metrics/yaml", []string{"okf check"}},
	{"frontmatter has a duplicate key", "metrics/dup", []string{"okf check"}},
	{"frontmatter is not a mapping", "metrics/list", []string{"okf check"}},
	{"byte order mark", "metrics/bom", []string{"byte order mark"}},
	{"not UTF-8", "metrics/latin1", []string{"UTF-8"}},
	{"no closing line", "metrics/open", []string{"---"}},
	{"no frontmatter", "metrics/none", []string{"---"}},
	{"no type", "metrics/notype", []string{"type"}},
	{"type is a list", "metrics/typelist", []string{"type"}},
}

// conceptEdits は、ID で概念を探してから書き換える 3 つの関数。どれも同じ文を返す。
var conceptEdits = map[string]func(root, id string) (bool, error){
	"SetConceptField": func(root, id string) (bool, error) { return okf.SetConceptField(root, id, "title", "New") },
	"VerifyConcept": func(root, id string) (bool, error) {
		return okf.VerifyConcept(root, id, "human:bob", day(2, 9))
	},
	"ReviseConcept": func(root, id string) (bool, error) {
		return okf.ReviseConcept(root, id, "human:alice", day(2, 9))
	},
}

// noConceptText は 3 つの関数を id に流し、どれも ErrNoConcept で、木を変えず、同じ 1 行の文を返すことを
// 確かめて、その文を返す。
func noConceptText(t *testing.T, id string) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, notConceptBundle)
	before := snapshotTree(t, root)

	var texts []string
	text := ""
	for fn, call := range conceptEdits {
		changed, err := call(root, id)
		if !errors.Is(err, okf.ErrNoConcept) || changed {
			t.Fatalf("%s(%q) = %t, %v; want false and ErrNoConcept", fn, id, changed, err)
		}
		if errors.Is(err, okf.ErrNotEditable) || errors.Is(err, okf.ErrNoFrontmatter) {
			t.Errorf("%s(%q) = %v; want ErrNoConcept alone, not a sentinel of the rewrite", fn, id, err)
		}
		text = err.Error()
		if !slices.Contains(texts, text) {
			texts = append(texts, text)
		}
	}
	if len(texts) != 1 {
		t.Errorf("the three functions gave different texts for %q: %q", id, texts)
	}
	if strings.ContainsAny(text, "\r\n") {
		t.Errorf("text for %q = %q; want one line", id, text)
	}
	assertTree(t, root, before)
	return text
}

// <id>.md があるのに概念でないときは、番兵の文の後ろに、そのファイルのパスと理由が続く。
func TestNoConceptSaysWhyTheFileIsNotAConcept(t *testing.T) {
	t.Parallel()
	for _, tt := range notConceptCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			text := noConceptText(t, tt.id)
			why, ok := strings.CutPrefix(text, tt.id+": no such concept: ")
			if !ok || strings.TrimSpace(why) == "" {
				t.Fatalf("text = %q; want %q followed by a reason", text, tt.id+": no such concept: ")
			}
			if !strings.Contains(why, tt.id+".md") {
				t.Errorf("reason = %q; want it to name the file %s.md", why, tt.id)
			}
			for _, mark := range tt.marks {
				if !strings.Contains(why, mark) {
					t.Errorf("reason = %q; want it to contain %q", why, mark)
				}
			}
		})
	}
}

// 理由の違うファイルには、違う文を返す。パスを除いた理由を比べる。
func TestNoConceptReasonsDiffer(t *testing.T) {
	t.Parallel()
	ids := []string{
		"metrics/index", "metrics/yaml", "metrics/bom", "metrics/latin1",
		"metrics/open", "metrics/none", "metrics/notype", "metrics/typelist",
	}
	seen := map[string]string{}
	for _, id := range ids {
		why := strings.ReplaceAll(noConceptText(t, id), id, "ID")
		if other, ok := seen[why]; ok {
			t.Errorf("%s and %s give the same reason %q", other, id, why)
		}
		seen[why] = id
	}
}

// <id>.md というファイルがバンドルになければ、文は今のまま。ディレクトリの <id>.md と、走査が飛ばす
// シンボリックリンクの <id>.md も、ファイルがないときと同じ。
func TestNoConceptWithoutAFileKeepsTheText(t *testing.T) {
	t.Parallel()
	ids := []string{"metrics/nope", "nope", "notes", "", "/metrics/revenue", "./metrics/revenue", "metrics/nope.md", "README"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			if text, want := noConceptText(t, id), id+": no such concept"; text != want {
				t.Errorf("text = %q, want %q", text, want)
			}
		})
	}

	t.Run("symlink", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeTree(t, root, notConceptBundle)
		if err := os.Symlink("revenue.md", filepath.Join(root, "metrics", "link.md")); err != nil {
			t.Skipf("cannot make a symlink: %v", err)
		}
		_, err := okf.SetConceptField(root, "metrics/link", "title", "New")
		if !errors.Is(err, okf.ErrNoConcept) || err.Error() != "metrics/link: no such concept" {
			t.Errorf("SetConceptField(metrics/link) = %v; want %q", err, "metrics/link: no such concept")
		}
	})
}

// .md を付けた ID で、付けない ID の概念があれば、付けない形を案内する。
func TestNoConceptSuggestsTheIDWithoutTheSuffix(t *testing.T) {
	t.Parallel()
	const id = "metrics/revenue.md"
	text := noConceptText(t, id)
	rest, ok := strings.CutPrefix(text, id+": no such concept: ")
	if !ok {
		t.Fatalf("text = %q; want %q followed by a hint", text, id+": no such concept: ")
	}
	// 案内には、.md の続かない metrics/revenue が現れる。
	if !strings.Contains(strings.ReplaceAll(rest, id, ""), "metrics/revenue") {
		t.Errorf("hint = %q; want it to give the ID metrics/revenue", rest)
	}
}

// .md を付けた ID が、概念でないファイルそのものを名指すときは、そのファイルが概念でない理由を言う。
func TestNoConceptWithTheSuffixOnAFileThatIsNotAConcept(t *testing.T) {
	t.Parallel()
	const id = "metrics/yaml.md"
	text := noConceptText(t, id)
	rest, ok := strings.CutPrefix(text, id+": no such concept: ")
	if !ok || !strings.Contains(rest, "okf check") {
		t.Errorf("text = %q; want %q followed by the reason for metrics/yaml.md", text, id+": no such concept: ")
	}
}

// 概念の ID には何も足さない(書き換えが通る)。report.md.md の ID は report.md(D51)。
func TestNoConceptLeavesConceptsAlone(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, notConceptBundle)
	writeTree(t, root, map[string]string{"report.md.md": "---\ntype: Reference\n---\n"})

	for _, id := range []string{"metrics/revenue", "report.md"} {
		if changed, err := okf.SetConceptField(root, id, "title", "New"); err != nil || !changed {
			t.Errorf("SetConceptField(%q) = %t, %v; want true, nil", id, changed, err)
		}
	}
	// report.md.md という ID の概念はなく、付けない形(report.md)の概念がある。
	_, err := okf.VerifyConcept(root, "report.md.md", "human:bob", time.Date(2026, 9, 2, 9, 0, 0, 0, time.UTC))
	if !errors.Is(err, okf.ErrNoConcept) || !strings.HasPrefix(err.Error(), "report.md.md: no such concept: ") {
		t.Errorf("VerifyConcept(report.md.md) = %v; want ErrNoConcept with a hint", err)
	}
}
