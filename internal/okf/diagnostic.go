package okf

// Severity は診断の重さ。
type Severity string

// 診断の重さ。
const (
	Violation Severity = "violation" // §11.1 の不適合
	Warning   Severity = "warning"   // 適合の合否に影響しない
)

// Code は診断の種類。重さはコードごとに決まっていて、Severity が表から返す。
type Code string

// 診断の種類(設計 2.3)。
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

// Severity はコードの重さを返す。
func (c Code) Severity() Severity { return severities[c] }

// severities はコードごとの重さの表(設計 2.3)。
var severities = map[Code]Severity{
	CodeInvalidFrontmatter:  Violation,
	CodeDuplicateKey:        Violation,
	CodeReservedFrontmatter: Violation,
	CodeLogDateFormat:       Violation,
	CodeLogDateOrder:        Violation,
	CodeNotAConcept:         Warning,
	CodeMissingRequiredKey:  Warning,
	CodeMalformedValue:      Warning,
	CodeUnknownValue:        Warning,
}

// Diagnostic は診断 1 つ。
type Diagnostic struct {
	Path    string // バンドル相対パス
	Line    int    // ファイルの 1 始まりの行。わからなければ 0
	Code    Code
	Message string // 英語の固定の文(設計 2.3)
}
