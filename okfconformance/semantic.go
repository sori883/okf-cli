package okfconformance

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// このファイルは、スイートが YAML の値を「仕様上の意味」で比べるための、ただ 1 つのモデル。
// キーの同一性(重複キー、キーで値を引く)、値の同一性(未知のキーが保たれたか)、
// リストのエントリの対応づけ(一対一)、§5 のタイムスタンプの瞬間は、すべてここを通す。
// 別の場所で yaml.Node.Value を文字列として比べてはならない(タグと core schema を無視することになる)。
//
// 値は「タグを踏まえた型つきの値」に正規化して、その正規形の文字列で比べる。
//
//   - 明示的なタグ(`!!float 42`、`!!str 0.3`、`!custom x`)があれば、そのタグで型を決める。
//     標準のタグ(!!str、!!int、!!float、!!bool、!!null、!!seq、!!map)は内容を core schema の規則で読む。
//     それ以外のタグは「タグ + 元の内容」として扱う。
//   - タグがなく、引用符付きかブロックスカラーなら文字列。
//   - タグがない plain スカラーは YAML 1.2.2 §10.3.2(core schema)の規則で解決する。
//     go.yaml.in/yaml/v3 自身の解決(YAML 1.1 寄り。`014` を 8 進数、日付を !!timestamp にする)は使わない。
//   - alias は指す先の値。マッピングはキーの順を問わない。
//
// 正規形: null / bool:true / int:16 / float:1.5 / str:"x" / seq[...] / map{...} / tag:<tag>:<内容>

// core schema の plain スカラーの解決規則(YAML 1.2.2 §10.3.2)。
var (
	coreNull  = regexp.MustCompile(`^(null|Null|NULL|~|)$`)
	coreBool  = regexp.MustCompile(`^(true|True|TRUE|false|False|FALSE)$`)
	coreInt10 = regexp.MustCompile(`^[-+]?[0-9]+$`)
	coreInt8  = regexp.MustCompile(`^0o[0-7]+$`)
	coreInt16 = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	coreFloat = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)
	coreInf   = regexp.MustCompile(`^[-+]?(\.inf|\.Inf|\.INF)$`)
	coreNaN   = regexp.MustCompile(`^(\.nan|\.NaN|\.NAN)$`)
)

// explicitTag はノードに書かれた明示的なタグを返す。なければ ""。
// `! x`(非特定のタグ)は yaml.v3 が !!str に解決し、TaggedStyle を付けないので、タグなしの文字列になる。
func explicitTag(n *yaml.Node) string {
	if n.Style&yaml.TaggedStyle != 0 {
		return n.ShortTag()
	}
	return ""
}

// coreResolve はタグのない plain スカラーの core schema のタグ。
func coreResolve(v string) string {
	switch {
	case coreNull.MatchString(v):
		return "!!null"
	case coreBool.MatchString(v):
		return "!!bool"
	case coreInt10.MatchString(v), coreInt8.MatchString(v), coreInt16.MatchString(v):
		return "!!int"
	case coreFloat.MatchString(v), coreInf.MatchString(v), coreNaN.MatchString(v):
		return "!!float"
	}
	return "!!str"
}

// scalarTag はスカラーの解決後のタグ(明示 > 引用符・ブロック > core schema)。
func scalarTag(n *yaml.Node) string {
	if t := explicitTag(n); t != "" {
		return t
	}
	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return "!!str"
	}
	return coreResolve(n.Value)
}

// canonical は YAML のノードを、型つきの値の正規形の文字列にする。
// 2 つのノードの正規形が等しければ、意味が等しい。
func canonical(n *yaml.Node) string {
	n = deref(n)
	if n == nil {
		return "null"
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return "null"
		}
		return canonical(n.Content[0])
	case yaml.SequenceNode:
		parts := make([]string, len(n.Content))
		for i, c := range n.Content {
			parts[i] = canonical(c)
		}
		return withCustomTag(n, "!!seq", "seq["+strings.Join(parts, ",")+"]")
	case yaml.MappingNode:
		parts := make([]string, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			parts = append(parts, canonical(n.Content[i])+":"+canonical(n.Content[i+1]))
		}
		sort.Strings(parts)
		return withCustomTag(n, "!!map", "map{"+strings.Join(parts, ",")+"}")
	case yaml.ScalarNode:
		return canonicalScalar(n)
	}
	return fmt.Sprintf("?%d", n.Kind)
}

func withCustomTag(n *yaml.Node, std, inner string) string {
	if t := explicitTag(n); t != "" && t != std {
		return "tag:" + t + ":" + inner
	}
	return inner
}

