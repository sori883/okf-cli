package okfconformance

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// このファイルは行列の自己検査。参照実装がなくても動く。
//
// 行列の表(matrix.go)と、ケースを作る関数は同じ表を使うので、表を縮めると両方が同時に縮む。
// そこで、ここでは期待集合を表からではなく、仕様書の文から独立に導いて比べる。
//
//   - 仕様書に列挙がある次元(タイムスタンプのキー、パスフィールド、リストのフィールド、アクターのフィールド、
//     REQUIRED のキー、status の語彙、§11.2 規則 1 の欠落の形、拡張キーを置けるマッピング、§7 のスキーム、
//     予約ファイル名、§5 の表の例、仕様書の YAML の例のキー)は、仕様書から導いた集合と比べる。
//   - 仕様書から導いた値それぞれについて、行列にケースがあることを確かめる。
//   - スイートが選んだ同値類(書き方、名前の類など)は、ケースの台帳(golden_test.go)で縮みを検出する。

// backticked は文の中の `...` をすべて返す。
func backticked(s string) []string {
	var out []string
	for _, m := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

// specSentence は仕様書から prefix で始まる文(prefix から最初の「. 」か行末まで)を返す。
func specSentence(t *testing.T, spec, prefix string) string {
	t.Helper()
	i := strings.Index(spec, prefix)
	if i < 0 {
		t.Fatalf("仕様書に %q で始まる文がない", prefix)
	}
	s := spec[i:]
	if j := strings.Index(s, "\n"); j >= 0 {
		s = s[:j]
	}
	if j := strings.Index(s, ". "); j >= 0 {
		s = s[:j]
	}
	return s
}

// specEnumeration は仕様書の列挙の文から、バッククォートで囲んだ名前の集合を導く。
func specEnumeration(t *testing.T, spec, prefix string) []string {
	t.Helper()
	sentence := specSentence(t, spec, prefix)
	if i := strings.Index(sentence, "("); i >= 0 && strings.HasSuffix(prefix, "(") {
		sentence = sentence[i+1 : strings.Index(sentence, ")")]
	}
	var out []string
	for _, tok := range backticked(sentence) {
		if !strings.HasPrefix(tok, "§") {
			out = append(out, tok)
		}
	}
	return sortedSet(out)
}

func TestMatrixDimensionsMatchSpecEnumerations(t *testing.T) {
	spec := readSpec(t)
	tests := []struct {
		name   string
		prefix string
		got    []string
	}{
		{"§5 のタイムスタンプのキー", "The timestamp keys are", timestampKeys},
		{"§6.2 のパスフィールド", "These fields contain a path or a URI:", pathFields},
		{"§11.2 規則 2 のリストのフィールド", "Where a field is a list (", listFields},
		{"§7 のアクターのフィールド", "Fields that record an identity (", actorFields},
	}
	for _, tt := range tests {
		want := specEnumeration(t, spec, tt.prefix)
		if !slices.Equal(sortedSet(tt.got), want) {
			t.Errorf("%s: 行列の次元 %q が仕様書の列挙 %q と違う", tt.name, tt.got, want)
		}
	}
}

// specRequiredKeys は仕様書の REQUIRED の文それぞれから、REQUIRED とされたキーの名前(最後の区切り)を導く。
// 「`name` and `type` are REQUIRED」のように 1 つの文に複数のキーがあれば、1 つずつ別に返す。
// 「Both keys are REQUIRED」は前の文のキーを指す。`type: <...>  # REQUIRED` は行の先頭のキー。
func specRequiredKeys(t *testing.T, spec string) map[string][]string {
	t.Helper()
	out := map[string][]string{} // 文 → キーの名前
	lines := strings.Split(spec, "\n")
	for _, line := range lines {
		if !strings.Contains(line, "REQUIRED") || strings.Contains(line, "its REQUIRED key") {
			continue
		}
		if m := regexp.MustCompile(`^([a-z_]+): .*# REQUIRED`).FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			out[strings.TrimSpace(line)] = []string{m[1]}
			continue
		}
		// 文に分ける(「. 」で区切る。キーの後の「: REQUIRED」は同じ文)
		parts := strings.Split(line, ". ")
		for i, p := range parts {
			if !strings.Contains(p, "REQUIRED") {
				continue
			}
			before, _, _ := strings.Cut(p, "REQUIRED")
			toks := backticked(before)
			if len(toks) == 0 && strings.Contains(before, "Both keys") && i > 0 {
				toks = backticked(parts[i-1])
			}
			if len(toks) == 0 {
				t.Errorf("仕様書の REQUIRED の文 %q からキーを読み取れない", p)
				continue
			}
			var names []string
			for _, tok := range toks {
				names = append(names, tok[strings.LastIndex(tok, ".")+1:])
			}
			out[strings.TrimSpace(p)] = names
		}
	}
	return out
}

