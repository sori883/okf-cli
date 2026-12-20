package okfconformance

import "time"

// このファイルは、テスト対象の実装が満たすインターフェースと、
// 実装がスイートに返す結果の型を定義する。
//
// インターフェースは層ごとに分かれている。実装はアダプタを書いて、
// 持っている層のインターフェースだけを満たせばよい。
// 満たしていない層は Run の中で t.Skip される。
//
// パスの表記はすべて「バンドルルートからの相対パス、区切りは /、
// 先頭の / なし、percent-encoding は解いた形」とする。
// 例: "metrics/income-statement.md"。

// BundleChecker は層 A(バンドル適合、§11.1)のインターフェース。
type BundleChecker interface {
	// CheckBundle は root(OS 上のディレクトリのパス)のバンドルが
	// OKF v0.3 に適合するかを判定する。
	// 判定できた場合は error を nil にする。error は I/O の失敗など、
	// 判定そのものができなかった場合だけに使う。
	CheckBundle(root string) (BundleReport, error)
}

// BundleReport は CheckBundle の結果。
type BundleReport struct {
	// Conformant は §11.1 の意味で適合なら true。スイートが必ず確かめるのはこれだけ。
	Conformant bool
	// Violations は不適合の原因になったファイル(任意の診断情報)。仕様は違反の一覧を求めていないので、
	// 空でもよい(最初の違反で止まる検証器も、合否だけを返す検証器も正しい)。
	// 入っている場合だけ、スイートは「Conformant が true なら空」「File がすべて、そのケースで
	// 不適合の原因になりうるファイル」であることを確かめる。Reason は自由記述で、比べない。
	Violations []Violation
}

// Violation は §11.1 の違反 1 件。
type Violation struct {
	File   string // 違反のあるファイルのバンドル相対パス
	Reason string // 人が読む説明。スイートは検査しない
}

// Consumer は層 B(コンシューマ規則、§11.2 と各節)のインターフェース。
type Consumer interface {
	// Read は root のバンドルを読み、now の時点での解釈結果を返す。
	// now は鮮度(§5.5)の判定だけに使う。実装は time.Now() を使ってはならない。
	// スイートが渡すバンドルはどれも拒否してはならないものなので、
	// error は I/O の失敗のような、読むこと自体ができない場合だけに使う。
	Read(root string, now time.Time) (*Snapshot, error)

	// Resolve はリンク先またはパスフィールドの値 ref を §6 の規則で解決する。
	// from は ref を含むファイルのバンドル相対パス。
	// ファイルシステムは見ない(構文だけで決まる部分を問う)。
	Resolve(from, ref string) Resolution
}

// WarningReporter は層 C(警告、SHOULD)のインターフェース。
type WarningReporter interface {
	// Warnings は root のバンドルについて実装が出す警告を返す。
	// スイートは「期待する警告が含まれること」だけを検査する。
	// 実装がほかの警告を出してもよい。
	Warnings(root string) ([]Warning, error)
}

// Producer は層 D(書き込み系、プロデューサの要件)のインターフェース。
// 決定論的に検査できる要件だけを問うための、最小の操作を持つ。
type Producer interface {
	// SetFrontmatterField は既存ファイルの内容 src の frontmatter で、
	// トップレベルのキー key に文字列 value を設定した結果を返す。
	// key がなければ追加し、あれば値を置き換える。
	SetFrontmatterField(src []byte, key, value string) ([]byte, error)

	// CreateConcept は root のバンドルに、概念 ID が id で
	// `type` が typ の概念ファイル(<id>.md)を作る。
	// id が予約ファイル名(§3.1)になる場合は、作らずに error を返してよい。
	CreateConcept(root, id, typ string) error

	// RegenerateIndex は root のバンドルルートの index.md を作り直す
	// (なければ作る)。本文の形式は問わない。
	RegenerateIndex(root string) error
}

// CurrentKnowledgeFilter は「現在の知識」への絞り込み(§5.4)を持つ実装の、任意のインターフェース。
// 実装していなければ、その層は t.Skip される。
type CurrentKnowledgeFilter interface {
	// CurrentKnowledge は root のバンドルの概念のうち、現在の知識に絞り込んだ後に残る
	// 概念 ID を返す。スイートは、語彙外の status と deprecated の概念が除かれ、
	// stable と status の欠落した概念が残ることだけを問う。draft の扱いと、
	// superseded_by をたどって置き換え先を加えるかどうかは問わない。
	CurrentKnowledge(root string) ([]string, error)
}

// Snapshot は Consumer.Read の結果。バンドルの概念と、バンドルグラフ。
type Snapshot struct {
	// Concepts は概念 ID(§2。拡張子 .md を除いたバンドル相対パス)から概念への写像。
	// 概念(§3.2)だけを入れる。予約ファイル、frontmatter のない .md、資産は入れない。
	Concepts map[string]Concept
	// Edges はバンドルグラフ(§6.4)の有向辺。重複は無視して集合として比べる。
	Edges []Edge
}

