package okfconformance

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// このファイルは層 B の行列。matrix.go の次元を掛け合わせてケースを作る。
// どのセルも、1 つの規則だけで結果が決まるように作る(ほかの正しい要素が結果を決めない)。
// 「何もしない実装」と同じ結果になる期待だけのセルを作らないよう、受理と拒否で観測が変わる組にする。

// okf03Index は、行列のバンドルに置くバンドルルートの index.md。v0.2 互換のフォールバック(§12.1、MAY)が
// 効かないように okf_version 0.3 を宣言する。
const okf03Index = "---\nokf_version: \"0.3\"\n---\n\n# Index\n"

// mbundle は行列のセル 1 つのバンドル。index.md がなければ okf03Index を置く。
// index.md の値が "" なら、index.md を置かない。
func mbundle(files map[string]string) fixture {
	idx, ok := files["index.md"]
	switch {
	case !ok:
		files["index.md"] = okf03Index
	case idx == "":
		delete(files, "index.md")
	}
	return fixture{files: files}
}

// fmDoc は frontmatter の行と本文から .md の内容を作る。空の行は飛ばす。
func fmDoc(body string, lines ...string) string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, l := range lines {
		if l != "" {
			b.WriteString(l)
			b.WriteString("\n")
		}
	}
	b.WriteString("---\n")
	b.WriteString(body)
	return b.String()
}

// kv は `key: value` の行。value が "" なら欠落として "" を返す。
func kv(key, value string) string {
	if value == "" {
		return ""
	}
	return key + ": " + value
}

// q はタイムスタンプを引用符付きの date-time で書く。
func q(t time.Time) string { return strconv.Quote(t.UTC().Format(time.RFC3339Nano)) }

// mcase は行列のセルのケースを作る。
func mcase(matrix, id string, files map[string]string, expect ...expectation) consumerCase {
	return consumerCase{id: id, level: Must, matrix: matrix, fx: mbundle(files), expect: expect}
}

// slug はキーの名前をケースの名前に使える形にする。
func slug(s string) string {
	return strings.NewReplacer("[]", "", "_", "-").Replace(s)
}

// matrixCases は層 B の行列から作ったケース全部。
func matrixCases() []consumerCase {
	return concat(
		timestampCases(),
		trustCases(),
		pathFieldCases(),
		graphChannelCases(),
		sourceEntryCases(),
		windowCases(),
		valueShapeCases(),
		scalarFormCases(),
		extensionKeyCases(),
		requiredKeyCases(),
		actorCases(),
		freshnessCases(),
		markdownContextCases(),
		headingCases(),
		computationContentCases(),
		conceptIDCases(),
		yamlFormConsumerCases(),
	)
}

// skippedCells は、仕様が結果を定めていないので作らないセルと、その理由。README に載せる。
var skippedCells = []struct{ matrix, cell, reason string }{
	{"timestamp", "generated.at × 不正な値",
		"`generated.at` が解釈できないときに、事象を current とみなすかが書かれていない(§5.3 は generated がない場合と、at どうしを比べられる場合だけを定める)"},
	{"timestamp", "閏秒(秒が 60)、小文字の t・z、日付と時刻を空白で区切った値",
		"RFC 3339 自体が許容の余地を残している(閏秒は RFC 3339 の文法では正しいが、多くの実装が表せない。小文字と空白区切りは RFC 3339 の注記で許されうる)"},
	{"value-shape", "type × 空でないリスト・マッピング", "`type` は文字列と定義されているだけで、文字列でない値の扱いが書かれていない"},
	{"value-shape", "status × リスト・マッピング・真偽値・数の、Status の文字列表現", "§11.2 規則 4 は値を保つとするが、文字列でない値をどう文字列にするかは書かれていない(stable ではないことは §5.4 から決まるので検査する)"},
	{"value-shape", "sources[].usage_count × 引用符付きの数字・小数・負の数", "usage_count の型(整数)以外の値の扱いが書かれていない"},
	{"value-shape", "parameters[].required × 引用符付きの \"true\"", "真偽値でない required の扱いが書かれていない"},
	{"value-shape", "executor.receipt × 1 つのスカラー", "§11.2 規則 2 の対象(tags、sources、verified、parameters)に receipt が入っていない"},
	{"value-shape", "attester × 空のマッピング `{}`", "attester.resource は REQUIRED と書かれておらず、空の attester がある概念を attested と表示してよいかが決まらない"},
	{"trust", "generated があり generated.at がない・解釈できない", "§5.3 は generated がない場合と、at どうしを比べられる場合だけを定める"},
	{"required-key", "generated.by", "matrix.go の requiredKeys を参照"},
	{"actor", "human: × 空の id", "id が空の `human:` が human かが書かれていない"},
	{"actor", "スキームの大文字小文字(`HUMAN:`)", "アクターのスキームの大文字小文字の扱いが書かれていない"},
	{"trust", "generated がなく、verified[].at が不正", "§5.3 は generated がなければ事象を current とするが、§5 は不正な値を不正とする。どちらが優先かが書かれていない"},
	{"markdown-context", "`<...>` で囲んだ、空白を含む destination", "§6 は値の percent-encoding を求めるが、CommonMark の `<>` の destination に空白があるときのコンシューマの扱いは書かれていない"},
	{"resolve", "`//host/path`、`/../x`、`#frag` だけの値、`%2E%2E`、`%2F`", "ネットワークパス参照、ルートより上を指すルート相対、パスのない参照、エンコードした区切りの扱いが書かれていない"},
	{"path-field", "sources[].resource のスコープ記述子と区別のつかない値", "§6.2: スコープ記述子はパスではない。パスとして解決できない値がスコープ記述子かどうかは、値からは決まらない"},
	{"log-heading", "log.md の日付でない見出し・存在しない日付・同じ日付の見出しの並び", "どの見出しが日付見出しかを §9 は定義していない。スイートは「日付だとはっきりわかる形」の見出しだけを日付見出しとする"},
	{"frontmatter-document", "空の frontmatter(`---` の次がすぐ `---`、またはコメントだけ)", "空の YAML ドキュメントを空のマッピングと読むか null と読むかで実装が分かれ、§11.1 の「マッピングとして解釈できる」に当たるかが書かれていない"},
}

// --- タイムスタンプ(§5): 6 つのキー × 書き方の同値類 ---

const tsSubject = "subject"

