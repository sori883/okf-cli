package okf

import (
	"slices"
	"time"
)

// Query は okf list の絞り込み。同じフィールドの中は OR、フィールドどうしは AND。
// 空のフィールドは絞り込まない。
type Query struct {
	Types    []string
	Tags     []string
	Statuses []Status
	Tiers    []TrustTier
	Stale    bool      // Now の時点で fresh でない概念だけ
	Current  bool      // 現在の知識(§5.4)。superseded_by をたどる(決定 D44、D45)
	Now      time.Time // Stale のときだけ使う
}

// Row は List の 1 行。
type Row struct {
	Concept  *Concept
	Replaces []string // Current のとき、この行に置き換えられた deprecated の概念の ID(昇順)
}

// List は q で絞り込んだ概念を ID の昇順で返す(設計 3.5 の okf list)。
func (b *Bundle) List(q Query) []Row {
	if q.Current {
		panic("not implemented") // 現在の知識への絞り込みはステップ 3(設計 5.3)。
	}

	var rows []Row

	for _, c := range b.Concepts {
		if q.matches(c) {
			rows = append(rows, Row{Concept: c})
		}
	}

	return rows
}

// matches は c が q のすべてのフィールドに合うかを返す。同じフィールドの中は OR、空のフィールドは絞り込まない。
func (q Query) matches(c *Concept) bool {
	return anyOf(q.Types, c.Type) &&
		(len(q.Tags) == 0 || slices.ContainsFunc(c.Tags, func(t string) bool { return slices.Contains(q.Tags, t) })) &&
		anyOf(q.Statuses, c.Status) &&
		anyOf(q.Tiers, c.Tier) &&
		(!q.Stale || c.Freshness(q.Now) != Fresh)
}

// anyOf は want が空か、v を含むなら true。
func anyOf[T comparable](want []T, v T) bool {
	return len(want) == 0 || slices.Contains(want, v)
}
