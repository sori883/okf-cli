package refimpl

import (
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sori883/okf-cli/okfconformance"
	"go.yaml.in/yaml/v3"
)

// doc は読んだ .md ファイル 1 つ。
type doc struct {
	rel  string
	fm   *yaml.Node // frontmatter のマッピング。なければ nil
	body []byte
}

// loadDocs はバンドルの .md ファイルを読む。frontmatter が YAML のマッピングとして
// 読めないファイルは fm を nil にする(概念ではない)。
func loadDocs(b *bundle) []doc {
	var docs []doc
	for _, rel := range b.mdFiles() {
		data, ok := b.read(rel)
		if !ok {
			continue
		}
		fm, body, has, err := splitFrontmatter(data)
		d := doc{rel: rel, body: body}
		if has && err == nil {
			if m, err := parseFrontmatter(fm); err == nil {
				d.fm = m
			}
		}
		if has && err != nil {
			d.body = data
		}
		docs = append(docs, d)
	}
	return docs
}

// isConcept は §3.2 規則 1。
func (d doc) isConcept() bool {
	if isReserved(d.rel) || d.fm == nil {
		return false
	}
	_, ok := scalar(get(d.fm, "type"))
	return ok
}

func conceptID(rel string) string { return strings.TrimSuffix(rel, ".md") }

// Read は okfconformance.Consumer を満たす。
func (*Impl) Read(root string, now time.Time) (*okfconformance.Snapshot, error) {
	b, err := scan(root)
	if err != nil {
		return nil, err
	}
	snap := &okfconformance.Snapshot{Concepts: map[string]okfconformance.Concept{}}
	var concepts []doc
	for _, d := range loadDocs(b) {
		if d.isConcept() {
			concepts = append(concepts, d)
		}
	}
	isConceptPath := map[string]bool{}
	for _, d := range concepts {
		isConceptPath[d.rel] = true
	}
	seen := map[okfconformance.Edge]bool{}
	for _, d := range concepts {
		snap.Concepts[conceptID(d.rel)] = readConcept(b, d, now)
		for _, ref := range refs(d) {
			r := resolve(d.rel, ref)
			if r.Kind != okfconformance.ResolvedInBundle || !isConceptPath[r.Path] {
				continue
			}
			e := okfconformance.Edge{From: conceptID(d.rel), To: conceptID(r.Path)}
			if !seen[e] {
				seen[e] = true
				snap.Edges = append(snap.Edges, e)
			}
		}
	}
	return snap, nil
}

// refs は概念のリンク先とパスフィールドの値(§6.4)。
func refs(d doc) []string {
	out := links(d.body)
	for _, n := range []*yaml.Node{
		get(d.fm, "resource"),
		get(d.fm, "superseded_by"),
		get(d.fm, "computation"),
		get(get(d.fm, "executor"), "resource"),
		get(get(d.fm, "attester"), "resource"),
	} {
		if v, ok := scalar(n); ok {
			out = append(out, v)
		}
	}
	for _, s := range list(get(d.fm, "sources")) {
		if v, ok := scalar(get(s, "resource")); ok {
			out = append(out, v)
		}
	}
	return out
}

func readConcept(b *bundle, d doc, now time.Time) okfconformance.Concept {
	typ, _ := scalar(get(d.fm, "type"))
	c := okfconformance.Concept{
		Type:      typ,
		Status:    "stable",
		TrustTier: trustTier(d.fm),
		Fresh:     fresh(d.fm, now),
	}
	if st := get(d.fm, "status"); !absent(st) {
		// 語彙外の値はそのまま保つ(§11.2 規則 4)。スカラーでない値は stable ではない(§5.4)。
		if v, ok := scalar(st); ok {
			c.Status = v
		} else {
			raw, _ := yaml.Marshal(st)
			c.Status = strings.TrimSpace(string(raw))
		}
	}
	for _, t := range list(get(d.fm, "tags")) {
		if v, ok := scalar(t); ok {
			c.Tags = append(c.Tags, v)
		}
	}
	for _, s := range list(get(d.fm, "sources")) {
		res, ok := scalar(get(s, "resource"))
		if !ok {
			continue
		}
		id, _ := scalar(get(s, "id"))
		src := okfconformance.Source{ID: id, Resource: res}
		if n, ok := coreInt(get(s, "usage_count")); ok {
			src.UsageCount = &n
			w := get(s, "usage_window")
			if absent(w) {
				w = get(d.fm, "usage_window")
			}
			src.UsageWindow = window(w)
		}
		if t, ok := parseTimestamp(get(s, "last_modified")); ok {
			src.LastModified = t.UTC()
		}
		c.Sources = append(c.Sources, src)
	}
	for _, p := range list(get(d.fm, "parameters")) {
		name, ok1 := scalar(get(p, "name"))
		typ, ok2 := scalar(get(p, "type"))
		if !ok1 || !ok2 {
			continue
		}
		req := get(p, "required")
		c.Parameters = append(c.Parameters, okfconformance.Parameter{
			Name: name, Type: typ,
			Required: req != nil && req.Tag == "!!bool" && strings.EqualFold(req.Value, "true"),
		})
	}
	c.Computation = findComputation(b, d)
	c.Runtime, _ = scalar(get(d.fm, "runtime"))
	for _, r := range list(get(get(d.fm, "executor"), "receipt")) {
		if v, ok := scalar(r); ok {
			c.Receipt = append(c.Receipt, v)
		}
	}
	_, hasRuntime := scalar(get(d.fm, "runtime"))
	c.Attestable = typ == "Attested Computation" && hasRuntime && !absent(get(d.fm, "attester")) && c.Computation != nil
	return c
}

