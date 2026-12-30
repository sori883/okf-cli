# okf CLI v0.1.0 設計

2026-12-21

okf は OKF v0.3 のバンドルを調べる・読む・書く Go の CLI です。この文書は、承認済みの計画(`.docs/okf-cli-plan.html`)の範囲で、中核のデータの形、エラーの扱い、コマンドごとの入出力、仕様が決めていない挙動の決定、テストの計画とステップの区切りを決めます。テストは実装より先に書き、書いた後は変えません(`scripts/check-frozen.sh` が守らせます)。そのため、ここで決めた API と出力の形は、各ステップのテストがそのまま頼る契約になります。

実装は仕様書(`.docs/okf-v0.3/SPEC.md`)から書きます。`internal/refimpl/` は読みません。

## 1. 中核のデータの形

### 1.1 中心にある構造

中心は `Bundle` です。`okf.Read(root)` がバンドルを 1 回走査し、すべてのファイルを解釈した結果を、変更しない値として返します。読み取り系のコマンド(`check`、`list`、`show`、`graph`)と、`index` の計画は、どれもこの 1 つの値の射影です。

`Bundle` は次の 4 つを持ちます。

- `Concepts`: 概念(§3.2)ごとの `Concept`。ID の順に並べる。
- `Edges`: バンドルグラフ(§6.4)の辺。各概念の `Refs` から導く。
- `Diagnostics`: 違反と警告。コードごとに重さが決まっている。
- `Meta`: バンドルルートの `index.md` の frontmatter(§8.1)。

`Concept` は、仕様が定義する家族(§4.1、§5、§10)をすべて型つきのフィールドに解釈した記録です。YAML のノードは境界(`Read` の中)で 1 回だけ読み、コマンドはもう YAML を見ません。仕様が「生の値を見せる」ことを求める箇所(解釈できない `stale_after`、語彙外の `status`)は、生の文字列と解釈した値を対にして持ちます(`Timestamp`、`Status`)。

この形にした理由は 4 つあります。

1. どのコマンドも同じ値から作るので、`list` と `show` と `graph` で解釈が食い違わない。
2. 時刻に依存するのは鮮度だけなので、`Read` は `now` を取らず、`Concept.Freshness(now)` だけが時刻を受け取る。`Read` の結果は時刻に依存しない。
3. スイートの `okfconformance.Concept` は、この `Concept` の一部を写したもので作れる(1.4)。CLI が見せる情報(タイトル、説明、事象ごとの current、`superseded_by`、信頼性のシグナル、出入りする参照)はスイートより多いので、中核の型はスイートの型から作らず、仕様から作る。
4. 辺は `Concept.Refs` からだけ導く。出ていく参照、入ってくる辺、グラフの出力が、1 つの元から出る。

書き込みは `Bundle` を経由しません。`Bundle` は YAML の書き方(引用符、コメント、並び)を捨てた解釈なので、そこから書き戻すと §4 の「変えていない値を再シリアライズしない」を破ります。書き込みの関数は、ファイルのバイト列を相手にします(1.2 の `SetField` など)。

パッケージは `internal/okf` の 1 つにします。YAML とMarkdown の補助は非公開の関数にし、公開する API をこのパッケージの 1 か所に集めます。分けると、`Concept` の解釈と `Read` の走査が別のパッケージにまたがり、非公開の型を公開しなければならなくなります。

### 1.2 公開する API

次のブロックは、そのまま貼るとコンパイルできるスタブです(Go 1.27、関数の本体は `panic`)。各ステップのテストを書く人は、このうちそのステップのテストが使う部分を先に置きます。後のステップで API を変えると、先に凍結したテストがコンパイルできなくなるので、ここに書いた名前と形は変えません。足すことはできます。

```go
// Package okf は Open Knowledge Format v0.3 のバンドルを読み、検査し、書く。
// 時刻は呼び出し側が渡す。このパッケージは time.Now を呼ばない。
// ファイルはすべて os.Root を通して読み書きし、バンドルルートの外を読まない。
package okf

import (
	"errors"
	"time"
)

// ---- bundle.go ----

// Read は root のバンドルを 1 回走査し、すべてのファイルを解釈する。
// 内容の問題では失敗しない(Diagnostics に入れる)。error を返すのは、
// root が存在しない・ディレクトリでない場合と、読めないファイルがある場合(*ReadError)だけ。
func Read(root string) (*Bundle, error) { panic("stub") }

// Bundle は 1 回の走査の結果。作った後は変えない。
type Bundle struct {
	Root        string       // 絶対パス。シンボリックリンクを 1 回だけ解いた形
	Meta        Meta         // バンドルルートの index.md の frontmatter
	Concepts    []*Concept   // ID の昇順
	Edges       []Edge       // §6.4 の辺。From、To、Via の昇順。重複なし
	Diagnostics []Diagnostic // Path、Line、Code、Message の昇順
}

// Concept は ID が id の概念を返す。なければ nil。
func (b *Bundle) Concept(id string) *Concept { panic("stub") }

// Conformant は §11.1 の意味で適合なら true(重さが Violation の診断がない)。
func (b *Bundle) Conformant() bool { panic("stub") }

// Incoming は To が id の辺を、From、Via の昇順で返す。
func (b *Bundle) Incoming(id string) []Edge { panic("stub") }

// List は q で絞り込んだ概念を ID の昇順で返す(3.3 の okf list)。
func (b *Bundle) List(q Query) []Row { panic("stub") }

// Meta はバンドルルートの index.md の frontmatter(§8.1)。欠落は ""。
type Meta struct {
	Version     string // okf_version
	Title       string
	Description string
	License     string
}

// ---- concept.go ----

// Concept は 1 つの概念(§3.2)。仕様の家族をすべて解釈した結果を持つ。
// 文字列のフィールドは、欠落・null・空を "" で表す(§11.2 規則 1)。
type Concept struct {
	ID           string // バンドル相対パスから最後の ".md" を 1 回除いたもの
	Path         string // バンドル相対パス。区切りは /
	Type         string
	Title        string
	Description  string
	Resource     string   // 書かれたままの値
	Tags         []string // ファイルの順。スカラー 1 つは 1 要素(§11.2 規則 2)
	Status       Status   // 欠落なら StatusStable
	SupersededBy string   // 書かれたままの値
	StaleAfter   Timestamp
	Generated    *Generated     // generated がなければ nil
	Verified     []Verification // by と at の両方がある事象だけ。ファイルの順
	Tier         TrustTier      // §5.3。Read の時点で決まる(now に依存しない)
	Sources      []Source       // resource のあるエントリだけ。ファイルの順
	Runtime      string
	Parameters   []Parameter  // name と type のあるエントリだけ。ファイルの順
	Executor     *Executor    // executor がマッピングでなければ nil
	Attester     *Attester    // attester がマッピングでなければ nil
	Computation  *Computation // §10.3 で見つけたもの。見つからなければ nil
	Attestation  Attestation
	Refs         []Ref  // パスフィールド(§6.2 の列挙の順)、続いて本文のリンク(文書の順)
	Frontmatter  string // 区切りの行を除いた frontmatter の YAML。書かれたまま
	Body         string // frontmatter の後ろの本文。書かれたまま
}

// Freshness は now の時点の鮮度を返す(§5.5)。stale_after だけで決める。
func (c *Concept) Freshness(now time.Time) Freshness { panic("stub") }

// Status は実効的な status(§5.4)。欠落なら "stable"。語彙外の値は生の文字列のまま。
// 文字列でない値は 1 行のフロー形式の YAML で表す(決定 D15)。
type Status string

const (
	StatusDraft      Status = "draft"
	StatusStable     Status = "stable"
	StatusDeprecated Status = "deprecated"
)

// Known は値が draft、stable、deprecated のどれかなら true。
func (s Status) Known() bool { panic("stub") }

// Current は現在の知識に入る status なら true(Known で、deprecated でない)。
func (s Status) Current() bool { panic("stub") }

// Freshness は §5.5 の鮮度。
type Freshness string

const (
	Fresh               Freshness = "fresh"
	Stale               Freshness = "stale"
	MalformedStaleAfter Freshness = "malformed" // stale_after を解釈できない。fresh ではない
)

// Timestamp は §5 のタイムスタンプの値。生の文字列と解釈の結果を対で持つ。
// Raw == "" なら欠落。Raw != "" で Valid が false なら解釈できない値。
type Timestamp struct {
	Raw   string    // 書かれた値。ネイティブの YAML のタイムスタンプも書かれた文字のまま。文字列でない値は 1 行のフロー形式の YAML
	Time  time.Time // UTC の瞬間。Valid のときだけ意味がある
	Valid bool
}

// ParseTimestamp は §5 の 2 つの形(RFC 3339 の date-time と full-date)だけを受け入れる。
// CLI の --now と okf set の stale_after の検査もこれを使う。
func ParseTimestamp(s string) (time.Time, error) { panic("stub") }

// TrustTier は §5.3 の信頼のティア。値はスイートの TrustTier と同じ文字列。
type TrustTier string

const (
	Unverified       TrustTier = "unverified"
	MachineConfirmed TrustTier = "machine-confirmed"
	HumanReviewed    TrustTier = "human-reviewed"
)

// Actor は §7 のアクター。
type Actor string

// Human は "human:" に空でない id が続くとき true(決定 D28、D29)。
func (a Actor) Human() bool { panic("stub") }

// ParseActor は <producer>/<version> か <scheme>:<id> の形を確かめる(okf new --by)。
func ParseActor(s string) (Actor, error) { panic("stub") }

type Generated struct {
	By Actor // 欠落なら ""(決定 D26)
	At Timestamp
}

type Verification struct {
	By      Actor
	At      Timestamp
	Current bool // §5.3 の current(決定 D25、D27 を含む)
}

type Source struct {
	ID           string
	Resource     string // 書かれたままの値
	Title        string
	Author       Actor
	UsageCount   *int64 // 負でない core schema の整数でなければ nil(決定 D17)
	LastModified Timestamp
	UsageWindow  *Window // エントリの期間、なければ最上位の期間。どちらもなければ nil
}

type Window struct {
	From time.Time
	To   time.Time
}

type Parameter struct {
	Name     string
	Type     string
	Required bool // 欠落なら false
}

type Executor struct {
	Resource string
	Receipt  []string
}

type Attester struct {
	Resource string
}

// Computation は §10.3 で見つけた computation。
type Computation struct {
	Path string // computation フィールドで指したファイルのバンドル相対パス。本文のブロックなら ""
	Code string // ファイルの中身、またはフェンスの間の行(情報文字列を含めない)
}

// Attestation は attestation の静的な契約がそろっているか(§10.2、§10.3、決定 D40〜D43)。
// 条件は type、runtime、attester.resource、computation の 4 つ。executor は問わない(§10.2 で Optional)。
type Attestation struct {
	Attestable bool
	// そろっていない条件。type が Attested Computation でなければ、ほかの条件は当てはまらないので [type] だけ。
	// type が合っていれば、そろっていない条件をすべて、下の定数の順で。Attestable なら空
	Missing []string
}

const (
	MissingType        = "type" // type が Attested Computation でない
	MissingRuntime     = "runtime"
	MissingAttester    = "attester"    // attester.resource がない
	MissingComputation = "computation" // §10.3 で見つからない
)

// ---- resolve.go / graph.go ----

// Via は参照がどこに書かれていたか。
type Via string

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

type ResolutionKind string

const (
	ResolvedURL      ResolutionKind = "url"
	ResolvedInBundle ResolutionKind = "in-bundle"
	ResolvedExternal ResolutionKind = "external"
	Unresolved       ResolutionKind = "unresolved" // ファイルを名指していない値(決定 D32〜D37)
)

type Resolution struct {
	Kind ResolutionKind
	// ResolvedInBundle のときだけ。#fragment を除き、percent-encoding を解き、. と .. を正規化した形。
	// 区切りは /。先頭と末尾の / は付けない。バンドルルートのディレクトリそのものは ""(決定 D62)。
	Path string
}

// Resolve は from(ref を含むファイルのバンドル相対パス)から ref を §6 の規則で解決する。
// ファイルシステムは見ない。
func Resolve(from, ref string) Resolution { panic("stub") }

// ---- diagnostic.go ----

type Severity string

const (
	Violation Severity = "violation" // §11.1 の不適合
	Warning   Severity = "warning"   // 適合の合否に影響しない
)

// Code は診断の種類。重さはコードごとに決まっていて、Severity が表から返す。
type Code string

const (
	CodeInvalidFrontmatter  Code = "invalid-frontmatter"  // violation
	CodeDuplicateKey        Code = "duplicate-key"        // violation(決定 D10)
	CodeReservedFrontmatter Code = "reserved-frontmatter" // violation
	CodeLogDateFormat       Code = "log-date-format"      // violation
	CodeLogDateOrder        Code = "log-date-order"       // violation
	CodeNotAConcept         Code = "not-a-concept"        // warning
	CodeMissingRequiredKey  Code = "missing-required-key" // warning
	CodeMalformedValue      Code = "malformed-value"      // warning
	CodeUnknownValue        Code = "unknown-value"        // warning
)

func (c Code) Severity() Severity { panic("stub") }

type Diagnostic struct {
	Path    string // バンドル相対パス
	Line    int    // ファイルの 1 始まりの行。わからなければ 0
	Code    Code
	Message string // 英語の固定の文(2.3)
}

// ---- query.go ----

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
}

// Filter は frontmatter のトップレベルのキーで絞る条件を足す(決定 D75)。
// type、tags、status は、それぞれ Types、Tags、Statuses に足すのと同じ。
func (q *Query) Filter(key, value string) { panic("stub") }

// Row は List の 1 行。
type Row struct {
	Concept  *Concept
	Replaces []string // Current のとき、この行に置き換えられた deprecated の概念の ID(昇順)
}

// ---- review.go ----

// Reason は見直しが要る理由(3.13 の表)。
type Reason string

const (
	ReasonExpired         Reason = "expired"
	ReasonMalformedExpiry Reason = "malformed-expiry"
	ReasonExpiresSoon     Reason = "expires-soon"
	ReasonChanged         Reason = "changed-since-verification"
	ReasonNeverVerified   Reason = "never-verified"
)

type Review struct {
	Concept *Concept
	Reasons []Reason // 3.13 の表の順
}

// Review は見直しが要る概念を急ぐ順に返す。soon がゼロなら期限間近は理由にしない。
func (b *Bundle) Review(q Query, soon time.Time) []Review { panic("stub") }

// ---- search.go ----

// Hit は当たった概念 1 つ。
type Hit struct {
	Row
	Match string // 当たった箇所。説明にも本文にも当たっていなければ ""
}

type SearchResult struct {
	Hits             []Hit // 点数の高い順。同点は ID の順
	HiddenDeprecated int   // 当たったが、HideDeprecated で除いた概念の数
}

// Search は text の語を 1 つでも含む概念を返す。語がなければ ErrNoSearchWords。
func (b *Bundle) Search(q Query, text string) (*SearchResult, error) { panic("stub") }

// NotSearched は、概念でないので検索していない .md の数。予約ファイルは数えない。
func (b *Bundle) NotSearched() int { panic("stub") }

// ---- errors.go ----

// ReadError は読めなかったファイルの一覧(決定 D03)。
type ReadError struct {
	Files []FileError // Path の昇順
}

type FileError struct {
	Path string // バンドル相対パス
	Err  error
}

func (e *ReadError) Error() string   { panic("stub") }
func (e *ReadError) Unwrap() []error { panic("stub") }

var (
	ErrNotDirectory  = errors.New("not a directory")
	ErrInvalidID     = errors.New("invalid concept ID")
	ErrReservedName  = errors.New("reserved file name")
	ErrConceptExists = errors.New("concept already exists")
	ErrNoConcept     = errors.New("no such concept")
	ErrNoFrontmatter = errors.New("no frontmatter")
	ErrNotEditable   = errors.New("frontmatter cannot be edited in place")
	ErrInvalidValue  = errors.New("invalid value")
)

// ---- root.go ----

// FindRoot は dir から上へたどり、閉じた frontmatter のブロックを持つ index.md がある
// 最も近いディレクトリを返す。なければ dir(絶対パス)を返す(決定 D56)。
func FindRoot(dir string) (string, error) { panic("stub") }

// ---- set.go ----

// SetField は src の frontmatter のトップレベルのキー key に文字列 value を設定した結果を返す。
// 変えるのは値のバイト列だけ(キーが新しければ 1 行足すだけ)。決定 D47〜D50。
func SetField(src []byte, key, value string) ([]byte, error) { panic("stub") }

// SetConceptField は root のバンドルの概念 id に SetField をかけ、ファイルを原子的に書き換える。
// id は Read が見つけた概念の ID と完全一致で探す(なければ ErrNoConcept。ID の規則 D51 はかけない)。
// ファイルのバイト列が変わったかを返す。
func SetConceptField(root, id, key, value string) (changed bool, err error) { panic("stub") }

// ---- create.go ----

// NewConcept は作る概念の中身。
type NewConcept struct {
	Type string
	By   Actor     // 空でなければ generated: { by, at } を書く
	At   time.Time // generated.at。By があるときだけ使う
}

// CreateConcept は root に <id>.md を作り、そのバンドル相対パスを返す。
// 既存のファイルは上書きしない(ErrConceptExists)。予約ファイル名は断る(ErrReservedName)。
func CreateConcept(root, id string, nc NewConcept) (path string, err error) { panic("stub") }

// Init は dir をバンドルルートにする(決定 D53)。index.md のバイト列が変わったかを返す。
func Init(dir string) (changed bool, err error) { panic("stub") }

// ---- index.go ----

// DiffIndexes は WriteIndexes が書き換える index.md のバンドル相対パスを昇順で返す。何も書かない。
func DiffIndexes(root string) ([]string, error) { panic("stub") }

// WriteIndexes は index.md を作り直し(決定 D54)、内容の変わったファイルのパスを昇順で返す。
// ファイルごとに原子的に置き換える。途中で失敗したら、それまでに置き換えたファイルのパスと error を返す(決定 D55)。
func WriteIndexes(root string) (written []string, err error) { panic("stub") }
```

