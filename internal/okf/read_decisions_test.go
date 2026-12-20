package okf_test

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// 設計 4 章のうち、段に 2 を含む決定を 1 つずつ確かめる(設計 5.3 ステップ 2)。
// D30〜D35 は resolve_decisions_test.go、D57 と D61 はコマンドのケースで確かめる。
// 診断は見ない(警告はステップ 3 で増える。設計 5.1 規則 3)。

// decisionNow は鮮度を見る時点。
var decisionNow = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)

// readBundle は files を一時ディレクトリに書いて読む。
func readBundle(t *testing.T, files map[string]string) *okf.Bundle {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, files)
	return readRoot(t, root)
}

func readRoot(t *testing.T, root string) *okf.Bundle {
	t.Helper()
	b, err := okf.Read(root)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return b
}

func conceptIDs(b *okf.Bundle) []string {
	ids := make([]string, 0, len(b.Concepts))
	for _, c := range b.Concepts {
		ids = append(ids, c.ID)
	}
	return ids
}

func mustConcept(t *testing.T, b *okf.Bundle, id string) *okf.Concept {
	t.Helper()
	c := b.Concept(id)
	if c == nil {
		t.Fatalf("Concept(%q) = nil; the concepts are %q", id, conceptIDs(b))
	}
	return c
}

func assertConceptIDs(t *testing.T, b *okf.Bundle, want []string) {
	t.Helper()
	if got := conceptIDs(b); !slices.Equal(got, want) {
		t.Errorf("concept IDs = %q, want %q", got, want)
	}
}

func assertEdges(t *testing.T, got, want []okf.Edge) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("edges = %+v, want %+v", got, want)
	}
}

// findRef は c.Refs のうち via と value が合う 1 つを返す。
func findRef(t *testing.T, c *okf.Concept, via okf.Via, value string) okf.Ref {
	t.Helper()
	for _, r := range c.Refs {
		if r.Via == via && r.Value == value {
			return r
		}
	}
	t.Fatalf("%s: no ref with Via %q and Value %q in %+v", c.ID, via, value, c.Refs)
	return okf.Ref{}
}

func findSource(t *testing.T, c *okf.Concept, id string) okf.Source {
	t.Helper()
	for _, s := range c.Sources {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("%s: no source with id %q in %+v", c.ID, id, c.Sources)
	return okf.Source{}
}

func assertTier(t *testing.T, c *okf.Concept, want okf.TrustTier) {
	t.Helper()
	if c.Tier != want {
		t.Errorf("%s: Tier = %q, want %q", c.ID, c.Tier, want)
	}
}

func assertAttestation(t *testing.T, c *okf.Concept, attestable bool, missing []string) {
	t.Helper()
	if c.Attestation.Attestable != attestable || !slices.Equal(c.Attestation.Missing, missing) {
		t.Errorf("%s: Attestation = %+v, want Attestable %v and Missing %q", c.ID, c.Attestation, attestable, missing)
	}
}

// currents は Verified の各事象の Current をファイルの順に返す。
func currents(c *okf.Concept) []bool {
	cs := make([]bool, len(c.Verified))
	for i, v := range c.Verified {
		cs[i] = v.Current
	}
	return cs
}

// computationConcept は、type、runtime、attester のそろった Attested Computation。
// extra は frontmatter に足す行(改行で終える)、body は本文。
func computationConcept(extra, body string) string {
	return "---\ntype: Attested Computation\nruntime: bigquery\nattester:\n  resource: /check.py\n" + extra + "---\n\n" + body
}

// inlineComputation は本文の Computation の節にある、フェンスのブロック。
const inlineComputation = "# Computation\n\n```sql\nSELECT 1\n```\n"

// D01: シンボリックリンクは、バンドルの中を指すものもたどらない。概念にならず、辺の先にもならない。
func TestReadD01Symlinks(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\n---\n\n[b](sub/b.md), [alias](alias.md), [linked](linked/b.md)\n",
		"sub/b.md": conceptOnlyType,
	})
	symlinkOrSkip(t, "a.md", filepath.Join(root, "alias.md"))
	symlinkOrSkip(t, "sub", filepath.Join(root, "linked"))

	b := readRoot(t, root)
	assertConceptIDs(t, b, []string{"a", "sub/b"})
	assertEdges(t, b.Edges, []okf.Edge{{From: "a", To: "sub/b", Via: okf.ViaLink}})
}

