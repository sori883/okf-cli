package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// D30〜D35、D62 の Resolve の表(設計 5.3 ステップ 2)。スイートの解決の表が試す名前の形と
// URI のスキームは写さない。
func TestResolveDecisions(t *testing.T) {
	t.Parallel()
	url := okf.Resolution{Kind: okf.ResolvedURL}
	external := okf.Resolution{Kind: okf.ResolvedExternal}
	unresolved := okf.Resolution{Kind: okf.Unresolved}
	inBundle := func(path string) okf.Resolution {
		return okf.Resolution{Kind: okf.ResolvedInBundle, Path: path}
	}
	tests := []struct {
		decision string
		from     string
		ref      string
		want     okf.Resolution
	}{
		// D30: ホストを名指すネットワークパス参照は url。
		{"D30", "a.md", "//example.com/x.md", url},
		{"D30", "sub/a.md", "//example.com/x.md", url},
		{"D30", "a.md", "//example.com", url},

		// D31: / で始まり、ルートより上へ出る値は external。
		{"D31", "a.md", "/../x.md", external},
		{"D31", "sub/a.md", "/../x.md", external},
		{"D31", "sub/a.md", "/sub/../../x.md", external},

		// D32: #fragment だけの値は unresolved。
		{"D32", "a.md", "#section", unresolved},
		{"D32", "sub/a.md", "#section", unresolved},
		{"D32", "a.md", "#", unresolved},

		// D33: %2F を含む値、解いた後の要素が . か .. になる値は unresolved。
		{"D33", "a.md", "a%2Fb.md", unresolved},
		{"D33", "a.md", "a%2fb.md", unresolved},
		{"D33", "sub/a.md", "%2E%2E/x.md", unresolved},
		{"D33", "sub/a.md", "%2e%2e/x.md", unresolved},
		{"D33", "sub/a.md", "sub2/%2E%2E/x.md", unresolved},
		{"D33", "a.md", "%2E/x.md", unresolved},
		{"D33", "a.md", "/%2E%2E/x.md", unresolved},

		// D34: ?query の付いた値は unresolved。
		{"D34", "a.md", "b.md?v=2", unresolved},
		{"D34", "a.md", "b.md?", unresolved},
		{"D34", "a.md", "?v=2", unresolved},
		{"D34", "a.md", "b.md?v=2#top", unresolved},
		{"D34", "sub/a.md", "/b.md?v=2", unresolved},

		// D35: 不正な percent-encoding と、URI 参照に使えない文字は unresolved。ASCII でない文字は受け入れる。
		{"D35", "a.md", "100%.md", unresolved},
		{"D35", "a.md", "%zz.md", unresolved},
		{"D35", "a.md", "a%2.md", unresolved},
		{"D35", "a.md", "my file.md", unresolved},
		{"D35", "a.md", "a\tb.md", unresolved},
		{"D35", "a.md", "a\x00b.md", unresolved},
		{"D35", "a.md", "a\x7fb.md", unresolved},
		{"D35", "a.md", `a"b.md`, unresolved},
		{"D35", "a.md", "a<b.md", unresolved},
		{"D35", "a.md", "a>b.md", unresolved},
		{"D35", "a.md", `a\b.md`, unresolved},
		{"D35", "a.md", "a^b.md", unresolved},
		{"D35", "a.md", "a`b.md", unresolved},
		{"D35", "a.md", "a{b.md", unresolved},
		{"D35", "a.md", "a|b.md", unresolved},
		{"D35", "a.md", "a}b.md", unresolved},
		{"D35", "a.md", "café.md", inBundle("café.md")},
		{"D35", "sub/a.md", "データ/表.md", inBundle("sub/データ/表.md")},

		// D62: バンドルルートのディレクトリは ""。末尾の / は Path に残さない。
		{"D62", "a.md", "/", inBundle("")},
		{"D62", "a.md", "./", inBundle("")},
		{"D62", "sub/a.md", "../", inBundle("")},
		{"D62", "a.md", "sub/", inBundle("sub")},
		{"D62", "sub/a.md", "/sub/", inBundle("sub")},
		{"D62", "sub/a.md", "./", inBundle("sub")},
	}
	for _, tt := range tests {
		t.Run(tt.decision+" "+tt.from+" "+tt.ref, func(t *testing.T) {
			t.Parallel()
			if got := okf.Resolve(tt.from, tt.ref); got != tt.want {
				t.Errorf("Resolve(%q, %q) = %+v, want %+v", tt.from, tt.ref, got, tt.want)
			}
		})
	}
}
