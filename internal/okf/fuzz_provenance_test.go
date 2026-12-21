package okf_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sori883/okf-cli/internal/okf"
)

// Verify と Revise のファズ(v0.2 の設計「どんな入力でも、壊れた frontmatter を書かない」)。
// frontmatter の読み方の道具は fuzz_setfield_test.go のものを使う。

// writtenLayout は okf が書く時刻の形(秒までの UTC。D52)。
const writtenLayout = "2006-01-02T15:04:05Z"

// fuzzAt は sec を 1970 年から 9999 年までの秒に収めた時刻。
func fuzzAt(sec int64) time.Time {
	const span = 253402300800 // 1970-01-01T00:00:00Z から 9999-12-31T23:59:59Z までの秒の数
	sec %= span
	if sec < 0 {
		sec += span
	}
	return time.Unix(sec, 0).UTC()
}

// uniqueValue は m のキー key がちょうど 1 つあるとき、その値を返す。alias はたどらない。
func uniqueValue(m *yaml.Node, key string) (*yaml.Node, bool) {
	if m.Kind != yaml.MappingNode {
		return nil, false
	}
	idx := keyIndexes(m, key)
	if len(idx) != 1 {
		return nil, false
	}
	return m.Content[idx[0]+1], true
}

// uniqueString は m のキー key がちょうど 1 つあり、値が文字列のとき、その文字列を返す。
func uniqueString(m *yaml.Node, key string) (string, bool) {
	v, ok := uniqueValue(m, key)
	if !ok {
		return "", false
	}
	return stringValue(v)
}

// generatedAtOf は top の generated がマッピングで、at が解釈できる文字列のとき、その時刻を返す。
func generatedAtOf(top *yaml.Node) (time.Time, bool) {
	g, ok := uniqueValue(top, "generated")
	if !ok {
		return time.Time{}, false
	}
	s, ok := uniqueString(g, "at")
	if !ok {
		return time.Time{}, false
	}
	ts, err := okf.ParseTimestamp(s)
	return ts, err == nil
}

// isEvent は n(alias ならその先)が by と at をその文字列で持つマッピングかを返す。
func isEvent(n *yaml.Node, by, at string) bool {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	gotBy, okBy := uniqueString(n, "by")
	gotAt, okAt := uniqueString(n, "at")
	return okBy && okAt && gotBy == by && gotAt == at
}

// hasEvent は top の verified(リスト、または 1 つのマッピング)に、その by と at の事象があるかを返す。
func hasEvent(top *yaml.Node, by, at string) bool {
	v, ok := uniqueValue(top, "verified")
	if !ok {
		return false
	}
	if v.Kind == yaml.AliasNode && v.Alias != nil {
		v = v.Alias
	}
	if v.Kind == yaml.SequenceNode {
		return slices.ContainsFunc(v.Content, func(e *yaml.Node) bool { return isEvent(e, by, at) })
	}
	return isEvent(v, by, at)
}