// D04: 名前の大文字小文字を区別する。Index.md と LOG.md は予約ファイルではなく、.MD は資産。
func TestReadD04Case(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":     rootIndex,
		"a.md":         "---\ntype: Reference\n---\n\n[notes](notes.MD)\n",
		"notes.MD":     conceptOnlyType,
		"sub/Index.md": conceptOnlyType,
		"sub/LOG.md":   conceptOnlyType,
	})
	assertConceptIDs(t, b, []string{"a", "sub/Index", "sub/LOG"})
	if v := violationDiags(b); len(v) != 0 {
		t.Errorf("violations = %+v, want none", v)
	}
	r := findRef(t, mustConcept(t, b, "a"), okf.ViaLink, "notes.MD")
	if r.Target != (okf.Resolution{Kind: okf.ResolvedInBundle, Path: "notes.MD"}) || !r.Exists || r.Concept != "" {
		t.Errorf("ref to notes.MD = %+v, want an existing in-bundle file that is not a concept", r)
	}
	assertEdges(t, b.Edges, nil)
}

// D11: マージキー << は普通の未知のキーで、展開しない。
func TestReadD11MergeKey(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":      rootIndex,
		"merged.md":     "---\ntype: Reference\nbase: &base\n  title: Merged\n<<: *base\n---\n",
		"only-merge.md": "---\nbase: &base\n  type: Reference\n<<: *base\n---\n",
	})
	assertConceptIDs(t, b, []string{"merged"})
	if c := mustConcept(t, b, "merged"); c.Title != "" {
		t.Errorf("merged: Title = %q, want \"\" (the merge key is not expanded)", c.Title)
	}
}

// D13: 文字列のフィールドに文字列でないスカラーがあれば、書かれた文字を値とする。独自のタグは前に付ける。
func TestReadD13NonStringScalars(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: 2026\nruntime: 3\ntitle: true\ndescription: 1.50\n---\n",
		"b.md":     "---\ntype: Reference\ntitle: !custom x\n---\n",
	})
	a := mustConcept(t, b, "a")
	got := [4]string{a.Type, a.Runtime, a.Title, a.Description}
	if want := [4]string{"2026", "3", "true", "1.50"}; got != want {
		t.Errorf("a: Type, Runtime, Title, Description = %q, want %q", got, want)
	}
	if c := mustConcept(t, b, "b"); c.Title != "!custom x" {
		t.Errorf("b: Title = %q, want %q", c.Title, "!custom x")
	}
}

// D14: type が空でないリストかマッピングなら概念にしない。
func TestReadD14TypeNotString(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"list.md":  "---\ntype: [Metric]\n---\n",
		"map.md":   "---\ntype: {name: Metric}\n---\n",
		"ok.md":    conceptOnlyType,
	})
	assertConceptIDs(t, b, []string{"ok"})
}

// D15: status が文字列でなければ、1 行のフロー形式の YAML を生の値とし、語彙外として扱う。
func TestReadD15StatusNotString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		line    string
		want    okf.Status // "" なら生の値の書き方は問わない
		known   bool
		current bool
	}{
		{"flow list", "status: [stable]", "[stable]", false, false},
		{"block list", "status:\n  - stable", "[stable]", false, false},
		{"boolean", "status: true", "true", false, false},
		{"number", "status: 3", "3", false, false},
		{"mapping", "status: {state: stable}", "", false, false},
		// 対照: 文字列の値と欠落。
		{"absent is stable", "", okf.StatusStable, true, true},
		{"deprecated", "status: deprecated", okf.StatusDeprecated, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{
				"index.md": rootIndex,
				"a.md":     "---\ntype: Reference\n" + tt.line + "\n---\n",
			})
			s := mustConcept(t, b, "a").Status
			if tt.want != "" && s != tt.want {
				t.Errorf("Status = %q, want %q", s, tt.want)
			}
			if s == "" {
				t.Errorf("Status is empty, want the raw value")
			}
			if s.Known() != tt.known || s.Current() != tt.current {
				t.Errorf("Status %q: Known, Current = %v, %v; want %v, %v", s, s.Known(), s.Current(), tt.known, tt.current)
			}
		})
	}
}