func canonicalScalar(n *yaml.Node) string {
	v := n.Value
	tag := scalarTag(n)
	invalid := "tag:" + tag + ":" + strconv.Quote(v)
	switch tag {
	case "!!str":
		return "str:" + strconv.Quote(v)
	case "!!null":
		if coreNull.MatchString(v) {
			return "null"
		}
	case "!!bool":
		if coreBool.MatchString(v) {
			return "bool:" + strings.ToLower(v)
		}
	case "!!int":
		if i, ok := coreInt(v); ok {
			return "int:" + i.String()
		}
	case "!!float":
		if f, ok := coreFloatValue(v); ok {
			if math.IsNaN(f) {
				return "float:NaN"
			}
			return "float:" + strconv.FormatFloat(f, 'g', -1, 64)
		}
	}
	return invalid
}

// coreInt は core schema の整数の表記を読む。
func coreInt(v string) (*big.Int, bool) {
	switch {
	case coreInt10.MatchString(v):
		return new(big.Int).SetString(strings.TrimPrefix(v, "+"), 10)
	case coreInt8.MatchString(v):
		return new(big.Int).SetString(v[2:], 8)
	case coreInt16.MatchString(v):
		return new(big.Int).SetString(v[2:], 16)
	}
	return nil, false
}

// coreFloatValue は core schema の浮動小数点数の表記(整数の表記を含む)を読む。
func coreFloatValue(v string) (float64, bool) {
	switch {
	case coreFloat.MatchString(v):
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	case coreInf.MatchString(v):
		if strings.HasPrefix(v, "-") {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	case coreNaN.MatchString(v):
		return math.NaN(), true
	}
	return 0, false
}

// sameValue は 2 つの YAML の値が意味の上で同じかを返す。
func sameValue(a, b *yaml.Node) bool { return canonical(a) == canonical(b) }

// strCanon は文字列 s の正規形。
func strCanon(s string) string { return "str:" + strconv.Quote(s) }

// isStringKey はキーのノードが文字列 name と同じキーかを返す。
// `"type"`、`'type'`、`? type`、`!!str type` はどれも同じキー。`1` と `"1"` は違うキー。
func isStringKey(k *yaml.Node, name string) bool { return canonical(k) == strCanon(name) }

// mappingValue はマッピングのノードから、文字列のキー key の値のノードを返す。
func mappingValue(m *yaml.Node, key string) (*yaml.Node, bool) {
	m = deref(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if isStringKey(m.Content[i], key) {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

// mappingByKey は、キーの正規形からキーと値のノードへの写像。
func mappingByKey(m *yaml.Node) map[string][2]*yaml.Node {
	m = deref(m)
	out := map[string][2]*yaml.Node{}
	if m == nil || m.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		out[canonical(m.Content[i])] = [2]*yaml.Node{m.Content[i], m.Content[i+1]}
	}
	return out
}

// duplicateKeys は node の下のすべての階層(マッピングのキーのノードの中も含む)で、
// 意味の上で同じキーが 2 回以上あるマッピングのキーを返す。
// go.yaml.in/yaml/v3 は yaml.Node に読むときには重複キーを誤りにしないので、自分で調べる。
// alias はたどらない(指す先はアンカーの場所で調べる)。
func duplicateKeys(node *yaml.Node) []string {
	var dups []string
	var walk func(n *yaml.Node, path string)
	walk = func(n *yaml.Node, path string) {
		if n == nil {
			return
		}
		switch n.Kind {
		case yaml.DocumentNode, yaml.SequenceNode:
			for i, c := range n.Content {
				walk(c, fmt.Sprintf("%s[%d]", path, i))
			}
		case yaml.MappingNode:
			seen := map[string]bool{}
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := canonical(n.Content[i])
				if seen[k] {
					dups = append(dups, path+"."+k)
				}
				seen[k] = true
				walk(n.Content[i], path+".<key "+k+">")
				walk(n.Content[i+1], path+"."+k)
			}
		}
	}
	walk(node, "")
	return dups
}

func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// §5 のタイムスタンプ(RFC 3339 の date-time と full-date)。
var (
	rfcFullDate = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})$`)
	rfcDateTime = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})(\.[0-9]+)?(Z|([+-])([0-9]{2}):([0-9]{2}))$`)
)