func TestEveryRequiredKeyInSpecHasADecision(t *testing.T) {
	spec := readSpec(t)
	fromSpec := specRequiredKeys(t, spec)
	if len(fromSpec) == 0 {
		t.Fatal("仕様書から REQUIRED の文を 1 つも読み取れない")
	}
	for sentence, names := range fromSpec {
		var rows []string
		for _, k := range requiredKeys {
			if strings.Contains(sentence, strings.TrimSuffix(k.spec, ".")) || strings.Contains(k.spec, sentence) {
				rows = append(rows, k.key[strings.LastIndexAny(k.key, ".")+1:])
			}
		}
		if !slices.Equal(sortedSet(rows), sortedSet(names)) {
			t.Errorf("仕様書の文 %q が REQUIRED とするキー %q に、requiredKeys の行 %q が 1 つずつ対応していない", sentence, names, rows)
		}
	}
	for _, k := range requiredKeys {
		if !strings.Contains(spec, k.spec) {
			t.Errorf("requiredKeys の %s の文 %q が仕様書にない", k.key, k.spec)
		}
		if !k.tested && k.reason == "" {
			t.Errorf("requiredKeys の %s は試さないのに理由がない", k.key)
		}
	}
}

// specStatusVocabulary は §5.4 の status の語彙(`status: stable  # draft | stable | deprecated`)。
func specStatusVocabulary(t *testing.T, spec string) []string {
	t.Helper()
	m := regexp.MustCompile(`status: stable +# ([a-z |]+)`).FindStringSubmatch(spec)
	if m == nil {
		t.Fatal("仕様書に status の語彙の行がない")
	}
	var out []string
	for _, v := range strings.Split(m[1], "|") {
		out = append(out, strings.TrimSpace(v))
	}
	return out
}

func TestStatusValuesCoverSpecVocabulary(t *testing.T) {
	spec := readSpec(t)
	vocab := specStatusVocabulary(t, spec)
	if !slices.Equal(sortedSet(vocab), []string{"deprecated", "draft", "stable"}) {
		t.Fatalf("仕様書の status の語彙 %q が、スイートの読み方(draft、stable、deprecated)と違う", vocab)
	}
	// 仕様の文: stable は既定値で current、deprecated は Not current、語彙外は not stable で除く。
	// draft は current とも not current とも書かれていない。
	class := map[string]string{"stable": "current", "deprecated": "not-current", "draft": "draft"}
	for _, v := range vocab {
		found := false
		for _, s := range statusValues {
			if s.yaml == v {
				found = true
				if s.class != class[v] {
					t.Errorf("status %q の扱い %q が、仕様書から導いた %q と違う", v, s.class, class[v])
				}
			}
		}
		if !found {
			t.Errorf("statusValues に語彙の %q がない", v)
		}
		requireCell(t, "value-shape", "§11.2/value-shape/status/"+v)
		requireCell(t, "current-knowledge", "§5.4/current-knowledge/status-"+v)
	}
	// 語彙外の値(大文字小文字の違いを含む)と、欠落の形
	for _, s := range statusValues {
		if s.class == "current" && !slices.Contains(vocab, strings.Trim(canonicalString(t, s.yaml), `"`)) {
			if !isAbsentYAML(t, s.yaml) {
				t.Errorf("status %q は語彙の stable でも欠落でもないのに current としている", s.yaml)
			}
		}
	}
}

