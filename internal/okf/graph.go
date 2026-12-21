package okf

import (
	"cmp"
	"slices"
	"strings"
)

// Via は参照がどこに書かれていたか。
type Via string

// 参照の書かれた場所。
const (
	ViaLink         Via = "link"
	ViaResource     Via = "resource"
	ViaSource       Via = "sources[].resource"
	ViaComputation  Via = "computation"
	ViaExecutor     Via = "executor.resource"
	ViaAttester     Via = "attester.resource"
	ViaSupersededBy Via = "superseded_by"
)

// Ref は概念の中の 1 つの参照(リンクかパスフィールドの値)。
type Ref struct {
	Via     Via
	Value   string     // 書かれた値。リンクは CommonMark のエスケープと文字参照を解いた destination
	Target  Resolution // §6 の解決の結果
	Exists  bool       // Target がバンドルの中のファイルかディレクトリを指し、それが存在する
	Concept string     // Target が概念のファイルを指すならその ID(自分自身も含む)。ほかは ""
}

// Edge はバンドルグラフ(§6.4)の辺。From と To は概念の ID。
// リンクは別の概念へのものだけ、パスフィールドは自分自身へのものも辺になる(決定 D38)。
type Edge struct {
	From string
	To   string
	Via  Via
}

// pathRefs はパスフィールド(§6.2)の参照を、§6.2 の列挙の順に作る。値のないフィールドは参照にしない。
// computation は文字列のときの値(D60)。
func pathRefs(c *Concept, computation string) []Ref {
	type pathValue struct {
		via   Via
		value string
	}

	values := []pathValue{{ViaResource, c.Resource}}
	for _, s := range c.Sources {
		values = append(values, pathValue{ViaSource, s.Resource})
	}

	values = append(values, pathValue{ViaComputation, computation})
	if c.Executor != nil {
		values = append(values, pathValue{ViaExecutor, c.Executor.Resource})
	}

	if c.Attester != nil {
		values = append(values, pathValue{ViaAttester, c.Attester.Resource})
	}

	values = append(values, pathValue{ViaSupersededBy, c.SupersededBy})

	var refs []Ref

	for _, v := range values {
		if v.value != "" {
			refs = append(refs, Ref{Via: v.via, Value: v.value, Target: Resolve(c.Path, v.value)})
		}
	}

	return refs
}

// linkRefs は from の本文のリンクの参照を作る。destination が空のリンクも、何も指さない参照として残す。
func linkRefs(from string, links []string) []Ref {
	refs := make([]Ref, len(links))
	for i, l := range links {
		refs[i] = Ref{Via: ViaLink, Value: l, Target: Resolve(from, l)}
	}

	return refs
}

// isEdge は c の参照 r がバンドルグラフ(§6.4)の辺になるか。自分自身へのリンク(D38)と、deprecated でない
// 概念の superseded_by(D39)は辺にしない。
func isEdge(c *Concept, r Ref) bool {
	switch {
	case r.Concept == "":
		return false
	case r.Via == ViaLink:
		return r.Concept != c.ID
	case r.Via == ViaSupersededBy:
		return c.Status == StatusDeprecated
	default:
		return true
	}
}

// edges は概念の参照からバンドルグラフの辺を作る。From、To、Via の昇順で、重複なし。
func edges(concepts []*Concept) []Edge {
	var es []Edge

	for _, c := range concepts {
		for _, r := range c.Refs {
			if isEdge(c, r) {
				es = append(es, Edge{From: c.ID, To: r.Concept, Via: r.Via})
			}
		}
	}

	slices.SortFunc(es, func(a, b Edge) int {
		return cmp.Or(strings.Compare(a.From, b.From), strings.Compare(a.To, b.To), strings.Compare(string(a.Via), string(b.Via)))
	})

	return slices.Compact(es)
}
