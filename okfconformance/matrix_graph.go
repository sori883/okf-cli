package okfconformance

import (
	"fmt"
	"slices"
	"strings"
)

// このファイルは層 B の行列のうち、信頼(§5.3)、来歴(§5.1)、パスと辺(§6、§6.2、§6.4)の行列。

// --- 信頼のティア(§5.3): generated の有無 × 事象の形 × 事象の組(順序つき)---

// trustG は信頼の行列の generated.at。
const trustG = `"2026-06-20T12:00:00Z"`

// eventTimes は、generated.at(trustG)に対する事象の at の同値類。current は generated があるときに current か。
// 書き方(オフセット、日付だけ、ネイティブ)を変えても、比べるのは瞬間(§5 That instant)。
var eventTimes = []struct {
	name, at string
	current  bool
}{
	{"later", `"2026-06-21T00:00:00Z"`, true},
	{"equal", `"2026-06-20T12:00:00Z"`, true},
	{"equal-other-offset", `"2026-06-20T21:00:00+09:00"`, true},
	{"later-negative-offset", `"2026-06-20T06:00:00-07:00"`, true},
	{"later-native", `2026-06-20T12:00:01Z`, true},
	{"earlier-positive-offset", `"2026-06-20T20:00:00+09:00"`, false},
	{"earlier-date-only", `"2026-06-20"`, false},
	{"earlier-fraction", `"2026-06-20T11:59:59.999Z"`, false},
	{"unparseable", `"2026-06-21T00:00:00"`, false},
}

// trustEvent は行列の事象 1 つ。
type trustEvent struct {
	name, yaml string
	human      bool
	current    bool // generated があるとき
}

// trustEvents は、事象の同値類(アクターの類 × at の類)と、無視される事象(by か at がない)。
// human でないアクターは nonHumanActors を順に使う。
func trustEvents() []trustEvent {
	var out []trustEvent
	for i, tm := range eventTimes {
		out = append(out,
			trustEvent{"human-" + tm.name, `{ by: "human:a", at: ` + tm.at + ` }`, true, tm.current},
			trustEvent{"non-human-" + tm.name, fmt.Sprintf(`{ by: %q, at: %s }`, nonHumanActors[i%len(nonHumanActors)].actor, tm.at), false, tm.current},
		)
	}
	out = append(out,
		trustEvent{"human-without-at", `{ by: "human:a" }`, true, false},
		trustEvent{"without-by", `{ at: "2026-06-21T00:00:00Z" }`, false, false},
	)
	return out
}

// trustPairClasses は、事象の組に使う事象の類。at の書き方(オフセット、日付だけ、ネイティブ)の違いは
// 事象 1 つのセルで試すので、組では規則を分ける類だけを残す: human か、at が後(2026-06-21)か
// 前(2026-06-20T11:59:59.999Z)か、無視される事象(at がない human、by がない事象)か。
// human どうし・human でないものどうしの後は同じ瞬間なので、同時刻の組も含まれる。
var trustPairClasses = []string{
	"human-later", "human-earlier-fraction",
	"non-human-later", "non-human-earlier-fraction",
	"human-without-at", "without-by",
}

// trustPairClassesWithGenerated は、generated があるときだけ組に足す類(at を解釈できない事象)。
// generated がないときの解釈できない at は skippedCells のとおり作らない。
var trustPairClassesWithGenerated = []string{"human-unparseable", "non-human-unparseable"}

// trustPairEvents は trustEvents の中から、組に使う類の事象を表の順に返す。
func trustPairEvents(evs []trustEvent, generated bool) []trustEvent {
	names := slices.Clone(trustPairClasses)
	if generated {
		names = append(names, trustPairClassesWithGenerated...)
	}
	var out []trustEvent
	for _, name := range names {
		i := slices.IndexFunc(evs, func(e trustEvent) bool { return e.name == name })
		if i < 0 {
			panic("trustPairClasses: 事象の類がない: " + name)
		}
		out = append(out, evs[i])
	}
	return out
}

