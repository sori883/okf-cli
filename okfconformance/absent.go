package okfconformance

import "fmt"

// このファイルは §11.2 規則 1(null、空文字列、空リストは欠落と同じ)を、
// フィールドごとに表駆動で確かめるためのフィクスチャとケースを作る。

// absentValues は欠落と同じに扱う 3 つの値(ファイル名に使う名前 → YAML の表記)。
var absentValues = []struct{ name, yaml string }{
	{"null", "null"},
	{"empty-string", `""`},
	{"empty-list", "[]"},
}

// absentACBase は attest の静的な契約がそろった概念の frontmatter(type を除く)。
// field のキーだけを差し替えて使う。
var absentACFields = []struct{ key, value string }{
	{"runtime", "bigquery"},
	{"executor", "\n  resource: /run.md\n  receipt: [job_id]"},
	{"attester", "\n  resource: /check.py"},
}

const absentInlineBody = "\n# Computation\n\n```sql\nSELECT 'inline'\n```\n"

// absentAC は field の値を value にした attested computation の内容を返す。
// field が runtime、executor、attester のどれでもなければ、そのキーを足す。
func absentAC(field, value string) string {
	fm := "---\ntype: Attested Computation\n"
	replaced := false
	for _, f := range absentACFields {
		v := f.value
		if f.key == field {
			v, replaced = " "+value, true
		} else if v[0] != '\n' {
			v = " " + v
		}
		fm += f.key + ":" + v + "\n"
	}
	if !replaced && field != "" {
		fm += field + ": " + value + "\n"
	}
	return fm + "---\n" + absentInlineBody
}

// absentValuesFixture は欠落値のフィクスチャ。
var absentValuesFixture = func() fixture {
	files := map[string]string{
		"index.md":         "---\nokf_version: \"0.3\"\n---\n\n# Concepts\n\n* [Baseline](ac-baseline.md) - 欠落値のフィクスチャ。\n",
		"run.md":           "# Run\n",
		"check.py":         "# 資産\n",
		"ac-baseline.md":   absentAC("", ""),
		"verified-only.md": "---\ntype: Reference\nverified: [{ by: \"human:ahormati\", at: \"2020-01-01T00:00:00Z\" }]\n---\n",
	}
	for _, v := range absentValues {
		files["type-"+v.name+".md"] = "---\ntype: " + v.yaml + "\ntitle: type が欠落と同じ\n---\n"
		files["status-"+v.name+".md"] = "---\ntype: Reference\nstatus: " + v.yaml + "\n---\n"
		files["sources-"+v.name+".md"] = "---\ntype: Reference\nsources: " + v.yaml + "\n---\n"
		files["parameters-"+v.name+".md"] = "---\ntype: Reference\nparameters: " + v.yaml + "\n---\n"
		files["generated-"+v.name+".md"] = "---\ntype: Reference\ngenerated: " + v.yaml +
			"\nverified: [{ by: \"human:ahormati\", at: \"2020-01-01T00:00:00Z\" }]\n---\n"
		files["runtime-"+v.name+".md"] = absentAC("runtime", v.yaml)
		files["attester-"+v.name+".md"] = absentAC("attester", v.yaml)
		files["computation-"+v.name+".md"] = absentAC("computation", v.yaml)
	}
	return fixture{files: files}
}()

// absentEquivalenceCases は フィールドごとに 1 件のケースを作る。
func absentEquivalenceCases() []consumerCase {
	type field struct {
		name   string
		expect func(id string) []expectation
		extra  []expectation
	}
	fields := []field{
		{name: "type", expect: func(id string) []expectation { return []expectation{notConcepts{id}} }},
		{name: "status", expect: func(id string) []expectation { return []expectation{statusIs{id, "stable"}} }},
		{name: "sources", expect: func(id string) []expectation { return []expectation{sourcesAre{id, nil}} }},
		{name: "parameters", expect: func(id string) []expectation { return []expectation{paramsAre{id, nil}} }},
		{name: "generated", expect: func(id string) []expectation { return []expectation{tierIs{id, HumanReviewed}} },
			extra: []expectation{tierIs{"verified-only", HumanReviewed}}},
		{name: "runtime", expect: func(id string) []expectation { return []expectation{attestableIs{id, false}} },
			extra: []expectation{attestableIs{"ac-baseline", true}}},
		{name: "attester", expect: func(id string) []expectation { return []expectation{attestableIs{id, false}} },
			extra: []expectation{attestableIs{"ac-baseline", true}}},
		{name: "computation", expect: func(id string) []expectation {
			return []expectation{computationIs{id, &Computation{Code: "SELECT 'inline'"}}, attestableIs{id, true}}
		}},
	}
	var cases []consumerCase
	for _, f := range fields {
		exp := append([]expectation(nil), f.extra...)
		for _, v := range absentValues {
			exp = append(exp, f.expect(fmt.Sprintf("%s-%s", f.name, v.name))...)
		}
		cases = append(cases, consumerCase{
			id:     "§11.2/null-empty-string-and-empty-list-are-absent/" + f.name,
			level:  Must,
			fx:     absentValuesFixture,
			expect: exp,
		})
	}
	return cases
}
