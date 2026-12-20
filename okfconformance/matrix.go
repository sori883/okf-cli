package okfconformance

import (
	"time"
)

// このファイルは、仕様が列挙している次元の一覧。行列(matrix_*.go)はこれを掛け合わせてケースを作る。
// 手で選んだ 1 つの例ではなく、仕様が列挙するすべての値を試すことで、
// 「別の正しい要素が結果を決めてしまう」「1 つの位置・形・レベルしか試していない」見逃しを防ぐ。
//
// 一覧のうち仕様書に列挙があるもの(タイムスタンプのキー、パスフィールド、リストのフィールド、
// アクターのフィールド、REQUIRED のキー)は、自己検査で仕様書の文と一致することを確かめる。

// timestampKeys は §5 の「The timestamp keys are ...」の 6 つ。
var timestampKeys = []string{"generated.at", "verified[].at", "stale_after", "sources[].last_modified", "usage_window.from", "usage_window.to"}

// pathFields は §6.2 の「These fields contain a path or a URI: ...」の 6 つ。
var pathFields = []string{"resource", "sources[].resource", "computation", "executor.resource", "attester.resource", "superseded_by"}

// listFields は §11.2 規則 2 の「Where a field is a list (...)」の 4 つ。
var listFields = []string{"tags", "sources", "verified", "parameters"}

// actorFields は §7 の「Fields that record an identity (...)」の 3 つ。
var actorFields = []string{"generated.by", "verified[].by", "sources[].author"}

// requiredKeys は仕様が REQUIRED と書いたキーと、スイートでの扱い。
// spec は仕様書の該当の文(自己検査で仕様書にあることを確かめる)。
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

// absentShapes は §11.2 規則 1 の「null、空文字列、空リストは欠落と同じ」の 3 つと、欠落そのもの。
var absentShapes = []struct{ name, yaml string }{
	{"absent", ""},
	{"null", "null"},
	{"tilde-null", "~"},
	{"empty-string", `""`},
	{"empty-list", "[]"},
}

// tsForm は §5 のタイムスタンプの書き方 1 つ。
type tsForm struct {
	name  string
	yaml  string
	at    time.Time // valid のときの瞬間
	valid bool
}

// timestampForms は §5 の 2 つの形式(date-time と full-date)を、引用符付きと YAML ネイティブで書いたものと、
// どちらでもない不正な値。不正な値は §5 の「No other form is valid」による。
var timestampForms = []tsForm{
	{"quoted-date-time", `"2026-06-30T14:00:00Z"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-plus-offset", `"2026-06-30T23:00:00+09:00"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-minus-offset", `"2026-06-30T09:00:00-05:00"`, mustTime("2026-06-30T14:00:00Z"), true},
	{"quoted-date-time-fraction", `"2026-06-30T14:00:00.5Z"`, mustTime("2026-06-30T14:00:00.5Z"), true},
	{"quoted-date", `"2026-06-30"`, mustTime("2026-06-30T00:00:00Z"), true},
	{"single-quoted-date", `'2026-06-30'`, mustTime("2026-06-30T00:00:00Z"), true},
	{"native-date", `2026-06-30`, mustTime("2026-06-30T00:00:00Z"), true},
	{"native-date-time", `2026-06-30T14:00:00Z`, mustTime("2026-06-30T14:00:00Z"), true},
	{"native-date-time-offset", `2026-06-30T23:00:00+09:00`, mustTime("2026-06-30T14:00:00Z"), true},
	{"native-date-time-fraction", `2026-06-30T14:00:00.5Z`, mustTime("2026-06-30T14:00:00.5Z"), true},
	{"quoted-no-offset", `"2026-06-30T14:00:00"`, time.Time{}, false},
	{"native-no-offset", `2026-06-30T14:00:00`, time.Time{}, false},
	{"impossible-date", `"2026-02-30"`, time.Time{}, false},
	{"month-13", `"2026-13-01"`, time.Time{}, false},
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
