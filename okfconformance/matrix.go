package okfconformance

import (
	"time"
)

// このファイルは、行列の次元の一覧。行列(matrix_*.go)はこれを掛け合わせてケースを作る。
//
// 次元の値は「代表の 1 点」ではなく、規則ごとに仕様から読み取れる入力の同値類を並べる。
// 例えばタイムスタンプなら、§5 の 2 つの形式を、引用符(なし・単一・二重)、オフセット(Z・正・負・分つき)、
// 秒の小数の有無で分けた有効な類と、RFC 3339 の範囲外(24 時、分 60、オフセットの分 99 など)を含む不正な類。
// 相互作用しうる次元は掛け合わせる(combin.go)。
//
// 仕様書に列挙があるもの(タイムスタンプのキー、パスフィールド、リストのフィールド、アクターのフィールド、
// REQUIRED のキー、status の語彙、§11.2 規則 1 の欠落の形、拡張キーを置けるマッピング、§7 のスキーム、
// 予約ファイル名)は、自己検査(matrix_selfcheck_test.go)で仕様書の文から独立に期待集合を導いて比べる。
// スイートが選んだ同値類は、ケースの台帳(testdata/case-inventory.golden)で縮みを検出する。

// timestampKeys は §5 の「The timestamp keys are ...」の 6 つ。
var timestampKeys = []string{"generated.at", "verified[].at", "stale_after", "sources[].last_modified", "usage_window.from", "usage_window.to"}

// pathFields は §6.2 の「These fields contain a path or a URI: ...」の 6 つ。
var pathFields = []string{"resource", "sources[].resource", "computation", "executor.resource", "attester.resource", "superseded_by"}

// listFields は §11.2 規則 2 の「Where a field is a list (...)」の 4 つ。
var listFields = []string{"tags", "sources", "verified", "parameters"}

// actorFields は §7 の「Fields that record an identity (...)」の 3 つ。
var actorFields = []string{"generated.by", "verified[].by", "sources[].author"}

// requiredKeys は仕様が REQUIRED と書いたキーと、スイートでの扱い。
// spec は仕様書の該当の文(自己検査で、仕様書の REQUIRED の文のキー 1 つずつに、ここの行があることを確かめる)。
var requiredKeys = []struct {
	key    string
	spec   string
	tested bool
	reason string // tested が false の理由
}{
	{"type", "type: <Type name>                  # REQUIRED", true, ""},
	{"sources[].resource", "`resource`: REQUIRED in an entry.", true, ""},
	{"generated.by", "`generated.by`: REQUIRED in `generated`.", false,
		"`generated` は「エントリ」ではなく 1 つのマッピングで、§11.2 規則 3(エントリを無視する)が `generated` に及ぶかが書かれていない。無視するなら `generated` がないことになり事象がすべて current になり、無視しないなら `generated.at` で比べる。どちらとも読める"},
	{"verified[].by", "Both keys are REQUIRED in an event.", true, ""},
	{"verified[].at", "Both keys are REQUIRED in an event.", true, ""},
	{"parameters[].name", "`name` and `type` are REQUIRED in an entry.", true, ""},
	{"parameters[].type", "`name` and `type` are REQUIRED in an entry.", true, ""},
	{"runtime", "`runtime`: REQUIRED for this type.", true, ""},
}

// entryRequiredKeys は requiredKeys のうち、リストのエントリの REQUIRED のキー(§11.2 規則 3 の対象)。
func entryRequiredKeys() []string {
	var out []string
	for _, k := range requiredKeys {
		if k.tested && (k.key != "type" && k.key != "runtime") {
			out = append(out, k.key)
		}
	}
	return out
}

// absentShapes は §11.2 規則 1 の「null、空文字列、空リストは欠落と同じ」の 3 つ(null は 2 つの綴り)と、欠落そのもの。
var absentShapes = []struct{ name, yaml string }{
	{"absent", ""},
	{"null", "null"},
	{"tilde-null", "~"},
	{"empty-string", `""`},
	{"empty-list", "[]"},
}