// specInstant は YAML のノードを §5 のタイムスタンプとして読み、その瞬間を返す。
// 引用符付きの文字列と YAML ネイティブ(タグのない plain)のどちらも受け入れる。
// RFC 3339 の範囲(月の日数、時 00–23、分 00–59、秒 00–59、オフセットの時 00–23・分 00–59)を確かめる。
// 閏秒(秒 60)と、小文字の t・z は「仕様が結果を定めていない」ので、スイートは受け入れない
// (スイートがこれを使うのは、リストのエントリの対応づけと自己検査だけ)。
func specInstant(n *yaml.Node) (time.Time, bool) {
	n = deref(n)
	if n == nil || n.Kind != yaml.ScalarNode || scalarTag(n) != "!!str" {
		return time.Time{}, false
	}
	return parseSpecTimestamp(n.Value)
}

func parseSpecTimestamp(v string) (time.Time, bool) {
	atoi := func(s string) int { i, _ := strconv.Atoi(s); return i }
	validDate := func(y, m, d int) bool {
		if m < 1 || m > 12 || d < 1 {
			return false
		}
		return d <= time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	}
	if m := rfcFullDate.FindStringSubmatch(v); m != nil {
		y, mo, d := atoi(m[1]), atoi(m[2]), atoi(m[3])
		if !validDate(y, mo, d) {
			return time.Time{}, false
		}
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC), true
	}
	m := rfcDateTime.FindStringSubmatch(v)
	if m == nil {
		return time.Time{}, false
	}
	y, mo, d := atoi(m[1]), atoi(m[2]), atoi(m[3])
	hh, mm, ss := atoi(m[4]), atoi(m[5]), atoi(m[6])
	if !validDate(y, mo, d) || hh > 23 || mm > 59 || ss > 59 {
		return time.Time{}, false
	}
	ns := 0
	if m[7] != "" {
		frac := (m[7][1:] + "000000000")[:9]
		ns = atoi(frac)
	}
	offset := 0
	if m[8] != "Z" {
		oh, om := atoi(m[10]), atoi(m[11])
		if oh > 23 || om > 59 {
			return time.Time{}, false
		}
		offset = oh*3600 + om*60
		if m[9] == "-" {
			offset = -offset
		}
	}
	return time.Date(y, time.Month(mo), d, hh, mm, ss, ns, time.UTC).Add(-time.Duration(offset) * time.Second), true
}

// --- 未知のキーの保存(§4.1)と、リストのエントリの一対一の対応づけ ---

// specSchema は仕様が定義するキーを、マッピングの道筋ごとに並べたもの。
// 道筋の "" はトップレベル、"x[]" はリスト x の要素(1 つのマッピングでもよい、§11.2 規則 2)。
// 自己検査(TestSpecSchemaCoversSpecExamples)で、仕様書の YAML の例に出てくるキーがすべてここにあることを確かめる。
var specSchema = map[string][]string{
	"": {"type", "title", "description", "resource", "tags", "sources", "usage_window", "generated", "verified",
		"status", "superseded_by", "stale_after", "runtime", "parameters", "computation", "executor", "attester"},
	"sources[]":              {"id", "resource", "title", "author", "usage_count", "last_modified", "usage_window"},
	"sources[].usage_window": {"from", "to"},
	"usage_window":           {"from", "to"},
	"generated":              {"by", "at"},
	"verified[]":             {"by", "at"},
	"parameters[]":           {"name", "type", "required"},
	"executor":               {"resource", "receipt"},
	"attester":               {"resource"},
}

// rootIndexSchema はバンドルルートの index.md の frontmatter のキー(§8.1)。
var rootIndexSchema = map[string][]string{
	"": {"okf_version", "title", "description", "license"},
}

// listIdentity はリストの要素を対応づけるキー。順序に意味はないので、位置では対応づけない。
// 入力と出力の要素は、これらのキーの値がすべて同じとき(どちらにもないキーは同じとみなす)に対応しうる。
// タイムスタンプのキー(timestampKeys にあるもの)は §5 の瞬間で比べる。
var listIdentity = map[string][]string{
	"sources[]":    {"id", "resource"},
	"verified[]":   {"by", "at"},
	"parameters[]": {"name"},
}

func schemaKey(schema map[string][]string, p string, k *yaml.Node) (string, bool) {
	for _, name := range schema[p] {
		if isStringKey(k, name) {
			return name, true
		}
	}
	return "", false
}

func join(p, key string) string {
	if p == "" {
		return key
	}
	return p + "." + key
}

// items はリストのフィールドの要素。1 つのマッピングは要素 1 つのリスト(§11.2 規則 2)。
func items(n *yaml.Node) []*yaml.Node {
	n = deref(n)
	switch {
	case n == nil:
		return nil
	case n.Kind == yaml.SequenceNode:
		out := make([]*yaml.Node, len(n.Content))
		for i, c := range n.Content {
			out[i] = deref(c)
		}
		return out
	case n.Kind == yaml.MappingNode:
		return []*yaml.Node{n}
	}
	return nil
}