func timestampCases() []consumerCase {
	var cases []consumerCase
	early := mustTime("2000-01-01T00:00:00Z")
	for _, key := range timestampKeys {
		for _, f := range timestampForms {
			base := "§5/timestamp/" + slug(key) + "/" + f.name
			valid := map[bool]string{true: "is-that-instant", false: "is-not-a-time"}[f.valid]
			switch key {
			case "generated.at":
				if !f.valid {
					continue // skippedCells
				}
				gen := "generated:\n  by: reference_agent/1.0\n  at: " + f.yaml
				cases = append(cases,
					mcase("timestamp", base+"/event-at-the-same-instant-is-current", map[string]string{
						tsSubject + ".md": fmDoc("", "type: Reference", gen, `verified: [{ by: "human:a", at: `+q(f.at)+` }]`),
					}, tierIs{tsSubject, HumanReviewed}),
					mcase("timestamp", base+"/event-1s-earlier-is-not-current", map[string]string{
						tsSubject + ".md": fmDoc("", "type: Reference", gen, `verified: [{ by: "human:a", at: `+q(f.at.Add(-time.Second))+` }]`),
					}, tierIs{tsSubject, Unverified}),
				)
			case "verified[].at":
				ev := "verified:\n  - by: \"human:a\"\n    at: " + f.yaml
				if f.valid {
					cases = append(cases,
						mcase("timestamp", base+"/equal-to-generated-at-is-current", map[string]string{
							tsSubject + ".md": fmDoc("", "type: Reference", "generated: { by: agent/1.0, at: "+q(f.at)+" }", ev),
						}, tierIs{tsSubject, HumanReviewed}),
						mcase("timestamp", base+"/1s-before-generated-at-is-not-current", map[string]string{
							tsSubject + ".md": fmDoc("", "type: Reference", "generated: { by: agent/1.0, at: "+q(f.at.Add(time.Second))+" }", ev),
						}, tierIs{tsSubject, Unverified}),
					)
				} else {
					cases = append(cases, mcase("timestamp", base+"/cannot-be-compared-with-generated-at-is-not-current", map[string]string{
						tsSubject + ".md": fmDoc("", "type: Reference", "generated: { by: agent/1.0, at: "+q(early)+" }", ev),
					}, tierIs{tsSubject, Unverified}))
				}
			case "stale_after":
				files := map[string]string{tsSubject + ".md": fmDoc("", "type: Reference", "stale_after: "+f.yaml)}
				if f.valid {
					c1 := mcase("timestamp", base+"/fresh-1s-before", files, freshIs{tsSubject, true})
					c1.now = f.at.Add(-time.Second)
					c2 := mcase("timestamp", base+"/stale-at-the-instant", files, freshIs{tsSubject, false})
					c2.now = f.at
					cases = append(cases, c1, c2)
				} else {
					c := mcase("timestamp", base+"/unparseable-is-not-fresh", files, freshIs{tsSubject, false})
					c.now = early
					cases = append(cases, c)
				}
			case "sources[].last_modified":
				cases = append(cases, mcase("timestamp", base+"/"+valid, map[string]string{
					tsSubject + ".md": fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n    last_modified: "+f.yaml),
				}, lastModifiedIs{tsSubject, f.at}))
			case "usage_window.from", "usage_window.to":
				bound := strings.TrimPrefix(key, "usage_window.")
				for _, loc := range []string{"top-level", "entry"} {
					from, to := f.yaml, `"2026-07-31T00:00:00Z"`
					if bound == "to" {
						from, to = `"2026-01-01T00:00:00Z"`, f.yaml
					}
					entry := "sources:\n  - resource: https://example.com/s\n    usage_count: 1"
					lines := []string{"type: Reference", entry, "usage_window:\n  from: " + from + "\n  to: " + to}
					if loc == "entry" {
						lines = []string{"type: Reference", entry + "\n    usage_window:\n      from: " + from + "\n      to: " + to}
					}
					cases = append(cases, mcase("timestamp", base+"/"+loc+"/"+valid, map[string]string{
						tsSubject + ".md": fmDoc("", lines...),
					}, windowBoundIs{tsSubject, bound, f.at, f.valid}))
				}
			}
		}
	}
	return cases
}

// --- 値の形(§11.2 規則 1、2、§5.4): フィールド × 値の形 ---

// acDoc は静的な契約がそろった Attested Computation。over のキーを差し替える(値 "" なら欠落)。
// 本文には Computation のセクションがある。
func acDoc(over map[string]string) string {
	keys := []string{"runtime", "parameters", "executor", "attester", "computation"}
	vals := map[string]string{
		"runtime":  "bigquery",
		"executor": "\n  resource: /run.md\n  receipt: [job_id, executed_sql]",
		"attester": "\n  resource: /check.py",
	}
	for k, v := range over {
		vals[k] = v
	}
	lines := []string{"type: Attested Computation"}
	for _, k := range keys {
		v := vals[k]
		switch {
		case v == "":
		case strings.HasPrefix(v, "\n"):
			lines = append(lines, k+":"+v)
		default:
			lines = append(lines, k+": "+v)
		}
	}
	return fmDoc("\n# Computation\n\n```sql\nSELECT 'inline'\n```\n", lines...)
}

var acAssets = map[string]string{"run.md": "# Run\n", "check.py": "# 資産\n", "lib/q.sql": "SELECT 'file'\n"}

func withAC(files map[string]string) map[string]string {
	for k, v := range acAssets {
		files[k] = v
	}
	return files
}