// coreInt は YAML 1.2 core schema の整数(§4)。10 進数(先頭の 0 も 10 進数)、0o の 8 進数、0x の 16 進数。
// 引用符付きのスカラーは文字列なので整数ではない。
func coreInt(n *yaml.Node) (int64, bool) {
	v, ok := scalar(n)
	if !ok {
		return 0, false
	}
	if n.Style&yaml.TaggedStyle != 0 {
		// 明示的なタグが型を決める(`!!int "5"` は整数、`!!str 5` は文字列)
		if n.Tag != "!!int" {
			return 0, false
		}
	} else if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return 0, false
	}
	var base int
	switch {
	case decInt.MatchString(v):
		base = 10
		v = strings.TrimPrefix(v, "+")
	case octInt.MatchString(v):
		base, v = 8, v[2:]
	case hexInt.MatchString(v):
		base, v = 16, v[2:]
	default:
		return 0, false
	}
	i, err := strconv.ParseInt(v, base, 64)
	return i, err == nil
}

var (
	decInt = regexp.MustCompile(`^[-+]?[0-9]+$`)
	octInt = regexp.MustCompile(`^0o[0-7]+$`)
	hexInt = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
)

// window は usage_window の { from, to }。読めなければ nil。
func window(n *yaml.Node) *okfconformance.Window {
	from, ok1 := parseTimestamp(get(n, "from"))
	to, ok2 := parseTimestamp(get(n, "to"))
	if !ok1 || !ok2 {
		return nil
	}
	return &okfconformance.Window{From: from.UTC(), To: to.UTC()}
}

// CurrentKnowledge は okfconformance.CurrentKnowledgeFilter を満たす。
// status が draft か stable(欠落を含む)の概念を返す。deprecated と未知の値は除く(§5.4)。
func (i *Impl) CurrentKnowledge(root string) ([]string, error) {
	snap, err := i.Read(root, time.Time{})
	if err != nil {
		return nil, err
	}
	var out []string
	for id, c := range snap.Concepts {
		if c.Status == "stable" || c.Status == "draft" {
			out = append(out, id)
		}
	}
	return out, nil
}

// trustTier は §5.3。
func trustTier(fm *yaml.Node) okfconformance.TrustTier {
	var genAt time.Time
	hasGen := false
	if g := get(fm, "generated"); !absent(g) {
		t, ok := parseTimestamp(get(g, "at"))
		if !ok {
			// generated.at を解釈できない場合、どの事象も current とは言えない(安全側)。
			return okfconformance.Unverified
		}
		genAt, hasGen = t, true
	}
	tier := okfconformance.Unverified
	for _, ev := range list(get(fm, "verified")) {
		by, ok1 := scalar(get(ev, "by"))
		at, ok2 := parseTimestamp(get(ev, "at"))
		if !ok1 || !ok2 {
			continue
		}
		if hasGen && at.Before(genAt) {
			continue
		}
		if strings.HasPrefix(by, "human:") {
			return okfconformance.HumanReviewed
		}
		tier = okfconformance.MachineConfirmed
	}
	return tier
}

// fresh は §5.5。
func fresh(fm *yaml.Node, now time.Time) bool {
	n := get(fm, "stale_after")
	if absent(n) {
		return true
	}
	t, ok := parseTimestamp(n)
	return ok && now.Before(t)
}

// findComputation は §10.3。
func findComputation(b *bundle, d doc) *okfconformance.Computation {
	if v, ok := scalar(get(d.fm, "computation")); ok {
		r := resolve(d.rel, v)
		if r.Kind != okfconformance.ResolvedInBundle {
			return nil
		}
		data, ok := b.read(r.Path)
		if !ok {
			return nil
		}
		return &okfconformance.Computation{Path: r.Path, Code: string(data)}
	}
	if code, ok := inlineComputation(d.body); ok {
		return &okfconformance.Computation{Code: code}
	}
	return nil
}

// Resolve は okfconformance.Consumer を満たす。
func (*Impl) Resolve(from, ref string) okfconformance.Resolution { return resolve(from, ref) }

// resolve は §6 の 3 規則。
func resolve(from, ref string) okfconformance.Resolution {
	if uriScheme.MatchString(ref) {
		return okfconformance.Resolution{Kind: okfconformance.ResolvedURL}
	}
	ref, _, _ = strings.Cut(ref, "#")
	ref, _, _ = strings.Cut(ref, "?")
	if ref == "" {
		return okfconformance.Resolution{Kind: okfconformance.ResolvedInBundle, Path: from}
	}
	var stack []string
	if strings.HasPrefix(ref, "/") {
		ref = ref[1:]
	} else if dir := path.Dir(from); dir != "." {
		stack = strings.Split(dir, "/")
	}
	for _, seg := range strings.Split(ref, "/") {
		if dec, err := url.PathUnescape(seg); err == nil {
			seg = dec
		}
		switch seg {
		case "", ".":
		case "..":
			if len(stack) == 0 {
				return okfconformance.Resolution{Kind: okfconformance.ResolvedExternal}
			}
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, seg)
		}
	}
	return okfconformance.Resolution{Kind: okfconformance.ResolvedInBundle, Path: strings.Join(stack, "/")}
}
