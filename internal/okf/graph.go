package okf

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