func canonicalString(t *testing.T, y string) string {
	n := parseDoc(t, "v: "+y)
	v, _ := mappingValue(n, "v")
	if v == nil {
		return ""
	}
	if c := canonical(v); strings.HasPrefix(c, "str:") {
		return strings.TrimPrefix(c, "str:")
	}
	return ""
}

func isAbsentYAML(t *testing.T, y string) bool {
	if y == "" {
		return true
	}
	n := parseDoc(t, "v: "+y)
	v, _ := mappingValue(n, "v")
	c := canonical(v)
	return c == "null" || c == `str:""` || c == "seq[]"
}

func TestAbsentShapesCoverSpecRule(t *testing.T) {
	spec := readSpec(t)
	sentence := specSentence(t, spec, "A null value, an empty string, and an empty list are the same as an absent key")
	// 仕様書の文の 3 つの形と、それぞれの正規形
	want := map[string]string{"null value": "null", "empty string": `str:""`, "empty list": "seq[]"}
	for phrase, canon := range want {
		if !strings.Contains(sentence, phrase) {
			t.Errorf("仕様書の文 %q に %q がない", sentence, phrase)
		}
		found := false
		for _, a := range absentShapes {
			if a.yaml != "" && canonicalOf(t, a.yaml) == canon {
				found = true
			}
		}
		if !found {
			t.Errorf("absentShapes に %s(%s)の形がない", phrase, canon)
		}
	}
	if absentShapes[0].yaml != "" {
		t.Error("absentShapes の先頭は欠落そのもの")
	}
	// null の綴りは core schema の null と ~ の両方
	spellings := map[string]bool{}
	for _, a := range absentShapes {
		spellings[a.yaml] = true
	}
	for _, s := range []string{"null", "~"} {
		if !spellings[s] {
			t.Errorf("absentShapes に null の綴り %q がない", s)
		}
	}
}

func canonicalOf(t *testing.T, y string) string {
	n := parseDoc(t, "v: "+y)
	v, _ := mappingValue(n, "v")
	return canonical(v)
}

func TestTimestampFormsCoverSpecTable(t *testing.T) {
	spec := readSpec(t)
	// §5 の表の例: | Date-time | `date-time` | `"2026-06-30T14:00:00Z"` | ... と | Date only | `full-date` | `"2026-06-30"` |
	examples := regexp.MustCompile("\\| `(\"[0-9T:Z-]+\")` \\|").FindAllStringSubmatch(spec, -1)
	if len(examples) < 2 {
		t.Fatalf("仕様書の §5 の表の例を読み取れない: %v", examples)
	}
	for _, ex := range examples {
		quoted := ex[1]
		native := strings.Trim(quoted, `"`)
		for _, v := range []string{quoted, native} {
			found := false
			for _, f := range timestampForms {
				if f.yaml == v && f.valid {
					found = true
				}
			}
			if !found {
				t.Errorf("timestampForms に §5 の表の例 %s(%s)が有効な書き方としてない", ex[1], v)
			}
		}
	}
	// 「Consumers MUST accept a quoted string and a YAML-native timestamp」: 2 つの形式それぞれに、引用符付きとネイティブがある
	kinds := map[string]bool{}
	for _, f := range timestampForms {
		if !f.valid {
			continue
		}
		dateOnly := !strings.Contains(f.yaml, "T")
		quoted := strings.HasPrefix(f.yaml, `"`) || strings.HasPrefix(f.yaml, "'")
		kinds[map[bool]string{true: "date", false: "date-time"}[dateOnly]+map[bool]string{true: "/quoted", false: "/native"}[quoted]] = true
	}
	for _, k := range []string{"date/quoted", "date/native", "date-time/quoted", "date-time/native"} {
		if !kinds[k] {
			t.Errorf("タイムスタンプの書き方に %s がない", k)
		}
	}
}