// trustOracle は §5.3 の規則そのもの: current な human の事象があれば human-reviewed、
// current な事象があれば machine-confirmed、なければ unverified。
func trustOracle(evs []trustEvent, generated bool) TrustTier {
	tier := Unverified
	for _, e := range evs {
		cur := e.current
		if !generated {
			cur = !strings.HasSuffix(e.name, "without-at") && e.name != "without-by" && !strings.HasSuffix(e.name, "unparseable")
		}
		switch {
		case !cur:
		case e.human:
			return HumanReviewed
		default:
			tier = MachineConfirmed
		}
	}
	return tier
}

func trustCases() []consumerCase {
	gen := "generated: { by: agent/1.0, at: " + trustG + " }"
	evs := trustEvents()
	var cases []consumerCase
	add := func(id string, generated bool, verified string, list []trustEvent, pre ...string) {
		g := ""
		if generated {
			g = gen
		}
		lines := append(append([]string{"type: Reference"}, pre...), g, "verified:"+verified)
		cases = append(cases, mcase("trust", id, map[string]string{"s.md": fmDoc("", lines...)},
			tierIs{"s", trustOracle(list, generated)}))
	}
	for _, generated := range []bool{true, false} {
		gname := map[bool]string{true: "with-generated", false: "without-generated"}[generated]
		for _, e := range evs {
			if !generated && strings.HasSuffix(e.name, "unparseable") {
				continue // skippedCells
			}
			add("§5.3/trust/"+gname+"/single/"+e.name+"/list", generated, listYAML([]string{e.yaml}), []trustEvent{e})
			add("§5.3/trust/"+gname+"/single/"+e.name+"/bare-mapping", generated, " "+e.yaml, []trustEvent{e})
			add("§5.3/trust/"+gname+"/single/"+e.name+"/alias-of-the-event", generated,
				listYAML([]string{"*e1"}), []trustEvent{e}, "x-anchor: &e1 "+e.yaml)
		}
		// 順序つきの組(類の全組み合わせ): 集約が最初の事象や最後の事象で決まらないことを確かめる。
		// generated がなければ有効な事象はすべて current なので、ティアは at の前後に関係なく
		// human の事象が 1 つでもあるかで決まる。最新の事象だけで決める実装はここで落ちる。
		pairEvs := trustPairEvents(evs, generated)
		for _, a := range pairEvs {
			for _, b := range pairEvs {
				add("§5.3/trust/"+gname+"/pair/"+a.name+"/then/"+b.name, generated,
					listYAML([]string{a.yaml, b.yaml}), []trustEvent{a, b})
			}
		}
	}
	return cases
}

// --- パスフィールド(§6、§6.2): フィールド × 起点 × 名前の類 × 後ろ × 版 × 位置(pairwise)---

// pathBases はパスフィールドの値の起点(§6 規則 2、3)。
var pathBases = []struct{ name, prefix string }{
	{"relative", "../t/"},
	{"root", "/p/t/"},
	{"dot-relative", "./../t/"},
}

// refChannels は値が §6 の規則で解決される経路。6 つのパスフィールドと、2 つのリンクの書き方
// (§6: Links (§6.1) and path fields (§6.2) refer to other files with the same rules)。
var refChannels = append(slices.Clone(pathFields), "link", "reference-link")

// pathFieldBody は経路 field がリンクのとき、value を指す本文。
func pathFieldBody(field, value string) string {
	body := "\n# Computation\n\n```sql\nSELECT 1\n```\n"
	switch field {
	case "link":
		return "\nSee [x](" + value + ").\n" + body
	case "reference-link":
		return "\nSee [x][r].\n\n[r]: " + value + "\n" + body
	}
	return body
}

