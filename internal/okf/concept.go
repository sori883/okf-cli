package okf

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"
)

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

	node *yaml.Node // frontmatter のマッピング
}

// Freshness は now の時点の鮮度を返す(§5.5)。stale_after だけで決める。
func (c *Concept) Freshness(now time.Time) Freshness {
	switch sa := c.StaleAfter; {
	case sa.Raw == "":
		return Fresh
	case !sa.Valid:
		return MalformedStaleAfter
	case now.Before(sa.Time):
		return Fresh
	default:
		return Stale // now >= stale_after
	}
}

// Status は実効的な status(§5.4)。欠落なら "stable"。語彙外の値は生の文字列のまま。
// 文字列でない値は 1 行のフロー形式の YAML で表す(決定 D15)。
type Status string

// status の語彙(§5.4)。
const (
	StatusDraft      Status = "draft"
	StatusStable     Status = "stable"
	StatusDeprecated Status = "deprecated"
)

// Known は値が draft、stable、deprecated のどれかなら true。
func (s Status) Known() bool {
	return s == StatusDraft || s == StatusStable || s == StatusDeprecated
}

// Current は現在の知識に入る status なら true(Known で、deprecated でない)。
func (s Status) Current() bool {
	return s.Known() && s != StatusDeprecated
}

// Freshness は §5.5 の鮮度。
type Freshness string

// 鮮度の値。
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

// TrustTier は §5.3 の信頼のティア。値はスイートの TrustTier と同じ文字列。
type TrustTier string

// 信頼のティアの値。
const (
	Unverified       TrustTier = "unverified"
	MachineConfirmed TrustTier = "machine-confirmed"
	HumanReviewed    TrustTier = "human-reviewed"
)

// Actor は §7 のアクター。
type Actor string

// Human は "human:" に空でない id が続くとき true(決定 D28、D29)。
func (a Actor) Human() bool {
	id, ok := strings.CutPrefix(string(a), "human:")

	return ok && id != ""
}

// ParseActor は <producer>/<version> か <scheme>:<id> の形を確かめる(okf new --by)。
// 最初の区切り(: か /)より前は空でなく空白を含まない。後ろは空でない。制御文字と前後の空白は断る。
func ParseActor(s string) (Actor, error) {
	i := strings.IndexAny(s, ":/")
	if i <= 0 || i == len(s)-1 || strings.ContainsFunc(s[:i], unicode.IsSpace) ||
		strings.ContainsFunc(s, unicode.IsControl) || strings.TrimSpace(s) != s {
		return "", fmt.Errorf("%s: %w: want <producer>/<version> or <scheme>:<id>", s, ErrInvalidValue)
	}

	return Actor(s), nil
}

// Generated は generated(§5.2)。
type Generated struct {
	By Actor // 欠落なら ""(決定 D26)
	At Timestamp
}

// Verification は verified の事象 1 つ(§5.2)。
type Verification struct {
	By      Actor
	At      Timestamp
	Current bool // §5.3 の current(決定 D25、D27 を含む)
}

// Source は sources のエントリ 1 つ(§5.1)。
type Source struct {
	ID           string
	Resource     string // 書かれたままの値
	Title        string
	Author       Actor
	UsageCount   *int64 // 負でない core schema の整数でなければ nil(決定 D17)
	LastModified Timestamp
	UsageWindow  *Window // エントリの期間、なければ最上位の期間。どちらもなければ nil
}

// Window は usage_window の期間(§5.1)。
type Window struct {
	From time.Time
	To   time.Time
}

// Parameter は parameters のエントリ 1 つ(§10.2)。
type Parameter struct {
	Name     string
	Type     string
	Required bool // 欠落なら false
}

// Executor は executor(§10.2)。
type Executor struct {
	Resource string
	Receipt  []string
}

// Attester は attester(§10.2)。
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

// Attestation.Missing の値。
const (
	MissingType        = "type" // type が Attested Computation でない
	MissingRuntime     = "runtime"
	MissingAttester    = "attester"    // attester.resource がない
	MissingComputation = "computation" // §10.3 で見つからない
)