`internal/cli` が公開するのは 2 つだけです。

```go
package cli

// Env はプロセスから受け取るもの。テストはこれを差し替えて、同じプロセスの中でコマンドを流す。
type Env struct {
	Dir     string    // 作業ディレクトリ。ルートの発見と相対パスの基準
	Now     time.Time // --now がないときの現在時刻
	Version string    // okf version が出す版
	Stdout  io.Writer
	Stderr  io.Writer
}

// Run は args(プログラム名を除く)を実行し、終了コードを返す。os.Exit は呼ばない。
func Run(args []string, env Env) int
```

`cmd/okf/main.go` は `os.Getwd`、`time.Now`、ldflags で埋めた版を `Env` に入れて `os.Exit(cli.Run(os.Args[1:], env))` を呼ぶだけです。

### 1.3 解釈の規則のうち、型に効くもの

`Read` の中の規則のうち、API の形を決めたものを書きます。個々の決定は 4 章の表にあります。

- **ファイルの扱い。** バンドルのファイルは `os.Root` の `FS()` を `fs.WalkDir` で走査して集めます。名前が `.` で始まるもの、シンボリックリンク、通常ファイルでないものは飛ばします(§3.2 規則 4、5、決定 D01、D02)。リンク先が概念か、存在するかは、この走査の一覧で決めます。ファイルシステムにパスで問い合わせないので、大文字小文字を区別しないファイルシステムでも §6 の「パスは大文字小文字を区別する」が守られます。
- **欠落の正規化が最初。** 仕様のキーの値が `null`、`~`、`""`、`[]` なら、どの階層でも、ほかのどの規則より先に「キーがない」と同じにします(§11.2 規則 1)。警告も出しません。たとえば `generated: []` は `generated` がないのと同じなので、古い事象も current になります。
- **YAML のスカラー。** `go.yaml.in/yaml/v3` で `yaml.Node` に読み、スカラーの型は 1 つの非公開の関数で決めます。明示的な core schema のタグ(`!!str`、`!!int`、`!!bool`、`!!float`、`!!null`)は、引用符の有無に関係なく型を決めます(`!!int "5"` は整数 5、`!!bool "true"` は真)。タグのない引用符付きのスカラーとブロックスカラーは文字列です。タグのない引用符なしのスカラーは YAML 1.2 core schema の規則で型を決めます。ほかの明示的なタグ(`!!timestamp`、`!custom` など)の値は「文字列でない値」です。ライブラリが YAML 1.1 の流儀で読む値(`014` を 8 進数、`2026-06-30` をタイムスタンプ)も、ノードの元の文字列を core schema で読み直します。alias はこの関数の手前で解きます。
- **キーの照合。** 仕様のキーは、core schema で文字列になるスカラーのキーとだけ照合します。`"description"`、`!!str title` は `description`、`title` と同じです。`1` や `True` のキーは文字列ではないので、仕様のキーになりません。
- **文字列でない値。** 仕様が文字列と定めるフィールドに文字列でないスカラーがあれば、その値の文字(明示的な独自のタグがあれば前に付ける)を値とし、警告を出します。空でないリストやマッピングがあれば、欠落と同じに扱って警告を出します。例外は 4 つです。`type`(D14)と `status`(D15)、タイムスタンプのフィールド(解釈できない値として持つ。`stale_after` なら fresh にしない。D59)、`computation`(見つからないとし、本文のブロックに戻らない。D60)です。
- **辺。** `Concept.Refs` のうち、`Concept` が空でないものが辺になります。ただし、自分自身へのリンクと、`status` が `deprecated` でない概念の `superseded_by` は辺にしません(決定 D38、D39)。

### 1.4 スイートのインターフェースとの対応

アダプタはテストの中だけに置く薄い変換です(`package okf_test`、公開 API だけを使う)。型は `conformance_test.go` に `type adapter struct{}` として 1 つ置き、層ごとのメソッドを別のファイルに分けます。層を足すときはファイルを足すだけで、既存のテストのファイルは変えません。

| 層 | インターフェース | ファイル(ステップ) | 中核の API |
| :-- | :-- | :-- | :-- |
| A | `BundleChecker` | `adapter_bundle_test.go`(1) | `Read`、`Bundle.Conformant`、`Diagnostics` |
| B | `Consumer` | `adapter_consumer_test.go`(2) | `Read`、`Concept.Freshness`、`Edges`、`Resolve` |
| B2 | `CurrentKnowledgeFilter` | `adapter_current_test.go`(3) | `Bundle.List(Query{Current: true})` |
| C | `WarningReporter` | `adapter_warning_test.go`(3) | `Diagnostics` のうち `Warning` |
| D | `Producer` | `adapter_producer_test.go`(4) | `SetField`、`CreateConcept`、`WriteIndexes` |

アダプタの全体は次のとおりです(この文書を書くときに、スタブとスイートに対してコンパイルを確かめました)。

```go
package okf_test

type adapter struct{}

func TestOKFConformance(t *testing.T) { okfconformance.Run(t, adapter{}) }

// adapter_bundle_test.go
func (adapter) CheckBundle(root string) (okfconformance.BundleReport, error) {
	b, err := okf.Read(root)
	if err != nil {
		return okfconformance.BundleReport{}, err
	}
	rep := okfconformance.BundleReport{Conformant: b.Conformant()}
	for _, d := range b.Diagnostics {
		if d.Code.Severity() == okf.Violation {
			rep.Violations = append(rep.Violations, okfconformance.Violation{File: d.Path, Reason: d.Message})
		}
	}
	return rep, nil
}

// adapter_consumer_test.go
func (adapter) Read(root string, now time.Time) (*okfconformance.Snapshot, error) {
	b, err := okf.Read(root)
	if err != nil {
		return nil, err
	}
	s := &okfconformance.Snapshot{Concepts: map[string]okfconformance.Concept{}}
	for _, c := range b.Concepts {
		s.Concepts[c.ID] = suiteConcept(c, now)
	}
	for _, e := range b.Edges {
		s.Edges = append(s.Edges, okfconformance.Edge{From: e.From, To: e.To})
	}
	return s, nil
}

func suiteConcept(c *okf.Concept, now time.Time) okfconformance.Concept {
	sc := okfconformance.Concept{
		Type:       c.Type,
		Tags:       c.Tags,
		Status:     string(c.Status),
		TrustTier:  okfconformance.TrustTier(c.Tier),
		Fresh:      c.Freshness(now) == okf.Fresh,
		Attestable: c.Attestation.Attestable,
		Runtime:    c.Runtime,
	}
	if c.Computation != nil {
		sc.Computation = &okfconformance.Computation{Path: c.Computation.Path, Code: c.Computation.Code}
	}
	if c.Executor != nil {
		sc.Receipt = c.Executor.Receipt
	}
	for _, s := range c.Sources {
		ss := okfconformance.Source{ID: s.ID, Resource: s.Resource, UsageCount: s.UsageCount}
		if s.LastModified.Valid {
			ss.LastModified = s.LastModified.Time
		}
		if s.UsageWindow != nil {
			ss.UsageWindow = &okfconformance.Window{From: s.UsageWindow.From, To: s.UsageWindow.To}
		}
		sc.Sources = append(sc.Sources, ss)
	}
	for _, p := range c.Parameters {
		sc.Parameters = append(sc.Parameters, okfconformance.Parameter{Name: p.Name, Type: p.Type, Required: p.Required})
	}
	return sc
}

func (adapter) Resolve(from, ref string) okfconformance.Resolution {
	r := okf.Resolve(from, ref)
	switch r.Kind {
	case okf.ResolvedURL:
		return okfconformance.Resolution{Kind: okfconformance.ResolvedURL}
	case okf.ResolvedInBundle:
		return okfconformance.Resolution{Kind: okfconformance.ResolvedInBundle, Path: r.Path}
	default:
		// external と unresolved は、どちらも読まず、辺にもならない。
		// スイートは unresolved になる値(作らないセル)を問わない。
		return okfconformance.Resolution{Kind: okfconformance.ResolvedExternal}
	}
}

// adapter_current_test.go
func (adapter) CurrentKnowledge(root string) ([]string, error) {
	b, err := okf.Read(root)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range b.List(okf.Query{Current: true}) {
		ids = append(ids, r.Concept.ID)
	}
	return ids, nil
}

// adapter_warning_test.go
func (adapter) Warnings(root string) ([]okfconformance.Warning, error) {
	b, err := okf.Read(root)
	if err != nil {
		return nil, err
	}
	var ws []okfconformance.Warning
	for _, d := range b.Diagnostics {
		if d.Code.Severity() == okf.Warning {
			// not-a-concept、missing-required-key、malformed-value はスイートの WarningKind と同じ文字列。
			// unknown-value はスイートにない種類で、スイートは余分な警告を許す。
			ws = append(ws, okfconformance.Warning{File: d.Path, Kind: okfconformance.WarningKind(d.Code), Detail: d.Message})
		}
	}
	return ws, nil
}

// adapter_producer_test.go
func (adapter) SetFrontmatterField(src []byte, key, value string) ([]byte, error) {
	return okf.SetField(src, key, value)
}

func (adapter) CreateConcept(root, id, typ string) error {
	_, err := okf.CreateConcept(root, id, okf.NewConcept{Type: typ})
	return err
}

func (adapter) RegenerateIndex(root string) error {
	_, err := okf.WriteIndexes(root)
	return err
}
```

