package okf

import (
	"cmp"
	"slices"
	"time"
)

// Reason は見直しが要る理由(設計 3.13)。
type Reason string

// 見直しが要る理由の値。
const (
	ReasonExpired         Reason = "expired"
	ReasonMalformedExpiry Reason = "malformed-expiry"
	ReasonExpiresSoon     Reason = "expires-soon"
	ReasonChanged         Reason = "changed-since-verification"
	ReasonNeverVerified   Reason = "never-verified"
)

// reasonOrder は理由の急ぐ順。
var reasonOrder = []Reason{ReasonExpired, ReasonMalformedExpiry, ReasonExpiresSoon, ReasonChanged, ReasonNeverVerified}

// Review は見直しが要る概念 1 つ。
type Review struct {
	Concept *Concept
	Reasons []Reason // 急ぐ順。空ではない
}

// Review は、List と同じに q で絞り込んだ概念のうち、見直しが要るものを急ぐ順に返す(設計 3.13、決定 D77)。
// 期限が q.Now より後で soon 以前なら、期限間近とする。soon がゼロなら期限間近は理由にしない。
// deprecated の概念は、q が選んでいても返さない。
func (b *Bundle) Review(q Query, soon time.Time) []Review {
	var out []Review

	for _, r := range b.List(q) {
		if r.Concept.Status == StatusDeprecated {
			continue
		}

		if reasons := r.Concept.reasons(q.Now, soon); len(reasons) > 0 {
			out = append(out, Review{Concept: r.Concept, Reasons: reasons})
		}
	}

	// List は ID の昇順なので、同じ順位の概念は ID の順に残る。
	slices.SortStableFunc(out, func(x, y Review) int {
		first := x.Reasons[0]
		if c := cmp.Compare(slices.Index(reasonOrder, first), slices.Index(reasonOrder, y.Reasons[0])); c != 0 {
			return c
		}

		if first == ReasonExpired || first == ReasonExpiresSoon {
			return x.Concept.StaleAfter.Time.Compare(y.Concept.StaleAfter.Time)
		}

		return 0
	})

	return out
}

// reasons は c の見直しが要る理由を、reasonOrder の順に返す。
func (c *Concept) reasons(now, soon time.Time) []Reason {
	var out []Reason

	switch c.Freshness(now) {
	case Stale:
		out = append(out, ReasonExpired)
	case MalformedStaleAfter:
		out = append(out, ReasonMalformedExpiry)
	case Fresh:
		if c.StaleAfter.Valid && !soon.IsZero() && !c.StaleAfter.Time.After(soon) {
			out = append(out, ReasonExpiresSoon)
		}
	}

	if c.Tier == Unverified {
		if slices.ContainsFunc(c.Verified, func(v Verification) bool { return v.At.Valid }) {
			out = append(out, ReasonChanged)
		} else {
			out = append(out, ReasonNeverVerified)
		}
	}

	return out
}