// TestSpecSchemaCoversSpecExamples は、仕様書の YAML の例(frontmatter の例)に出てくるキーが、
// すべて specSchema(バンドルルートの index.md の例なら rootIndexSchema)にあることを確かめる。
func TestSpecSchemaCoversSpecExamples(t *testing.T) {
	spec := readSpec(t)
	blocks := regexp.MustCompile("(?s)(?:^|\n)(`{3,})[a-z]*\n(.*?)\n(`{3,})(?:\n|$)").FindAllStringSubmatch(spec, -1)
	checked := 0
	for _, b := range blocks {
		text := b[2]
		if strings.HasPrefix(text, "---\n") {
			text = strings.TrimPrefix(text, "---\n")
			text, _, _ = strings.Cut(text, "\n---")
		}
		var doc yaml.Node
		if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
			continue
		}
		m := doc.Content[0]
		schema := specSchema
		if _, ok := mappingValue(m, "okf_version"); ok {
			schema = rootIndexSchema
		}
		checked++
		var walk func(n *yaml.Node, p string)
		walk = func(n *yaml.Node, p string) {
			n = deref(n)
			if n == nil || n.Kind != yaml.MappingNode {
				return
			}
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := n.Content[i].Value
				if strings.HasPrefix(k, "x-") {
					continue
				}
				if !slices.Contains(schema[p], k) {
					t.Errorf("仕様書の YAML の例のキー %q(道筋 %q)が specSchema にない:\n%s", k, p, text)
					continue
				}
				if schema[join(p, k)] != nil {
					walk(n.Content[i+1], join(p, k))
				}
				if schema[join(p, k)+"[]"] != nil {
					for _, it := range items(n.Content[i+1]) {
						walk(it, join(p, k)+"[]")
					}
				}
			}
		}
		walk(m, "")
	}
	if checked < 5 {
		t.Errorf("仕様書の YAML の例を %d 件しか読めない", checked)
	}
}

func TestExtensionLocationsCoverSpecMappings(t *testing.T) {
	spec := readSpec(t)
	// §4.1: 「Producers MAY add keys at any level, also inside mappings that this specification defines (for example ...)」
	sentence := specSentence(t, spec, "Producers MAY add keys at any level")
	named := map[string]string{"`sources` entry": "sources[]", "`generated`": "generated", "`verified` entry": "verified[]", "`executor`": "executor", "`attester`": "attester"}
	have := map[string]bool{}
	for _, l := range extensionLocations {
		have[l.schemaPath] = true
	}
	for phrase, p := range named {
		if !strings.Contains(sentence, phrase) {
			t.Errorf("仕様書の文に %q がない: %q", phrase, sentence)
		}
		if !have[p] {
			t.Errorf("拡張キーの置き場所に、仕様書が名指しする %s がない", p)
		}
	}
	// 仕様が定義するマッピング(specSchema の道筋)はすべて
	for p := range specSchema {
		if !have[p] {
			t.Errorf("拡張キーの置き場所に、仕様が定義するマッピング %q がない", p)
		}
		for _, l := range extensionLocations {
			if l.schemaPath == p {
				for _, k := range extKeyForms {
					requireCell(t, "extension-key", "§4.1/extension-key/"+l.at+"/"+k.name)
				}
			}
		}
	}
}

