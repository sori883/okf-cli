package okf_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// Revise の決定 D66、D67 と、v0.2 の設計の「今の generated の形ごとの書き方」。期待の出力は
// 「by と at の値のバイトだけを置き換える。ほかのキーは残す。どちらかのキーがなければ足す」から手で導いた。

// reviseAt は書く時刻。reviseBy と合わせて、okf が書く値は reviseByText と reviseAtText。
var reviseAt = time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)

const (
	reviseBy      = okf.Actor("human:alice")
	reviseByText  = `"human:alice"`
	reviseAtText  = `"2026-09-10T00:00:00Z"`
	revisedLine   = "generated: { by: " + reviseByText + ", at: " + reviseAtText + " }"
	exampleBefore = `generated: { by: reference_agent/gemini-2.5-pro, at: "2026-06-20T22:53:05Z" }`
	// keptVerified は Revise が触らない verified の行(D67)。reviseAt より前なので、書いた後は current でない。
	keptVerified = "verified: { by: \"human:bob\", at: \"2026-09-02T09:00:00Z\" }\n"
)

// generated がない: okf new --by と同じ形の行を、閉じの --- の直前(... の行があればその直前)に足す。
var reviseAbsentCases = []provenanceCase{
	{
		name: "no generated",
		src:  "---\ntype: Metric\ntitle: Revenue\n---\n" + setBody,
		want: "---\ntype: Metric\ntitle: Revenue\n" + revisedLine + "\n---\n" + setBody,
	},
	{
		// D67: verified は消さない。
		name: "verified without generated",
		src:  "---\ntype: Metric\n" + keptVerified + "---\n",
		want: "---\ntype: Metric\n" + keptVerified + revisedLine + "\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\n---\r\n\r\n# Body\r\n",
		want: "---\r\ntype: Metric\r\n" + revisedLine + "\r\n---\r\n\r\n# Body\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  title: T\n---\n",
		want: "---\n  type: Metric\n  title: T\n  " + revisedLine + "\n---\n",
	},
	{
		name: "document end marker",
		src:  "---\ntype: Metric\n...\n---\n",
		want: "---\ntype: Metric\n" + revisedLine + "\n...\n---\n",
	},
}

