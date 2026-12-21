package okf_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// Verify の決定 D64、D65。verified は常に 1 つの事象で、1 行のマッピングで書く。今の値がどの形でも
// その 1 行に置き換える。期待の出力は「置き換える値のほかは、コメントも空行も改行もそのまま」から
// 手で導いた(値の範囲は okf set と同じ。D49)。

// verifyAt は書く事象の時刻。verifyLine は okf が書く verified の行。
var verifyAt = time.Date(2026, 9, 2, 9, 0, 0, 0, time.UTC)

const (
	verifyBy    = okf.Actor("human:bob")
	verifyEvent = `{ by: "human:bob", at: "2026-09-02T09:00:00Z" }`
	verifyLine  = "verified: " + verifyEvent
	// generatedLine は verifyAt より前の generated。
	generatedLine = `generated: { by: "human:alice", at: "2026-09-01T00:00:00Z" }`
)

// provenanceCase は Verify と Revise の成功のケース。want は期待の出力のバイト列。
type provenanceCase struct {
	name, src, want string
}

// verified がない: 閉じの --- の直前(... の行があればその直前)に 1 行足す。
// 字下げはトップレベルのキーに合わせ、改行はファイルの改行。
var verifyAbsentCases = []provenanceCase{
	{
		name: "the example of the design",
		src:  "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Revenue\"\n---\n",
		want: "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Revenue\"\n" + verifyLine + "\n---\n",
	},
	{
		name: "with a body that holds a --- line",
		src:  "---\ntype: Metric\n" + generatedLine + "\n---\n" + setBody,
		want: "---\ntype: Metric\n" + generatedLine + "\n" + verifyLine + "\n---\n" + setBody,
	},
	{
		// §5.3: generated がなければ、どの事象も current。比べる時刻がないので書く。
		name: "no generated",
		src:  "---\ntype: Metric\ntitle: Revenue\n---\n",
		want: "---\ntype: Metric\ntitle: Revenue\n" + verifyLine + "\n---\n",
	},
	{
		// 欠落の形(decisions.md の前書き)の generated は「キーがない」と同じ。
		name: "generated in a missing form",
		src:  "---\ntype: Metric\ngenerated: []\n---\n",
		want: "---\ntype: Metric\ngenerated: []\n" + verifyLine + "\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\n" + generatedLine + "\r\n---\r\n\r\n# Body\r\n",
		want: "---\r\ntype: Metric\r\n" + generatedLine + "\r\n" + verifyLine + "\r\n---\r\n\r\n# Body\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  title: T\n---\n",
		want: "---\n  type: Metric\n  title: T\n  " + verifyLine + "\n---\n",
	},
	{
		name: "document end marker",
		src:  "---\ntype: Metric\n...\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n...\n---\n",
	},
	{
		// §5.3 は「equal to or later」。generated.at と同じ時刻の事象は current。
		name: "at the same time as generated.at",
		src:  "---\ntype: Metric\ngenerated: { by: \"agent/1\", at: \"2026-09-02T09:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\ngenerated: { by: \"agent/1\", at: \"2026-09-02T09:00:00Z\" }\n" + verifyLine + "\n---\n",
	},
	{
		// 日付だけの generated.at は UTC の 0 時(§5)。
		name: "generated.at is a date",
		src:  "---\ntype: Metric\ngenerated: { by: agent/1, at: 2026-09-02 }\n---\n",
		want: "---\ntype: Metric\ngenerated: { by: agent/1, at: 2026-09-02 }\n" + verifyLine + "\n---\n",
	},
	{
		name: "generated is a block mapping with an offset",
		src:  "---\ntype: Metric\ngenerated:\n  by: agent/1\n  at: \"2026-09-02T18:00:00+09:00\"\n---\n",
		want: "---\ntype: Metric\ngenerated:\n  by: agent/1\n  at: \"2026-09-02T18:00:00+09:00\"\n" + verifyLine + "\n---\n",
	},
}

