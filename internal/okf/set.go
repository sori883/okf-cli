package okf

// SetField は src の frontmatter のトップレベルのキー key に文字列 value を設定した結果を返す。
// 変えるのは値のバイト列だけ(キーが新しければ 1 行足すだけ)。決定 D47〜D50。
func SetField(src []byte, key, value string) ([]byte, error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// SetConceptField は root のバンドルの概念 id に SetField をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept。ID の規則 D51 はかけない)。
// ファイルのバイト列が変わったかを返す。
func SetConceptField(root, id, key, value string) (changed bool, err error) { //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
	panic("not implemented")
}
