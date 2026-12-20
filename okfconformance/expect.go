package okfconformance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// expectation は層 B のケースで、Snapshot に対して確かめる 1 つの期待。
type expectation interface {
	check(t *testing.T, s *Snapshot)
	// conceptIDs は期待が参照する概念 ID。自己検査に使う。
	conceptIDs() []string
	// describe は期待の種類と値を決定論的な文字列で返す。ケースの台帳(golden)に載せる。
	describe() string
}

// conceptSet: 概念の集合がちょうどこれであること。
type conceptSet []string

func (e conceptSet) check(t *testing.T, s *Snapshot) {
	t.Helper()
	got := slices.Sorted(maps.Keys(s.Concepts))
	want := sortedSet(e)
	if !slices.Equal(got, want) {
		t.Errorf("概念の集合 = %q、期待は %q", got, want)
	}
}
func (e conceptSet) conceptIDs() []string { return e }
func (e conceptSet) describe() string     { return fmt.Sprintf("concepts=%q", sortedSet(e)) }

// notConcepts: これらの ID が概念でないこと。
type notConcepts []string

func (e notConcepts) check(t *testing.T, s *Snapshot) {
	t.Helper()
	for _, id := range e {
		if _, ok := s.Concepts[id]; ok {
			t.Errorf("%q は概念として扱ってはならない", id)
		}
	}
}
func (e notConcepts) conceptIDs() []string { return nil }
func (e notConcepts) describe() string     { return fmt.Sprintf("not-concepts=%q", sortedSet(e)) }

// typeIs: 概念の type。
type typeIs struct{ id, want string }

func (e typeIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.Type != e.want {
		t.Errorf("%s の Type = %q、期待は %q", e.id, c.Type, e.want)
	}
}
func (e typeIs) conceptIDs() []string { return []string{e.id} }
func (e typeIs) describe() string     { return fmt.Sprintf("type(%s)=%q", e.id, e.want) }

// tierIs: 信頼ティア。
type tierIs struct {
	id   string
	want TrustTier
}

func (e tierIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.TrustTier != e.want {
		t.Errorf("%s の TrustTier = %q、期待は %q", e.id, c.TrustTier, e.want)
	}
}
func (e tierIs) conceptIDs() []string { return []string{e.id} }
func (e tierIs) describe() string     { return fmt.Sprintf("tier(%s)=%s", e.id, e.want) }

// freshIs: 鮮度。
type freshIs struct {
	id   string
	want bool
}

func (e freshIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.Fresh != e.want {
		t.Errorf("%s の Fresh = %v、期待は %v", e.id, c.Fresh, e.want)
	}
}
func (e freshIs) conceptIDs() []string { return []string{e.id} }
func (e freshIs) describe() string     { return fmt.Sprintf("fresh(%s)=%v", e.id, e.want) }

// attestableIs: attest できるか。
type attestableIs struct {
	id   string
	want bool
}

func (e attestableIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.Attestable != e.want {
		t.Errorf("%s の Attestable = %v、期待は %v", e.id, c.Attestable, e.want)
	}
}
func (e attestableIs) conceptIDs() []string { return []string{e.id} }
func (e attestableIs) describe() string     { return fmt.Sprintf("attestable(%s)=%v", e.id, e.want) }

// statusIs: 実効的な status。
type statusIs struct{ id, want string }

func (e statusIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.Status != e.want {
		t.Errorf("%s の Status = %q、期待は %q", e.id, c.Status, e.want)
	}
}
func (e statusIs) conceptIDs() []string { return []string{e.id} }
func (e statusIs) describe() string     { return fmt.Sprintf("status(%s)=%q", e.id, e.want) }

// tagsAre: タグ。nil と空は同じに扱う。集合として比べる(仕様は順序と重複に意味を与えていない)。
type tagsAre struct {
	id   string
	want []string
}

func (e tagsAre) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && !slices.Equal(sortedSet(c.Tags), sortedSet(e.want)) {
		t.Errorf("%s の Tags = %q、期待は %q(集合として比べる。順序と重複は問わない)", e.id, c.Tags, e.want)
	}
}

