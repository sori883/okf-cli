package okfconformance

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// このファイルは層 B の行列。matrix.go の次元を掛け合わせてケースを作る。
// どのセルも、1 つの規則だけで結果が決まるように作る(ほかの正しい要素が結果を決めない)。
// 「何もしない実装」と同じ結果になる期待だけのセルを作らないよう、受理と拒否で観測が変わる組にする。

// okf03Index は、行列のバンドルに置くバンドルルートの index.md。v0.2 互換のフォールバック(§12.1、MAY)が
// 効かないように okf_version 0.3 を宣言する。
const okf03Index = "---\nokf_version: \"0.3\"\n---\n\n# Index\n"

// mbundle は行列のセル 1 つのバンドル。
func mbundle(files map[string]string) fixture {
	if _, ok := files["index.md"]; !ok {
		files["index.md"] = okf03Index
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
		pathFieldCases(),
		valueShapeCases(),
		extensionKeyCases(),
		requiredKeyCases(),
		nonCurrentEventCases(),
		actorCases(),
		markdownContextCases(),
		headingCases(),
		yamlFormConsumerCases(),
	)
}

// --- タイムスタンプ(§5): 6 つのキー × 書き方 ---

const tsSubject = "subject"

// skippedCells は、仕様が結果を定めていないので作らないセルと、その理由。README に載せる。
var skippedCells = []struct{ matrix, cell, reason string }{
	{"timestamp", "generated.at × 不正な値",
		"`generated.at` が解釈できないときに、事象を current とみなすかが書かれていない(§5.3 は generated がない場合と、at どうしを比べられる場合だけを定める)"},
	{"value-shape", "type × 空でないリスト・マッピング", "`type` は文字列と定義されているだけで、文字列でない値の扱いが書かれていない"},
	{"value-shape", "status × リスト・マッピング", "§11.2 規則 2 はリストのフィールド 4 つだけが対象で、status の文字列でない値の扱いが書かれていない"},
	{"value-shape", "sources[].usage_count × 引用符付きの数字・小数・負の数", "usage_count の型(整数)以外の値の扱いが書かれていない"},
	{"value-shape", "parameters[].required × 引用符付きの \"true\"", "真偽値でない required の扱いが書かれていない"},
	{"value-shape", "executor.receipt × 1 つのスカラー", "§11.2 規則 2 の対象(tags、sources、verified、parameters)に receipt が入っていない"},
	{"value-shape", "attester × 空のマッピング `{}`", "attester.resource は REQUIRED と書かれておらず、空の attester がある概念を attested と表示してよいかが決まらない"},
	{"required-key", "generated.by", "matrix.go の requiredKeys を参照"},
	{"actor", "human: × 空の id", "id が空の `human:` が human かが書かれていない"},
	{"actor", "スキームの大文字小文字(`HUMAN:`)", "アクターのスキームの大文字小文字の扱いが書かれていない"},
	{"non-current-event", "generated がなく、verified[].at が不正", "§5.3 は generated がなければ事象を current とするが、§5 は不正な値を不正とする。どちらが優先かが書かれていない"},
	{"markdown-context", "`<...>` で囲んだ、空白を含む destination", "§6 は値の percent-encoding を求めるが、CommonMark の `<>` の destination に空白があるときのコンシューマの扱いは書かれていない"},
	{"violation-location", "log.md の ## 以外のレベルの日付見出し", "§9 は「Date headings」のレベルを決めていない(例は ## だけ)"},
	{"violation-location", "log.md の日付でない見出し・日付が同じ見出しの並び", "どの見出しが日付見出しかを §9 は定義していない"},
	{"yaml-form", "空の frontmatter(`---` の次がすぐ `---`)", "空の YAML ドキュメントはマッピングではなく null なので、§11.1 の「マッピングとして解釈できる」に当たるかが書かれていない"},
}