// Concept は 1 つの概念の、コンシューマから見た解釈結果。
// スイートはケースごとに必要なフィールドだけを検査する。
type Concept struct {
	// Type は `type` の値。
	Type string
	// Tags は `tags` の値(§11.2 の規則を適用した後)。欠落なら空。スイートは順序を問わない。
	Tags []string
	// Status は実効的な `status`。欠落・空・null なら "stable"。
	// 語彙外の値はそのまま入れる(§5.4、§11.2 規則 4)。
	Status string
	// TrustTier は §5.3 の信頼ティア。
	TrustTier TrustTier
	// Fresh は now の時点で新鮮なら true。stale、または `stale_after` を
	// 解釈できない場合は false(§5.5)。
	Fresh bool
	// Attestable は、attestation の静的な契約がそろっている概念なら true。
	// つまり type が Attested Computation で、`runtime` と `attester` があり、
	// §10.3 の規則で computation が見つかること(§10.2、§10.3)。
	// 実行時に attestation が成功するか(attester が動くか、verdict が ok か)は意味しない。
	// 実行時の verdict はバンドルの外のもので、スイートは問わない。
	Attestable bool
	// Computation は §10.3 の規則で見つけた computation。
	// 見つからない場合は nil。スイートは type が Attested Computation の
	// 概念についてだけ検査する。
	Computation *Computation
	// Sources は `sources` のエントリ(§5.1)。REQUIRED の resource がない
	// エントリは除く(§11.2 規則 3)。スイートは順序を問わない。
	Sources []Source
	// Parameters は `parameters` のエントリ(§10.2)。REQUIRED の name か type が
	// ないエントリは除く。スイートは順序を問わない(束縛は名前で決まる)。
	Parameters []Parameter
	// Runtime は `runtime` の値(§10.2)。欠落なら ""。語彙外の値もそのまま入れる(§11.2 規則 4)。
	Runtime string
	// Receipt は `executor.receipt` で宣言されたフィールド名(§10.2)。欠落なら空。
	// スイートは順序を問わない。
	Receipt []string
}

// Edge はバンドルグラフの有向辺。From と To は概念 ID。
type Edge struct {
	From string
	To   string
}

// Source は `sources` の 1 エントリのうち、スイートが問う部分。
type Source struct {
	ID       string // `id`。なければ ""
	Resource string // `resource` の値(解決前の文字列)
	// UsageCount は `usage_count` を YAML 1.2 core schema の整数として読んだ値。
	// 欠落、または整数として読めなければ nil。
	UsageCount *int64
	// LastModified は `last_modified` を §5 の規則で読んだ瞬間(UTC で比べる)。
	// 欠落、または解釈できなければゼロ値。
	LastModified time.Time
	// UsageWindow はこのエントリの usage_count に効く期間(§5.1)。
	// エントリ自身の `usage_window` があればそれ、なければトップレベルの `usage_window`。
	// どちらもなければ nil。スイートは UsageCount が nil でないエントリについてだけ比べる。
	UsageWindow *Window
}

// Window は `usage_window` の { from, to }。
type Window struct {
	From time.Time
	To   time.Time
}

// Parameter は `parameters` の 1 エントリ。
type Parameter struct {
	Name     string
	Type     string
	Required bool // 欠落なら false(§10.2)
}

// Computation は見つかった computation。
type Computation struct {
	// Path は `computation` フィールドで指したファイルのバンドル相対パス。
	// 本文のフェンスドコードブロックから見つけた場合は ""。
	Path string
	// Code は computation の中身。ファイルならその内容、
	// コードブロックならフェンスの間の行(情報文字列は含めない)。
	// スイートは末尾の改行を取り除いてから比べる。
	Code string
}

// TrustTier は §5.3 の信頼ティア。
type TrustTier string

// 信頼ティアの値。
const (
	Unverified       TrustTier = "unverified"
	MachineConfirmed TrustTier = "machine-confirmed"
	HumanReviewed    TrustTier = "human-reviewed"
)

// ResolutionKind は §6 の解決結果の種類。
type ResolutionKind string

// 解決結果の種類。
const (
	// ResolvedURL は URI スキームを持つ値(§6 規則 1)。
	ResolvedURL ResolutionKind = "url"
	// ResolvedInBundle はバンドルルートの中に解決された値(§6 規則 2、3)。
	ResolvedInBundle ResolutionKind = "in-bundle"
	// ResolvedExternal はバンドルルートの外に解決された値。ローカルから読まない。
	ResolvedExternal ResolutionKind = "external"
)

// Resolution は Consumer.Resolve の結果。
type Resolution struct {
	Kind ResolutionKind
	// Path は Kind が ResolvedInBundle のときの解決先のバンドル相対パス。
	// `#fragment` を除き、percent-encoding を解き、`.` と `..` を正規化した形。
	// ほかの Kind では検査しない。
	Path string
}

// WarningKind は層 C の警告の種類。スイートが問う SHOULD に対応する。
type WarningKind string

// 警告の種類。
const (
	// WarnNotAConcept は frontmatter がない、または `type` がない .md ファイル(§3.2 規則 2)。
	WarnNotAConcept WarningKind = "not-a-concept"
	// WarnMissingRequiredKey は REQUIRED のキーがないため無視したエントリ(§11.2 規則 3)。
	WarnMissingRequiredKey WarningKind = "missing-required-key"
	// WarnMalformedValue は解釈できない値。スイートが問うのは `stale_after`(§5.5)。
	WarnMalformedValue WarningKind = "malformed-value"
)

// Warning は警告 1 件。
type Warning struct {
	File string // 警告の対象ファイルのバンドル相対パス
	Kind WarningKind
	// Detail は自由記述。スイートは検査しない。
	Detail string
}