func valueShapeCases() []consumerCase {
	var cases []consumerCase
	add := func(field, shape string, files map[string]string, exp ...expectation) {
		cases = append(cases, mcase("value-shape", "§11.2/value-shape/"+slug(field)+"/"+shape, files, exp...))
	}
	s := "s"
	for _, a := range absentShapes {
		// type(§3.2 規則 1、§11.2 規則 1)
		add("type", a.name, map[string]string{"s.md": fmDoc("", kv("type", a.yaml), "title: x")}, notConcepts{s})
		// tags(§4.1)
		add("tags", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("tags", a.yaml))}, tagsAre{s, nil})
		// sources(§5.1)
		add("sources", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("sources", a.yaml))}, sourcesAre{s, nil})
		// verified(§5.2)
		add("verified", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("verified", a.yaml))}, tierIs{s, Unverified})
		// generated(§5.3): ないなら、古い事象も current
		add("generated", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("generated", a.yaml),
			`verified: [{ by: "human:a", at: "2000-01-01T00:00:00Z" }]`)}, tierIs{s, HumanReviewed})
		// stale_after(§5.5): 欠落と同じ結果
		if a.name != "absent" {
			c := mcase("value-shape", "§11.2/value-shape/stale-after/"+a.name, map[string]string{
				"s.md":       fmDoc("", "type: Reference", kv("stale_after", a.yaml)),
				"control.md": conceptOnly,
			}, sameFresh{"control", []string{s}})
			c.now = mustTime("2099-01-01T00:00:00Z")
			cases = append(cases, c)
		}
		// resource、superseded_by(§6.2): 辺にならない
		add("resource", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("resource", a.yaml))}, edgesFrom{s, nil})
		add("superseded-by", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", "status: deprecated", kv("superseded_by", a.yaml))}, edgesFrom{s, nil})
		// Attested Computation の契約(§10.2、§10.3)
		add("runtime", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"runtime": a.yaml})}),
			attestableIs{s, false}, runtimeIs{s, ""})
		add("attester", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"attester": a.yaml})}), attestableIs{s, false})
		add("computation", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"computation": a.yaml})}),
			computationIs{s, &Computation{Code: "SELECT 'inline'"}}, attestableIs{s, true})
		add("parameters", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"parameters": a.yaml})}),
			paramsAre{s, nil}, attestableIs{s, true})
		add("parameters-required", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{
			"parameters": "\n  - name: year\n    type: integer\n    " + kv("required", a.yaml)})}),
			paramsAre{s, []Parameter{{Name: "year", Type: "integer"}}})
		// executor がないときに attest できるかは仕様が定めないので問わない(§10.2)。
		add("executor", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"executor": a.yaml})}),
			receiptIs{s, nil})
		add("executor-receipt", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{
			"executor": "\n  resource: /run.md\n  " + kv("receipt", a.yaml)})}), receiptIs{s, nil})
		// sources のエントリのキー(§5.1)
		src := func(extra string) string {
			return fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n    usage_count: 3\n    "+extra)
		}
		add("sources-id", a.name, map[string]string{"s.md": src(kv("id", a.yaml))},
			sourcesAre{s, []Source{{Resource: "https://example.com/s", UsageCount: i64(3)}}})
		add("sources-usage-count", a.name, map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    "+kv("usage_count", a.yaml))},
			sourcesAre{s, []Source{{Resource: "https://example.com/s"}}})
		add("sources-last-modified", a.name, map[string]string{"s.md": src(kv("last_modified", a.yaml))},
			sourcesAre{s, []Source{{Resource: "https://example.com/s", UsageCount: i64(3)}}})
		add("usage-window", a.name, map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    usage_count: 3", kv("usage_window", a.yaml))},
			sourcesAre{s, []Source{{Resource: "https://example.com/s", UsageCount: i64(3)}}})
	}
	// status(§5.4、§11.2 規則 1、4): 値の同値類。欠落の形は stable、語彙外の値はそのまま保ち stable ではない。
	for _, st := range statusValues {
		var e expectation = statusIs{s, st.raw}
		if st.raw == "" {
			e = statusIsNot{s, "stable"}
		}
		add("status", st.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("status", st.yaml))}, e)
	}
	// 欠落でない値(対照。欠落の結果と区別できることを確かめる)
	add("type", "string", map[string]string{"s.md": fmDoc("", "type: Whatever Kind")}, typeIs{s, "Whatever Kind"})
	add("tags", "scalar", map[string]string{"s.md": fmDoc("", "type: Reference", "tags: finance")}, tagsAre{s, []string{"finance"}})
	add("tags", "scalar-with-commas", map[string]string{"s.md": fmDoc("", "type: Reference", `tags: "a, b"`)}, tagsAre{s, []string{"a, b"}})
	add("tags", "flow-list", map[string]string{"s.md": fmDoc("", "type: Reference", "tags: [b, a]")}, tagsAre{s, []string{"a", "b"}})
	add("tags", "block-list", map[string]string{"s.md": fmDoc("", "type: Reference", "tags:\n  - a\n  - 'b'")}, tagsAre{s, []string{"a", "b"}})
	add("tags", "core-schema-strings", map[string]string{"s.md": fmDoc("", "type: Reference", "tags: [yes, no, on, off]")},
		tagsAre{s, []string{"yes", "no", "on", "off"}})
	add("sources", "bare-mapping", map[string]string{"s.md": fmDoc("", "type: Reference", "sources: { id: a, resource: https://example.com/a }")},
		sourcesAre{s, []Source{{ID: "a", Resource: "https://example.com/a"}}})
	add("sources", "list", map[string]string{"s.md": fmDoc("", "type: Reference",
		"sources:\n  - { id: a, resource: https://example.com/a }\n  - { id: b, resource: https://example.com/b }")},
		sourcesAre{s, []Source{{ID: "a", Resource: "https://example.com/a"}, {ID: "b", Resource: "https://example.com/b"}}})
	add("verified", "bare-mapping", map[string]string{"s.md": fmDoc("", "type: Reference", `verified: { by: "human:a", at: "2026-06-25T09:00:00Z" }`)},
		tierIs{s, HumanReviewed})
	add("verified", "list", map[string]string{"s.md": fmDoc("", "type: Reference", `verified: [{ by: "process:p", at: "2026-06-25T09:00:00Z" }]`)},
		tierIs{s, MachineConfirmed})
	add("generated", "mapping", map[string]string{"s.md": fmDoc("", "type: Reference", `generated: { by: agent/1.0, at: "2026-06-25T09:00:00Z" }`,
		`verified: [{ by: "human:a", at: "2000-01-01T00:00:00Z" }]`)}, tierIs{s, Unverified})
	// runtime の値は語彙を持たない(§10.2 の例は例示、§11.2 規則 4)。どんな文字列でも attest の契約になる。
	for _, rt := range []struct{ name, yaml, want string }{
		{"bigquery", "bigquery", "bigquery"},
		{"capitalized", "Looker", "Looker"},
		{"unknown-with-symbols", "spark-sql-v9", "spark-sql-v9"},
		{"unknown-with-spaces", "Spark SQL 3.5", "Spark SQL 3.5"},
		{"utf-8", "社内エンジン", "社内エンジン"},
		{"quoted-number", `"3"`, "3"},
	} {
		add("runtime", rt.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"runtime": rt.yaml})}), attestableIs{s, true}, runtimeIs{s, rt.want})
	}
	add("computation", "path", withAC(map[string]string{"s.md": acDoc(map[string]string{"computation": "lib/q.sql"})}),
		computationIs{s, &Computation{Path: "lib/q.sql", Code: "SELECT 'file'"}})
	add("parameters", "bare-mapping", withAC(map[string]string{"s.md": acDoc(map[string]string{"parameters": "{ name: year, type: integer, required: true }"})}),
		paramsAre{s, []Parameter{{Name: "year", Type: "integer", Required: true}}})
	add("parameters", "list", withAC(map[string]string{"s.md": acDoc(map[string]string{
		"parameters": "\n  - { name: year, type: integer, required: true }\n  - { name: region, type: STRUCT<a INT64>, required: false }\n  - { name: q, type: string }"})}),
		paramsAre{s, []Parameter{{Name: "year", Type: "integer", Required: true}, {Name: "region", Type: "STRUCT<a INT64>"}, {Name: "q", Type: "string"}}})
	add("executor-receipt", "list", withAC(map[string]string{"s.md": acDoc(nil)}), receiptIs{s, []string{"job_id", "executed_sql"}})
	return cases
}

// --- スカラーの書き方(§4: YAML 1.2 core schema): 文字列のフィールド × 文字列の書き方、真偽値、整数 ---