// 1 つのマッピング: 値をその 1 行に置き換える。行末のコメントは残す(D49)。
var verifyMappingCases = []provenanceCase{
	{
		name: "the example of the spec",
		src:  "---\ntype: Metric\n" + generatedLine + "\nverified: { by: \"human:ahormati\", at: \"2026-09-01T09:00:00Z\" }\nstale_after: \"2026-12-31T00:00:00Z\"\n---\n" + setBody,
		want: "---\ntype: Metric\n" + generatedLine + "\n" + verifyLine + "\nstale_after: \"2026-12-31T00:00:00Z\"\n---\n" + setBody,
	},
	{
		name: "plain scalars and odd spacing",
		src:  "---\ntype: Metric\nverified: {by: human:a,   at: 2026-06-25}\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n---\n",
	},
	{
		name: "comment after the mapping",
		src:  "---\ntype: Metric\nverified: { by: \"human:a\", at: \"2026-08-01\" }   # weekly review\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "   # weekly review\ntitle: T\n---\n",
	},
	{
		// 同じ by でも時刻が違えば置き換える。
		name: "same actor at another time",
		src:  "---\ntype: Metric\nverified: { by: \"human:bob\", at: \"2026-08-01T00:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n---\n",
	},
	{
		// 同じ時刻でも by が違えば置き換える。人でないアクターの事象も、人の事象も、同じく置き換える。
		name: "another actor at the same time",
		src:  "---\ntype: Metric\nverified: { by: \"process:nightly\", at: \"2026-09-02T09:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n---\n",
	},
	{
		// 今の事象が generated.at より前(current でない)でも、同じく置き換える。
		name: "an event from before the last change",
		src:  "---\ntype: Metric\n" + generatedLine + "\nverified: { by: \"human:ahormati\", at: \"2026-06-25T09:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\n" + generatedLine + "\n" + verifyLine + "\n---\n",
	},
	{
		name: "block mapping",
		src:  "---\ntype: Metric\nverified:\n  by: \"human:a\"\n  at: \"2026-08-01T00:00:00Z\"\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\ntitle: T\n---\n",
	},
	{
		name: "quoted key",
		src:  "---\ntype: Metric\n\"verified\": { by: \"human:a\", at: \"2026-08-01\" }\n---\n",
		want: "---\ntype: Metric\n\"verified\": " + verifyEvent + "\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\nverified: { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\r\ntitle: T\r\n---\r\n",
		want: "---\r\ntype: Metric\r\n" + verifyLine + "\r\ntitle: T\r\n---\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  verified: { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n  title: T\n---\n",
		want: "---\n  type: Metric\n  " + verifyLine + "\n  title: T\n---\n",
	},
}

