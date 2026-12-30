package okf

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// attestedComputation は computation の契約を持つ概念の type(§10.1)。
const attestedComputation = "Attested Computation"

// concept は frontmatter のマッピング m と本文 body を、仕様の家族ごとに解釈する。m の type は
// 欠落の形でないスカラー(addMarkdown が確かめる)。バンドル全体を見ないと決まらないもの(Ref の Exists と
// Concept、ファイルの computation、Attestation)は Read が後で埋める。
func (r *reader) concept(m *yaml.Node, fm, body []byte) *Concept {
	top := value{node: m}
	c := &Concept{
		ID:           strings.TrimSuffix(r.path, ".md"),
		Path:         r.path,
		Type:         r.str(top.key("type")),
		Title:        r.str(top.key("title")),
		Description:  r.str(top.key("description")),
		Resource:     r.str(top.key("resource")),
		Tags:         r.texts(top.key("tags")),
		Status:       r.status(top.key("status")),
		SupersededBy: r.str(top.key("superseded_by")),
		StaleAfter:   r.timestamp(top.key("stale_after")),
		Sources:      r.sources(top),
		Runtime:      r.str(top.key("runtime")),
		Parameters:   r.parameters(top.key("parameters")),
		Executor:     r.executor(top.key("executor")),
		Attester:     r.attester(top.key("attester")),
		Frontmatter:  string(fm),
		Body:         string(body),
		node:         m,
	}
	c.Generated, c.Verified = r.trust(top)
	c.Tier = tier(c.Verified)

	doc := parseBody(body)
	cv := top.key("computation")
	computation := present(cv.node)
	// computation があれば本文に戻らない。文字列でなければ見つからない(§10.3 規則 1、D60)。
	if c.Type == attestedComputation && computation == nil {
		c.Computation = inlineComputation(doc, body)
	}

	var computationPath string
	if isString(computation) {
		computationPath = computation.Value
	} else if computation != nil {
		r.malformed(cv, "a string")
	}

	c.Refs = append(pathRefs(c, computationPath), linkRefs(c.Path, bodyLinks(doc))...)

	return c
}

// sources は sources(§5.1)を読む。resource のないエントリは捨てる(§11.2 規則 3)。捨てるエントリも
// 値をすべて読み、1 回で問題をすべて警告する。エントリの usage_window が欠落の形なら最上位の期間を使い、
// 不正なら期間なしにする(D23)。
func (r *reader) sources(top value) []Source {
	window := r.window(top.key("usage_window"))

	var out []Source

	for _, e := range r.entries(top.key("sources")) {
		s := Source{
			ID:           r.str(e.key("id")),
			Resource:     r.str(e.key("resource")),
			Title:        r.str(e.key("title")),
			Author:       Actor(r.str(e.key("author"))),
			UsageCount:   r.count(e.key("usage_count")),
			LastModified: r.timestamp(e.key("last_modified")),
			UsageWindow:  window,
		}
		if w := e.key("usage_window"); present(w.node) != nil {
			s.UsageWindow = r.window(w)
		}

		if r.required(e, "resource", s.Resource) {
			out = append(out, s)
		}
	}

	return out
}

// window は usage_window を読む。マッピングで、from と to の両方を解釈できるときだけ期間がある。
// 片方の端がなくても、解釈できなくても警告する(D23)。
func (r *reader) window(v value) *Window {
	if !r.mapping(v) {
		return nil
	}

	from, to := r.timestamp(v.key("from")), r.timestamp(v.key("to"))
	if from.Raw == "" || to.Raw == "" {
		r.malformed(v, "a mapping with from and to")
	}

	if !from.Valid || !to.Valid {
		return nil
	}

	return &Window{From: from.Time, To: to.Time}
}

// trust は generated と verified(§5.2)を読み、事象ごとに current(§5.3)を決める。
// by か at のない事象は捨てる。
func (r *reader) trust(top value) (*Generated, []Verification) {
	g := r.generated(top.key("generated"))

	var vs []Verification

	for _, e := range r.entries(top.key("verified")) {
		by, at := r.str(e.key("by")), r.timestamp(e.key("at"))

		// 両方を確かめて、欠けたキーをすべて警告する。
		hasBy, hasAt := r.required(e, "by", by), r.required(e, "at", at.Raw)
		if hasBy && hasAt {
			vs = append(vs, Verification{By: Actor(by), At: at, Current: isCurrent(g, at)})
		}
	}

	return g, vs
}

// generated は generated を読む。欠落なら nil。マッピングでなければ by も at もない generated で、
// どの事象も current にしない。at がないときも同じ(D25)。by の欠落は at で決める(D26)。
func (r *reader) generated(v value) *Generated {
	if present(v.node) == nil {
		return nil
	}

	g := &Generated{}
	if !r.mapping(v) {
		return g
	}

	g.By = Actor(r.str(v.key("by")))
	if g.By == "" {
		r.warn(v, CodeMissingRequiredKey, "generated has no by")
	}

	g.At = r.timestamp(v.key("at"))
	if g.At.Raw == "" {
		r.malformed(v, "a mapping with at")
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

// parameters は parameters(§10.2)を読む。name か type のないエントリは捨てる。捨てるエントリも値をすべて読む。
func (r *reader) parameters(v value) []Parameter {
	var out []Parameter

	for _, e := range r.entries(v) {
		p := Parameter{Name: r.str(e.key("name")), Type: r.str(e.key("type")), Required: r.boolean(e.key("required"))}

		// 両方を確かめて、欠けたキーをすべて警告する。
		hasName, hasType := r.required(e, "name", p.Name), r.required(e, "type", p.Type)
		if hasName && hasType {
			out = append(out, p)
		}
	}

	return out
}

// executor は executor(§10.2)を読む。マッピングでなければ nil(D21)。
func (r *reader) executor(v value) *Executor {
	if !r.mapping(v) {
		return nil
	}

	return &Executor{Resource: r.str(v.key("resource")), Receipt: r.texts(v.key("receipt"))}
}

// attester は attester(§10.2)を読む。マッピングでなければ nil(D21)。
func (r *reader) attester(v value) *Attester {
	if !r.mapping(v) {
		return nil
	}

	return &Attester{Resource: r.str(v.key("resource"))}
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