// stringFieldCells は、文字列の値を観測できるフィールドと、そのフィールドに値 v を書き方 r で置いた
// frontmatter の行、期待。r は strForm.render の結果。
var stringFieldCells = []struct {
	field string
	v     string
	ind   string // ブロックスカラーの中身の字下げ
	lines func(r string) []string
	ac    bool
	exp   func() []expectation
}{
	{"type", "Reference", "  ", func(r string) []string { return []string{"type:" + r} }, false,
		func() []expectation { return []expectation{typeIs{"s", "Reference"}} }},
	{"tags-item", "finance", "    ", func(r string) []string { return []string{"type: Reference", "tags:\n  -" + r} }, false,
		func() []expectation { return []expectation{tagsAre{"s", []string{"finance"}}} }},
	{"status", "draft", "  ", func(r string) []string { return []string{"type: Reference", "status:" + r} }, false,
		func() []expectation { return []expectation{statusIs{"s", "draft"}} }},
	{"runtime", "bigquery", "  ", func(r string) []string {
		return []string{"type: Attested Computation", "runtime:" + r, "executor:\n  resource: /run.md", "attester:\n  resource: /check.py"}
	}, true, func() []expectation { return []expectation{runtimeIs{"s", "bigquery"}, attestableIs{"s", true}} }},
	{"parameters-name", "year", "      ", func(r string) []string {
		return []string{"type: Attested Computation", "runtime: bigquery", "attester:\n  resource: /check.py", "parameters:\n  - name:" + r + "\n    type: integer"}
	}, true, func() []expectation {
		return []expectation{paramsAre{"s", []Parameter{{Name: "year", Type: "integer"}}}}
	}},
	{"parameters-type", "integer", "      ", func(r string) []string {
		return []string{"type: Attested Computation", "runtime: bigquery", "attester:\n  resource: /check.py", "parameters:\n  - name: year\n    type:" + r}
	}, true, func() []expectation {
		return []expectation{paramsAre{"s", []Parameter{{Name: "year", Type: "integer"}}}}
	}},
	{"sources-id", "s1", "      ", func(r string) []string {
		return []string{"type: Reference", "sources:\n  - resource: https://example.com/s\n    id:" + r}
	}, false, func() []expectation {
		return []expectation{sourcesAre{"s", []Source{{ID: "s1", Resource: "https://example.com/s"}}}}
	}},
	{"sources-resource", "https://example.com/s", "      ", func(r string) []string {
		return []string{"type: Reference", "sources:\n  - id: s1\n    resource:" + r}
	}, false, func() []expectation {
		return []expectation{sourcesAre{"s", []Source{{ID: "s1", Resource: "https://example.com/s"}}}}
	}},
	{"verified-by", "human:a", "      ", func(r string) []string {
		return []string{"type: Reference", "verified:\n  - at: \"2026-06-25T00:00:00Z\"\n    by:" + r}
	}, false, func() []expectation { return []expectation{tierIs{"s", HumanReviewed}} }},
	{"executor-receipt-item", "job_id", "      ", func(r string) []string {
		return []string{"type: Attested Computation", "runtime: bigquery", "attester:\n  resource: /check.py", "executor:\n  resource: /run.md\n  receipt:\n    -" + r}
	}, true, func() []expectation { return []expectation{receiptIs{"s", []string{"job_id"}}} }},
}

func scalarFormCases() []consumerCase {
	var cases []consumerCase
	body := "\n# Computation\n\n```sql\nSELECT 1\n```\n"
	for _, f := range stringFieldCells {
		for _, form := range stringForms {
			lines := f.lines(form.render(f.v, f.ind))
			if form.anchor {
				lines = append([]string{"x-anchor: &v1 " + f.v}, lines...)
			}
			files := map[string]string{"s.md": fmDoc(body, lines...)}
			if f.ac {
				files = withAC(files)
			}
			cases = append(cases, mcase("scalar-form", "§4/scalar-form/"+f.field+"/"+form.name, files, f.exp()...))
		}
	}
	for _, b := range boolForms {
		lines := []string{"type: Attested Computation", "runtime: bigquery", "attester:\n  resource: /check.py",
			"parameters:\n  - name: year\n    type: integer\n    required: " + b.yaml}
		if b.anchor {
			lines = append([]string{"x-anchor: &b1 true"}, lines...)
		}
		cases = append(cases, mcase("scalar-form", "§10.2/scalar-form/parameters-required/"+b.name,
			withAC(map[string]string{"s.md": fmDoc(body, lines...)}),
			paramsAre{"s", []Parameter{{Name: "year", Type: "integer", Required: b.want}}}))
	}
	for _, n := range intForms {
		lines := []string{"type: Reference", "sources:\n  - resource: https://example.com/s\n    usage_count: " + n.yaml}
		if n.anchor {
			lines = append([]string{"x-anchor: &n1 5"}, lines...)
		}
		cases = append(cases, mcase("scalar-form", "§5.1/scalar-form/sources-usage-count/"+n.name,
			map[string]string{"s.md": fmDoc("", lines...)},
			sourcesAre{"s", []Source{{Resource: "https://example.com/s", UsageCount: i64(n.want)}}}))
	}
	return cases
}

// --- 拡張キー(§4.1): キーの書き方 × 仕様が定義するマッピングすべて ---

// extLine は拡張キーの書き方 k を、字下げ ind で 1 つ書いた行(複数行のこともある)。
func extLine(k, ind string) string {
	const v = "{ nested: [1, 2], s: v }"
	if strings.HasPrefix(k, "? ") {
		return ind + k + "\n" + ind + ": " + v
	}
	return ind + k + ": " + v
}