// D17: usage_count は負でない core schema の整数だけを読む。引用符の数字、小数、負の数は nil。
// core schema のタグが付いていればタグに従う。
func TestReadD17UsageCount(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md": "---\ntype: Reference\nsources:\n" +
			"  - { id: quoted, resource: https://example.com/a, usage_count: \"5\" }\n" +
			"  - { id: float, resource: https://example.com/b, usage_count: 1.5 }\n" +
			"  - { id: negative, resource: https://example.com/c, usage_count: -3 }\n" +
			"  - { id: tagged, resource: https://example.com/d, usage_count: !!int \"5\" }\n" +
			"  - { id: plain, resource: https://example.com/e, usage_count: 7 }\n" +
			"---\n",
	})
	c := mustConcept(t, b, "a")
	tests := []struct {
		id   string
		want int64 // -1 は nil
	}{
		{"quoted", -1},
		{"float", -1},
		{"negative", -1},
		{"tagged", 5},
		{"plain", 7},
	}
	for _, tt := range tests {
		got := findSource(t, c, tt.id).UsageCount
		switch {
		case tt.want < 0 && got != nil:
			t.Errorf("source %s: UsageCount = %d, want nil", tt.id, *got)
		case tt.want >= 0 && (got == nil || *got != tt.want):
			t.Errorf("source %s: UsageCount = %v, want %d", tt.id, got, tt.want)
		}
	}
}

// D18: parameters[].required は真偽値だけを読む。引用符の "true" は false、!!bool "true" は true。
func TestReadD18Required(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md": "---\ntype: Reference\nparameters:\n" +
			"  - { name: quoted, type: string, required: \"true\" }\n" +
			"  - { name: tagged, type: string, required: !!bool \"true\" }\n" +
			"  - { name: plain, type: string, required: true }\n" +
			"  - { name: absent, type: string }\n" +
			"---\n",
	})
	want := []okf.Parameter{
		{Name: "quoted", Type: "string", Required: false},
		{Name: "tagged", Type: "string", Required: true},
		{Name: "plain", Type: "string", Required: true},
		{Name: "absent", Type: "string", Required: false},
	}
	if got := mustConcept(t, b, "a").Parameters; !slices.Equal(got, want) {
		t.Errorf("Parameters = %+v, want %+v", got, want)
	}
}

// D19: executor.receipt が 1 つのスカラーなら 1 要素のリスト。
func TestReadD19ReceiptScalar(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\nexecutor:\n  resource: /run.md\n  receipt: job_id\n---\n",
	})
	e := mustConcept(t, b, "a").Executor
	if e == nil || e.Resource != "/run.md" || !slices.Equal(e.Receipt, []string{"job_id"}) {
		t.Errorf("Executor = %+v, want resource /run.md and receipt [job_id]", e)
	}
}

// D20: tags の要素のうち、リストとマッピングを捨てる。
func TestReadD20TagElements(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\ntags: [a, [b], {c: d}, e]\n---\n",
	})
	if got := mustConcept(t, b, "a").Tags; !slices.Equal(got, []string{"a", "e"}) {
		t.Errorf("Tags = %q, want [a e]", got)
	}
}

