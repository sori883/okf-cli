package okf

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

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
func Resolve(from, ref string) Resolution {
	unresolved := Resolution{Kind: Unresolved}
	if !isURIReference(ref) {
		return unresolved // D35
	}

	// §6 規則 1。ホストを名指すネットワークパス参照(//host/path)も URL(D30)。
	if schemeRe.MatchString(ref) || strings.HasPrefix(ref, "//") {
		return Resolution{Kind: ResolvedURL}
	}

	p, _, _ := strings.Cut(ref, "#")
	if p == "" || strings.Contains(p, "?") {
		return unresolved // D32、D34
	}

	segs, ok := decodeSegments(p)
	if !ok {
		return unresolved // D33
	}

	// §6 規則 2 と 3。
	if !strings.HasPrefix(p, "/") {
		segs = append(strings.Split(path.Dir(from), "/"), segs...)
	}

	return normalize(segs)
}

// schemeRe は URI のスキーム(RFC 3986 の scheme ":")。
var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// isURIReference は ref に URI 参照に使えない文字(空白、制御文字、"<>\^`{|}、16 進数 2 桁の続かない %)が
// ないことを確かめる(D35)。ASCII でない文字は IRI として受け入れる。
func isURIReference(ref string) bool {
	if !utf8.ValidString(ref) || strings.ContainsFunc(ref, unicode.IsControl) || strings.ContainsAny(ref, " \"<>\\^`{|}") {
		return false
	}

	for i := strings.IndexByte(ref, '%'); i >= 0; i = strings.IndexByte(ref, '%') {
		if i+2 >= len(ref) || !isHex(ref[i+1]) || !isHex(ref[i+2]) {
			return false
		}

		ref = ref[i+3:]
	}

	return true
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// decodeSegments はパス p を / で分け、要素ごとに percent-encoding を解く。エンコードした区切り(%2F)と、
// 解くと . か .. になる要素は、どこを指すか決められないので断る(D33)。
func decodeSegments(p string) ([]string, bool) {
	raw := strings.Split(p, "/")
	segs := make([]string, len(raw))

	for i, r := range raw {
		if strings.Contains(strings.ToUpper(r), "%2F") {
			return nil, false
		}

		s, err := url.PathUnescape(r)
		if err != nil || (s != r && (s == "." || s == "..")) {
			return nil, false
		}

		segs[i] = s
	}

	return segs, true
}

// normalize は要素の列の . と .. を解き、バンドル相対パスにする。空の要素(先頭と末尾の /、//)は除く(D62)。
// .. がバンドルルートより上へ出れば external(§6、D31)。
func normalize(segs []string) Resolution {
	var out []string

	for _, s := range segs {
		switch s {
		case "", ".":
		case "..":
			if len(out) == 0 {
				return Resolution{Kind: ResolvedExternal}
			}

			out = out[:len(out)-1]
		default:
			out = append(out, s)
		}
	}

	return Resolution{Kind: ResolvedInBundle, Path: strings.Join(out, "/")}
}