// extensionLocations は仕様が定義するマッピング(specSchema の道筋)と、そこに拡張キーを置いた文書。
// 自己検査で specSchema のすべての道筋がここにあることを確かめる。
var extensionLocations = []struct {
	at, schemaPath string
	doc            func(ext string) map[string]string
	exp            []expectation
}{
	{"top-level", "", func(x string) map[string]string {
		return map[string]string{"s.md": fmDoc("", "type: Reference", x, "tags: [a]")}
	}, []expectation{typeIs{"s", "Reference"}, tagsAre{"s", []string{"a"}}}},
	{"sources-entry", "sources[]", func(x string) map[string]string {
		return map[string]string{"s.md": fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n"+x)}
	}, []expectation{sourcesAre{"s", []Source{{Resource: "https://example.com/s"}}}}},
	{"sources-entry-usage-window", "sources[].usage_window", func(x string) map[string]string {
		return map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    usage_count: 2\n    usage_window:\n      from: \"2026-06-01\"\n      to: \"2026-06-30\"\n"+x)}
	}, []expectation{sourcesAre{"s", []Source{{Resource: "https://example.com/s", UsageCount: i64(2), UsageWindow: juneWindow}}}}},
	{"usage-window", "usage_window", func(x string) map[string]string {
		return map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    usage_count: 2", "usage_window:\n  from: \"2026-06-01\"\n  to: \"2026-06-30\"\n"+x)}
	}, []expectation{sourcesAre{"s", []Source{{Resource: "https://example.com/s", UsageCount: i64(2), UsageWindow: juneWindow}}}}},
	{"generated", "generated", func(x string) map[string]string {
		return map[string]string{"s.md": fmDoc("", "type: Reference", "generated:\n  by: agent/1.0\n  at: \"2026-06-25T00:00:00Z\"\n"+x,
			`verified: [{ by: "human:a", at: "2026-06-24T00:00:00Z" }]`)}
	}, []expectation{tierIs{"s", Unverified}}},
	{"verified-entry", "verified[]", func(x string) map[string]string {
		return map[string]string{"s.md": fmDoc("", "type: Reference", "verified:\n  - by: \"human:a\"\n    at: \"2026-06-24T00:00:00Z\"\n"+x)}
	}, []expectation{tierIs{"s", HumanReviewed}}},
	{"parameters-entry", "parameters[]", func(x string) map[string]string {
		return withAC(map[string]string{"s.md": acDoc(map[string]string{"parameters": "\n  - name: y\n    type: integer\n" + x})})
	}, []expectation{paramsAre{"s", []Parameter{{Name: "y", Type: "integer"}}}}},
	{"executor", "executor", func(x string) map[string]string {
		return withAC(map[string]string{"s.md": acDoc(map[string]string{"executor": "\n  resource: t.md\n  receipt: [job_id]\n" + x}), "t.md": conceptOnly})
	}, []expectation{receiptIs{"s", []string{"job_id"}}, edgesFrom{"s", []string{"t"}}}},
	{"attester", "attester", func(x string) map[string]string {
		return withAC(map[string]string{"s.md": acDoc(map[string]string{"attester": "\n  resource: /check.py\n" + x})})
	}, []expectation{attestableIs{"s", true}}},
}

// extIndent は道筋の深さに応じた拡張キーの字下げ。
func extIndent(schemaPath string) string {
	switch schemaPath {
	case "":
		return ""
	case "sources[]", "verified[]", "parameters[]":
		return "    "
	case "sources[].usage_window":
		return "      "
	}
	return "  "
}

func extensionKeyCases() []consumerCase {
	var cases []consumerCase
	for _, loc := range extensionLocations {
		for _, k := range extKeyForms {
			files := loc.doc(extLine(k.key, extIndent(loc.schemaPath)))
			cases = append(cases, mcase("extension-key", "§4.1/extension-key/"+loc.at+"/"+k.name, files, loc.exp...))
		}
	}
	return cases
}

// --- REQUIRED のキー(§11.2 規則 3): キー × 欠落の形 × 位置(× generated の有無) ---

// positions は、無視される要素を置く位置。単独、有効な要素の前、有効な要素の後、ダッシュのない 1 つのマッピング。
var positions = []string{"alone", "before-valid", "after-valid", "bare-mapping"}

func arrange(pos, ignored, valid string) []string {
	switch pos {
	case "alone", "bare-mapping":
		return []string{ignored}
	case "before-valid":
		return []string{ignored, valid}
	}
	return []string{valid, ignored}
}

// listOrBare はリストのフィールドの値。位置が bare-mapping なら 1 つのフローのマッピング、ほかはブロックのリスト。
func listOrBare(pos string, items []string) string {
	if pos == "bare-mapping" {
		return " " + items[0]
	}
	return listYAML(items)
}

func listYAML(items []string) string {
	return "\n  - " + strings.Join(items, "\n  - ")
}

// requiredKeyDoc は REQUIRED のキー key が欠落の形 shape で欠けたエントリを位置 pos に置いた概念 s と、
// そのときの期待。gen が true なら generated を置く(verified のキーだけ)。
func requiredKeyDoc(key, shape, pos string, gen bool) (map[string]string, []expectation) {
	s := "s"
	alone := pos == "alone" || pos == "bare-mapping"
	switch key {
	case "sources[].resource":
		items := trimEmptyKV(arrange(pos, "{ id: ignored, title: x, "+kv("resource", shape)+" }", "{ id: valid, resource: t.md }"))
		want, edges := []Source{{ID: "valid", Resource: "t.md"}}, []string{"t"}
		if alone {
			want, edges = nil, nil
		}
		return map[string]string{"s.md": fmDoc("", "type: Reference", "sources:"+listOrBare(pos, items)), "t.md": conceptOnly},
			[]expectation{sourcesAre{s, want}, edgesFrom{s, edges}}
	case "verified[].by", "verified[].at":
		genLine := ""
		if gen {
			genLine = `generated: { by: agent/1.0, at: "2026-06-20T00:00:00Z" }`
		}
		ignored := `{ at: "2026-06-25T00:00:00Z", ` + kv("by", shape) + " }"
		valid := `{ by: "human:a", at: "2026-06-25T00:00:00Z" }`
		want := HumanReviewed
		if key == "verified[].at" {
			// 無視される事象は human(数えれば human-reviewed になる)、有効な事象は process
			ignored = `{ by: "human:a", ` + kv("at", shape) + " }"
			valid = `{ by: "process:p", at: "2026-06-25T00:00:00Z" }`
			want = MachineConfirmed
		}
		if alone {
			want = Unverified
		}
		items := trimEmptyKV(arrange(pos, ignored, valid))
		return map[string]string{"s.md": fmDoc("", "type: Reference", genLine, "verified:"+listOrBare(pos, items))},
			[]expectation{tierIs{s, want}}
	}
	// parameters[].name、parameters[].type
	ignored := "{ type: integer, " + kv("name", shape) + " }"
	if key == "parameters[].type" {
		ignored = "{ name: ignored, " + kv("type", shape) + " }"
	}
	items := trimEmptyKV(arrange(pos, ignored, "{ name: valid, type: string }"))
	want := []Parameter{{Name: "valid", Type: "string"}}
	if alone {
		want = nil
	}
	return withAC(map[string]string{"s.md": acDoc(map[string]string{"parameters": listOrBare(pos, items)})}),
		[]expectation{paramsAre{s, want}}
}

// requiredKeyGens は REQUIRED のキーごとの generated の次元。verified のキーは generated の有無で
// current の判定が変わるので掛け合わせる。
func requiredKeyGens(key string) []bool {
	if strings.HasPrefix(key, "verified[].") {
		return []bool{false, true}
	}
	return []bool{false}
}

func requiredKeyCaseID(key, shape, pos string, gen bool) string {
	id := "§11.2/required-key/" + slug(key) + "/" + shape + "/" + pos
	if strings.HasPrefix(key, "verified[].") {
		id += map[bool]string{true: "/with-generated", false: "/without-generated"}[gen]
	}
	return id
}

