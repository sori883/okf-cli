package okf

import (
	"fmt"
	"strings"
)

// このファイルは概念を引退させる関数を置く。okf deprecate が使う(決定 D68、D69)。
// SetField と同じく、frontmatter のほかのバイトを変えない。generated と verified は変えない。

// Deprecate は src の frontmatter の status を "deprecated" にし、supersededBy が空でなければ superseded_by を
// supersededBy(パスの値。渡したまま書く)にした結果を返す(決定 D68)。SetField(status) の後に
// SetField(superseded_by) をかけたものと同じで、両方を書けるときだけ結果を返す。supersededBy が空なら
// superseded_by は変えない。どちらの値も今と同じ文字列なら src と同じバイト列を返す。
// 書き換えられない形なら ErrNoFrontmatter か ErrNotEditable、URI 参照でない supersededBy は ErrInvalidValue。
func Deprecate(src []byte, supersededBy string) ([]byte, error) {
	out, err := SetField(src, "status", string(StatusDeprecated))
	if err != nil || supersededBy == "" {
		return out, err
	}

	return SetField(out, "superseded_by", supersededBy)
}

// DeprecateConcept は root のバンドルの概念 id に Deprecate をかけ、ファイルを原子的に書き換える。
// target は置き換え先の概念の ID で、ルートからのパスにして superseded_by に書く(D68)。空なら今の
// superseded_by を残す。id と target は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept)。
// 自分自身と循環は ErrInvalidValue。ファイルのバイト列が変わったかを返す。
func DeprecateConcept(root, id, target string) (changed bool, err error) {
	return editConcept(root, id, func(b *Bundle, c *Concept, src []byte) ([]byte, error) {
		p, err := b.replacementPath(c, target)
		if err != nil {
			return nil, err
		}

		return Deprecate(src, p)
	})
}

// replacementPath は、概念 c の置き換え先を ID が target の概念にするときに superseded_by に書くパスを返す。
// target が空なら、今の superseded_by を残すので ""。どちらの場合も、引退させた後に superseded_by の
// 連なりが循環しないことを確かめる(D68)。
func (b *Bundle) replacementPath(c *Concept, target string) (string, error) {
	const key = "superseded_by"

	if target == "" {
		return "", b.checkChain(c, b.Concept(supersededBy(c)))
	}

	to, err := b.Find(target)
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}

	if to == c {
		return "", fmt.Errorf("%s: %w: a concept cannot replace itself; give the ID of another concept", key, ErrInvalidValue)
	}

	if err := b.checkChain(c, to); err != nil {
		return "", err
	}

	p := conceptPath(to)
	// 書いたパスを読み直して、置き換え先のファイルに戻ることを確かめる。
	if got := Resolve(c.Path, p); got.Kind != ResolvedInBundle || got.Path != to.Path {
		return "", fmt.Errorf("%s: %w: okf cannot write a path that leads back to %s; write superseded_by by hand", key, ErrInvalidValue, to.Path)
	}

	return p, nil
}

// checkChain は、c の置き換え先を next にしたとき、next から superseded_by をたどって c に戻らず、同じ概念に
// 2 度当たらないことを確かめる(D68)。status は見ない。今 deprecated でない概念も、後で引退させれば
// 連なりに入るため。概念を指さない superseded_by に当たれば、そこで終わり。
func (b *Bundle) checkChain(c, next *Concept) error {
	seen := map[*Concept]bool{c: true}
	chain := []string{c.ID}

	for n := next; n != nil; n = b.Concept(supersededBy(n)) {
		chain = append(chain, n.ID)

		if seen[n] {
			return fmt.Errorf(
				"superseded_by: %w: the replacements would go in a circle (%s); change or remove superseded_by in one of these files by hand, or give another concept",
				ErrInvalidValue, strings.Join(chain, " -> "))
		}

		seen[n] = true
	}

	return nil
}

// conceptPath は、概念 c を指すルートからのパス(§6 規則 2)。要素ごとに percent-encoding する。
// 書き方は okf index のリンクと同じ(encodeSegment)。
func conceptPath(c *Concept) string {
	segs := strings.Split(c.Path, "/")
	for i, s := range segs {
		segs[i] = encodeSegment(s)
	}

	return "/" + strings.Join(segs, "/")
}