// pathFieldDoc はパスフィールド field に value を置いた、概念 p/q/s の frontmatter の行。
// sources[].resource では位置 pos に置き、ほかの位置には other を置く。リンクの経路では frontmatter に置かない。
func pathFieldDoc(field, value, pos, other string) []string {
	ac := []string{"type: Attested Computation", "runtime: bigquery", "executor:\n  resource: /run.md", "attester:\n  resource: /check.py"}
	switch field {
	case "link", "reference-link":
		return []string{"type: Reference"}
	case "resource":
		return []string{"type: Reference", "resource: " + value}
	case "superseded_by":
		return []string{"type: Reference", "status: deprecated", "superseded_by: " + value}
	case "sources[].resource":
		switch pos {
		case "first":
			return []string{"type: Reference", "sources:\n  - resource: " + value + "\n  - resource: " + other}
		case "not-first":
			return []string{"type: Reference", "sources:\n  - resource: " + other + "\n  - resource: " + value}
		}
		return []string{"type: Reference", "sources:\n  resource: " + value}
	case "executor.resource":
		ac[2] = "executor:\n  resource: " + value
	case "attester.resource":
		ac[3] = "attester:\n  resource: " + value
	case "computation":
		ac = append(ac, "computation: "+value)
	}
	return ac
}

func pathFieldCases() []consumerCase {
	const subject = "p/q/s"
	var cases []consumerCase
	for _, field := range refChannels {
		poss := []string{"only"}
		if field == "sources[].resource" {
			poss = []string{"first", "not-first", "bare-mapping"}
		}
		for _, row := range pairwise(len(pathBases), len(pathNameClasses), len(pathSuffixes), len(bundleVersions), len(poss)) {
			base, nc, suf, ver, pos := pathBases[row[0]], pathNameClasses[row[1]], pathSuffixes[row[2]], bundleVersions[row[3]], poss[row[4]]
			target := "p/t/" + nc.file
			value := base.prefix + nc.enc + suf.s
			files := map[string]string{
				target:     "---\ntype: Reference\n---\nTARGET\n",
				"p/t/o.md": conceptOnly,
				"run.md":   "# Run\n", "check.py": "# 資産\n",
				"index.md": ver.index,
			}
			want := []string{strings.TrimSuffix(target, ".md")}
			if field == "sources[].resource" && pos != "bare-mapping" {
				want = append(want, "p/t/o")
			}
			files[subject+".md"] = fmDoc(pathFieldBody(field, value), pathFieldDoc(field, value, pos, "../t/o.md")...)
			exp := []expectation{edgesFrom{subject, want}}
			if field == "computation" {
				exp = append(exp, computationIs{subject, &Computation{Path: target, Code: "---\ntype: Reference\n---\nTARGET"}})
			}
			id := fmt.Sprintf("§6.2/path-field/%s/%s/%s/%s/%s/%s", slug(field), base.name, nc.name, suf.name, ver.name, pos)
			cases = append(cases, mcase("path-field", id, files, exp...))
		}
	}
	// URI スキームを持つ値は絶対 URL で、バンドルの中のファイルを指さない(§6 規則 1)。
	// ファイル名がスキームの後ろの部分と同じファイルを置いて、ローカルのパスとして読まないことを確かめる。
	for _, field := range refChannels {
		for _, u := range uriSchemeValues {
			files := map[string]string{
				"p/q/x.md": conceptOnly, "p/q/t.md": conceptOnly, "p/q/key.md": conceptOnly,
				"run.md": "# Run\n", "check.py": "# 資産\n",
			}
			files[subject+".md"] = fmDoc(pathFieldBody(field, u.ref), pathFieldDoc(field, u.ref, "bare-mapping", "")...)
			cases = append(cases, mcase("path-field", "§6.2/path-field/"+slug(field)+"/uri-scheme/"+u.name+"/is-not-an-edge",
				files, edgesFrom{subject, nil}))
		}
	}
	return cases
}

// --- 解決(§6): 起点 × 値の類 × 後ろ(全組み合わせ)、URI スキーム ---

// resolveFroms は解決の起点のファイル。
var resolveFroms = []struct{ name, from, dir string }{
	{"from-root", "b.md", ""},
	{"from-nested", "a/b.md", "a/"},
	{"from-deep", "a/c/b.md", "a/c/"},
}