// provenanceSeeds は Verify と Revise のファズの種。
var provenanceSeeds = []string{
	"",
	"---\n---\n",
	"---\ntype: Metric\n---\n",
	"---\ntype: Metric\n" + generatedLine + "\ntitle: \"Revenue\"\n---\n\n# Body\n",
	"---\ntype: Metric\n" + exampleBefore + "\nverified: { by: \"human:ahormati\", at: \"2026-06-25T09:00:00Z\" }\n---\n",
	"---\ntype: Metric\ngenerated:\n  by: agent/1 # writer\n  at: 2026-06-20\n  x-run: 42\nverified:\n  - { by: \"human:a\", at: \"2026-06-25\" } # c\n\n# about\ntitle: T\n---\n",
	"---\r\ntype: Metric\r\ngenerated: { by: agent/1, at: \"2026-06-20\" }\r\nverified:\r\n- by: human:a\r\n  at: \"2026-06-25\"\r\n---\r\n",
	"---\n  type: Metric\n  verified: [ { by: \"human:a\", at: \"2026-08-01\" } ]\n  generated: {at: 2026-06-20,   by: agent/1}\n---\n",
	"---\ntype: Metric\nverified: []\ngenerated: {}\n...\n---\n",
	"---\ntype: Metric\nverified:\ngenerated: ~\n---\n",
	"---\ntype: Metric\nverified:\n  by: human:a\n  at: \"2026-06-25\"\ngenerated: agent/1\n---\n",
	"---\ntype: Metric\nverified: [\n  { by: human:a, at: \"2026-06-25\" }\n]\ngenerated: { by: agent/1,\n  at: \"2026-06-20\" }\n---\n",
	"---\ntype: Metric\nx: &v [{ by: human:a, at: \"2026-06-25\" }]\nverified: *v\ny: &g { by: agent/1, at: \"2026-06-20\" }\ngenerated: *g\n---\n",
	"---\ntype: Metric\nverified: &v\n  - &e { by: human:a, at: \"2026-06-25\" }\n  - *e\ngenerated: &g { by: agent/1, at: \"2026-06-20\" }\n---\n",
	"---\ntype: Metric\n\"verified\":\n  - { by: \"human:bob\", at: \"2026-09-02T09:00:00Z\" }\n'generated': { \"by\": \"human:alice\", 'at': \"2026-09-10T00:00:00Z\" }\n---\n",
	"---\ntype: Metric\ngenerated: { by: agent/1, at: soon }\nverified: yes\n---\n",
	"---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-02T09:00:00.5Z\" }\n---\n",
	"---\ntype: Metric\ngenerated: { by: [a], at: { b: c } }\nverified:\n  - not an event\n  - [nested]\n---\n",
	"---\n{type: Metric, verified: [], generated: {}}\n---\n",
	"---\ntype: [unclosed\n---\n",
	"---\ntype: Metric\nverified: []\nverified: []\ngenerated: {}\ngenerated: {}\n---\n",
	"\uFEFF---\ntype: Metric\n---\n",
}

var provenanceSeedActors = []string{"human:bob", "human:alice", "process:finance-nightly", "reference_agent/gemini-2.5-pro", `team:"fp&a"\emea`, "売上:担当"}

// 2026-09-02T09:00:00Z、2026-09-10T00:00:00Z、1970-01-01T00:00:00Z、9999-12-31T23:59:59Z、負の値。
var provenanceSeedTimes = []int64{1788339600, 1788998400, 0, 253402300799, -1}

func addProvenanceSeeds(f *testing.F) {
	f.Helper()
	for i, s := range provenanceSeeds {
		for j, by := range provenanceSeedActors {
			f.Add([]byte(s), by, provenanceSeedTimes[(i+j)%len(provenanceSeedTimes)])
		}
	}
}

// provenanceFuzzInput は、ファズの入力から飛ばすものを除いて、アクターと時刻を返す。
func provenanceFuzzInput(t *testing.T, src []byte, by string, sec int64) (okf.Actor, time.Time) {
	t.Helper()
	actor, err := okf.ParseActor(by)
	if err != nil || fuzzSkip(src, by, "") {
		t.Skip()
	}
	return actor, fuzzAt(sec)
}

// parseBeforeAndAfter は、成功した書き換えの入力と出力を frontmatter のマッピングとして読む。
// 本文が変わらないこと、入力がフロー形式のマッピングでないこと(D48)も確かめる。
func parseBeforeAndAfter(t *testing.T, src, out []byte) (before, after *yaml.Node) {
	t.Helper()
	fmBefore, restBefore, ok := splitFrontmatterBlock(src)
	if !ok {
		t.Fatalf("succeeded on an input without a frontmatter block: %q", src)
	}
	fmAfter, restAfter, ok := splitFrontmatterBlock(out)
	if !ok {
		t.Fatalf("output %q has no frontmatter block", out)
	}
	if !bytes.Equal(restBefore, restAfter) {
		t.Errorf("body changed: %q -> %q", restBefore, restAfter)
	}
	before, err := parseMapping(fmBefore)
	if err != nil {
		t.Fatalf("succeeded, but the input frontmatter is not one mapping (D48): %v\n%q", err, src)
	}
	after, err = parseMapping(fmAfter)
	if err != nil {
		t.Fatalf("output frontmatter %q is not one mapping: %v", fmAfter, err)
	}
	// alias のキー(*k: v)が verified や generated と同じキーかは決めないので、固定しない。
	for i := 0; i < len(before.Content); i += 2 {
		if before.Content[i].Kind == yaml.AliasNode {
			t.Skip("alias key")
		}
	}
	if before.Style&yaml.FlowStyle != 0 {
		t.Errorf("succeeded on a flow mapping (D48): %q", src)
	}
	return before, after
}