func TestActorSchemesCoverSpecTable(t *testing.T) {
	spec := readSpec(t)
	schemes := regexp.MustCompile("(?m)^\\| `([a-z]+:)` \\|").FindAllStringSubmatch(spec, -1)
	if len(schemes) < 3 {
		t.Fatalf("仕様書の §7 の表を読み取れない: %v", schemes)
	}
	for _, s := range schemes {
		if s[1] == "human:" {
			continue
		}
		found := false
		for _, a := range nonHumanActors {
			if strings.HasPrefix(a.actor, s[1]) {
				found = true
			}
		}
		if !found {
			t.Errorf("human でないアクターに、仕様書の表のスキーム %s がない", s[1])
		}
	}
	// <producer>/<version> の形と、仕様書にないスキーム(Consumers MUST accept other schemes)
	var producer, other bool
	for _, a := range nonHumanActors {
		if !strings.Contains(a.actor, ":") && strings.Contains(a.actor, "/") {
			producer = true
		}
		known := false
		for _, s := range schemes {
			if strings.HasPrefix(a.actor, s[1]) {
				known = true
			}
		}
		if strings.Contains(a.actor, ":") && !known {
			other = true
		}
	}
	if !producer || !other {
		t.Errorf("human でないアクターに <producer>/<version> の形(%v)か、表にないスキーム(%v)がない", producer, other)
	}
}

func TestReservedNamesCoverSpecTable(t *testing.T) {
	spec := readSpec(t)
	names := regexp.MustCompile("(?m)^\\| `([a-z]+)\\.md` \\|").FindAllStringSubmatch(spec, -1)
	if len(names) < 2 {
		t.Fatalf("仕様書の §3.1 の表を読み取れない: %v", names)
	}
	for _, n := range names {
		if !slices.Contains(reservedIDs, n[1]) || !slices.Contains(reservedIDs, "tables/"+n[1]) {
			t.Errorf("予約名の ID に、ルートとサブディレクトリの %s がない", n[1])
		}
	}
}

// generatedIDs は行列 matrix のケースの名前。
func generatedIDs(matrix string) []string {
	var ids []string
	for _, c := range consumerCases {
		if c.matrix == matrix {
			ids = append(ids, c.id)
		}
	}
	for _, c := range resolveCases {
		if c.matrix == matrix {
			ids = append(ids, c.id)
		}
	}
	for _, c := range bundleCases {
		if c.matrix == matrix {
			ids = append(ids, c.id)
		}
	}
	for _, c := range producerCases {
		if c.matrix == matrix {
			ids = append(ids, c.id)
		}
	}
	for _, c := range currentCases {
		if c.matrix == matrix {
			ids = append(ids, c.id)
		}
	}
	for _, c := range warningCases {
		if c.matrix == matrix {
			ids = append(ids, c.id)
		}
	}
	return ids
}

// requireCell は、名前が cell か、cell + "/" で始まるケースが行列 matrix にあることを確かめる。
func requireCell(t *testing.T, matrix, cell string) {
	t.Helper()
	for _, id := range generatedIDs(matrix) {
		if id == cell || strings.HasPrefix(id, cell+"/") {
			return
		}
	}
	t.Errorf("行列 %s にセル %q のケースがない", matrix, cell)
}

// isSkipped は、行列 matrix のセル cell が「仕様が定めていない」として README に載る一覧にあるか。
func isSkipped(matrix, cell string) bool {
	for _, s := range skippedCells {
		if s.matrix == matrix && strings.Contains(s.cell, cell) {
			return true
		}
	}
	return false
}