// リスト: 事象がいくつあっても、値の全体をその 1 行に置き換える。前の事象は残さない(D64)。
// 複数行の値は次のトップレベルのキーの手前まで。その間の、キーの列にあるコメントの行と空行は残す(D49)。
var verifyListCases = []provenanceCase{
	{
		name: "one event, last key",
		src:  "---\ntype: Metric\n" + generatedLine + "\nverified:\n  - { by: \"human:ahormati\", at: \"2026-09-01T09:00:00Z\" }\n---\n" + setBody,
		want: "---\ntype: Metric\n" + generatedLine + "\n" + verifyLine + "\n---\n" + setBody,
	},
	{
		name: "two events, followed by other keys",
		src: "---\ntype: Metric\nverified:\n  - { by: \"human:ahormati\", at: \"2026-06-10T09:00:00Z\" }\n" +
			"  - { by: \"process:finance-nightly\", at: \"2026-06-26T02:00:00Z\" }\nstale_after: \"2026-12-31\"\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\nstale_after: \"2026-12-31\"\ntitle: T\n---\n",
	},
	{
		// 同じ事象を含んでいても、事象が 2 つあれば 1 つに置き換える。
		name: "two events, one of them the same",
		src: "---\ntype: Metric\nverified:\n  - { by: \"human:ahormati\", at: \"2026-06-10T09:00:00Z\" }\n" +
			"  - " + verifyEvent + "\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n---\n",
	},
	{
		name: "items at the column of the key",
		src:  "---\ntype: Metric\nverified:\n- { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n- { by: \"human:c\", at: \"2026-08-02T00:00:00Z\" }\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\ntitle: T\n---\n",
	},
	{
		name: "events written as block mappings",
		src:  "---\ntype: Metric\nverified:\n  - by: \"human:ahormati\"\n    at: \"2026-06-25T09:00:00Z\"\n  - by: process:n\n    at: 2026-06-26\nstale_after: \"2026-12-31\"\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\nstale_after: \"2026-12-31\"\n---\n",
	},
	{
		// 事象の行のコメントは値と一緒に消える。値の後ろの空行と、キーの列にあるコメントの行は残る。
		name: "comment on an event, then a blank line and a comment",
		src:  "---\ntype: Metric\nverified:\n  - { by: \"process:nightly\", at: \"2026-06-26T02:00:00Z\" } # nightly\n\n# about the title\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n\n# about the title\ntitle: T\n---\n",
	},
	{
		name: "flow list",
		src:  "---\ntype: Metric\nverified: [ { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" } ]\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\ntitle: T\n---\n",
	},
	{
		name: "flow list with two events and a comment",
		src:  "---\ntype: Metric\nverified: [{ by: \"human:a\", at: \"2026-08-01\" }, { by: \"process:n\", at: \"2026-08-02\" }] # checks\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + " # checks\n---\n",
	},
	{
		name: "CRLF",
		src:  "---\r\ntype: Metric\r\nverified:\r\n  - { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\r\n  - { by: \"human:c\", at: \"2026-08-02T00:00:00Z\" }\r\ntitle: T\r\n---\r\n",
		want: "---\r\ntype: Metric\r\n" + verifyLine + "\r\ntitle: T\r\n---\r\n",
	},
	{
		name: "indented mapping",
		src:  "---\n  type: Metric\n  verified:\n    - { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n  title: T\n---\n",
		want: "---\n  type: Metric\n  " + verifyLine + "\n  title: T\n---\n",
	},
	{
		name: "quoted key",
		src:  "---\ntype: Metric\n\"verified\":\n  - { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n---\n",
		want: "---\ntype: Metric\n\"verified\": " + verifyEvent + "\n---\n",
	},
}

// 欠落の形(null、~、[])の verified は事象を持たない。値をその 1 行に置き換える。
var verifyMissingFormCases = []provenanceCase{
	{
		name: "empty value",
		src:  "---\ntype: Metric\nverified:\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\ntitle: T\n---\n",
	},
	{
		name: "tilde",
		src:  "---\ntype: Metric\nverified: ~\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + "\n---\n",
	},
	{
		name: "empty list with a comment",
		src:  "---\ntype: Metric\nverified: [] # nobody yet\ntitle: T\n---\n",
		want: "---\ntype: Metric\n" + verifyLine + " # nobody yet\ntitle: T\n---\n",
	},
}

func verifySuccessCases() map[string][]provenanceCase {
	return map[string][]provenanceCase{
		"absent":       verifyAbsentCases,
		"mapping":      verifyMappingCases,
		"list":         verifyListCases,
		"missing form": verifyMissingFormCases,
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()
	for group, cases := range verifySuccessCases() {
		for _, tc := range cases {
			t.Run(group+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				src := []byte(tc.src)
				got, err := okf.Verify(slices.Clone(src), verifyBy, verifyAt)
				if err != nil {
					t.Fatalf("Verify: %v", err)
				}
				if string(got) != tc.want {
					t.Fatalf("Verify =\n%q\nwant\n%q", got, tc.want)
				}
				// 同じ by と at の事象が 1 つだけあるので、2 回目は何もしない。
				again, err := okf.Verify(slices.Clone(got), verifyBy, verifyAt)
				if err != nil || !bytes.Equal(again, got) {
					t.Errorf("Verify a second time = %q, %v; want the first output", again, err)
				}
			})
		}
	}
}