// lostUnknownKeys は、in のマッピングにある仕様外のキー(すべての階層)のうち、out で
// 同じ値のまま残っていないものの道筋を返す。仕様が定義するキーの値は比べない。
// except はトップレベルで、操作が明示的に変えたキー(保存の対象から外す)。
func lostUnknownKeys(in, out *yaml.Node, p string, schema map[string][]string, except ...string) []string {
	in, out = deref(in), deref(out)
	if in == nil || in.Kind != yaml.MappingNode {
		return nil
	}
	outKeys := mappingByKey(out)
	var lost []string
	for i := 0; i+1 < len(in.Content); i += 2 {
		k, val := in.Content[i], in.Content[i+1]
		ck := canonical(k)
		if p == "" && slicesContainsKey(except, k) {
			continue
		}
		var got *yaml.Node
		if kv, ok := outKeys[ck]; ok {
			got = kv[1]
		}
		name, known := schemaKey(schema, p, k)
		switch {
		case !known:
			if got == nil || !sameValue(val, got) {
				lost = append(lost, join(p, ck))
			}
		case schema[join(p, name)] != nil:
			lost = append(lost, lostUnknownKeys(val, got, join(p, name), schema)...)
		case schema[join(p, name)+"[]"] != nil:
			lost = append(lost, lostListEntries(items(val), items(got), join(p, name)+"[]", schema)...)
		}
	}
	return lost
}

func slicesContainsKey(names []string, k *yaml.Node) bool {
	for _, n := range names {
		if isStringKey(k, n) {
			return true
		}
	}
	return false
}

// lostListEntries は、仕様外のキーを持つ入力の要素それぞれに、識別子が同じで仕様外のキーを
// すべて保った出力の要素を「一対一で」割り当てられるかを調べ、割り当てられない要素を返す。
// 1 つの出力の要素で 2 つの入力の要素を説明することはできない(二部グラフの最大マッチング)。
func lostListEntries(in, out []*yaml.Node, lp string, schema map[string][]string) []string {
	var need []*yaml.Node
	for _, it := range in {
		if len(lostUnknownKeys(it, nil, lp, schema)) > 0 {
			need = append(need, it)
		}
	}
	adj := make([][]int, len(need))
	for i, it := range need {
		for j, cand := range out {
			if sameIdentity(it, cand, lp) && len(lostUnknownKeys(it, cand, lp, schema)) == 0 {
				adj[i] = append(adj[i], j)
			}
		}
	}
	match := matchBipartite(adj, len(out))
	var lost []string
	for i := range need {
		if match[i] < 0 {
			lost = append(lost, fmt.Sprintf("%s の要素 %d の仕様外のキー", lp, i))
		}
	}
	return lost
}

// matchBipartite は左の頂点 i から右の頂点 adj[i] への辺の最大マッチングを求め、
// 左の頂点ごとの相手(なければ -1)を返す。
func matchBipartite(adj [][]int, nRight int) []int {
	right := make([]int, nRight)
	for i := range right {
		right[i] = -1
	}
	var try func(i int, seen []bool) bool
	try = func(i int, seen []bool) bool {
		for _, j := range adj[i] {
			if seen[j] {
				continue
			}
			seen[j] = true
			if right[j] < 0 || try(right[j], seen) {
				right[j] = i
				return true
			}
		}
		return false
	}
	for i := range adj {
		try(i, make([]bool, nRight))
	}
	left := make([]int, len(adj))
	for i := range left {
		left[i] = -1
	}
	for j, i := range right {
		if i >= 0 {
			left[i] = j
		}
	}
	return left
}

// sameIdentity は、リスト lp の 2 つの要素の識別子(listIdentity)が同じかを返す。
func sameIdentity(a, b *yaml.Node, lp string) bool {
	for _, k := range listIdentity[lp] {
		av, aok := mappingValue(a, k)
		bv, bok := mappingValue(b, k)
		if aok != bok {
			return false
		}
		if !aok || sameValue(av, bv) {
			continue
		}
		if isTimestampKey(strings.TrimSuffix(lp, "[]") + "[]." + k) {
			ta, ok1 := specInstant(av)
			tb, ok2 := specInstant(bv)
			if ok1 && ok2 && ta.Equal(tb) {
				continue
			}
		}
		return false
	}
	return true
}

func isTimestampKey(p string) bool {
	for _, k := range timestampKeys {
		if k == p {
			return true
		}
	}
	return false
}