func (e tagsAre) conceptIDs() []string { return []string{e.id} }
func (e tagsAre) describe() string     { return fmt.Sprintf("tags(%s)=%q", e.id, sortedSet(e.want)) }

// sourcesAre: sources のエントリ。nil と空は同じに扱う。順序は問わない。
// UsageWindow は、期待の UsageCount が nil でないエントリについてだけ比べる。
type sourcesAre struct {
	id   string
	want []Source
}

func (e sourcesAre) check(t *testing.T, s *Snapshot) {
	t.Helper()
	c, ok := concept(t, s, e.id)
	if !ok {
		return
	}
	if len(c.Sources) != len(e.want) {
		t.Errorf("%s の Sources = %s、期待は %s", e.id, formatSources(c.Sources), formatSources(e.want))
		return
	}
	used := make([]bool, len(c.Sources))
	for _, w := range e.want {
		found := false
		for i, g := range c.Sources {
			if !used[i] && sourceMatches(g, w) {
				used[i], found = true, true
				break
			}
		}
		if !found {
			t.Errorf("%s の Sources に %s に合うエントリがない。Sources = %s", e.id, formatSources([]Source{w}), formatSources(c.Sources))
		}
	}
}

// sourceMatches は got が want に合うかを返す。時刻は瞬間として比べる。
func sourceMatches(got, want Source) bool {
	if got.ID != want.ID || got.Resource != want.Resource || !got.LastModified.Equal(want.LastModified) {
		return false
	}
	if (got.UsageCount == nil) != (want.UsageCount == nil) {
		return false
	}
	if want.UsageCount == nil {
		return true
	}
	if *got.UsageCount != *want.UsageCount {
		return false
	}
	if (got.UsageWindow == nil) != (want.UsageWindow == nil) {
		return false
	}
	return want.UsageWindow == nil ||
		(got.UsageWindow.From.Equal(want.UsageWindow.From) && got.UsageWindow.To.Equal(want.UsageWindow.To))
}