// 時刻は秒までの UTC で書く(D52 と同じ)。オフセットは UTC に直し、秒の小数は切り捨てる。
func TestVerifyWritesSecondsInUTC(t *testing.T) {
	t.Parallel()
	const src = "---\ntype: Metric\n" + generatedLine + "\n---\n"
	const want = "---\ntype: Metric\n" + generatedLine + "\n" + verifyLine + "\n---\n"
	jst := time.FixedZone("JST", 9*60*60)
	for name, at := range map[string]time.Time{
		"offset":              time.Date(2026, 9, 2, 18, 0, 0, 0, jst),
		"fraction":            time.Date(2026, 9, 2, 9, 0, 0, 999_999_999, time.UTC),
		"offset and fraction": time.Date(2026, 9, 2, 18, 0, 0, 500_000_000, jst),
	} {
		got, err := okf.Verify([]byte(src), verifyBy, at)
		if err != nil || string(got) != want {
			t.Errorf("%s: Verify = %q, %v; want %q", name, got, err, want)
		}
	}
}

// 今の事象がちょうど 1 つで、同じ by と at なら、断らずに何もしない。書き方は直さない。
// by と at は値の文字列で比べる(引用符の有無とキーの順は問わない)。
func TestVerifyUnchanged(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"single-line mapping": "---\ntype: Metric\n" + verifyLine + "\n---\n" + setBody,
		"plain scalars":       "---\ntype: Metric\nverified: { by: human:bob, at: 2026-09-02T09:00:00Z }\n---\n",
		"single quotes":       "---\ntype: Metric\nverified: { at: '2026-09-02T09:00:00Z', by: 'human:bob' }\n---\n",
		"block mapping":       "---\ntype: Metric\nverified:\n  by: human:bob\n  at: \"2026-09-02T09:00:00Z\"\n---\n",
		"list of one event":   "---\ntype: Metric\nverified:\n  - " + verifyEvent + "\n---\n",
		"flow list of one":    "---\ntype: Metric\nverified: [" + verifyEvent + "]\n---\n",
		"CRLF":                "---\r\ntype: Metric\r\n" + verifyLine + "\r\n---\r\n",
	} {
		got, err := okf.Verify([]byte(src), verifyBy, verifyAt)
		if err != nil || string(got) != src {
			t.Errorf("%s: Verify = %q, %v; want the input unchanged", name, got, err)
		}
	}
}

// provenanceRefusal は Verify と Revise が断るケース。want のどれかを包んだ error を返す。
type provenanceRefusal struct {
	name, src string
	want      []error
}

// assertRefused は、断った結果(出力なし、want のどれかを包んだ error)を確かめる。
func assertRefused(t *testing.T, got []byte, err error, want []error) {
	t.Helper()
	if err == nil {
		t.Errorf("succeeded with %q; want an error", got)
		return
	}
	if !slices.ContainsFunc(want, func(w error) bool { return errors.Is(err, w) }) {
		t.Errorf("error %v; want one of %v", err, want)
	}
	if got != nil {
		t.Errorf("returned %q with the error; want nil", got)
	}
}

var (
	notEditable     = []error{okf.ErrNotEditable}
	noFrontmatter   = []error{okf.ErrNoFrontmatter}
	beforeGenerated = []error{okf.ErrBeforeGenerated}
	// generated.at を解釈できないとき。設計は番兵を決めていないので、どちらでもよい。
	unreadableGenerated = []error{okf.ErrInvalidValue, okf.ErrNotEditable}
)

