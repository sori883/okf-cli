package okf_test

import (
	"time"

	"github.com/sori883/okf-cli/internal/okf"
	"github.com/sori883/okf-cli/okfconformance"
)

// Read は層 B(okfconformance.Consumer)。
func (adapter) Read(root string, now time.Time) (*okfconformance.Snapshot, error) {
	b, err := okf.Read(root)
	if err != nil {
		return nil, err
	}
	s := &okfconformance.Snapshot{Concepts: map[string]okfconformance.Concept{}}
	for _, c := range b.Concepts {
		s.Concepts[c.ID] = suiteConcept(c, now)
	}
	for _, e := range b.Edges {
		s.Edges = append(s.Edges, okfconformance.Edge{From: e.From, To: e.To})
	}
	return s, nil
}

func suiteConcept(c *okf.Concept, now time.Time) okfconformance.Concept {
	sc := okfconformance.Concept{
		Type:       c.Type,
		Tags:       c.Tags,
		Status:     string(c.Status),
		TrustTier:  okfconformance.TrustTier(c.Tier),
		Fresh:      c.Freshness(now) == okf.Fresh,
		Attestable: c.Attestation.Attestable,
		Runtime:    c.Runtime,
	}
	if c.Computation != nil {
		sc.Computation = &okfconformance.Computation{Path: c.Computation.Path, Code: c.Computation.Code}
	}
	if c.Executor != nil {
		sc.Receipt = c.Executor.Receipt
	}
	for _, s := range c.Sources {
		ss := okfconformance.Source{ID: s.ID, Resource: s.Resource, UsageCount: s.UsageCount}
		if s.LastModified.Valid {
			ss.LastModified = s.LastModified.Time
		}
		if s.UsageWindow != nil {
			ss.UsageWindow = &okfconformance.Window{From: s.UsageWindow.From, To: s.UsageWindow.To}
		}
		sc.Sources = append(sc.Sources, ss)
	}
	for _, p := range c.Parameters {
		sc.Parameters = append(sc.Parameters, okfconformance.Parameter{Name: p.Name, Type: p.Type, Required: p.Required})
	}
	return sc
}

// Resolve は層 B の解決(okfconformance.Consumer)。
func (adapter) Resolve(from, ref string) okfconformance.Resolution {
	r := okf.Resolve(from, ref)
	switch r.Kind {
	case okf.ResolvedURL:
		return okfconformance.Resolution{Kind: okfconformance.ResolvedURL}
	case okf.ResolvedInBundle:
		return okfconformance.Resolution{Kind: okfconformance.ResolvedInBundle, Path: r.Path}
	default:
		// external と unresolved は、どちらも読まず、辺にもならない。
		// スイートは unresolved になる値(作らないセル)を問わない。
		return okfconformance.Resolution{Kind: okfconformance.ResolvedExternal}
	}
}
