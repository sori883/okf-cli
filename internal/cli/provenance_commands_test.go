package cli_test

import (
	"path/filepath"
	"testing"
)

// verify と revise(v0.2 の設計)のうち、ケースのディレクトリで固定しないもの。
//
// 断る場合は、write_commands_test.go と同じ理由でここに置く。error の文は <対象>: <番兵の文>[: <理由>] の
// 形までしか決まっていないので、標準エラーは完全一致で比べない。終了コード 2、空の標準出力、"okf: " で
// 始まる 1 行で番兵の文を含む標準エラー、変わらない木を確かめる(設計 2.4)。

// textBeforeGenerated は ErrBeforeGenerated の文(D65、D66)。
const textBeforeGenerated = "time is before generated.at"

// provenanceFiles は verify と revise を試すバンドル。revenue は 9 月 1 日に alice が書いた。
var provenanceFiles = map[string]string{
	"index.md":         "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
	"metrics/index.md": "# Metric\n\n* [Flow](flow.md)\n* [Revenue](revenue.md)\n",
	"metrics/revenue.md": "---\ntype: \"Metric\"\ngenerated: { by: \"human:alice\", at: \"2026-09-01T00:00:00Z\" }\n" +
		"title: \"Revenue\"\n---\n",
	"metrics/flow.md": "---\n{type: Metric, title: Flow}\n---\n",
	// verified にアンカーがあり、generated が複数行のフロー形式。どちらも書き換えられない形。
	"metrics/shapes.md": "---\ntype: Metric\ngenerated: { by: agent/1,\n  at: \"2026-06-20\" }\n" +
		"verified: &v { by: \"human:a\", at: \"2026-08-01T00:00:00Z\" }\n---\n",
	// generated.at を解釈できない。
	"metrics/soon.md": "---\ntype: Metric\ngenerated: { by: agent/1, at: soon }\n---\n",
	"README.md":       "# Readme\n",
}

func TestProvenanceCommandRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     []string
		contains []string
	}{
		// --by は必須。環境変数などの既定は置かない。形は okf new --by と同じ(ParseActor)。
		{"verify without by", []string{"verify", "metrics/revenue"}, nil},
		{"verify with an empty by", []string{"verify", "metrics/revenue", "--by", ""}, []string{textInvalid}},
		{"verify with a bad actor", []string{"verify", "metrics/revenue", "--by", "bob"}, []string{textInvalid}},
		{"verify with an actor without an id", []string{"verify", "metrics/revenue", "--by", "human:"}, []string{textInvalid}},
		{"revise without by", []string{"revise", "metrics/revenue"}, nil},
		{"revise with an empty by", []string{"revise", "metrics/revenue", "--by", ""}, []string{textInvalid}},
		{"revise with a bad actor", []string{"revise", "metrics/revenue", "--by", "alice"}, []string{textInvalid}},
		// 引数とフラグ。
		{"verify without an id", []string{"verify", "--by", "human:bob"}, nil},
		{"verify with two ids", []string{"verify", "metrics/revenue", "metrics/flow", "--by", "human:bob"}, nil},
		{"verify now soon", []string{"verify", "metrics/revenue", "--by", "human:bob", "--now", "soon"}, nil},
		{"verify format dot", []string{"verify", "metrics/revenue", "--by", "human:bob", "--format", "dot"}, nil},
		{"revise without an id", []string{"revise", "--by", "human:alice"}, nil},
		{"revise with two ids", []string{"revise", "metrics/revenue", "metrics/flow", "--by", "human:alice"}, nil},
		{"revise now soon", []string{"revise", "metrics/revenue", "--by", "human:alice", "--now", "soon"}, nil},
		{"revise format mermaid", []string{"revise", "metrics/revenue", "--by", "human:alice", "--format", "mermaid"}, nil},
		// ID と完全一致する概念がない(okf set と同じ)。
		{"verify unknown id", []string{"verify", "metrics/nope", "--by", "human:bob"}, []string{textNoConcept}},
		{"verify id with the md suffix", []string{"verify", "metrics/revenue.md", "--by", "human:bob"}, []string{textNoConcept}},
		{"verify not a concept", []string{"verify", "README", "--by", "human:bob"}, []string{textNoConcept}},
		{"revise unknown id", []string{"revise", "metrics/nope", "--by", "human:alice"}, []string{textNoConcept}},
		{"revise reserved file", []string{"revise", "metrics/index", "--by", "human:alice"}, []string{textNoConcept}},
		// D65: verify の時刻が generated.at より前。
		{"verify before generated.at", []string{"verify", "metrics/revenue", "--by", "human:bob", "--now", "2026-08-31T23:59:59Z"}, []string{textBeforeGenerated}},
		{"verify on a date before generated.at", []string{"verify", "metrics/revenue", "--by", "human:bob", "--now", "2026-08-31"}, []string{textBeforeGenerated}},
		// D66: revise の時刻が今の generated.at より前。
		{"revise before generated.at", []string{"revise", "metrics/revenue", "--by", "human:alice", "--now", "2026-08-31T23:59:59Z"}, []string{textBeforeGenerated}},
		{"revise before generated.at by another actor", []string{"revise", "metrics/revenue", "--by", "agent/2", "--now", "2026-01-01"}, []string{textBeforeGenerated}},
		// verify は generated.at を解釈できなければ断る。番兵は ErrInvalidValue か ErrNotEditable。
		{"verify with an unreadable generated.at", []string{"verify", "metrics/soon", "--by", "human:bob"}, []string{textInvalid, textNotEditable}},
		// 書き換えられない形。
		{"verify anchored value", []string{"verify", "metrics/shapes", "--by", "human:bob"}, []string{textNotEditable}},
		{"revise multi-line flow mapping", []string{"revise", "metrics/shapes", "--by", "human:alice"}, []string{textNotEditable}},
		{"verify flow mapping frontmatter", []string{"verify", "metrics/flow", "--by", "human:bob"}, []string{textNotEditable}},
		{"revise flow mapping frontmatter", []string{"revise", "metrics/flow", "--by", "human:alice"}, []string{textNotEditable}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, provenanceFiles)
			before := snapshot(t, root)

			code, stdout, stderr := runOKFIn(t, root, tt.args...)
			assertFailed(t, tt.args, code, stdout, stderr, tt.contains...)
			assertSameTree(t, root, before)
		})
	}
}