// TestSpecDerivedValuesHaveCells は、仕様書から導いた値(TestMatrixDimensionsMatchSpecEnumerations などで
// 表と一致を確かめた値ではなく、仕様書の文そのものから導いた値)それぞれに、行列のケースがあることを確かめる。
func TestSpecDerivedValuesHaveCells(t *testing.T) {
	spec := readSpec(t)
	for _, key := range specEnumeration(t, spec, "The timestamp keys are") {
		for _, f := range timestampForms {
			if key == "generated.at" && !f.valid {
				if !isSkipped("timestamp", "generated.at × 不正な値") {
					t.Errorf("generated.at × 不正な値を作らない理由が skippedCells にない")
				}
				continue
			}
			requireCell(t, "timestamp", "§5/timestamp/"+slug(key)+"/"+f.name)
		}
	}
	for _, f := range specEnumeration(t, spec, "These fields contain a path or a URI:") {
		for _, nc := range pathNameClasses {
			requireCellContaining(t, "path-field", "§6.2/path-field/"+slug(f)+"/", "/"+nc.name+"/")
		}
		for _, u := range uriSchemeValues {
			requireCell(t, "path-field", "§6.2/path-field/"+slug(f)+"/uri-scheme/"+u.name)
		}
		requireCellContaining(t, "graph-channel", "§6.4/graph-channel/", slug(f))
	}
	for _, f := range specEnumeration(t, spec, "Where a field is a list (") {
		for _, a := range absentShapes {
			requireCell(t, "value-shape", "§11.2/value-shape/"+f+"/"+a.name)
		}
	}
	for _, f := range specEnumeration(t, spec, "Fields that record an identity (") {
		for _, a := range actorIDs {
			requireCellContaining(t, "actor", "§7/actor/"+slug(strings.ReplaceAll(f, ".", "-"))+"/human-"+a.name+"/", "")
		}
	}
	for sentence, names := range specRequiredKeys(t, spec) {
		for _, n := range names {
			var row *struct {
				key    string
				spec   string
				tested bool
				reason string
			}
			for i := range requiredKeys {
				if strings.HasSuffix(requiredKeys[i].key, n) && (strings.Contains(sentence, strings.TrimSuffix(requiredKeys[i].spec, ".")) || strings.Contains(requiredKeys[i].spec, sentence)) {
					row = &requiredKeys[i]
				}
			}
			if row == nil {
				continue // TestEveryRequiredKeyInSpecHasADecision が報告する
			}
			if !row.tested {
				if !isSkipped("required-key", row.key) {
					t.Errorf("REQUIRED の %s を試さない理由が skippedCells にない", row.key)
				}
				continue
			}
			for _, a := range absentShapes {
				switch row.key {
				case "type", "runtime":
					requireCell(t, "value-shape", "§11.2/value-shape/"+slug(row.key)+"/"+a.name)
				default:
					for _, pos := range positions {
						requireCell(t, "required-key", "§11.2/required-key/"+slug(row.key)+"/"+a.name+"/"+pos)
					}
					requireCell(t, "warning", "§11.2/warning/required-key/"+slug(row.key)+"/"+a.name)
				}
			}
		}
	}
	for _, l := range atxLevels {
		for _, n := range nextHeadings {
			requireCellContaining(t, "heading", "§10.3/heading/level-"+string(rune('0'+l))+"/next-"+n.name+"/", "")
		}
	}
	if !slices.Equal(atxLevels, []int{1, 2, 3, 4, 5, 6}) {
		t.Errorf("atxLevels = %v、CommonMark の ATX 見出しは 1 から 6", atxLevels)
	}
	for _, s := range statusValues {
		requireCell(t, "current-knowledge", "§5.4/current-knowledge/status-"+s.name)
	}
}

// requireCellContaining は、prefix で始まり、sub を含むケースが行列 matrix にあることを確かめる。
func requireCellContaining(t *testing.T, matrix, prefix, sub string) {
	t.Helper()
	for _, id := range generatedIDs(matrix) {
		if strings.HasPrefix(id, prefix) && strings.Contains(id[len(prefix)-1:], sub) {
			return
		}
	}
	t.Errorf("行列 %s に %q で始まり %q を含むケースがない", matrix, prefix, sub)
}

// TestMatrixCasesHaveObservableExpectations は、行列から作った層 B のケースがどれも期待を持ち、
// level が MUST(仕様が SHOULD と書いたセルだけが SHOULD)であることを確かめる。
func TestMatrixCasesHaveObservableExpectations(t *testing.T) {
	shouldCells := regexp.MustCompile(`^§5\.5/freshness/absent/`)
	for _, c := range consumerCases {
		if c.matrix == "" {
			continue
		}
		if len(c.expect) == 0 {
			t.Errorf("%s: 期待がない", c.id)
		}
		want := Must
		if shouldCells.MatchString(c.id) {
			want = Should
		}
		if c.level != want {
			t.Errorf("%s: level = %s、期待は %s", c.id, c.level, want)
		}
	}
}