// onlyKeyChanged は、トップレベルで変わったのが key の値だけ(key がなければ、最後に足した 1 つの組だけ)で
// あることを確かめ、書き換える前の値(なければ nil)と後の値を返す。
func onlyKeyChanged(t *testing.T, before, after *yaml.Node, key string, out []byte) (old, cur *yaml.Node) {
	t.Helper()
	idx := keyIndexes(before, key)
	if len(idx) > 1 {
		t.Fatalf("succeeded with the key %q written %d times (D48)", key, len(idx))
	}
	at, wantLen := len(before.Content), len(before.Content)+2
	if len(idx) == 1 {
		at, wantLen = idx[0], len(before.Content)
	}
	if len(after.Content) != wantLen {
		t.Fatalf("output has %d keys, want %d:\n%s", len(after.Content)/2, wantLen/2, out)
	}
	for i := 0; i < len(before.Content); i += 2 {
		if !sameNode(before.Content[i], after.Content[i]) {
			t.Errorf("top-level key %q changed:\n%s", before.Content[i].Value, out)
		}
		if i != at && !sameNode(before.Content[i+1], after.Content[i+1]) {
			t.Errorf("the value of the top-level key %q changed:\n%s", before.Content[i].Value, out)
		}
	}
	if k, ok := stringValue(after.Content[at]); !ok || k != key {
		t.Fatalf("output key = %q (string %t), want %q", after.Content[at].Value, ok, key)
	}
	if len(idx) == 1 {
		old = before.Content[at+1]
		if old.Kind == yaml.AliasNode || old.Anchor != "" {
			t.Errorf("succeeded on a value of %q with an anchor or an alias:\n%s", key, out)
		}
	}
	return old, after.Content[at+1]
}

func assertProvenanceError(t *testing.T, out []byte, err error) {
	t.Helper()
	if !errors.Is(err, okf.ErrNoFrontmatter) && !errors.Is(err, okf.ErrNotEditable) &&
		!errors.Is(err, okf.ErrInvalidValue) && !errors.Is(err, okf.ErrBeforeGenerated) {
		t.Fatalf("error %v is none of ErrNoFrontmatter, ErrNotEditable, ErrInvalidValue, ErrBeforeGenerated", err)
	}
	if out != nil {
		t.Fatalf("returned %q with the error %v", out, err)
	}
}

// FuzzVerify は Verify の不変条件を確かめる。断るときは番兵の error だけを返す。成功したら、出力の
// frontmatter が 1 つのマッピングとして読め、verified が by と at だけのフロー形式のマッピングで、
// ほかのトップレベルのキーと値と並びも本文も変わらず、2 回かけても同じ(D64)。
// generated.at より前の時刻では成功しない(D65)。
func FuzzVerify(f *testing.F) {
	addProvenanceSeeds(f)

	f.Fuzz(func(t *testing.T, src []byte, by string, sec int64) {
		actor, at := provenanceFuzzInput(t, src, by, sec)
		atText := at.Format(writtenLayout)

		in := slices.Clone(src)
		out, err := okf.Verify(in, actor, at)
		if !bytes.Equal(in, src) {
			t.Fatalf("Verify changed its input")
		}
		if err != nil {
			assertProvenanceError(t, out, err)
			return
		}

		before, after := parseBeforeAndAfter(t, src, out)
		// 同じ事象がすでにあれば何もしない。そのときに generated.at との前後を見るかは決めない。
		if bytes.Equal(out, src) {
			if !hasEvent(before, by, atText) {
				t.Errorf("Verify returned the input unchanged, but it holds no event by %q at %s:\n%q", by, atText, src)
			}
			return
		}
		if g, ok := generatedAtOf(before); ok && at.Before(g) {
			t.Errorf("Verify succeeded with %s, before generated.at %s (D65):\n%q", atText, g.Format(time.RFC3339Nano), src)
		}

		_, event := onlyKeyChanged(t, before, after, "verified", out)
		if event.Kind != yaml.MappingNode || event.Style&yaml.FlowStyle == 0 || len(event.Content) != 4 || !isEvent(event, by, atText) {
			t.Errorf("verified is not the flow mapping { by: %q, at: %q }:\n%s", by, atText, out)
		}

		again, err := okf.Verify(out, actor, at)
		if err != nil || !bytes.Equal(again, out) {
			t.Errorf("Verify a second time = %q, %v; want the first output %q", again, err, out)
		}
	})
}

