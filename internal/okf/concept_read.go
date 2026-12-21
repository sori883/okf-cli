package okf

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// attestedComputation は computation の契約を持つ概念の type(§10.1)。
const attestedComputation = "Attested Computation"

// readConcept は p の frontmatter のマッピング m と本文 body を、仕様の家族ごとに解釈する。
// type がない、または文字列でもスカラーでもなければ概念ではなく nil(§3.2 規則 1、D14)。
// バンドル全体を見ないと決まらないもの(Ref の Exists と Concept、ファイルの computation、Attestation)は
// Read が後で埋める。
func readConcept(p string, m *yaml.Node, fm, body []byte) *Concept {
	typ := field(m, "type")
	if typ == nil || typ.Kind != yaml.ScalarNode {
		return nil
	}

	c := &Concept{
		ID:           strings.TrimSuffix(p, ".md"),
		Path:         p,
		Type:         stringValue(typ),
		Title:        stringValue(field(m, "title")),
		Description:  stringValue(field(m, "description")),
		Resource:     stringValue(field(m, "resource")),
		Tags:         texts(lookup(m, "tags")),
		Status:       readStatus(lookup(m, "status")),
		SupersededBy: stringValue(field(m, "superseded_by")),
		StaleAfter:   readTimestamp(lookup(m, "stale_after")),
		Sources:      readSources(m),
		Runtime:      stringValue(field(m, "runtime")),
		Parameters:   readParameters(lookup(m, "parameters")),
		Executor:     readExecutor(lookup(m, "executor")),
		Attester:     readAttester(lookup(m, "attester")),
		Frontmatter:  string(fm),
	}
	c.Generated, c.Verified = readTrust(m)
	c.Tier = tier(c.Verified)

	doc := parseBody(body)
	computation := field(m, "computation")
	// computation があれば本文に戻らない。文字列でなければ見つからない(§10.3 規則 1、D60)。
	if c.Type == attestedComputation && computation == nil {
		c.Computation = inlineComputation(doc, body)
	}

	var computationPath string
	if isString(computation) {
		computationPath = computation.Value
	}

	c.Refs = append(pathRefs(c, computationPath), linkRefs(c.Path, bodyLinks(doc))...)

	return c
}

// readSources は sources(§5.1)を読む。resource のないエントリは捨てる(§11.2 規則 3)。
// エントリの usage_window が欠落の形なら最上位の期間を使い、不正なら期間なしにする(D23)。
func readSources(m *yaml.Node) []Source {
	top := readWindow(lookup(m, "usage_window"))

	var out []Source

	for _, e := range entries(lookup(m, "sources")) {
		resource := stringValue(field(e, "resource"))
		if resource == "" {
			continue
		}

		window := top
		if w := field(e, "usage_window"); w != nil {
			window = readWindow(w)
		}

		out = append(out, Source{
			ID:           stringValue(field(e, "id")),
			Resource:     resource,
			Title:        stringValue(field(e, "title")),
			Author:       Actor(stringValue(field(e, "author"))),
			UsageCount:   readCount(lookup(e, "usage_count")),
			LastModified: readTimestamp(lookup(e, "last_modified")),
			UsageWindow:  window,
		})
	}

	return out
}

// readWindow は usage_window を読む。マッピングで、from と to の両方を解釈できるときだけ期間がある(D23)。
func readWindow(n *yaml.Node) *Window {
	m := mapping(n)
	if m == nil {
		return nil
	}

	from, to := readTimestamp(lookup(m, "from")), readTimestamp(lookup(m, "to"))
	if !from.Valid || !to.Valid {
		return nil
	}

	return &Window{From: from.Time, To: to.Time}
}

// readTrust は generated と verified(§5.2)を読み、事象ごとに current(§5.3)を決める。
// by と at の両方がない事象は捨てる。
func readTrust(m *yaml.Node) (*Generated, []Verification) {
	g := readGenerated(field(m, "generated"))

	var vs []Verification

	for _, e := range entries(lookup(m, "verified")) {
		by, at := stringValue(field(e, "by")), readTimestamp(lookup(e, "at"))
		if by == "" || at.Raw == "" {
			continue
		}

		vs = append(vs, Verification{By: Actor(by), At: at, Current: isCurrent(g, at)})
	}

	return g, vs
}

// readGenerated は generated を読む。欠落なら nil。マッピングでなければ by も at もない generated で、
// どの事象も current にしない(D25)。by の欠落は at で決める(D26)。
func readGenerated(n *yaml.Node) *Generated {
	if n == nil {
		return nil
	}

	g := &Generated{}
	if m := mapping(n); m != nil {
		g.By = Actor(stringValue(field(m, "by")))
		g.At = readTimestamp(lookup(m, "at"))
	}

	return g
}

// isCurrent は at の事象が §5.3 の current か。generated がなければ at を解釈できる事象(D27)、
// あれば at を generated.at と比べられて、同じか後の事象(D25)。
func isCurrent(g *Generated, at Timestamp) bool {
	return at.Valid && (g == nil || g.At.Valid && !at.Time.Before(g.At.Time))
}

// tier は current な事象から信頼のティアを決める(§5.3、§7)。
func tier(vs []Verification) TrustTier {
	t := Unverified

	for _, v := range vs {
		switch {
		case !v.Current:
		case v.By.Human():
			return HumanReviewed
		default:
			t = MachineConfirmed
		}
	}

	return t
}

// readParameters は parameters(§10.2)を読む。name か type のないエントリは捨てる。
func readParameters(n *yaml.Node) []Parameter {
	var out []Parameter

	for _, e := range entries(n) {
		p := Parameter{
			Name:     stringValue(field(e, "name")),
			Type:     stringValue(field(e, "type")),
			Required: isTrue(lookup(e, "required")),
		}
		if p.Name != "" && p.Type != "" {
			out = append(out, p)
		}
	}

	return out
}

// readExecutor は executor(§10.2)を読む。マッピングでなければ nil(D21)。
func readExecutor(n *yaml.Node) *Executor {
	m := mapping(n)
	if m == nil {
		return nil
	}

	return &Executor{Resource: stringValue(field(m, "resource")), Receipt: texts(lookup(m, "receipt"))}
}

// readAttester は attester(§10.2)を読む。マッピングでなければ nil(D21)。
func readAttester(n *yaml.Node) *Attester {
	m := mapping(n)
	if m == nil {
		return nil
	}

	return &Attester{Resource: stringValue(field(m, "resource"))}
}

// attestation は静的な契約がそろっているかを決める(§10.2、§10.3、D40〜D43)。type が
// Attested Computation でなければ、ほかの条件は当てはまらないので type だけを欠けたものとする。
func attestation(c *Concept) Attestation {
	if c.Type != attestedComputation {
		return Attestation{Missing: []string{MissingType}}
	}

	var missing []string
	if c.Runtime == "" {
		missing = append(missing, MissingRuntime)
	}

	if c.Attester == nil || c.Attester.Resource == "" {
		missing = append(missing, MissingAttester)
	}

	if c.Computation == nil {
		missing = append(missing, MissingComputation)
	}

	return Attestation{Attestable: len(missing) == 0, Missing: missing}
}