func TestSkippedCellsAreInReadme(t *testing.T) {
	readme := readReadme(t)
	for _, s := range skippedCells {
		if !strings.Contains(readme, s.cell) {
			t.Errorf("仕様が定めていないセル %q(%s)が README.md にない", s.cell, s.matrix)
		}
	}
	for _, k := range requiredKeys {
		if !k.tested && !strings.Contains(readme, k.key) {
			t.Errorf("試さない REQUIRED のキー %s が README.md にない", k.key)
		}
	}
}

func TestReadmeMentionsOnlyExistingCases(t *testing.T) {
	readme := readReadme(t)
	exists := map[string]bool{}
	for _, ids := range allCaseIDs() {
		for _, id := range ids {
			exists[id] = true
		}
	}
	for _, tok := range backticked(readme) {
		if caseIDPattern.MatchString(tok) && !exists[tok] {
			t.Errorf("README.md の %q はケースの名前の形だが、そのケースはない", tok)
		}
	}
}

// TestReadmeCountsMatchCases は、README の層ごとのケース数と行列ごとのセル数が、生成したケースと一致することを確かめる。
// 数を手で書き写すと、ケースを変えたときに README だけが古いまま残る。
func TestReadmeCountsMatchCases(t *testing.T) {
	readme := readReadme(t)
	matrixRow := regexp.MustCompile("(?m)^\\| `matrix:([a-z-]+)` \\|.*\\| ([0-9]+) \\|$")
	seen := map[string]bool{}
	for _, m := range matrixRow.FindAllStringSubmatch(readme, -1) {
		seen[m[1]] = true
		if got := len(generatedIDs(m[1])); strconv.Itoa(got) != m[2] {
			t.Errorf("README.md の matrix:%s のセル数は %s だが、生成したケースは %d", m[1], m[2], got)
		}
	}
	for _, name := range matrixNames() {
		if !seen[name] {
			t.Errorf("README.md の行列の一覧に matrix:%s の行がない", name)
		}
	}

	count := func(n int, matrixOf func(int) string) (all, gen int) {
		for i := range n {
			all++
			if matrixOf(i) != "" {
				gen++
			}
		}
		return all, gen
	}
	type layerCount struct{ all, gen int }
	layers := map[string]layerCount{}
	a, g := count(len(bundleCases), func(i int) string { return bundleCases[i].matrix })
	layers["A"] = layerCount{a, g}
	b1, g1 := count(len(consumerCases), func(i int) string { return consumerCases[i].matrix })
	b2, g2 := count(len(resolveCases), func(i int) string { return resolveCases[i].matrix })
	layers["B"] = layerCount{b1 + b2, g1 + g2}
	a, g = count(len(currentCases), func(i int) string { return currentCases[i].matrix })
	layers["B2"] = layerCount{a, g}
	a, g = count(len(warningCases), func(i int) string { return warningCases[i].matrix })
	layers["C"] = layerCount{a, g}
	a, g = count(len(producerCases), func(i int) string { return producerCases[i].matrix })
	layers["D"] = layerCount{a, g}

	layerRow := regexp.MustCompile("(?m)^\\| (A|B|B2|C|D) \\| `[A-Za-z]+`.*\\| ([0-9]+)\\(([0-9]+)\\) \\|$")
	found := map[string]bool{}
	for _, m := range layerRow.FindAllStringSubmatch(readme, -1) {
		found[m[1]] = true
		want := layers[m[1]]
		if m[2] != strconv.Itoa(want.all) || m[3] != strconv.Itoa(want.gen) {
			t.Errorf("README.md の層 %s のケース数は %s(%s)だが、生成したケースは %d(%d)", m[1], m[2], m[3], want.all, want.gen)
		}
	}
	for l := range layers {
		if !found[l] {
			t.Errorf("README.md の層の表に層 %s の行がない", l)
		}
	}
}