// 設計の「使い方の流れ」。verify でティアが上がり、revise で前の検証が current でなくなって unverified に
// 戻り、もう一度 verify すると human-reviewed に戻る。verified は常に 1 つの事象なので、人の後に人でない
// アクターが verify を流すとティアは下がる(D64)。list の表は設計の例のとおり。
func TestVerifyAndReviseMoveTheTier(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"index.md": "---\nokf_version: \"0.3\"\n---\n"})
	const (
		reviewed = "ID               TYPE    STATUS  TIER            FRESHNESS  ATTESTABLE\n" +
			"metrics/revenue  Metric  stable  human-reviewed  fresh      no\n"
		unverified = "ID               TYPE    STATUS  TIER        FRESHNESS  ATTESTABLE\n" +
			"metrics/revenue  Metric  stable  unverified  fresh      no\n"
		confirmed = "ID               TYPE    STATUS  TIER               FRESHNESS  ATTESTABLE\n" +
			"metrics/revenue  Metric  stable  machine-confirmed  fresh      no\n"
		file = "metrics/revenue.md\n"
	)

	run(t, root, 0, file, "new", "metrics/revenue", "--type", "Metric", "--by", "human:alice", "--now", "2026-09-01T00:00:00Z")
	run(t, root, 0, file, "set", "metrics/revenue", "title", "Revenue")
	run(t, root, 0, unverified, "list")

	run(t, root, 0, file, "verify", "metrics/revenue", "--by", "human:bob", "--now", "2026-09-02T09:00:00Z")
	run(t, root, 0, reviewed, "list")
	// 同じ事象をもう一度書いても何も変わらない。
	run(t, root, 0, "", "verify", "metrics/revenue", "--by", "human:bob", "--now", "2026-09-02T09:00:00Z")

	run(t, root, 0, file, "verify", "metrics/revenue", "--by", "process:finance-nightly", "--now", "2026-09-03T02:00:00Z")
	run(t, root, 0, confirmed, "list")

	run(t, root, 0, file, "revise", "metrics/revenue", "--by", "human:alice", "--now", "2026-09-10T00:00:00Z")
	run(t, root, 0, unverified, "list")
	run(t, root, 0, "", "revise", "metrics/revenue", "--by", "human:alice", "--now", "2026-09-10T00:00:00Z")

	run(t, root, 0, file, "verify", "metrics/revenue", "--by", "human:bob", "--now", "2026-09-11T09:00:00Z")
	run(t, root, 0, reviewed, "list")
	run(t, root, 0, "conformant: 0 violations, 0 warnings\n", "check")

	want := "---\ntype: \"Metric\"\n" +
		"generated: { by: \"human:alice\", at: \"2026-09-10T00:00:00Z\" }\n" +
		"title: \"Revenue\"\n" +
		"verified: { by: \"human:bob\", at: \"2026-09-11T09:00:00Z\" }\n" +
		"---\n"
	if got := readOut(t, root, "metrics/revenue.md"); got != want {
		t.Errorf("metrics/revenue.md =\n%q\nwant\n%q", got, want)
	}
}

// verify と revise は、--root がなければ Env.Dir から上へたどってルートを見つける。ID と出すパスは
// ルートからのもの。--root の相対パスは Env.Dir から。stale_after は変えない。
func TestProvenanceCommandsFindTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	const concept = "---\ntype: Metric\nstale_after: \"2026-12-31\"\n---\n"
	writeFiles(t, base, map[string]string{
		"acme/index.md":           "---\nokf_version: \"0.3\"\n---\n",
		"acme/metrics/revenue.md": concept,
		"acme/metrics/margin.md":  concept,
	})
	metrics := filepath.Join(base, "acme", "metrics")

	run(t, metrics, 0, "metrics/revenue.md\n", "verify", "metrics/revenue", "--by", "human:bob")
	run(t, metrics, 0, "metrics/revenue.md\n", "revise", "metrics/revenue", "--by", "agent/1", "--now", "2026-09-03")
	run(t, base, 0, "metrics/margin.md\n", "--root", "acme", "revise", "metrics/margin", "--by", "agent/1")
	run(t, base, 0, "metrics/margin.md\n", "verify", "metrics/margin", "--by", "human:bob", "--root", "acme", "--now", "2026-09-02")

	for p, want := range map[string]string{
		"acme/metrics/revenue.md": "---\ntype: Metric\nstale_after: \"2026-12-31\"\n" +
			"verified: { by: \"human:bob\", at: \"2026-09-01T00:00:00Z\" }\n" +
			"generated: { by: \"agent/1\", at: \"2026-09-03T00:00:00Z\" }\n---\n",
		"acme/metrics/margin.md": "---\ntype: Metric\nstale_after: \"2026-12-31\"\n" +
			"generated: { by: \"agent/1\", at: \"2026-09-01T00:00:00Z\" }\n" +
			"verified: { by: \"human:bob\", at: \"2026-09-02T00:00:00Z\" }\n---\n",
	} {
		if got := readOut(t, base, p); got != want {
			t.Errorf("%s =\n%q\nwant\n%q", p, got, want)
		}
	}
}
