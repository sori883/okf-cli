package okf

// DiffIndexes は WriteIndexes が書き換える index.md のバンドル相対パスを昇順で返す。何も書かない。
func DiffIndexes(root string) ([]string, error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// WriteIndexes は index.md を作り直し(決定 D54)、内容の変わったファイルのパスを昇順で返す。
// ファイルごとに原子的に置き換える。途中で失敗したら、それまでに置き換えたファイルのパスと error を返す(決定 D55)。
func WriteIndexes(root string) (written []string, err error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