`okfconformance.Run` は、どの層も満たさないアダプタで失敗します。そのため `TestOKFConformance` はステップ 0 には置かず、`CheckBundle` と同じステップ 1 で置きます。

## 2. エラーのモデル

### 2.1 error で返すものと、診断で返すもの

境界はひとつです。「判定ができた」なら診断(`Diagnostic`)、「判定ができなかった」か「頼まれた操作をしなかった」なら `error` です。

| 起きたこと | 返し方 |
| :-- | :-- |
| frontmatter が YAML のマッピングでない、予約ファイルが §8・§9 に反する、重複キー | `Diagnostic`(violation) |
| 概念でない `.md`、REQUIRED のキーの欠けたエントリ、解釈できない値、語彙外の値 | `Diagnostic`(warning) |
| ルートがない・ディレクトリでない | `error`(`fs.ErrNotExist` か `ErrNotDirectory` を包む) |
| 読めないファイル・ディレクトリ(権限、I/O) | `*ReadError`。1 つでもあれば `Read` は `nil` を返す |
| 書き込みの拒否(ID、予約名、既存のファイル、編集できない形、不正な値) | 番兵の `error` を包んで返す |
| 書き込みの I/O の失敗 | OS の `error` を包んで返す。元のファイルは残す |

`Read` が内容のせいで失敗することはありません。スイートの約束(`error` は判定そのものができないときだけ)と同じです。

### 2.2 呼び出し側が分岐する error

CLI は終了コード 2 を返すだけなので、番兵で分岐しません。番兵は、テストが「どの理由で断ったか」を観測するための公開の契約です。テストはメッセージではなく `errors.Is` と `errors.As` で確かめます。

| error | 返す関数 | 場面 |
| :-- | :-- | :-- |
| `*ReadError` | `Read` と、それを呼ぶすべての関数 | 読めないファイルがある |
| `ErrNotDirectory` | `Read`、`FindRoot`、`Init` | ルートがディレクトリでない |
| `ErrInvalidID` | `CreateConcept` | ID が規則(決定 D51)に合わない |
| `ErrReservedName` | `CreateConcept` | ID の最後の要素が `index` か `log` |
| `ErrConceptExists` | `CreateConcept` | `<id>.md` がすでにある |
| `ErrNoSearchWords` | `Bundle.Search` | 問い合わせに検索できる語がない |
| `ErrNoConcept` | `SetConceptField` | `<id>.md` がない、または概念でない |
| `ErrNoFrontmatter` | `SetField` | 入力に frontmatter のブロックがない |
| `ErrNotEditable` | `SetField`、`Init` | 値のバイトだけを置き換えられない形(決定 D48、D53) |
| `ErrInvalidValue` | `SetField`、`ParseActor` | 値が規則に合わない(空の `type`、解釈できない `stale_after`、URI 参照でないパスフィールドの値、アクターの形) |

error の文は `<対象>: <番兵の文>[: <理由>]` の形にします。例: `metrics/../x: invalid concept ID: contains a ".." segment`。

### 2.3 診断の文

`Diagnostic.Message` は英語の固定の文で、ライブラリの文を混ぜません。例外は YAML の構文誤りだけで、`frontmatter is not valid YAML: ` の後に `yaml.v3` の文が付きます(そのため、この違反はゴールデンに入れません。5.1 の規則 2)。

| コード | 重さ | Line | 文 |
| :-- | :-- | :-- | :-- |
| `invalid-frontmatter` | violation | 1 | `frontmatter is not valid YAML: <詳細>`、`frontmatter is not a YAML mapping`、`frontmatter has more than one YAML document`、`frontmatter is not valid UTF-8` |
| `duplicate-key` | violation | 2 つ目のキーの行 | `duplicate key "<key>"` |
| `reserved-frontmatter` | violation | 1 | `index.md in a subdirectory has frontmatter`、`log.md has frontmatter` |
| `log-date-format` | violation | 見出しの行 | `date heading "<見出し>" is not YYYY-MM-DD` |
| `log-date-order` | violation | 見出しの行 | `date heading "<新>" comes after the older "<旧>"` |
| `not-a-concept` | warning | 0 | `no frontmatter`、`frontmatter has no type`、`type is not a string`、`frontmatter has no closing --- line`、`file starts with a byte order mark`、`file is not valid UTF-8` |
| `missing-required-key` | warning | エントリの行 | `<場所> has no <key>; ignored`(例: `sources[1] has no resource; ignored`)、`generated has no by` |
| `malformed-value` | warning | 値の行 | `<場所> <生の値> is not <期待>`(例: `stale_after "soon" is not an RFC 3339 date or date-time`、`sources[0].usage_count "5k" is not a non-negative integer`) |
| `unknown-value` | warning | 値の行 | `status "<生の値>" is not draft, stable, or deprecated` |

場所の添字は 0 始まりです。frontmatter に違反があるファイルは概念にせず、`not-a-concept` も重ねて出しません。

### 2.4 CLI での扱い

- 終了コードは 1 つの関数で決めます。`nil` は 0、CLI の内部の番兵 `errResultBad`(「調べた結果が悪い」)は 1、それ以外はすべて 2 です。cobra の引数とフラグの誤りも 2 です。
- 1 を返すのは 3 つの場合だけです。`check` で違反がある、`check --strict` で警告がある、`index --check` で書き換えるファイルがある。
- 1 のとき、結果は標準出力に出し、標準エラーには何も出しません。
- 2 のとき、標準出力には何も出しません(コマンドは結果を全部作ってから出す)。標準エラーに `okf: <error の文>` を 1 行出します。`*ReadError` だけは、ファイルごとに `okf: cannot read <path>: <OS の文>` を 1 行ずつ出します。
- 書き込みが途中で失敗して、すでに置き換えたファイルがあるとき(`okf index` は複数のファイルを書く)は、error の行の前に `okf: already written: <path>` を 1 ファイル 1 行で出します。もう一度流せば同じ結果に収束します(決定 D55)。
- 標準エラーの文は `--format json` でも文章のままです。JSON は標準出力の結果だけに使います。
- パニックを回復する処理は置きません。

## 3. CLI の仕様

### 3.1 すべてのコマンドに共通のこと

**フラグ。** ルートのコマンドに永続フラグを 3 つ置きます。

| フラグ | 値 | 既定 |
| :-- | :-- | :-- |
| `--root DIR` | バンドルルート。相対パスは `Env.Dir` から | 発見する(下) |
| `--format F` | `text`、`json`。`graph` だけは `dot`、`mermaid` も受ける | `text` |
| `--now T` | §5 の 2 つの形(`2026-09-01T00:00:00Z`、`2026-09-01`) | `Env.Now` |

コマンドが受けない `--format` の値、解釈できない `--now` は、終了コード 2 です。永続フラグの値は、コマンドがその値を使うかに関係なく、コマンドを流す前に検査します(`okf version --now soon` も 2)。

**ルートの発見。** `--root` がなければ、`Env.Dir` から上へたどり、閉じた frontmatter のブロックを持つ `index.md` がある最も近いディレクトリをルートにします(`okf.FindRoot`、決定 D56)。見つからなければ `Env.Dir` をルートにします。`check [dir]` と `init [dir]` の位置引数はルートそのもので、上へたどりません。位置引数と `--root` を両方渡すと終了コード 2 です。

ルートを探す途中で、ルートより上の `index.md` を読みます。これはバンドルが決まる前の処理なので、「バンドルルートの外を読まない」(§3.2 規則 5)の対象外です。ルートが決まった後は、`os.Root` を通してだけ読みます。

**出力の規則。**

- パスはすべてバンドル相対で、区切りは `/` です。絶対パスは出しません。
- テキストの表は `text/tabwriter`(minwidth 0、tabwidth 8、padding 2、空白で埋める、フラグなし)で揃えます。見出しの行は大文字です。空の欄は `-` です。最後の列は埋めないので、行末に空白は残りません。
- 時刻は UTC の RFC 3339 で、`Z` で書きます(秒の小数は 0 でなければ残す。`time.RFC3339Nano` の書式)。解釈できない値は `malformed "<生の値>"` と書きます(生の値は Go の `%q`)。
- テキストの出力で、値やパスに制御文字(U+0000〜U+001F、U+007F。タブと改行を含む)があれば、その値を Go の `%q` で引用して出します。表の 1 行が 1 つのものに対応することを保つためです(決定 D61)。JSON にはこの規則をかけません。
- JSON は `encoding/json` で、字下げは空白 2 つ、`SetEscapeHTML(false)` です。1 回の実行で 1 つのオブジェクトを出し、最後に改行を 1 つ付けます。
- JSON のフィールドの順は、各コマンドの節に書いた順です(構造体の宣言の順。`map` は使わない)。名前は snake_case です。
- JSON の文字列は `null` にしません。欠落は `""` です(§11.2 規則 1 で欠落と空は同じ)。リストも `null` にせず `[]` です。オブジェクトは欠落なら `null` です。
- JSON の時刻は `{"raw": "<書かれた値>", "time": "<UTC>" | null}` で、欠落なら全体が `null` です。
- 出力の並びはすべて決まっています。概念は ID、辺は From・To・Via、診断は Path・Line・Code・Message の昇順です。ファイルの中の並びに意味があるもの(`tags`、`verified`、`sources`、`parameters`、`receipt`、`Refs`)はファイルの順です。

**終了コード。**

| コード | 場面 |
| :-- | :-- |
| 0 | 成功 |
| 1 | `check` の違反、`check --strict` の警告、`index --check` の差分 |
| 2 | 引数・フラグの誤り、存在しない ID、受けない `--format`、ルートや I/O の失敗、書き込みの拒否 |

### 3.2 例のバンドル

この章の出力の例は、次のバンドルを `--now 2026-09-01T00:00:00Z` で読んだものです。テストの例のバンドルとしても、`internal/cli/testdata/bundles/example/` にそのまま置きます。

`index.md`:

```
---
okf_version: "0.3"
title: Acme finance
---

# Directories

* [computations](computations/)
* [metrics](metrics/)
```

`README.md`:

```
# Acme finance bundle
```

`metrics/index.md`:

```
# Metric

* [Revenue (old)](old-revenue.md) - Superseded definition of revenue.
* [Revenue](revenue.md) - Recognized revenue for a fiscal year.
```

`metrics/revenue.md`:

```
---
type: Metric
title: Revenue
description: Recognized revenue for a fiscal year.
tags: [finance, revenue]
generated: { by: reference_agent/gemini-2.5-pro, at: "2026-06-20T22:53:05Z" }
verified: { by: "human:ahormati", at: "2026-06-25T09:00:00Z" }
stale_after: "2026-12-31T00:00:00Z"
---

# Definition

Computed by [the revenue computation](../computations/revenue.md).
Joined with [orders](../tables/orders.md).
```

`metrics/old-revenue.md`:

```
---
type: Metric
title: Revenue (old)
description: Superseded definition of revenue.
status: deprecated
superseded_by: /metrics/revenue.md
---
```

`computations/index.md`:

```
# Attested Computation

* [Revenue for fiscal year](revenue.md) - Recognized revenue for a fiscal year, per Finance's definition.
```

`computations/revenue.md`:

````
---
type: Attested Computation
title: Revenue for fiscal year
description: Recognized revenue for a fiscal year, per Finance's definition.
tags: [finance]
runtime: bigquery
parameters:
  - { name: year, type: integer, required: true }
executor:
  resource: /references/run-on-bq.md
  receipt: [job_id, executed_sql, result]
attester:
  resource: /references/sql-equality.py
generated: { by: reference_agent/gemini-2.5-pro, at: "2026-06-20T14:00:00Z" }
verified:
  - { by: "human:ahormati", at: "2026-06-10T09:00:00Z" }
  - { by: "process:finance-nightly", at: "2026-06-26T02:00:00Z" }
stale_after: "2026-08-31"
sources:
  - id: rev-policy
    resource: https://wiki.acme/finance/revenue-recognition
    title: Revenue recognition policy
    author: "team:finance-fpa"
    usage_count: 5000
    last_modified: "2026-04-02"
usage_window: { from: "2026-06-01", to: "2026-06-30" }
---

# Computation

```sql
SELECT SUM(amount) AS revenue
FROM finance.recognized_revenue
WHERE fiscal_year = @year
```
````

`references/run-on-bq.md`:

```
# Run on BigQuery
```

`references/sql-equality.py`:

```
# attester
```

このバンドルでは、`computations/revenue` は人の確認が生成より前なので machine-confirmed、`stale_after` を過ぎているので stale、契約がそろっているので attest できます。`metrics/revenue` へのリンクのうち `../tables/orders.md` は存在しないファイルへのリンクで、辺になりません。`README.md` と `references/run-on-bq.md` は概念でない `.md` なので警告が出ます。

### 3.3 `okf version`

```
okf version [--format text|json]
```

引数は取りません。ルートを探しません。

text:

```
okf v0.1.0
```

json:

```json
{
  "version": "v0.1.0"
}
```

版は `Env.Version` です。テストのハーネスは `v0.0.0-test` を渡します。

### 3.4 `okf check`

```
okf check [dir] [--strict] [--root DIR] [--format text|json]
```

バンドルの適合(§11.1)を判定し、違反と警告を出します。

| 結果 | 終了コード |
| :-- | :-- |
| 違反なし、警告なし | 0 |
| 違反なし、警告あり | 0(`--strict` なら 1) |
| 違反あり | 1 |
| 読めないファイル、ルートの誤り | 2 |