// 1 行のマッピング: by と at の値のバイトだけを置き換える。書く値は二重引用符のスカラー(D47 と同じ)。
var reviseFlowCases = []provenanceCase{
	{
		// D67: verified の行はバイトのまま残る。
		name: "the example of the design",
		src:  "---\ntype: \"Metric\"\ngenerated: { by: \"human:carol\", at: \"2026-09-01T00:00:00Z\" }\ntitle: \"Revenue\"\n" + keptVerified + "---\n" + setBody,
		want: "---\ntype: \"Metric\"\n" + revisedLine + "\ntitle: \"Revenue\"\n" + keptVerified + "---\n" + setBody,
	},
	{
		name: "plain scalars",
		src:  "---\ntype: Metric\n" + exampleBefore + "\nverified: { by: \"human:ahormati\", at: \"2026-06-25T09:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\n" + revisedLine + "\nverified: { by: \"human:ahormati\", at: \"2026-06-25T09:00:00Z\" }\n---\n",
	},
	{
		name: "spacing and order are kept",
		src:  "---\ntype: Metric\ngenerated: {at: 2026-06-20,   by: agent/1}\n---\n",
		want: "---\ntype: Metric\ngenerated: {at: " + reviseAtText + ",   by: " + reviseByText + "}\n---\n",
	},
	{
		name: "other keys are kept",
		src:  "---\ntype: Metric\ngenerated: { by: agent/1, x-run: 42, at: \"2026-06-20T00:00:00Z\", x-note: \"first draft\" }\n---\n",
		want: "---\ntype: Metric\ngenerated: { by: " + reviseByText + ", x-run: 42, at: " + reviseAtText + ", x-note: \"first draft\" }\n---\n",
	},
	{
		name: "comment after the mapping",
		src:  "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-06-20T00:00:00Z\" } # written by the nightly job\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + revisedLine + " # written by the nightly job\ntitle: T\n---\n",
	},
	{
		name: "single-quoted values",
		src:  "---\ntype: Metric\ngenerated: { by: 'agent/1', at: '2026-06-20T00:00:00Z' }\n---\n",
		want: "---\ntype: Metric\n" + revisedLine + "\n---\n",
	},
	{
		name: "quoted keys",
		src:  "---\ntype: Metric\n\"generated\": { \"by\": agent/1, 'at': \"2026-06-20T00:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\n\"generated\": { \"by\": " + reviseByText + ", 'at': " + reviseAtText + " }\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\n" + exampleBefore + "\r\ntitle: T\r\n---\r\n",
		want: "---\r\ntype: Metric\r\n" + revisedLine + "\r\ntitle: T\r\n---\r\n",
	},
	{
		// 今の値が同じ文字列なら、その値のバイトは変えない(D47 と同じ)。
		name: "same actor, later time",
		src:  "---\ntype: Metric\ngenerated: { by: human:alice, at: \"2026-09-01T00:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\ngenerated: { by: human:alice, at: " + reviseAtText + " }\n---\n",
	},
	{
		// 同じ時刻は「より前」ではない(D66)。by だけが変わる。
		name: "another actor, same time",
		src:  "---\ntype: Metric\ngenerated: { by: agent/1, at: 2026-09-10T00:00:00Z }\n---\n",
		want: "---\ntype: Metric\ngenerated: { by: " + reviseByText + ", at: 2026-09-10T00:00:00Z }\n---\n",
	},
	{
		// どちらかのキーがなければ足す。最後の値の直後に ", " を置いて足す。
		name: "no at",
		src:  "---\ntype: Metric\ngenerated: { by: \"agent/1\" }\n---\n",
		want: "---\ntype: Metric\n" + revisedLine + "\n---\n",
	},
	{
		name: "no at, no spaces inside the braces",
		src:  "---\ntype: Metric\ngenerated: {by: agent/1}\n---\n",
		want: "---\ntype: Metric\ngenerated: {by: " + reviseByText + ", at: " + reviseAtText + "}\n---\n",
	},
	{
		name: "no by",
		src:  "---\ntype: Metric\ngenerated: { at: \"2026-06-20T00:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\ngenerated: { at: " + reviseAtText + ", by: " + reviseByText + " }\n---\n",
	},
}

// ブロックのマッピング: 値のバイトだけを置き換える。行末のコメントは残す(D49 と同じ)。
var reviseBlockCases = []provenanceCase{
	{
		name: "two keys",
		src:  "---\ntype: Metric\ngenerated:\n  by: reference_agent/gemini-2.5-pro\n  at: \"2026-06-20T22:53:05Z\"\ntitle: T\n---\n" + setBody,
		want: "---\ntype: Metric\ngenerated:\n  by: " + reviseByText + "\n  at: " + reviseAtText + "\ntitle: T\n---\n" + setBody,
	},
	{
		name: "comments and other keys",
		src:  "---\ntype: Metric\ngenerated:\n  at: 2026-06-20 # the last meaningful change\n  x-run: 42\n  by: agent/1   # the writer\n" + keptVerified + "---\n",
		want: "---\ntype: Metric\ngenerated:\n  at: " + reviseAtText + " # the last meaningful change\n  x-run: 42\n  by: " + reviseByText + "   # the writer\n" + keptVerified + "---\n",
	},
	{
		name: "last key",
		src:  "---\ntype: Metric\ngenerated:\n    by: agent/1\n    at: \"2026-06-20\"\n---\n",
		want: "---\ntype: Metric\ngenerated:\n    by: " + reviseByText + "\n    at: " + reviseAtText + "\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\ngenerated:\r\n  by: agent/1\r\n  at: \"2026-06-20\"\r\ntitle: T\r\n---\r\n",
		want: "---\r\ntype: Metric\r\ngenerated:\r\n  by: " + reviseByText + "\r\n  at: " + reviseAtText + "\r\ntitle: T\r\n---\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  generated:\n    by: agent/1\n    at: \"2026-06-20\"\n  title: T\n---\n",
		want: "---\n  type: Metric\n  generated:\n    by: " + reviseByText + "\n    at: " + reviseAtText + "\n  title: T\n---\n",
	},
	{
		// どちらかのキーがなければ、最後のキーの行の後ろに、同じ字下げで 1 行足す。
		name: "no at",
		src:  "---\ntype: Metric\ngenerated:\n  by: agent/1\ntitle: T\n---\n",
		want: "---\ntype: Metric\ngenerated:\n  by: " + reviseByText + "\n  at: " + reviseAtText + "\ntitle: T\n---\n",
	},
	{
		name: "no by",
		src:  "---\ntype: Metric\ngenerated:\n  at: \"2026-06-20\"\n  x-run: 42\n---\n",
		want: "---\ntype: Metric\ngenerated:\n  at: " + reviseAtText + "\n  x-run: 42\n  by: " + reviseByText + "\n---\n",
	},
}