func resolveMatrixCases() []resolveCase {
	var cases []resolveCase
	for _, f := range resolveFroms {
		for _, nc := range pathNameClasses {
			for _, suf := range pathSuffixes {
				for _, base := range []struct{ name, prefix, dir string }{{"relative", "", f.dir}, {"root", "/r/", "r/"}} {
					cases = append(cases, resolveCase{
						id:     fmt.Sprintf("§6/resolve/%s/%s/%s/%s", f.name, base.name, nc.name, suf.name),
						from:   f.from,
						ref:    base.prefix + nc.enc + suf.s,
						want:   Resolution{Kind: ResolvedInBundle, Path: base.dir + nc.file},
						matrix: "resolve",
					})
				}
			}
		}
		for _, u := range uriSchemeValues {
			cases = append(cases, resolveCase{
				id: "§6/resolve/" + f.name + "/uri-scheme/" + u.name, from: f.from, ref: u.ref,
				want: Resolution{Kind: ResolvedURL}, matrix: "resolve",
			})
		}
	}
	return cases
}

// --- 辺の経路(§6.4): 辺になる経路の組 × 辺にならないおとり ---

// graphChannels は辺になる経路。リンク(§6.1)と 6 つのパスフィールド(§6.2)。
var graphChannels = []string{"body-link", "reference-link", "resource", "sources[].resource", "computation", "executor.resource", "attester.resource", "superseded_by"}

// graphDecoys は辺にならない値(仕様外のキーの中の resource、仕様のキーでもパスフィールドでないもの、画像、コード)。
var graphDecoys = struct {
	lines []string
	body  string
}{
	lines: []string{
		"x-acme-meta: { resource: d1.md }",
		"x-acme-resource: d2.md",
		`verified: [{ by: "human:a", at: "2026-06-21T00:00:00Z", resource: d3.md }]`,
		`generated: { by: agent/1.0, at: "2026-06-20T00:00:00Z", resource: d4.md }`,
		"parameters: [{ name: p, type: string, resource: d5.md }]",
		"title: d6.md",
	},
	body: "![img](d7.md)\n\n`[code](d8.md)`\n\n[[d9]]\n",
}

func graphChannelDoc(chosen []string) (lines []string, body string, want []string) {
	exec, att := "/run.md", "/check.py"
	body = "\n" + graphDecoys.body + "\n"
	for _, ch := range chosen {
		target := "c-" + slug(strings.ReplaceAll(ch, ".", "-")) + ".md"
		want = append(want, "g/"+strings.TrimSuffix(target, ".md"))
		switch ch {
		case "body-link":
			body += "See [x](" + target + ").\n\n"
		case "reference-link":
			body += "See [ref].\n\n[ref]: " + target + "\n\n"
		case "resource":
			lines = append(lines, "resource: "+target)
		case "sources[].resource":
			lines = append(lines, "sources: [{ resource: "+target+" }]")
		case "computation":
			lines = append(lines, "computation: "+target)
		case "executor.resource":
			exec = target
		case "attester.resource":
			att = target
		case "superseded_by":
			lines = append(lines, "status: deprecated", "superseded_by: "+target)
		}
	}
	lines = append([]string{"type: Attested Computation", "runtime: bigquery",
		"executor:\n  resource: " + exec, "attester:\n  resource: " + att}, lines...)
	lines = append(lines, graphDecoys.lines...)
	body += "# Computation\n\n```sql\nSELECT 1\n```\n"
	return lines, body, want
}

