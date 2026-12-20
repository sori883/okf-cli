package okfconformance

// このファイルは、行列の次元を掛け合わせる補助。
//
// 行列は「規則ごとに、仕様から読み取れる入力の同値類」を次元として持ち、次元の値の組をセルにする。
// 相互作用しうる次元は全組み合わせ(product)で掛け合わせる。全組み合わせが多すぎるときは、
// どの 2 つの次元の値の組も少なくとも 1 つのセルに現れる組み合わせ(pairwise)にする。
// どちらも次元の値の一覧から作るので、次元に値を 1 つ足すと、その値を含むセルがすべて増える。

// product は各次元の値の数 sizes の全組み合わせを、辞書順に返す。
func product(sizes ...int) [][]int {
	out := [][]int{{}}
	for _, n := range sizes {
		var next [][]int
		for _, prefix := range out {
			for i := range n {
				row := append(append([]int(nil), prefix...), i)
				next = append(next, row)
			}
		}
		out = next
	}
	return out
}

// pairwise は、どの 2 つの次元の値の組も少なくとも 1 行に現れる行の集まりを返す(決定論的な貪欲法)。
// 全組み合わせの中から、まだ現れていない組を最も多く含む行を順に選ぶ(同点なら辞書順で先の行)。
func pairwise(sizes ...int) [][]int {
	if len(sizes) <= 2 {
		return product(sizes...)
	}
	type pair struct{ a, va, b, vb int }
	need := map[pair]bool{}
	for a := range sizes {
		for b := a + 1; b < len(sizes); b++ {
			for va := range sizes[a] {
				for vb := range sizes[b] {
					need[pair{a, va, b, vb}] = true
				}
			}
		}
	}
	all := product(sizes...)
	var out [][]int
	for len(need) > 0 {
		best, bestN := -1, 0
		for i, row := range all {
			n := 0
			for a := range row {
				for b := a + 1; b < len(row); b++ {
					if need[pair{a, row[a], b, row[b]}] {
						n++
					}
				}
			}
			if n > bestN {
				best, bestN = i, n
			}
		}
		row := all[best]
		for a := range row {
			for b := a + 1; b < len(row); b++ {
				delete(need, pair{a, row[a], b, row[b]})
			}
		}
		out = append(out, row)
	}
	return out
}