func requiredKeyCases() []consumerCase {
	var cases []consumerCase
	for _, key := range entryRequiredKeys() {
		for _, a := range absentShapes {
			for _, pos := range positions {
				for _, gen := range requiredKeyGens(key) {
					files, exp := requiredKeyDoc(key, a.yaml, pos, gen)
					cases = append(cases, mcase("required-key", requiredKeyCaseID(key, a.name, pos, gen), files, exp...))
				}
			}
		}
	}
	return cases
}

// trimEmptyKV は、欠落の形(kv が "" を返した)で残った ", }" を整える。
func trimEmptyKV(items []string) []string {
	out := make([]string, len(items))
	for i, it := range items {
		it = strings.ReplaceAll(it, ",  }", " }")
		it = strings.ReplaceAll(it, ", }", " }")
		out[i] = it
	}
	return out
}

// --- アクター(§7): 3 つの欄 × id ---

func actorCases() []consumerCase {
	var cases []consumerCase
	for _, a := range actorIDs {
		actor := strconv.Quote("human:" + a.id)
		cases = append(cases,
			mcase("actor", "§7/actor/verified-by/human-"+a.name+"/is-human", map[string]string{
				"s.md": fmDoc("", "type: Reference", "verified: [{ by: "+actor+", at: \"2026-06-25T00:00:00Z\" }]"),
			}, tierIs{"s", HumanReviewed}),
			mcase("actor", "§7/actor/generated-by/human-"+a.name+"/generated-is-honored", map[string]string{
				"s.md": fmDoc("", "type: Reference", "generated: { by: "+actor+", at: \"2026-06-25T00:00:00Z\" }",
					`verified: [{ by: "human:b", at: "2026-06-24T00:00:00Z" }]`),
			}, tierIs{"s", Unverified}),
			mcase("actor", "§7/actor/sources-author/human-"+a.name+"/entry-is-kept", map[string]string{
				"s.md": fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n    author: "+actor),
			}, sourcesAre{"s", []Source{{Resource: "https://example.com/s"}}}),
		)
	}
	for _, a := range nonHumanActors {
		actor := strconv.Quote(a.actor)
		cases = append(cases,
			mcase("actor", "§7/actor/verified-by/"+a.name+"/is-not-human", map[string]string{
				"s.md": fmDoc("", "type: Reference", "verified: [{ by: "+actor+", at: \"2026-06-25T00:00:00Z\" }]"),
			}, tierIs{"s", MachineConfirmed}),
			mcase("actor", "§7/actor/generated-by/"+a.name+"/generated-is-honored", map[string]string{
				"s.md": fmDoc("", "type: Reference", "generated: { by: "+actor+", at: \"2026-06-25T00:00:00Z\" }",
					`verified: [{ by: "human:b", at: "2026-06-24T00:00:00Z" }]`),
			}, tierIs{"s", Unverified}),
			mcase("actor", "§7/actor/sources-author/"+a.name+"/entry-is-kept", map[string]string{
				"s.md": fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n    author: "+actor),
			}, sourcesAre{"s", []Source{{Resource: "https://example.com/s"}}}),
		)
	}
	return cases
}

// --- 鮮度(§5.5)× ほかの家族: 鮮度は stale_after だけで決まり、status や信頼の家族に左右されない ---

func freshnessCases() []consumerCase {
	stale := []struct {
		name, yaml string
		now        time.Time
		fresh      bool
		level      Level
	}{
		// 欠落なら fresh は SHOULD(§11.2 の「鮮度は stale_after だけで計算する」から導いたもの)
		{"absent", "", mustTime("2099-01-01T00:00:00Z"), true, Should},
		{"fresh-1s-before", `"2026-06-30T00:00:00Z"`, mustTime("2026-06-29T23:59:59Z"), true, Must},
		{"stale-at-the-instant", `"2026-06-30T00:00:00Z"`, mustTime("2026-06-30T00:00:00Z"), false, Must},
		{"stale-long-after", `"2026-06-30T00:00:00Z"`, mustTime("2099-01-01T00:00:00Z"), false, Must},
		{"malformed", `"next quarter"`, mustTime("2000-01-01T00:00:00Z"), false, Must},
	}
	families := []struct{ name, lines string }{
		{"no-other-family", ""},
		{"old-generated-and-human-verified", "generated: { by: agent/1.0, at: \"2000-01-01T00:00:00Z\" }\nverified: { by: \"human:a\", at: \"2000-01-02T00:00:00Z\" }"},
		{"deprecated-with-superseded-by", "superseded_by: other.md"},
	}
	var cases []consumerCase
	for _, sa := range stale {
		for _, st := range statusValues {
			if !slices.Contains(freshnessStatuses, st.name) {
				continue
			}
			for _, fam := range families {
				if fam.name == "deprecated-with-superseded-by" && st.name != "deprecated" {
					continue
				}
				files := map[string]string{
					"s.md":     fmDoc("", "type: Reference", kv("status", st.yaml), kv("stale_after", sa.yaml), fam.lines),
					"other.md": conceptOnly,
				}
				c := mcase("freshness", "§5.5/freshness/"+sa.name+"/status-"+st.name+"/"+fam.name, files, freshIs{"s", sa.fresh})
				c.now, c.level = sa.now, sa.level
				if sa.fresh && (st.name != "absent" || fam.name != "no-other-family") {
					// ほかのフィールドが鮮度を変えないことは「stale_after だけで計算する」(SHOULD)から導く。
					c.level = Should
				}
				cases = append(cases, c)
			}
		}
	}
	return cases
}

// freshnessStatuses は鮮度と掛け合わせる status の類。status の書き方の違いは value-shape で試すので、
// ここでは結果の類が違うものだけを使う。
var freshnessStatuses = []string{"absent", "stable", "draft", "deprecated", "unknown-word", "list-of-stable"}

// --- Markdown の文脈(§4.2、§6.1): リンクになるもの・ならないもの ---