// statusValues は §5.4 の status の値の同値類。class は現在の知識への絞り込み(層 B2)での扱い:
// "current"(含める)、"draft"(仕様が定めていないので、含めても除いてもよい)、"not-current"(除く)。
// raw は Concept.Status の期待。"" なら値の文字列表現は問わず、"stable" でないことだけを問う。
var statusValues = []struct{ name, yaml, class, raw string }{
	{"absent", "", "current", "stable"},
	{"null", "null", "current", "stable"},
	{"tilde-null", "~", "current", "stable"},
	{"empty-string", `""`, "current", "stable"},
	{"empty-list", "[]", "current", "stable"},
	{"stable", "stable", "current", "stable"},
	{"quoted-stable", `"stable"`, "current", "stable"},
	{"str-tag-stable", "!!str stable", "current", "stable"},
	{"draft", "draft", "draft", "draft"},
	{"deprecated", "deprecated", "not-current", "deprecated"},
	{"unknown-word", "experimental", "not-current", "experimental"},
	{"capitalized-stable", "Stable", "not-current", "Stable"},
	{"upper-case-stable", "STABLE", "not-current", "STABLE"},
	{"padded-stable", `" stable"`, "not-current", " stable"},
	{"list-of-stable", "[stable]", "not-current", ""},
	{"mapping-with-stable", "{ state: stable }", "not-current", ""},
	{"boolean", "true", "not-current", ""},
	{"integer", "1", "not-current", ""},
}

// tsForm は §5 のタイムスタンプの書き方 1 つ。
type tsForm struct {
	name  string
	yaml  string
	at    time.Time // valid のときの瞬間
	valid bool
}