// D21: マッピングを期待する値に、欠落の形でないスカラーや空でないリストがあれば、欠落と同じ。
func TestReadD21NotAMapping(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":          rootIndex,
		"exec-scalar.md":    "---\ntype: Reference\nexecutor: /run.md\n---\n",
		"exec-list.md":      "---\ntype: Reference\nexecutor: [/run.md]\n---\n",
		"attester.md":       "---\ntype: Attested Computation\nruntime: bigquery\nattester: /check.py\n---\n\n" + inlineComputation,
		"window.md":         "---\ntype: Reference\nusage_window: 2026\nsources:\n  - { id: s, resource: https://example.com/s }\n---\n",
		"source-entry.md":   "---\ntype: Reference\nsources:\n  - https://example.com/a\n  - { id: b, resource: https://example.com/b }\n---\n",
		"verified-entry.md": "---\ntype: Reference\nverified:\n  - human:alice\n---\n",
		"param-entry.md":    "---\ntype: Reference\nparameters:\n  - year\n  - { name: month, type: integer }\n---\n",
	})
	for _, id := range []string{"exec-scalar", "exec-list"} {
		if e := mustConcept(t, b, id).Executor; e != nil {
			t.Errorf("%s: Executor = %+v, want nil", id, e)
		}
	}
	att := mustConcept(t, b, "attester")
	if att.Attester != nil {
		t.Errorf("attester: Attester = %+v, want nil", att.Attester)
	}
	assertAttestation(t, att, false, []string{okf.MissingAttester})
	if w := findSource(t, mustConcept(t, b, "window"), "s").UsageWindow; w != nil {
		t.Errorf("window: UsageWindow = %+v, want nil", w)
	}
	src := mustConcept(t, b, "source-entry").Sources
	if len(src) != 1 || src[0].ID != "b" {
		t.Errorf("source-entry: Sources = %+v, want only the entry b", src)
	}
	ver := mustConcept(t, b, "verified-entry")
	if len(ver.Verified) != 0 {
		t.Errorf("verified-entry: Verified = %+v, want none", ver.Verified)
	}
	assertTier(t, ver, okf.Unverified)
	wantParams := []okf.Parameter{{Name: "month", Type: "integer"}}
	if got := mustConcept(t, b, "param-entry").Parameters; !slices.Equal(got, wantParams) {
		t.Errorf("param-entry: Parameters = %+v, want %+v", got, wantParams)
	}
}

// D59: タイムスタンプのフィールドの、文字列でない値は解釈できない値。stale_after なら fresh にしない。
func TestReadD59TimestampNotString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		value   string
		wantRaw string // "" なら生の値の書き方は問わない(空でないことだけを見る)
	}{
		{"integer", "20260101", "20260101"},
		{"boolean", "true", "true"},
		{"list", "[\"2026-01-01\"]", ""},
		{"mapping", "{at: \"2026-01-01\"}", ""},
		{"custom tag", "!custom \"2026-12-31\"", ""},
	}
	for _, tt := range tests {
		t.Run("stale_after "+tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{
				"index.md": rootIndex,
				"a.md":     "---\ntype: Reference\nstale_after: " + tt.value + "\n---\n",
			})
			c := mustConcept(t, b, "a")
			sa := c.StaleAfter
			if sa.Valid || sa.Raw == "" || (tt.wantRaw != "" && sa.Raw != tt.wantRaw) {
				t.Errorf("StaleAfter = %+v, want an invalid value with Raw %q", sa, tt.wantRaw)
			}
			if f := c.Freshness(decisionNow); f != okf.MalformedStaleAfter {
				t.Errorf("Freshness = %q, want %q", f, okf.MalformedStaleAfter)
			}
		})
	}
	t.Run("last_modified and verified at", func(t *testing.T) {
		t.Parallel()
		b := readBundle(t, map[string]string{
			"index.md": rootIndex,
			"a.md": "---\ntype: Reference\n" +
				"verified:\n  - { by: \"human:alice\", at: 20260101 }\n" +
				"sources:\n  - { id: s, resource: https://example.com/s, last_modified: 20260101 }\n" +
				"---\n",
		})
		c := mustConcept(t, b, "a")
		if lm := findSource(t, c, "s").LastModified; lm.Valid || lm.Raw != "20260101" {
			t.Errorf("LastModified = %+v, want an invalid value with Raw \"20260101\"", lm)
		}
		if len(c.Verified) != 1 || c.Verified[0].At.Valid || c.Verified[0].At.Raw != "20260101" || c.Verified[0].Current {
			t.Errorf("Verified = %+v, want one event that is not current, with an invalid at \"20260101\"", c.Verified)
		}
		assertTier(t, c, okf.Unverified)
	})
}

// D60: computation に文字列でない値があれば、見つからない。本文の Computation の節に戻らない。
func TestReadD60ComputationNotString(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":   rootIndex,
		"list.md":    computationConcept("computation: [lib/x.sql]\n", inlineComputation),
		"number.md":  computationConcept("computation: 3\n", inlineComputation),
		"mapping.md": computationConcept("computation: {path: lib/x.sql}\n", inlineComputation),
		"lib/x.sql":  "SELECT 2\n",
		"3":          "SELECT 3\n",
	})
	for _, id := range []string{"list", "mapping", "number"} {
		c := mustConcept(t, b, id)
		if c.Computation != nil {
			t.Errorf("%s: Computation = %+v, want nil", id, c.Computation)
		}
		assertAttestation(t, c, false, []string{okf.MissingComputation})
	}
}