text は診断を 1 行に 1 つ、最後に要約を 1 行出します。診断の行は `<path>:<line>: <重さ>: <コード>: <文>` で、`Line` が 0 なら `<path>: <重さ>: <コード>: <文>` です。要約は `conformant: N violations, M warnings` か `not conformant: N violations, M warnings` です。数が 1 なら `1 violation`、`1 warning` と単数にします。`--strict` で警告があるときは、要約の後ろに ` (failing: --strict)` を付けます。

例のバンドルの text:

```
README.md: warning: not-a-concept: no frontmatter
references/run-on-bq.md: warning: not-a-concept: no frontmatter
conformant: 0 violations, 2 warnings
```

json は `conformant`、`violations`、`warnings` の順です。診断のオブジェクトは `path`、`line`、`code`、`message` の順です。

```json
{
  "conformant": true,
  "violations": [],
  "warnings": [
    {
      "path": "README.md",
      "line": 0,
      "code": "not-a-concept",
      "message": "no frontmatter"
    },
    {
      "path": "references/run-on-bq.md",
      "line": 0,
      "code": "not-a-concept",
      "message": "no frontmatter"
    }
  ]
}
```

違反のある例(サブディレクトリの `index.md` に frontmatter、`log.md` の 3 行目に `## 2026/05/22`)の text は次のとおりで、終了コードは 1 です。

```
log.md:3: violation: log-date-format: date heading "2026/05/22" is not YYYY-MM-DD
tables/index.md:1: violation: reserved-frontmatter: index.md in a subdirectory has frontmatter
not conformant: 2 violations, 0 warnings
```

### 3.5 `okf list`

```
okf list [--type T]... [--tag T]... [--status S]... [--tier T]... [--stale | --fresh]
         [--filter KEY=VALUE]... [--current | --include-deprecated]
         [--root DIR] [--now T] [--format text|json]
```

概念を 1 行に 1 つ出します。絞り込みのフラグは繰り返せます。同じフラグの中は OR、フラグどうしは AND です。`--tier` の値は `unverified`、`machine-confirmed`、`human-reviewed` のどれかで、ほかは終了コード 2 です。`--status` は `Status` の文字列と完全一致で比べます(欠落は `stable`)。`--stale` は `--now` の時点で fresh でない概念(stale と malformed)だけを残します。

`--fresh` は `--stale` の逆で、fresh な概念だけを残します。`stale_after` のない概念は fresh です。2 つは一緒に使えません。`--filter KEY=VALUE` は frontmatter のトップレベルのキーで絞ります(決定 D75)。

`deprecated` の概念は既定で除きます(決定 D74)。`--include-deprecated` か `--status` を渡すと除きません。置き換え先はたどりません。語彙外の `status` の概念は残します。

`--current` は現在の知識(§5.4)に絞ります。`--include-deprecated` と一緒には使えません(終了コード 2)。

1. ほかのフラグに合う概念のうち、`status` が現在のもの(`draft`、`stable`、欠落)を残す。
2. ほかのフラグに合う `deprecated` の概念について、`superseded_by` をたどって置き換え先を探す(決定 D45)。見つかった置き換え先は、ほかのフラグに合わなくても行に加える。
3. 各行の `replaces` に、その行を置き換え先とした `deprecated` の概念の ID を入れる。

text の列は `ID`、`TYPE`、`STATUS`、`TIER`、`FRESHNESS`、`ATTESTABLE` です。`--current` のときだけ、最後に `REPLACES` の列が付きます(`, ` でつなぐ。なければ `-`)。`STATUS` は生の値です。`FRESHNESS` は `fresh`、`stale`、`malformed`、`ATTESTABLE` は `yes`、`no` です。概念がなければ見出しの行だけを出します。

例のバンドルの `okf list`:

```
ID                    TYPE                  STATUS  TIER               FRESHNESS  ATTESTABLE
computations/revenue  Attested Computation  stable  machine-confirmed  stale      yes
metrics/revenue       Metric                stable  human-reviewed     fresh      no
```

`okf list --include-deprecated`:

```
ID                    TYPE                  STATUS      TIER               FRESHNESS  ATTESTABLE
computations/revenue  Attested Computation  stable      machine-confirmed  stale      yes
metrics/old-revenue   Metric                deprecated  unverified         fresh      no
metrics/revenue       Metric                stable      human-reviewed     fresh      no
```

`okf list --current`:

```
ID                    TYPE                  STATUS  TIER               FRESHNESS  ATTESTABLE  REPLACES
computations/revenue  Attested Computation  stable  machine-confirmed  stale      yes         -
metrics/revenue       Metric                stable  human-reviewed     fresh      no          metrics/old-revenue
```

json は `{"concepts": [...]}` です。行のオブジェクトは `id`、`path`、`type`、`title`、`description`、`tags`、`status`、`status_known`、`superseded_by`、`tier`、`freshness`、`stale_after`、`attestable`、`replaces` の順です。`replaces` は `--current` がなければ常に `[]` です。例のバンドルの `okf list --format json`:

```json
{
  "concepts": [
    {
      "id": "computations/revenue",
      "path": "computations/revenue.md",
      "type": "Attested Computation",
      "title": "Revenue for fiscal year",
      "description": "Recognized revenue for a fiscal year, per Finance's definition.",
      "tags": [
        "finance"
      ],
      "status": "stable",
      "status_known": true,
      "superseded_by": "",
      "tier": "machine-confirmed",
      "freshness": "stale",
      "stale_after": {
        "raw": "2026-08-31",
        "time": "2026-08-31T00:00:00Z"
      },
      "attestable": true,
      "replaces": []
    },
    {
      "id": "metrics/revenue",
      "path": "metrics/revenue.md",
      "type": "Metric",
      "title": "Revenue",
      "description": "Recognized revenue for a fiscal year.",
      "tags": [
        "finance",
        "revenue"
      ],
      "status": "stable",
      "status_known": true,
      "superseded_by": "",
      "tier": "human-reviewed",
      "freshness": "fresh",
      "stale_after": {
        "raw": "2026-12-31T00:00:00Z",
        "time": "2026-12-31T00:00:00Z"
      },
      "attestable": false,
      "replaces": []
    }
  ]
}
```

### 3.6 `okf show`

```
okf show <id> [--computation] [--root DIR] [--now T] [--format text|json]
```

概念を 1 つ、詳しく出します。`<id>` は概念の ID と完全一致で探します。見つからなければ終了コード 2 で、標準エラーは `okf: <id>: no such concept` です。

text は 5 つの部分からなります。

1. ラベルと値の表(tabwriter)。順に `id`、`path`、`type`、`title`、`description`、`resource`、`tags`(`, ` でつなぐ)、`status`(語彙外なら後ろに ` (unknown)`)、`superseded_by`、`tier`、`freshness`、`stale_after`、`generated`(`<by> at <時刻>`。by がなければ `- at <時刻>`)、`attestable`(`yes`、または `no (missing: <Missing を , でつないだもの>)`)。
2. `verified (current)` と `verified (not current)`。事象を `<by>  <時刻>` で、ファイルの順に出す。`at` を解釈できない事象は current ではないので、後者に `malformed "<生の値>"` で出す。
3. `sources`。列は `ID`、`RESOURCE`、`AUTHOR`、`USAGE_COUNT`、`USAGE_WINDOW`(`<from>/<to>`)、`LAST_MODIFIED`。
4. `outgoing`。列は `VIA`、`VALUE`、`TARGET`。`TARGET` は `concept <id>`、`file <path>`(存在するが概念でない)、`missing <path>`、`url`、`external`、`unresolved` のどれか。
5. `incoming`。列は `FROM`、`VIA`。

2〜5 の部分は、見出しの前に空行を 1 つ置き、行を空白 2 つで字下げします。中身がなければ `  (none)` と出します。

例のバンドルの `okf show computations/revenue`:

```
id             computations/revenue
path           computations/revenue.md
type           Attested Computation
title          Revenue for fiscal year
description    Recognized revenue for a fiscal year, per Finance's definition.
resource       -
tags           finance
status         stable
superseded_by  -
tier           machine-confirmed
freshness      stale
stale_after    2026-08-31T00:00:00Z
generated      reference_agent/gemini-2.5-pro at 2026-06-20T14:00:00Z
attestable     yes

verified (current)
  process:finance-nightly  2026-06-26T02:00:00Z

verified (not current)
  human:ahormati  2026-06-10T09:00:00Z

sources
  ID          RESOURCE                                       AUTHOR            USAGE_COUNT  USAGE_WINDOW                               LAST_MODIFIED
  rev-policy  https://wiki.acme/finance/revenue-recognition  team:finance-fpa  5000         2026-06-01T00:00:00Z/2026-06-30T00:00:00Z  2026-04-02T00:00:00Z

outgoing
  VIA                 VALUE                                          TARGET
  sources[].resource  https://wiki.acme/finance/revenue-recognition  url
  executor.resource   /references/run-on-bq.md                       file references/run-on-bq.md
  attester.resource   /references/sql-equality.py                    file references/sql-equality.py

incoming
  FROM             VIA
  metrics/revenue  link
```

`okf show metrics/revenue`:

```
id             metrics/revenue
path           metrics/revenue.md
type           Metric
title          Revenue
description    Recognized revenue for a fiscal year.
resource       -
tags           finance, revenue
status         stable
superseded_by  -
tier           human-reviewed
freshness      fresh
stale_after    2026-12-31T00:00:00Z
generated      reference_agent/gemini-2.5-pro at 2026-06-20T22:53:05Z
attestable     no (missing: type)

verified (current)
  human:ahormati  2026-06-25T09:00:00Z

verified (not current)
  (none)

sources
  (none)

outgoing
  VIA   VALUE                       TARGET
  link  ../computations/revenue.md  concept computations/revenue
  link  ../tables/orders.md         missing tables/orders.md

incoming
  FROM                 VIA
  metrics/old-revenue  superseded_by
```

json のフィールドは次の順です。`id`、`path`、`type`、`title`、`description`、`resource`、`tags`、`status`、`status_known`、`superseded_by`、`tier`、`freshness`、`stale_after`、`generated`(`{by, at}` か `null`)、`verified`(`{by, at, current}` のリスト)、`sources`(`{id, resource, title, author, usage_count, usage_window, last_modified}` のリスト。`usage_count` は数か `null`、`usage_window` は `{from, to}` か `null`)、`attestable`、`attestable_missing`、`outgoing`(`{via, value, kind, path, exists, concept}` のリスト。`kind` は `Resolution.Kind`、`path` は in-bundle のときだけ)、`incoming`(`{from, via}` のリスト)、`frontmatter`(区切りの行を除いた YAML の文字列)。

例のバンドルの `okf show computations/revenue --format json`:

```json
{
  "id": "computations/revenue",
  "path": "computations/revenue.md",
  "type": "Attested Computation",
  "title": "Revenue for fiscal year",
  "description": "Recognized revenue for a fiscal year, per Finance's definition.",
  "resource": "",
  "tags": [
    "finance"
  ],
  "status": "stable",
  "status_known": true,
  "superseded_by": "",
  "tier": "machine-confirmed",
  "freshness": "stale",
  "stale_after": {
    "raw": "2026-08-31",
    "time": "2026-08-31T00:00:00Z"
  },
  "generated": {
    "by": "reference_agent/gemini-2.5-pro",
    "at": {
      "raw": "2026-06-20T14:00:00Z",
      "time": "2026-06-20T14:00:00Z"
    }
  },
  "verified": [
    {
      "by": "human:ahormati",
      "at": {
        "raw": "2026-06-10T09:00:00Z",
        "time": "2026-06-10T09:00:00Z"
      },
      "current": false
    },
    {
      "by": "process:finance-nightly",
      "at": {
        "raw": "2026-06-26T02:00:00Z",
        "time": "2026-06-26T02:00:00Z"
      },
      "current": true
    }
  ],
  "sources": [
    {
      "id": "rev-policy",
      "resource": "https://wiki.acme/finance/revenue-recognition",
      "title": "Revenue recognition policy",
      "author": "team:finance-fpa",
      "usage_count": 5000,
      "usage_window": {
        "from": "2026-06-01T00:00:00Z",
        "to": "2026-06-30T00:00:00Z"
      },
      "last_modified": {
        "raw": "2026-04-02",
        "time": "2026-04-02T00:00:00Z"
      }
    }
  ],
  "attestable": true,
  "attestable_missing": [],
  "outgoing": [
    {
      "via": "sources[].resource",
      "value": "https://wiki.acme/finance/revenue-recognition",
      "kind": "url",
      "path": "",
      "exists": false,
      "concept": ""
    },
    {
      "via": "executor.resource",
      "value": "/references/run-on-bq.md",
      "kind": "in-bundle",
      "path": "references/run-on-bq.md",
      "exists": true,
      "concept": ""
    },
    {
      "via": "attester.resource",
      "value": "/references/sql-equality.py",
      "kind": "in-bundle",
      "path": "references/sql-equality.py",
      "exists": true,
      "concept": ""
    }
  ],
  "incoming": [
    {
      "from": "metrics/revenue",
      "via": "link"
    }
  ],
  "frontmatter": "type: Attested Computation\ntitle: Revenue for fiscal year\ndescription: Recognized revenue for a fiscal year, per Finance's definition.\ntags: [finance]\nruntime: bigquery\nparameters:\n  - { name: year, type: integer, required: true }\nexecutor:\n  resource: /references/run-on-bq.md\n  receipt: [job_id, executed_sql, result]\nattester:\n  resource: /references/sql-equality.py\ngenerated: { by: reference_agent/gemini-2.5-pro, at: \"2026-06-20T14:00:00Z\" }\nverified:\n  - { by: \"human:ahormati\", at: \"2026-06-10T09:00:00Z\" }\n  - { by: \"process:finance-nightly\", at: \"2026-06-26T02:00:00Z\" }\nstale_after: \"2026-08-31\"\nsources:\n  - id: rev-policy\n    resource: https://wiki.acme/finance/revenue-recognition\n    title: Revenue recognition policy\n    author: \"team:finance-fpa\"\n    usage_count: 5000\n    last_modified: \"2026-04-02\"\nusage_window: { from: \"2026-06-01\", to: \"2026-06-30\" }\n"
}
```