func reviseSuccessCases() map[string][]provenanceCase {
	return map[string][]provenanceCase{
		"absent": reviseAbsentCases,
		"flow":   reviseFlowCases,
		"block":  reviseBlockCases,
	}
}

func TestRevise(t *testing.T) {
	t.Parallel()
	for group, cases := range reviseSuccessCases() {
		for _, tc := range cases {
			t.Run(group+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				src := []byte(tc.src)
				got, err := okf.Revise(slices.Clone(src), reviseBy, reviseAt)
				if err != nil {
					t.Fatalf("Revise: %v", err)
				}
				if string(got) != tc.want {
					t.Fatalf("Revise =\n%q\nwant\n%q", got, tc.want)
				}
				// 同じ by と at なので、2 回目は何もしない。
				again, err := okf.Revise(slices.Clone(got), reviseBy, reviseAt)
				if err != nil || !bytes.Equal(again, got) {
					t.Errorf("Revise a second time = %q, %v; want the first output", again, err)
				}
			})
		}
	}
}

// 時刻は秒までの UTC で書く(D52 と同じ)。
func TestReviseWritesSecondsInUTC(t *testing.T) {
	t.Parallel()
	const src = "---\ntype: Metric\n" + exampleBefore + "\n---\n"
	const want = "---\ntype: Metric\n" + revisedLine + "\n---\n"
	jst := time.FixedZone("JST", 9*60*60)
	for name, at := range map[string]time.Time{
		"offset":   time.Date(2026, 9, 10, 9, 0, 0, 0, jst),
		"fraction": time.Date(2026, 9, 10, 0, 0, 0, 999_999_999, time.UTC),
	} {
		got, err := okf.Revise([]byte(src), reviseBy, at)
		if err != nil || string(got) != want {
			t.Errorf("%s: Revise = %q, %v; want %q", name, got, err, want)
		}
	}
}

// 同じ by と at なら、断らずに何もしない。値の文字列で比べる(引用符の有無は問わない)。
func TestReviseUnchanged(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"flow":          "---\ntype: Metric\n" + revisedLine + "\n" + keptVerified + "---\n" + setBody,
		"plain scalars": "---\ntype: Metric\ngenerated: { by: human:alice, at: 2026-09-10T00:00:00Z }\n---\n",
		"block":         "---\ntype: Metric\ngenerated:\n  at: '2026-09-10T00:00:00Z'\n  by: 'human:alice'\n---\n",
		"CRLF":          "---\r\ntype: Metric\r\n" + revisedLine + "\r\n---\r\n",
	} {
		got, err := okf.Revise([]byte(src), reviseBy, reviseAt)
		if err != nil || string(got) != src {
			t.Errorf("%s: Revise = %q, %v; want the input unchanged", name, got, err)
		}
	}
}

