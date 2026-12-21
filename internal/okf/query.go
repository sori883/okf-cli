package okf

import "time"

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