func timestampCases() []consumerCase {
	var cases []consumerCase
	early := mustTime("2000-01-01T00:00:00Z")
	for _, key := range timestampKeys {
		for _, f := range timestampForms {
			base := "§5/timestamp/" + slug(key) + "/" + f.name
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
					mcase("timestamp", base+"/event-1ns-earlier-is-not-current", map[string]string{
						tsSubject + ".md": fmDoc("", "type: Reference", gen, `verified: [{ by: "human:a", at: `+q(f.at.Add(-time.Nanosecond))+` }]`),
					}, tierIs{tsSubject, Unverified}),
				)
			case "verified[].at":
				ev := "verified:\n  - by: \"human:a\"\n    at: " + f.yaml
				if f.valid {
					cases = append(cases,
						mcase("timestamp", base+"/equal-to-generated-at-is-current", map[string]string{
							tsSubject + ".md": fmDoc("", "type: Reference", "generated: { by: agent/1.0, at: "+q(f.at)+" }", ev),
						}, tierIs{tsSubject, HumanReviewed}),
						mcase("timestamp", base+"/1ns-before-generated-at-is-not-current", map[string]string{
							tsSubject + ".md": fmDoc("", "type: Reference", "generated: { by: agent/1.0, at: "+q(f.at.Add(time.Nanosecond))+" }", ev),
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
					c1 := mcase("timestamp", base+"/fresh-1ns-before", files, freshIs{tsSubject, true})
					c1.now = f.at.Add(-time.Nanosecond)
					c2 := mcase("timestamp", base+"/stale-at-the-instant", files, freshIs{tsSubject, false})
					c2.now = f.at
					cases = append(cases, c1, c2)
				} else {
					c := mcase("timestamp", base+"/unparseable-is-not-fresh", files, freshIs{tsSubject, false})
					c.now = early
					cases = append(cases, c)
				}
			case "sources[].last_modified":
				want := f.at
				cases = append(cases, mcase("timestamp", base+"/"+map[bool]string{true: "is-that-instant", false: "is-not-a-time"}[f.valid], map[string]string{
					tsSubject + ".md": fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n    last_modified: "+f.yaml),
				}, expectFunc{[]string{tsSubject}, func(t *testing.T, s *Snapshot) {
					c, ok := concept(t, s, tsSubject)
					if !ok {
						return
					}
					if len(c.Sources) != 1 {
						t.Fatalf("Sources = %s、エントリは 1 つ", formatSources(c.Sources))
					}
					if got := c.Sources[0].LastModified; !got.Equal(want) {
						t.Errorf("LastModified = %v、期待は %v(ゼロ値は解釈できない値)", got, want)
					}
				}}))
			case "usage_window.from", "usage_window.to":
				for _, loc := range []string{"top-level", "entry"} {
					from, to := f.yaml, `"2026-07-31T00:00:00Z"`
					if key == "usage_window.to" {
						from, to = `"2026-01-01T00:00:00Z"`, f.yaml
					}
					window := "usage_window: { from: " + from + ", to: " + to + " }"
					entry := "sources:\n  - resource: https://example.com/s\n    usage_count: 1"
					lines := []string{"type: Reference", entry, window}
					if loc == "entry" {
						lines = []string{"type: Reference", entry + "\n    " + window}
					}
					isFrom := key == "usage_window.from"
					want, valid := f.at, f.valid
					cases = append(cases, mcase("timestamp", base+"/"+loc+"/"+map[bool]string{true: "is-that-instant", false: "is-not-a-time"}[f.valid], map[string]string{
						tsSubject + ".md": fmDoc("", lines...),
					}, expectFunc{[]string{tsSubject}, func(t *testing.T, s *Snapshot) {
						c, ok := concept(t, s, tsSubject)
						if !ok {
							return
						}
						if len(c.Sources) != 1 {
							t.Fatalf("Sources = %s、エントリは 1 つ", formatSources(c.Sources))
						}
						w := c.Sources[0].UsageWindow
						var got time.Time
						if w != nil {
							got = w.To
							if isFrom {
								got = w.From
							}
						}
						if valid && (w == nil || !got.Equal(want)) {
							t.Errorf("UsageWindow = %+v、%s の期待は %v", w, key, want)
						}
						if !valid && w != nil && !got.IsZero() {
							t.Errorf("解釈できない %s が時刻 %v になった", key, got)
						}
					}}))
				}
			}
		}
	}
	return cases
}

// --- パスフィールド(§6.2): 6 つ × 書き方 × リストの位置 ---

func pathFieldCases() []consumerCase {
	forms := []struct{ name, prefix, file string }{
		{"relative", "../t/", "%s.md"},
		{"root", "/p/t/", "%s.md"},
		{"relative-percent-encoded", "../t/", "%s%%20x.md"},
		{"root-percent-encoded", "/p/t/", "%s%%20x.md"},
	}
	const subject = "p/q/subject"
	acBase := func(field, value string) []string {
		lines := []string{"type: Attested Computation", "runtime: bigquery",
			"executor:\n  resource: /run.md", "attester:\n  resource: /check.py"}
		switch field {
		case "executor.resource":
			lines[2] = "executor:\n  resource: " + value
		case "attester.resource":
			lines[3] = "attester:\n  resource: " + value
		case "computation":
			lines = append(lines, "computation: "+value)
		}
		return lines
	}
	var cases []consumerCase
	for _, field := range pathFields {
		positions := []string{"only"}
		if field == "sources[].resource" {
			positions = []string{"first", "not-first", "bare-mapping"}
		}
		for _, f := range forms {
			for _, pos := range positions {
				name := slug(field) + "-" + f.name + "-" + pos
				other := name + "-other"
				fileOf := func(n string) string { return fmt.Sprintf(f.file, n) }
				targetFile := "p/t/" + strings.ReplaceAll(fileOf(name), "%20", " ")
				otherFile := "p/t/" + strings.ReplaceAll(fileOf(other), "%20", " ")
				value := f.prefix + fileOf(name)
				otherValue := f.prefix + fileOf(other)
				files := map[string]string{
					targetFile: conceptOnly,
					"run.md":   "# Run\n", "check.py": "# 資産\n",
				}
				want := []string{strings.TrimSuffix(targetFile, ".md")}
				var lines []string
				switch field {
				case "resource":
					lines = []string{"type: Reference", "resource: " + value}
				case "superseded_by":
					lines = []string{"type: Reference", "status: deprecated", "superseded_by: " + value}
				case "sources[].resource":
					switch pos {
					case "first":
						lines = []string{"type: Reference", "sources:\n  - resource: " + value + "\n  - resource: " + otherValue}
					case "not-first":
						lines = []string{"type: Reference", "sources:\n  - resource: " + otherValue + "\n  - resource: " + value}
					case "bare-mapping":
						lines = []string{"type: Reference", "sources: { resource: " + value + " }"}
					}
					if pos != "bare-mapping" {
						files[otherFile] = conceptOnly
						want = append(want, strings.TrimSuffix(otherFile, ".md"))
					}
				default:
					lines = acBase(field, value)
				}
				files[subject+".md"] = fmDoc("\n# Computation\n\n```sql\nSELECT 1\n```\n", lines...)
				exp := []expectation{edgesFrom{subject, want}}
				if field == "computation" {
					exp = append(exp, computationIs{subject, &Computation{Path: targetFile, Code: strings.TrimRight(conceptOnly, "\n")}})
				}
				cases = append(cases, mcase("path-field", "§6.2/path-field/"+slug(field)+"/"+f.name+"/"+pos, files, exp...))
			}
		}
	}
	return cases
}

// --- 値の形(§11.2 規則 1、2): フィールド × 値の形 ---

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
		// status(§5.4)
		add("status", a.name, map[string]string{"s.md": fmDoc("", "type: Reference", kv("status", a.yaml))}, statusIs{s, "stable"})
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
		add("executor", a.name, withAC(map[string]string{"s.md": acDoc(map[string]string{"executor": a.yaml})}),
			receiptIs{s, nil}, attestableIs{s, true})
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
	// 欠落でない値(対照。欠落の結果と区別できることを確かめる)
	add("type", "string", map[string]string{"s.md": fmDoc("", "type: Whatever Kind")}, typeIs{s, "Whatever Kind"})
	for _, st := range []string{"draft", "stable", "deprecated", "retired"} {
		add("status", st, map[string]string{"s.md": fmDoc("", "type: Reference", "status: "+st)}, statusIs{s, st})
	}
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
	for _, rt := range []string{"bigquery", "spark-sql-v9"} {
		add("runtime", rt, withAC(map[string]string{"s.md": acDoc(map[string]string{"runtime": rt})}), attestableIs{s, true}, runtimeIs{s, rt})
	}
	add("computation", "path", withAC(map[string]string{"s.md": acDoc(map[string]string{"computation": "lib/q.sql"})}),
		computationIs{s, &Computation{Path: "lib/q.sql", Code: "SELECT 'file'"}})
	add("parameters", "bare-mapping", withAC(map[string]string{"s.md": acDoc(map[string]string{"parameters": "{ name: year, type: integer, required: true }"})}),
		paramsAre{s, []Parameter{{Name: "year", Type: "integer", Required: true}}})
	add("parameters", "list", withAC(map[string]string{"s.md": acDoc(map[string]string{
		"parameters": "\n  - { name: year, type: integer, required: true }\n  - { name: region, type: STRUCT<a INT64>, required: false }\n  - { name: q, type: string }"})}),
		paramsAre{s, []Parameter{{Name: "year", Type: "integer", Required: true}, {Name: "region", Type: "STRUCT<a INT64>"}, {Name: "q", Type: "string"}}})
	add("executor-receipt", "list", withAC(map[string]string{"s.md": acDoc(nil)}), receiptIs{s, []string{"job_id", "executed_sql"}})
	for _, n := range []struct {
		name, yaml string
		want       int64
	}{{"decimal", "5000", 5000}, {"leading-zero-is-decimal", "014", 14}, {"octal", "0o14", 12}, {"hex", "0x1F", 31}, {"plus-sign", "+7", 7}} {
		add("sources-usage-count", n.name, map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    usage_count: "+n.yaml)},
			sourcesAre{s, []Source{{Resource: "https://example.com/s", UsageCount: i64(n.want)}}})
	}
	return cases
}