// timestampForms は §5 のタイムスタンプの書き方の同値類。
// 有効: 2 つの形式(date-time と full-date)× 引用符(なし = YAML ネイティブ、単一、二重)×
// オフセット(Z、+00:00、正、負、分つきの正負)× 秒の小数の有無、閏日。
// 不正: §5 の「No other form is valid」と RFC 3339 の範囲(月の日数、時 00–23、分 00–59、
// オフセットの時 00–23・分 00–59、秒は必須、オフセットはコロンつき)。
var timestampForms = []tsForm{
	{"quoted-date-time", `"2026-06-30T14:00:00Z"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-zero-offset", `"2026-06-30T14:00:00+00:00"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-plus-offset", `"2026-06-30T23:00:00+09:00"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-minus-offset", `"2026-06-30T09:00:00-05:00"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-offset-minutes", `"2026-06-30T19:30:00+05:30"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-minus-offset-minutes", `"2026-06-30T10:30:00-03:30"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-fraction", `"2026-06-30T14:00:00.5Z"`, mustTime("2026-06-30T14:00:00.5Z"), true},
	{"quoted-date-time-fraction-offset", `"2026-06-30T23:00:00.5+09:00"`, mustTime("2026-06-30T14:00:00.5Z"), true},
	{"single-quoted-date-time", `'2026-06-30T14:00:00Z'`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date", `"2026-06-30"`, mustTime("2026-06-30T00:00:00Z"), true},
	{"single-quoted-date", `'2026-06-30'`, mustTime("2026-06-30T00:00:00Z"), true},
	{"quoted-leap-day", `"2028-02-29"`, mustTime("2028-02-29T00:00:00Z"), true},
	{"native-date", `2026-06-30`, mustTime("2026-06-30T00:00:00Z"), true},
	{"native-date-time", `2026-06-30T14:00:00Z`, mustTime("2026-06-30T14:00:00Z"), true},
	{"native-date-time-offset", `2026-06-30T23:00:00+09:00`, mustTime("2026-06-30T14:00:00Z"), true},
	{"native-date-time-minus-offset", `2026-06-30T09:00:00-05:00`, mustTime("2026-06-30T14:00:00Z"), true},
	{"native-date-time-offset-minutes", `2026-06-30T19:45:00+05:45`, mustTime("2026-06-30T14:00:00Z"), true},
	{"native-date-time-fraction", `2026-06-30T14:00:00.5Z`, mustTime("2026-06-30T14:00:00.5Z"), true},
	{"native-date-time-fraction-offset", `2026-06-30T23:00:00.5+09:00`, mustTime("2026-06-30T14:00:00.5Z"), true},
	{"quoted-no-offset", `"2026-06-30T14:00:00"`, time.Time{}, false},
	{"native-no-offset", `2026-06-30T14:00:00`, time.Time{}, false},
	{"impossible-date", `"2026-02-30"`, time.Time{}, false},
	{"non-leap-february-29", `"2026-02-29"`, time.Time{}, false},
	{"month-13", `"2026-13-01"`, time.Time{}, false},
	{"hour-24", `"2026-06-30T24:00:00Z"`, time.Time{}, false},
	{"native-hour-24", `2026-06-30T24:00:00Z`, time.Time{}, false},
	{"minute-60", `"2026-06-30T14:60:00Z"`, time.Time{}, false},
	{"no-seconds", `"2026-06-30T14:00Z"`, time.Time{}, false},
	{"empty-fraction", `"2026-06-30T14:00:00.Z"`, time.Time{}, false},
	{"offset-minute-99", `"2026-06-30T14:00:00+09:99"`, time.Time{}, false},
	{"offset-hour-24", `"2026-06-30T14:00:00+24:00"`, time.Time{}, false},
	{"offset-without-colon", `"2026-06-30T14:00:00+0900"`, time.Time{}, false},
	{"slashes", `"2026/06/30"`, time.Time{}, false},
	{"words", `"yesterday"`, time.Time{}, false},
	{"number", `20260630`, time.Time{}, false},
	{"bool", `true`, time.Time{}, false},
	{"list", `["2026-06-30"]`, time.Time{}, false},
	{"mapping", `{ at: "2026-06-30" }`, time.Time{}, false},
}

// actorIDs は `human:` の後ろに置く、不透明な id(§7: The `id` is an opaque string)。
var actorIDs = []struct{ name, id string }{
	{"simple", "ahormati"},
	{"email-and-slash", "org/user@example.com"},
	{"colons", "a:b:c"},
	{"utf-8", "山田"},
	{"symbols", "x.y-z_1+tag"},
	{"space", "Jane Doe"},
}

// nonHumanActors は human ではないアクター(§7)。
var nonHumanActors = []struct{ name, actor string }{
	{"team", "team:finance-fpa"},
	{"process", "process:finance-nightly"},
	{"producer-version", "reference_agent/gemini-2.5-pro"},
	{"unknown-scheme", "robot:builder-7"},
	{"human-prefixed-scheme", "human-reviewer:ahormati"},
	{"humans-scheme", "humans:ahormati"},
}

// atxLevels は CommonMark の ATX 見出しのレベル(§10.3: at any ATX heading level)。
var atxLevels = []int{1, 2, 3, 4, 5, 6}

// strForm は YAML で文字列を書く書き方 1 つ。render は値 v を、`key:` の直後に置く文字列にする。
// ind はブロックスカラーの中身の行に付ける字下げ。anchor が true なら、文書の先頭で
// `x-anchor: &v1 <v>` を定義しておく(alias の書き方)。
type strForm struct {
	name   string
	render func(v, ind string) string
	anchor bool
}

// stringForms は YAML 1.2 で同じ文字列になる書き方の同値類(§4: core schema のマッピング)。
var stringForms = []strForm{
	{"plain", func(v, _ string) string { return " " + v }, false},
	{"single-quoted", func(v, _ string) string { return " '" + v + "'" }, false},
	{"double-quoted", func(v, _ string) string { return ` "` + v + `"` }, false},
	{"double-quoted-escape", func(v, _ string) string { return ` "\u00` + hexByte(v[0]) + v[1:] + `"` }, false},
	{"literal-block", func(v, ind string) string { return " |-\n" + ind + v }, false},
	{"folded-block", func(v, ind string) string { return " >-\n" + ind + v }, false},
	{"str-tag", func(v, _ string) string { return " !!str " + v }, false},
	{"str-tag-quoted", func(v, _ string) string { return ` !!str "` + v + `"` }, false},
	{"verbatim-str-tag", func(v, _ string) string { return " !<tag:yaml.org,2002:str> " + v }, false},
	{"non-specific-tag", func(v, _ string) string { return " ! " + v }, false},
	{"anchored", func(v, _ string) string { return " &a1 " + v }, false},
	{"alias", func(_, _ string) string { return " *v1" }, true},
}

func hexByte(b byte) string {
	const h = "0123456789abcdef"
	return string([]byte{h[b>>4], h[b&15]})
}

// boolForms は parameters[].required(§10.2)に書く真偽値の書き方。want は読んだ値。
var boolForms = []struct {
	name, yaml string
	anchor     bool
	want       bool
}{
	{"true", "true", false, true},
	{"capitalized-true", "True", false, true},
	{"upper-case-true", "TRUE", false, true},
	{"bool-tag", "!!bool true", false, true},
	{"bool-tag-on-quoted", `!!bool "true"`, false, true},
	{"alias-of-true", "*b1", true, true},
	{"false", "false", false, false},
	{"capitalized-false", "False", false, false},
	{"upper-case-false", "FALSE", false, false},
}

// intForms は sources[].usage_count(§5.1)に書く整数の、YAML 1.2 core schema の書き方。
var intForms = []struct {
	name, yaml string
	anchor     bool
	want       int64
}{
	{"decimal", "5000", false, 5000},
	{"leading-zero-is-decimal", "014", false, 14},
	{"octal", "0o14", false, 12},
	{"hex", "0x1F", false, 31},
	{"plus-sign", "+7", false, 7},
	{"zero", "0", false, 0},
	{"int-tag", "!!int 5", false, 5},
	{"int-tag-on-quoted", `!!int "5"`, false, 5},
	{"alias", "*n1", true, 5},
}

// extKeyForms は拡張キーの名前の書き方(§4.1: 仕様が定義しないキー)。
// x- で始まる名前だけでなく、どんな未知のキーも拒否してはならない。
var extKeyForms = []struct{ name, key string }{
	{"x-prefixed", "x-acme-k"},
	{"not-x-prefixed", "owner"},
	{"utf-8", "説明"},
	{"quoted-with-space", `"x y"`},
	{"integer-key", "1"},
	{"boolean-key", "true"},
	{"complex-key", "? [a, b]"},
}

// pathNameClasses はパスの最後の区切りの名前の同値類(§6: URI 参照と percent-encoding)。
// file はバンドルの中の実際の名前、enc は URI 参照として書いた値。
var pathNameClasses = []struct{ name, file, enc string }{
	{"plain", "t.md", "t.md"},
	{"encoded-space", "t x.md", "t%20x.md"},
	{"encoded-hash", "t#x.md", "t%23x.md"},
	{"encoded-percent", "t%x.md", "t%25x.md"},
	{"encoded-percent-before-hex", "t%20x.md", "t%2520x.md"},
	{"literal-plus", "t+x.md", "t+x.md"},
	{"encoded-utf-8", "t概念.md", "t%E6%A6%82%E5%BF%B5.md"},
	{"encoded-unreserved", "t-x.md", "t%2Dx.md"},
}

// pathSuffixes は URI 参照のパスの後ろ(§6.1: #fragment を除いて解決する。クエリはパスの一部ではない)。
var pathSuffixes = []struct{ name, s string }{
	{"no-suffix", ""},
	{"fragment", "#section"},
	{"query", "?view=1"},
	{"query-and-fragment", "?view=1#section"},
}

// uriSchemeValues は §6 規則 1 の、URI スキームを持つ値(どのスキームでも絶対 URL)。
var uriSchemeValues = []struct{ name, ref string }{
	{"https", "https://example.com/x.md"},
	{"upper-case-scheme", "HTTPS://EXAMPLE.COM/x.md"},
	{"mailto", "mailto:owner@example.com"},
	{"urn", "urn:isbn:0451450523"},
	{"s3", "s3://bucket/key.md"},
	{"file", "file:///etc/passwd"},
	{"data", "data:,x.md"},
	{"custom-scheme-with-symbols", "x-acme+v1.2:t.md"},
}

// bundleVersions は §12.1 の版の宣言(行列のバンドルの index.md)。v0.2 互換のフォールバックは MAY なので、
// どの版でも、ファイルのディレクトリから解決できる値の結果は同じになる。
var bundleVersions = []struct{ name, index string }{
	{"okf-0.3", "---\nokf_version: \"0.3\"\n---\n\n# Index\n"},
	{"no-version", ""},
	{"okf-0.2", "---\nokf_version: \"0.2\"\n---\n\n# Index\n"},
}

// declaredVersions は §8.1 の okf_version に書く版。どれもバンドルの適合(§11.1)には関わらない。
var declaredVersions = []string{"0.3", "0.2", "0.1", "0.4", "1.0", "99.9"}