var verifyRefusals = []provenanceRefusal{
	// 値にアンカーがある、alias である(D64。okf set と同じ。D48)。
	{"anchor on the list", "---\ntype: Metric\nverified: &v\n  - { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n---\n", notEditable},
	{"anchor on the mapping", "---\ntype: Metric\nverified: &v { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n---\n", notEditable},
	{"alias", "---\ntype: Metric\nx-checks: &v\n  - { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\nverified: *v\n---\n", notEditable},
	// frontmatter そのものが書き換えられない形(okf set と同じ。D48)。
	{"flow mapping frontmatter", "---\n{type: Metric, title: T}\n---\n", notEditable},
	{"invalid YAML", "---\ntype: [unclosed\n---\n", notEditable},
	{"not a mapping", "---\n- type\n---\n", notEditable},
	{"duplicate key", "---\ntype: Metric\ntitle: A\ntitle: B\n---\n", notEditable},
	{"duplicate verified", "---\ntype: Metric\nverified: []\nverified: []\n---\n", notEditable},
	{"no frontmatter", "# Title\n", noFrontmatter},
	{"empty input", "", noFrontmatter},
	{"no closing line", "---\ntype: Metric\n", noFrontmatter},
	{"byte order mark", "\uFEFF---\ntype: Metric\n---\n", noFrontmatter},
	// D65: 書く事象が有効にならない。
	{"before generated.at", "---\ntype: Metric\ngenerated: { by: \"human:alice\", at: \"2026-09-02T09:00:01Z\" }\n---\n", beforeGenerated},
	{"before generated.at, block mapping", "---\ntype: Metric\ngenerated:\n  by: agent/1\n  at: 2026-09-03\n---\n", beforeGenerated},
	{"before generated.at with an offset", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-02T19:00:00+09:00\" }\n---\n", beforeGenerated},
	{"before generated.at, with a list", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-03\" }\nverified:\n  - { by: \"human:a\", at: \"2026-09-04\" }\n---\n", beforeGenerated},
	{"before generated.at, with a mapping", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-03\" }\nverified: { by: \"human:a\", at: \"2026-09-04\" }\n---\n", beforeGenerated},
	// 書く値は秒までなので、秒の小数を持つ generated.at より前になる。
	{"before the fraction of generated.at", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-02T09:00:00.5Z\" }\n---\n", beforeGenerated},
	// generated が欠落の形でなく、at を解釈できない(D25 ではどの事象も current でない)。
	{"generated.at is not a timestamp", "---\ntype: Metric\ngenerated: { by: agent/1, at: soon }\n---\n", unreadableGenerated},
	{"generated.at has no offset", "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-01T00:00:00\" }\n---\n", unreadableGenerated},
	{"generated has no at", "---\ntype: Metric\ngenerated: { by: agent/1 }\n---\n", unreadableGenerated},
	{"generated is not a mapping", "---\ntype: Metric\ngenerated: agent/1\n---\n", unreadableGenerated},
}

func TestVerifyRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range verifyRefusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := []byte(tc.src)
			got, err := okf.Verify(in, verifyBy, verifyAt)
			assertRefused(t, got, err, tc.want)
			if string(in) != tc.src {
				t.Errorf("Verify changed its input")
			}
		})
	}
}

// 秒の小数を切り捨てた値が generated.at より前になるなら断る(D65。比べるのは書く値)。
func TestVerifyComparesTheWrittenTime(t *testing.T) {
	t.Parallel()
	const src = "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-02T09:00:00.5Z\" }\n---\n"
	at := time.Date(2026, 9, 2, 9, 0, 0, 900_000_000, time.UTC)
	got, err := okf.Verify([]byte(src), verifyBy, at)
	assertRefused(t, got, err, beforeGenerated)

	// 次の秒なら有効。
	got, err = okf.Verify([]byte(src), verifyBy, at.Add(time.Second))
	want := "---\ntype: Metric\ngenerated: { by: agent/1, at: \"2026-09-02T09:00:00.5Z\" }\nverified: { by: \"human:bob\", at: \"2026-09-02T09:00:01Z\" }\n---\n"
	if err != nil || string(got) != want {
		t.Errorf("Verify = %q, %v; want %q", got, err, want)
	}
}

// by は二重引用符のスカラーで書く(D47 と同じエスケープ)。
func TestVerifyQuotesTheActor(t *testing.T) {
	t.Parallel()
	const src = "---\ntype: Metric\n---\n"
	got, err := okf.Verify([]byte(src), okf.Actor(`team:"fp&a"\emea`), verifyAt)
	want := "---\ntype: Metric\nverified: { by: \"team:\\\"fp&a\\\"\\\\emea\", at: \"2026-09-02T09:00:00Z\" }\n---\n"
	if err != nil || string(got) != want {
		t.Errorf("Verify = %q, %v; want %q", got, err, want)
	}
}
