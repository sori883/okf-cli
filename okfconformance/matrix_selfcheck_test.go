package okfconformance

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// このファイルは行列の自己検査。参照実装がなくても動く。
//
//   - 行列の次元(matrix.go)が、仕様書の列挙と一致すること。仕様書の文から読み取って比べる。
//   - 行列に穴がないこと。次元の値の組それぞれに、ケースがあること。
//
// 次元の値を 1 つ消したり、ケースを作る関数の中で 1 つの組を飛ばしたりすると、ここが失敗する。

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
		t.Run(tt.name, func(t *testing.T) {
			sentence := specSentence(t, spec, tt.prefix)
			want := backticked(sentence)
			if tt.name == "§11.2 規則 2 のリストのフィールド" {
				// 「A scalar `tags` value ...」は次の文。括弧の中だけを使う。
				inner := sentence[strings.Index(sentence, "(")+1 : strings.Index(sentence, ")")]
				want = backticked(inner)
			}
			if !slices.Equal(sortedSet(tt.got), sortedSet(want)) {
				t.Errorf("行列の次元 %q が仕様書の列挙 %q と違う(文: %q)", tt.got, want, sentence)
			}
		})
	}
}

func TestEveryRequiredInSpecHasADecision(t *testing.T) {
	spec := readSpec(t)
	for _, k := range requiredKeys {
		if !strings.Contains(spec, k.spec) {
			t.Errorf("requiredKeys の %s の文 %q が仕様書にない", k.key, k.spec)
		}
		if !k.tested && k.reason == "" {
			t.Errorf("requiredKeys の %s は試さないのに理由がない", k.key)
		}
	}
	for i, line := range strings.Split(spec, "\n") {
		if !strings.Contains(line, "REQUIRED") || strings.Contains(line, "its REQUIRED key") {
			continue
		}
		covered := false
		for _, k := range requiredKeys {
			if strings.Contains(line, k.spec) {
				covered = true
			}
		}
		if !covered {
			t.Errorf("仕様書 %d 行目の REQUIRED に、requiredKeys の扱いがない: %s", i+1, line)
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
	return ids
}

// requireCell は、prefix で始まるケースが行列 matrix にあることを確かめる。
func requireCell(t *testing.T, matrix, prefix string) {
	t.Helper()
	for _, id := range generatedIDs(matrix) {
		if strings.HasPrefix(id, prefix) {
			return
		}
	}
	t.Errorf("行列 %s にセル %q のケースがない", matrix, prefix)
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

func TestMatricesHaveNoHoles(t *testing.T) {
	// タイムスタンプ: 6 つのキー × すべての書き方。generated.at × 不正な値は、仕様が定めていない。
	for _, key := range timestampKeys {
		for _, f := range timestampForms {
			if key == "generated.at" && !f.valid {
				if !isSkipped("timestamp", "generated.at × 不正な値") {
					t.Errorf("generated.at × 不正な値 %s を作らない理由が skippedCells にない", f.name)
				}
				continue
			}
			requireCell(t, "timestamp", "§5/timestamp/"+slug(key)+"/"+f.name+"/")
		}
	}
	// 書き方の次元は、§5 の 2 つの形式を、引用符付きとネイティブで、どちらも含む。オフセットのない date-time を不正として含む。
	formNames := map[string]bool{}
	for _, f := range timestampForms {
		formNames[f.name] = f.valid
	}
	for _, n := range []string{"quoted-date-time", "quoted-date", "native-date", "native-date-time"} {
		if !formNames[n] {
			t.Errorf("タイムスタンプの書き方に、有効な %s がない", n)
		}
	}
	for _, n := range []string{"quoted-no-offset", "native-no-offset"} {
		if v, ok := formNames[n]; !ok || v {
			t.Errorf("タイムスタンプの書き方に、不正な %s がない", n)
		}
	}

	// パスフィールド: 6 つ × 書き方 × 位置(sources[].resource は先頭、先頭でない、1 つのマッピング)。
	for _, field := range pathFields {
		positions := []string{"only"}
		if field == "sources[].resource" {
			positions = []string{"first", "not-first", "bare-mapping"}
		}
		for _, form := range []string{"relative", "root", "relative-percent-encoded", "root-percent-encoded"} {
			for _, pos := range positions {
				requireCell(t, "path-field", "§6.2/path-field/"+slug(field)+"/"+form+"/"+pos)
			}
		}
	}

	// REQUIRED のキー: 試すキーはすべて、欠落の形 × 位置。type と runtime は値の形の行列で欠落の形ごと。
	for _, k := range requiredKeys {
		if !k.tested {
			if !isSkipped("required-key", k.key) {
				t.Errorf("REQUIRED の %s を試さない理由が skippedCells にない", k.key)
			}
			continue
		}
		for _, a := range absentShapes {
			switch k.key {
			case "type", "runtime":
				requireCell(t, "value-shape", "§11.2/value-shape/"+slug(k.key)+"/"+a.name)
			default:
				for _, pos := range positions {
					requireCell(t, "required-key", "§11.2/required-key/"+slug(k.key)+"/"+a.name+"/"+pos)
				}
			}
		}
	}

	// リストのフィールド: 4 つとも、1 つの値の形と、欠落の形のすべて。
	single := map[string]string{"tags": "scalar", "sources": "bare-mapping", "verified": "bare-mapping", "parameters": "bare-mapping"}
	for _, f := range listFields {
		shape, ok := single[f]
		if !ok {
			t.Errorf("リストのフィールド %s の、1 つの値の形が決まっていない", f)
			continue
		}
		requireCell(t, "value-shape", "§11.2/value-shape/"+f+"/"+shape)
		for _, a := range absentShapes {
			requireCell(t, "value-shape", "§11.2/value-shape/"+f+"/"+a.name)
		}
	}

	// アクター: 3 つの欄 × すべての id と、human でないアクター。
	for _, f := range actorFields {
		for _, a := range actorIDs {
			requireCell(t, "actor", "§7/actor/"+slug(strings.ReplaceAll(f, ".", "-"))+"/human-"+a.name+"/")
		}
		for _, a := range nonHumanActors {
			requireCell(t, "actor", "§7/actor/"+slug(strings.ReplaceAll(f, ".", "-"))+"/"+a.name+"/")
		}
	}

	// 見出し: ATX のレベル 1 から 6(CommonMark)。各レベルで見つかることと、各レベルの次の見出しとの組。
	if !slices.Equal(atxLevels, []int{1, 2, 3, 4, 5, 6}) {
		t.Errorf("atxLevels = %v、CommonMark の ATX 見出しは 1 から 6", atxLevels)
	}
	for _, l := range atxLevels {
		requireCell(t, "heading", "§10.3/heading/level-"+itoa(l)+"/plain/")
		for _, n := range atxLevels {
			requireCell(t, "heading", "§10.3/heading/level-"+itoa(l)+"/next-level-"+itoa(n)+"/")
		}
	}

	// Markdown の文脈: §4.2 が名指しする GFM の表と脚注を含み、リンクにならない文脈も含む。
	ctx := map[string]bool{}
	for _, c := range markdownContexts {
		ctx[c.name] = c.isLink
		requireCell(t, "markdown-context", "§6.1/markdown-context/"+c.name+"/")
	}
	for _, n := range []string{"gfm-table-cell", "footnote-definition", "paragraph", "reference-full"} {
		if !ctx[n] {
			t.Errorf("Markdown の文脈に、リンクになる %s がない", n)
		}
	}
	for _, n := range []string{"code-span", "fenced-code", "wikilink", "footnote-label-is-not-a-reference"} {
		if v, ok := ctx[n]; !ok || v {
			t.Errorf("Markdown の文脈に、リンクにならない %s がない", n)
		}
	}

	// 層 A の違反: 種類 × 置き場所(置けない場所を除く)。
	for _, k := range violationKinds {
		for _, loc := range violationLocations {
			if (k.rootOnly && loc.dir != "") || (k.subOnly && loc.dir == "") {
				continue
			}
			requireCell(t, "violation-location", "§11.1/violation-location/"+k.name+"/"+loc.name)
		}
	}
	// YAML の書き方: 層 A(3 つの置き場所)と層 B(ルートと深い階層)の両方。
	for _, f := range yamlForms {
		for _, loc := range violationLocations {
			requireCell(t, "yaml-form", "§4/yaml-form/"+f.name+"/"+loc.name+"/is-conformant")
		}
		requireCell(t, "yaml-form", "§4/yaml-form/"+f.name+"/root/is-read")
		requireCell(t, "yaml-form", "§4/yaml-form/"+f.name+"/deep/is-read")
	}
}

func itoa(n int) string { return string(rune('0' + n)) }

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