// D23: usage_window の片方の端が欠落・不正なら期間なし。エントリの期間が不正でも最上位の期間に戻らない。
func TestReadD23UsageWindow(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"entry.md": "---\ntype: Reference\n" +
			"usage_window: { from: \"2026-06-01\", to: \"2026-06-30\" }\n" +
			"sources:\n" +
			"  - { id: half, resource: https://example.com/a, usage_window: { from: \"2026-01-01\" } }\n" +
			"  - { id: bad, resource: https://example.com/b, usage_window: { from: \"2026-01-01\", to: soon } }\n" +
			"  - { id: top, resource: https://example.com/c }\n" +
			"---\n",
		"top-half.md": "---\ntype: Reference\nusage_window: { to: \"2026-06-30\" }\n" +
			"sources:\n  - { id: s, resource: https://example.com/s }\n---\n",
		"top-bad.md": "---\ntype: Reference\nusage_window: { from: \"2026-06-01\", to: 20260630 }\n" +
			"sources:\n  - { id: s, resource: https://example.com/s }\n---\n",
	})
	entry := mustConcept(t, b, "entry")
	for _, id := range []string{"half", "bad"} {
		if w := findSource(t, entry, id).UsageWindow; w != nil {
			t.Errorf("entry source %s: UsageWindow = %+v, want nil", id, w)
		}
	}
	// 対照: エントリに期間がなければ、最上位の期間を使う。
	want := okf.Window{From: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)}
	if w := findSource(t, entry, "top").UsageWindow; w == nil || !w.From.Equal(want.From) || !w.To.Equal(want.To) {
		t.Errorf("entry source top: UsageWindow = %+v, want %+v", w, want)
	}
	for _, id := range []string{"top-half", "top-bad"} {
		if w := findSource(t, mustConcept(t, b, id), "s").UsageWindow; w != nil {
			t.Errorf("%s: UsageWindow = %+v, want nil", id, w)
		}
	}
}

// D25: generated が欠落の形でなく、at がない・解釈できない、またはマッピングでなければ、どの事象も current ではない。
func TestReadD25GeneratedUnusable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		generated string
		want      okf.TrustTier
	}{
		{"no at", "generated: { by: agent/1 }", okf.Unverified},
		{"at that cannot be parsed", "generated: { by: agent/1, at: soon }", okf.Unverified},
		{"at that is not a string", "generated: { by: agent/1, at: 20260101 }", okf.Unverified},
		{"scalar", "generated: agent/1", okf.Unverified},
		{"list", "generated: [agent/1]", okf.Unverified},
		// 対照: 欠落の形の generated は「generated がない」なので、事象は current。
		{"empty list is absent", "generated: []", okf.HumanReviewed},
		{"null is absent", "generated: null", okf.HumanReviewed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{
				"index.md": rootIndex,
				"a.md": "---\ntype: Reference\n" + tt.generated + "\n" +
					"verified:\n  - { by: \"human:alice\", at: \"2026-08-01T00:00:00Z\" }\n---\n",
			})
			c := mustConcept(t, b, "a")
			assertTier(t, c, tt.want)
			if got, want := currents(c), []bool{tt.want == okf.HumanReviewed}; !slices.Equal(got, want) {
				t.Errorf("Current of the events = %v, want %v", got, want)
			}
		})
	}
}

// D26: generated.by がなくても generated は残り、generated.at で current を決める。
func TestReadD26GeneratedWithoutBy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		verifiedAt string
		want       okf.TrustTier
	}{
		{"event before generated.at", "2026-06-01T00:00:00Z", okf.Unverified},
		{"event after generated.at", "2026-07-02T00:00:00Z", okf.HumanReviewed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := readBundle(t, map[string]string{
				"index.md": rootIndex,
				"a.md": "---\ntype: Reference\ngenerated: { at: \"2026-07-01T00:00:00Z\" }\n" +
					"verified:\n  - { by: \"human:alice\", at: \"" + tt.verifiedAt + "\" }\n---\n",
			})
			c := mustConcept(t, b, "a")
			g := c.Generated
			if g == nil || g.By != "" || !g.At.Valid || !g.At.Time.Equal(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)) {
				t.Errorf("Generated = %+v, want By \"\" and a valid at 2026-07-01T00:00:00Z", g)
			}
			assertTier(t, c, tt.want)
		})
	}
}