**`--computation`。** Attested Computation の契約(§10.2)と computation の本体(§10.3)を出します。`type` が `Attested Computation` でない概念では終了コード 2 で、標準エラーは `okf: <id>: not an Attested Computation (type "<type>")` です。契約が欠けていても、Attested Computation なら終了コード 0 で、欠けたものを出します。

text は、ラベルと値の表(`id`、`runtime`、`executor`、`receipt`、`attester`、`attestable`)、空行、`parameters` の表(`NAME`、`TYPE`、`REQUIRED`。`REQUIRED` は `yes`、`no`)、空行、computation の見出しと本体です。見出しは `computation (inline)`、`computation (file <path>)`、`computation (missing)` のどれかで、本体はその次の行からそのまま出します(最後が改行でなければ 1 つ足す)。missing のときは本体を出しません。

```
id          computations/revenue
runtime     bigquery
executor    /references/run-on-bq.md
receipt     job_id, executed_sql, result
attester    /references/sql-equality.py
attestable  yes

parameters
  NAME  TYPE     REQUIRED
  year  integer  yes

computation (inline)
SELECT SUM(amount) AS revenue
FROM finance.recognized_revenue
WHERE fiscal_year = @year
```

json は `id`、`runtime`、`parameters`、`executor`(`{resource, receipt}` か `null`)、`attester`(`{resource}` か `null`)、`computation`(`{path, code}` か `null`)、`attestable`、`attestable_missing` の順です。

```json
{
  "id": "computations/revenue",
  "runtime": "bigquery",
  "parameters": [
    {
      "name": "year",
      "type": "integer",
      "required": true
    }
  ],
  "executor": {
    "resource": "/references/run-on-bq.md",
    "receipt": [
      "job_id",
      "executed_sql",
      "result"
    ]
  },
  "attester": {
    "resource": "/references/sql-equality.py"
  },
  "computation": {
    "path": "",
    "code": "SELECT SUM(amount) AS revenue\nFROM finance.recognized_revenue\nWHERE fiscal_year = @year\n"
  },
  "attestable": true,
  "attestable_missing": []
}
```

### 3.7 `okf graph`

```
okf graph [--root DIR] [--format text|json|dot|mermaid]
```

バンドルグラフ(§6.4)の辺を出します。辺はリンクとパスフィールドの両方です。

text は `FROM`、`TO`、`VIA` の表です。辺がなければ見出しの行だけです。

```
FROM                 TO                    VIA
metrics/old-revenue  metrics/revenue       superseded_by
metrics/revenue      computations/revenue  link
```

json は `nodes`(すべての概念。`{id, type, title}`)、`edges`(`{from, to, via}`)の順です。

```json
{
  "nodes": [
    {
      "id": "computations/revenue",
      "type": "Attested Computation",
      "title": "Revenue for fiscal year"
    },
    {
      "id": "metrics/old-revenue",
      "type": "Metric",
      "title": "Revenue (old)"
    },
    {
      "id": "metrics/revenue",
      "type": "Metric",
      "title": "Revenue"
    }
  ],
  "edges": [
    {
      "from": "metrics/old-revenue",
      "to": "metrics/revenue",
      "via": "superseded_by"
    },
    {
      "from": "metrics/revenue",
      "to": "computations/revenue",
      "via": "link"
    }
  ]
}
```

dot はすべての概念をノードとして先に出し、続いて辺を出します。ID の `"` と `\` はバックスラッシュでエスケープします。

```
digraph okf {
  "computations/revenue";
  "metrics/old-revenue";
  "metrics/revenue";
  "metrics/old-revenue" -> "metrics/revenue" [label="superseded_by"];
  "metrics/revenue" -> "computations/revenue" [label="link"];
}
```

mermaid のノードの名前は、概念の ID の昇順での番号(`n0`、`n1`、…)です。ラベルの `"` は `#quot;` にします。

```
flowchart LR
  n0["computations/revenue"]
  n1["metrics/old-revenue"]
  n2["metrics/revenue"]
  n1 -->|"superseded_by"| n2
  n2 -->|"link"| n0
```

### 3.8 書くコマンドの共通の出力

`init`、`new`、`set`、`index` は、バイト列の変わったファイルのバンドル相対パスを、昇順で 1 行に 1 つ出します。何も変わらなければ何も出さず、終了コードは 0 です。json は `{"changed": [...]}` です。書き込みはすべて原子的です(決定 D55)。

### 3.9 `okf init`

```
okf init [dir] [--root DIR] [--format text|json]
```

`dir`(なければ `--root`、それもなければ `Env.Dir`)をバンドルルートにします。上へたどりません。ディレクトリがなければ作ります。

| 状態 | すること |
| :-- | :-- |
| `index.md` がない | `---\nokf_version: "0.3"\n---\n` だけのファイルを作る |
| `index.md` に frontmatter がない | 先頭に同じ frontmatter のブロックを足す。本文は 1 バイトも変えない |
| frontmatter はあるが `okf_version` がない | `SetField` で `okf_version: "0.3"` を足す |
| `okf_version` がある(値は問わない) | 何もしない |
| frontmatter がフロー形式のマッピング・YAML として読めない・マッピングでない、のどれかで、`okf_version` があるとは言えない | 何も書かず、終了コード 2(`ErrNotEditable`) |

```
$ okf init acme
index.md
```

### 3.10 `okf new`

```
okf new <id> --type T [--by ACTOR] [--root DIR] [--now T] [--format text|json]
```

概念のファイル `<id>.md` を作ります。`--type` は必須で、空なら終了コード 2 です。`--by` があれば `generated` を書きます。`at` は `--now` を秒までの UTC で書いたものです。ID の規則は決定 D51 です。既存のファイル、予約ファイル名、規則に合わない ID は、ファイルを作らずに終了コード 2 です。親のディレクトリがなければ作ります。

```
$ okf new metrics/margin --type Metric --by human:alice --now 2026-09-01T00:00:00Z
metrics/margin.md
```

作られる `metrics/margin.md`:

```
---
type: "Metric"
generated: { by: "human:alice", at: "2026-09-01T00:00:00Z" }
---
```

`--by` がなければ `type` の行だけです。`index.md` は更新しません(`okf index` の仕事)。

### 3.11 `okf set`

```
okf set <id> <key> <value> [--root DIR] [--format text|json]
```

概念 `<id>` の frontmatter のトップレベルのキー `<key>` に、文字列 `<value>` を設定します。

- 値は常に YAML の二重引用符のスカラーで書きます(決定 D47)。
- キーがあれば、その値のバイト範囲だけを置き換えます。ほかの行は 1 バイトも変えません。行末のコメントは残します(決定 D49)。
- キーがなければ、閉じの `---` の直前(YAML の文書の終わりの印 `...` の行があれば、その直前)に `<key>: "<value>"` の行を 1 つ足します。字下げは既存のトップレベルのキーに合わせ、改行はファイルの改行に合わせます。キーは、英字で始まり英数字と `_`、`-`、`.` だけからなり、core schema で文字列になるなら引用符なしで、ほかは二重引用符で書きます。
- 今の値が同じ文字列なら、ファイルを変えません(出力なし、終了コード 0)。
- トップレベルのパスフィールド(`resource`、`superseded_by`、`computation`)の値は、URI 参照として正しいこと(決定 D35 の文字の規則)を確かめます。空白などを含む値は、利用者が percent-encoding して渡します(`my%20concept.md`)。`okf set` は値を書き換えません。
- `okf set` は `generated` を変えません(決定 D63)。
- 断る場合(決定 D48)は、ファイルを変えずに終了コード 2 です。

```
$ okf set metrics/margin title "Gross margin"
metrics/margin.md
$ okf set metrics/margin title "Gross margin"
$
```

書き換えた後の `metrics/margin.md`:

```
---
type: "Metric"
generated: { by: "human:alice", at: "2026-09-01T00:00:00Z" }
title: "Gross margin"
---
```

### 3.12 `okf index`

```
okf index [--check] [--root DIR] [--format text|json]
```

`index.md` を作り直します(決定 D54)。`--check` は何も書かず、作り直すと変わるファイルを出して、1 つでもあれば終了コード 1 にします。

作る `index.md` の形は決まっています。

