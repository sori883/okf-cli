package cli_test

import (
	"path/filepath"
	"testing"
)

// deprecate(v0.2 の設計、決定 D68、D69)のうち、ケースのディレクトリで固定しないもの。
//
// 断る場合は、write_commands_test.go と同じ理由でここに置く。error の文は <対象>: <番兵の文>[: <理由>] の
// 形までしか決まっていないので、標準エラーは完全一致で比べない。終了コード 2、空の標準出力、"okf: " で
// 始まる 1 行で番兵の文を含む標準エラー、変わらない木を確かめる(設計 2.4)。

// deprecateFiles は deprecate を試すバンドル。
var deprecateFiles = map[string]string{
	"index.md":              "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"metrics/index.md":      "# Metric\n\n* [Margin](margin.md)\n* [Margin (old)](old-margin.md)\n",
	"metrics/margin.md":     "---\ntype: \"Metric\"\ntitle: \"Margin\"\n---\n",
	"metrics/old-margin.md": "---\ntype: \"Metric\"\ntitle: \"Margin (old)\"\n---\n",
	// net は old-margin を置き換え先に挙げている(stable のまま)。old-margin を net で置き換えると循環になる。
	"metrics/net.md":    "---\ntype: Metric\nsuperseded_by: /metrics/old-margin.md\n---\n",
	"metrics/flow.md":   "---\n{type: Metric, title: Flow}\n---\n",
	"metrics/listed.md": "---\ntype: Metric\nstatus: [stable]\n---\n",
	"README.md":         "# Readme\n",
}

func TestDeprecateCommandRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     []string
		contains []string
	}{
		// ID と完全一致する概念がない(okf set と同じ)。
		{"unknown id", []string{"deprecate", "metrics/nope"}, []string{textNoConcept}},
		{"id with the md suffix", []string{"deprecate", "metrics/old-margin.md"}, []string{textNoConcept}},
		{"not a concept", []string{"deprecate", "README"}, []string{textNoConcept}},
		{"reserved file", []string{"deprecate", "metrics/index", "--superseded-by", "metrics/margin"}, []string{textNoConcept}},
		// D68: 置き換え先が存在しない、概念でない。置き換え先も ID と完全一致で探す。
		{"unknown target", []string{"deprecate", "metrics/old-margin", "--superseded-by", "metrics/nope"}, []string{textNoConcept}},
		{"target not a concept", []string{"deprecate", "metrics/old-margin", "--superseded-by", "README"}, []string{textNoConcept}},
		{"target of a reserved file", []string{"deprecate", "metrics/old-margin", "--superseded-by", "metrics/index"}, []string{textNoConcept}},
		{"target with the md suffix", []string{"deprecate", "metrics/old-margin", "--superseded-by", "metrics/margin.md"}, []string{textNoConcept}},
		// D68: 自分自身、循環、空の --superseded-by。
		{"target is the concept itself", []string{"deprecate", "metrics/old-margin", "--superseded-by", "metrics/old-margin"}, []string{textInvalid}},
		{"cycle", []string{"deprecate", "metrics/old-margin", "--superseded-by", "metrics/net"}, []string{textInvalid}},
		{"empty superseded-by", []string{"deprecate", "metrics/old-margin", "--superseded-by", ""}, []string{textInvalid}},
		{"empty superseded-by with =", []string{"deprecate", "metrics/old-margin", "--superseded-by="}, []string{textInvalid}},
		// okf set が断る形(D48)。
		{"flow mapping frontmatter", []string{"deprecate", "metrics/flow"}, []string{textNotEditable}},
		{"status is a list", []string{"deprecate", "metrics/listed", "--superseded-by", "metrics/margin"}, []string{textNotEditable}},
		// 引数とフラグ。
		{"without an id", []string{"deprecate"}, nil},
		{"without an id, with a target", []string{"deprecate", "--superseded-by", "metrics/margin"}, nil},
		{"with two ids", []string{"deprecate", "metrics/old-margin", "metrics/margin"}, nil},
		{"superseded-by without a value", []string{"deprecate", "metrics/old-margin", "--superseded-by"}, nil},
		{"format dot", []string{"deprecate", "metrics/old-margin", "--format", "dot"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, deprecateFiles)
			before := snapshot(t, root)

			code, stdout, stderr := runOKFIn(t, root, tt.args...)
			assertFailed(t, tt.args, code, stdout, stderr, tt.contains...)
			assertSameTree(t, root, before)
		})
	}
}

// 設計の例。deprecate の後、okf list --current の REPLACES に引退させた ID が出て、引退させた概念の行は出ない。
// もう一度流しても、--superseded-by を省いても、何も変わらない。バンドルは適合のまま。
func TestDeprecateAndListCurrent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"index.md":              deprecateFiles["index.md"],
		"metrics/index.md":      deprecateFiles["metrics/index.md"],
		"metrics/margin.md":     deprecateFiles["metrics/margin.md"],
		"metrics/old-margin.md": deprecateFiles["metrics/old-margin.md"],
	})
	const (
		file    = "metrics/old-margin.md\n"
		current = "ID              TYPE    STATUS  TIER        FRESHNESS  ATTESTABLE  REPLACES\n" +
			"metrics/margin  Metric  stable  unverified  fresh      no          metrics/old-margin\n"
	)

	run(t, root, 0, file, "deprecate", "metrics/old-margin", "--superseded-by", "metrics/margin")
	run(t, root, 0, current, "list", "--current")
	run(t, root, 0, "", "deprecate", "metrics/old-margin", "--superseded-by", "metrics/margin")
	run(t, root, 0, "", "deprecate", "metrics/old-margin")
	run(t, root, 0, "conformant: 0 violations, 0 warnings\n", "check")

	want := "---\ntype: \"Metric\"\ntitle: \"Margin (old)\"\nstatus: \"deprecated\"\nsuperseded_by: \"/metrics/margin.md\"\n---\n"
	if got := readOut(t, root, "metrics/old-margin.md"); got != want {
		t.Errorf("metrics/old-margin.md =\n%q\nwant\n%q", got, want)
	}
}

// deprecate は、--root がなければ Env.Dir から上へたどってルートを見つける。ID と出すパスはルートからのもの。
// 置き換え先のパスも、作業ディレクトリによらずルートからのもの(D68)。--root の相対パスは Env.Dir から。
func TestDeprecateFindsTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	const concept = "---\ntype: Metric\n---\n"
	writeFiles(t, base, map[string]string{
		"acme/index.md":              "---\nokf_version: \"0.3\"\n---\n",
		"acme/metrics/margin.md":     concept,
		"acme/metrics/old-margin.md": concept,
		"acme/tables/orders.md":      concept,
	})
	metrics := filepath.Join(base, "acme", "metrics")

	run(t, metrics, 0, "metrics/old-margin.md\n", "deprecate", "metrics/old-margin", "--superseded-by", "metrics/margin")
	run(t, base, 0, "tables/orders.md\n", "--root", "acme", "deprecate", "tables/orders")

	for p, want := range map[string]string{
		"acme/metrics/old-margin.md": "---\ntype: Metric\nstatus: \"deprecated\"\nsuperseded_by: \"/metrics/margin.md\"\n---\n",
		"acme/tables/orders.md":      "---\ntype: Metric\nstatus: \"deprecated\"\n---\n",
		"acme/metrics/margin.md":     concept,
	} {
		if got := readOut(t, base, p); got != want {
			t.Errorf("%s =\n%q\nwant\n%q", p, got, want)
		}
	}
}