// withoutByAndAt は、マッピング m の組のうち、キーが by でも at でもないものを返す。
func withoutByAndAt(m *yaml.Node) []*yaml.Node {
	var rest []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k, ok := stringValue(m.Content[i]); ok && (k == "by" || k == "at") {
			continue
		}
		rest = append(rest, m.Content[i], m.Content[i+1])
	}
	return rest
}

// FuzzRevise は Revise の不変条件を確かめる。断るときは番兵の error だけを返す。成功したら、出力の
// frontmatter が 1 つのマッピングとして読め、generated がマッピングで、by と at が渡した値で、
// generated のほかのキーも、ほかのトップレベルのキーと値と並び(verified を含む。D67)も本文も変わらず、
// 2 回かけても同じ。今の generated.at より前の時刻では成功しない(D66)。
func FuzzRevise(f *testing.F) {
	addProvenanceSeeds(f)

	f.Fuzz(func(t *testing.T, src []byte, by string, sec int64) {
		actor, at := provenanceFuzzInput(t, src, by, sec)
		atText := at.Format(writtenLayout)

		in := slices.Clone(src)
		out, err := okf.Revise(in, actor, at)
		if !bytes.Equal(in, src) {
			t.Fatalf("Revise changed its input")
		}
		if err != nil {
			assertProvenanceError(t, out, err)
			return
		}

		before, after := parseBeforeAndAfter(t, src, out)
		if g, ok := generatedAtOf(before); ok && at.Before(g) {
			t.Errorf("Revise succeeded with %s, before generated.at %s (D66):\n%q", atText, g.Format(time.RFC3339Nano), src)
		}

		old, gen := onlyKeyChanged(t, before, after, "generated", out)
		if gen.Kind != yaml.MappingNode {
			t.Fatalf("generated is not a mapping:\n%s", out)
		}
		if got, ok := uniqueString(gen, "by"); !ok || got != by {
			t.Errorf("generated.by = %q (one string %t), want %q:\n%s", got, ok, by, out)
		}
		if got, ok := uniqueString(gen, "at"); !ok || got != atText {
			t.Errorf("generated.at = %q (one string %t), want %q:\n%s", got, ok, atText, out)
		}

		switch {
		case old == nil:
		case old.Kind == yaml.MappingNode:
			// ほかのキーは残す。
			rest, want := withoutByAndAt(gen), withoutByAndAt(old)
			if len(rest) != len(want) {
				t.Fatalf("generated holds %d other keys, want %d:\n%s", len(rest)/2, len(want)/2, out)
			}
			for i := range want {
				if !sameNode(want[i], rest[i]) {
					t.Errorf("another key of generated, or its value, changed:\n%s", out)
				}
			}
			// 今の値が同じ文字列なら、その値は書き直さない(D47 と同じ)。
			for key, value := range map[string]string{"by": by, "at": atText} {
				was, _ := uniqueValue(old, key)
				now, _ := uniqueValue(gen, key)
				if s, ok := uniqueString(old, key); ok && s == value && now != nil && !sameNode(was, now) {
					t.Errorf("Revise rewrote generated.%s, which already is %q:\n%s", key, value, out)
				}
			}
		case old.Kind == yaml.SequenceNode && len(old.Content) > 0:
			t.Errorf("Revise succeeded on a list:\n%q", src)
		default:
			if s, ok := stringValue(old); ok && s != "" {
				t.Errorf("Revise succeeded on the scalar %q:\n%q", s, src)
			}
		}

		again, err := okf.Revise(out, actor, at)
		if err != nil || !bytes.Equal(again, out) {
			t.Errorf("Revise a second time = %q, %v; want the first output %q", again, err, out)
		}
	})
}