func graphChannelCases() []consumerCase {
	files := func() map[string]string {
		m := map[string]string{"run.md": "# Run\n", "check.py": "# 資産\n"}
		for _, ch := range graphChannels {
			m["g/c-"+slug(strings.ReplaceAll(ch, ".", "-"))+".md"] = conceptOnly
		}
		for i := 1; i <= 9; i++ {
			m[fmt.Sprintf("g/d%d.md", i)] = conceptOnly
		}
		m["g/d9.md"] = conceptOnly
		return m
	}
	var cases []consumerCase
	var sets [][]string
	sets = append(sets, nil)
	for i, a := range graphChannels {
		sets = append(sets, []string{a})
		for _, b := range graphChannels[i+1:] {
			sets = append(sets, []string{a, b})
		}
	}
	sets = append(sets, graphChannels)
	for _, set := range sets {
		lines, body, want := graphChannelDoc(set)
		m := files()
		m["g/s.md"] = fmDoc(body, lines...)
		name := "none"
		if len(set) > 0 {
			name = strings.Join(mapSlice(set, slug), "/and/")
		}
		if len(set) == len(graphChannels) {
			name = "all"
		}
		cases = append(cases, mcase("graph-channel", "§6.4/graph-channel/"+name, m, edgesFrom{"g/s", want}))
	}
	return cases
}

func mapSlice(in []string, f func(string) string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}

// --- sources のエントリ(§5.1): resource の種類 × id × usage_count × エントリの書き方 ---

var sourceResources = []struct {
	name, value, resource string
	edge                  string
}{
	{"url", "https://example.com/s", "https://example.com/s", ""},
	{"internal-relative", "t.md", "t.md", "t"},
	{"internal-root", "/t.md", "/t.md", "t"},
	{"internal-non-concept", "asset.csv", "asset.csv", ""},
	{"scope-descriptor", `"all queries in BigQuery project X"`, "all queries in BigQuery project X", ""},
}

var sourceUsageCounts = []struct {
	name, yaml string
	want       *int64
}{
	{"no-usage-count", "", nil},
	{"usage-count-zero", "0", i64(0)},
	{"usage-count-positive", "5000", i64(5000)},
}

// entryForms はリストのエントリ(マッピング)の書き方。render は 1 つのエントリのフローのマッピング m を、
// フィールド f の値の行にする(必要なら x-anchor の行を加える)。
var entryForms = []struct {
	name   string
	render func(f, m string) []string
}{
	{"flow-list", func(f, m string) []string { return []string{f + ": [" + m + "]"} }},
	{"block-list", func(f, m string) []string { return []string{f + ":\n  - " + m} }},
	{"bare-mapping", func(f, m string) []string { return []string{f + ": " + m} }},
	{"alias-of-an-entry", func(f, m string) []string { return []string{"x-anchor: &en " + m, f + ": [*en]"} }},
	{"alias-of-the-list", func(f, m string) []string { return []string{"x-anchor: &ls [" + m + "]", f + ": *ls"} }},
	{"alias-of-a-bare-mapping", func(f, m string) []string { return []string{"x-anchor: &bm " + m, f + ": *bm"} }},
}

