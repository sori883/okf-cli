package okf

import (
	"slices"
	"time"
)

// Query は okf list、okf review、okf search の絞り込み。同じフィールドの中は OR、フィールドどうしは AND。
// 空のフィールドは絞り込まない。
type Query struct {
	Types    []string
	Tags     []string
	Statuses []Status
	Tiers    []TrustTier
	Stale    bool      // Now の時点で fresh でない概念だけ
	Fresh    bool      // Now の時点で fresh な概念だけ(決定 D76)
	Current  bool      // 現在の知識(§5.4)。superseded_by をたどる(決定 D44、D45)
	Now      time.Time // Stale と Fresh、Review の期限切れに使う

	// HideDeprecated は deprecated の概念を除く。superseded_by はたどらない。
	// Statuses で status を選んだときと Current のときは効かない(決定 D74)。
	HideDeprecated bool

	fields map[string][]string // Filter で足した、ほかのキーと値
}

// Filter は、frontmatter のトップレベルのキー key の値が value の概念だけに絞る(決定 D75)。
// type、tags、status は、Types、Tags、Statuses に足すのと同じ。
func (q *Query) Filter(key, value string) {
	switch key {
	case "type":
		q.Types = append(q.Types, value)
	case "tags":
		q.Tags = append(q.Tags, value)
	case "status":
		q.Statuses = append(q.Statuses, Status(value))
	default:
		if q.fields == nil {
			q.fields = map[string][]string{}
		}

		q.fields[key] = append(q.fields[key], value)
	}
}

// Row は List の 1 行。
type Row struct {
	Concept  *Concept
	Replaces []string // Current のとき、この行に置き換えられた deprecated の概念の ID(昇順)
}

// List は q で絞り込んだ概念を ID の昇順で返す(設計 3.5 の okf list)。
// Current のときは、ほかのフィールドに合う概念のうち現在のものと、ほかのフィールドに合う deprecated の
// 概念の置き換え先を行にする。置き換え先はほかのフィールドに合わなくてよい。
func (b *Bundle) List(q Query) []Row {
	rows, _ := b.rows(q, func(*Concept) bool { return true })

	return rows
}

// rows は、q に合い hit が true を返す概念から、List と Search の行を作る。hidden は、そのうち
// HideDeprecated だけを理由に除いた概念の数。置き換え先には、q も hit もかけない。
func (b *Bundle) rows(q Query, hit func(*Concept) bool) (rows []Row, hidden int) {
	kept := map[*Concept]bool{}
	replaces := map[*Concept][]string{} // 置き換え先から、それを置き換え先とした deprecated の概念の ID

	for _, c := range b.Concepts {
		switch {
		case !q.matches(c), !hit(c):
		case q.hides(c):
			hidden++
		case !q.Current || c.Status.Current():
			kept[c] = true
		case c.Status == StatusDeprecated:
			if to := b.replacement(c); to != nil {
				kept[to] = true
				// Concepts は ID の昇順なので、Replaces も昇順になる。
				replaces[to] = append(replaces[to], c.ID)
			}
		}
	}

	for _, c := range b.Concepts {
		if kept[c] {
			rows = append(rows, Row{Concept: c, Replaces: replaces[c]})
		}
	}

	return rows, hidden
}

// replacement は deprecated の c から superseded_by を順にたどり、最初に現れた現在の概念を返す(D45)。
// 循環、概念を指さない superseded_by(存在しない先、概念でない先、superseded_by がない)、語彙外の
// status の先では nil。たどる途中の概念には Query をかけない。
func (b *Bundle) replacement(c *Concept) *Concept {
	seen := map[*Concept]bool{}
	for c != nil && c.Status == StatusDeprecated && !seen[c] {
		seen[c] = true
		c = b.Concept(supersededBy(c))
	}

	if c == nil || !c.Status.Current() {
		return nil
	}

	return c
}

// supersededBy は c の superseded_by が指す概念の ID を返す。概念を指さなければ ""。
func supersededBy(c *Concept) string {
	i := slices.IndexFunc(c.Refs, func(r Ref) bool { return r.Via == ViaSupersededBy })
	if i < 0 {
		return ""
	}

	return c.Refs[i].Concept
}

// matches は c が q のすべてのフィールドに合うかを返す。同じフィールドの中は OR、空のフィールドは絞り込まない。
func (q Query) matches(c *Concept) bool {
	for key, want := range q.fields {
		if !c.has(key, want) {
			return false
		}
	}

	return anyOf(q.Types, c.Type) &&
		(len(q.Tags) == 0 || slices.ContainsFunc(c.Tags, func(t string) bool { return slices.Contains(q.Tags, t) })) &&
		anyOf(q.Statuses, c.Status) &&
		anyOf(q.Tiers, c.Tier) &&
		(!q.Stale || c.Freshness(q.Now) != Fresh) &&
		(!q.Fresh || c.Freshness(q.Now) == Fresh)
}

// has は、frontmatter のキー key の値(リストならどれかの要素)が want のどれかなら true。
// 欠落の形とマッピングは、どの値にも合わない(決定 D75)。
func (c *Concept) has(key string, want []string) bool {
	return slices.ContainsFunc(items(value{node: c.node}.key(key)), func(v value) bool {
		s := stringValue(v.node)

		return s != "" && slices.Contains(want, s)
	})
}

// hides は HideDeprecated で c を除くなら true。
func (q Query) hides(c *Concept) bool {
	return q.HideDeprecated && !q.Current && len(q.Statuses) == 0 && c.Status == StatusDeprecated
}

// anyOf は want が空か、v を含むなら true。
func anyOf[T comparable](want []T, v T) bool {
	return len(want) == 0 || slices.Contains(want, v)
}
