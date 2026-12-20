package okf

// Read は root のバンドルを 1 回走査し、すべてのファイルを解釈する。
// 内容の問題では失敗しない(Diagnostics に入れる)。error を返すのは、
// root が存在しない・ディレクトリでない場合と、読めないファイルがある場合(*ReadError)だけ。
func Read(root string) (*Bundle, error) { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// Bundle は 1 回の走査の結果。作った後は変えない。
type Bundle struct {
	Root        string       // 絶対パス。シンボリックリンクを 1 回だけ解いた形
	Meta        Meta         // バンドルルートの index.md の frontmatter
	Concepts    []*Concept   // ID の昇順
	Edges       []Edge       // §6.4 の辺。From、To、Via の昇順。重複なし
	Diagnostics []Diagnostic // Path、Line、Code、Message の昇順
}

// Concept は ID が id の概念を返す。なければ nil。
func (b *Bundle) Concept(id string) *Concept { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// Conformant は §11.1 の意味で適合なら true(重さが Violation の診断がない)。
func (b *Bundle) Conformant() bool { panic("not implemented") }

// Incoming は To が id の辺を、From、Via の昇順で返す。
func (b *Bundle) Incoming(id string) []Edge { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// List は q で絞り込んだ概念を ID の昇順で返す(設計 3.3 の okf list)。
func (b *Bundle) List(q Query) []Row { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。

// Meta はバンドルルートの index.md の frontmatter(§8.1)。欠落は ""。
type Meta struct {
	Version     string // okf_version
	Title       string
	Description string
	License     string
}