func sourceEntryCases() []consumerCase {
	var cases []consumerCase
	// 4 つの次元は互いに独立なので、全組み合わせではなく pairwise にする。
	for _, row := range pairwise(len(sourceResources), 2, len(sourceUsageCounts), len(entryForms)) {
		r, idPresent, uc, form := sourceResources[row[0]], row[1] == 0, sourceUsageCounts[row[2]], entryForms[row[3]]
		parts := []string{"resource: " + r.value}
		want := Source{Resource: r.resource, UsageCount: uc.want}
		idName := "without-id"
		if idPresent {
			parts = append(parts, "id: src")
			want.ID, idName = "src", "with-id"
		}
		if uc.yaml != "" {
			parts = append(parts, "usage_count: "+uc.yaml)
		}
		var edges []string
		if r.edge != "" {
			edges = []string{r.edge}
		}
		lines := append([]string{"type: Reference"}, form.render("sources", "{ "+strings.Join(parts, ", ")+" }")...)
		cases = append(cases, mcase("source-entry", fmt.Sprintf("§5.1/source-entry/%s/%s/%s/%s", r.name, idName, uc.name, form.name),
			map[string]string{"s.md": fmDoc("", lines...), "t.md": conceptOnly, "asset.csv": "a,b\n"},
			sourcesAre{"s", []Source{want}}, edgesFrom{"s", edges}))
	}
	// 同じ resource のエントリが複数あっても、エントリはそれぞれ残る(§5.1 はエントリをまとめる規則を持たない)。
	for _, ids := range []struct{ name, a, b string }{{"different-ids", "id: a, ", "id: b, "}, {"one-without-id", "id: a, ", ""}} {
		cases = append(cases, mcase("source-entry", "§5.1/source-entry/same-resource/"+ids.name,
			map[string]string{"s.md": fmDoc("", "type: Reference",
				"sources:\n  - { "+ids.a+"resource: t.md, usage_count: 1 }\n  - { "+ids.b+"resource: t.md, usage_count: 2 }"), "t.md": conceptOnly},
			sourcesAre{"s", []Source{
				{ID: strings.TrimSuffix(strings.TrimPrefix(ids.a, "id: "), ", "), Resource: "t.md", UsageCount: i64(1)},
				{ID: strings.TrimSuffix(strings.TrimPrefix(ids.b, "id: "), ", "), Resource: "t.md", UsageCount: i64(2)},
			}}, edgesFrom{"s", []string{"t"}}))
	}
	// verified と parameters のエントリの書き方
	for _, form := range entryForms {
		cases = append(cases,
			mcase("source-entry", "§5.2/entry-form/verified/"+form.name, map[string]string{
				"s.md": fmDoc("", append([]string{"type: Reference"}, form.render("verified", `{ by: "human:a", at: "2026-06-21T00:00:00Z" }`)...)...),
			}, tierIs{"s", HumanReviewed}),
			mcase("source-entry", "§10.2/entry-form/parameters/"+form.name, withAC(map[string]string{
				"s.md": fmDoc("\n# Computation\n\n```sql\nSELECT 1\n```\n", append(acLines(), form.render("parameters", "{ name: year, type: integer, required: true }")...)...),
			}), paramsAre{"s", []Parameter{{Name: "year", Type: "integer", Required: true}}}),
		)
	}
	return cases
}

// --- usage_window(§5.1、§11.2): エントリの window × トップレベルの window × 兄弟のエントリ ---

func windowCases() []consumerCase {
	julyWindow := &Window{From: mustTime("2026-07-01T00:00:00Z"), To: mustTime("2026-07-31T00:00:00Z")}
	entryWindows := []struct {
		name, yaml string
		want       *Window // nil ならトップレベルを使う
	}{
		{"valid-entry-window", `{ from: "2026-07-01", to: "2026-07-31" }`, julyWindow},
	}
	for _, a := range absentShapes {
		entryWindows = append(entryWindows, struct {
			name, yaml string
			want       *Window
		}{"entry-window-" + a.name, a.yaml, nil})
	}
	tops := []struct {
		name, yaml string
		want       *Window
	}{
		{"top-level-window", `{ from: "2026-06-01", to: "2026-06-30" }`, juneWindow},
		{"no-top-level-window", "", nil},
	}
	var cases []consumerCase
	for _, ew := range entryWindows {
		for _, top := range tops {
			for _, sib := range []bool{false, true} {
				entry := "{ id: e, resource: https://example.com/e, usage_count: 1"
				if ew.yaml != "" {
					entry += ", usage_window: " + ew.yaml
				}
				entry += " }"
				items := []string{entry}
				want := ew.want
				if want == nil {
					want = top.want
				}
				srcs := []Source{{ID: "e", Resource: "https://example.com/e", UsageCount: i64(1), UsageWindow: want}}
				sibName := "alone"
				if sib {
					items = append(items, "{ id: o, resource: https://example.com/o, usage_count: 2 }")
					srcs = append(srcs, Source{ID: "o", Resource: "https://example.com/o", UsageCount: i64(2), UsageWindow: top.want})
					sibName = "with-sibling-without-window"
				}
				cases = append(cases, mcase("usage-window", "§5.1/usage-window/"+ew.name+"/"+top.name+"/"+sibName,
					map[string]string{"s.md": fmDoc("", "type: Reference", "sources:"+listYAML(items), kv("usage_window", top.yaml))},
					sourcesAre{"s", srcs}))
			}
		}
	}
	return cases
}
