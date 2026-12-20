package okf_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// FuzzResolve は、どんな from と ref でも Resolve がパニックしないことを確かめる(設計 5.3)。
// in-bundle の Path は "" (バンドルルート、D62)か、/ で始まらず / で終わらず、空の要素も
// . と .. も含まない。Path は in-bundle のときだけ持つ(設計 1.2)。
func FuzzResolve(f *testing.F) {
	seeds := [][2]string{
		{"a.md", "b.md"},
		{"sub/a.md", "../b.md"},
		{"sub/a.md", "/b.md#top"},
		{"sub/deep/a.md", "../../x/./y/../z.md"},
		{"a.md", "/"},
		{"a.md", "./"},
		{"a.md", "sub/"},
		{"a.md", "//"},
		{"a.md", "///b.md"},
		{"a.md", "https://example.com/x.md"},
		{"a.md", "//example.com/x.md"},
		{"sub/a.md", "/../x.md"},
		{"a.md", "../../x.md"},
		{"a.md", "#frag"},
		{"a.md", "b.md?x"},
		{"a.md", "%2E%2E/x.md"},
		{"a.md", "a%2Fb.md"},
		{"a.md", "a%2Db.md"},
		{"a.md", "100%.md"},
		{"a.md", "my file.md"},
		{"a.md", "café.md"},
		{"a.md", "b.md/"},
		{"a.md", "a//b.md"},
		{"a.md", "%2F"},
		{"a.md", "%"},
		{"", ""},
		{"", "x"},
		{"/a.md", "b.md"},
		{"../a.md", "b.md"},
		{"a.md", "\x00"},
		{"a.md", "\xff.md"},
		{"a.md", "mailto:x@example.com"},
		{"a.md", "x:"},
		{"a.md", ":x"},
		{"a.md", "C:/x.md"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1])
	}

	f.Fuzz(func(t *testing.T, from, ref string) {
		r := okf.Resolve(from, ref)
		switch r.Kind {
		case okf.ResolvedInBundle:
			if r.Path == "" {
				return
			}
			if strings.HasPrefix(r.Path, "/") || strings.HasSuffix(r.Path, "/") {
				t.Fatalf("Resolve(%q, %q).Path = %q, want no leading or trailing /", from, ref, r.Path)
			}
			if seg := strings.Split(r.Path, "/"); slices.Contains(seg, "") || slices.Contains(seg, ".") || slices.Contains(seg, "..") {
				t.Fatalf("Resolve(%q, %q).Path = %q, want no empty, \".\", or \"..\" segment", from, ref, r.Path)
			}
		case okf.ResolvedURL, okf.ResolvedExternal, okf.Unresolved:
			if r.Path != "" {
				t.Fatalf("Resolve(%q, %q) = %+v, want Path only for in-bundle", from, ref, r)
			}
		default:
			t.Fatalf("Resolve(%q, %q).Kind = %q, want one of the four kinds", from, ref, r.Kind)
		}
	})
}