func formatSources(ss []Source) string {
	parts := make([]string, 0, len(ss))
	for _, s := range ss {
		p := fmt.Sprintf("{id=%q resource=%q", s.ID, s.Resource)
		if !s.LastModified.IsZero() {
			p += " last_modified=" + s.LastModified.UTC().Format(time.RFC3339Nano)
		}
		if s.UsageCount != nil {
			p += fmt.Sprintf(" usage_count=%d", *s.UsageCount)
		}
		if s.UsageWindow != nil {
			p += fmt.Sprintf(" usage_window=%s..%s", s.UsageWindow.From.UTC().Format(time.RFC3339), s.UsageWindow.To.UTC().Format(time.RFC3339))
		}
		parts = append(parts, p+"}")
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
func (e sourcesAre) conceptIDs() []string { return []string{e.id} }
func (e sourcesAre) describe() string {
	return fmt.Sprintf("sources(%s)=%s", e.id, formatSources(sortedSources(e.want)))
}

// paramsAre: parameters のエントリ。nil と空は同じに扱う。
// 仕様は parameters の順序に意味を与えていない(名前で束縛する)ので、集合として比べる。
type paramsAre struct {
	id   string
	want []Parameter
}

func (e paramsAre) check(t *testing.T, s *Snapshot) {
	t.Helper()
	c, ok := concept(t, s, e.id)
	if !ok {
		return
	}
	if got, want := sortedParams(c.Parameters), sortedParams(e.want); !slices.Equal(got, want) {
		t.Errorf("%s の Parameters = %+v、期待は %+v(順序は問わない)", e.id, c.Parameters, e.want)
	}
}

func sortedParams(ps []Parameter) []Parameter {
	out := slices.Clone(ps)
	slices.SortFunc(out, func(a, b Parameter) int {
		return strings.Compare(fmt.Sprintf("%s\x00%s\x00%v", a.Name, a.Type, a.Required), fmt.Sprintf("%s\x00%s\x00%v", b.Name, b.Type, b.Required))
	})
	return out
}
func (e paramsAre) conceptIDs() []string { return []string{e.id} }
func (e paramsAre) describe() string {
	return fmt.Sprintf("params(%s)=%+v", e.id, sortedParams(e.want))
}

// computationIs: 見つかる computation。want が nil なら missing。
type computationIs struct {
	id   string
	want *Computation
}

func (e computationIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	c, ok := concept(t, s, e.id)
	if !ok {
		return
	}
	switch {
	case e.want == nil && c.Computation != nil:
		t.Errorf("%s の computation は missing のはずだが、見つかった: %+v", e.id, *c.Computation)
	case e.want != nil && c.Computation == nil:
		t.Errorf("%s の computation が見つからない。期待は %+v", e.id, *e.want)
	case e.want != nil:
		got := Computation{Path: c.Computation.Path, Code: strings.TrimRight(c.Computation.Code, "\r\n")}
		if got != *e.want {
			t.Errorf("%s の Computation = %+v、期待は %+v", e.id, got, *e.want)
		}
	}
}
func (e computationIs) conceptIDs() []string { return []string{e.id} }
func (e computationIs) describe() string {
	if e.want == nil {
		return fmt.Sprintf("computation(%s)=missing", e.id)
	}
	return fmt.Sprintf("computation(%s)=%+v", e.id, *e.want)
}

// edgesAre: バンドルグラフの辺の集合がちょうどこれであること。
type edgesAre []Edge

func (e edgesAre) check(t *testing.T, s *Snapshot) {
	t.Helper()
	got := sortedEdges(s.Edges)
	want := sortedEdges(e)
	if !slices.Equal(got, want) {
		t.Errorf("辺の集合 = %s、期待は %s", formatEdges(got), formatEdges(want))
	}
}
func (e edgesAre) conceptIDs() []string { return edgeIDs(e) }
func (e edgesAre) describe() string     { return "edges=" + formatEdges(sortedEdges(e)) }

// hasEdge: この辺があること。
type hasEdge Edge

func (e hasEdge) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if !slices.Contains(s.Edges, Edge(e)) {
		t.Errorf("辺 %s がない。辺の集合: %s", formatEdges([]Edge{Edge(e)}), formatEdges(sortedEdges(s.Edges)))
	}
}
func (e hasEdge) conceptIDs() []string { return []string{e.From, e.To} }
func (e hasEdge) describe() string     { return "has-edge=" + formatEdges([]Edge{Edge(e)}) }

// edgesFrom: from からの辺の行き先がちょうど want(空なら辺がないこと)。
type edgesFrom struct {
	from string
	want []string
}

func (e edgesFrom) check(t *testing.T, s *Snapshot) {
	t.Helper()
	var got []string
	for _, ed := range s.Edges {
		if ed.From == e.from {
			got = append(got, ed.To)
		}
	}
	got = sortedSet(got)
	want := sortedSet(e.want)
	if !slices.Equal(got, want) {
		t.Errorf("%s からの辺の行き先 = %q、期待は %q", e.from, got, want)
	}
}
func (e edgesFrom) conceptIDs() []string { return append([]string{e.from}, e.want...) }
func (e edgesFrom) describe() string {
	return fmt.Sprintf("edges-from(%s)=%q", e.from, sortedSet(e.want))
}

// concept は概念を探す。なければテストを失敗させて ok を false にする。
func concept(t *testing.T, s *Snapshot, id string) (Concept, bool) {
	t.Helper()
	c, ok := s.Concepts[id]
	if !ok {
		t.Errorf("概念 %q がない。概念の集合: %q", id, slices.Sorted(maps.Keys(s.Concepts)))
	}
	return c, ok
}

func sortedEdges(es []Edge) []Edge {
	out := slices.Clone(es)
	slices.SortFunc(out, func(a, b Edge) int {
		if c := strings.Compare(a.From, b.From); c != 0 {
			return c
		}
		return strings.Compare(a.To, b.To)
	})
	return slices.Compact(out)
}

func formatEdges(es []Edge) string {
	parts := make([]string, 0, len(es))
	for _, e := range es {
		parts = append(parts, fmt.Sprintf("%s -> %s", e.From, e.To))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func edgeIDs(es []Edge) []string {
	var ids []string
	for _, e := range es {
		ids = append(ids, e.From, e.To)
	}
	return ids
}

// noEdge: この辺がないこと。
type noEdge Edge

func (e noEdge) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if slices.Contains(s.Edges, Edge(e)) {
		t.Errorf("辺 %s があってはならない", formatEdges([]Edge{Edge(e)}))
	}
}
func (e noEdge) conceptIDs() []string { return []string{e.From} }
func (e noEdge) describe() string     { return "no-edge=" + formatEdges([]Edge{Edge(e)}) }

// sameFresh: 概念 ids の Fresh が、基準の概念 ref の Fresh と同じであること。
// 「欠落と同じ」を、欠落したときの結果そのものを決めずに確かめる。
type sameFresh struct {
	ref string
	ids []string
}

func (e sameFresh) check(t *testing.T, s *Snapshot) {
	t.Helper()
	base, ok := concept(t, s, e.ref)
	if !ok {
		return
	}
	for _, id := range e.ids {
		if c, ok := concept(t, s, id); ok && c.Fresh != base.Fresh {
			t.Errorf("%s の Fresh = %v。欠落した %s(Fresh = %v)と同じであるべき", id, c.Fresh, e.ref, base.Fresh)
		}
	}
}
func (e sameFresh) conceptIDs() []string { return append([]string{e.ref}, e.ids...) }
func (e sameFresh) describe() string     { return fmt.Sprintf("same-fresh-as(%s)=%q", e.ref, e.ids) }

// checkEdgeEndpoints は、バンドルグラフのすべての辺の両端が概念であることを確かめる(§6.4)。
// 層 B のすべてのケースで、期待とは別に確かめる。
func checkEdgeEndpoints(t *testing.T, s *Snapshot) {
	t.Helper()
	for _, e := range s.Edges {
		for _, id := range []string{e.From, e.To} {
			if _, ok := s.Concepts[id]; !ok {
				t.Errorf("辺 %s の端 %q が概念の集合にない(§6.4: 辺は概念から概念へ)", formatEdges([]Edge{e}), id)
			}
		}
	}
}

// statusIsNot: 実効的な status が not ではないこと(値の文字列表現は問わない)。
// 語彙外の値(リスト、マッピング、大文字小文字の違う語)は stable ではない(§5.4)。
type statusIsNot struct{ id, not string }

func (e statusIsNot) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.Status == e.not {
		t.Errorf("%s の Status = %q。語彙外の値なので %q ではない(§5.4)", e.id, c.Status, e.not)
	}
}
func (e statusIsNot) conceptIDs() []string { return []string{e.id} }
func (e statusIsNot) describe() string     { return fmt.Sprintf("status(%s)!=%q", e.id, e.not) }

// lastModifiedIs: ただ 1 つの sources のエントリの last_modified の瞬間。want がゼロ値なら「解釈できない」。
type lastModifiedIs struct {
	id   string
	want time.Time
}

func (e lastModifiedIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	c, ok := concept(t, s, e.id)
	if !ok {
		return
	}
	if len(c.Sources) != 1 {
		t.Fatalf("%s の Sources = %s、エントリは 1 つ", e.id, formatSources(c.Sources))
	}
	if got := c.Sources[0].LastModified; !got.Equal(e.want) {
		t.Errorf("%s の LastModified = %v、期待は %v(ゼロ値は解釈できない値)", e.id, got, e.want)
	}
}
func (e lastModifiedIs) conceptIDs() []string { return []string{e.id} }
func (e lastModifiedIs) describe() string {
	return fmt.Sprintf("last-modified(%s)=%s", e.id, fmtInstant(e.want))
}

// windowBoundIs: ただ 1 つの sources のエントリの UsageWindow の from か to。
// valid が false なら、その端が時刻になっていないこと(UsageWindow が nil か、その端がゼロ値)。
type windowBoundIs struct {
	id    string
	bound string // "from" か "to"
	want  time.Time
	valid bool
}

func (e windowBoundIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	c, ok := concept(t, s, e.id)
	if !ok {
		return
	}
	if len(c.Sources) != 1 {
		t.Fatalf("%s の Sources = %s、エントリは 1 つ", e.id, formatSources(c.Sources))
	}
	w := c.Sources[0].UsageWindow
	var got time.Time
	if w != nil {
		got = w.To
		if e.bound == "from" {
			got = w.From
		}
	}
	if e.valid && (w == nil || !got.Equal(e.want)) {
		t.Errorf("%s の UsageWindow = %+v、%s の期待は %v", e.id, w, e.bound, e.want)
	}
	if !e.valid && w != nil && !got.IsZero() {
		t.Errorf("%s: 解釈できない usage_window.%s が時刻 %v になった", e.id, e.bound, got)
	}
}
func (e windowBoundIs) conceptIDs() []string { return []string{e.id} }
func (e windowBoundIs) describe() string {
	if !e.valid {
		return fmt.Sprintf("usage-window.%s(%s)=not-a-time", e.bound, e.id)
	}
	return fmt.Sprintf("usage-window.%s(%s)=%s", e.bound, e.id, fmtInstant(e.want))
}

// windowIs: ただ 1 つの sources のエントリの UsageWindow。want が nil なら window がないこと。
type windowIs struct {
	id   string
	want *Window
}

func (e windowIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	c, ok := concept(t, s, e.id)
	if !ok {
		return
	}
	if len(c.Sources) != 1 {
		t.Fatalf("%s の Sources = %s、エントリは 1 つ", e.id, formatSources(c.Sources))
	}
	got := c.Sources[0].UsageWindow
	switch {
	case e.want == nil && got != nil:
		t.Errorf("%s の UsageWindow = %+v、期待は なし", e.id, *got)
	case e.want != nil && (got == nil || !got.From.Equal(e.want.From) || !got.To.Equal(e.want.To)):
		t.Errorf("%s の UsageWindow = %+v、期待は %+v", e.id, got, *e.want)
	}
}
func (e windowIs) conceptIDs() []string { return []string{e.id} }
func (e windowIs) describe() string {
	if e.want == nil {
		return fmt.Sprintf("usage-window(%s)=none", e.id)
	}
	return fmt.Sprintf("usage-window(%s)=%s..%s", e.id, fmtInstant(e.want.From), fmtInstant(e.want.To))
}

func fmtInstant(t time.Time) string {
	if t.IsZero() {
		return "none"
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func sortedSources(ss []Source) []Source {
	out := slices.Clone(ss)
	slices.SortFunc(out, func(a, b Source) int {
		return strings.Compare(formatSources([]Source{a}), formatSources([]Source{b}))
	})
	return out
}

// runtimeIs: `runtime` の値がそのまま保たれていること(§10.2、§11.2 規則 4)。
type runtimeIs struct{ id, want string }

func (e runtimeIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && c.Runtime != e.want {
		t.Errorf("%s の Runtime = %q、期待は %q", e.id, c.Runtime, e.want)
	}
}
func (e runtimeIs) conceptIDs() []string { return []string{e.id} }
func (e runtimeIs) describe() string     { return fmt.Sprintf("runtime(%s)=%q", e.id, e.want) }

// receiptIs: `executor.receipt` で宣言されたフィールドの集合(§10.2)。
type receiptIs struct {
	id   string
	want []string
}

func (e receiptIs) check(t *testing.T, s *Snapshot) {
	t.Helper()
	if c, ok := concept(t, s, e.id); ok && !slices.Equal(sortedSet(c.Receipt), sortedSet(e.want)) {
		t.Errorf("%s の Receipt = %q、期待は %q(順序は問わない)", e.id, c.Receipt, e.want)
	}
}
func (e receiptIs) conceptIDs() []string { return []string{e.id} }
func (e receiptIs) describe() string     { return fmt.Sprintf("receipt(%s)=%q", e.id, sortedSet(e.want)) }