// D27: generated がなく、verified[].at が解釈できない事象は current ではない。
func TestReadD27VerifiedAtUnparseable(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"only.md":  "---\ntype: Reference\nverified:\n  - { by: \"human:alice\", at: soon }\n---\n",
		"mixed.md": "---\ntype: Reference\nverified:\n" +
			"  - { by: \"human:alice\", at: soon }\n" +
			"  - { by: \"process:nightly\", at: \"2026-01-01\" }\n---\n",
	})
	only := mustConcept(t, b, "only")
	assertTier(t, only, okf.Unverified)
	if got := currents(only); !slices.Equal(got, []bool{false}) {
		t.Errorf("only: Current of the events = %v, want [false]", got)
	}
	mixed := mustConcept(t, b, "mixed")
	assertTier(t, mixed, okf.MachineConfirmed)
	if got := currents(mixed); !slices.Equal(got, []bool{false, true}) {
		t.Errorf("mixed: Current of the events = %v, want [false true]", got)
	}
}

// D28: human: で id が空なら human ではない。
func TestReadD28EmptyHumanID(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\nverified:\n  - { by: \"human:\", at: \"2026-07-01T00:00:00Z\" }\n---\n",
	})
	assertTier(t, mustConcept(t, b, "a"), okf.MachineConfirmed)
	if okf.Actor("human:").Human() {
		t.Errorf(`Actor("human:").Human() = true, want false`)
	}
	if !okf.Actor("human:alice").Human() {
		t.Errorf(`Actor("human:alice").Human() = false, want true`)
	}
}

// D29: スキームは大文字小文字を区別する。HUMAN: は human ではない。
func TestReadD29SchemeCase(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\nverified:\n  - { by: \"HUMAN:alice\", at: \"2026-07-01T00:00:00Z\" }\n---\n",
	})
	assertTier(t, mustConcept(t, b, "a"), okf.MachineConfirmed)
	if okf.Actor("HUMAN:alice").Human() {
		t.Errorf(`Actor("HUMAN:alice").Human() = true, want false`)
	}
}

// D36: <...> で囲んだ、空白を含む destination は unresolved で、辺にならない。
func TestReadD36AngleDestination(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":      rootIndex,
		"a.md":          "---\ntype: Reference\n---\n\n[spaced](<my concept.md>) and [encoded](my%20concept.md)\n",
		"my concept.md": conceptOnlyType,
	})
	a := mustConcept(t, b, "a")
	if r := findRef(t, a, okf.ViaLink, "my concept.md"); r.Target.Kind != okf.Unresolved || r.Concept != "" {
		t.Errorf("ref <my concept.md> = %+v, want unresolved", r)
	}
	r := findRef(t, a, okf.ViaLink, "my%20concept.md")
	if r.Target != (okf.Resolution{Kind: okf.ResolvedInBundle, Path: "my concept.md"}) || r.Concept != "my concept" {
		t.Errorf("ref my%%20concept.md = %+v, want the concept \"my concept\"", r)
	}
	assertEdges(t, b.Edges, []okf.Edge{{From: "a", To: "my concept", Via: okf.ViaLink}})
}

// D37: URI 参照として正しくない sources[].resource はスコープ記述子で、unresolved。正しい値は解決し、概念を指せば辺。
func TestReadD37ScopeDescriptor(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md": "---\ntype: Reference\nsources:\n" +
			"  - { id: scope, resource: all tables in finance }\n" +
			"  - { id: file, resource: b.md }\n---\n",
		"b.md": conceptOnlyType,
	})
	a := mustConcept(t, b, "a")
	if s := findSource(t, a, "scope"); s.Resource != "all tables in finance" {
		t.Errorf("source scope: Resource = %q, want %q", s.Resource, "all tables in finance")
	}
	if r := findRef(t, a, okf.ViaSource, "all tables in finance"); r.Target.Kind != okf.Unresolved || r.Concept != "" {
		t.Errorf("scope descriptor ref = %+v, want unresolved", r)
	}
	assertEdges(t, b.Edges, []okf.Edge{{From: "a", To: "b", Via: okf.ViaSource}})
}

