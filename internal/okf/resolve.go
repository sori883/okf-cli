package okf

// ResolutionKind は §6 の解決の結果の種類。
type ResolutionKind string

// 解決の結果の種類。
const (
	ResolvedURL      ResolutionKind = "url"
	ResolvedInBundle ResolutionKind = "in-bundle"
	ResolvedExternal ResolutionKind = "external"
	Unresolved       ResolutionKind = "unresolved" // ファイルを名指していない値(決定 D32〜D37)
)

// Resolution は Resolve の結果。
type Resolution struct {
	Kind ResolutionKind
	// ResolvedInBundle のときだけ。#fragment を除き、percent-encoding を解き、. と .. を正規化した形。
	// 区切りは /。先頭と末尾の / は付けない。バンドルルートのディレクトリそのものは ""(決定 D62)。
	Path string
}

// Resolve は from(ref を含むファイルのバンドル相対パス)から ref を §6 の規則で解決する。
// ファイルシステムは見ない。
func Resolve(from, ref string) Resolution { panic("not implemented") } //nolint:revive // スタブ。引数は実装で使う(設計 5.3)。