var markdownContexts = []struct {
	name   string
	body   string
	isLink bool
}{
	{"paragraph", "See [t](t.md).\n", true},
	{"bullet-list", "* [t](t.md)\n", true},
	{"ordered-list", "1. [t](t.md)\n", true},
	{"nested-list", "* a\n  * [t](t.md)\n", true},
	{"gfm-table-cell", "| a | b |\n| - | - |\n| x | [t](t.md) |\n", true},
	{"footnote-definition", "Claim.[^n]\n\n[^n]: See [t](t.md).\n", true},
	{"blockquote", "> See [t](t.md).\n", true},
	{"atx-heading", "## See [t](t.md)\n", true},
	{"setext-heading", "See [t](t.md)\n===\n", true},
	{"emphasis", "*[t](t.md)*\n", true},
	{"strong", "**[t](t.md)**\n", true},
	{"with-title", "[t](t.md \"Title\")\n", true},
	{"angle-destination", "[t](<t.md>)\n", true},
	{"image-inside-link", "[![i](x.png)](t.md)\n", true},
	{"reference-full", "[t][r]\n\n[r]: t.md\n", true},
	{"reference-collapsed", "[r][]\n\n[r]: t.md\n", true},
	{"reference-shortcut", "[r]\n\n[r]: t.md\n", true},
	{"reference-label-case", "[t][R]\n\n[r]: t.md\n", true},
	{"after-thematic-break", "Intro.\n\n---\n\n[t](t.md)\n", true},
	{"before-thematic-break", "[t](t.md)\n\n---\n\nOutro.\n", true},
	// destination の書き方(CommonMark のバックスラッシュエスケープと文字参照は、destination の値の一部ではない)
	{"destination-numeric-character-reference", "[t](t&#46;md)\n", true},
	{"destination-named-character-reference", "[t](t&period;md)\n", true},
	{"destination-backslash-escape", "[t](t\\.md)\n", true},
	{"destination-percent-encoded", "[t](%74.md)\n", true},
	{"reference-definition-with-character-reference", "[t][r]\n\n[r]: t&#46;md\n", true},
	{"code-span", "`[t](t.md)`\n", false},
	{"fenced-code", "```\n[t](t.md)\n```\n", false},
	{"tilde-fenced-code", "~~~\n[t](t.md)\n~~~\n", false},
	{"indented-code", "    [t](t.md)\n", false},
	{"wikilink", "[[t]]\n", false},
	{"image", "![t](t.md)\n", false},
	{"escaped-bracket", "\\[t](t.md)\n", false},
	{"html-anchor", "<a href=\"t.md\">t</a>\n", false},
	{"html-block", "<div>\n[t](t.md)\n</div>\n", false},
	{"html-comment", "<!-- [t](t.md) -->\n", false},
	{"unused-reference-definition", "[r]: t.md\n", false},
	{"footnote-label-is-not-a-reference", "Claim.[^t]\n\n[^t]: t.md\n", false},
	{"autolink", "<https://example.com/t.md>\n", false},
}

func markdownContextCases() []consumerCase {
	var cases []consumerCase
	for _, c := range markdownContexts {
		var want []string
		if c.isLink {
			want = []string{"m/t"}
		}
		cases = append(cases, mcase("markdown-context", "§6.1/markdown-context/"+c.name+"/"+map[bool]string{true: "is-a-link", false: "is-not-a-link"}[c.isLink],
			map[string]string{"m/s.md": fmDoc(c.body, "type: Reference"), "m/t.md": conceptOnly},
			edgesFrom{"m/s", want}))
	}
	return cases
}

// --- Computation のセクション(§10.3): 見出し × フェンス × 情報文字列 × 次の見出し ---

// atxHeadingForms は Computation の見出しの ATX の書き方。
var atxHeadingForms = []struct {
	name string
	h    func(level int, text string) string
}{
	{"plain", func(l int, t string) string { return strings.Repeat("#", l) + " " + t + "\n" }},
	{"closing-sequence", func(l int, t string) string {
		return strings.Repeat("#", l) + " " + t + " " + strings.Repeat("#", l) + "\n"
	}},
	{"indented-3-spaces", func(l int, t string) string { return "   " + strings.Repeat("#", l) + " " + t + "\n" }},
}

// fenceForms はフェンスドコードブロックの書き方(CommonMark: バッククォートとチルダ、3 つ以上)。
var fenceForms = []struct{ name, open, close string }{
	{"backtick", "```", "```"},
	{"tilde", "~~~", "~~~"},
	{"long-backtick", "````", "````"},
}

// infoStrings はフェンスの情報文字列(§10.3 は情報文字列を条件にしていない)。
var infoStrings = []struct{ name, info string }{
	{"with-info-string", "sql"},
	{"without-info-string", ""},
}

// nextHeadings は Computation のセクションの後に置く見出し。level は CommonMark の見出しのレベル。
var nextHeadings = func() []struct {
	name  string
	level int
	text  string
} {
	var out []struct {
		name  string
		level int
		text  string
	}
	for _, l := range atxLevels {
		out = append(out, struct {
			name  string
			level int
			text  string
		}{fmt.Sprintf("atx-%d", l), l, strings.Repeat("#", l) + " Other\n"})
	}
	out = append(out,
		struct {
			name  string
			level int
			text  string
		}{"setext-1", 1, "Other\n=====\n"},
		struct {
			name  string
			level int
			text  string
		}{"setext-2", 2, "Other\n-----\n"},
	)
	return out
}()

func fencedBlock(fence struct{ name, open, close string }, info, code string) string {
	return fence.open + info + "\n" + code + "\n" + fence.close + "\n"
}

func headingCases() []consumerCase {
	var cases []consumerCase
	found := &Computation{Code: "SELECT 'found'"}
	plainH := atxHeadingForms[0].h
	// 見出しのレベル × 見出しの書き方 × フェンス × 情報文字列(全組み合わせ)
	for _, l := range atxLevels {
		for _, hf := range atxHeadingForms {
			for _, fence := range fenceForms {
				for _, info := range infoStrings {
					body := "\nIntro.\n\n" + hf.h(l, "Computation") + "\n" + fencedBlock(fence, info.info, "SELECT 'found'")
					cases = append(cases, mcase("heading", fmt.Sprintf("§10.3/heading/level-%d/%s/%s/%s/is-the-computation-section", l, hf.name, fence.name, info.name),
						withAC(map[string]string{"s.md": fmDoc(body, acLines()...)}),
						computationIs{"s", found}, attestableIs{"s", true}))
				}
			}
		}
	}
	// 見出しのレベル × 次の見出し(ATX 1〜6、Setext 1・2)× フェンス(情報文字列はフェンスと対にする)
	for _, l := range atxLevels {
		for _, next := range nextHeadings {
			for i, fence := range fenceForms {
				info := infoStrings[i%len(infoStrings)]
				body := "\n" + plainH(l, "Computation") + "\nText.\n\n" + next.text + "\n" + fencedBlock(fence, info.info, "SELECT 'found'")
				var want *Computation
				label := "ends-the-section"
				if next.level > l {
					want, label = found, "stays-in-the-section"
				}
				cases = append(cases, mcase("heading", fmt.Sprintf("§10.3/heading/level-%d/next-%s/%s/%s", l, next.name, fence.name, label),
					withAC(map[string]string{"s.md": fmDoc(body, acLines()...)}),
					computationIs{"s", want}, attestableIs{"s", want != nil}))
			}
		}
	}
	return cases
}

// acLines は静的な契約がそろった Attested Computation の frontmatter の行(本文なし)。
func acLines() []string {
	return []string{"type: Attested Computation", "runtime: bigquery", "executor:\n  resource: /run.md", "attester:\n  resource: /check.py"}
}

// --- computation の中身(§10.3): ファイルもブロックも、存在すれば中身が空でも computation ---