// D38: 自分自身へのリンクは辺にしない。パスフィールドは自分自身へのものも辺にする。
func TestReadD38SelfReference(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\nresource: a.md\n---\n\n[me](a.md) and [b](b.md)\n",
		"b.md":     conceptOnlyType,
	})
	self := okf.Edge{From: "a", To: "a", Via: okf.ViaResource}
	link := okf.Edge{From: "a", To: "b", Via: okf.ViaLink}
	assertEdges(t, b.Edges, []okf.Edge{self, link})
	if r := findRef(t, mustConcept(t, b, "a"), okf.ViaLink, "a.md"); r.Concept != "a" {
		t.Errorf("link to itself: Concept = %q, want \"a\" (the ref names the concept even though it is not an edge)", r.Concept)
	}
	assertEdges(t, b.Incoming("a"), []okf.Edge{self})
	assertEdges(t, b.Incoming("b"), []okf.Edge{link})
}

// D39: deprecated でない概念の superseded_by は辺にしない。
func TestReadD39SupersededByWithoutDeprecated(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md":  rootIndex,
		"new.md":    conceptOnlyType,
		"dep.md":    "---\ntype: Reference\nstatus: deprecated\nsuperseded_by: new.md\n---\n",
		"stable.md": "---\ntype: Reference\nstatus: stable\nsuperseded_by: new.md\n---\n",
		"plain.md":  "---\ntype: Reference\nsuperseded_by: new.md\n---\n",
		"odd.md":    "---\ntype: Reference\nstatus: experimental\nsuperseded_by: new.md\n---\n",
	})
	want := []okf.Edge{{From: "dep", To: "new", Via: okf.ViaSupersededBy}}
	assertEdges(t, b.Edges, want)
	assertEdges(t, b.Incoming("new"), want)
	if r := findRef(t, mustConcept(t, b, "stable"), okf.ViaSupersededBy, "new.md"); r.Concept != "new" {
		t.Errorf("stable: superseded_by ref Concept = %q, want \"new\" (the ref stays; only the edge is dropped)", r.Concept)
	}
}

// D62: バンドルルートのディレクトリを指す値は in-bundle で Path は ""。末尾の / は残さない。辺にならない。
func TestReadD62DirectoryTarget(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Reference\n---\n\n[root](/), [here](./), and [sub](sub/)\n",
		"sub/c.md": conceptOnlyType,
	})
	a := mustConcept(t, b, "a")
	tests := []struct {
		value string
		path  string
	}{
		{"/", ""},
		{"./", ""},
		{"sub/", "sub"},
	}
	for _, tt := range tests {
		r := findRef(t, a, okf.ViaLink, tt.value)
		if r.Target != (okf.Resolution{Kind: okf.ResolvedInBundle, Path: tt.path}) || !r.Exists || r.Concept != "" {
			t.Errorf("ref %q = %+v, want an existing in-bundle directory %q that is not a concept", tt.value, r, tt.path)
		}
	}
	assertEdges(t, b.Edges, nil)
}

// D40: attester が空のマッピングなら attester.resource がないので attest できない。
func TestReadD40EmptyAttester(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     "---\ntype: Attested Computation\nruntime: bigquery\nattester: {}\n---\n\n" + inlineComputation,
	})
	assertAttestation(t, mustConcept(t, b, "a"), false, []string{okf.MissingAttester})
}

// D41: executor がなくても attest できる。
func TestReadD41NoExecutor(t *testing.T) {
	t.Parallel()
	b := readBundle(t, map[string]string{
		"index.md": rootIndex,
		"a.md":     computationConcept("", inlineComputation),
		"check.py": "# attester\n",
	})
	c := mustConcept(t, b, "a")
	if c.Executor != nil {
		t.Errorf("Executor = %+v, want nil", c.Executor)
	}
	assertAttestation(t, c, true, nil)
}