// --- 拡張キー(§4.1): 仕様が定義するマッピングすべてで、拡張キーがあっても値を読める ---

func extensionKeyCases() []consumerCase {
	x := "x-acme-k: { nested: [1, 2], s: v }"
	s := "s"
	rows := []struct {
		at    string
		files map[string]string
		exp   []expectation
	}{
		{"top-level", map[string]string{"s.md": fmDoc("", "type: Reference", x, "tags: [a]")}, []expectation{typeIs{s, "Reference"}, tagsAre{s, []string{"a"}}}},
		{"sources-entry", map[string]string{"s.md": fmDoc("", "type: Reference", "sources:\n  - resource: https://example.com/s\n    "+x)},
			[]expectation{sourcesAre{s, []Source{{Resource: "https://example.com/s"}}}}},
		{"sources-entry-usage-window", map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    usage_count: 2\n    usage_window: { from: \"2026-06-01\", to: \"2026-06-30\", "+x+" }")},
			[]expectation{sourcesAre{s, []Source{{Resource: "https://example.com/s", UsageCount: i64(2), UsageWindow: juneWindow}}}}},
		{"usage-window", map[string]string{"s.md": fmDoc("", "type: Reference",
			"sources:\n  - resource: https://example.com/s\n    usage_count: 2", "usage_window: { from: \"2026-06-01\", to: \"2026-06-30\", "+x+" }")},
			[]expectation{sourcesAre{s, []Source{{Resource: "https://example.com/s", UsageCount: i64(2), UsageWindow: juneWindow}}}}},
		{"generated", map[string]string{"s.md": fmDoc("", "type: Reference", "generated: { by: agent/1.0, at: \"2026-06-25T00:00:00Z\", "+x+" }",
			`verified: [{ by: "human:a", at: "2026-06-24T00:00:00Z" }]`)}, []expectation{tierIs{s, Unverified}}},
		{"verified-entry", map[string]string{"s.md": fmDoc("", "type: Reference", `verified: [{ by: "human:a", at: "2026-06-24T00:00:00Z", `+x+` }]`)},
			[]expectation{tierIs{s, HumanReviewed}}},
		{"parameters-entry", withAC(map[string]string{"s.md": acDoc(map[string]string{"parameters": "\n  - { name: y, type: integer, " + x + " }"})}),
			[]expectation{paramsAre{s, []Parameter{{Name: "y", Type: "integer"}}}}},
		{"executor", withAC(map[string]string{"s.md": acDoc(map[string]string{"executor": "\n  resource: t.md\n  receipt: [job_id]\n  " + x}), "t.md": conceptOnly}),
			[]expectation{receiptIs{s, []string{"job_id"}}, edgesFrom{s, []string{"t"}}}},
		{"attester", withAC(map[string]string{"s.md": acDoc(map[string]string{"attester": "\n  resource: /check.py\n  " + x})}),
			[]expectation{attestableIs{s, true}}},
	}
	var cases []consumerCase
	for _, r := range rows {
		cases = append(cases, mcase("extension-key", "§4.1/extension-key/"+r.at, r.files, r.exp...))
	}
	return cases
}