func computationContentCases() []consumerCase {
	sources := []struct {
		name  string
		lines []string
		body  func(code string) string
		path  string
	}{
		{"file-relative", []string{"computation: lib/c.sql"}, nil, "lib/c.sql"},
		{"file-root", []string{"computation: /lib/c.sql"}, nil, "lib/c.sql"},
		{"inline-backtick", nil, func(c string) string { return "\n# Computation\n\n```sql\n" + c + "```\n" }, ""},
		{"inline-tilde", nil, func(c string) string { return "\n# Computation\n\n~~~\n" + c + "~~~\n" }, ""},
	}
	contents := []struct{ name, code string }{
		{"non-empty", "SELECT 1\n"},
		{"empty", ""},
	}
	var cases []consumerCase
	for _, src := range sources {
		for _, ct := range contents {
			files := withAC(map[string]string{})
			body := ""
			if src.body != nil {
				body = src.body(ct.code)
			} else {
				files[src.path] = ct.code
			}
			files["s.md"] = fmDoc(body, append(acLines(), src.lines...)...)
			cases = append(cases, mcase("computation-content", "§10.3/computation-content/"+src.name+"/"+ct.name,
				files, computationIs{"s", &Computation{Path: src.path, Code: strings.TrimRight(ct.code, "\n")}}, attestableIs{"s", true}))
		}
	}
	return cases
}

// --- 概念 ID(§2、§3.2): ファイル名 × 置き場所 ---

// conceptFileNames は概念のファイル名と、その概念 ID(パスから最後の `.md` を 1 回だけ除いたもの)。
var conceptFileNames = []struct{ name, file, id string }{
	{"plain", "c.md", "c"},
	{"double-md-suffix", "report.md.md", "report.md"},
	{"dots-in-name", "v1.2.md", "v1.2"},
	{"space", "my concept.md", "my concept"},
	{"hash", "a#b.md", "a#b"},
	{"percent", "100%.md", "100%"},
	{"plus", "c++.md", "c++"},
	{"utf-8", "概念.md", "概念"},
	{"directory-with-md-suffix", "dir.md/c.md", "dir.md/c"},
}

func conceptIDCases() []consumerCase {
	var cases []consumerCase
	for _, n := range conceptFileNames {
		for _, loc := range []struct{ name, dir string }{{"root", ""}, {"subdirectory", "s/"}, {"deep", "s/d/"}} {
			files := map[string]string{
				loc.dir + n.file:         conceptOnly,
				loc.dir + "x.markdown":   conceptOnly,
				loc.dir + "x.md.txt":     conceptOnly,
				loc.dir + "README.md":    "# Readme\n",
				loc.dir + "notype.md":    "---\ntitle: x\n---\n",
				loc.dir + "log.md":       "# Log\n",
				loc.dir + "sub/index.md": "# Index\n",
			}
			cases = append(cases, mcase("concept-id", "§3.2/concept-id/"+n.name+"/"+loc.name, files, conceptSet{loc.dir + n.id}))
		}
	}
	return cases
}

// --- YAML の書き方の多様性(§4): どれも YAML 1.2 core schema のマッピング ---

var yamlForms = []struct{ name, fm string }{
	{"block-style", "type: Reference\ntags:\n  - a\n"},
	{"flow-mapping", "{ type: Reference, tags: [a] }\n"},
	{"multi-line-flow-mapping", "{ type: Reference,\n  tags: [a] }\n"},
	{"anchor-on-type", "type: &k Reference\nx-alias: *k\ntags: [a]\n"},
	{"alias-as-type", "x-k: &k Reference\ntype: *k\ntags: [a]\n"},
	{"alias-of-a-list", "x-l: &l [a]\ntype: Reference\ntags: *l\n"},
	{"alias-as-list-item", "x-i: &i a\ntype: Reference\ntags: [*i]\n"},
	{"literal-block-scalar", "type: Reference\ndescription: |\n  line one\n  line two\ntags: [a]\n"},
	{"folded-block-scalar", "type: Reference\ndescription: >-\n  folded\n  text\ntags: [a]\n"},
	{"literal-block-type", "type: |-\n  Reference\ntags: [a]\n"},
	{"comments", "# comment\ntype: Reference # trailing\ntags: [a] # more\n"},
	{"quoted-keys", "\"type\": Reference\n'tags': [a]\n"},
	{"explicit-keys", "? type\n: Reference\n? tags\n: [a]\n"},
	{"str-tagged-keys", "!!str type: Reference\n!!str tags: [a]\n"},
	{"document-start-marker", "--- \ntype: Reference\ntags: [a]\n"},
	{"document-end-marker", "type: Reference\ntags: [a]\n...\n"},
	{"str-tag", "type: !!str Reference\ntags: [!!str a]\n"},
	{"custom-tag-on-extension", "type: Reference\ntags: [a]\nx-k: !custom value\n"},
	{"complex-key-extension", "type: Reference\ntags: [a]\n? [x, y]\n: z\n"},
	{"integer-and-string-keys-differ", "type: Reference\ntags: [a]\nx-m: { 1: a, \"1\": b }\n"},
	{"utf-8-key", "type: Reference\ntags: [a]\n説明: 値\n"},
	{"empty-extension-value", "type: Reference\ntags: [a]\nx-empty:\n"},
	{"double-quoted-escapes", "type: \"Ref\\u0065rence\"\ntags: [\"\\x61\"]\n"},
	{"tabs-in-flow", "type: Reference\ntags: [\ta ]\n"},
}

func yamlFormConsumerCases() []consumerCase {
	var cases []consumerCase
	for _, f := range yamlForms {
		for _, loc := range []string{"s", "d/e/s"} {
			cases = append(cases, mcase("yaml-form", "§4/yaml-form/"+f.name+"/"+map[string]string{"s": "root", "d/e/s": "deep"}[loc]+"/is-read",
				map[string]string{loc + ".md": "---\n" + f.fm + "---\n"},
				typeIs{loc, "Reference"}, tagsAre{loc, []string{"a"}}))
		}
	}
	return cases
}

// matrixNames は行列の名前。README に、それぞれの説明がなければならない(自己検査)。
func matrixNames() []string {
	names := map[string]bool{}
	for _, c := range consumerCases {
		if c.matrix != "" {
			names[c.matrix] = true
		}
	}
	for _, c := range resolveCases {
		if c.matrix != "" {
			names[c.matrix] = true
		}
	}
	for _, c := range bundleCases {
		if c.matrix != "" {
			names[c.matrix] = true
		}
	}
	for _, c := range producerCases {
		if c.matrix != "" {
			names[c.matrix] = true
		}
	}
	for _, c := range currentCases {
		if c.matrix != "" {
			names[c.matrix] = true
		}
	}
	for _, c := range warningCases {
		if c.matrix != "" {
			names[c.matrix] = true
		}
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}