// D42: computation が URL、バンドルの外、ディレクトリ、シンボリックリンクなら見つからない。本文に戻らない。
func TestReadD42ComputationNotAFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		value   string
		symlink bool // bundle/link.sql を real.sql へのシンボリックリンクにする
	}{
		{"url", "https://example.com/x.sql", false},
		{"outside the bundle", "../outside.sql", false},
		{"root-relative outside the bundle", "/../outside.sql", false},
		{"directory", "lib", false},
		{"directory with a slash", "lib/", false},
		{"symbolic link", "link.sql", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			root := filepath.Join(base, "bundle")
			writeTree(t, base, map[string]string{
				"outside.sql":           "SELECT 9\n",
				"bundle/index.md":       rootIndex,
				"bundle/real.sql":       "SELECT 2\n",
				"bundle/lib/sub.sql":    "SELECT 3\n",
				"bundle/computation.md": computationConcept("computation: "+tt.value+"\n", inlineComputation),
			})
			if tt.symlink {
				symlinkOrSkip(t, "real.sql", filepath.Join(root, "link.sql"))
			}
			c := mustConcept(t, readRoot(t, root), "computation")
			if c.Computation != nil {
				t.Errorf("Computation = %+v, want nil", c.Computation)
			}
			assertAttestation(t, c, false, []string{okf.MissingComputation})
		})
	}
	t.Run("regular file in the bundle", func(t *testing.T) {
		t.Parallel()
		b := readBundle(t, map[string]string{
			"index.md":       rootIndex,
			"real.sql":       "SELECT 2\n",
			"computation.md": computationConcept("computation: real.sql\n", inlineComputation),
		})
		c := mustConcept(t, b, "computation")
		if want := (okf.Computation{Path: "real.sql", Code: "SELECT 2\n"}); c.Computation == nil || *c.Computation != want {
			t.Errorf("Computation = %+v, want %+v", c.Computation, want)
		}
	})
}

// D43: Computation の節は、文字が Computation に完全一致する ATX の見出しで始まる。Setext は節を始めない。
func TestReadD43ComputationHeading(t *testing.T) {
	t.Parallel()
	block := "```sql\nSELECT 1\n```\n"
	b := readBundle(t, map[string]string{
		"index.md":   rootIndex,
		"lower.md":   computationConcept("", "# computation\n\n"+block),
		"setext1.md": computationConcept("", "Computation\n===========\n\n"+block),
		"setext2.md": computationConcept("", "Computation\n-----------\n\n"+block),
		"atx2.md":    computationConcept("", "## Computation\n\n"+block),
	})
	for _, id := range []string{"lower", "setext1", "setext2"} {
		c := mustConcept(t, b, id)
		if c.Computation != nil {
			t.Errorf("%s: Computation = %+v, want nil", id, c.Computation)
		}
		assertAttestation(t, c, false, []string{okf.MissingComputation})
	}
	c := mustConcept(t, b, "atx2")
	if want := (okf.Computation{Code: "SELECT 1\n"}); c.Computation == nil || *c.Computation != want {
		t.Errorf("atx2: Computation = %+v, want %+v", c.Computation, want)
	}
}

// D46: okf_version が 0.2 以前、宣言なし、未知でも v0.3 として読む。パスフィールドはファイルのディレクトリから解決する。
func TestReadD46OkfVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		index string // "" なら index.md を置かない
	}{
		{"0.2", "---\nokf_version: \"0.2\"\n---\n"},
		{"unknown", "---\nokf_version: \"9.9\"\n---\n"},
		{"no okf_version", "---\ntitle: Bundle\n---\n"},
		{"no index.md", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"sub/a.md": "---\ntype: Reference\nresource: b.md\n---\n",
				"b.md":     conceptOnlyType,
			}
			if tt.index != "" {
				files["index.md"] = tt.index
			}
			b := readBundle(t, files)
			r := findRef(t, mustConcept(t, b, "sub/a"), okf.ViaResource, "b.md")
			if r.Target != (okf.Resolution{Kind: okf.ResolvedInBundle, Path: "sub/b.md"}) || r.Exists || r.Concept != "" {
				t.Errorf("resource b.md = %+v, want the missing in-bundle file sub/b.md", r)
			}
			assertEdges(t, b.Edges, nil)
		})
	}
}