// --- REQUIRED のキー(§11.2 規則 3): キー × 欠落の形 × 位置 ---

// positions は、無視される要素を置く位置。単独、有効な要素の前、有効な要素の後。
var positions = []string{"alone", "before-valid", "after-valid"}

func arrange(pos, ignored, valid string) []string {
	switch pos {
	case "alone":
		return []string{ignored}
	case "before-valid":
		return []string{ignored, valid}
	}
	return []string{valid, ignored}
}

func listYAML(items []string) string {
	return "\n  - " + strings.Join(items, "\n  - ")
}

func requiredKeyCases() []consumerCase {
	var cases []consumerCase
	s := "s"
	for _, a := range absentShapes {
		for _, pos := range positions {
			id := func(key string) string { return "§11.2/required-key/" + slug(key) + "/" + a.name + "/" + pos }
			// sources[].resource: エントリを無視する。有効なエントリは概念を指し、辺になる
			items := trimEmptyKV(arrange(pos, "{ id: ignored, title: x, "+kv("resource", a.yaml)+" }", "{ id: valid, resource: t.md }"))
			want := []Source{{ID: "valid", Resource: "t.md"}}
			edges := []string{"t"}
			if pos == "alone" {
				want, edges = nil, nil
			}
			cases = append(cases, mcase("required-key", id("sources[].resource"), map[string]string{
				"s.md": fmDoc("", "type: Reference", "sources:"+listYAML(items)), "t.md": conceptOnly,
			}, sourcesAre{s, want}, edgesFrom{s, edges}))
			// verified[].by: 無視する。有効な事象は human
			items = trimEmptyKV(arrange(pos, `{ at: "2026-06-25T00:00:00Z", `+kv("by", a.yaml)+" }", `{ by: "human:a", at: "2026-06-25T00:00:00Z" }`))
			wantTier := HumanReviewed
			if pos == "alone" {
				wantTier = Unverified
			}
			cases = append(cases, mcase("required-key", id("verified[].by"), map[string]string{
				"s.md": fmDoc("", "type: Reference", "verified:"+listYAML(items)),
			}, tierIs{s, wantTier}))
			// verified[].at: 無視する(数えれば human になる)。有効な事象は process
			items = trimEmptyKV(arrange(pos, `{ by: "human:a", `+kv("at", a.yaml)+" }", `{ by: "process:p", at: "2026-06-25T00:00:00Z" }`))
			wantTier = MachineConfirmed
			if pos == "alone" {
				wantTier = Unverified
			}
			cases = append(cases, mcase("required-key", id("verified[].at"), map[string]string{
				"s.md": fmDoc("", "type: Reference", "verified:"+listYAML(items)),
			}, tierIs{s, wantTier}))
			// parameters[].name、parameters[].type: エントリを無視する
			for _, k := range []string{"name", "type"} {
				ignored := "{ type: integer, " + kv("name", a.yaml) + " }"
				if k == "type" {
					ignored = "{ name: ignored, " + kv("type", a.yaml) + " }"
				}
				items = trimEmptyKV(arrange(pos, ignored, "{ name: valid, type: string }"))
				wantP := []Parameter{{Name: "valid", Type: "string"}}
				if pos == "alone" {
					wantP = nil
				}
				cases = append(cases, mcase("required-key", id("parameters[]."+k), withAC(map[string]string{
					"s.md": acDoc(map[string]string{"parameters": listYAML(items)}),
				}), paramsAre{s, wantP}))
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

// --- current でない事象(§5.3): 種類 × 位置 ---

func nonCurrentEventCases() []consumerCase {
	gen := `generated: { by: agent/1.0, at: "2026-06-20T00:00:00Z" }`
	kinds := []struct {
		name, event string
		// companion は位置 before/after で並べる有効な事象と、そのときのティア。
		// 無視される事象を数えるとティアが変わるように選ぶ。
		companion string
		withTier  TrustTier
	}{
		{"older-process", `{ by: "process:p", at: "2026-06-19T23:59:59Z" }`, `{ by: "human:a", at: "2026-06-21T00:00:00Z" }`, HumanReviewed},
		{"older-human", `{ by: "human:a", at: "2026-06-19T23:59:59Z" }`, `{ by: "process:p", at: "2026-06-21T00:00:00Z" }`, MachineConfirmed},
		{"older-team", `{ by: "team:t", at: "2026-06-19T00:00:00Z" }`, `{ by: "human:a", at: "2026-06-21T00:00:00Z" }`, HumanReviewed},
		{"older-human-native-date", `{ by: "human:a", at: 2026-06-19 }`, `{ by: "process:p", at: 2026-06-21 }`, MachineConfirmed},
		{"human-with-unparseable-at", `{ by: "human:a", at: "2026-06-21T00:00:00" }`, `{ by: "process:p", at: "2026-06-21T00:00:00Z" }`, MachineConfirmed},
	}
	var cases []consumerCase
	for _, k := range kinds {
		for _, pos := range positions {
			want := k.withTier
			if pos == "alone" {
				want = Unverified
			}
			cases = append(cases, mcase("non-current-event", "§5.3/non-current-event/"+k.name+"/"+pos, map[string]string{
				"s.md": fmDoc("", "type: Reference", gen, "verified:"+listYAML(arrange(pos, k.event, k.companion))),
			}, tierIs{"s", want}))
		}
	}
	return cases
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

// --- 見出しのレベル(§10.3): Computation のセクション ---

func headingCases() []consumerCase {
	var cases []consumerCase
	fence := "```sql\nSELECT 'found'\n```\n"
	found := &Computation{Code: "SELECT 'found'"}
	h := func(level int, text string) string { return strings.Repeat("#", level) + " " + text + "\n" }
	for _, l := range atxLevels {
		variants := []struct{ name, heading string }{
			{"plain", h(l, "Computation")},
			{"closing-sequence", strings.TrimSuffix(h(l, "Computation"), "\n") + " " + strings.Repeat("#", l) + "\n"},
			{"indented-3-spaces", "   " + h(l, "Computation")},
		}
		for _, v := range variants {
			cases = append(cases, mcase("heading", fmt.Sprintf("§10.3/heading/level-%d/%s/is-the-computation-section", l, v.name),
				withAC(map[string]string{"s.md": fmDoc("\nIntro.\n\n"+v.heading+"\n"+fence, acLines()...)}),
				computationIs{"s", found}, attestableIs{"s", true}))
		}
		for _, next := range atxLevels {
			body := "\n" + h(l, "Computation") + "\nText.\n\n" + h(next, "Other") + "\n" + fence
			var want *Computation
			label := "ends-the-section"
			if next > l {
				want, label = found, "stays-in-the-section"
			}
			cases = append(cases, mcase("heading", fmt.Sprintf("§10.3/heading/level-%d/next-level-%d/%s", l, next, label),
				withAC(map[string]string{"s.md": fmDoc(body, acLines()...)}),
				computationIs{"s", want}, attestableIs{"s", want != nil}))
		}
	}
	return cases
}

// acLines は静的な契約がそろった Attested Computation の frontmatter の行(本文なし)。
func acLines() []string {
	return []string{"type: Attested Computation", "runtime: bigquery", "executor:\n  resource: /run.md", "attester:\n  resource: /check.py"}
}

// --- YAML の書き方の多様性(§4): どれも YAML 1.2 core schema のマッピング ---

var yamlForms = []struct{ name, fm string }{
	{"block-style", "type: Reference\ntags:\n  - a\n"},
	{"flow-mapping", "{ type: Reference, tags: [a] }\n"},
	{"multi-line-flow-mapping", "{ type: Reference,\n  tags: [a] }\n"},
	{"anchor-on-type", "type: &k Reference\nx-alias: *k\ntags: [a]\n"},
	{"alias-as-type", "x-k: &k Reference\ntype: *k\ntags: [a]\n"},
	{"alias-of-a-list", "x-l: &l [a]\ntype: Reference\ntags: *l\n"},
	{"literal-block-scalar", "type: Reference\ndescription: |\n  line one\n  line two\ntags: [a]\n"},
	{"folded-block-scalar", "type: Reference\ndescription: >-\n  folded\n  text\ntags: [a]\n"},
	{"comments", "# comment\ntype: Reference # trailing\ntags: [a] # more\n"},
	{"quoted-keys", "\"type\": Reference\n'tags': [a]\n"},
	{"explicit-keys", "? type\n: Reference\n? tags\n: [a]\n"},
	{"document-end-marker", "type: Reference\ntags: [a]\n...\n"},
	{"str-tag", "type: !!str Reference\ntags: [!!str a]\n"},
	{"custom-tag-on-extension", "type: Reference\ntags: [a]\nx-k: !custom value\n"},
	{"complex-key-extension", "type: Reference\ntags: [a]\n? [x, y]\n: z\n"},
	{"utf-8-key", "type: Reference\ntags: [a]\n説明: 値\n"},
	{"empty-extension-value", "type: Reference\ntags: [a]\nx-empty:\n"},
	{"double-quoted-escapes", "type: \"Ref\\u0065rence\"\ntags: [\"\\x61\"]\n"},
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
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}