var reviseRefusals = []provenanceRefusal{
	// 「ほかの形」: 複数行のフロー形式、アンカーや alias、マッピングでない値。
	{"multi-line flow mapping", "---\ntype: Metric\ngenerated: { by: agent/1,\n  at: \"2026-06-20\" }\n---\n", notEditable},
	{"anchor", "---\ntype: Metric\ngenerated: &g { by: agent/1, at: \"2026-06-20\" }\n---\n", notEditable},
	{"anchor on a block mapping", "---\ntype: Metric\ngenerated: &g\n  by: agent/1\n  at: \"2026-06-20\"\n---\n", notEditable},
	{"alias", "---\ntype: Metric\nx-made: &g { by: agent/1, at: \"2026-06-20\" }\ngenerated: *g\n---\n", notEditable},
	{"scalar", "---\ntype: Metric\ngenerated: agent/1\n---\n", notEditable},
	{"list", "---\ntype: Metric\ngenerated: [agent/1, \"2026-06-20\"]\n---\n", notEditable},
	{"block list", "---\ntype: Metric\ngenerated:\n  - { by: agent/1, at: \"2026-06-20\" }\n---\n", notEditable},
	// frontmatter そのものが書き換えられない形(okf set と同じ。D48)。
	{"flow mapping frontmatter", "---\n{type: Metric, title: T}\n---\n", notEditable},
	{"invalid YAML", "---\ntype: [unclosed\n---\n", notEditable},
	{"not a mapping", "---\n- type\n---\n", notEditable},
	{"duplicate key", "---\ntype: Metric\ntitle: A\ntitle: B\n---\n", notEditable},
	{"no frontmatter", "# Title\n", noFrontmatter},
	{"empty input", "", noFrontmatter},
	{"no closing line", "---\ntype: Metric\n", noFrontmatter},
	{"byte order mark", "\uFEFF---\ntype: Metric\n---\n", noFrontmatter},
	// D66: 時刻を戻さない。
	{"before generated.at", "---\ntype: Metric\ngenerated: { by: \"human:alice\", at: \"2026-09-10T00:00:01Z\" }\n---\n", beforeGenerated},
	{"before generated.at, another actor", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2027-01-01\" }\n" + keptVerified + "---\n", beforeGenerated},
	{"before generated.at, block mapping", "---\ntype: Metric\ngenerated:\n  by: agent/1\n  at: 2026-09-11\n---\n", beforeGenerated},
	{"before generated.at with an offset", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-10T10:00:00+09:00\" }\n---\n", beforeGenerated},
	// 書く値は秒までなので、秒の小数を持つ今の generated.at より前になる。
	{"before the fraction of generated.at", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-10T00:00:00.5Z\" }\n---\n", beforeGenerated},
}

func TestReviseRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range reviseRefusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := []byte(tc.src)
			got, err := okf.Revise(in, reviseBy, reviseAt)
			assertRefused(t, got, err, tc.want)
			if string(in) != tc.src {
				t.Errorf("Revise changed its input")
			}
		})
	}
}

// 秒の小数を切り捨てた値が今の generated.at より前になるなら断る(D66。比べるのは書く値)。
func TestReviseComparesTheWrittenTime(t *testing.T) {
	t.Parallel()
	const src = "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-10T00:00:00.5Z\" }\n---\n"
	at := time.Date(2026, 9, 10, 0, 0, 0, 900_000_000, time.UTC)
	got, err := okf.Revise([]byte(src), reviseBy, at)
	assertRefused(t, got, err, beforeGenerated)

	got, err = okf.Revise([]byte(src), reviseBy, at.Add(time.Second))
	want := "---\ntype: Metric\ngenerated: { by: " + reviseByText + ", at: \"2026-09-10T00:00:01Z\" }\n---\n"
	if err != nil || string(got) != want {
		t.Errorf("Revise = %q, %v; want %q", got, err, want)
	}
}

// by は二重引用符のスカラーで書く(D47 と同じエスケープ)。
func TestReviseQuotesTheActor(t *testing.T) {
	t.Parallel()
	const src = "---\ntype: Metric\n---\n"
	got, err := okf.Revise([]byte(src), okf.Actor(`team:"fp&a"\emea`), reviseAt)
	want := "---\ntype: Metric\ngenerated: { by: \"team:\\\"fp&a\\\"\\\\emea\", at: " + reviseAtText + " }\n---\n"
	if err != nil || string(got) != want {
		t.Errorf("Revise = %q, %v; want %q", got, err, want)
	}
}