- 対象のディレクトリは、ルートと、その下に概念を 1 つ以上持つディレクトリです。概念のないディレクトリの `index.md` は、あっても触りません。
- ルートの `index.md` は、既存の frontmatter のブロックを区切りの行も含めてバイト列のまま残します。ブロックマッピングで `okf_version` がなければ、`SetField` と同じ方法で `okf_version: "0.3"` の 1 行だけを足します(§8.1 の SHOULD)。フロー形式のマッピングなど、足せない形ならそのまま残します。ブロックがなければ `---\nokf_version: "0.3"\n---\n` を書きます。本文があれば、frontmatter の後に空行を 1 つ置いてから本文を書きます。
- 本文は、そのディレクトリの直下の概念を `type` ごとの節(`# <type>`)にまとめ、節を `type` の昇順、エントリを ID の昇順で並べます。続いて、対象の子ディレクトリがあれば `# Directories` の節を最後に置きます。
- 概念のエントリは `* [<表示名>](<相対 URL>) - <description>` です。description がなければ ` - ` 以降を書きません。表示名は `title`、なければファイル名から `.md` を除いたもの(決定 D58)です。ディレクトリのエントリは `* [<名前>](<名前>/)` です。
- 相対 URL は、パスの要素ごとに、unreserved の文字、`!$'*+,;=@`、ASCII でない文字を残し、ほかを percent-encoding します(`%`、空白、`?`、`#`、`:`、`(`、`)`、`&`、`[`、`]`、`\` など)。
- 表示名、description、節の見出しは、改行を空白にし、``\ ` * _ [ ] < > & #`` の前にバックスラッシュを置きます。
- エントリがなければ本文を書きません。ルートの `index.md` は frontmatter のブロックだけ(後ろに空行を置かない)、サブディレクトリでは空のファイルです。
- 改行は LF です(ルートの frontmatter のブロックは元のまま)。

例のバンドルで `okf new metrics/margin …` の後に `okf index --check` を流すと、`metrics/index.md` を出して終了コード 1 です。`okf index` は同じ 1 行を出して書き換え、`metrics/index.md` は次のようになります。

```
# Metric

* [Gross margin](margin.md)
* [Revenue (old)](old-revenue.md) - Superseded definition of revenue.
* [Revenue](revenue.md) - Recognized revenue for a fiscal year.
```

### 3.13 `okf review`

```
okf review [--within Nd] [--type T]... [--tag T]... [--filter KEY=VALUE]...
           [--root DIR] [--now T] [--format text|json]
```

見直しが要る概念を、理由と一緒に急ぐ順に出します(決定 D77)。`deprecated` の概念は出しません。終了コードは、見直すものがあっても 0 です。

| 順 | 理由(json) | text | 条件 |
| :-- | :-- | :-- | :-- |
| 1 | `expired` | expired | `stale_after` が `--now` 以前 |
| 2 | `malformed-expiry` | malformed expiry | `stale_after` を解釈できない |
| 3 | `expires-soon` | expires soon | `--within` があり、`stale_after` が `--now` より後で、N 日後以前 |
| 4 | `changed-since-verification` | changed since verification | ティアが `unverified` で、`at` を解釈できる検証がある |
| 5 | `never-verified` | never verified | ティアが `unverified` で、`at` を解釈できる検証がない |

1 つの概念に理由が複数あれば、この順に全部出します。行は最初の理由の順に並べ、`expired` と `expires-soon` の中は `stale_after` の早い順、残りは ID の順です。`--within` は `1d` から `36500d` までの日数です。絞り込みのフラグは `okf list` と同じ意味です。

```
ID                 REASON                        STALE_AFTER
notes/server       expired                       2026-08-15T00:00:00Z
notes/broken-date  malformed expiry              malformed "soon"
notes/keiri        expires soon, never verified  2026-09-15T00:00:00Z
notes/tax          changed since verification    -
notes/ideas        never verified                -
```

json は `{"concepts": [...]}` です。行は `okf list` の行に `reasons`(上の表の json の値のリスト)を足したものです。

### 3.14 `okf search`

```
okf search <word>... [--limit N] [okf list の絞り込みのフラグ]
           [--root DIR] [--now T] [--format text|json]
```

ID、題名、説明、タグ、本文を検索し、BM25 の高い順に出します(決定 D78、D79)。引数は空白でつないで 1 つの問い合わせにします。語を 1 つでも含む概念が当たりです。検索できる語が 1 つもなければ終了コード 2(`ErrNoSearchWords`)です。当たりがなくても終了コードは 0 です。

絞り込みは `okf list` と同じです。`--current` のとき、当たった `deprecated` の概念の代わりに置き換え先を出します。置き換え先の点数は、自分と、置き換えた概念の点数のうち高いほうです。

```
1  policies/revenue-recognition  売上計上の基準
   stable, fresh, human-reviewed
   検収日に売上計上する。
2  notes/keiri  経理の会議
   stable, fresh, unverified
   来月から計上日を変える。
2 of 2 matches
```

概念ごとに、順位と ID と題名、状態(`status`、鮮度、ティア)、当たった箇所を出します。置き換えた概念があれば、状態の次に `replaces <id>, <id>` の行を足します。2 行目からは ID の位置に字下げします。当たった箇所は、説明、本文の順に行を見て、違う語を最も多く含む最初の行です。80 文字を超える行は、違う語を最も多く含むところの周りの 80 文字を出し、省いた側に `…` を付けます。説明にも本文にも当たっていなければ、この行はありません。最後の行は「出した件数 of 当たった件数 matches」です。`--limit` は 1 以上で、既定は 10 です。

探していないものは標準エラーに出します(決定 D80)。終了コードは変えません。

```
okf: not shown: 1 deprecated concept (use --include-deprecated)
okf: not searched: 1 file without usable frontmatter (see okf check)
```

json は `{"total", "hidden_deprecated", "not_searched", "concepts"}` です。`total` は `--limit` をかける前の件数です。`concepts` の行は `okf list` の行に `match`(当たった箇所。なければ `""`)を足したものです。点数は出しません。

## 4. 仕様が決めていない挙動の決定

`.docs/decisions.md` の元になる表です。「作らないセル」はスイートの README の表の行です。選べるときは保守的な側(信頼を下げる、fresh にしない、attest できないとする、辺にしない)を選び、違う側を選んだ行には理由を書きました。「段」はその決定をテストで固定するステップです。ID は付けた順で、レビューで足した D59 以降は関係の深い節に置きました。

どの行も、§11.2 規則 1 の欠落の正規化(`null`、`~`、`""`、`[]` は「キーがない」)の後に当てはめます。「解釈できない値」や「マッピングでない」に、この 4 つの形は入りません。

### 4.1 ファイルと走査

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D01 | シンボリックリンク | バンドルの中を指すものも含めて、ファイルもディレクトリもたどらない。概念にも資産にも computation のファイルにもならない。そのためリンクのループは起きない。ルートのパスそのものは 1 回だけ解決する | §3.2 規則 5(外へ出るものだけを禁じる) | 1、2 |
| D02 | 通常ファイルでないもの(FIFO、ソケット、デバイス) | 無視する | §3.2 | 1 |
| D03 | 読めないファイル・ディレクトリ | `Read` は `*ReadError` を返し、どのコマンドも終了コード 2。判定が不完全なまま結果を出さない | §11 | 1 |
| D04 | 大文字小文字 | `.MD` は資産。`Index.md`、`LOG.md` は予約ファイルではない | §3.1、§3.2(§6 は大文字小文字を区別する) | 2 |
| D05 | 改行 | LF と CRLF を行末とする。`---\r\n` は区切りの行。CR だけは行末ではない。理由: Windows で CRLF に変わったバンドルの概念がすべて消えるのを避ける(保守的な側ではないが、CommonMark も CRLF を行末とする) | §4 | 1 |
| D06 | 先頭の UTF-8 BOM | 最初の行が `---` ちょうどではないので frontmatter はない。概念にせず、`not-a-concept`(`file starts with a byte order mark`) | §4 | 1、3 |
| D07 | UTF-8 でない `.md` | frontmatter のブロックに不正なバイトがあれば `invalid-frontmatter`(違反)。本文だけなら概念にせず `not-a-concept` | §3、§4、§11.1 | 1、3 |
| D08 | 閉じのない frontmatter | frontmatter はない。概念にせず `not-a-concept`。違反ではない | §4 | 1、3 |
| D09 | 空の frontmatter(区切りの行が続く、またはコメントと空行だけ。作らないセル frontmatter-document) | 空のマッピングとして適合。`type` がないので概念ではない(`not-a-concept`)。サブディレクトリの `index.md` と `log.md` は frontmatter を持つので違反 | §4、§11.1 | 1 |
| D10 | 重複キー | core schema で同じ値になるスカラーのキーが同じマッピングにあれば、どの階層でも `duplicate-key`(違反)。そのファイルは概念にしない。複合キーは比べない。理由: YAML 1.2 はキーの一意を求め、§4 は拒否してよいとする。どちらの値を読むか決められない | §4(MAY reject) | 1 |
| D11 | マージキー `<<` | 普通の未知のキー。展開しない | §4(YAML 1.2 core schema) | 2 |
| D12 | `log.md` の見出し(作らないセル log-heading) | スイートの README「判断が要った箇所」の読み方に従う。日付でない見出し、存在しない日付、同じ日付の繰り返しは違反にしない | §9 | 1 |

### 4.2 値の形

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D13 | 文字列のフィールドに文字列でないスカラー(`type: 2026`、`runtime: 3`) | 値の文字を値とする。明示的な独自のタグがあれば前に付ける(`!custom x`)。`malformed-value` | §4.1、§11.2 規則 4 | 2、3 |
| D14 | `type` が空でないリスト・マッピング(作らないセル value-shape) | 概念にしない。`not-a-concept`(`type is not a string`) | §4.1 | 2、3 |
| D15 | `status` がリスト・マッピング・真偽値・数(作らないセル value-shape) | 1 行のフロー形式の YAML を生の値とする(`[stable]`、`true`)。語彙外なので現在の知識から除く。`unknown-value` | §5.4、§11.2 規則 4 | 2、3 |
| D16 | `status` が語彙外の文字列 | 生の値のまま保つ。`unknown-value` | §11.2 規則 4(MAY warn) | 3 |
| D17 | `usage_count` がタグのない引用符付きの数字・小数・負の数(作らないセル value-shape) | 読まない(`nil`)。`malformed-value`。`!!int "5"` のように core schema のタグが付いていれば、タグに従って整数 5 | §5.1 | 2、3 |
| D18 | `parameters[].required` がタグのない引用符付きの `"true"`(作らないセル value-shape) | 真偽値ではないので `false`。`malformed-value`。`!!bool "true"` は真 | §10.2 | 2、3 |
| D19 | `executor.receipt` が 1 つのスカラー(作らないセル value-shape) | 1 要素のリスト。attest できるかには影響しないので、§11.2 規則 2 に揃える | §10.2、§11.2 規則 2 | 2 |
| D20 | `tags` の要素がリスト・マッピング | その要素を捨てる。`malformed-value` | §4.1 | 2、3 |
| D21 | マッピングを期待する値に、欠落の形でないスカラーや空でないリスト(`executor`、`attester`、`usage_window`、`sources`・`verified`・`parameters` のエントリ) | 欠落と同じ。`malformed-value`。`generated` だけは D25 | §11.2 | 2、3 |
| D59 | タイムスタンプのフィールド(`stale_after`、`generated.at`、`verified[].at`、`last_modified`、`usage_window` の端)に、欠落の形でない文字列でない値(空でないリスト・マッピング、数、真偽値、独自のタグ) | 解釈できない値として持つ(`Raw` は 1 行のフロー形式の YAML)。`stale_after` なら fresh にしない。欠落と同じにすると §5.5 の「解釈できない値を fresh としない」を破る | §5、§5.5 | 2 |
| D60 | `computation` に、欠落の形でない文字列でない値 | `computation` はあるが見つからない。本文の Computation の節に戻らない。attest できない | §10.3 規則 1、3 | 2 |

### 4.3 時刻と信頼

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D22 | RFC 3339 の許容(作らないセル timestamp) | 閏秒(`:60`)、小文字の `t`・`z`、日付と時刻の空白区切り、10 桁以上の秒の小数は解釈できない値。`time.Time` は小数を 9 桁で黙って切り捨てるので、比べた結果が変わりうる値を受け入れない。解釈できない値はどのフィールドでも信頼と鮮度を下げる側に働く | §5 | 0 |
| D23 | `usage_window` の片方の端が欠落・不正 | 期間なし(`nil`)。`malformed-value`。エントリの期間が不正なときは、最上位の期間に戻らない(別の期間を当てない)。エントリの `usage_window` が欠落の形(`null`、`[]` など)なら、最上位の期間を使う | §5.1、§11.2 規則 1 | 2、3 |
| D24 | `--now` の形 | `ParseTimestamp` と同じ 2 つの形だけ | CLI | 0 |
| D25 | `generated` が欠落の形でなく、`at` がない・解釈できない、または `generated` がマッピングでない(作らないセル timestamp、trust) | どの事象も current ではない(unverified)。`malformed-value`。`generated: []` や `generated: null` は欠落なので、この行に当たらない | §5.3 | 2、3 |
| D26 | `generated.by` の欠落(作らないセル required-key) | `generated` は残り、`generated.at` で current を決める。`missing-required-key`。規則 3 で `generated` ごと捨てると、古い事象が current になって信頼が上がるので、その読み方を取らない | §5.2、§11.2 規則 3 | 2、3 |
| D27 | `generated` がなく、`verified[].at` が解釈できない(作らないセル trust) | その事象は current ではない | §5、§5.3 | 2 |
| D28 | `human:` で id が空(作らないセル actor) | human ではない | §7 | 2 |
| D29 | スキームの大文字小文字 `HUMAN:`(作らないセル actor) | human ではない | §7 | 2 |

### 4.4 解決とグラフ

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D30 | `//host/path`(作らないセル resolve) | `url`(ホストを名指すネットワークパス参照) | §6 | 2 |
| D31 | `/../x`(作らないセル resolve) | `external` | §6 | 2 |
| D32 | `#frag` だけ(作らないセル resolve) | `unresolved`。自分自身を指すので辺にしない | §6 | 2 |
| D33 | `%2E%2E`、`%2F`(作らないセル resolve) | `%2F`(大文字小文字を問わない)を含む値、percent-encoding を解いた後のパスの要素が `.` か `..` になる値は `unresolved`。ほかの percent-encoding は解く(`%2D` は `-`) | §6 | 2 |
| D34 | `?query` の付いた値 | `unresolved` | §6 | 2 |
| D35 | 不正な percent-encoding(`100%.md`)、URI 参照に使えない文字(空白、制御文字、`"<>\^`{|}`) | `unresolved`。ASCII でない文字はそのまま受け入れる(IRI) | §6 | 2 |
| D36 | `<...>` で囲んだ空白を含む destination(作らないセル markdown-context) | D35 により `unresolved`。辺にしない | §6 | 2 |
| D37 | `sources[].resource` のスコープ記述子(作らないセル path-field) | URI 参照として正しくない値はスコープ記述子で、パスではない(`unresolved`)。正しい値はほかのパスフィールドと同じに解決し、概念を指せば辺 | §5.1、§6.2 | 2 |
| D38 | 自分自身への参照 | リンクは辺にしない(§2 はリンクを「別の概念へ」と定義する)。パスフィールドは辺にする(§6.4 はパスフィールドに「別の」という条件を付けていない) | §2、§6.4 | 2 |
| D39 | `deprecated` でない概念の `superseded_by` | 辺にせず、たどらない。§5.4 は `superseded_by` が「`status: deprecated` のときだけ意味を持つ」と書く。意味を持たない値から辺を作らない | §5.4、§6.4 | 2 |
| D62 | バンドルルートのディレクトリを指す値(`/`、ルートの概念からの `./`) | `in-bundle` で `Path` は `""`。末尾の `/` は `Path` に残さない(`sub/` は `sub`)。ディレクトリは概念ではないので辺にならない | §6 | 2 |

### 4.5 attest

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D40 | `attester` が空のマッピング `{}`(作らないセル value-shape) | `attester.resource` がないので attest できない | §10.2 | 2 |
| D41 | `executor` がない | attest できる条件に入れない。§10.2 は `executor` を Optional とし、スイートの `Attestable` の定義も executor を求めない。保守的な側(attest できないとする)を取らない理由は、仕様とスイートの API の文の両方に反するため | §10.2 | 2 |
| D42 | `computation` が URL、バンドルの外、ディレクトリ、シンボリックリンク | 見つからない。attest できない。バンドルの中の読めないファイルを指すときは D03 のとおり `*ReadError` | §10.3 | 2 |
| D43 | Computation の節 | ATX の見出しで、文字が `Computation` に完全一致(大文字小文字を区別)するもの。Setext の見出しは節を始めない。節は次の同じか上のレベルの見出し(ATX、Setext)で終わる | §10.3 | 2 |

### 4.6 現在の知識と版

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D44 | `draft` | 現在の知識に入れる。計画は `deprecated` と語彙外だけを除くとしている | §5.4 | 3 |
| D45 | `superseded_by` のたどり方 | `deprecated` の概念を順にたどり、最初に現れた現在の概念を置き換え先とする。循環、存在しない先、概念でない先、語彙外の `status` の先では置き換え先なし | §5.4 | 3 |
| D46 | `okf_version` が 0.2 以前・宣言なし・未知 | v0.3 として読む。v0.2 の互換(MAY)は使わない | §6.2、§12.1 | 2 |

### 4.7 書き込み

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D47 | `okf set` の値の書き方 | 常に YAML の二重引用符のスカラー。改行は `\n` にする。今の値が同じ文字列ならファイルを変えない | §4(数や真偽値に見える値を引用符で囲む SHOULD) | 4 |
| D48 | `okf set` が断る場合 | frontmatter が YAML のマッピングとして読めない、トップレベルがフロー形式のマッピング、値にアンカーがある、キーが重複している、今の値がリストかマッピング、キーが構造を持つ家族(`generated`、`verified`、`sources`、`parameters`、`executor`、`attester`、`usage_window`)、空の `type`、解釈できない `stale_after`、URI 参照として正しくないトップレベルのパスフィールドの値(D35)。どれも `ErrNotEditable` か `ErrInvalidValue` | §4、§4.1、§6 | 4 |
| D49 | `okf set` で置き換える範囲 | 置き換えるのは値のバイト範囲だけで、行末コメントは残す。複数行の値(ブロックスカラー、複数行の引用符)は、次のトップレベルのキーの手前まで。その間の、キーの列より左にあるコメントの行と空行は値に含めない。新しいキーは閉じの `---` の直前、`...` の行があればその直前に足す | §4 | 4 |
| D50 | 書き込みの改行と BOM | 書き換えはファイルの改行(LF、CRLF)を保つ。新しいファイルは LF。BOM は書かない | §4 | 4 |
| D51 | `okf new` の ID | 空でない、`/` で始まらない、空の要素・`.`・`..`・`.` で始まる要素・`\` を含まない、`.md` で終わらない(接尾辞の付け間違いを断る。`report.md.md` という概念は手で作る)。最後の要素が `index`、`log` なら予約名。この規則は作るときだけにかけ、既存の概念を探すとき(`set`、`show`)にはかけない | §2、§3.1 | 4 |
| D52 | `okf new --by` の `generated.at` | 秒までの UTC の date-time | §5.2(date-time の SHOULD) | 4 |
| D53 | `okf init` が既存の `index.md` に出会う | 3.9 の表のとおり収束させる。何度流しても同じ結果。`okf_version` を足せない形の frontmatter では何も書かず `ErrNotEditable` | §8.1 | 4 |
| D54 | `okf index` の対象と形 | 3.12 のとおり。手で書いたサブディレクトリの `index.md` も上書きする。`index.md` は消さない。ルートの frontmatter に `okf_version` がなく、足せる形なら 1 行だけ足す | §8、§8.1 | 4 |
| D55 | 書き込みの方法 | 置き換えは同じディレクトリの一時ファイル(`.okf-<名前>-<乱数>.tmp`。`.` で始まるのでバンドルの一部ではない)に書いて rename する。失敗したら一時ファイルを消し、元のファイルを残す。新しいファイルは `O_CREATE|O_EXCL` で作り、書けなければ消す。原子的なのはファイルごとで、`okf index` が書く複数のファイルの組は原子的ではない。途中で失敗したら置き換え済みのファイルを返し(CLI は標準エラーに出す)、もう一度流すと収束する | §4 | 4 |
| D63 | `okf set` と `generated` | `okf set` は `generated` を変えない。§5.2 は意味のある変更で `generated.at` を変えるとするが、どの変更が意味のあるものかを `set` は判断できず、`generated.by` を知らないまま `at` だけを変えると、書いた者の記録が誤りになる。来歴を書き換えるコマンドは v0.1.0 の範囲外(`verify` と同じく後の版) | §5.2、§5.3 | 4 |

### 4.8 CLI

| ID | 場面 | 決めた挙動 | 空いている節 | 段 |
| :-- | :-- | :-- | :-- | :-- |
| D56 | ルートの発見 | 閉じた frontmatter のブロックを持つ `index.md`。YAML として正しいかは問わない。途中で読めない `index.md` に当たったら、そこで止めて error(終了コード 2)。読めないものを飛ばして上のバンドルを選ぶと、別のバンドルを黙って操作するため | §2 | 0 |
| D57 | 読み取り系のコマンドと警告 | `list`、`show`、`graph` は診断を出さない(`check` の仕事)。解釈できない値は各コマンドの欄で見せる | §11.2 | 2 |
| D58 | `title` のない概念の表示名 | ファイル名から `.md` を除いたもの(`index.md` のエントリ)。`list` と `show` は `title` の生の値(なければ `""`、`-`) | §4.1(MAY) | 4 |
| D61 | テキストの出力の制御文字 | 制御文字を含む値とパスは Go の `%q` で引用する。複数行の `description` やタブを含むファイル名で表の行が崩れるのを防ぐ | CLI | 2 |

## 5. テストの計画

### 5.1 凍結のもとでテストを書く規則

テストのファイルは、いったん main に入ったら変えられません。そのために、テストを書く人は次の規則を守ります。

1. **ゴールデンは、そのステップの途中の実装ではなく、v0.1.0 の設計全体のもとで正しい出力にする。** 例: ステップ 1 の `check` のゴールデンは、警告の出ないバンドル(すべての `.md` が家族のそろった概念か、正しい予約ファイル)だけを使う。警告はステップ 3 で出るようになるので、`README.md` を置くと後で出力が変わる。
2. **ライブラリや OS が作る文をゴールデンに入れない。** cobra のメッセージ、`yaml.v3` と goldmark のエラー、OS のエラーの文は版で変わる。こうした場合は Go のテストで、終了コード、`errors.Is`、標準エラーの接頭辞(`okf: `)だけを確かめる。
3. **後のステップで増える出力を、先のステップのテストで「ない」と言わない。** ステップ 1 と 2 のテストは `Diagnostics` 全体の長さを見ず、重さが `Violation` のものだけを見る(警告はステップ 3 で増える)。ステップ 2 のテストは `Query.Current` を使わない。
4. **表のテストを後から伸ばさない。** 1 つのファイルの表は、そのステップで完成させる。後で見つけた穴は新しいファイル(例: `read_decisions_more_test.go`)に書く。
5. **公開 API だけを使う。** `package okf_test` と `package cli_test` に置く。非公開の関数は名前が変わるので、テストから呼ばない。
6. **ゴールデンは手で書く。** 生成のための `-update` フラグは置かない。書いたゴールデンが出力の設計になる。
7. **時刻を固定する。** ハーネスの `Env.Now` は `2026-09-01T00:00:00Z` に固定する。時刻で変わる出力のケースは `--now` を明示する。
8. **環境で作るものはテストの中で作る。** シンボリックリンク、権限、FIFO は Go のテストで作る。権限のテストは Windows と root ユーザーでスキップする。BOM、CRLF、UTF-8 でないバイトは testdata に置いてよい(`.gitattributes` で `internal/**/testdata/** -text` にして、改行を変えさせない)。
9. **スイートが確かめる規則を書き直さない。** アプリのテストが見るのは、CLI の振る舞い、出力の形、失敗のしかた、4 章の決定、書き込みの安全と冪等です。仕様にあるのにスイートが見ていない規則は `spec_gap_*_test.go` に分けて書き、報告する。

### 5.2 コマンドのテストのハーネス

コマンドのテストはデータで書きます。ケースを足すことはディレクトリを足すことで、Go のコードを変えずに済みます。ハーネス `internal/cli/cases_test.go` はステップ 0 で書き、`internal/cli/testdata/cases/<command>/<case>/` をすべて流します。

| ファイル | 必須 | 意味 |
| :-- | :-- | :-- |
| `args` | はい | 引数。1 行に 1 つ。シェルの解釈はしない。最後の改行は無視する |
| `bundle/` | いいえ | 一時ディレクトリに写すバンドル。なければ空のディレクトリ |
| `bundle-from` | いいえ | `bundle/` の代わりに、`testdata/bundles/<名前>/` を写す。中身は名前 1 行 |
| `dir` | いいえ | 作業ディレクトリ。写したバンドルからの相対パス。既定は `.` |
| `stdout` | はい | 標準出力のバイト列。完全一致 |
| `stderr` | いいえ | 標準エラーのバイト列。完全一致。なければ空であること |
| `code` | はい | 終了コード(10 進数) |
| `after/` | いいえ | 実行後のファイルの木。「元の木に `after/` を重ねたもの」と完全一致(ドットファイルも含めて比べるので、一時ファイルの残りも見つかる)。なければ元の木から変わらないこと |

`Env` は `Dir` が写したバンドル(と `dir`)、`Now` が `2026-09-01T00:00:00Z`、`Version` が `v0.0.0-test` です。ハーネスはケースごとに `t.Run(<command>/<case>)` を作り、`t.Parallel()` で流します。

### 5.3 ステップごとの計画

各ステップは同じ順で進めます。ブランチを切る。そのステップの層を流して落ちることを見る。スタブを置く。テストを書く。テストが期待した理由で落ちることを見る。実装する。`go test -race ./...` と lint を通す。テストのコミットを実装のコミットより前に置きます。

#### ステップ 0: 土台

- 置くもの: `cmd/okf/main.go`、`internal/cli/cli.go`(`Env`、`Run`、ルートのコマンド、永続フラグ、終了コードの関数)、`internal/cli/version.go`、`internal/okf/okf.go`(パッケージの説明)、`internal/okf/root.go`(`FindRoot` と、それが使う frontmatter のブロックの切り出し)、`internal/okf/timestamp.go`(`ParseTimestamp`)。cobra を `go.mod` に足す。CI(`.github/workflows/ci.yml`: `go test -race ./...`、golangci-lint、govulncheck、PR では `scripts/check-frozen.sh origin/<base>`)。`.golangci.yml` で forbidigo を `internal/okf` にかけ、`time.Now` と、`os.OpenRoot` を通さないファイル操作(`os.Open`、`os.OpenFile`、`os.ReadFile`、`os.WriteFile`、`os.Create`、`os.Stat`、`os.Lstat`、`os.ReadDir`、`os.Rename`、`os.Remove`)を禁じる。例外は `Init` がルートのディレクトリそのものを作る `os.MkdirAll` だけ。`.gitattributes`。`.docs/design.md`、`.docs/decisions.md`(4 章の表)、`scripts/check-frozen.sh`、`.docs/okf-cli-plan.html`。
- スタブ: `FindRoot`、`ParseTimestamp`(`--now` で使う)。
- アプリのテスト:
  - `internal/okf/root_test.go`: `FindRoot` の表。dir 自身がルート、親がルート、入れ子のバンドルでは近い方、frontmatter のない `index.md` は飛ばす、閉じのない frontmatter は飛ばす、`index.md` がディレクトリなら飛ばす、見つからなければ dir、dir がなければ `fs.ErrNotExist`、途中の読めない `index.md` は error(D56。権限のテストは Windows と root ユーザーでスキップ)。
  - `internal/okf/timestamp_test.go`: `ParseTimestamp` の決定 D22(閏秒、小文字、空白区切り、10 桁以上の秒の小数を断る)と、2 つの形を受けること。スイートが 6 つのキーで試す形の表は写さない。
  - `internal/cli/cases_test.go`: ハーネス。
  - `internal/cli/usage_test.go`: 未知のコマンド、未知のフラグ、`--format yaml`、`--now soon`、`version extra` が終了コード 2 で、標準出力が空、標準エラーが `okf: ` で始まること。`--help` が 0。
  - ケース: `version/text`、`version/json`。
- スイートの層: なし(アダプタを置かない)。

#### ステップ 1: 適合と `okf check`

- 置くもの: 走査、frontmatter の切り出しと YAML の解釈、`index.md` と `log.md` の検査、`okf check`。
- スタブ: 1.2 の型と番兵の error の宣言をすべて、このステップで置く(`Concept` が使う型、`Query`、`Row`、`NewConcept` を含む)。ステップ 1 のプルリクエストが単独でコンパイルできるようにするため。関数とメソッドのうち、このステップで実装しないもの(`Resolve`、`Bundle.List`、`SetField` など)は本体が `panic` のスタブで、このステップのテストからは呼ばない。
- アプリのテスト:
  - `internal/okf/conformance_test.go`: `type adapter struct{}` と `TestOKFConformance`。
  - `internal/okf/adapter_bundle_test.go`: `CheckBundle`。
  - `internal/okf/read_failure_test.go`: ルートがない(`fs.ErrNotExist`)、ルートがファイル(`ErrNotDirectory`)、読めない `.md` とディレクトリ(`*ReadError` にそのパス)、どの `computation` からも指されない読めない資産は読まないので失敗しない、ループするシンボリックリンクと外へ出るシンボリックリンクで失敗しない(D01、D03)。
  - `internal/okf/check_decisions_test.go`: D05(CRLF の区切り)、D06(BOM の後の壊れた YAML は違反にならない)、D07(frontmatter の不正なバイトは違反、本文だけなら違反でない)、D08、D09(空の frontmatter は適合、サブディレクトリの `index.md` では違反)、D10(重複キーは違反で行番号が 2 つ目、`{1: a, "1": b}` は違反でない)、D12。診断が Path・Line・Code の順に並ぶこと。
  - `internal/okf/fuzz_read_test.go`: `FuzzRead`。1 つのファイルだけのバンドルを作り、どんな内容でも `Read` がパニックせず、`error` を返さないこと。
  - `internal/cli/check_failure_test.go`: 読めないファイルで終了コード 2、標準出力が空、標準エラーにそのパス。
  - ケース(警告の出ないバンドルだけ): `check/conformant-text`、`check/conformant-json`、`check/violations-text`、`check/violations-json`(終了コード 1)、`check/dir-argument`、`check/discovered-root`(`dir` で深い階層から)、`check/root-and-dir`(終了コード 2、標準エラーは自前の文)、`check/no-index`(ルートの `index.md` がなくても適合)。
- スイートの層: A が緑。

#### ステップ 2: 読む

- 置くもの: 概念の判定、値の形、時刻、信頼と鮮度、解決、リンクとグラフ、computation。`okf list`(`--current` を除く)、`okf show`、`okf graph`。
- 実装する関数: `Read` の概念の解釈、`Concept.Freshness`、`Resolve`、`Bundle.Concept`、`Bundle.Incoming`、`Bundle.List`(`Current` を除く)、`ParseActor`。型はステップ 1 で置いてある。
- アプリのテスト:
  - `internal/okf/adapter_consumer_test.go`: `Read` と `Resolve`。
  - `internal/okf/read_decisions_test.go`: 4 章で段に 2 を含む決定を 1 行ずつ。一時ディレクトリにバンドルを作り、`Read` の結果(`Tier`、`Freshness`、`Status`、`Attestation`、`Edges`、`Sources`)を見る。
  - `internal/okf/resolve_decisions_test.go`: D30〜D35、D62 の `Resolve` の表。
  - `internal/okf/read_failure_computation_test.go`: 読めないファイルを指す `computation` で `Read` が `*ReadError` を返すこと(D42)。権限のテストは Windows と root ユーザーでスキップする。
  - `internal/okf/list_test.go`: `Bundle.List` の絞り込み(同じフィールドは OR、フィールドどうしは AND、`Stale` は `Now` で決まる)。
  - `internal/okf/fuzz_resolve_test.go`: `FuzzResolve`。どんな `from` と `ref` でもパニックせず、in-bundle の `Path` は `""`(バンドルルート、D62)か、`/` で始まらず `/` で終わらず、空の要素も `.` と `..` も含まないこと。
  - `internal/okf/fuzz_timestamp_test.go`: `FuzzParseTimestamp`。受け入れた値は、UTC の RFC 3339 で書き直して読み直すと同じ瞬間になること。
  - ケース: `list/text`、`list/json`、`list/type`、`list/tag`、`list/status`、`list/tier`、`list/stale`、`list/combined`、`list/empty`、`list/bad-tier`(2)、`list/dot-format`(2)、`show/text`、`show/json`、`show/malformed-values`(stale_after と verified の at が解釈できない概念)、`show/computation-text`、`show/computation-json`、`show/computation-file`、`show/computation-missing`、`show/not-a-computation`(2)、`show/unknown-id`(2)、`show/multiline-description`(D61)、`graph/text`、`graph/json`、`graph/dot`、`graph/mermaid`、`graph/no-edges`、`graph/self-reference`(自分自身へのリンクは辺にならず、パスフィールドは辺になる。D38)。ステップ 2 のケースは `--current` を使わない。
- スイートの層: B が緑(A も緑のまま)。

#### ステップ 3: 絞り込みと警告

- 置くもの: `Bundle.List` の `Current`、警告の診断、`okf list --current`、`okf check` の警告と `--strict`。
- アプリのテスト:
  - `internal/okf/adapter_current_test.go`、`internal/okf/adapter_warning_test.go`。
  - `internal/okf/warning_decisions_test.go`: 段に 3 を含む決定の警告(コードとパスと行)。予約ファイルとドットファイルに `not-a-concept` を出さないこと。違反のあるファイルに `not-a-concept` を重ねないこと。
  - `internal/okf/current_decisions_test.go`: D44、D45(連鎖、循環、概念でない先、語彙外の先)、`Replaces` の中身、ほかの絞り込みとの組み合わせ。
  - `internal/okf/spec_gap_current_test.go`: §5.4 の「現在の知識に絞るときは `superseded_by` をたどって置き換え先を返す」(SHOULD。スイートは問わない)。
  - ケース: `check/warnings-text`、`check/warnings-json`(0)、`check/strict-warnings`(1)、`check/strict-clean`(0)、`check/strict-violations`(1)、`list/current-text`、`list/current-json`、`list/current-with-type`。
- スイートの層: B2 と C が緑。

#### ステップ 4: 書く

- 置くもの: バイトを保つ書き換え、概念の作成、`index.md` の生成、原子的な書き込み。`okf init`、`okf new`、`okf set`、`okf index`。
- 実装する関数: `SetField`、`SetConceptField`、`CreateConcept`、`Init`、`DiffIndexes`、`WriteIndexes`。
- アプリのテスト:
  - `internal/okf/adapter_producer_test.go`。
  - `internal/okf/setfield_test.go`: D47〜D50。入力と期待の出力のバイト列の表。引用符付きのキー、タグ付きのキー、ブロックスカラーの値、複数行の引用符の値、空の値(`title:`)、行末のコメント、CRLF、新しいキーの字下げ、キーの引用符、`...` で終わる frontmatter への追加、同じ値で変えないこと、断る場合ごとの番兵の error(URI 参照でないパスフィールドの値を含む)。どの成功のケースでも `SetField` を 2 回かけた結果が 1 回と同じこと。
  - `internal/okf/create_test.go`: D51 の ID の表(`ErrInvalidID`)、予約名(`ErrReservedName`、ディレクトリも作らない)、既存のファイル(`ErrConceptExists`、元のバイト列のまま)、`--by` の `generated`(D52)。
  - `internal/okf/index_test.go`: 3.12 の形(節、並び、エスケープ、percent-encoding、description のない行、空の本文)、ルートの frontmatter のブロックがバイト列のまま残ること(CRLF も)、ルートの frontmatter に `okf_version` がなければ 1 行だけ足し、ほかの行はそのまま残ること、2 回目の `WriteIndexes` が何も返さないこと、`DiffIndexes` が木を変えないこと、概念のないディレクトリの既存の `index.md` に触らないこと。
  - `internal/okf/init_test.go`: 3.9 の表の 5 つの状態(足せない形の frontmatter では `ErrNotEditable` で、ファイルは変わらない)と、2 回目は `changed` が false であること。
  - `internal/okf/write_safety_test.go`: ディレクトリを読み取り専用にして書き込みを失敗させ、元のファイルのバイト列が残り、一時ファイルが残らないこと。`new` が既存のファイルを上書きしないこと。
  - `internal/okf/fuzz_setfield_test.go`: `FuzzSetField`。`SetField` が成功したら、出力の frontmatter が 1 つのマッピングとして読め、そのキーの値が渡した文字列で、ほかのトップレベルのキーの値が意味として変わらず、2 回かけても同じであること。
  - `internal/okf/spec_gap_write_test.go`: §8 の「エントリは description を含む」(SHOULD)、§5.2 の「`generated.at` は date-time の形」(SHOULD)。どちらもスイートは問わない。
  - ケース(`after/` で結果の木を固定する): `init/new-dir`、`init/existing-without-frontmatter`、`init/already`(出力なし)、`new/basic`、`new/with-by`、`new/exists`(2)、`new/reserved`(2)、`new/invalid-id`(2)、`set/replace`、`set/append`、`set/unchanged`(出力なし)、`set/structured-key`(2)、`set/bad-stale-after`(2)、`set/invalid-path`(2)、`set/unknown-id`(2)、`init/flow-mapping`(2)、`index/write`、`index/adds-version`、`index/check-clean`(0)、`index/check-dirty`(1、木は変わらない)、`index/json`。
  - `cmd/okf/e2e_test.go`: ビルドしたバイナリで `init`、`new`、`set`、`index`、`check` を順に流し、最後の `check` が適合で、`index --check` が 0 であること。`-short` ではスキップする。
- スイートの層: D が緑。全層が緑。

#### ステップ 5: 公開

- 置くもの: `README.md`、cobra の `completion` コマンド、`.goreleaser.yaml`(ldflags で `main.version` を埋める)、CI の `goreleaser check`。
- アプリのテスト: `internal/cli/completion_test.go`(`okf completion bash|zsh|fish|powershell` が 0 で、標準出力が空でないこと。中身は cobra が作るのでゴールデンにしない)。
- スイートの層: 全層が緑のまま。

ステップ 5 の後に `v0.1.0` のタグを打ちます。

## 6. ステップの境界

6 本のプルリクエストを積みます。各プルリクエストは、その先頭のコミットで `go test -race ./...`、golangci-lint、govulncheck、`scripts/check-frozen.sh <base>` が通ります。テストのコミットはスタブとテストだけを含み、その時点ではテストが落ちてよいです(落ちる理由が期待どおりであることを、プルリクエストの説明に書く)。

| PR | ブランチ | base | 中身 | スイート |
| :-- | :-- | :-- | :-- | :-- |
| 1 | `cli/0-scaffold` | `main` | 土台、CI、lint の規則、ハーネス、`version`、`FindRoot`、`ParseTimestamp`、設計と決定の文書 | スキップ(アダプタなし) |
| 2 | `cli/1-check` | `cli/0-scaffold` | 走査、frontmatter、予約ファイルの検査、`check`(違反だけ) | A |
| 3 | `cli/2-read` | `cli/1-check` | 概念の解釈、解決、グラフ、computation、`list`、`show`、`graph` | A、B |
| 4 | `cli/3-current-warnings` | `cli/2-read` | 現在の知識、警告、`list --current`、`check --strict` | A、B、B2、C |
| 5 | `cli/4-write` | `cli/3-current-warnings` | `SetField`、作成、索引、原子的な書き込み、`init`、`new`、`set`、`index`、通しのテスト | 全層 |
| 6 | `cli/5-release` | `cli/4-write` | README、補完、GoReleaser | 全層 |

先のプルリクエストが main に入ったら、次のプルリクエストの base を main に付け替えます。凍結の検査は常にそのときの base に対して流れるので、先のステップのテストを後のステップが変えると CI で落ちます。

計画からずらした点は 3 つです。

- 計画はステップ 0 のアプリのテストに「--root の見つけ方」を挙げています。ステップ 0 にはルートを使うコマンドがないので、`FindRoot` の単体テストで確かめ、CLI での発見はステップ 1 の `check` のケースで確かめます。
- 計画は `okf show` で古い確認を「最後の変更より前」と分けるとしています。`at` を解釈できない事象も current ではないので、見出しを `verified (not current)` にしました。
- 計画の `--strict` の警告は 3 種類です。この設計は `unknown-value` と、`stale_after` 以外の `malformed-value` も警告にするので、`--strict` はそれらでも 1 を返します。

## 7. レビューで変えたこと

Codex(`codex exec -s read-only`)に、この文書を仕様とスイートの API に照らして読ませました。指摘のうち、スイートで確かめられるものは `okfconformance/` のコードで確かめてから取り入れました。

### 取り入れたこと

| 指摘 | 確かめたこと | 変えたところ |
| :-- | :-- | :-- |
| 明示的なタグは引用符より強い(`!!int "5"` は 5、`!!bool "true"` は真) | スイートの `intForms`、`boolForms` が問う | 1.3 のスカラーの規則、D17、D18 |
| 欠落の正規化(§11.2 規則 1)を、不正な値の規則より先に当てる | スイートの `absentShapes` が `generated`、エントリの `usage_window`、`computation` で問う | 1.3、4 章の前書き、D23、D25 |
| 文字列でない値を一律に欠落とすると、`stale_after` がリストのとき fresh になり §5.5 を破る。`computation` がリストのとき本文に戻ってしまう | §5.5 の MUST、§10.3 規則 1 | D59、D60 を足した |
| `executor` を attest の条件に入れたのは誤り | §10.2 は Optional。スイートの `Attestable` の説明も求めない(スイートは問わない) | D41 を逆にし、`MissingExecutor` を消した |
| パスフィールドの自分自身への参照は §6.4 では辺 | §6.4 の文。スイートは自己ループを置いていない | D38 をリンクとパスフィールドで分けた |
| `report.md.md` の ID は `report.md` で正しく、`set` で D51 をかけると編集できなくなる | スイートの `matrix:concept-id` の `double-md-suffix` | `SetConceptField` は完全一致で探す。D51 は作るときだけ |
| `time.Time` は秒の小数を 9 桁で切り捨てる | Go 1.27 の `time.Parse` で確かめた(10 桁以上を黙って切り捨てる) | D22 で 10 桁以上を解釈できない値にした |
| `okf set c resource "my concept.md"` は不正な URI 参照を書く | §6 の MUST(percent-encoding) | D48、3.11。値は書き換えず、断る |
| `...` で終わる frontmatter に追加すると壊れる | スイートの YAML の形に `document-end-marker` がある | D49、3.11 |
| `init` がフロー形式のマッピングや壊れた frontmatter に出会ったときが決まっていない | — | 3.9 の表に 1 行、D53、`ErrNotEditable` |
| `okf_version` のないルートの `index.md` を作り直しても宣言されないまま | §8.1 の SHOULD。既存のキーを残すこととは両立する | D54、3.12 |
| 複数行の値やタブを含むファイル名で、テキストの表が崩れる | — | D61、3.1 |
| `okf index` は複数のファイルを書くので、組としては原子的でない | — | D55、2.4、`WriteIndexes` が途中までのパスを返す |
| ステップ 1 の「読めない資産で失敗しない」テストが、ステップ 2 の computation の読み込みと衝突しうる | — | D42 で読めない computation のファイルは `*ReadError`。ステップ 1 のテストはどの `computation` からも指されない資産に限り、ステップ 2 にテストを足した |
| ステップ 1 で `Concept` を置くなら、それが使う型もステップ 1 で要る | — | 1.2 の型と番兵をすべてステップ 1 で宣言する |
| `/` と `./` はバンドルルートのディレクトリに解決され、`FuzzResolve` の不変条件に合わない | スイートの `Resolution.Path` の説明 | D62、`FuzzResolve` の不変条件 |

### 取り入れなかったこと

| 指摘 | 理由 |
| :-- | :-- |
| `deprecated` でない概念の `superseded_by` も §6.4 では辺 | §5.4 は `superseded_by` が「`status: deprecated` のときだけ意味を持つ」と書く。意味を持たない値から辺を作らない(D39)。スイートはこの組を問わない |
| `Concept` が本文と脚注の帰属(§4.2、§5.1)を持たない | v0.1.0 のコマンドは主張ごとの帰属を見せない。後で足すときはフィールドを足すだけで、凍結したテストを変えずに済む |
| `okf set` で意味のある変更をしたら `generated.at` を変えるべき | `set` はどの変更が意味のあるものかを判断できず、`generated.by` を知らないまま `at` だけを変えると来歴の記録が誤りになる。来歴を書くコマンドは後の版に回し、D63 に理由を残した |
| `time.Time` は閏秒を表せない | 閏秒はもともと D22 で解釈できない値にしている。小数の桁は上の表で取り入れた |
